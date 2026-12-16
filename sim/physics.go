package sim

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

// Delay returns how many virtual ticks a message takes to propagate from
// one node to another.
//
// TODO(physics): replace the constant with per-link base latency, jitter,
// and active delay faults once the schedule can modify network physics.
func (s *Sim) Delay(from, to int) int64 {
	return 1
}

// applyFault updates simulator physics state and emits the corresponding
// physics trace entry.
func (s *Sim) applyFault(at int64, f *Fault) Entry {
	switch f.Kind {
	case "crash":
		s.crashed[f.Node] = true
		return Entry{At: at, Kind: "crash", Node: intPtr(f.Node)}
	case "restart":
		delete(s.crashed, f.Node)
		return Entry{At: at, Kind: "restart", Node: intPtr(f.Node)}
	case "partition":
		l := makeLink(f.A, f.B)
		s.partitioned[l] = true
		return Entry{At: at, Kind: "partition", A: intPtr(f.A), B: intPtr(f.B)}
	case "heal":
		delete(s.partitioned, makeLink(f.A, f.B))
		return Entry{At: at, Kind: "heal", A: intPtr(f.A), B: intPtr(f.B)}
	default:
		return Entry{At: at, Kind: f.Kind}
	}
}
