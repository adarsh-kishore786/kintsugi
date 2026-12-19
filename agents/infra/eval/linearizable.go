package main

import (
	"fmt"
	"sort"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/tools/verify"
)

// linOp is one completed operation in the per-key history.
type linOp struct {
	id       int
	kind     string // put | delete | get
	key      string
	value    string
	found    bool
	invoke   int64
	complete int64
}

// checkLinearizable checks the completed-operation history (acknowledged
// writes and completed reads) against a sequential KV specification with
// real-time ordering: if op A completes before op B starts, A must be
// ordered before B. Operations on different keys commute, so each key is
// checked independently with a bounded backtracking search (Wing-Gong
// style). Unacknowledged writes and reads without an effect are treated
// as pending and excluded.
func checkLinearizable(sched sim.Schedule, trace verify.Trace) (bool, string) {
	ops := map[int]*linOp{}
	for _, ev := range sched.Events {
		if ev.Op == nil {
			continue
		}
		ops[ev.Op.ID] = &linOp{
			id:     ev.Op.ID,
			kind:   ev.Op.Kind,
			key:    ev.Op.Key,
			value:  ev.Op.Value,
			invoke: ev.At,
		}
	}
	completed := map[int]bool{}
	for _, e := range trace {
		if e.Op == nil {
			continue
		}
		op := ops[*e.Op]
		if op == nil {
			continue
		}
		switch e.Kind {
		case "ack":
			if op.kind == "put" || op.kind == "delete" {
				op.complete = e.At
				completed[op.id] = true
			}
		case "read":
			if op.kind == "get" {
				op.complete = e.At
				completed[op.id] = true
				if e.Found != nil {
					op.found = *e.Found
				}
				if e.Value != nil {
					op.value = *e.Value
				}
			}
		}
	}
	byKey := map[string][]linOp{}
	for _, op := range ops {
		if !completed[op.id] {
			continue
		}
		byKey[op.key] = append(byKey[op.key], *op)
	}
	keys := make([]string, 0, len(byKey))
	for k := range byKey {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		hist := byKey[key]
		sort.Slice(hist, func(i, j int) bool {
			if hist[i].invoke != hist[j].invoke {
				return hist[i].invoke < hist[j].invoke
			}
			return hist[i].id < hist[j].id
		})
		ok, detail := linearizeKey(key, hist)
		if !ok {
			return false, detail
		}
	}
	return true, ""
}

// linearizeKey searches for a sequential order of one key's history that
// satisfies the per-op return values and real-time ordering.
func linearizeKey(key string, hist []linOp) (bool, string) {
	const budget = 200000
	nodes := 0
	done := make([]bool, len(hist))
	var dfs func(present bool, value string, depth int) bool
	dfs = func(present bool, value string, depth int) bool {
		if depth == len(hist) {
			return true
		}
		nodes++
		if nodes > budget {
			return false
		}
		// Earliest completion among pending ops bounds the next
		// linearization point.
		var minComplete int64
		first := true
		for i, op := range hist {
			if done[i] {
				continue
			}
			if first || op.complete < minComplete {
				minComplete = op.complete
				first = false
			}
		}
		for i, op := range hist {
			if done[i] || op.invoke > minComplete {
				continue
			}
			switch op.kind {
			case "put":
				done[i] = true
				if dfs(true, op.value, depth+1) {
					return true
				}
				done[i] = false
			case "delete":
				done[i] = true
				if dfs(false, "", depth+1) {
					return true
				}
				done[i] = false
			case "get":
				if op.found != present {
					continue
				}
				if op.found && op.value != value {
					continue
				}
				done[i] = true
				if dfs(present, value, depth+1) {
					return true
				}
				done[i] = false
			}
		}
		return false
	}
	if dfs(false, "", 0) {
		return true, ""
	}
	if nodes > budget {
		return false, fmt.Sprintf("key %q: linearizability search budget exceeded", key)
	}
	return false, fmt.Sprintf("key %q: no linearization satisfies the read/write history", key)
}
