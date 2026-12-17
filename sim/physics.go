package sim

import "github.com/adarsh-kishore786/kintsugi/store"

// link identifies an undirected network link between two nodes.
type link struct {
	a int
	b int
}

func makeLink(a, b int) link {
	if a > b {
		a, b = b, a
	}
	return link{a: a, b: b}
}

const maxJitter int64 = 1

// linkBaseLatency returns the deterministic base latency for a link.
// Links involving node 0 use 2 ticks; link 1-2 uses 3 ticks.
func linkBaseLatency(from, to int) int64 {
	l := makeLink(from, to)
	if l.a == 1 && l.b == 2 {
		return 3
	}
	return 2
}

// Delay returns how many virtual ticks a message takes to propagate from
// one node to another: a per-link base latency plus seeded integer jitter.
func (s *Sim) Delay(from, to int) int64 {
	return linkBaseLatency(from, to) + s.rng.Int63n(maxJitter+1)
}

// applyFault updates simulator physics state and emits the corresponding
// physics trace entries. A crash is invisible to the store; a restart is the
// node's recovery hook and may produce store effects (for example recover).
func (s *Sim) applyFault(at int64, f *Fault) Trace {
	switch f.Kind {
	case "crash":
		s.crashed[f.Node] = true
		return Trace{CrashEntry{At: at, Node: f.Node}}
	case "restart":
		delete(s.crashed, f.Node)
		trace := Trace{RestartEntry{At: at, Node: f.Node}}
		effects := s.stepper.Step(store.RestartEvent{Node: f.Node})
		return append(trace, s.appendEffects(at, effects)...)
	case "partition":
		l := makeLink(f.A, f.B)
		s.partitioned[l] = true
		return Trace{PartitionEntry{At: at, A: f.A, B: f.B}}
	case "heal":
		delete(s.partitioned, makeLink(f.A, f.B))
		return Trace{HealEntry{At: at, A: f.A, B: f.B}}
	case "delay":
		l := makeLink(f.A, f.B)
		affected := s.queue.delayLink(l, f.Ticks)
		trace := make(Trace, 0, len(affected))
		for _, d := range affected {
			trace = append(trace, DelayEntry{
				At:    at,
				From:  d.from,
				To:    d.to,
				Ticks: f.Ticks,
			})
		}
		return trace
	case "drop":
		l := makeLink(f.A, f.B)
		affected := s.queue.dropLink(l)
		trace := make(Trace, 0, len(affected))
		for _, d := range affected {
			trace = append(trace, DropEntry{
				At:   at,
				From: d.from,
				To:   d.to,
			})
		}
		return trace
	case "duplicate":
		l := makeLink(f.A, f.B)
		s.queue.duplicateLink(l)
		return nil
	case "reorder":
		l := makeLink(f.A, f.B)
		s.queue.reorderLink(l)
		return nil
	default:
		return nil
	}
}
