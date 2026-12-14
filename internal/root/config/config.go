// Package config holds the root autoscaler's configuration, which
// applications set in their SLA's 'extra' field.
package config

import (
	"encoding/json"
	"sync"

	"gonsoos/oakestra-autoscaler/internal/resourceabstractor"
	"gonsoos/oakestra-autoscaler/logger"
)

// Key is the key under which an application's SLA 'extra' field carries
// the autoscaler's configuration.
const Key = "io.oakestra.autoscaler"

// Config is the autoscaler's configuration, decoded from the JSON object an
// application sets under extra["io.oakestra.autoscaler"]. Fields the object
// leaves out keep their default value.
//
// TODO: placeholder until the real options are defined.
type Config struct {
	Placeholder string `json:"placeholder"`
}

// Default returns the configuration used when an application does not set one.
func Default() Config {
	return Config{Placeholder: "default"}
}

// All applications are assumed to request the same configuration, so the
// autoscaler keeps a single one, replaced whenever an application is created.
// It is set in pre_create, so an application whose creation fails afterwards
// has still set it.
var (
	mu     sync.RWMutex
	active = Default()
)

// Set replaces the active configuration.
func Set(c Config) {
	mu.Lock()
	defer mu.Unlock()
	active = c
}

// Current returns the active configuration.
func Current() Config {
	mu.RLock()
	defer mu.RUnlock()
	return active
}

// FromApplication returns the configuration the application sets under
// its 'extra' field, or the default configuration if it sets none.
func FromApplication(app *resourceabstractor.Application) Config {
	raw, ok := app.Extra[Key]
	if !ok {
		return Default()
	}

	cfg := Default()
	if err := json.Unmarshal(raw, &cfg); err != nil {
		logger.WarnLogger("application %s: invalid %s config, using default: %v", app.Name, Key, err)
		return Default()
	}
	return cfg
}
