// Package controller runs the root autoscaler's scaling loop: for every
// service an SLA opts in, it gathers the metrics the service's algorithm
// needs from the clusters running it, lets the algorithm decide and scales
// the service through the System Manager within its replica bounds.
package controller

import (
	"context"
	"fmt"
	"sort"
	"time"

	"gonsoos/oakestra-autoscaler/internal/api"
	"gonsoos/oakestra-autoscaler/internal/resourceabstractor"
	"gonsoos/oakestra-autoscaler/internal/root/config"
	"gonsoos/oakestra-autoscaler/internal/root/scaling"
	"gonsoos/oakestra-autoscaler/logger"
)

// pending are the statuses of a service or instance on its way to running.
// While a service has such instances, the effect of the last scaling action
// isn't visible yet, so it isn't scaled.
var pending = map[string]bool{
	"REQUESTED":         true,
	"CLUSTER_SCHEDULED": true,
	"NODE_SCHEDULED":    true,
	"INSTANTIATION":     true,
	"CREATING":          true,
	"CREATED":           true,
}

// Jobs lists all services, e.g. *resourceabstractor.Client.
type Jobs interface {
	ListJobs(ctx context.Context) ([]resourceabstractor.Job, error)
}

// Configs holds the services' scaling configuration, e.g. *config.Store.
type Configs interface {
	KeyByID(appID string) (config.AppKey, bool)
	Lookup(app config.AppKey, service string) (config.ServiceConfig, bool)
}

// Metrics asks clusters for metrics, e.g. *clusters.Client.
type Metrics interface {
	Refresh(ctx context.Context) error
	Metric(ctx context.Context, clusterID string, req api.MetricRequest) (api.MetricResponse, error)
}

// Scaler changes a service's number of instances, e.g. *systemmanager.Client.
type Scaler interface {
	ScaleUp(ctx context.Context, serviceID string) error
	ScaleDown(ctx context.Context, serviceID string, instanceNumber int) error
}

// Controller scales services.
type Controller struct {
	jobs    Jobs
	configs Configs
	metrics Metrics
	scaler  Scaler
	// cooldown is the minimum time between two scaling actions on a service.
	cooldown time.Duration
	now      func() time.Time

	lastAction map[string]time.Time // service ID → time of its last scaling action
}

// New returns a controller that waits cooldown between scaling actions on a service.
func New(jobs Jobs, configs Configs, metrics Metrics, scaler Scaler, cooldown time.Duration) *Controller {
	return &Controller{
		jobs:       jobs,
		configs:    configs,
		metrics:    metrics,
		scaler:     scaler,
		cooldown:   cooldown,
		now:        time.Now,
		lastAction: map[string]time.Time{},
	}
}

// Run scales services every interval until ctx is done.
func (c *Controller) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.RunOnce(ctx)
		}
	}
}

// RunOnce scales every service once.
func (c *Controller) RunOnce(ctx context.Context) {
	jobs, err := c.jobs.ListJobs(ctx)
	if err != nil {
		logger.WarnLogger("could not list services: %v", err)
		return
	}
	if err := c.metrics.Refresh(ctx); err != nil {
		// Use the clusters known from the last round.
		logger.WarnLogger("%v", err)
	}

	seen := make(map[string]bool, len(jobs))
	for i := range jobs {
		seen[jobs[i].ID] = true
		c.scaleService(ctx, &jobs[i])
	}
	for id := range c.lastAction {
		if !seen[id] {
			delete(c.lastAction, id)
		}
	}
}

