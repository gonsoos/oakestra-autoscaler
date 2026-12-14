package scaling

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"

	"gonsoos/oakestra-autoscaler/internal/api"
	"gonsoos/oakestra-autoscaler/internal/root/config"
)

func init() {
	Register(CPUThreshold{})
}

// CPUThreshold is the default algorithm. It adds an instance when the average
// CPU utilization of the service's instances in any cluster is above
// scale_up, and removes one when it is below scale_down in every cluster.
//
// Params (all optional):
//
//	{"scale_up": 80, "scale_down": 40, "window": 0}
//
// window is the number of recent samples per instance the cluster averages
// over; 0 uses each instance's latest value.
type CPUThreshold struct{}

type cpuThresholdParams struct {
	ScaleUp   float64 `json:"scale_up"`
	ScaleDown float64 `json:"scale_down"`
	Window    int     `json:"window"`
}

// Name implements Algorithm.
func (CPUThreshold) Name() string { return config.DefaultAlgorithm }

func parseCPUThresholdParams(raw json.RawMessage) (cpuThresholdParams, error) {
	p := cpuThresholdParams{ScaleUp: 80, ScaleDown: 40}
	if len(raw) > 0 {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&p); err != nil {
			return p, fmt.Errorf("invalid params: %w", err)
		}
	}
	if p.ScaleDown < 0 || p.ScaleDown >= p.ScaleUp {
		return p, fmt.Errorf("need 0 <= scale_down < scale_up, got scale_down %g, scale_up %g",
			p.ScaleDown, p.ScaleUp)
	}
	if p.Window < 0 {
		return p, fmt.Errorf("window must not be negative, got %d", p.Window)
	}
	return p, nil
}

// Metrics implements Algorithm: the average CPU utilization per cluster.
func (CPUThreshold) Metrics(params json.RawMessage) ([]api.MetricRequest, error) {
	p, err := parseCPUThresholdParams(params)
	if err != nil {
		return nil, err
	}
	var metricParams json.RawMessage
	if p.Window > 0 {
		metricParams = json.RawMessage(fmt.Sprintf(`{"window":%d}`, p.Window))
	}
	return []api.MetricRequest{{Metric: api.MetricCPUAverage, Params: metricParams}}, nil
}

// Decide implements Algorithm.
func (CPUThreshold) Decide(in Input) (Decision, error) {
	p, err := parseCPUThresholdParams(in.Config.Params)
	if err != nil {
		return Decision{}, err
	}

	clusters := make([]string, 0, len(in.Metrics))
	for cluster := range in.Metrics {
		clusters = append(clusters, cluster)
	}
	sort.Strings(clusters) // deterministic reasons

	var answered int
	allBelow := true
	for _, cluster := range clusters {
		m, ok := in.Metrics[cluster][api.MetricCPUAverage]
		if !ok {
			continue
		}
		answered++
		if m.Value > p.ScaleUp {
			return Decision{Delta: 1, Reason: fmt.Sprintf(
				"average CPU %.1f%% in cluster %s is above %g%%", m.Value, cluster, p.ScaleUp)}, nil
		}
		if m.Value >= p.ScaleDown {
			allBelow = false
		}
	}

	switch {
	case answered == 0:
		return Decision{Reason: "no CPU metrics"}, nil
	case len(in.Unanswered) > 0:
		// A cluster that didn't answer may be busy, so don't remove instances.
		return Decision{Reason: fmt.Sprintf("no CPU metrics from clusters %v", in.Unanswered)}, nil
	case allBelow:
		return Decision{Delta: -1, Reason: fmt.Sprintf(
			"average CPU is below %g%% in all %d clusters", p.ScaleDown, answered)}, nil
	default:
		return Decision{Reason: "average CPU within thresholds"}, nil
	}
}
