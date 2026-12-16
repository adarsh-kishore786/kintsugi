package store_test

import (
	"fmt"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
)

// These tests are illustrative checker examples, not a protocol
// recommendation. Leader-based, leaderless, and quorum-based designs are
// all valid; the invariants judge the trace, not the architecture.

func intPtr(v int) *int          { return &v }
func boolPtr(v bool) *bool       { return &v }
func stringPtr(v string) *string { return &v }

type violation struct {
	Invariant string
	Op        int
	Line      int
	Detail    string
}

func (v violation) String() string {
	return fmt.Sprintf("%s at line %d (op %d): %s", v.Invariant, v.Line, v.Op, v.Detail)
}

func opMap(s sim.Schedule) map[int]*sim.Op {
	ops := make(map[int]*sim.Op)
	for i := range s.Events {
		if s.Events[i].Op != nil {
			ops[s.Events[i].Op.ID] = s.Events[i].Op
		}
	}
	return ops
}

func opFor(ops map[int]*sim.Op, e sim.Entry) *sim.Op {
	if e.Op == nil {
		return nil
	}
	return ops[*e.Op]
}

func entryOp(e sim.Entry) int {
	if e.Op == nil {
		return 0
	}
	return *e.Op
}

// checkNoLostAckedWrite implements invariant 1.
func checkNoLostAckedWrite(s sim.Schedule, trace sim.Trace) []violation {
	ops := opMap(s)

	type writeState struct {
		value   string
		deleted bool
	}
	acked := make(map[string]writeState)

	var out []violation
	for i, e := range trace {
		op := opFor(ops, e)
		switch e.Kind {
		case "ack":
			if op == nil {
				continue
			}
			switch op.Kind {
			case "put":
				acked[op.Key] = writeState{value: op.Value}
			case "delete":
				acked[op.Key] = writeState{deleted: true}
			}
		case "read":
			if op == nil {
				continue
			}
			state, ok := acked[op.Key]
			if !ok {
				continue
			}
			if state.deleted {
				if e.Found != nil && *e.Found {
					out = append(out, violation{
						Invariant: "no-lost-acknowledged-write",
						Op:        entryOp(e),
						Line:      i + 1,
						Detail:    fmt.Sprintf("read of deleted key %q returned a value", op.Key),
					})
				}
				continue
			}
			found := e.Found != nil && *e.Found
			value := ""
			if e.Value != nil {
				value = *e.Value
			}
			if !found || value != state.value {
				out = append(out, violation{
					Invariant: "no-lost-acknowledged-write",
					Op:        entryOp(e),
					Line:      i + 1,
					Detail:    fmt.Sprintf("read of %q returned (%q, %v), want (%q, true)", op.Key, value, found, state.value),
				})
			}
		}
	}
	return out
}

// checkMonotonicReads implements invariant 2.
func checkMonotonicReads(s sim.Schedule, trace sim.Trace) []violation {
	ops := opMap(s)

	versions := make(map[string]map[string]int)
	deleteVersion := make(map[string]int)
	type seenKey struct {
		client int
		key    string
	}
	seen := make(map[seenKey]int)
	nextVersion := 0

	var out []violation
	for i, e := range trace {
		op := opFor(ops, e)
		switch e.Kind {
		case "ack":
			if op == nil {
				continue
			}
			nextVersion++
			switch op.Kind {
			case "put":
				if versions[op.Key] == nil {
					versions[op.Key] = make(map[string]int)
				}
				versions[op.Key][op.Value] = nextVersion
			case "delete":
				deleteVersion[op.Key] = nextVersion
			}
		case "read":
			if op == nil {
				continue
			}
			sk := seenKey{client: op.Client, key: op.Key}
			prev, hadPrev := seen[sk]
			found := e.Found != nil && *e.Found
			if !found {
				if hadPrev && deleteVersion[op.Key] < prev {
					out = append(out, violation{
						Invariant: "monotonic-reads",
						Op:        entryOp(e),
						Line:      i + 1,
						Detail:    fmt.Sprintf("client %d saw %q then later got a miss", op.Client, op.Key),
					})
				}
				continue
			}
			value := ""
			if e.Value != nil {
				value = *e.Value
			}
			ver, ok := versions[op.Key][value]
			if !ok {
				continue
			}
			if hadPrev && ver < prev {
				out = append(out, violation{
					Invariant: "monotonic-reads",
					Op:        entryOp(e),
					Line:      i + 1,
					Detail:    fmt.Sprintf("client %d read older value %q for %q", op.Client, value, op.Key),
				})
			}
			if !hadPrev || ver > prev {
				seen[sk] = ver
			}
		}
	}
	return out
}

