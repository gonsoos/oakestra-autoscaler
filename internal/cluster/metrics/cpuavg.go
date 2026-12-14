package metrics

import (
	"bytes"
	"encoding/json"
	"fmt"

	"gonsoos/oakestra-autoscaler/internal/api"
	"gonsoos/oakestra-autoscaler/internal/resourceabstractor"
)

func init() {
	Register(CPUAverage{})
}

// CPUAverage is the average CPU utilization of a service's running instances,
// as their workers report it. Params (optional):
//
//	{"window": 0}
//
// window is the number of recent samples per instance to average over; 0
// uses each instance's latest value.
type CPUAverage struct{}

type cpuAverageParams struct {
	Window int `json:"window"`
}

// Name implements Calculator.
func (CPUAverage) Name() string { return api.MetricCPUAverage }

// Calculate implements Calculator.
func (CPUAverage) Calculate(job *resourceabstractor.Job, params json.RawMessage) (Result, error) {
	var p cpuAverageParams
	if len(params) > 0 {
		dec := json.NewDecoder(bytes.NewReader(params))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&p); err != nil {
			return Result{}, fmt.Errorf("%w: %v", ErrInvalidParams, err)
		}
		if p.Window < 0 {
			return Result{}, fmt.Errorf("%w: window must not be negative, got %d", ErrInvalidParams, p.Window)
		}
	}

	var running, reporting int
	var sum float64
	for _, inst := range job.Instances {
		if inst.Status != resourceabstractor.StatusRunning {
			continue
		}
		running++
		if v, ok := instanceCPU(inst, p.Window); ok {
			sum += v
			reporting++
		}
	}

	switch {
	case running == 0:
		return Result{}, ErrNoInstances
	case reporting == 0:
		return Result{}, ErrNoData
	}
	return Result{Value: sum / float64(reporting), Instances: reporting}, nil
}

// instanceCPU returns the instance's latest CPU utilization, or the average of
// its last window samples. ok is false if it has reported none.
func instanceCPU(inst resourceabstractor.Instance, window int) (v float64, ok bool) {
	if window > 0 {
		var sum float64
		var n int
		for i := len(inst.CPUHistory) - 1; i >= 0 && n < window; i-- {
			if s := inst.CPUHistory[i].Value; s.Valid {
				sum += s.Value
				n++
			}
		}
		if n > 0 {
			return sum / float64(n), true
		}
	}
	return inst.CPUPercent.Value, inst.CPUPercent.Valid
}
