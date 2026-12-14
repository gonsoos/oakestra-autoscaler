// Package scaling defines the scaling algorithms the root autoscaler runs.
//
// An algorithm names the metrics it needs. The root autoscaler asks every
// cluster that runs the service for them and passes the answers to Decide,
// which proposes how many instances to add or remove. Replica bounds and
// cooldowns are enforced by the caller, not by algorithms.
//
// To add an algorithm, implement Algorithm and Register it, typically from an
// init function. Applications select it by name in their SLA.
package scaling

import (
	"encoding/json"
	"fmt"
	"sort"
	"sync"

	"gonsoos/oakestra-autoscaler/internal/api"
	"gonsoos/oakestra-autoscaler/internal/root/config"
)

// Algorithm decides whether a service needs more or fewer instances.
type Algorithm interface {
	// Name is the name applications select the algorithm by.
	Name() string
	// Metrics returns the metrics the algorithm needs from every cluster that
	// runs the service, given the service's params from the SLA. ServiceID is
	// filled in by the caller. An error means the params are invalid.
	Metrics(params json.RawMessage) ([]api.MetricRequest, error)
	// Decide proposes a change of the service's number of instances.
	Decide(in Input) (Decision, error)
}

// Input is what an algorithm decides on.
type Input struct {
	Service Service
	// Config is the service's configuration from the SLA, including the
	// algorithm's params.
	Config config.ServiceConfig
	// Metrics holds the metrics the algorithm asked for, by cluster ID and
	// then by metric name. Clusters that could not answer are left out.
	Metrics map[string]map[string]api.MetricResponse
	// Unanswered lists the clusters that run the service but whose metrics
	// could not be fetched.
	Unanswered []string
}

// Service is the service an algorithm decides about.
type Service struct {
	ID   string
	Name string
	// Replicas is the service's current number of instances.
	Replicas int
}

// Decision is an algorithm's proposal.
type Decision struct {
	// Delta is the number of instances to add (positive) or remove (negative).
	Delta int
	// Reason explains the decision for the log.
	Reason string
}

var (
	mu         sync.RWMutex
	algorithms = map[string]Algorithm{}
)

// Register makes an algorithm available by its name. It panics if an
// algorithm of that name is already registered.
func Register(a Algorithm) {
	mu.Lock()
	defer mu.Unlock()
	if _, ok := algorithms[a.Name()]; ok {
		panic(fmt.Sprintf("scaling: algorithm %q registered twice", a.Name()))
	}
	algorithms[a.Name()] = a
}

// Get returns the algorithm registered under name.
func Get(name string) (Algorithm, bool) {
	mu.RLock()
	defer mu.RUnlock()
	a, ok := algorithms[name]
	return a, ok
}

// Names returns the names of all registered algorithms, sorted.
func Names() []string {
	mu.RLock()
	defer mu.RUnlock()
	names := make([]string, 0, len(algorithms))
	for name := range algorithms {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
