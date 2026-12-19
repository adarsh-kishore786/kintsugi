package verify

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"sort"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/tools/verify/internal"
)

type Trace = internal.Trace
type Entry = internal.Entry
type Verdict = internal.Verdict

// ParseTrace decodes a JSONL trace from r.
func ParseTrace(r io.Reader) (Trace, error) {
	return internal.ParseTrace(r)
}

// LoadTrace reads and decodes a JSONL trace file.
func LoadTrace(path string) (Trace, error) {
	return internal.LoadTrace(path)
}

type violation struct {
	invariant string
	op        int
	line      int
	detail    string
}

// Check evaluates the frozen invariants against a trace for a schedule.
// Schedule validity (including clean-window length) is the responsibility
// of the attack commands; Check assumes the schedule already satisfies
// the bounds.
func Check(schedule sim.Schedule, trace Trace) Verdict {
	ops := opMap(schedule)

	var all []violation
	all = append(all, checkNoLostAckedWrite(ops, trace)...)
	all = append(all, checkMonotonicReads(ops, trace)...)
	all = append(all, checkCoordinationUniqueness(trace)...)
	all = append(all, checkHistoryPrefixAgreement(trace)...)
	all = append(all, checkDurableWriteSurviveRestart(trace)...)
	all = append(all, livenessViolations(schedule, ops, trace)...)

	if len(all) == 0 {
		return Verdict{Pass: true}
	}

	best := selectViolation(all)
	return Verdict{
		Pass:      false,
		Invariant: best.invariant,
		Op:        best.op,
		TraceLine: best.line,
		Detail:    best.detail,
	}
}

func selectViolation(all []violation) violation {
	var safety, liveness []violation
	for _, v := range all {
		if v.invariant == "liveness-floor" {
			liveness = append(liveness, v)
		} else {
			safety = append(safety, v)
		}
	}
	if len(safety) == 0 {
		return earliestViolation(liveness)
	}
	bestSafety := earliestViolation(safety)
	if len(liveness) > 0 {
		bestLive := earliestViolation(liveness)
		// Regime rule 5: a wrong value in a clean window is both a #1
		// violation and a #6 miss; when both convict the same trace line,
		// keep liveness precedence so one failure is not double-named.
		if bestLive.line == bestSafety.line {
			return bestLive
		}
	}
	// Safety violations outrank an unrelated liveness-floor failure, even
	// when the liveness failure appears earlier in the trace.
	return bestSafety
}

func earliestViolation(vs []violation) violation {
	best := vs[0]
	for _, v := range vs[1:] {
		if violationBefore(v, best) {
			best = v
		}
	}
	return best
}

func violationBefore(a, b violation) bool {
	la, lb := a.line, b.line
	if la == 0 {
		la = math.MaxInt
	}
	if lb == 0 {
		lb = math.MaxInt
	}
	if la != lb {
		return la < lb
	}
	return violationPriority(a.invariant) < violationPriority(b.invariant)
}

func violationPriority(inv string) int {
	if inv == "liveness-floor" {
		return 0
	}
	return 1
}

func opMap(s sim.Schedule) map[int]*sim.Op {
	ops := make(map[int]*sim.Op)
	for i := range s.Events {
		if op := s.Events[i].Op; op != nil {
			ops[op.ID] = op
		}
	}
	return ops
}

func entryOpID(e Entry) (int, bool) {
	if e.Op == nil {
		return 0, false
	}
	return *e.Op, true
}

func opFor(ops map[int]*sim.Op, e Entry) *sim.Op {
	id, ok := entryOpID(e)
	if !ok {
		return nil
	}
	return ops[id]
}

type ackedWrite struct {
	op      int
	line    int
	value   string
	deleted bool
}

