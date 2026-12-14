package clusters

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"gonsoos/oakestra-autoscaler/internal/api"
	"gonsoos/oakestra-autoscaler/internal/resourceabstractor"
)

type fakeClusters []resourceabstractor.Cluster

func (f fakeClusters) ListClusters(context.Context) ([]resourceabstractor.Cluster, error) {
	return f, nil
}

func TestMetric(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req api.MetricRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.ServiceID == "missing" {
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(api.Error{Error: "no instances"})
			return
		}
		_ = json.NewEncoder(w).Encode(api.MetricResponse{ServiceID: req.ServiceID, Metric: req.Metric, Value: 42, Instances: 1})
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	host, port, _ := net.SplitHostPort(u.Host)

	c := New(fakeClusters{{ID: "c1", IP: host}}, port)
	if err := c.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}

	m, err := c.Metric(context.Background(), "c1", api.MetricRequest{ServiceID: "svc", Metric: api.MetricCPUAverage})
	if err != nil {
		t.Fatal(err)
	}
	if m.Value != 42 || m.ServiceID != "svc" {
		t.Errorf("got %+v", m)
	}

	_, err = c.Metric(context.Background(), "c1", api.MetricRequest{ServiceID: "missing", Metric: api.MetricCPUAverage})
	if err == nil || !strings.Contains(err.Error(), "no instances") {
		t.Errorf("err = %v, want the cluster's error message", err)
	}

	_, err = c.Metric(context.Background(), "c2", api.MetricRequest{ServiceID: "svc", Metric: api.MetricCPUAverage})
	if !errors.Is(err, ErrUnknownCluster) {
		t.Errorf("err = %v, want ErrUnknownCluster", err)
	}
}
