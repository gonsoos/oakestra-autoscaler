// Package clusters is the root autoscaler's client for the cluster
// autoscalers, see package api.
package clusters

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"gonsoos/oakestra-autoscaler/internal/api"
	"gonsoos/oakestra-autoscaler/internal/resourceabstractor"
)

// ErrUnknownCluster is returned for clusters the last Refresh didn't list.
var ErrUnknownCluster = errors.New("unknown cluster")

// ClusterLister lists registered clusters, e.g. *resourceabstractor.Client.
type ClusterLister interface {
	ListClusters(ctx context.Context) ([]resourceabstractor.Cluster, error)
}

// Client asks cluster autoscalers for metrics. A cluster's autoscaler is
// reached on the address the cluster registered with, on a fixed port.
type Client struct {
	clusters   ClusterLister
	port       string
	httpClient *http.Client

	mu    sync.RWMutex
	hosts map[string]string // cluster ID → host
}

// New returns a client that reaches cluster autoscalers on port.
func New(clusters ClusterLister, port string) *Client {
	return &Client{
		clusters:   clusters,
		port:       port,
		httpClient: &http.Client{Timeout: 5 * time.Second},
		hosts:      map[string]string{},
	}
}

// Refresh updates the clusters' addresses from the resource abstractor.
func (c *Client) Refresh(ctx context.Context) error {
	list, err := c.clusters.ListClusters(ctx)
	if err != nil {
		return fmt.Errorf("could not list clusters: %w", err)
	}
	hosts := make(map[string]string, len(list))
	for _, cl := range list {
		if cl.IP != "" {
			hosts[cl.ID] = cl.IP
		}
	}
	c.mu.Lock()
	c.hosts = hosts
	c.mu.Unlock()
	return nil
}

// Metric asks the autoscaler of the given cluster for a metric.
func (c *Client) Metric(ctx context.Context, clusterID string, req api.MetricRequest) (api.MetricResponse, error) {
	c.mu.RLock()
	host, ok := c.hosts[clusterID]
	c.mu.RUnlock()
	if !ok {
		return api.MetricResponse{}, fmt.Errorf("cluster %s: %w", clusterID, ErrUnknownCluster)
	}

	body, err := json.Marshal(req)
	if err != nil {
		return api.MetricResponse{}, err
	}
	url := "http://" + net.JoinHostPort(host, c.port) + api.MetricsPath
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return api.MetricResponse{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return api.MetricResponse{}, fmt.Errorf("cluster %s: %w", clusterID, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		var e api.Error
		_ = json.NewDecoder(resp.Body).Decode(&e)
		return api.MetricResponse{}, fmt.Errorf("cluster %s: %s: %s", clusterID, resp.Status, e.Error)
	}
	var m api.MetricResponse
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		return api.MetricResponse{}, fmt.Errorf("cluster %s: could not decode response: %w", clusterID, err)
	}
	return m, nil
}
