package resourceabstractor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
)

// StatusRunning is the status of a running instance, see oakestra_utils'
// DeploymentStatus.
const StatusRunning = "RUNNING"

// ErrNotFound is returned for documents the resource abstractor doesn't have.
var ErrNotFound = errors.New("not found")

// Job is the part of a job (service) document the autoscaler uses. A job has
// the same ID at root and cluster level.
type Job struct {
	ID               string `json:"_id"`
	ApplicationID    string `json:"applicationID"`
	MicroserviceName string `json:"microservice_name"`
	Status           string `json:"status"`
	// Virtualization is the runtime the service runs in, e.g. "docker".
	Virtualization string `json:"virtualization"`
	// Vcpus is the number of CPU cores the service requested per instance.
	Vcpus     float64    `json:"vcpus"`
	Instances []Instance `json:"instance_list"`
}

// Instance is one instance of a job.
type Instance struct {
	InstanceNumber int `json:"instance_number"`
	// ClusterID is set at root level only.
	ClusterID string `json:"cluster_id"`
	// WorkerID is the worker the instance runs on, set at cluster level only.
	WorkerID string `json:"worker_id"`
	Status   string `json:"status"`
	// CPUPercent is the latest reported CPU utilization. Its scale depends on
	// the runtime, see the cluster autoscaler's cpu_avg metric.
	CPUPercent Percent `json:"cpu_percent"`
	// CPUHistory holds the latest reported values, oldest first. Only the
	// resource abstractor that receives the reports keeps it.
	CPUHistory []Sample `json:"cpu_history"`
}

// Sample is one reported value.
type Sample struct {
	Value     Percent `json:"value"`
	Timestamp string  `json:"timestamp"`
}

// Percent is a reported utilization. Oakestra stores it as a string, a
// number, an empty string or null, depending on who reported it.
type Percent struct {
	Value float64
	// Valid is false if no value was reported.
	Valid bool
}

// UnmarshalJSON implements json.Unmarshaler.
func (p *Percent) UnmarshalJSON(b []byte) error {
	*p = Percent{}
	b = bytes.TrimSpace(b)
	if bytes.Equal(b, []byte("null")) {
		return nil
	}
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		if s == "" {
			return nil
		}
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			// Not a number: treat as unreported rather than failing the
			// whole job document.
			return nil
		}
		*p = Percent{Value: v, Valid: true}
		return nil
	}
	var v float64
	if err := json.Unmarshal(b, &v); err != nil {
		return fmt.Errorf("percent: %w", err)
	}
	*p = Percent{Value: v, Valid: true}
	return nil
}

// GetJob returns the job with the given ID, or ErrNotFound.
func (c *Client) GetJob(ctx context.Context, id string) (*Job, error) {
	var job Job
	err := c.call(ctx, http.MethodGet, "/api/v1/jobs/"+url.PathEscape(id), nil, &job, http.StatusOK)
	if errors.Is(err, errStatus(http.StatusNotFound)) {
		return nil, fmt.Errorf("job %s: %w", id, ErrNotFound)
	}
	if err != nil {
		return nil, err
	}
	return &job, nil
}

// ListJobs returns all jobs.
func (c *Client) ListJobs(ctx context.Context) ([]Job, error) {
	var jobs []Job
	if err := c.call(ctx, http.MethodGet, "/api/v1/jobs/", nil, &jobs, http.StatusOK); err != nil {
		return nil, err
	}
	return jobs, nil
}
