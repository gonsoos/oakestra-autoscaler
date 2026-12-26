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
// in percent of the CPU cores the service requested per instance (its vcpus):
// an instance keeping one core busy is at 100% if it requested one core, and
// at 50% if it requested two. Params (optional):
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
func (CPUAverage) Calculate(in Input) (Result, error) {
	var p cpuAverageParams
	if len(in.Params) > 0 {
		dec := json.NewDecoder(bytes.NewReader(in.Params))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&p); err != nil {
			return Result{}, fmt.Errorf("%w: %v", ErrInvalidParams, err)
		}
		if p.Window < 0 {
			return Result{}, fmt.Errorf("%w: window must not be negative, got %d", ErrInvalidParams, p.Window)
		}
	}

	requested := in.Job.Vcpus
	if requested <= 0 {
		// Oakestra's default is one core.
		requested = 1
	}

	var running, reporting int
	var sum float64
	for _, inst := range in.Job.Instances {
		if inst.Status != resourceabstractor.StatusRunning {
			continue
		}
		running++
		scale, ok := coresPerPercent(in.Job.Virtualization, in.Workers[inst.WorkerID])
		if !ok {
			continue
		}
		if v, ok := instanceCPU(inst, p.Window); ok {
			sum += v * scale / requested * 100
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

// coresPerPercent returns how many CPU cores one percent of an instance's
// reported CPU utilization stands for, which depends on its runtime. ok is
// false if that can't be told.
//
// The NodeEngine reports container instances' utilization relative to all of
// their worker's cores, and unikernel and crosvm instances' relative to one
// core.
func coresPerPercent(virtualization string, worker resourceabstractor.Worker) (scale float64, ok bool) {
	switch virtualization {
	case "unikernel", "crosvm":
		return 1.0 / 100, true
	default: // "docker", or "container" as SLAs call it
		if worker.Cores <= 0 {
			return 0, false
		}
		return float64(worker.Cores) / 100, true
	}
}

// instanceCPU returns the instance's latest reported CPU utilization, or the
// average of its last window samples. ok is false if it has reported none.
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
