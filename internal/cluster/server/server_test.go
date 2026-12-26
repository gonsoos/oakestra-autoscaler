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

// fakeRA serves job documents by ID; "error" fails. Worker "w2" has two
// cores, worker "down" fails and all others are unknown.
type fakeRA map[string]string

func (f fakeRA) GetWorker(_ context.Context, id string) (*resourceabstractor.Worker, error) {
	switch id {
	case "w2":
		return &resourceabstractor.Worker{ID: id, Cores: 2}, nil
	case "down":
		return nil, errors.New("resource abstractor down")
	}
	return nil, fmt.Errorf("worker %s: %w", id, resourceabstractor.ErrNotFound)
}

func (f fakeRA) GetJob(_ context.Context, id string) (*resourceabstractor.Job, error) {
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
	ra := fakeRA{
		// On a 2-core worker, 45 and 35 are 90% and 70% of one core.
		"busy": `{"vcpus": 1, "instance_list": [
			{"worker_id": "w2", "status": "RUNNING", "cpu_percent": "45"},
			{"worker_id": "w2", "status": "RUNNING", "cpu_percent": "35"}]}`,
		"new":            `{"instance_list": [{"worker_id": "w2", "status": "RUNNING", "cpu_percent": ""}]}`,
		"unknown worker": `{"instance_list": [{"worker_id": "gone", "status": "RUNNING", "cpu_percent": "45"}]}`,
		"worker down":    `{"instance_list": [{"worker_id": "down", "status": "RUNNING", "cpu_percent": "45"}]}`,
		"stopped":        `{"instance_list": []}`,
		"broken":         "error",
	}
	srv := httptest.NewServer(Handler(ra))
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
		{"worker unknown to the resource abstractor", `{"service_id": "unknown worker", "metric": "cpu_avg"}`, http.StatusUnprocessableEntity},
		{"worker lookup fails", `{"service_id": "worker down", "metric": "cpu_avg"}`, http.StatusBadGateway},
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
