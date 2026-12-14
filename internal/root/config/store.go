package config

import (
	"sync"
	"time"

	"gonsoos/oakestra-autoscaler/internal/resourceabstractor"
)

// Store holds the service configurations of all applications. It is safe for
// concurrent use.
type Store struct {
	defaults Defaults

	mu   sync.RWMutex
	apps map[AppKey]map[string]ServiceConfig
	// applied records when Apply last changed an application, so a sync
	// listing taken before doesn't undo it.
	applied map[AppKey]time.Time
	// byID maps stored applications' IDs to their keys.
	byID map[string]AppKey
}

// NewStore returns an empty store that fills in d for what entries leave out.
func NewStore(d Defaults) *Store {
	return &Store{
		defaults: d,
		apps:     map[AppKey]map[string]ServiceConfig{},
		applied:  map[AppKey]time.Time{},
		byID:     map[string]AppKey{},
	}
}

// Apply replaces the configuration of app with what its 'extra' field sets,
// and returns it. An application that sets none is removed.
func (s *Store) Apply(app *resourceabstractor.Application) map[string]ServiceConfig {
	services := Parse(app, s.defaults)
	key := KeyOf(app)

	s.mu.Lock()
	defer s.mu.Unlock()
	s.set(key, services)
	s.applied[key] = time.Now()
	if app.ID != "" {
		s.byID[app.ID] = key
	}
	return services
}

// Replace rebuilds the store from apps, a listing of all applications taken
// at listedAt. Applications applied after listedAt are kept as they are.
func (s *Store) Replace(apps []resourceabstractor.Application, listedAt time.Time) {
	listed := make(map[AppKey]map[string]ServiceConfig, len(apps))
	byID := make(map[string]AppKey, len(apps))
	for i := range apps {
		key := KeyOf(&apps[i])
		listed[key] = Parse(&apps[i], s.defaults)
		byID[apps[i].ID] = key
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for key, at := range s.applied {
		if at.After(listedAt) {
			listed[key] = s.apps[key]
		} else {
			delete(s.applied, key)
		}
	}
	s.apps = map[AppKey]map[string]ServiceConfig{}
	for key, services := range listed {
		s.set(key, services)
	}
	s.byID = byID
}

func (s *Store) set(key AppKey, services map[string]ServiceConfig) {
	if len(services) == 0 {
		delete(s.apps, key)
	} else {
		s.apps[key] = services
	}
}

// Lookup returns the configuration of the named service of the application
// with key app. ok is false if the service isn't to be scaled.
func (s *Store) Lookup(app AppKey, service string) (cfg ServiceConfig, ok bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cfg, ok = s.apps[app][service]
	return cfg, ok
}

// KeyByID returns the key of the stored application with the given ID. ok is
// false until a sync has seen the application.
func (s *Store) KeyByID(appID string) (key AppKey, ok bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	key, ok = s.byID[appID]
	return key, ok
}
