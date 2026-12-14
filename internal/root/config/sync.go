package config

import (
	"context"
	"time"

	"gonsoos/oakestra-autoscaler/internal/resourceabstractor"
	"gonsoos/oakestra-autoscaler/logger"
)

// ApplicationLister lists all applications, e.g. *resourceabstractor.Client.
type ApplicationLister interface {
	ListApplications(ctx context.Context) ([]resourceabstractor.Application, error)
}

// Sync rebuilds the store from all applications right away and then every
// interval, until ctx is done. The pre_create hook only sees new
// applications; syncing also picks up configuration changes to existing
// applications, removes deleted ones and restores the store after a restart.
func Sync(ctx context.Context, apps ApplicationLister, s *Store, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		SyncOnce(ctx, apps, s)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// SyncOnce rebuilds the store from all applications once.
func SyncOnce(ctx context.Context, apps ApplicationLister, s *Store) {
	listedAt := time.Now()
	list, err := apps.ListApplications(ctx)
	if err != nil {
		// Keep the current configuration: the resource abstractor may be
		// briefly unavailable.
		logger.WarnLogger("could not sync scaling config: %v", err)
		return
	}
	s.Replace(list, listedAt)
}
