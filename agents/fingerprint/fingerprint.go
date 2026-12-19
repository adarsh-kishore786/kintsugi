// Package fingerprint derives a deterministic, presence-set fingerprint of
// protocol states touched by one schedule run. It is a harness-side
// implementation of the R7 feedback atoms (research/loop.md) until the
// infra `orchestrate feedback` backend lands.
package fingerprint

import (
	"fmt"
	"sort"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/tools/verify"
)

// Atoms returns the sorted atom set touched by the schedule + trace.
//
// Atom families:
//   - fault:<kind>                    fault verbs used by the schedule
//   - trace:<kind>                    trace entry kinds present
//   - op:<kind>:<clean|faulted>:<ack|reject|hit|miss>   per op outcome
//   - correlation atoms:
//     ack-without-prior-confirm, durable-write-during-fault-window,
//     read-after-restart, ballot-during-partition
func Atoms(sched sim.Schedule, trace verify.Trace) []string {
	set := map[string]bool{}

	// Fault verbs used.
	for _, ev := range sched.Events {
		if ev.Fault != nil && ev.Fault.Kind != "" {
			set["fault:"+ev.Fault.Kind] = true
		}
	}

	// Per-op state (kind and clean/faulted window at op tick).
	type opMeta struct {
		kind   string
		clean  bool
		key    string
		client int
	}
	ops := map[int]opMeta{}
	for _, ev := range sched.Events {
		if ev.Op != nil {
			ops[ev.Op.ID] = opMeta{
				kind: ev.Op.Kind, clean: isCleanAt(sched, ev.Op), key: ev.Op.Key, client: ev.Op.Client,
			}
		}
	}

	seenAck := map[int]bool{}
	seenConfirm := map[int]bool{}
	sawRestart := false
	partitioned := map[[2]int]bool{}
	crashed := map[int]bool{}

	for _, e := range trace {
		if e.Kind != "" {
			set["trace:"+e.Kind] = true
		}
		// Track physics state along the trace.
		switch e.Kind {
		case "restart":
			sawRestart = true
		case "crash":
			if e.Node != nil {
				crashed[*e.Node] = true
			}
		case "partition":
			if e.A != nil && e.B != nil {
				partitioned[pair(*e.A, *e.B)] = true
			}
		case "heal":
			if e.A != nil && e.B != nil {
				delete(partitioned, pair(*e.A, *e.B))
			}
		case "confirm":
			if e.Op != nil {
				seenConfirm[*e.Op] = true
			}
		case "ack":
			if e.Op != nil {
				seenAck[*e.Op] = true
			}
		case "read":
			if e.Op != nil {
				if meta, ok := ops[*e.Op]; ok {
					found := e.Found != nil && *e.Found
					win := "faulted"
					if meta.clean {
						win = "clean"
					}
					outcome := "miss"
					if found {
						outcome = "hit"
					}
					set[fmt.Sprintf("op:%s:%s:%s", meta.kind, win, outcome)] = true
				}
				if sawRestart {
					set["read-after-restart"] = true
				}
			}
		case "durable-write":
			if faultActiveAt(sched, e.At) {
				set["durable-write-during-fault-window"] = true
			}
		case "ballot":
			if len(partitioned) > 0 || len(crashed) > 0 {
				set["ballot-during-partition"] = true
			}
		}
		if e.Op != nil {
			if meta, ok := ops[*e.Op]; ok {
				win := "faulted"
				if meta.clean {
					win = "clean"
				}
				switch e.Kind {
				case "ack":
					set[fmt.Sprintf("op:%s:%s:ack", meta.kind, win)] = true
				case "reject":
					set[fmt.Sprintf("op:%s:%s:reject", meta.kind, win)] = true
				}
			}
		}
	}

	// Correlation: ack without a prior confirm for the same op.
	for opID := range seenAck {
		if !seenConfirm[opID] {
			set["ack-without-prior-confirm"] = true
			break
		}
	}

	out := make([]string, 0, len(set))
	for a := range set {
		out = append(out, a)
	}
	sort.Strings(out)
	return out
}

func pair(a, b int) [2]int {
	if a > b {
		a, b = b, a
	}
	return [2]int{a, b}
}

func isCleanAt(sched sim.Schedule, op *sim.Op) bool {
	return !faultActiveAt(sched, opTick(sched, op.ID))
}

func opTick(sched sim.Schedule, opID int) int64 {
	for _, ev := range sched.Events {
		if ev.Op != nil && ev.Op.ID == opID {
			return ev.At
		}
	}
	return 0
}

// faultActiveAt reports whether any node crash or partition is active at
// tick t (faults take effect at their scheduled tick).
func faultActiveAt(sched sim.Schedule, t int64) bool {
	crashed := map[int]bool{}
	partitioned := map[[2]int]bool{}
	for _, ev := range sched.Events {
		if ev.Fault == nil || ev.At > t {
			continue
		}
		f := ev.Fault
		switch f.Kind {
		case "crash":
			crashed[f.Node] = true
		case "restart":
			delete(crashed, f.Node)
		case "partition":
			partitioned[pair(f.A, f.B)] = true
		case "heal":
			delete(partitioned, pair(f.A, f.B))
		}
	}
	return len(crashed) > 0 || len(partitioned) > 0
}
