package hooks

import (
	"context"

	"gonsoos/oakestra-autoscaler/internal/resourceabstractor"
)

// Register subscribes the webhook endpoints, reachable under selfURL,
// synchronously to application creation and update: the resource abstractor
// sends the application document and waits for it to come back before storing it.
func Register(ctx context.Context, ra *resourceabstractor.Client, selfURL string) error {
	return ra.RegisterHooks(ctx,
		resourceabstractor.Hook{
			HookName:   "autoscaler_application_created",
			WebhookURL: selfURL + AppCreatePath,
			Entity:     resourceabstractor.EntityApplications,
			Events:     []string{resourceabstractor.EventPreCreate},
		},
		resourceabstractor.Hook{
			HookName:   "autoscaler_application_updated",
			WebhookURL: selfURL + AppUpdatePath,
			Entity:     resourceabstractor.EntityApplications,
			Events:     []string{resourceabstractor.EventPreUpdate},
		},
	)
}
