package resourceabstractor

import "encoding/json"

// Application is the part of an application document the autoscaler uses.
// Extra holds the SLA's per-addon metadata, keyed by addon name.
type Application struct {
	ID    string                     `json:"_id"` // empty in pre_create: the application isn't stored yet
	Name  string                     `json:"application_name"`
	Extra map[string]json.RawMessage `json:"extra"`
}
