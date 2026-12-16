package sim

import (
	"container/heap"
)

// queuedEvent is one item in the simulator's discrete-event queue. It is
// either a schedule event (op or fault) or a generated message delivery.
type queuedEvent struct {
	at       int64
	seq      int
	op       *Op
	fault    *Fault
	delivery *delivery
}

// delivery is one in-flight store message scheduled by a send effect.
type delivery struct {
	from int
	to   int
	msg  map[string]any
}

// eventQueue orders events by (at, seq). seq is monotonic insertion order,
// so same-tick ties are deterministic.
type eventQueue struct {
	events  []queuedEvent
	nextSeq int
}

func (q *eventQueue) Len() int { return len(q.events) }

func (q *eventQueue) Less(i, j int) bool {
	if q.events[i].at != q.events[j].at {
		return q.events[i].at < q.events[j].at
	}
	return q.events[i].seq < q.events[j].seq
}

func (q *eventQueue) Swap(i, j int) {
	q.events[i], q.events[j] = q.events[j], q.events[i]
}

func (q *eventQueue) Push(x any) {
	q.events = append(q.events, x.(queuedEvent))
}

func (q *eventQueue) Pop() any {
	old := q.events
	n := len(old)
	item := old[n-1]
	q.events = old[:n-1]
	return item
}

func (q *eventQueue) push(e queuedEvent) {
	e.seq = q.nextSeq
	q.nextSeq++
	heap.Push(q, e)
}

func (q *eventQueue) pop() queuedEvent {
	return heap.Pop(q).(queuedEvent)
}

func (q *eventQueue) empty() bool {
	return len(q.events) == 0
}
