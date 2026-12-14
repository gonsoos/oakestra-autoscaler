package scaling

import (
	"encoding/json"
	"testing"

	"gonsoos/oakestra-autoscaler/internal/api"
)

type nopAlgorithm struct{ name string }

func (a nopAlgorithm) Name() string { return a.name }
func (nopAlgorithm) Metrics(json.RawMessage) ([]api.MetricRequest, error) {
	return nil, nil
}
func (nopAlgorithm) Decide(Input) (Decision, error) { return Decision{}, nil }

func TestRegistry(t *testing.T) {
	Register(nopAlgorithm{name: "test-nop"})

	if a, ok := Get("test-nop"); !ok || a.Name() != "test-nop" {
		t.Errorf("Get(test-nop) = %v, %v", a, ok)
	}
	if _, ok := Get("test-missing"); ok {
		t.Error("Get found an unregistered algorithm")
	}

	defer func() {
		if recover() == nil {
			t.Error("registering a name twice did not panic")
		}
	}()
	Register(nopAlgorithm{name: "test-nop"})
}
