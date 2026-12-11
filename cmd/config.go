package main

import (
	"encoding/json"
	"sync"

	"gonsoos/oakestra-autoscaler/logger"
)

// configKey is the key under which an application's SLA 'extra' field carries
// the autoscaler's configuration.
const configKey = "io.oakestra.autoscaler"

// Config is the autoscaler's configuration, decoded from the JSON object an
// application sets under extra["io.oakestra.autoscaler"]. Fields the object
// leaves out keep their default value.
//
// TODO: placeholder until the real options are defined.
type Config struct {
	Placeholder string `json:"placeholder"`
}

// DefaultConfig returns the configuration used when an application does not set one.
func DefaultConfig() Config {
	return Config{Placeholder: "default"}
}

// All applications are assumed to request the same configuration, so the
// autoscaler keeps a single one, replaced whenever an application is created.
// It is set in pre_create, so an application whose creation fails afterwards
// has still set it.
var (
	configMu     sync.RWMutex
	activeConfig = DefaultConfig()
)

func setConfig(c Config) {
	configMu.Lock()
	defer configMu.Unlock()
	activeConfig = c
}

func currentConfig() Config {
	configMu.RLock()
	defer configMu.RUnlock()
	return activeConfig
}

// configFromApplication returns the configuration the application sets under
// its 'extra' field, or the default configuration if it sets none.
func configFromApplication(app *application) Config {
	raw, ok := app.Extra[configKey]
	if !ok {
		return DefaultConfig()
	}

	cfg := DefaultConfig()
	if err := json.Unmarshal(raw, &cfg); err != nil {
		logger.WarnLogger("application %s: invalid %s config, using default: %v", app.Name, configKey, err)
		return DefaultConfig()
	}
	return cfg
}
