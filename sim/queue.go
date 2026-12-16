package sim

import (
	"container/heap"
	"sort"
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

// delayLink shifts every in-flight delivery crossing l later by ticks and
// returns the affected deliveries. The heap is re-initialized so the new
// arrival times are honored.
func (q *eventQueue) delayLink(l link, ticks int64) []delivery {
	var affected []delivery
	for i := range q.events {
		if d := q.events[i].delivery; d != nil && makeLink(d.from, d.to) == l {
			q.events[i].at += ticks
			affected = append(affected, *d)
		}
	}
	heap.Init(q)
	return affected
}

// dropLink removes every in-flight delivery crossing l and returns the
// affected deliveries. The heap is re-initialized after removal.
func (q *eventQueue) dropLink(l link) []delivery {
	var affected []delivery
	kept := q.events[:0]
	for _, e := range q.events {
		if d := e.delivery; d != nil && makeLink(d.from, d.to) == l {
			affected = append(affected, *d)
			continue
		}
		kept = append(kept, e)
	}
	q.events = kept
	heap.Init(q)
	return affected
}

// duplicateLink enqueues one extra copy of every in-flight delivery
// crossing l and returns the original deliveries.
func (q *eventQueue) duplicateLink(l link) []delivery {
	var affected []delivery
	var copies []queuedEvent
	for _, e := range q.events {
		if d := e.delivery; d != nil && makeLink(d.from, d.to) == l {
			affected = append(affected, *d)
			copies = append(copies, queuedEvent{
				at: e.at,
				delivery: &delivery{
					from: d.from,
					to:   d.to,
					msg:  copyMsg(d.msg),
				},
			})
		}
	}
	for _, c := range copies {
		q.push(c)
	}
	return affected
}

// reorderLink reverses the arrival order of every in-flight delivery
// crossing l. Arrival times are swapped among the affected events, so the
// messages themselves stay intact but reach the store in the opposite
// order. The heap is re-initialized after the swap.
func (q *eventQueue) reorderLink(l link) []delivery {
	var idxs []int
	for i := range q.events {
		if d := q.events[i].delivery; d != nil && makeLink(d.from, d.to) == l {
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

	affected := make([]delivery, 0, len(idxs))
	for _, idx := range idxs {
		affected = append(affected, *q.events[idx].delivery)
	}
	return affected
}

func (q *eventQueue) empty() bool {
	return len(q.events) == 0
}
