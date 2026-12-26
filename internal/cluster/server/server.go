// Package server serves the cluster autoscaler's metrics API, see package api.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"gonsoos/oakestra-autoscaler/internal/api"
	"gonsoos/oakestra-autoscaler/internal/cluster/metrics"
	"gonsoos/oakestra-autoscaler/internal/resourceabstractor"
	"gonsoos/oakestra-autoscaler/logger"
)

// maxRequestBody bounds a metric request.
const maxRequestBody = 1 << 20

// ResourceAbstractor fetches documents from the cluster's resource
// abstractor, e.g. *resourceabstractor.Client.
type ResourceAbstractor interface {
	GetJob(ctx context.Context, id string) (*resourceabstractor.Job, error)
	GetWorker(ctx context.Context, id string) (*resourceabstractor.Worker, error)
}

// Handler returns the cluster autoscaler's HTTP handler.
func Handler(ra ResourceAbstractor) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /status", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("POST "+api.MetricsPath, func(w http.ResponseWriter, r *http.Request) {
		handleMetric(w, r, ra)
	})
	return mux
}

func handleMetric(w http.ResponseWriter, r *http.Request, ra ResourceAbstractor) {
	var req api.MetricRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBody)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid request: %v", err))
		return
	}
	if req.ServiceID == "" || req.Metric == "" {
		writeError(w, http.StatusBadRequest, "service_id and metric are required")
		return
	}

	calc, ok := metrics.Get(req.Metric)
	if !ok {
		writeError(w, http.StatusNotFound, fmt.Sprintf("unknown metric %q, available: %v", req.Metric, metrics.Names()))
		return
	}

	job, err := ra.GetJob(r.Context(), req.ServiceID)
	if errors.Is(err, resourceabstractor.ErrNotFound) {
		writeError(w, http.StatusNotFound, fmt.Sprintf("service %s has no instances in this cluster", req.ServiceID))
		return
	}
	if err != nil {
		logger.ErrorLogger("could not get service %s: %v", req.ServiceID, err)
		writeError(w, http.StatusBadGateway, "could not query the resource abstractor")
		return
	}

	workers, err := runningWorkers(r.Context(), ra, job)
	if err != nil {
		logger.ErrorLogger("could not get workers of service %s: %v", req.ServiceID, err)
		writeError(w, http.StatusBadGateway, "could not query the resource abstractor")
		return
	}

	res, err := calc.Calculate(metrics.Input{Job: job, Workers: workers, Params: req.Params})
	if err != nil {
		writeError(w, statusOf(err), fmt.Sprintf("%s of service %s: %v", req.Metric, req.ServiceID, err))
		return
	}
	writeJSON(w, http.StatusOK, api.MetricResponse{
		ServiceID: req.ServiceID,
		Metric:    req.Metric,
		Value:     res.Value,
		Instances: res.Instances,
	})
}

// runningWorkers returns the workers the job's running instances run on.
// Workers the resource abstractor doesn't know are left out.
func runningWorkers(ctx context.Context, ra ResourceAbstractor, job *resourceabstractor.Job) (map[string]resourceabstractor.Worker, error) {
	workers := map[string]resourceabstractor.Worker{}
	for _, inst := range job.Instances {
		if inst.Status != resourceabstractor.StatusRunning || inst.WorkerID == "" {
			continue
		}
		if _, done := workers[inst.WorkerID]; done {
			continue
		}
		worker, err := ra.GetWorker(ctx, inst.WorkerID)
		if errors.Is(err, resourceabstractor.ErrNotFound) {
			logger.WarnLogger("service %s: instance %d runs on unknown worker %s", job.ID, inst.InstanceNumber, inst.WorkerID)
			continue
		}
		if err != nil {
			return nil, err
		}
		workers[inst.WorkerID] = *worker
	}
	return workers, nil
}

func statusOf(err error) int {
	switch {
	case errors.Is(err, metrics.ErrInvalidParams):
		return http.StatusBadRequest
	case errors.Is(err, metrics.ErrNoInstances):
		return http.StatusNotFound
	case errors.Is(err, metrics.ErrNoData):
		return http.StatusUnprocessableEntity
	default:
		logger.ErrorLogger("metric calculation failed: %v", err)
		return http.StatusInternalServerError
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, api.Error{Error: msg})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		logger.WarnLogger("could not write response: %v", err)
	}
}
