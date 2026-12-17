package internal

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"

	"github.com/adarsh-kishore786/kintsugi/sim"
)

// Canonicalize returns a copy of s with events stably ordered by tick,
// matching the simulator's (at, file-order) processing order.
func Canonicalize(s sim.Schedule) sim.Schedule {
	out := s
	out.Events = append([]sim.Event(nil), s.Events...)
	sort.SliceStable(out.Events, func(i, j int) bool {
		return out.Events[i].At < out.Events[j].At
	})
	return out
}

// CanonicalJSON returns the deterministic JSON encoding of the
// canonicalized schedule.
func CanonicalJSON(s sim.Schedule) ([]byte, error) {
	return json.Marshal(Canonicalize(s))
}

// ContentHash returns the hex SHA-256 hash of the canonical schedule JSON.
func ContentHash(s sim.Schedule) (string, error) {
	data, err := CanonicalJSON(s)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// DedupResult is the outcome of deduplicating a batch of schedules.
type DedupResult struct {
	Kept       []sim.Schedule
	Hashes     []string
	Duplicates []string
}

// Dedup removes schedules whose content hash is already in existing or
// appeared earlier in schedules. Existing is not mutated.
func Dedup(schedules []sim.Schedule, existing map[string]bool) (DedupResult, error) {
	seen := make(map[string]bool, len(existing)+len(schedules))
	for h := range existing {
		seen[h] = true
	}
	var res DedupResult
	for _, s := range schedules {
		h, err := ContentHash(s)
		if err != nil {
			return DedupResult{}, err
		}
		if seen[h] {
			res.Duplicates = append(res.Duplicates, h)
			continue
		}
		seen[h] = true
		res.Kept = append(res.Kept, s)
		res.Hashes = append(res.Hashes, h)
	}
	return res, nil
}

type indexedEvent struct {
	event sim.Event
	index int
}

func sortedEvents(events []sim.Event) []indexedEvent {
	out := make([]indexedEvent, len(events))
	for i, ev := range events {
		out[i] = indexedEvent{event: ev, index: i}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].event.At < out[j].event.At
	})
	return out
}

// HasQualifyingCleanWindow reports whether there is a fault-free window
// of at least minLen ticks containing a put/delete followed by a later
// get of the same key.
func HasQualifyingCleanWindow(s sim.Schedule, minLen int) bool {
	events := sortedEvents(s.Events)
	tracker := NewFaultTracker(s.Nodes)

	type segment struct {
		events []sim.Event
		start  int64
		end    int64
		hasOps bool
	}
	var cur segment
	clean := !tracker.FaultActive()

	flush := func() bool {
		defer func() {
			cur = segment{}
		}()
		if !clean || !cur.hasOps || len(cur.events) == 0 {
			return false
		}
		if cur.end-cur.start < int64(minLen) {
			return false
		}
		for i, e := range cur.events {
			if e.Op == nil || (e.Op.Kind != "put" && e.Op.Kind != "delete") {
				continue
			}
			for _, e2 := range cur.events[i+1:] {
				if e2.Op != nil && e2.Op.Kind == "get" && e2.Op.Key == e.Op.Key && e2.At > e.At {
					return true
				}
			}
		}
		return false
	}

	for _, ie := range events {
		ev := ie.event
		if ev.Fault != nil {
			if flush() {
				return true
			}
			tracker.Apply(*ev.Fault)
			clean = !tracker.FaultActive()
			continue
		}
		if !cur.hasOps {
			cur.start = ev.At
			cur.hasOps = true
		}
		cur.end = ev.At
		cur.events = append(cur.events, ev)
	}
	return flush()
}
