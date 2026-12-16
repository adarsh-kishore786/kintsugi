package sim_test

import (
	"container/heap"
	"fmt"
	"math/rand"
	"reflect"
	"sort"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/store"
)

// semanticLink identifies an undirected network link in the reference model.
type semanticLink struct {
	a int
	b int
}

func makeSemanticLink(a, b int) semanticLink {
	if a > b {
		a, b = b, a
	}
	return semanticLink{a: a, b: b}
}

// semanticDelivery is one in-flight message in the reference model.
type semanticDelivery struct {
	from int
	to   int
	msg  map[string]any
}

// semanticEvent is one queued event in the reference model.
type semanticEvent struct {
	at       int64
	seq      int
	op       *sim.Op
	fault    *sim.Fault
	delivery *semanticDelivery
}

// semanticQueue orders events by (at, seq), matching the simulator contract.
type semanticQueue struct {
	events  []semanticEvent
	nextSeq int
}

func (q *semanticQueue) Len() int { return len(q.events) }

func (q *semanticQueue) Less(i, j int) bool {
	if q.events[i].at != q.events[j].at {
		return q.events[i].at < q.events[j].at
	}
	return q.events[i].seq < q.events[j].seq
}

func (q *semanticQueue) Swap(i, j int) {
	q.events[i], q.events[j] = q.events[j], q.events[i]
}

func (q *semanticQueue) Push(x any) {
	q.events = append(q.events, x.(semanticEvent))
}

func (q *semanticQueue) Pop() any {
	old := q.events
	n := len(old)
	item := old[n-1]
	q.events = old[:n-1]
	return item
}

func (q *semanticQueue) push(e semanticEvent) {
	e.seq = q.nextSeq
	q.nextSeq++
	heap.Push(q, e)
}

func (q *semanticQueue) pop() semanticEvent {
	return heap.Pop(q).(semanticEvent)
}

func (q *semanticQueue) empty() bool {
	return len(q.events) == 0
}

// delaySemanticLink shifts every in-flight delivery crossing l later by ticks.
func (q *semanticQueue) delaySemanticLink(l semanticLink, ticks int64) []semanticDelivery {
	var affected []semanticDelivery
	for i := range q.events {
		if d := q.events[i].delivery; d != nil && makeSemanticLink(d.from, d.to) == l {
			q.events[i].at += ticks
			affected = append(affected, *d)
		}
	}
	heap.Init(q)
	return affected
}

// dropSemanticLink removes every in-flight delivery crossing l.
func (q *semanticQueue) dropSemanticLink(l semanticLink) []semanticDelivery {
	var affected []semanticDelivery
	kept := q.events[:0]
	for _, e := range q.events {
		if d := e.delivery; d != nil && makeSemanticLink(d.from, d.to) == l {
			affected = append(affected, *d)
			continue
		}
		kept = append(kept, e)
	}
	q.events = kept
	heap.Init(q)
	return affected
}

// duplicateSemanticLink enqueues one extra copy of every in-flight delivery
// crossing l.
func (q *semanticQueue) duplicateSemanticLink(l semanticLink) []semanticDelivery {
	var affected []semanticDelivery
	var copies []semanticEvent
	for _, e := range q.events {
		if d := e.delivery; d != nil && makeSemanticLink(d.from, d.to) == l {
			affected = append(affected, *d)
			copies = append(copies, semanticEvent{
				at: e.at,
				delivery: &semanticDelivery{
					from: d.from,
					to:   d.to,
					msg:  copySemanticMsg(d.msg),
				},
			})
		}
	}
	for _, c := range copies {
		q.push(c)
	}
	return affected
}

