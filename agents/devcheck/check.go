// Package devcheck is a PLACEHOLDER evaluation layer for the agent harness.
//
// It is NOT the frozen checker. The frozen evaluation contract lives in
// sim/invariants.md and the real checker is infra's (Adarsh/Abhinav).
// This package exists so the harness can run end-to-end tonight: it
// mirrors the prototype invariant checks in store/tests/invariants_test.go
// and validates schedules against the current contract.
//
// SWAP ME: when infra ships the real checker package and `kintsugi`
// admit/verdict commands, delete this package and point the harness at
// them. Nothing outside agents/ imports devcheck.
package devcheck

import (
	"fmt"
	"sort"
	"strings"

	"github.com/adarsh-kishore786/kintsugi/sim"
)

// Verdict is the placeholder verdict shape (mirrors the contract fields).
type Verdict struct {
	Pass      bool   `json:"pass"`
	Invariant string `json:"invariant,omitempty"`
	Op        int    `json:"op,omitempty"`
	TraceLine int    `json:"traceLine,omitempty"`
	Detail    string `json:"detail,omitempty"`
}

type violation struct {
	invariant string
	op        int
	line      int
	detail    string
}

// Check judges one schedule + trace against the invariants.
func Check(sched sim.Schedule, trace sim.Trace) Verdict {
	ops := opMap(sched)

	var all []violation
	all = append(all, checkNoLostAckedWrite(ops, trace)...)
	all = append(all, checkMonotonicReads(ops, trace)...)
	all = append(all, checkCoordinationUniqueness(trace)...)
	all = append(all, checkHistoryPrefixAgreement(trace)...)
	all = append(all, checkDurableWriteSurviveRestart(trace)...)
	all = append(all, livenessViolations(ops, trace)...)

	if len(all) == 0 {
		return Verdict{Pass: true}
	}
	// Earliest convicting line wins. Ties go to the liveness floor
	// (regime rule 5: a wrong value in a clean window is assigned to #6).
	sort.SliceStable(all, func(i, j int) bool {
		li, lj := all[i].line, all[j].line
		if li == 0 {
			li = 1 << 30
		}
		if lj == 0 {
			lj = 1 << 30
		}
		if li != lj {
			return li < lj
		}
		return priority(all[i].invariant) < priority(all[j].invariant)
	})
	v := all[0]
	return Verdict{
		Pass:      false,
		Invariant: v.invariant,
		Op:        v.op,
		TraceLine: v.line,
		Detail:    v.detail,
	}
}

func priority(inv string) int {
	if inv == "liveness-floor" {
		return 0
	}
	return 1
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
	op, ok := sim.EntryOp(e)
	if !ok {
		return nil
	}
	return ops[op]
}

func entryOp(e sim.Entry) int {
	op, _ := sim.EntryOp(e)
	return op
}

type writeState struct {
	value   string
	deleted bool
}

func checkNoLostAckedWrite(ops map[int]*sim.Op, trace sim.Trace) []violation {
	acked := make(map[string]writeState)
	var out []violation
	for i, e := range trace {
		op := opFor(ops, e)
		switch e := e.(type) {
		case sim.AckEntry:
			if op == nil {
				continue
			}
			switch op.Kind {
			case "put":
				acked[op.Key] = writeState{value: op.Value}
			case "delete":
				acked[op.Key] = writeState{deleted: true}
			}
		case sim.ReadEntry:
			if op == nil {
				continue
			}
			state, ok := acked[op.Key]
			if !ok {
				continue
			}
			if state.deleted {
				if e.Found {
					out = append(out, violation{
						invariant: "no-lost-acknowledged-write", op: op.ID, line: i + 1,
						detail: fmt.Sprintf("read of deleted key %q returned a value", op.Key),
					})
				}
				continue
			}
			if !e.Found || e.Value != state.value {
				out = append(out, violation{
					invariant: "no-lost-acknowledged-write", op: op.ID, line: i + 1,
					detail: fmt.Sprintf("read of %q returned (%q, %v), want (%q, true)", op.Key, e.Value, e.Found, state.value),
				})
			}
		}
	}
	return out
}

