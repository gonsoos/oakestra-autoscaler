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

// sixCores is a worker like the one in a local oak-dev stack.
var sixCores = map[string]resourceabstractor.Worker{"w6": {ID: "w6", Cores: 6}}

func TestCPUAverage(t *testing.T) {
	// Container instances report utilization relative to all of their
	// worker's cores: 16.6 on a 6-core worker is one busy core.
	containers := `{"_id": "svc", "virtualization": "docker", "vcpus": 1, "instance_list": [
		{"instance_number": 0, "worker_id": "w6", "status": "RUNNING", "cpu_percent": "16.6",
		 "cpu_history": [{"value": "5"}, {"value": "10"}, {"value": ""}, {"value": "16.6"}]},
		{"instance_number": 1, "worker_id": "w6", "status": "RUNNING", "cpu_percent": 5},
		{"instance_number": 2, "worker_id": "w6", "status": "RUNNING", "cpu_percent": ""},
		{"instance_number": 3, "worker_id": "w6", "status": "RUNNING", "cpu_percent": "n/a"},
		{"instance_number": 4, "worker_id": "w6", "status": "RUNNING", "cpu_percent": null},
		{"instance_number": 5, "worker_id": "w6", "status": "NODE_SCHEDULED", "cpu_percent": "99"},
		{"instance_number": 6, "worker_id": "gone", "status": "RUNNING", "cpu_percent": "50"}
	]}`

	tests := []struct {
		name, doc, params string
		want              float64
		instances         int
	}{
		{
			name: "latest values",
			doc:  containers,
			// Instances 0 and 1 have data; 6 runs on a worker of unknown size.
			want: (16.6*6 + 5*6) / 2, instances: 2,
		},
		{
			name: "window",
			doc:  containers, params: `{"window": 2}`,
			// Instance 0 averages its last 2 valid samples; instance 1 has
			// no history and uses its latest value.
			want: ((16.6+10)/2*6 + 5*6) / 2, instances: 2,
		},
		{
			name:   "window longer than history",
			doc:    containers,
			params: `{"window": 100}`,
			want:   ((5+10+16.6)/3*6 + 5*6) / 2, instances: 2,
		},
		{
			name: "two requested cores",
			doc: `{"virtualization": "docker", "vcpus": 2, "instance_list": [
				{"worker_id": "w6", "status": "RUNNING", "cpu_percent": "16.6"}]}`,
			want: 16.6 * 6 / 2, instances: 1,
		},
		{
			name: "no requested cores means one",
			doc: `{"instance_list": [
				{"worker_id": "w6", "status": "RUNNING", "cpu_percent": "16.6"}]}`,
			want: 16.6 * 6, instances: 1,
		},
		{
			name: "unikernels report relative to one core",
			doc: `{"virtualization": "unikernel", "vcpus": 2, "instance_list": [
				{"worker_id": "unknown", "status": "RUNNING", "cpu_percent": "150"}]}`,
			want: 75, instances: 1,
		},
		{
			name: "crosvm reports relative to one core",
			doc: `{"virtualization": "crosvm", "vcpus": 1, "instance_list": [
				{"status": "RUNNING", "cpu_percent": "80"}]}`,
			want: 80, instances: 1,
		},
	}
	for _, tt := range tests {
		got, err := CPUAverage{}.Calculate(Input{Job: job(t, tt.doc), Workers: sixCores, Params: json.RawMessage(tt.params)})
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if math.Abs(got.Value-tt.want) > 1e-9 || got.Instances != tt.instances {
			t.Errorf("%s: got %+v, want value %g from %d instances", tt.name, got, tt.want, tt.instances)
		}
	}
}

func TestCPUAverageErrors(t *testing.T) {
	tests := []struct {
		name, doc, params string
		want              error
	}{
		{"no instances", `{"instance_list": []}`, ``, ErrNoInstances},
		{"none running", `{"instance_list": [{"worker_id": "w6", "status": "FAILED", "cpu_percent": "5"}]}`, ``, ErrNoInstances},
		{"no data", `{"instance_list": [{"worker_id": "w6", "status": "RUNNING", "cpu_percent": ""}]}`, ``, ErrNoData},
		{"unknown worker", `{"instance_list": [{"worker_id": "gone", "status": "RUNNING", "cpu_percent": "5"}]}`, ``, ErrNoData},
		{"negative window", `{"instance_list": []}`, `{"window": -1}`, ErrInvalidParams},
		{"unknown param", `{"instance_list": []}`, `{"windw": 1}`, ErrInvalidParams},
	}
	for _, tt := range tests {
		_, err := CPUAverage{}.Calculate(Input{Job: job(t, tt.doc), Workers: sixCores, Params: json.RawMessage(tt.params)})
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
