package config

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"gonsoos/oakestra-autoscaler/internal/resourceabstractor"
)

type fakeLister struct {
	apps []resourceabstractor.Application
	err  error
}

func (f fakeLister) ListApplications(context.Context) ([]resourceabstractor.Application, error) {
	return f.apps, f.err
}

func stored(id, name, extra string) resourceabstractor.Application {
	a := resourceabstractor.Application{ID: id, UserID: "Admin", Name: name, Namespace: "test"}
	if extra != "" {
		a.Extra = map[string]json.RawMessage{Key: json.RawMessage(extra)}
	}
	return a
}

func TestSyncReplacesStore(t *testing.T) {
	s := NewStore(Defaults{MaxReplicas: 5})
	deleted := stored("id-old", "old", `{"web": {}}`)
	s.Replace([]resourceabstractor.Application{deleted}, time.Now())

	changed := stored("id-app", "app", `{"web": {"max_replicas": 2}}`)
	SyncOnce(context.Background(), fakeLister{apps: []resourceabstractor.Application{changed}}, s)

	if _, ok := s.Lookup(KeyOf(&deleted), "web"); ok {
		t.Error("deleted application still configured")
	}
	cfg, ok := s.Lookup(KeyOf(&changed), "web")
	if !ok || cfg.MaxReplicas != 2 {
		t.Errorf("got %+v, %v; want web with max_replicas 2", cfg, ok)
	}
	if key, ok := s.KeyByID("id-app"); !ok || key != KeyOf(&changed) {
		t.Errorf("KeyByID = %+v, %v", key, ok)
	}
}

func TestSyncKeepsApplicationsCreatedDuringListing(t *testing.T) {
	s := NewStore(Defaults{MaxReplicas: 5})
	listedAt := time.Now()
	created := stored("", "new", `{"web": {}}`) // pre_create: no ID yet
	s.Apply(&created)

	s.Replace(nil, listedAt) // listing taken before the application was stored

	if _, ok := s.Lookup(KeyOf(&created), "web"); !ok {
		t.Error("application created during the listing was dropped")
	}

	s.Replace(nil, time.Now()) // a later listing without it means it's gone
	if _, ok := s.Lookup(KeyOf(&created), "web"); ok {
		t.Error("application missing from a later listing was kept")
	}
}

func TestSyncKeepsStoreOnError(t *testing.T) {
	s := NewStore(Defaults{MaxReplicas: 5})
	a := stored("id", "app", `{"web": {}}`)
	s.Replace([]resourceabstractor.Application{a}, time.Now())

	SyncOnce(context.Background(), fakeLister{err: errors.New("down")}, s)

	if _, ok := s.Lookup(KeyOf(&a), "web"); !ok {
		t.Error("failed sync emptied the store")
	}
}
