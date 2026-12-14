// Package config holds the root autoscaler's per-service configuration, which
// applications set in their SLA's 'extra' field:
//
//	"extra": {"io.oakestra.autoscaler": {
//	  "web": {"algorithm": "cpu-threshold", "min_replicas": 1, "max_replicas": 4,
//	          "params": {"scale_up": 80, "scale_down": 40}},
//	  "worker": {}
//	}}
//
// Keys are microservice names. Only listed services are scaled; every field
// of a service's entry is optional.
package config

import (
	"bytes"
	"encoding/json"
	"fmt"

	"gonsoos/oakestra-autoscaler/internal/resourceabstractor"
	"gonsoos/oakestra-autoscaler/logger"
)

// Key is the key under which an application's SLA 'extra' field carries
// the autoscaler's configuration.
const Key = "io.oakestra.autoscaler"

// DefaultAlgorithm scales services whose entry names no algorithm.
const DefaultAlgorithm = "cpu-threshold"

// ServiceConfig is how one service is scaled.
type ServiceConfig struct {
	// Algorithm names the scaling algorithm.
	Algorithm string `json:"algorithm"`
	// MinReplicas and MaxReplicas bound the number of instances the
	// autoscaler scales the service to.
	MinReplicas int `json:"min_replicas"`
	MaxReplicas int `json:"max_replicas"`
	// Params are passed to the algorithm as they are.
	Params json.RawMessage `json:"params,omitempty"`
}

// Defaults fill in what a service's entry leaves out.
type Defaults struct {
	MaxReplicas int
}

// AppKey identifies an application the way Oakestra's System Manager does: an
// owner's application names are unique per namespace. The application's ID
// can't be used because it doesn't exist yet when its pre_create hook runs.
type AppKey struct {
	UserID, Name, Namespace string
}

// KeyOf returns the key of app.
func KeyOf(app *resourceabstractor.Application) AppKey {
	return AppKey{UserID: app.UserID, Name: app.Name, Namespace: app.Namespace}
}

// Parse returns the service configurations app sets under its 'extra' field,
// keyed by microservice name, or nil if it sets none. Invalid entries are
// logged and left out.
func Parse(app *resourceabstractor.Application, d Defaults) map[string]ServiceConfig {
	raw, ok := app.Extra[Key]
	if !ok {
		return nil
	}

	var entries map[string]json.RawMessage
	if err := json.Unmarshal(raw, &entries); err != nil {
		logger.WarnLogger("application %s: invalid %s config: %v", app.Name, Key, err)
		return nil
	}

	services := make(map[string]ServiceConfig, len(entries))
	for name, entry := range entries {
		cfg, err := parseService(entry, d)
		if err != nil {
			logger.WarnLogger("application %s: service %s: invalid %s config, not scaling it: %v",
				app.Name, name, Key, err)
			continue
		}
		services[name] = cfg
	}
	return services
}

func parseService(raw json.RawMessage, d Defaults) (ServiceConfig, error) {
	var cfg ServiceConfig
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return ServiceConfig{}, err
	}

	if cfg.Algorithm == "" {
		cfg.Algorithm = DefaultAlgorithm
	}
	if cfg.MinReplicas == 0 {
		cfg.MinReplicas = 1
	}
	if cfg.MaxReplicas == 0 {
		cfg.MaxReplicas = max(d.MaxReplicas, cfg.MinReplicas)
	}

	if cfg.MinReplicas < 1 {
		return ServiceConfig{}, fmt.Errorf("min_replicas must be at least 1, got %d", cfg.MinReplicas)
	}
	if cfg.MaxReplicas < cfg.MinReplicas {
		return ServiceConfig{}, fmt.Errorf("max_replicas %d is less than min_replicas %d",
			cfg.MaxReplicas, cfg.MinReplicas)
	}
	return cfg, nil
}
