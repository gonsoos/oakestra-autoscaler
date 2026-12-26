package resourceabstractor

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

// Worker is the part of a cluster resource abstractor's resource (worker
// node) document the autoscaler uses.
type Worker struct {
	ID string `json:"_id"`
	// Cores is the worker's number of logical CPU cores.
	Cores int `json:"vcpus"`
}

// GetWorker returns the worker with the given ID, or ErrNotFound. Only a
// cluster resource abstractor has workers.
func (c *Client) GetWorker(ctx context.Context, id string) (*Worker, error) {
	var w Worker
	err := c.call(ctx, http.MethodGet, "/api/v1/resources/"+url.PathEscape(id), nil, &w, http.StatusOK)
	if errors.Is(err, errStatus(http.StatusNotFound)) {
		return nil, fmt.Errorf("worker %s: %w", id, ErrNotFound)
	}
	if err != nil {
		return nil, err
	}
	return &w, nil
}
