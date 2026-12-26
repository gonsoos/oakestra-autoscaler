package clusters

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

	c := New(fakeClusters{{ID: "c1", IP: host}}, port, nil)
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

func TestOverrides(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(api.MetricResponse{Value: 7})
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)

	// The registered addresses are unreachable; only the overrides work. c1 is
	// overridden by ID, c2 by name, c3 by both, where the ID wins.
	list := fakeClusters{
		{ID: "c1", Name: "one", IP: "unreachable.invalid"},
		{ID: "c2", Name: "two", IP: "unreachable.invalid"},
		{ID: "c3", Name: "three", IP: "unreachable.invalid"},
	}
	c := New(list, "1", map[string]string{"c1": u.Host, "two": u.Host, "c3": u.Host, "three": "unreachable.invalid:1"})
	if err := c.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"c1", "c2", "c3"} {
		if m, err := c.Metric(context.Background(), id, api.MetricRequest{ServiceID: "svc", Metric: api.MetricCPUAverage}); err != nil || m.Value != 7 {
			t.Errorf("cluster %s: %+v, %v; want the override's answer", id, m, err)
		}
	}
}

func TestParseAddrs(t *testing.T) {
	got, err := ParseAddrs(" test-cluster=cluster_autoscaler:10006, 6b0f=10.0.0.1:80 ,")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"test-cluster": "cluster_autoscaler:10006", "6b0f": "10.0.0.1:80"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got %v, want %v", got, want)
	}

	if got, err := ParseAddrs(""); err != nil || len(got) != 0 {
		t.Errorf("empty: got %v, %v; want no overrides", got, err)
	}
	for _, bad := range []string{"test-cluster", "=host:1", "c=host", "c=:1", "c=host:", "c=a:1,c=b:2"} {
		if _, err := ParseAddrs(bad); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
}
