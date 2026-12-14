package metrics

import (
	"encoding/json"
	"errors"
	"math"
	"testing"

	"gonsoos/oakestra-autoscaler/internal/api"
	"gonsoos/oakestra-autoscaler/internal/resourceabstractor"
)

// job decodes a job document like the cluster resource abstractor returns it.
func job(t *testing.T, doc string) *resourceabstractor.Job {
	t.Helper()
	var j resourceabstractor.Job
	if err := json.Unmarshal([]byte(doc), &j); err != nil {
		t.Fatal(err)
	}
	return &j
}

func TestCPUAverage(t *testing.T) {
	j := job(t, `{"_id": "svc", "instance_list": [
		{"instance_number": 0, "status": "RUNNING", "cpu_percent": "60.5",
		 "cpu_history": [{"value": "10"}, {"value": "20"}, {"value": ""}, {"value": "60.5"}]},
		{"instance_number": 1, "status": "RUNNING", "cpu_percent": 20},
		{"instance_number": 2, "status": "RUNNING", "cpu_percent": ""},
		{"instance_number": 3, "status": "RUNNING", "cpu_percent": "n/a"},
		{"instance_number": 4, "status": "RUNNING", "cpu_percent": null},
		{"instance_number": 5, "status": "NODE_SCHEDULED", "cpu_percent": "99"}
	]}`)

	tests := []struct {
		params    string
		want      float64
		instances int
	}{
		{params: ``, want: (60.5 + 20) / 2, instances: 2},
		// Instance 0 averages its last 2 valid samples (60.5, 20); instance 1
		// has no history and uses its latest value.
		{params: `{"window": 2}`, want: ((60.5+20)/2 + 20) / 2, instances: 2},
		{params: `{"window": 100}`, want: ((10+20+60.5)/3 + 20) / 2, instances: 2},
	}
	for _, tt := range tests {
		got, err := CPUAverage{}.Calculate(j, json.RawMessage(tt.params))
		if err != nil {
			t.Fatalf("params %q: %v", tt.params, err)
		}
		if math.Abs(got.Value-tt.want) > 1e-9 || got.Instances != tt.instances {
			t.Errorf("params %q: got %+v, want value %g from %d instances", tt.params, got, tt.want, tt.instances)
		}
	}
}

func TestCPUAverageErrors(t *testing.T) {
	tests := []struct {
		name, doc, params string
		want              error
	}{
		{"no instances", `{"instance_list": []}`, ``, ErrNoInstances},
		{"none running", `{"instance_list": [{"status": "FAILED", "cpu_percent": "5"}]}`, ``, ErrNoInstances},
		{"no data", `{"instance_list": [{"status": "RUNNING", "cpu_percent": ""}]}`, ``, ErrNoData},
		{"negative window", `{"instance_list": []}`, `{"window": -1}`, ErrInvalidParams},
		{"unknown param", `{"instance_list": []}`, `{"windw": 1}`, ErrInvalidParams},
	}
	for _, tt := range tests {
		_, err := CPUAverage{}.Calculate(job(t, tt.doc), json.RawMessage(tt.params))
		if !errors.Is(err, tt.want) {
			t.Errorf("%s: err = %v, want %v", tt.name, err, tt.want)
		}
	}
}

func TestCPUAverageIsRegistered(t *testing.T) {
	if _, ok := Get(api.MetricCPUAverage); !ok {
		t.Errorf("%q not registered", api.MetricCPUAverage)
	}
}
