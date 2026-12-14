package config

import (
	"sync"

	"gonsoos/oakestra-autoscaler/internal/resourceabstractor"
)

// Store holds the service configurations of all applications. It is safe for
// concurrent use.
type Store struct {
	defaults Defaults

	mu   sync.RWMutex
	apps map[AppKey]map[string]ServiceConfig
}

// NewStore returns an empty store that fills in d for what entries leave out.
func NewStore(d Defaults) *Store {
	return &Store{defaults: d, apps: map[AppKey]map[string]ServiceConfig{}}
}

// Apply replaces the configuration of app with what its 'extra' field sets,
// and returns it. An application that sets none is removed.
func (s *Store) Apply(app *resourceabstractor.Application) map[string]ServiceConfig {
	services := Parse(app, s.defaults)
	key := KeyOf(app)

	s.mu.Lock()
	defer s.mu.Unlock()
	if len(services) == 0 {
		delete(s.apps, key)
	} else {
		s.apps[key] = services
	}
	return services
}

// Lookup returns the configuration of the named service of the application
// with key app. ok is false if the service isn't to be scaled.
func (s *Store) Lookup(app AppKey, service string) (cfg ServiceConfig, ok bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cfg, ok = s.apps[app][service]
	return cfg, ok
}
