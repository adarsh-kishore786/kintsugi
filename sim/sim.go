// Package sim implements the deterministic simulator's environment.
//
// The simulator owns every physical fact: virtual time, network links,
// latency, faults, delivery, drops, and delays. The store under test owns
// every protocol decision. The schedule is the input; the trace is the
// output.
package sim

import (
	"math/rand"
	"sort"

	"github.com/adarsh-kishore786/kintsugi/store"
)

// Stepper is the minimal seam the simulator needs from the store. The
// real store implements it; tests can substitute a fake to probe the
// boundary between store effects and simulator physics.
type Stepper interface {
	Step(store.Event) []store.Effect
}

// Sim holds the deterministic testing environment for one run.
type Sim struct {
	Schedule    Schedule
	Cluster     *store.Cluster
	stepper     Stepper
	crashed     map[int]bool
	partitioned map[link]bool

	// rng is the simulator's sole source of randomness. It is seeded from
	// Schedule.Seed and is never exposed to the store.
	rng *rand.Rand
}

// New creates a simulation environment and its n-node cluster from a
// schedule.
// The seed should be supplied by the schedule and hence by the cmd
// tool that generates the schedule
func New(schedule Schedule) *Sim {
	n := schedule.Nodes
	if n < 1 {
		n = 1
	}

	return NewWithStepper(schedule, store.New(n))
}

// NewWithStepper creates a simulation environment driven by a custom
// Stepper. The default New uses the real store cluster; this seam exists
// so tests can verify that store-authored physics is impossible.
func NewWithStepper(schedule Schedule, st Stepper) *Sim {
	n := schedule.Nodes
	if n < 1 {
		n = 1
	}

	return &Sim{
		Schedule:    schedule,
		Cluster:     store.New(n),
		stepper:     st,
		crashed:     make(map[int]bool),
		partitioned: make(map[link]bool),
		rng:         rand.New(rand.NewSource(schedule.Seed)),
	}
}

// Load creates a simulation environment from a schedule file.
func Load(path string) (*Sim, error) {
	schedule, err := LoadSchedule(path)
	if err != nil {
		return nil, err
	}
	return New(schedule), nil
}

// Run executes the schedule against the cluster and returns the trace.
// Same schedule + same store code must produce a byte-identical trace.
func Run(schedule Schedule) Trace {
	return New(schedule).Run()
}

// Run executes this simulation's schedule against its cluster.
func (s *Sim) Run() Trace {
	events := make([]Event, len(s.Schedule.Events))
	copy(events, s.Schedule.Events)
	sort.SliceStable(events, func(i, j int) bool {
		return events[i].At < events[j].At
	})

	trace := make(Trace, 0, len(events))
	for _, event := range events {
		if event.Fault != nil {
			trace = append(trace, s.applyFault(event.At, event.Fault))
		}
		if event.Op != nil {
			trace = append(trace, s.stepOp(event.At, event.Op)...)
		}
	}
	return trace
}

// stepOp drives the store through one client operation and translates its
// emitted effects into trace entries.
func (s *Sim) stepOp(at int64, op *Op) Trace {
	effects := s.stepper.Step(store.Event{
		Kind:   op.Kind,
		Node:   op.To,
		Op:     op.ID,
		Client: op.Client,
		Key:    op.Key,
		Value:  op.Value,
	})

	trace := make(Trace, 0, len(effects))
	for _, effect := range effects {
		entry, ok := effectToEntry(at, effect)
		if !ok {
			continue
		}
		trace = append(trace, entry)
	}
	return trace
}
