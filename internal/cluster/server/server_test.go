package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gonsoos/oakestra-autoscaler/internal/api"
	"gonsoos/oakestra-autoscaler/internal/resourceabstractor"
)

type fakeJobs map[string]string // ID → job document; "error" fails

func (f fakeJobs) GetJob(_ context.Context, id string) (*resourceabstractor.Job, error) {
	doc, ok := f[id]
	if !ok {
		return nil, fmt.Errorf("job %s: %w", id, resourceabstractor.ErrNotFound)
	}
	if doc == "error" {
		return nil, errors.New("resource abstractor down")
	}
	var j resourceabstractor.Job
	return &j, json.Unmarshal([]byte(doc), &j)
}

func TestMetricsAPI(t *testing.T) {
	jobs := fakeJobs{
		"busy":    `{"instance_list": [{"status": "RUNNING", "cpu_percent": "90"}, {"status": "RUNNING", "cpu_percent": "70"}]}`,
		"new":     `{"instance_list": [{"status": "RUNNING", "cpu_percent": ""}]}`,
		"stopped": `{"instance_list": []}`,
		"broken":  "error",
	}
	srv := httptest.NewServer(Handler(jobs))
	defer srv.Close()

	tests := []struct {
		name, body string
		status     int
	}{
		{"ok", `{"service_id": "busy", "metric": "cpu_avg"}`, http.StatusOK},
		{"malformed", `{`, http.StatusBadRequest},
		{"missing fields", `{"metric": "cpu_avg"}`, http.StatusBadRequest},
		{"unknown metric", `{"service_id": "busy", "metric": "gpu"}`, http.StatusNotFound},
		{"invalid params", `{"service_id": "busy", "metric": "cpu_avg", "params": {"window": -1}}`, http.StatusBadRequest},
		{"service not in cluster", `{"service_id": "elsewhere", "metric": "cpu_avg"}`, http.StatusNotFound},
		{"no running instances", `{"service_id": "stopped", "metric": "cpu_avg"}`, http.StatusNotFound},
		{"no data yet", `{"service_id": "new", "metric": "cpu_avg"}`, http.StatusUnprocessableEntity},
		{"resource abstractor down", `{"service_id": "broken", "metric": "cpu_avg"}`, http.StatusBadGateway},
	}
	for _, tt := range tests {
		resp, err := http.Post(srv.URL+api.MetricsPath, "application/json", strings.NewReader(tt.body))
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != tt.status {
			t.Errorf("%s: status = %d, want %d", tt.name, resp.StatusCode, tt.status)
		}
		if tt.status == http.StatusOK {
			var got api.MetricResponse
			if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
				t.Fatal(err)
			}
			want := api.MetricResponse{ServiceID: "busy", Metric: "cpu_avg", Value: 80, Instances: 2}
			if got != want {
				t.Errorf("%s: got %+v, want %+v", tt.name, got, want)
			}
		} else {
			var e api.Error
			if err := json.NewDecoder(resp.Body).Decode(&e); err != nil || e.Error == "" {
				t.Errorf("%s: error body %+v, %v", tt.name, e, err)
			}
		}
		resp.Body.Close()
	}
}