// reorderSemanticLink reverses the arrival order of every in-flight delivery
// crossing l.
func (q *semanticQueue) reorderSemanticLink(l semanticLink) []semanticDelivery {
	var idxs []int
	for i := range q.events {
		if d := q.events[i].delivery; d != nil && makeSemanticLink(d.from, d.to) == l {
			idxs = append(idxs, i)
		}
	}
	if len(idxs) < 2 {
		return nil
	}

	sort.Slice(idxs, func(i, j int) bool {
		a, b := q.events[idxs[i]], q.events[idxs[j]]
		if a.at != b.at {
			return a.at < b.at
		}
		return a.seq < b.seq
	})

	ats := make([]int64, len(idxs))
	seqs := make([]int, len(idxs))
	for k, idx := range idxs {
		ats[k] = q.events[idx].at
		seqs[k] = q.events[idx].seq
	}
	for k, idx := range idxs {
		rev := len(idxs) - 1 - k
		q.events[idx].at = ats[rev]
		q.events[idx].seq = seqs[rev]
	}
	heap.Init(q)

	affected := make([]semanticDelivery, 0, len(idxs))
	for _, idx := range idxs {
		affected = append(affected, *q.events[idx].delivery)
	}
	return affected
}

// copySemanticMsg deep-copies a message payload.
func copySemanticMsg(msg map[string]any) map[string]any {
	if msg == nil {
		return nil
	}
	out := make(map[string]any, len(msg))
	for k, v := range msg {
		out[k] = copySemanticValue(v)
	}
	return out
}

func copySemanticValue(v any) any {
	switch val := v.(type) {
	case map[string]any:
		return copySemanticMsg(val)
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = copySemanticValue(item)
		}
		return out
	default:
		return v
	}
}

// semanticEffectToEntry converts a store effect into a trace entry.
func semanticEffectToEntry(at int64, effect store.Effect) (sim.Entry, bool) {
	entry := sim.Entry{At: at, Kind: effect.Kind}
	switch effect.Kind {
	case "accept", "ack":
		entry.Node = intPtr(effect.Node)
		entry.Op = intPtr(effect.Op)
	case "reject":
		entry.Node = intPtr(effect.Node)
		entry.Op = intPtr(effect.Op)
		entry.Reason = effect.Reason
	case "read":
		entry.Node = intPtr(effect.Node)
		entry.Op = intPtr(effect.Op)
		entry.Value = stringPtr(effect.Value)
		entry.Found = boolPtr(effect.Found)
	case "send":
		entry.From = intPtr(effect.From)
		entry.To = intPtr(effect.To)
		entry.Msg = copySemanticMsg(effect.Msg)
	case "confirm":
		entry.From = intPtr(effect.From)
		entry.To = intPtr(effect.To)
		entry.Op = intPtr(effect.Op)
	case "claim-coordination":
		entry.Node = intPtr(effect.Node)
		entry.Epoch = intPtr(effect.Epoch)
	case "ballot":
		entry.From = intPtr(effect.From)
		entry.To = intPtr(effect.To)
		entry.Epoch = intPtr(effect.Epoch)
		entry.Granted = boolPtr(effect.Granted)
	case "durable-write":
		entry.Node = intPtr(effect.Node)
		entry.Sequence = intPtr(effect.Sequence)
		entry.Epoch = intPtr(effect.Epoch)
	case "recover":
		entry.Node = intPtr(effect.Node)
		entry.State = copySemanticValue(effect.State)
	default:
		return sim.Entry{}, false
	}
	return entry, true
}

// semanticOpFromMsg extracts the operation id from a message payload.
func semanticOpFromMsg(msg map[string]any) int {
	switch v := msg["op"].(type) {
	case int:
		return v
	case float64:
		return int(v)
	}
	return 0
}

// semanticTrace deterministically calculates the expected trace for a
// schedule and a fresh store instance.
func semanticTrace(schedule sim.Schedule, newStepper func() sim.Stepper) sim.Trace {
	return semanticTraceWithLimit(schedule, newStepper, sim.MaxProcessedEvents)
}

