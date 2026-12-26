// Package metrics computes the metrics the root autoscaler asks a cluster
// autoscaler for, from the cluster resource abstractor's job documents.
//
// To add a metric, implement Calculator and Register it, typically from an
// init function. The root autoscaler's algorithms request it by name.
package metrics

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"

	"gonsoos/oakestra-autoscaler/internal/resourceabstractor"
)

// Errors calculators return, mapped to statuses by the metrics API.
var (
	// ErrInvalidParams means the request's params can't be used.
	ErrInvalidParams = errors.New("invalid params")
	// ErrNoInstances means the service has no running instances in the cluster.
	ErrNoInstances = errors.New("no running instances")
	// ErrNoData means the service's instances haven't reported the metric yet.
	ErrNoData = errors.New("no data")
)

// Calculator computes one metric of a service.
type Calculator interface {
	// Name is the name the root autoscaler requests the metric by.
	Name() string
	// Calculate computes the metric over the job's instances in this cluster.
	Calculate(in Input) (Result, error)
}

// Input is what a calculator computes a metric from.
type Input struct {
	// Job is the service's job document in this cluster.
	Job *resourceabstractor.Job
	// Workers holds the workers of the job's running instances by ID. A
	// worker the resource abstractor doesn't know is missing.
	Workers map[string]resourceabstractor.Worker
	// Params are the request's params, passed as they are.
	Params json.RawMessage
}

// Result is a computed metric.
type Result struct {
	Value float64
	// Instances is the number of instances the value was computed from.
	Instances int
}

var (
	mu          sync.RWMutex
	calculators = map[string]Calculator{}
)

// Register makes a calculator available by its name. It panics if a
// calculator of that name is already registered.
func Register(c Calculator) {
	mu.Lock()
	defer mu.Unlock()
	if _, ok := calculators[c.Name()]; ok {
		panic(fmt.Sprintf("metrics: calculator %q registered twice", c.Name()))
	}
	calculators[c.Name()] = c
}

// Get returns the calculator registered under name.
func Get(name string) (Calculator, bool) {
	mu.RLock()
	defer mu.RUnlock()
	c, ok := calculators[name]
	return c, ok
}

// Names returns the names of all registered calculators, sorted.
func Names() []string {
	mu.RLock()
	defer mu.RUnlock()
	names := make([]string, 0, len(calculators))
	for name := range calculators {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
