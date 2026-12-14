package resourceabstractor

import (
	"context"
	"net/http"
)

// Cluster is the part of a root resource abstractor's resource (cluster)
// document the autoscaler uses.
type Cluster struct {
	ID   string `json:"_id"`
	Name string `json:"candidate_name"`
	// IP is the address the cluster registered with, under which the root
	// orchestrator reaches its cluster manager.
	IP     string `json:"ip"`
	Active bool   `json:"active"`
}

// ListClusters returns the clusters registered with the root orchestrator.
// Only a root resource abstractor has clusters.
func (c *Client) ListClusters(ctx context.Context) ([]Cluster, error) {
	var clusters []Cluster
	if err := c.call(ctx, http.MethodGet, "/api/v1/resources/", nil, &clusters, http.StatusOK); err != nil {
		return nil, err
	}
	return clusters, nil
}