func semanticTraceWithLimit(schedule sim.Schedule, newStepper func() sim.Stepper, limit int) sim.Trace {
	stepper := newStepper()
	crashed := make(map[int]bool)
	partitioned := make(map[semanticLink]bool)
	queue := &semanticQueue{}

	for i, ev := range schedule.Events {
		queue.push(semanticEvent{at: ev.At, seq: i, op: ev.Op, fault: ev.Fault})
	}

	rng := rand.New(rand.NewSource(schedule.Seed))
	trace := sim.Trace{}
	processed := 0

	for !queue.empty() {
		if processed >= limit {
			break
		}
		processed++
		ev := queue.pop()

		if ev.fault != nil {
			trace = append(trace, applySemanticFault(ev.at, ev.fault, queue, crashed, partitioned, stepper, rng)...)
		}
		if ev.op != nil {
			trace = append(trace, semanticStepOp(ev.at, ev.op, crashed, stepper, queue, rng)...)
		}
		if ev.delivery != nil {
			trace = append(trace, semanticDeliver(ev.at, ev.delivery, crashed, partitioned, stepper, queue, rng)...)
		}
	}
	return trace
}

func applySemanticFault(at int64, f *sim.Fault, queue *semanticQueue, crashed map[int]bool, partitioned map[semanticLink]bool, stepper sim.Stepper, rng *rand.Rand) sim.Trace {
	switch f.Kind {
	case "crash":
		crashed[f.Node] = true
		return sim.Trace{{At: at, Kind: "crash", Node: intPtr(f.Node)}}
	case "restart":
		delete(crashed, f.Node)
		trace := sim.Trace{{At: at, Kind: "restart", Node: intPtr(f.Node)}}
		effects := stepper.Step(store.Event{Kind: "restart", Node: f.Node})
		return append(trace, appendSemanticEffects(at, effects, queue, rng)...)
	case "partition":
		l := makeSemanticLink(f.A, f.B)
		partitioned[l] = true
		return sim.Trace{{At: at, Kind: "partition", A: intPtr(f.A), B: intPtr(f.B)}}
	case "heal":
		delete(partitioned, makeSemanticLink(f.A, f.B))
		return sim.Trace{{At: at, Kind: "heal", A: intPtr(f.A), B: intPtr(f.B)}}
	case "delay":
		l := makeSemanticLink(f.A, f.B)
		affected := queue.delaySemanticLink(l, f.Ticks)
		trace := make(sim.Trace, 0, len(affected))
		for _, d := range affected {
			trace = append(trace, sim.Entry{
				At:    at,
				Kind:  "delay",
				From:  intPtr(d.from),
				To:    intPtr(d.to),
				Ticks: int64Ptr(f.Ticks),
			})
		}
		return trace
	case "drop":
		l := makeSemanticLink(f.A, f.B)
		affected := queue.dropSemanticLink(l)
		trace := make(sim.Trace, 0, len(affected))
		for _, d := range affected {
			trace = append(trace, sim.Entry{
				At:   at,
				Kind: "drop",
				From: intPtr(d.from),
				To:   intPtr(d.to),
			})
		}
		return trace
	case "duplicate":
		l := makeSemanticLink(f.A, f.B)
		queue.duplicateSemanticLink(l)
		return nil
	case "reorder":
		l := makeSemanticLink(f.A, f.B)
		queue.reorderSemanticLink(l)
		return nil
	default:
		return sim.Trace{{At: at, Kind: f.Kind}}
	}
}

func semanticStepOp(at int64, op *sim.Op, crashed map[int]bool, stepper sim.Stepper, queue *semanticQueue, rng *rand.Rand) sim.Trace {
	if crashed[op.To] {
		return appendSemanticEffects(at, []store.Effect{{
			Kind:   "reject",
			Node:   op.To,
			Op:     op.ID,
			Reason: "node crashed",
		}}, queue, rng)
	}
	effects := stepper.Step(store.Event{
		Kind:   op.Kind,
		Node:   op.To,
		Op:     op.ID,
		Client: op.Client,
		Key:    op.Key,
		Value:  op.Value,
	})
	return appendSemanticEffects(at, effects, queue, rng)
}

