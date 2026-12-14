package resourceabstractor

import (
	"context"
	"encoding/json"
	"net/http"
)

// Application is the part of an application document the autoscaler uses.
// Extra holds the SLA's per-addon metadata, keyed by addon name.
type Application struct {
	ID        string                     `json:"_id"` // empty in pre_create: the application isn't stored yet
	UserID    string                     `json:"userId"`
	Name      string                     `json:"application_name"`
	Namespace string                     `json:"application_namespace"`
	Extra     map[string]json.RawMessage `json:"extra"`
}

// ListApplications returns the applications of all users.
func (c *Client) ListApplications(ctx context.Context) ([]Application, error) {
	var apps []Application
	if err := c.call(ctx, http.MethodGet, "/api/v1/applications/", nil, &apps, http.StatusOK); err != nil {
		return nil, err
	}
	return apps, nil
}