func checkMonotonicReads(ops map[int]*sim.Op, trace sim.Trace) []violation {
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
		switch e := e.(type) {
		case sim.AckEntry:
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
		case sim.ReadEntry:
			if op == nil {
				continue
			}
			sk := seenKey{op.Client, op.Key}
			prev, hadPrev := seen[sk]
			if !e.Found {
				if hadPrev && deleteVersion[op.Key] < prev {
					out = append(out, violation{
						invariant: "monotonic-reads", op: op.ID, line: i + 1,
						detail: fmt.Sprintf("client %d saw %q then later got a miss", op.Client, op.Key),
					})
				}
				continue
			}
			ver, ok := versions[op.Key][e.Value]
			if !ok {
				continue
			}
			if hadPrev && ver < prev {
				out = append(out, violation{
					invariant: "monotonic-reads", op: op.ID, line: i + 1,
					detail: fmt.Sprintf("client %d read older value %q for %q", op.Client, e.Value, op.Key),
				})
			}
			if !hadPrev || ver > prev {
				seen[sk] = ver
			}
		}
	}
	return out
}

func checkCoordinationUniqueness(trace sim.Trace) []violation {
	owners := make(map[int]int)
	var out []violation
	for i, e := range trace {
		claim, ok := e.(sim.ClaimCoordinationEntry)
		if !ok {
			continue
		}
		epoch, node := claim.Epoch, claim.Node
		if owner, ok := owners[epoch]; ok && owner != node {
			out = append(out, violation{
				invariant: "coordination-uniqueness", line: i + 1,
				detail: fmt.Sprintf("epoch %d claimed by node %d and node %d", epoch, owner, node),
			})
			continue
		}
		owners[epoch] = node
	}
	return out
}