// checkCoordinationUniqueness implements invariant 3.
func checkCoordinationUniqueness(trace sim.Trace) []violation {
	owners := make(map[int]int)
	var out []violation
	for i, e := range trace {
		if e.Kind != "claim-coordination" || e.Epoch == nil || e.Node == nil {
			continue
		}
		epoch, node := *e.Epoch, *e.Node
		if owner, ok := owners[epoch]; ok && owner != node {
			out = append(out, violation{
				Invariant: "coordination-uniqueness",
				Line:      i + 1,
				Detail:    fmt.Sprintf("epoch %d claimed by node %d and node %d", epoch, owner, node),
			})
			continue
		}
		owners[epoch] = node
	}
	return out
}

// checkHistoryPrefixAgreement implements invariant 4.
func checkHistoryPrefixAgreement(trace sim.Trace) []violation {
	histories := make(map[int]map[int]int)
	for _, e := range trace {
		if e.Kind != "durable-write" || e.Node == nil || e.Sequence == nil || e.Epoch == nil {
			continue
		}
		if histories[*e.Node] == nil {
			histories[*e.Node] = make(map[int]int)
		}
		histories[*e.Node][*e.Sequence] = *e.Epoch
	}

	nodes := make([]int, 0, len(histories))
	for node := range histories {
		nodes = append(nodes, node)
	}
	var out []violation
	for i := 0; i < len(nodes); i++ {
		for j := i + 1; j < len(nodes); j++ {
			a, b := nodes[i], nodes[j]
			for sequence, epochA := range histories[a] {
				epochB, ok := histories[b][sequence]
				if !ok || epochA != epochB {
					continue
				}
				for k := 0; k <= sequence; k++ {
					ea, oka := histories[a][k]
					eb, okb := histories[b][k]
					if oka != okb || (oka && ea != eb) {
						out = append(out, violation{
							Invariant: "history-prefix-agreement",
							Detail:    fmt.Sprintf("nodes %d and %d share sequence %d epoch %d but differ at sequence %d", a, b, sequence, epochA, k),
						})
						break
					}
				}
			}
		}
	}
	return out
}

func stateContains(state any, sequence, epoch int) bool {
	switch v := state.(type) {
	case map[string]any:
		seq, okSeq := v["sequence"].(int)
		ep, okEpoch := v["epoch"].(int)
		if okSeq && okEpoch && seq == sequence && ep == epoch {
			return true
		}
		for _, child := range v {
			if stateContains(child, sequence, epoch) {
				return true
			}
		}
	case []any:
		for _, child := range v {
			if stateContains(child, sequence, epoch) {
				return true
			}
		}
	}
	return false
}

// checkDurableWriteSurviveRestart implements invariant 5.
func checkDurableWriteSurviveRestart(trace sim.Trace) []violation {
	durable := make(map[int]map[int]int)
	pending := make(map[int]map[int]int)
	var out []violation

	for i, e := range trace {
		switch e.Kind {
		case "durable-write":
			if e.Node == nil || e.Sequence == nil || e.Epoch == nil {
				continue
			}
			if durable[*e.Node] == nil {
				durable[*e.Node] = make(map[int]int)
			}
			durable[*e.Node][*e.Sequence] = *e.Epoch
		case "crash":
			if e.Node == nil {
				continue
			}
			snapshot := make(map[int]int)
			for seq, epoch := range durable[*e.Node] {
				snapshot[seq] = epoch
			}
			pending[*e.Node] = snapshot
		case "recover":
			if e.Node == nil {
				continue
			}
			for seq, epoch := range pending[*e.Node] {
				if !stateContains(e.State, seq, epoch) {
					out = append(out, violation{
						Invariant: "durable-write-survive-restart",
						Line:      i + 1,
						Detail:    fmt.Sprintf("node %d recovered without durable write sequence=%d epoch=%d", *e.Node, seq, epoch),
					})
				}
			}
			delete(pending, *e.Node)
		}
	}
	return out
}

