// Package sim implements the deterministic simulator's environment.
//
// The simulator owns every physical fact: virtual time, network links,
// latency, faults, delivery, drops, and delays. The store under test owns
// every protocol decision. The schedule is the input; the trace is the
// output.
package sim

import (
	"math/rand"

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
	newStepper  func() Stepper
	stepper     Stepper
	crashed     map[int]bool
	partitioned map[link]bool
	queue       *eventQueue

	// MaxEvents bounds one Run. Zero means use MaxProcessedEvents.
	MaxEvents int

	// Truncated reports whether the last Run stopped at MaxEvents with
	// events still left in the queue.
	Truncated bool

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
	schedule.Nodes = n

	return NewWithStepper(schedule, func() Stepper {
		return store.New(n)
	})
}

// NewWithStepper creates a simulation environment driven by a custom
// stepper factory. Each Run calls newStepper to obtain a fresh store, so
// repeated runs start from a clean slate. The default New uses the real
// store cluster; this seam exists so tests can substitute fake steppers.
func NewWithStepper(schedule Schedule, newStepper func() Stepper) *Sim {
	n := schedule.Nodes
	if n < 1 {
		n = 1
	}
	schedule.Nodes = n
	if newStepper == nil {
		newStepper = func() Stepper {
			return store.New(n)
		}
	}

	return &Sim{
		Schedule:    schedule,
		newStepper:  newStepper,
		crashed:     make(map[int]bool),
		partitioned: make(map[link]bool),
		queue:       &eventQueue{},
		MaxEvents:   MaxProcessedEvents,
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

// MaxProcessedEvents bounds one Run so a store that keeps generating
// messages forever cannot hang the simulator.
const MaxProcessedEvents = 10_000

// Run executes this simulation's schedule against its cluster.
func (s *Sim) Run() Trace {
	s.queue = &eventQueue{}
	s.crashed = make(map[int]bool)
	s.partitioned = make(map[link]bool)
	s.rng = rand.New(rand.NewSource(s.Schedule.Seed))
	s.stepper = s.newStepper()
	s.Truncated = false
	for _, ev := range s.Schedule.Events {
		s.queue.push(queuedEvent{at: ev.At, op: ev.Op, fault: ev.Fault})
	}

	limit := s.MaxEvents
	if limit <= 0 {
		limit = MaxProcessedEvents
	}

	trace := make(Trace, 0, len(s.Schedule.Events))
	processed := 0
	for !s.queue.empty() {
		if processed >= limit {
			s.Truncated = true
			break
		}
		processed++
		ev := s.queue.pop()
		if ev.fault != nil {
			trace = append(trace, s.applyFault(ev.at, ev.fault)...)
		}
		if ev.op != nil {
			trace = append(trace, s.stepOp(ev.at, ev.op)...)
		}
		if ev.delivery != nil {
			trace = append(trace, s.deliverMessage(ev.at, ev.delivery)...)
		}
	}
	return trace
}

// stepOp drives the store through one client operation and translates its
// emitted effects into trace entries. A client op addressed to a crashed
// node never reaches the store; the simulator records a loud rejection.
func (s *Sim) stepOp(at int64, op *Op) Trace {
	if s.crashed[op.To] {
		return s.appendEffects(at, []store.Effect{store.Reject{
			Node:   op.To,
			Op:     op.ID,
			Reason: "node crashed",
		}})
	}

	event, ok := eventFromOp(op)
	if !ok {
		return s.appendEffects(at, []store.Effect{store.Reject{
			Node:   op.To,
			Op:     op.ID,
			Reason: "unknown op",
		}})
	}
	effects := s.stepper.Step(event)
	return s.appendEffects(at, effects)
}

// eventFromOp converts a scheduled client operation into its typed store event.
func eventFromOp(op *Op) (store.Event, bool) {
	switch op.Kind {
	case "put":
		return store.PutEvent{
			Node:   op.To,
			Op:     op.ID,
			Client: op.Client,
			Key:    op.Key,
			Value:  op.Value,
		}, true
	case "get":
		return store.GetEvent{
			Node:   op.To,
			Op:     op.ID,
			Client: op.Client,
			Key:    op.Key,
		}, true
	case "delete":
		return store.DeleteEvent{
			Node:   op.To,
			Op:     op.ID,
			Client: op.Client,
			Key:    op.Key,
		}, true
	default:
		return nil, false
	}
}

// deliverMessage applies physics to one in-flight message and, if it is
// deliverable, feeds the delivery event back into the store.
func (s *Sim) deliverMessage(at int64, d *delivery) Trace {
	if s.crashed[d.from] || s.crashed[d.to] || s.partitioned[makeLink(d.from, d.to)] {
		return Trace{DropEntry{At: at, From: d.from, To: d.to}}
	}

	trace := Trace{DeliverEntry{At: at, From: d.from, To: d.to}}
	effects := s.stepper.Step(store.DeliverEvent{
		Node: d.to,
		From: d.from,
		To:   d.to,
		Op:   opFromMsg(d.msg),
		Msg:  d.msg,
	})
	return append(trace, s.appendEffects(at, effects)...)
}

// appendEffects translates store effects into trace entries and schedules
// network deliveries for send effects.
func (s *Sim) appendEffects(at int64, effects []store.Effect) Trace {
	trace := make(Trace, 0, len(effects))
	for _, effect := range effects {
		entry, ok := effectToEntry(at, effect)
		if !ok {
			continue
		}
		trace = append(trace, entry)

		if from, to, msg, ok := sendFields(effect); ok {
			s.queue.push(queuedEvent{
				at: at + s.Delay(from, to),
				delivery: &delivery{
					from: from,
					to:   to,
					msg:  copyMsg(msg),
				},
			})
		}
	}
	return trace
}

// opFromMsg extracts the operation id from a message payload, if present.
func opFromMsg(msg map[string]any) int {
	switch v := msg["op"].(type) {
	case int:
		return v
	case float64:
		return int(v)
	}
	return 0
}