func checkHistoryPrefixAgreement(trace sim.Trace) []violation {
	histories := make(map[int]map[int]int)
	for _, e := range trace {
		dw, ok := e.(sim.DurableWriteEntry)
		if !ok {
			continue
		}
		if histories[dw.Node] == nil {
			histories[dw.Node] = make(map[int]int)
		}
		histories[dw.Node][dw.Sequence] = dw.Epoch
	}
	nodes := make([]int, 0, len(histories))
	for node := range histories {
		nodes = append(nodes, node)
	}
	sort.Ints(nodes)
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
							invariant: "history-prefix-agreement",
							detail:    fmt.Sprintf("nodes %d and %d share sequence %d epoch %d but differ at sequence %d", a, b, sequence, epochA, k),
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
		seq, okSeq := v["sequence"].(float64)
		ep, okEpoch := v["epoch"].(float64)
		if okSeq && okEpoch && int(seq) == sequence && int(ep) == epoch {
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

func checkDurableWriteSurviveRestart(trace sim.Trace) []violation {
	durable := make(map[int]map[int]int)
	pending := make(map[int]map[int]int)
	var out []violation
	for i, e := range trace {
		switch e := e.(type) {
		case sim.DurableWriteEntry:
			if durable[e.Node] == nil {
				durable[e.Node] = make(map[int]int)
			}
			durable[e.Node][e.Sequence] = e.Epoch
		case sim.CrashEntry:
			snapshot := make(map[int]int)
			for seq, epoch := range durable[e.Node] {
				snapshot[seq] = epoch
			}
			pending[e.Node] = snapshot
		case sim.RecoverEntry:
			for seq, epoch := range pending[e.Node] {
				if !stateContains(e.State, seq, epoch) {
					out = append(out, violation{
						invariant: "durable-write-survive-restart", line: i + 1,
						detail: fmt.Sprintf("node %d recovered without durable write sequence=%d epoch=%d", e.Node, seq, epoch),
					})
				}
			}
			delete(pending, e.Node)
		}
	}
	return out
}

func isFaultKind(kind string) bool {
	switch kind {
	case "crash", "restart", "partition", "heal", "drop", "delay":
		return true
	}
	return false
}

func livenessViolations(ops map[int]*sim.Op, trace sim.Trace) []violation {
	globalAcked := make(map[string]writeState)
	var out []violation

	checkWindow := func(window []sim.Entry, offsets []int) {
		ackedOps := make(map[int]bool)
		seenOps := make(map[int]*sim.Op)
		for wi, e := range window {
			line := offsets[wi]
			op := opFor(ops, e)
			if op != nil && (op.Kind == "put" || op.Kind == "delete") {
				seenOps[op.ID] = op
			}
			switch e := e.(type) {
			case sim.AckEntry:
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
			case sim.ReadEntry:
				if op == nil {
					continue
				}
				state, ok := globalAcked[op.Key]
				if !ok {
					continue
				}
				if state.deleted {
					if e.Found {
						out = append(out, violation{
							invariant: "liveness-floor", op: op.ID, line: line,
							detail: fmt.Sprintf("get %q returned %q, want miss after acked delete", op.Key, e.Value),
						})
					}
					continue
				}
				if !e.Found || e.Value != state.value {
					out = append(out, violation{
						invariant: "liveness-floor", op: op.ID, line: line,
						detail: fmt.Sprintf("get %q returned (%q, %v), want (%q, true)", op.Key, e.Value, e.Found, state.value),
					})
				}
			}
		}
		for _, op := range seenOps {
			if !ackedOps[op.ID] {
				out = append(out, violation{
					invariant: "liveness-floor", op: op.ID,
					detail: fmt.Sprintf("%s %q=%q was not acknowledged in a fault-free window", op.Kind, op.Key, op.Value),
				})
			}
		}
	}

	crashed := make(map[int]bool)
	partitioned := make(map[[2]int]bool)
	faultActive := func() bool { return len(crashed) > 0 || len(partitioned) > 0 }

	var window []sim.Entry
	var offsets []int
	for i, e := range trace {
		if isFaultKind(sim.EntryKind(e)) {
			if !faultActive() {
				checkWindow(window, offsets)
			}
			window = nil
			offsets = nil
			switch e := e.(type) {
			case sim.CrashEntry:
				crashed[e.Node] = true
			case sim.RestartEntry:
				delete(crashed, e.Node)
			case sim.PartitionEntry:
				partitioned[[2]int{min(e.A, e.B), max(e.A, e.B)}] = true
			case sim.HealEntry:
				delete(partitioned, [2]int{min(e.A, e.B), max(e.A, e.B)})
			}
			continue
		}
		window = append(window, e)
		offsets = append(offsets, i+1)
	}
	if !faultActive() {
		checkWindow(window, offsets)
	}
	return out
}

// Validate is the PLACEHOLDER schedule validator. The real validator
// lives in tools/attack and owns the internal bounds package; this copy
// exists only until devcheck is replaced by the real tools.
func Validate(s sim.Schedule) error {
	const (
		nodes               = 3
		minEvents           = 1
		maxEvents           = 200
		minOps              = 1
		tickMin             = 0
		tickMax             = 10000
		minCleanWindowTicks = 10
		clientMin           = 1
		clientMax           = 100
		keyMin              = 1
		keyMax              = 64
		valueMin            = 0
		valueMax            = 256
	)
	opKinds := []string{"delete", "get", "put"}
	faultKinds := []string{"crash", "delay", "drop", "duplicate", "heal", "partition", "reorder", "restart"}

	var errs []string
	add := func(format string, args ...any) {
		errs = append(errs, fmt.Sprintf(format, args...))
	}
	inRange := func(name string, v, minV, maxV int) bool {
		if v < minV || v > maxV {
			add("%s=%d outside [%d,%d]", name, v, minV, maxV)
			return false
		}
		return true
	}
	contains := func(list []string, v string) bool {
		for _, x := range list {
			if x == v {
				return true
			}
		}
		return false
	}

	if s.Nodes != nodes {
		add("nodes must be %d, got %d", nodes, s.Nodes)
	}
	if len(s.Events) < minEvents {
		add("schedule has %d events (min %d)", len(s.Events), minEvents)
	}
	if len(s.Events) > maxEvents {
		add("too many events: %d (max %d)", len(s.Events), maxEvents)
	}
	seenOpID := make(map[int]bool)
	ops := 0
	for i, e := range s.Events {
		if e.At < int64(tickMin) || e.At > int64(tickMax) {
			add("events[%d].at=%d outside [%d,%d]", i, e.At, tickMin, tickMax)
		}
		if e.Op != nil && e.Fault != nil {
			add("events[%d] has both op and fault", i)
		}
		if e.Op == nil && e.Fault == nil {
			add("events[%d] has neither op nor fault", i)
		}
		if op := e.Op; op != nil {
			ops++
			if op.ID <= 0 {
				add("events[%d].op.id must be > 0", i)
			}
			if seenOpID[op.ID] {
				add("events[%d].op.id=%d is not unique", i, op.ID)
			}
			seenOpID[op.ID] = true
			inRange(fmt.Sprintf("events[%d].op.client", i), op.Client, clientMin, clientMax)
			if !contains(opKinds, op.Kind) {
				add("events[%d].op.kind=%q invalid (want %v)", i, op.Kind, opKinds)
			}
			inRange(fmt.Sprintf("events[%d].op.key length", i), len(op.Key), keyMin, keyMax)
			inRange(fmt.Sprintf("events[%d].op.value length", i), len(op.Value), valueMin, valueMax)
			if op.To < 0 || op.To >= s.Nodes {
				add("events[%d].op.to=%d outside [0,%d)", i, op.To, s.Nodes)
			}
		}
		if f := e.Fault; f != nil {
			if !contains(faultKinds, f.Kind) {
				add("events[%d].fault.kind=%q invalid (want %v)", i, f.Kind, faultKinds)
			}
			switch f.Kind {
			case "crash", "restart":
				if f.Node < 0 || f.Node >= s.Nodes {
					add("events[%d].fault.node=%d outside [0,%d)", i, f.Node, s.Nodes)
				}
			case "partition", "heal":
				if f.A < 0 || f.A >= s.Nodes || f.B < 0 || f.B >= s.Nodes || f.A == f.B {
					add("events[%d].fault %s needs distinct a,b in [0,%d)", i, f.Kind, s.Nodes)
				}
			}
		}
	}
	if ops < minOps {
		add("schedule has %d client operations (min %d)", ops, minOps)
	}

	if errs == nil && !hasQualifyingCleanWindow(s, minCleanWindowTicks) {
		add("no clean window of length >= %d containing a put/delete and a subsequent get of the same key", minCleanWindowTicks)
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}

// hasQualifyingCleanWindow approximates the R3 non-degeneracy floor:
// at least one fault-free window of length >= minLen containing a write
// (put/delete) followed by a get of the same key.
func hasQualifyingCleanWindow(s sim.Schedule, minLen int) bool {
	// Sort stable by tick (same-tick ties keep file order).
	events := append([]sim.Event(nil), s.Events...)
	sort.SliceStable(events, func(i, j int) bool { return events[i].At < events[j].At })

	crashed := map[int]bool{}
	partitioned := map[[2]int]bool{}
	faultActive := func() bool { return len(crashed) > 0 || len(partitioned) > 0 }

	type seg struct {
		ops        []sim.Event
		start, end int64
	}
	var cur []sim.Event
	var segStart, segEnd int64
	hasOps := false
	clean := !faultActive()
	flush := func() bool {
		defer func() {
			cur = nil
			hasOps = false
		}()
		if !clean || !hasOps || len(cur) == 0 {
			return false
		}
		if segEnd-segStart < int64(minLen) {
			return false
		}
		// put/delete followed by a later get of the same key.
		for i, e := range cur {
			if e.Op == nil || (e.Op.Kind != "put" && e.Op.Kind != "delete") {
				continue
			}
			for _, e2 := range cur[i+1:] {
				if e2.Op != nil && e2.Op.Kind == "get" && e2.Op.Key == e.Op.Key && e2.At > e.At {
					return true
				}
			}
		}
		return false
	}

	for _, ev := range events {
		if ev.Fault != nil {
			if flush() {
				return true
			}
			switch ev.Fault.Kind {
			case "crash":
				crashed[ev.Fault.Node] = true
			case "restart":
				delete(crashed, ev.Fault.Node)
			case "partition":
				a, b := ev.Fault.A, ev.Fault.B
				if a > b {
					a, b = b, a
				}
				partitioned[[2]int{a, b}] = true
			case "heal":
				a, b := ev.Fault.A, ev.Fault.B
				if a > b {
					a, b = b, a
				}
				delete(partitioned, [2]int{a, b})
			}
			clean = !faultActive()
			continue
		}
		if !hasOps {
			segStart = ev.At
			hasOps = true
		}
		segEnd = ev.At
		cur = append(cur, ev)
	}
	return flush()
}