func (c *Controller) scaleService(ctx context.Context, job *resourceabstractor.Job) {
	app, ok := c.configs.KeyByID(job.ApplicationID)
	if !ok {
		return
	}
	cfg, ok := c.configs.Lookup(app, job.MicroserviceName)
	if !ok {
		return
	}
	svc := fmt.Sprintf("%s (%s/%s/%s)", job.ID, app.Namespace, app.Name, job.MicroserviceName)

	replicas := len(job.Instances)
	if replicas == 0 {
		// Not deployed: deploying it is up to its owner.
		return
	}
	if pending[job.Status] || anyPending(job.Instances) {
		logger.DebugLogger("service %s: instances still being deployed, waiting", svc)
		return
	}
	if last, ok := c.lastAction[job.ID]; ok && c.now().Sub(last) < c.cooldown {
		return
	}

	alg, ok := scaling.Get(cfg.Algorithm)
	if !ok {
		logger.WarnLogger("service %s: unknown algorithm %q, not scaling it; available: %v",
			svc, cfg.Algorithm, scaling.Names())
		return
	}
	requests, err := alg.Metrics(cfg.Params)
	if err != nil {
		logger.WarnLogger("service %s: algorithm %s: %v, not scaling it", svc, cfg.Algorithm, err)
		return
	}

	in := scaling.Input{
		Service: scaling.Service{ID: job.ID, Name: job.MicroserviceName, Replicas: replicas},
		Config:  cfg,
		Metrics: map[string]map[string]api.MetricResponse{},
	}
	for _, cluster := range clustersOf(job.Instances) {
		for _, req := range requests {
			req.ServiceID = job.ID
			m, err := c.metrics.Metric(ctx, cluster, req)
			if err != nil {
				logger.WarnLogger("service %s: %v", svc, err)
				in.Unanswered = append(in.Unanswered, cluster)
				delete(in.Metrics, cluster)
				break
			}
			if in.Metrics[cluster] == nil {
				in.Metrics[cluster] = map[string]api.MetricResponse{}
			}
			in.Metrics[cluster][req.Metric] = m
		}
	}

	decision, err := alg.Decide(in)
	if err != nil {
		logger.WarnLogger("service %s: algorithm %s: %v, not scaling it", svc, cfg.Algorithm, err)
		return
	}
	target := min(max(replicas+decision.Delta, cfg.MinReplicas), cfg.MaxReplicas)
	if target == replicas {
		logger.DebugLogger("service %s: keeping %d instances: %s", svc, replicas, decision.Reason)
		return
	}

	reason := decision.Reason
	if target != replicas+decision.Delta {
		reason = fmt.Sprintf("%s; bounded to %d..%d instances", reason, cfg.MinReplicas, cfg.MaxReplicas)
	}
	logger.InfoLogger("service %s: scaling from %d to %d instances: %s", svc, replicas, target, reason)
	c.lastAction[job.ID] = c.now()

	if target > replicas {
		for range target - replicas {
			if err := c.scaler.ScaleUp(ctx, job.ID); err != nil {
				logger.ErrorLogger("service %s: could not scale up: %v", svc, err)
				return
			}
		}
		return
	}
	for _, n := range newestInstances(job.Instances, replicas-target) {
		if err := c.scaler.ScaleDown(ctx, job.ID, n); err != nil {
			logger.ErrorLogger("service %s: could not remove instance %d: %v", svc, n, err)
			return
		}
	}
}

func anyPending(instances []resourceabstractor.Instance) bool {
	for _, inst := range instances {
		if pending[inst.Status] {
			return true
		}
	}
	return false
}

// clustersOf returns the clusters the instances run in, sorted.
func clustersOf(instances []resourceabstractor.Instance) []string {
	set := map[string]bool{}
	for _, inst := range instances {
		if inst.ClusterID != "" {
			set[inst.ClusterID] = true
		}
	}
	clusters := make([]string, 0, len(set))
	for cluster := range set {
		clusters = append(clusters, cluster)
	}
	sort.Strings(clusters)
	return clusters
}

// newestInstances returns the n highest instance numbers.
func newestInstances(instances []resourceabstractor.Instance, n int) []int {
	numbers := make([]int, 0, len(instances))
	for _, inst := range instances {
		numbers = append(numbers, inst.InstanceNumber)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(numbers)))
	return numbers[:min(n, len(numbers))]
}
