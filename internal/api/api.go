// Package api defines the HTTP contract between the root and the cluster
// autoscaler.
//
// The root autoscaler asks the cluster autoscaler of every cluster that runs
// a service for a metric of that service:
//
//	POST <cluster autoscaler>/api/v1/metrics
//	{"service_id": "...", "metric": "cpu_avg", "params": {...}}
//
// The cluster autoscaler picks the calculator named by "metric", computes it
// over the service's instances in its cluster and answers with a
// MetricResponse. Errors are answered with a non-2xx status and an Error body:
//
//	400 the request is malformed or the params are invalid
//	404 the metric is unknown, or the service has no instances in the cluster
//	422 the service has instances, but none reports data for the metric yet
//	502 the cluster's resource abstractor could not be queried
package api

import "encoding/json"

// MetricsPath is the cluster autoscaler's endpoint for metric requests.
const MetricsPath = "/api/v1/metrics"

// Metrics every cluster autoscaler provides.
const (
	// MetricCPUAverage is the average CPU utilization of the service's running
	// instances in the cluster, in percent of the CPU cores the service
	// requested per instance (its vcpus). It can exceed 100 if the runtime
	// lets instances use more than they requested.
	MetricCPUAverage = "cpu_avg"
)

// MetricRequest asks a cluster autoscaler for one metric of one service.
type MetricRequest struct {
	// ServiceID is the service's (job's) ID, which is the same at root and
	// cluster level.
	ServiceID string `json:"service_id"`
	// Metric names the calculator the cluster autoscaler uses.
	Metric string `json:"metric"`
	// Params are passed to the calculator as they are.
	Params json.RawMessage `json:"params,omitempty"`
}

// MetricResponse is a cluster autoscaler's answer to a MetricRequest.
type MetricResponse struct {
	ServiceID string  `json:"service_id"`
	Metric    string  `json:"metric"`
	Value     float64 `json:"value"`
	// Instances is the number of instances the value was computed from.
	Instances int `json:"instances"`
}

// Error is the body of a non-2xx answer.
type Error struct {
	Error string `json:"error"`
}
