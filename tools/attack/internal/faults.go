package internal

import (
	"fmt"

	"github.com/adarsh-kishore786/kintsugi/sim"
)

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

// FaultIssue is one fault-legality failure.
type FaultIssue struct {
	Code   string
	Detail string
}

// FaultTracker holds node and link state for one schedule.
type FaultTracker struct {
	up          []bool
	partitioned map[link]bool
}

// NewFaultTracker starts with all nodes up and all links healthy.
func NewFaultTracker(nodes int) *FaultTracker {
	up := make([]bool, nodes)
	for i := range up {
		up[i] = true
	}
	return &FaultTracker{
		up:          up,
		partitioned: make(map[link]bool),
	}
}

// FaultActive reports whether any node is down or any link is partitioned.
func (t *FaultTracker) FaultActive() bool {
	for _, up := range t.up {
		if !up {
			return true
		}
	}
	return len(t.partitioned) > 0
}

func (t *FaultTracker) check(f sim.Fault) *FaultIssue {
	n := len(t.up)
	switch f.Kind {
	case "crash":
		if f.Node < 0 || f.Node >= n {
			return &FaultIssue{"fault_node_out_of_range", fmt.Sprintf("crash node %d outside [0,%d)", f.Node, n)}
		}
		if !t.up[f.Node] {
			return &FaultIssue{"fault_crash_node_down", fmt.Sprintf("crash node %d is already down", f.Node)}
		}
	case "restart":
		if f.Node < 0 || f.Node >= n {
			return &FaultIssue{"fault_node_out_of_range", fmt.Sprintf("restart node %d outside [0,%d)", f.Node, n)}
		}
		if t.up[f.Node] {
			return &FaultIssue{"fault_restart_node_up", fmt.Sprintf("restart node %d is already up", f.Node)}
		}
	case "partition":
		if f.A < 0 || f.A >= n || f.B < 0 || f.B >= n || f.A == f.B {
			return &FaultIssue{"fault_invalid_link", fmt.Sprintf("partition needs distinct nodes in [0,%d), got %d,%d", n, f.A, f.B)}
		}
		if t.partitioned[makeLink(f.A, f.B)] {
			return &FaultIssue{"fault_partition_link_already_partitioned", fmt.Sprintf("link %d-%d is already partitioned", f.A, f.B)}
		}
	case "heal":
		if f.A < 0 || f.A >= n || f.B < 0 || f.B >= n || f.A == f.B {
			return &FaultIssue{"fault_invalid_link", fmt.Sprintf("heal needs distinct nodes in [0,%d), got %d,%d", n, f.A, f.B)}
		}
		if !t.partitioned[makeLink(f.A, f.B)] {
			return &FaultIssue{"fault_heal_link_healthy", fmt.Sprintf("link %d-%d is not partitioned", f.A, f.B)}
		}
	case "delay":
		if f.A < 0 || f.A >= n || f.B < 0 || f.B >= n || f.A == f.B {
			return &FaultIssue{"fault_invalid_link", fmt.Sprintf("delay needs distinct nodes in [0,%d), got %d,%d", n, f.A, f.B)}
		}
		if f.Ticks <= 0 {
			return &FaultIssue{"fault_delay_ticks_nonpositive", fmt.Sprintf("delay ticks must be > 0, got %d", f.Ticks)}
		}
	case "drop", "duplicate", "reorder":
		if f.A < 0 || f.A >= n || f.B < 0 || f.B >= n || f.A == f.B {
			return &FaultIssue{"fault_invalid_link", fmt.Sprintf("%s needs distinct nodes in [0,%d), got %d,%d", f.Kind, n, f.A, f.B)}
		}
	default:
		return &FaultIssue{"fault_kind_invalid", fmt.Sprintf("unknown fault kind %q", f.Kind)}
	}
	return nil
}

// CanApply reports whether applying f would be a legal state transition.
func (t *FaultTracker) CanApply(f sim.Fault) bool {
	return t.check(f) == nil
}

// Apply validates f and updates tracker state. Invalid faults do not
// mutate the tracker and return the reason.
func (t *FaultTracker) Apply(f sim.Fault) *FaultIssue {
	if issue := t.check(f); issue != nil {
		return issue
	}
	switch f.Kind {
	case "crash":
		t.up[f.Node] = false
	case "restart":
		t.up[f.Node] = true
	case "partition":
		t.partitioned[makeLink(f.A, f.B)] = true
	case "heal":
		delete(t.partitioned, makeLink(f.A, f.B))
	}
	return nil
}