func safetyViolations(s sim.Schedule, trace sim.Trace) []violation {
	var out []violation
	out = append(out, checkNoLostAckedWrite(s, trace)...)
	out = append(out, checkMonotonicReads(s, trace)...)
	out = append(out, checkCoordinationUniqueness(trace)...)
	out = append(out, checkHistoryPrefixAgreement(trace)...)
	out = append(out, checkDurableWriteSurviveRestart(trace)...)
	return out
}

func isFaultKind(kind string) bool {
	switch kind {
	case "crash", "restart", "partition", "heal", "drop", "delay":
		return true
	}
	return false
}

// livenessViolations implements invariant 6 over fault-free windows.
func livenessViolations(s sim.Schedule, trace sim.Trace) []violation {
	ops := opMap(s)

	type writeState struct {
		value   string
		deleted bool
	}
	globalAcked := make(map[string]writeState)

	var out []violation
	checkWindow := func(window []sim.Entry) {
		ackedOps := make(map[int]bool)
		seenOps := make(map[int]*sim.Op)

		for i, e := range window {
			op := opFor(ops, e)
			if op != nil && (op.Kind == "put" || op.Kind == "delete") {
				seenOps[op.ID] = op
			}
			switch e.Kind {
			case "ack":
				if op == nil {
					continue
				}
				ackedOps[op.ID] = true
				switch op.Kind {
				case "put":
					globalAcked[op.Key] = writeState{value: op.Value}
				case "delete":
					globalAcked[op.Key] = writeState{deleted: true}
				}
			case "read":
				if op == nil {
					continue
				}
				state, ok := globalAcked[op.Key]
				if !ok {
					continue
				}
				found := e.Found != nil && *e.Found
				value := ""
				if e.Value != nil {
					value = *e.Value
				}
				if state.deleted {
					if found {
						out = append(out, violation{
							Invariant: "liveness-floor",
							Op:        op.ID,
							Line:      i + 1,
							Detail:    fmt.Sprintf("get %q returned %q, want miss after acked delete", op.Key, value),
						})
					}
					continue
				}
				if !found || value != state.value {
					out = append(out, violation{
						Invariant: "liveness-floor",
						Op:        op.ID,
						Line:      i + 1,
						Detail:    fmt.Sprintf("get %q returned (%q, %v), want (%q, true)", op.Key, value, found, state.value),
					})
				}
			}
		}

		for _, op := range seenOps {
			if !ackedOps[op.ID] {
				out = append(out, violation{
					Invariant: "liveness-floor",
					Op:        op.ID,
					Detail:    fmt.Sprintf("%s %q=%q was not acknowledged in a fault-free window", op.Kind, op.Key, op.Value),
				})
			}
		}
	}

	var window []sim.Entry
	for _, e := range trace {
		if isFaultKind(e.Kind) {
			checkWindow(window)
			window = nil
			continue
		}
		window = append(window, e)
	}
	checkWindow(window)
	return out
}

func TestStubSafetyInvariantsPassVacuously(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  42,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
			{At: 2, Op: &sim.Op{ID: 2, Client: 1, Kind: "get", Key: "alpha", To: 1}},
			{At: 3, Op: &sim.Op{ID: 3, Client: 2, Kind: "delete", Key: "alpha", To: 2}},
			{At: 4, Fault: &sim.Fault{Kind: "crash", Node: 0}},
			{At: 5, Fault: &sim.Fault{Kind: "restart", Node: 0}},
			{At: 6, Fault: &sim.Fault{Kind: "partition", A: 1, B: 2}},
			{At: 7, Fault: &sim.Fault{Kind: "heal", A: 1, B: 2}},
			{At: 8, Op: &sim.Op{ID: 4, Client: 2, Kind: "put", Key: "beta", Value: "3", To: 1}},
			{At: 9, Op: &sim.Op{ID: 5, Client: 2, Kind: "get", Key: "beta", To: 2}},
		},
	}

	trace := sim.Run(schedule)
	for _, v := range safetyViolations(schedule, trace) {
		t.Errorf("stub violated safety invariant: %s", v)
	}

	for _, e := range trace {
		switch e.Kind {
		case "ack", "claim-coordination", "durable-write", "recover":
			t.Fatalf("stub unexpectedly emitted %q; safety invariants are supposed to pass only vacuously", e.Kind)
		}
	}
}

