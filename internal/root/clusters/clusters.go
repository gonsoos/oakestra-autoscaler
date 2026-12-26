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
	"strings"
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
// reached on the address the cluster registered with, on a fixed port, unless
// an override names another address for the cluster.
type Client struct {
	clusters   ClusterLister
	port       string
	overrides  map[string]string // cluster ID or name → host:port
	httpClient *http.Client

	mu    sync.RWMutex
	addrs map[string]string // cluster ID → host:port
}

// New returns a client that reaches cluster autoscalers on port, or on the
// address overrides gives for a cluster's ID or name.
func New(clusters ClusterLister, port string, overrides map[string]string) *Client {
	return &Client{
		clusters:   clusters,
		port:       port,
		overrides:  overrides,
		httpClient: &http.Client{Timeout: 5 * time.Second},
		addrs:      map[string]string{},
	}
}

// ParseAddrs parses address overrides of the form
// "cluster=host:port,other-cluster=host:port", where a cluster is given by its
// ID or name. An empty string gives no overrides.
func ParseAddrs(s string) (map[string]string, error) {
	addrs := map[string]string{}
	for _, entry := range strings.Split(s, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		cluster, addr, ok := strings.Cut(entry, "=")
		cluster, addr = strings.TrimSpace(cluster), strings.TrimSpace(addr)
		if !ok || cluster == "" {
			return nil, fmt.Errorf("%q: want cluster=host:port", entry)
		}
		if host, port, err := net.SplitHostPort(addr); err != nil || host == "" || port == "" {
			return nil, fmt.Errorf("%q: want cluster=host:port", entry)
		}
		if _, dup := addrs[cluster]; dup {
			return nil, fmt.Errorf("cluster %q given twice", cluster)
		}
		addrs[cluster] = addr
	}
	return addrs, nil
}

// Refresh updates the clusters' addresses from the resource abstractor.
func (c *Client) Refresh(ctx context.Context) error {
	list, err := c.clusters.ListClusters(ctx)
	if err != nil {
		return fmt.Errorf("could not list clusters: %w", err)
	}
	addrs := make(map[string]string, len(list))
	for _, cl := range list {
		switch {
		case c.overrides[cl.ID] != "":
			addrs[cl.ID] = c.overrides[cl.ID]
		case cl.Name != "" && c.overrides[cl.Name] != "":
			addrs[cl.ID] = c.overrides[cl.Name]
		case cl.IP != "":
			addrs[cl.ID] = net.JoinHostPort(cl.IP, c.port)
		}
	}
	c.mu.Lock()
	c.addrs = addrs
	c.mu.Unlock()
	return nil
}

// Metric asks the autoscaler of the given cluster for a metric.
func (c *Client) Metric(ctx context.Context, clusterID string, req api.MetricRequest) (api.MetricResponse, error) {
	c.mu.RLock()
	addr, ok := c.addrs[clusterID]
	c.mu.RUnlock()
	if !ok {
		return api.MetricResponse{}, fmt.Errorf("cluster %s: %w", clusterID, ErrUnknownCluster)
	}

	body, err := json.Marshal(req)
	if err != nil {
		return api.MetricResponse{}, err
	}
	url := "http://" + addr + api.MetricsPath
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
