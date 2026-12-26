// Command root-autoscaler is the root-level component of the autoscaler
// plugin. It reads the services' scaling configuration from their SLAs, asks
// the cluster autoscalers for metrics and scales services through the System
// Manager.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"gonsoos/oakestra-autoscaler/internal/env"
	"gonsoos/oakestra-autoscaler/internal/resourceabstractor"
	"gonsoos/oakestra-autoscaler/internal/root/clusters"
	"gonsoos/oakestra-autoscaler/internal/root/config"
	"gonsoos/oakestra-autoscaler/internal/root/controller"
	"gonsoos/oakestra-autoscaler/internal/root/hooks"
	"gonsoos/oakestra-autoscaler/internal/root/systemmanager"
	"gonsoos/oakestra-autoscaler/logger"
)

// settings are the root autoscaler's env vars, see the README.
type settings struct {
	selfURL, port      string
	clusterPort        string
	clusterAddrs       map[string]string
	maxReplicas        int
	syncInterval       time.Duration
	scalingInterval    time.Duration
	cooldown           time.Duration
	registerRetryDelay time.Duration
}

func readSettings() (settings, error) {
	var s settings
	var err error
	// The base URL under which the resource abstractor reaches this autoscaler.
	if s.selfURL, err = env.Addr("AUTOSCALER_URL", "AUTOSCALER_PORT"); err != nil {
		return s, err
	}
	s.port = os.Getenv("AUTOSCALER_PORT")
	s.clusterPort = env.String("CLUSTER_AUTOSCALER_PORT", "10006")
	if s.clusterAddrs, err = clusters.ParseAddrs(os.Getenv("CLUSTER_AUTOSCALER_ADDRS")); err != nil {
		return s, fmt.Errorf("CLUSTER_AUTOSCALER_ADDRS: %w", err)
	}
	if s.maxReplicas, err = env.Int("DEFAULT_MAX_REPLICAS", 5); err != nil {
		return s, err
	}
	if s.syncInterval, err = env.Duration("SLA_SYNC_INTERVAL", 30*time.Second); err != nil {
		return s, err
	}
	if s.scalingInterval, err = env.Duration("SCALING_INTERVAL", 15*time.Second); err != nil {
		return s, err
	}
	if s.cooldown, err = env.Duration("SCALE_COOLDOWN", time.Minute); err != nil {
		return s, err
	}
	s.registerRetryDelay = 15 * time.Second
	return s, nil
}

func main() {
	if os.Getenv("DEBUG") != "" {
		logger.Init(true)
	}
	s, err := readSettings()
	if err != nil {
		log.Fatal(err)
	}
	ra, err := resourceabstractor.FromEnv()
	if err != nil {
		log.Fatal(err)
	}
	sm, err := systemmanager.FromEnv()
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()

	store := config.NewStore(config.Defaults{MaxReplicas: s.maxReplicas})
	go config.Sync(ctx, ra, store, s.syncInterval)

	err = hooks.Listen(s.port, hooks.Handlers{
		OnCreate: func(app *resourceabstractor.Application) {
			services := store.Apply(app)
			logger.InfoLogger("application %s being created, scaling config: %+v", app.Name, services)
		},
	})
	if err != nil {
		log.Fatal(err)
	}
	// Retry: the resource abstractor may not be up yet.
	for {
		err := hooks.Register(ctx, ra, s.selfURL)
		if err == nil {
			break
		}
		log.Print(err)
		time.Sleep(s.registerRetryDelay)
	}

	logger.InfoLogger("root autoscaler running, scaling every %s", s.scalingInterval)
	ctrl := controller.New(ra, store, clusters.New(ra, s.clusterPort, s.clusterAddrs), sm, s.cooldown)
	ctrl.Run(ctx, s.scalingInterval)
}