// The stub cannot pass the liveness floor: it refuses every write and every
// read misses. This test passes by asserting that the floor rejects the stub.
func TestLivenessFloorRejectsStub(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  7,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
			{At: 2, Op: &sim.Op{ID: 2, Client: 1, Kind: "get", Key: "alpha", To: 1}},
			{At: 4, Op: &sim.Op{ID: 3, Client: 2, Kind: "put", Key: "beta", Value: "3", To: 2}},
		},
	}

	trace := sim.Run(schedule)
	violations := livenessViolations(schedule, trace)
	if len(violations) == 0 {
		t.Fatal("liveness floor accepted the stub; it must reject it")
	}
	foundUnackedPut := false
	for _, v := range violations {
		if v.Invariant != "liveness-floor" {
			t.Fatalf("unexpected invariant %q", v.Invariant)
		}
		if v.Op == 1 {
			foundUnackedPut = true
		}
	}
	if !foundUnackedPut {
		t.Fatalf("liveness floor did not report the unacknowledged put op 1: %v", violations)
	}
}

func TestLivenessFloorAcceptsAckedTrace(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  1,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
			{At: 2, Op: &sim.Op{ID: 2, Client: 1, Kind: "get", Key: "alpha", To: 1}},
		},
	}
	trace := sim.Trace{
		{At: 0, Kind: "accept", Node: intPtr(0), Op: intPtr(1)},
		{At: 0, Kind: "ack", Node: intPtr(0), Op: intPtr(1)},
		{At: 2, Kind: "read", Node: intPtr(1), Op: intPtr(2), Value: stringPtr("2"), Found: boolPtr(true)},
	}
	if got := livenessViolations(schedule, trace); len(got) != 0 {
		t.Fatalf("liveness floor rejected a valid trace: %v", got)
	}
}

// Invariant 3 is coordination-uniqueness, so zero claims is legal.
// A leaderless store can still pass every safety invariant and the liveness
// floor as long as it acknowledges writes and serves consistent reads.
func TestLeaderlessTracePassesAllInvariants(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  3,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
			{At: 2, Op: &sim.Op{ID: 2, Client: 1, Kind: "get", Key: "alpha", To: 1}},
		},
	}
	trace := sim.Trace{
		{At: 0, Kind: "accept", Node: intPtr(0), Op: intPtr(1)},
		{At: 0, Kind: "ack", Node: intPtr(0), Op: intPtr(1)},
		{At: 2, Kind: "read", Node: intPtr(1), Op: intPtr(2), Value: stringPtr("2"), Found: boolPtr(true)},
	}

	for _, e := range trace {
		if e.Kind == "claim-coordination" {
			t.Fatalf("trace is supposed to be leaderless, found claim-coordination: %+v", e)
		}
	}
	if got := checkCoordinationUniqueness(trace); len(got) != 0 {
		t.Fatalf("coordination-uniqueness rejected a leaderless trace: %v", got)
	}
	if got := safetyViolations(schedule, trace); len(got) != 0 {
		t.Fatalf("leaderless trace violated a safety invariant: %v", got)
	}
	if got := livenessViolations(schedule, trace); len(got) != 0 {
		t.Fatalf("leaderless trace violated the liveness floor: %v", got)
	}
}

// A leaderless trace can also satisfy every invariant without emitting any
// coordination or history effects. This example balances the coordination-shaped
// traces above: it uses only accept/ack/read and a delete.
func TestLeaderlessTraceWithDeletePassesAllInvariants(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  4,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
			{At: 1, Op: &sim.Op{ID: 2, Client: 2, Kind: "get", Key: "alpha", To: 1}},
			{At: 2, Op: &sim.Op{ID: 3, Client: 1, Kind: "delete", Key: "alpha", To: 2}},
			{At: 3, Op: &sim.Op{ID: 4, Client: 2, Kind: "get", Key: "alpha", To: 0}},
		},
	}
	trace := sim.Trace{
		{At: 0, Kind: "accept", Node: intPtr(0), Op: intPtr(1)},
		{At: 0, Kind: "ack", Node: intPtr(0), Op: intPtr(1)},
		{At: 1, Kind: "read", Node: intPtr(1), Op: intPtr(2), Value: stringPtr("2"), Found: boolPtr(true)},
		{At: 2, Kind: "accept", Node: intPtr(2), Op: intPtr(3)},
		{At: 2, Kind: "ack", Node: intPtr(2), Op: intPtr(3)},
		{At: 3, Kind: "read", Node: intPtr(0), Op: intPtr(4), Value: stringPtr(""), Found: boolPtr(false)},
	}

	for _, e := range trace {
		switch e.Kind {
		case "claim-coordination", "ballot", "durable-write":
			t.Fatalf("leaderless trace unexpectedly emitted %q: %+v", e.Kind, e)
		}
	}
	if got := safetyViolations(schedule, trace); len(got) != 0 {
		t.Fatalf("leaderless trace violated a safety invariant: %v", got)
	}
	if got := livenessViolations(schedule, trace); len(got) != 0 {
		t.Fatalf("leaderless trace violated the liveness floor: %v", got)
	}
}

