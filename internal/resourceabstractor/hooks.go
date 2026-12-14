package resourceabstractor

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// Hook entities and events, see resource-abstractor/db/hooks_db.py.
const (
	EntityApplications = "applications"

	// Synchronous events: the resource abstractor sends the document and stores
	// whatever JSON the webhook returns.
	EventPreCreate = "pre_create"
	EventPreUpdate = "pre_update"
)

// Hook is a resource abstractor hook, see
// https://oakestra.io/docs/manuals/extending-oakestra/hooks/
type Hook struct {
	ID         string   `json:"_id,omitempty"`
	HookName   string   `json:"hook_name"`
	WebhookURL string   `json:"webhook_url"`
	Entity     string   `json:"entity"`
	Events     []string `json:"events"`
}

// RegisterHooks creates the given hooks. Hooks are stored by the resource
// abstractor and outlive restarts, so an existing hook with the same name is
// updated instead of duplicated.
func (c *Client) RegisterHooks(ctx context.Context, hooks ...Hook) error {
	var existing []Hook
	if err := c.call(ctx, http.MethodGet, "/api/v1/hooks/", nil, &existing, http.StatusOK); err != nil {
		return fmt.Errorf("could not list hooks: %w", err)
	}
	ids := make(map[string]string, len(existing))
	for _, h := range existing {
		ids[h.HookName] = h.ID
	}

	for _, h := range hooks {
		h.ID = ""
		var err error
		if id, ok := ids[h.HookName]; ok {
			err = c.call(ctx, http.MethodPatch, "/api/v1/hooks/"+url.PathEscape(id), h, nil, http.StatusOK)
		} else {
			err = c.call(ctx, http.MethodPost, "/api/v1/hooks/", h, nil, http.StatusCreated)
		}
		if err != nil {
			return fmt.Errorf("could not register hook %s: %w", h.HookName, err)
		}
	}
	return nil
}
