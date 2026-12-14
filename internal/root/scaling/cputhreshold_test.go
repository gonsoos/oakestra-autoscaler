package scaling

import (
	"encoding/json"
	"testing"

	"gonsoos/oakestra-autoscaler/internal/api"
	"gonsoos/oakestra-autoscaler/internal/root/config"
)

func cpu(perCluster map[string]float64) map[string]map[string]api.MetricResponse {
	m := map[string]map[string]api.MetricResponse{}
	for cluster, v := range perCluster {
		m[cluster] = map[string]api.MetricResponse{api.MetricCPUAverage: {Metric: api.MetricCPUAverage, Value: v}}
	}
	return m
}

func TestCPUThresholdDecide(t *testing.T) {
	tests := []struct {
		name       string
		params     string
		metrics    map[string]float64
		unanswered []string
		want       int
	}{
		{name: "one cluster hot", metrics: map[string]float64{"a": 30, "b": 85}, want: 1},
		{name: "exactly at scale_up", metrics: map[string]float64{"a": 80}, want: 0},
		{name: "all below scale_down", metrics: map[string]float64{"a": 10, "b": 39.9}, want: -1},
		{name: "exactly at scale_down", metrics: map[string]float64{"a": 10, "b": 40}, want: 0},
		{name: "between thresholds", metrics: map[string]float64{"a": 60}, want: 0},
		{name: "no metrics", metrics: map[string]float64{}, want: 0},
		{name: "idle but a cluster unanswered", metrics: map[string]float64{"a": 5}, unanswered: []string{"b"}, want: 0},
		{name: "hot despite unanswered cluster", metrics: map[string]float64{"a": 95}, unanswered: []string{"b"}, want: 1},
		{name: "custom thresholds up", params: `{"scale_up": 50, "scale_down": 10}`, metrics: map[string]float64{"a": 55}, want: 1},
		{name: "custom thresholds down", params: `{"scale_up": 50, "scale_down": 10}`, metrics: map[string]float64{"a": 5}, want: -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := Input{
				Service:    Service{ID: "svc", Replicas: 2},
				Config:     config.ServiceConfig{Params: json.RawMessage(tt.params)},
				Metrics:    cpu(tt.metrics),
				Unanswered: tt.unanswered,
			}
			got, err := CPUThreshold{}.Decide(in)
			if err != nil {
				t.Fatal(err)
			}
			if got.Delta != tt.want {
				t.Errorf("Delta = %d (%s), want %d", got.Delta, got.Reason, tt.want)
			}
		})
	}
}

func TestCPUThresholdParams(t *testing.T) {
	for _, bad := range []string{
		`{"scale_up": 40, "scale_down": 40}`,
		`{"scale_down": -1}`,
		`{"window": -2}`,
		`{"scale_upp": 90}`,
		`[]`,
	} {
		if _, err := (CPUThreshold{}).Metrics(json.RawMessage(bad)); err == nil {
			t.Errorf("params %s accepted", bad)
		}
	}

	reqs, err := CPUThreshold{}.Metrics(json.RawMessage(`{"window": 5}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(reqs) != 1 || reqs[0].Metric != api.MetricCPUAverage || string(reqs[0].Params) != `{"window":5}` {
		t.Errorf("Metrics = %+v", reqs)
	}
}

func TestCPUThresholdIsTheDefault(t *testing.T) {
	if _, ok := Get(config.DefaultAlgorithm); !ok {
		t.Errorf("no algorithm registered as the default %q", config.DefaultAlgorithm)
	}
}