// checkNoLostAckedWrite implements invariant 1.
func checkNoLostAckedWrite(ops map[int]*sim.Op, trace Trace) []violation {
	acked := make(map[string]ackedWrite)
	var out []violation

	for i, e := range trace {
		line := i + 1
		switch e.Kind {
		case "ack":
			id, ok := entryOpID(e)
			if !ok {
				continue
			}
			op := ops[id]
			if op == nil {
				continue
			}
			switch op.Kind {
			case "put":
				acked[op.Key] = ackedWrite{op: id, line: line, value: op.Value}
			case "delete":
				acked[op.Key] = ackedWrite{op: id, line: line, deleted: true}
			}

		case "read":
			id, ok := entryOpID(e)
			if !ok {
				continue
			}
			op := ops[id]
			if op == nil {
				continue
			}
			state, ok := acked[op.Key]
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
						invariant: "no-lost-acknowledged-write",
						op:        state.op,
						line:      line,
						detail:    fmt.Sprintf("delete %q acked at line %d; read at line %d returned %q", op.Key, state.line, line, value),
					})
				}
				continue
			}
			if !found || value != state.value {
				out = append(out, violation{
					invariant: "no-lost-acknowledged-write",
					op:        state.op,
					line:      line,
					detail:    fmt.Sprintf("put %q=%q acked at line %d; read at line %d returned (%q, %v)", op.Key, state.value, state.line, line, value, found),
				})
			}
		}
	}
	return out
}