func TestSafetyCheckersCatchBrokenTraces(t *testing.T) {
	t.Run("lost acknowledged write", func(t *testing.T) {
		schedule := sim.Schedule{
			Events: []sim.Event{
				{Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
				{Op: &sim.Op{ID: 2, Client: 2, Kind: "get", Key: "alpha", To: 1}},
			},
		}
		trace := sim.Trace{
			{At: 0, Kind: "ack", Node: intPtr(0), Op: intPtr(1)},
			{At: 1, Kind: "read", Node: intPtr(1), Op: intPtr(2), Value: stringPtr(""), Found: boolPtr(false)},
		}
		if got := checkNoLostAckedWrite(schedule, trace); len(got) == 0 {
			t.Fatal("missed lost acknowledged write")
		}
	})

	t.Run("monotonic reads", func(t *testing.T) {
		schedule := sim.Schedule{
			Events: []sim.Event{
				{Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "old", To: 0}},
				{Op: &sim.Op{ID: 2, Client: 1, Kind: "put", Key: "alpha", Value: "new", To: 0}},
				{Op: &sim.Op{ID: 3, Client: 1, Kind: "get", Key: "alpha", To: 0}},
				{Op: &sim.Op{ID: 4, Client: 1, Kind: "get", Key: "alpha", To: 1}},
			},
		}
		trace := sim.Trace{
			{At: 0, Kind: "ack", Node: intPtr(0), Op: intPtr(1)},
			{At: 1, Kind: "ack", Node: intPtr(0), Op: intPtr(2)},
			{At: 2, Kind: "read", Node: intPtr(0), Op: intPtr(3), Value: stringPtr("new"), Found: boolPtr(true)},
			{At: 3, Kind: "read", Node: intPtr(1), Op: intPtr(4), Value: stringPtr("old"), Found: boolPtr(true)},
		}
		if got := checkMonotonicReads(schedule, trace); len(got) == 0 {
			t.Fatal("missed monotonic-reads violation")
		}
	})

	t.Run("split brain", func(t *testing.T) {
		trace := sim.Trace{
			{At: 0, Kind: "claim-coordination", Node: intPtr(0), Epoch: intPtr(1)},
			{At: 1, Kind: "claim-coordination", Node: intPtr(1), Epoch: intPtr(1)},
		}
		if got := checkCoordinationUniqueness(trace); len(got) == 0 {
			t.Fatal("missed split brain")
		}
	})

	t.Run("history prefix mismatch", func(t *testing.T) {
		trace := sim.Trace{
			{At: 0, Kind: "durable-write", Node: intPtr(0), Sequence: intPtr(1), Epoch: intPtr(1)},
			{At: 1, Kind: "durable-write", Node: intPtr(0), Sequence: intPtr(2), Epoch: intPtr(2)},
			{At: 2, Kind: "durable-write", Node: intPtr(1), Sequence: intPtr(1), Epoch: intPtr(9)},
			{At: 3, Kind: "durable-write", Node: intPtr(1), Sequence: intPtr(2), Epoch: intPtr(2)},
		}
		if got := checkHistoryPrefixAgreement(trace); len(got) == 0 {
			t.Fatal("missed history-prefix-agreement violation")
		}
	})

	t.Run("durable write lost on restart", func(t *testing.T) {
		trace := sim.Trace{
			{At: 0, Kind: "durable-write", Node: intPtr(0), Sequence: intPtr(1), Epoch: intPtr(1)},
			{At: 1, Kind: "crash", Node: intPtr(0)},
			{At: 2, Kind: "recover", Node: intPtr(0), State: map[string]any{"entries": []any{}}},
		}
		if got := checkDurableWriteSurviveRestart(trace); len(got) == 0 {
			t.Fatal("missed durable-write-survive-restart violation")
		}
	})
}
