package controller

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"gonsoos/oakestra-autoscaler/internal/api"
	"gonsoos/oakestra-autoscaler/internal/resourceabstractor"
	"gonsoos/oakestra-autoscaler/internal/root/config"
)

var app = config.AppKey{UserID: "Admin", Name: "app", Namespace: "test"}

type fakeJobs []resourceabstractor.Job

func (f fakeJobs) ListJobs(context.Context) ([]resourceabstractor.Job, error) { return f, nil }

type fakeConfigs map[string]config.ServiceConfig // microservice name → config of app "app-id"

func (f fakeConfigs) KeyByID(id string) (config.AppKey, bool) { return app, id == "app-id" }
func (f fakeConfigs) Lookup(key config.AppKey, svc string) (config.ServiceConfig, bool) {
	cfg, ok := f[svc]
	return cfg, ok && key == app
}

type fakeMetrics struct {
	cpu   map[string]float64 // cluster → average CPU; missing clusters fail
	calls int
}

func (f *fakeMetrics) Refresh(context.Context) error { return nil }
func (f *fakeMetrics) Metric(_ context.Context, cluster string, req api.MetricRequest) (api.MetricResponse, error) {
	f.calls++
	v, ok := f.cpu[cluster]
	if !ok {
		return api.MetricResponse{}, errors.New("unreachable")
	}
	return api.MetricResponse{ServiceID: req.ServiceID, Metric: req.Metric, Value: v, Instances: 1}, nil
}

type fakeScaler struct{ actions []string }

func (f *fakeScaler) ScaleUp(_ context.Context, id string) error {
	f.actions = append(f.actions, "up "+id)
	return nil
}
func (f *fakeScaler) ScaleDown(_ context.Context, id string, n int) error {
	f.actions = append(f.actions, fmt.Sprintf("down %s/%d", id, n))
	return nil
}

func job(name string, instances ...resourceabstractor.Instance) resourceabstractor.Job {
	return resourceabstractor.Job{ID: name + "-id", ApplicationID: "app-id", MicroserviceName: name,
		Status: "RUNNING", Instances: instances}
}

func running(n int, cluster string) resourceabstractor.Instance {
	return resourceabstractor.Instance{InstanceNumber: n, ClusterID: cluster, Status: "RUNNING"}
}

func cfg(minR, maxR int) config.ServiceConfig {
	return config.ServiceConfig{Algorithm: config.DefaultAlgorithm, MinReplicas: minR, MaxReplicas: maxR}
}

func TestRunOnce(t *testing.T) {
	tests := []struct {
		name    string
		job     resourceabstractor.Job
		configs fakeConfigs
		cpu     map[string]float64
		want    []string
	}{
		{
			name:    "hot cluster scales up",
			job:     job("web", running(0, "c1"), running(1, "c2")),
			configs: fakeConfigs{"web": cfg(1, 5)},
			cpu:     map[string]float64{"c1": 20, "c2": 90},
			want:    []string{"up web-id"},
		},
		{
			name:    "idle removes the newest instance",
			job:     job("web", running(0, "c1"), running(4, "c1"), running(2, "c1")),
			configs: fakeConfigs{"web": cfg(1, 5)},
			cpu:     map[string]float64{"c1": 5},
			want:    []string{"down web-id/4"},
		},
		{
			name:    "hot at max_replicas",
			job:     job("web", running(0, "c1"), running(1, "c1")),
			configs: fakeConfigs{"web": cfg(1, 2)},
			cpu:     map[string]float64{"c1": 99},
		},
		{
			name:    "idle at min_replicas",
			job:     job("web", running(0, "c1"), running(1, "c1")),
			configs: fakeConfigs{"web": cfg(2, 5)},
			cpu:     map[string]float64{"c1": 1},
		},
		{
			name:    "below min_replicas scales up",
			job:     job("web", running(0, "c1")),
			configs: fakeConfigs{"web": cfg(3, 5)},
			cpu:     map[string]float64{"c1": 50},
			want:    []string{"up web-id", "up web-id"},
		},
		{
			name:    "above max_replicas scales down",
			job:     job("web", running(0, "c1"), running(1, "c1"), running(2, "c1")),
			configs: fakeConfigs{"web": cfg(1, 2)},
			cpu:     map[string]float64{"c1": 50},
			want:    []string{"down web-id/2"},
		},
		{
			name:    "idle but a cluster is unreachable",
			job:     job("web", running(0, "c1"), running(1, "c2")),
			configs: fakeConfigs{"web": cfg(1, 5)},
			cpu:     map[string]float64{"c1": 1},
		},
		{
			name: "instance still being deployed",
			job: job("web", running(0, "c1"),
				resourceabstractor.Instance{InstanceNumber: 1, ClusterID: "c1", Status: "NODE_SCHEDULED"}),
			configs: fakeConfigs{"web": cfg(1, 5)},
			cpu:     map[string]float64{"c1": 99},
		},
		{
			name:    "service not listed in the SLA",
			job:     job("db", running(0, "c1")),
			configs: fakeConfigs{"web": cfg(1, 5)},
			cpu:     map[string]float64{"c1": 99},
		},
		{
			name:    "unknown algorithm",
			job:     job("web", running(0, "c1")),
			configs: fakeConfigs{"web": {Algorithm: "nope", MinReplicas: 1, MaxReplicas: 5}},
			cpu:     map[string]float64{"c1": 99},
		},
		{
			name:    "not deployed",
			job:     job("web"),
			configs: fakeConfigs{"web": cfg(1, 5)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scaler := &fakeScaler{}
			c := New(fakeJobs{tt.job}, tt.configs, &fakeMetrics{cpu: tt.cpu}, scaler, time.Minute)
			c.RunOnce(context.Background())
			if fmt.Sprint(scaler.actions) != fmt.Sprint(tt.want) {
				t.Errorf("actions = %v, want %v", scaler.actions, tt.want)
			}
		})
	}
}

func TestCooldown(t *testing.T) {
	scaler := &fakeScaler{}
	metrics := &fakeMetrics{cpu: map[string]float64{"c1": 99}}
	c := New(fakeJobs{job("web", running(0, "c1"))}, fakeConfigs{"web": cfg(1, 5)}, metrics, scaler, time.Minute)
	now := time.Unix(0, 0)
	c.now = func() time.Time { return now }

	c.RunOnce(context.Background())
	now = now.Add(59 * time.Second)
	c.RunOnce(context.Background())
	if len(scaler.actions) != 1 {
		t.Fatalf("actions within cooldown = %v, want one", scaler.actions)
	}

	now = now.Add(2 * time.Second)
	c.RunOnce(context.Background())
	if len(scaler.actions) != 2 {
		t.Errorf("actions after cooldown = %v, want two", scaler.actions)
	}
}
