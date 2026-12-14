// Command root-autoscaler is the root-level component of the autoscaler plugin.
package main

import (
	"context"
	"log"
	"os"
	"time"

	"gonsoos/oakestra-autoscaler/internal/env"
	"gonsoos/oakestra-autoscaler/internal/resourceabstractor"
	"gonsoos/oakestra-autoscaler/internal/root/config"
	"gonsoos/oakestra-autoscaler/internal/root/hooks"
	"gonsoos/oakestra-autoscaler/logger"
)

const queryInterval = 15 * time.Second

func main() {
	ra, err := resourceabstractor.FromEnv()
	if err != nil {
		log.Fatal(err)
	}
	// The base URL under which the resource abstractor reaches this autoscaler.
	self, err := env.Addr("AUTOSCALER_URL", "AUTOSCALER_PORT")
	if err != nil {
		log.Fatal(err)
	}

	maxReplicas, err := env.Int("DEFAULT_MAX_REPLICAS", 5)
	if err != nil {
		log.Fatal(err)
	}
	syncInterval, err := env.Duration("SLA_SYNC_INTERVAL", 30*time.Second)
	if err != nil {
		log.Fatal(err)
	}
	store := config.NewStore(config.Defaults{MaxReplicas: maxReplicas})
	go config.Sync(context.Background(), ra, store, syncInterval)

	err = hooks.Listen(os.Getenv("AUTOSCALER_PORT"), hooks.Handlers{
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
		err := hooks.Register(context.Background(), ra, self)
		if err == nil {
			break
		}
		log.Print(err)
		time.Sleep(queryInterval)
	}

	ticker := time.NewTicker(queryInterval)
	defer ticker.Stop()

	var count time.Duration
	for ; true; <-ticker.C {
		count += queryInterval
		if count >= time.Minute {
			break
		}
	}
}