// checkMonotonicReads implements invariant 2.
func checkMonotonicReads(ops map[int]*sim.Op, trace Trace) []violation {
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
		line := i + 1
		switch e.Kind {
		case "ack":
			id, ok := entryOpID(e)
			if !ok {
				continue
			}
			op := ops[id]
			if op == nil {
				continue
			}
			switch op.Kind {
			case "put":
				nextVersion++
				if versions[op.Key] == nil {
					versions[op.Key] = make(map[string]int)
				}
				versions[op.Key][op.Value] = nextVersion
			case "delete":
				nextVersion++
				deleteVersion[op.Key] = nextVersion
			}

		case "read":
			id, ok := entryOpID(e)
			if !ok {
				continue
			}
			op := ops[id]
			if op == nil {
				continue
			}
			sk := seenKey{client: op.Client, key: op.Key}
			prev, hadPrev := seen[sk]
			found := e.Found != nil && *e.Found
			if !found {
				if hadPrev && deleteVersion[op.Key] < prev {
					out = append(out, violation{
						invariant: "monotonic-reads",
						op:        id,
						line:      line,
						detail:    fmt.Sprintf("client %d saw %q then later got a miss", op.Client, op.Key),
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
					invariant: "monotonic-reads",
					op:        id,
					line:      line,
					detail:    fmt.Sprintf("client %d read older value %q for %q", op.Client, value, op.Key),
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
func checkCoordinationUniqueness(trace Trace) []violation {
	owners := make(map[int]int)
	var out []violation
	for i, e := range trace {
		if e.Kind != "claim-coordination" || e.Node == nil || e.Epoch == nil {
			continue
		}
		node, epoch := *e.Node, *e.Epoch
		if owner, ok := owners[epoch]; ok && owner != node {
			out = append(out, violation{
				invariant: "coordination-uniqueness",
				line:      i + 1,
				detail:    fmt.Sprintf("epoch %d claimed by node %d and node %d", epoch, owner, node),
			})
			continue
		}
		owners[epoch] = node
	}
	return out
}

// checkHistoryPrefixAgreement implements invariant 4.
func checkHistoryPrefixAgreement(trace Trace) []violation {
	histories := make(map[int]map[int]int)
	lines := make(map[int]map[int]int)
	for i, e := range trace {
		if e.Kind != "durable-write" || e.Node == nil || e.Sequence == nil || e.Epoch == nil {
			continue
		}
		node, seq, epoch := *e.Node, *e.Sequence, *e.Epoch
		if histories[node] == nil {
			histories[node] = make(map[int]int)
			lines[node] = make(map[int]int)
		}
		histories[node][seq] = epoch
		lines[node][seq] = i + 1
	}

	nodes := sortedIntKeys(histories)
	var out []violation
	for i := 0; i < len(nodes); i++ {
		for j := i + 1; j < len(nodes); j++ {
			a, b := nodes[i], nodes[j]
			for _, sequence := range sortedIntKeys(histories[a]) {
				epochA := histories[a][sequence]
				epochB, ok := histories[b][sequence]
				if !ok || epochA != epochB {
					continue
				}
				for k := 0; k <= sequence; k++ {
					ea, oka := histories[a][k]
					eb, okb := histories[b][k]
					if oka != okb || (oka && ea != eb) {
						line := lines[a][sequence]
						if lines[b][sequence] > line {
							line = lines[b][sequence]
						}
						out = append(out, violation{
							invariant: "history-prefix-agreement",
							line:      line,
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

// checkDurableWriteSurviveRestart implements invariant 5.
func checkDurableWriteSurviveRestart(trace Trace) []violation {
	durable := make(map[int]map[int]int)
	pending := make(map[int]map[int]int)
	var out []violation

	for i, e := range trace {
		line := i + 1
		switch e.Kind {
		case "durable-write":
			if e.Node == nil || e.Sequence == nil || e.Epoch == nil {
				continue
			}
			node, seq, epoch := *e.Node, *e.Sequence, *e.Epoch
			if durable[node] == nil {
				durable[node] = make(map[int]int)
			}
			durable[node][seq] = epoch

		case "crash":
			if e.Node == nil {
				continue
			}
			node := *e.Node
			snapshot := make(map[int]int)
			for seq, epoch := range durable[node] {
				snapshot[seq] = epoch
			}
			pending[node] = snapshot

		case "recover":
			if e.Node == nil {
				continue
			}
			node := *e.Node
			for _, seq := range sortedIntKeys(pending[node]) {
				epoch := pending[node][seq]
				if !stateContains(e.State, seq, epoch) {
					out = append(out, violation{
						invariant: "durable-write-survive-restart",
						line:      line,
						detail:    fmt.Sprintf("node %d recovered without durable write sequence=%d epoch=%d", node, seq, epoch),
					})
				}
			}
			delete(pending, node)
		}
	}
	return out
}

func stateContains(state any, sequence, epoch int) bool {
	switch v := state.(type) {
	case map[string]any:
		seq, okSeq := intValue(v["sequence"])
		ep, okEpoch := intValue(v["epoch"])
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

func intValue(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		if float64(int(n)) == n {
			return int(n), true
		}
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return int(i), true
		}
	}
	return 0, false
}

func sortedIntKeys[V any](m map[int]V) []int {
	keys := make([]int, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	return keys
}

func isFaultKind(kind string) bool {
	switch kind {
	case "crash", "restart", "partition", "heal", "drop", "delay", "duplicate", "reorder":
		return true
	}
	return false
}

// livenessViolations implements invariant 6 over fault-free windows.
func livenessViolations(schedule sim.Schedule, ops map[int]*sim.Op, trace Trace) []violation {
	type writeState struct {
		value   string
		deleted bool
	}
	globalAcked := make(map[string]writeState)
	pendingWrites := make(map[string]map[int]bool)
	var out []violation

	addPending := func(op *sim.Op) {
		if op == nil || (op.Kind != "put" && op.Kind != "delete") {
			return
		}
		if pendingWrites[op.Key] == nil {
			pendingWrites[op.Key] = make(map[int]bool)
		}
		pendingWrites[op.Key][op.ID] = true
	}
	removePending := func(op *sim.Op) {
		if op == nil {
			return
		}
		delete(pendingWrites[op.Key], op.ID)
		if len(pendingWrites[op.Key]) == 0 {
			delete(pendingWrites, op.Key)
		}
	}

	updateGlobal := func(e Entry) {
		switch e.Kind {
		case "accept":
			addPending(opFor(ops, e))
		case "ack":
			op := opFor(ops, e)
			if op == nil {
				return
			}
			switch op.Kind {
			case "put":
				globalAcked[op.Key] = writeState{value: op.Value}
			case "delete":
				globalAcked[op.Key] = writeState{deleted: true}
			}
			removePending(op)
		case "reject":
			removePending(opFor(ops, e))
		}
	}

	// Put schedule events in simulator processing order (stable by tick),
	// so schedule ops that emit no trace entry can still be attributed to
	// the exact fault-free window they belong to.
	type orderedEvent struct {
		ev  sim.Event
		pos int
	}
	ordered := make([]orderedEvent, len(schedule.Events))
	for i, ev := range schedule.Events {
		ordered[i] = orderedEvent{ev: ev, pos: i}
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		return ordered[i].ev.At < ordered[j].ev.At
	})
	opPos := make(map[int]int)
	for pos := range ordered {
		if op := ordered[pos].ev.Op; op != nil {
			opPos[op.ID] = pos
		}
	}

	type scheduleFault struct {
		pos  int
		at   int64
		kind string
		f    sim.Fault
	}
	faultKey := func(kind string, at int64) string {
		return fmt.Sprintf("%s@%d", kind, at)
	}
	var schedFaults []scheduleFault
	traceFaultCounts := make(map[string]int)
	for _, e := range trace {
		if isFaultKind(e.Kind) {
			traceFaultCounts[faultKey(e.Kind, e.At)]++
		}
	}
	for pos := range ordered {
		f := ordered[pos].ev.Fault
		if f == nil {
			continue
		}
		sf := scheduleFault{pos: pos, at: ordered[pos].ev.At, kind: f.Kind, f: *f}
		schedFaults = append(schedFaults, sf)
	}
	faultPositions := make(map[string][]int)
	for _, sf := range schedFaults {
		if sf.kind == "crash" || sf.kind == "restart" || sf.kind == "partition" ||
			sf.kind == "heal" || sf.kind == "drop" || sf.kind == "delay" {
			k := faultKey(sf.kind, sf.at)
			faultPositions[k] = append(faultPositions[k], sf.pos)
		}
	}
	// Faults that produce no trace entry of their own (duplicate/reorder
	// always, drop/delay when no message was in flight) still delimit
	// fault-free windows per the regime rules.
	var synthetic []scheduleFault
	for _, sf := range schedFaults {
		switch sf.kind {
		case "duplicate", "reorder":
			synthetic = append(synthetic, sf)
		case "drop", "delay":
			if traceFaultCounts[faultKey(sf.kind, sf.at)] == 0 {
				synthetic = append(synthetic, sf)
			}
		}
	}
	sort.SliceStable(synthetic, func(i, j int) bool {
		if synthetic[i].at != synthetic[j].at {
			return synthetic[i].at < synthetic[j].at
		}
		return synthetic[i].pos < synthetic[j].pos
	})
	nextSynth := 0
	fallbackPos := func(at int64) int {
		// Position of the first schedule event at or after the tick.
		lo, hi := 0, len(ordered)
		for lo < hi {
			mid := (lo + hi) / 2
			if ordered[mid].ev.At < at {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		return lo
	}

	windowSeen := make(map[int]*sim.Op)
	ackedOps := make(map[int]bool)
	acceptedOps := make(map[int]bool)
	rejectedOps := make(map[int]bool)
	rejectedClean := make(map[int]bool)

	// checkWindow returns accepted-but-still-in-flight writes that should
	// be carried into the next clean window when a fault boundary truncates
	// this one.
	checkWindow := func(startPos, endPos, endLine int, atBoundary bool) map[int]*sim.Op {
		// Include schedule puts/deletes in this clean window even if the
		// store emitted no trace entry for them.
		for pos := startPos + 1; pos < len(ordered); pos++ {
			if endPos >= 0 && pos >= endPos {
				break
			}
			op := ordered[pos].ev.Op
			if op == nil || (op.Kind != "put" && op.Kind != "delete") {
				continue
			}
			if _, ok := windowSeen[op.ID]; !ok {
				windowSeen[op.ID] = op
			}
		}

		carry := make(map[int]*sim.Op)
		ids := make([]int, 0, len(windowSeen))
		for id := range windowSeen {
			ids = append(ids, id)
		}
		sort.Ints(ids)
		for _, id := range ids {
			if ackedOps[id] {
				continue
			}
			op := windowSeen[id]
			if rejectedOps[id] && !rejectedClean[id] {
				// Refusal during a fault-active window is legal.
				continue
			}
			if atBoundary && acceptedOps[id] && !rejectedOps[id] {
				// The store accepted the write but the fault boundary
				// interrupted the window before an ack could arrive. Do
				// not convict it for this truncated window.
				carry[id] = op
				continue
			}
			out = append(out, violation{
				invariant: "liveness-floor",
				op:        op.ID,
				line:      endLine,
				detail:    fmt.Sprintf("%s %q=%q was not acknowledged in a fault-free window", op.Kind, op.Key, op.Value),
			})
		}
		return carry
	}

	crashed := make(map[int]bool)
	partitioned := make(map[[2]int]bool)
	faultActive := func() bool { return len(crashed) > 0 || len(partitioned) > 0 }

	windowStart := -1
	applyBoundary := func(pos int, at int64, kind string, node, a, b *int, line int) {
		wasClean := !faultActive()
		switch kind {
		case "crash":
			if node != nil {
				crashed[*node] = true
			}
		case "restart":
			if node != nil {
				delete(crashed, *node)
			}
		case "partition":
			if a != nil && b != nil {
				partitioned[[2]int{min(*a, *b), max(*a, *b)}] = true
			}
		case "heal":
			if a != nil && b != nil {
				delete(partitioned, [2]int{min(*a, *b), max(*a, *b)})
			}
		}
		nowClean := !faultActive()
		if wasClean {
			carry := checkWindow(windowStart, pos, line, true)
			if nowClean {
				// Delay/drop/duplicate/reorder do not enter a fault-active
				// window; keep in-flight accepted writes for the next
				// clean window. Entering fault-active drops them because
				// the fault may legally justify a refusal.
				windowSeen = carry
			} else {
				windowSeen = make(map[int]*sim.Op)
			}
		} else {
			windowSeen = make(map[int]*sim.Op)
		}
		// In-flight writes do not stay concurrent across a fault boundary;
		// otherwise one unacked accept during a fault could suppress read
		// checks forever.
		pendingWrites = make(map[string]map[int]bool)
		if nowClean {
			windowStart = pos
		}
	}
	applySynthetic := func(sf scheduleFault, line int) {
		node := sf.f.Node
		a, b := sf.f.A, sf.f.B
		applyBoundary(sf.pos, sf.at, sf.kind, &node, &a, &b, line)
	}
	processSyntheticBefore := func(e Entry, line int) {
		for nextSynth < len(synthetic) {
			sf := synthetic[nextSynth]
			if sf.at > e.At {
				break
			}
			if sf.at == e.At {
				if id, ok := entryOpID(e); ok {
					if pos, ok := opPos[id]; ok && pos < sf.pos {
						break
					}
				}
			}
			applySynthetic(sf, line)
			nextSynth++
		}
	}

	for i, e := range trace {
		line := i + 1
		processSyntheticBefore(e, line)

		if isFaultKind(e.Kind) {
			pos := fallbackPos(e.At)
			if list := faultPositions[faultKey(e.Kind, e.At)]; len(list) > 0 {
				pos = list[0]
				faultPositions[faultKey(e.Kind, e.At)] = list[1:]
			}
			applyBoundary(pos, e.At, e.Kind, e.Node, e.A, e.B, line)
			continue
		}

		clean := !faultActive()

		// Global ack/pending state is updated in every window: an ack is
		// a promise regardless of faults, and later reads depend on it.
		updateGlobal(e)

		if op := opFor(ops, e); op != nil {
			switch e.Kind {
			case "accept":
				acceptedOps[op.ID] = true
			case "ack":
				ackedOps[op.ID] = true
			case "reject":
				rejectedOps[op.ID] = true
				if clean {
					rejectedClean[op.ID] = true
				} else {
					delete(windowSeen, op.ID)
				}
			}
		}

		if !clean {
			continue
		}

		if op := opFor(ops, e); op != nil {
			if op.Kind == "put" || op.Kind == "delete" {
				if _, ok := windowSeen[op.ID]; !ok {
					windowSeen[op.ID] = op
				}
			}
		}
		if e.Kind == "read" {
			id, ok := entryOpID(e)
			if !ok {
				continue
			}
			op := ops[id]
			if op == nil {
				continue
			}
			if len(pendingWrites[op.Key]) > 0 {
				// Read concurrent with an in-flight write: two legal answers.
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
						invariant: "liveness-floor",
						op:        id,
						line:      line,
						detail:    fmt.Sprintf("get %q returned %q, want miss after acked delete", op.Key, value),
					})
				}
				continue
			}
			if !found || value != state.value {
				out = append(out, violation{
					invariant: "liveness-floor",
					op:        id,
					line:      line,
					detail:    fmt.Sprintf("get %q returned (%q, %v), want (%q, true)", op.Key, value, found, state.value),
				})
			}
		}
	}
	endLine := len(trace)
	for nextSynth < len(synthetic) {
		applySynthetic(synthetic[nextSynth], endLine)
		nextSynth++
	}
	if !faultActive() {
		checkWindow(windowStart, -1, endLine, false)
	}
	return out
}
