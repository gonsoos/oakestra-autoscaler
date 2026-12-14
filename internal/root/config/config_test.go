package config

import (
	"encoding/json"
	"testing"

	"gonsoos/oakestra-autoscaler/internal/resourceabstractor"
)

func app(extra string) *resourceabstractor.Application {
	a := &resourceabstractor.Application{UserID: "Admin", Name: "app", Namespace: "test"}
	if extra != "" {
		a.Extra = map[string]json.RawMessage{Key: json.RawMessage(extra)}
	}
	return a
}

func TestParse(t *testing.T) {
	d := Defaults{MaxReplicas: 5}
	services := Parse(app(`{
		"web":     {"algorithm": "custom", "min_replicas": 2, "max_replicas": 4, "params": {"x": 1}},
		"worker":  {},
		"bigmin":  {"min_replicas": 7},
		"badmin":  {"min_replicas": -1},
		"badmax":  {"min_replicas": 3, "max_replicas": 2},
		"typo":    {"max_replica": 3},
		"notobj":  "cpu-threshold"
	}`), d)

	want := map[string]ServiceConfig{
		"web":    {Algorithm: "custom", MinReplicas: 2, MaxReplicas: 4, Params: json.RawMessage(`{"x": 1}`)},
		"worker": {Algorithm: DefaultAlgorithm, MinReplicas: 1, MaxReplicas: 5},
		"bigmin": {Algorithm: DefaultAlgorithm, MinReplicas: 7, MaxReplicas: 7},
	}
	if len(services) != len(want) {
		t.Fatalf("got services %v, want %v", keys(services), keys(want))
	}
	for name, w := range want {
		g, ok := services[name]
		if !ok {
			t.Errorf("%s: missing", name)
			continue
		}
		if g.Algorithm != w.Algorithm || g.MinReplicas != w.MinReplicas || g.MaxReplicas != w.MaxReplicas ||
			string(g.Params) != string(w.Params) {
			t.Errorf("%s: got %+v, want %+v", name, g, w)
		}
	}
}

func TestParseWithoutConfig(t *testing.T) {
	if got := Parse(app(""), Defaults{MaxReplicas: 5}); got != nil {
		t.Errorf("no key: got %v, want nil", got)
	}
	if got := Parse(app(`"not an object"`), Defaults{MaxReplicas: 5}); got != nil {
		t.Errorf("invalid value: got %v, want nil", got)
	}
}

func TestStore(t *testing.T) {
	s := NewStore(Defaults{MaxReplicas: 5})
	a := app(`{"web": {}}`)
	s.Apply(a)

	if _, ok := s.Lookup(KeyOf(a), "web"); !ok {
		t.Error("web not found after Apply")
	}
	if _, ok := s.Lookup(KeyOf(a), "db"); ok {
		t.Error("unlisted service found")
	}
	other := KeyOf(a)
	other.UserID = "someone-else"
	if _, ok := s.Lookup(other, "web"); ok {
		t.Error("service found under another owner's application")
	}

	s.Apply(app(""))
	if _, ok := s.Lookup(KeyOf(a), "web"); ok {
		t.Error("web still found after its application dropped the config")
	}
}

func keys(m map[string]ServiceConfig) []string {
	var k []string
	for name := range m {
		k = append(k, name)
	}
	return k
}
