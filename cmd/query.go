package main

import (
	"context"

	"gonsoos/oakestra-autoscaler/internal/env"
	"gonsoos/oakestra-autoscaler/internal/resourceabstractor"
)

// registerHooks subscribes the autoscaler's webhook endpoints synchronously to
// application creation and update: the resource abstractor sends the
// application document and waits for it to come back before storing it.
func registerHooks(ra *resourceabstractor.Client) error {
	// The base URL under which the resource abstractor reaches this autoscaler.
	self, err := env.Addr("AUTOSCALER_URL", "AUTOSCALER_PORT")
	if err != nil {
		return err
	}
	return ra.RegisterHooks(context.Background(),
		resourceabstractor.Hook{
			HookName:   "autoscaler_application_created",
			WebhookURL: self + appCreatePath,
			Entity:     resourceabstractor.EntityApplications,
			Events:     []string{resourceabstractor.EventPreCreate},
		},
		resourceabstractor.Hook{
			HookName:   "autoscaler_application_updated",
			WebhookURL: self + appUpdatePath,
			Entity:     resourceabstractor.EntityApplications,
			Events:     []string{resourceabstractor.EventPreUpdate},
		},
	)
}
