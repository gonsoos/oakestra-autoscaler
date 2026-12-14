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

	err = hooks.Listen(os.Getenv("AUTOSCALER_PORT"), hooks.Handlers{
		OnCreate: func(app *resourceabstractor.Application) {
			cfg := config.FromApplication(app)
			config.Set(cfg)
			logger.InfoLogger("application %s being created, autoscaler config: %+v", app.Name, cfg)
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