func semanticDeliver(at int64, d *semanticDelivery, crashed map[int]bool, partitioned map[semanticLink]bool, stepper sim.Stepper, queue *semanticQueue, rng *rand.Rand) sim.Trace {
	if crashed[d.from] || crashed[d.to] || partitioned[makeSemanticLink(d.from, d.to)] {
		return sim.Trace{{At: at, Kind: "drop", From: intPtr(d.from), To: intPtr(d.to)}}
	}
	trace := sim.Trace{{At: at, Kind: "deliver", From: intPtr(d.from), To: intPtr(d.to)}}
	effects := stepper.Step(store.Event{
		Kind: "deliver",
		Node: d.to,
		From: d.from,
		To:   d.to,
		Op:   semanticOpFromMsg(d.msg),
		Msg:  d.msg,
	})
	return append(trace, appendSemanticEffects(at, effects, queue, rng)...)
}

func appendSemanticEffects(at int64, effects []store.Effect, queue *semanticQueue, rng *rand.Rand) sim.Trace {
	trace := make(sim.Trace, 0, len(effects))
	for _, effect := range effects {
		entry, ok := semanticEffectToEntry(at, effect)
		if !ok {
			continue
		}
		trace = append(trace, entry)

		if effect.Kind == "send" {
			queue.push(semanticEvent{
				at: at + semanticDelay(effect.From, effect.To, rng),
				delivery: &semanticDelivery{
					from: effect.From,
					to:   effect.To,
					msg:  copySemanticMsg(effect.Msg),
				},
			})
		}
	}
	return trace
}

func semanticBaseLatency(from, to int) int64 {
	l := makeSemanticLink(from, to)
	if l.a == 1 && l.b == 2 {
		return 3
	}
	return 2
}

func semanticDelay(from, to int, rng *rand.Rand) int64 {
	const maxJitter int64 = 1
	return semanticBaseLatency(from, to) + rng.Int63n(maxJitter+1)
}

// checkSemantics verifies that the simulator's trace matches an independently
// calculated reference trace for the same schedule and a fresh store.
func checkSemantics(t *testing.T, schedule sim.Schedule, newStepper func() sim.Stepper, got sim.Trace) {
	t.Helper()
	checkSemanticsWithLimit(t, schedule, newStepper, got, sim.MaxProcessedEvents)
}

func checkSemanticsWithLimit(t *testing.T, schedule sim.Schedule, newStepper func() sim.Stepper, got sim.Trace, limit int) {
	t.Helper()
	if diff := semanticTraceDiff(schedule, newStepper, got, limit); diff != "" {
		t.Fatalf("%s", diff)
	}
}

// semanticTraceDiff returns an empty string when got matches the
// independently calculated reference trace, otherwise a readable diff.
func semanticTraceDiff(schedule sim.Schedule, newStepper func() sim.Stepper, got sim.Trace, limit int) string {
	want := semanticTraceWithLimit(schedule, newStepper, limit)
	if reflect.DeepEqual(want, got) {
		return ""
	}
	wantJSON, err := want.JSONL()
	if err != nil {
		return fmt.Sprintf("semantic trace JSONL: %v", err)
	}
	gotJSON, err := got.JSONL()
	if err != nil {
		return fmt.Sprintf("simulator trace JSONL: %v", err)
	}
	return fmt.Sprintf("semantic trace mismatch\nsemantic:\n%s\nsimulator:\n%s", wantJSON, gotJSON)
}

// assertTraceSemantically runs the simulator, verifies it against the
// independent semantic checker, and then compares it with the explicit
// expected trace. It returns the stepper used by the simulator run so tests
// can inspect store-side state if needed.
func assertTraceSemantically(t *testing.T, schedule sim.Schedule, newStepper func() sim.Stepper, want string) sim.Stepper {
	t.Helper()
	stepper := newStepper()
	trace := sim.NewWithStepper(schedule, stepper).Run()
	checkSemantics(t, schedule, newStepper, trace)
	assertTraceJSONL(t, trace, want)
	return stepper
}
