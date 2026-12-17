// Command demo runs one hardcoded schedule through the simulator, verifies
// the resulting trace with an independent semantic model, and compares the
// simulator trace against a hardcoded expected trace.
//
// Run with:
//
//	go run ./cmd/kintsugi/demo
package main

import (
	"bufio"
	"bytes"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"math/rand"
	"net/http"
	"os"
	"sort"
	"strings"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/store"
)

//go:embed index.html
var indexHTML []byte

const scheduleJSON = `{
  "seed": 42,
  "nodes": 3,
  "events": [
    { "at": 0, "op":    { "id": 1, "client": 1, "kind": "put", "key": "alpha", "value": "1", "to": 0 } },
    { "at": 1, "fault": { "kind": "delay", "a": 0, "b": 1, "ticks": 1 } },
    { "at": 2, "fault": { "kind": "drop", "a": 0, "b": 2 } },
    { "at": 3, "fault": { "kind": "crash", "node": 0 } },
    { "at": 4, "op":    { "id": 2, "client": 1, "kind": "get", "key": "alpha", "to": 1 } },
    { "at": 5, "fault": { "kind": "restart", "node": 0 } },
    { "at": 6, "op":    { "id": 3, "client": 1, "kind": "put", "key": "beta", "value": "2", "to": 0 } }
  ]
}`

const expectedTrace = `{"at":0,"kind":"accept","node":0,"op":1}
{"at":0,"kind":"send","from":0,"to":1,"msg":{"key":"alpha","op":1,"type":"replicate","value":"1"}}
{"at":0,"kind":"send","from":0,"to":2,"msg":{"key":"alpha","op":1,"type":"replicate","value":"1"}}
{"at":0,"kind":"ack","node":0,"op":1}
{"at":1,"kind":"delay","from":0,"to":1,"ticks":1}
{"at":2,"kind":"drop","from":0,"to":2}
{"at":3,"kind":"crash","node":0}
{"at":4,"kind":"read","node":1,"op":2,"value":"","found":false}
{"at":4,"kind":"drop","from":0,"to":1}
{"at":5,"kind":"restart","node":0}
{"at":5,"kind":"recover","node":0,"state":{"entries":[]}}
{"at":6,"kind":"accept","node":0,"op":3}
{"at":6,"kind":"send","from":0,"to":1,"msg":{"key":"beta","op":3,"type":"replicate","value":"2"}}
{"at":6,"kind":"send","from":0,"to":2,"msg":{"key":"beta","op":3,"type":"replicate","value":"2"}}
{"at":6,"kind":"ack","node":0,"op":3}
{"at":8,"kind":"deliver","from":0,"to":1}
{"at":8,"kind":"confirm","op":3,"from":1,"to":0}
{"at":9,"kind":"deliver","from":0,"to":2}
{"at":9,"kind":"confirm","op":3,"from":2,"to":0}
`

type demoResult struct {
	Schedule       string `json:"schedule"`
	SimulatorTrace string `json:"simulator_trace"`
	SemanticTrace  string `json:"semantic_trace"`
	ExpectedTrace  string `json:"expected_trace"`
	SemanticOK     bool   `json:"semantic_ok"`
	ExpectedOK     bool   `json:"expected_ok"`
}

func main() {
	addr := flag.String("addr", ":8090", "HTTP listen address (empty to disable server)")
	flag.Parse()

	result, err := runDemo()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}

	fmt.Println("Schedule:")
	fmt.Println(indent(result.Schedule))
	fmt.Println("Simulator trace:")
	fmt.Print(indent(result.SimulatorTrace))
	fmt.Println("Semantic trace:")
	fmt.Print(indent(result.SemanticTrace))
	fmt.Println("Hardcoded expected trace:")
	fmt.Print(indent(result.ExpectedTrace))
	fmt.Println("Semantic verification:", boolLabel(result.SemanticOK))
	fmt.Println("Hardcoded trace match:", boolLabel(result.ExpectedOK))

	if !result.SemanticOK || !result.ExpectedOK {
		os.Exit(1)
	}

	if *addr != "" {
		serveDemo(*addr)
	}
}

func runDemo() (demoResult, error) {
	schedule, err := sim.ParseSchedule([]byte(scheduleJSON))
	if err != nil {
		return demoResult{}, fmt.Errorf("parse schedule: %w", err)
	}

	simTrace := sim.NewWithStepper(schedule, newDemoStore(schedule.Nodes)).Run()
	semanticTrace := semanticTrace(schedule, func() sim.Stepper { return newDemoStore(schedule.Nodes) })

	simJSON, err := simTrace.JSONL()
	if err != nil {
		return demoResult{}, fmt.Errorf("simulator trace JSONL: %w", err)
	}
	semanticJSON, err := semanticTrace.JSONL()
	if err != nil {
		return demoResult{}, fmt.Errorf("semantic trace JSONL: %w", err)
	}

	return demoResult{
		Schedule:       scheduleJSON,
		SimulatorTrace: string(simJSON),
		SemanticTrace:  string(semanticJSON),
		ExpectedTrace:  expectedTrace,
		SemanticOK:     tracesEqual(simJSON, semanticJSON),
		ExpectedOK:     tracesEqual(simJSON, []byte(expectedTrace)),
	}, nil
}

func serveDemo(addr string) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/demo", func(w http.ResponseWriter, r *http.Request) {
		result, err := runDemo()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/index.html" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(indexHTML)
	})

	url := addr
	if strings.HasPrefix(addr, ":") {
		url = "http://localhost" + addr
	}
	fmt.Printf("\nServing frontend at %s\n", url)
	if err := http.ListenAndServe(addr, mux); err != nil {
		fmt.Fprintf(os.Stderr, "serve demo: %v\n", err)
		os.Exit(1)
	}
}

func boolLabel(ok bool) string {
	if ok {
		return "PASS"
	}
	return "FAIL"
}

func indent(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	for i := range lines {
		lines[i] = "  " + lines[i]
	}
	return strings.Join(lines, "\n") + "\n"
}

func tracesEqual(a, b []byte) bool {
	return normalizeTrace(a) == normalizeTrace(b)
}

func normalizeTrace(data []byte) string {
	sc := bufio.NewScanner(bytes.NewReader(data))
	var lines []string
	for sc.Scan() {
		var obj map[string]any
		if err := json.Unmarshal(sc.Bytes(), &obj); err != nil {
			return "invalid:" + string(data)
		}
		out, err := json.Marshal(obj)
		if err != nil {
			return "invalid:" + string(data)
		}
		lines = append(lines, string(out))
	}
	return strings.Join(lines, "\n")
}

// demoStore is the naive store used by the demo schedule.
type demoStore struct {
	nodes []map[string]string
}

func newDemoStore(n int) *demoStore {
	c := &demoStore{nodes: make([]map[string]string, n)}
	for i := range c.nodes {
		c.nodes[i] = make(map[string]string)
	}
	return c
}

func (c *demoStore) Step(ev store.Event) []store.Effect {
	switch ev.Kind {
	case "put":
		node := ev.Node
		c.nodes[node][ev.Key] = ev.Value
		peers := make([]int, 0, len(c.nodes)-1)
		for i := range c.nodes {
			if i != node {
				peers = append(peers, i)
			}
		}
		effects := []store.Effect{{Kind: "accept", Node: node, Op: ev.Op}}
		for _, peer := range peers {
			effects = append(effects, store.Effect{
				Kind: "send",
				From: node,
				To:   peer,
				Msg: map[string]any{
					"type":  "replicate",
					"op":    ev.Op,
					"key":   ev.Key,
					"value": ev.Value,
				},
			})
		}
		effects = append(effects, store.Effect{Kind: "ack", Node: node, Op: ev.Op})
		return effects

	case "get":
		value, found := c.nodes[ev.Node][ev.Key]
		return []store.Effect{{
			Kind:  "read",
			Node:  ev.Node,
			Op:    ev.Op,
			Value: value,
			Found: found,
		}}

	case "deliver":
		key, _ := ev.Msg["key"].(string)
		value, _ := ev.Msg["value"].(string)
		c.nodes[ev.To][key] = value
		op := 0
		switch v := ev.Msg["op"].(type) {
		case int:
			op = v
		case float64:
			op = int(v)
		}
		return []store.Effect{{Kind: "confirm", From: ev.To, To: ev.From, Op: op}}

	case "restart":
		return []store.Effect{{
			Kind:  "recover",
			Node:  ev.Node,
			State: map[string]any{"entries": []any{}},
		}}

	default:
		return nil
	}
}

// The rest of this file is a small independent semantic model used only by
// the demo. It supports the fault kinds used by the hardcoded schedule:
// put, get, deliver, crash, restart, delay, and drop.
type demoLink struct{ a, b int }

type demoDelivery struct {
	from, to int
	msg      map[string]any
}

type demoEvent struct {
	at       int64
	seq      int
	op       *sim.Op
	fault    *sim.Fault
	delivery *demoDelivery
}

type demoQueue struct {
	events  []demoEvent
	nextSeq int
}

func (q *demoQueue) push(e demoEvent) {
	e.seq = q.nextSeq
	q.nextSeq++
	q.events = append(q.events, e)
}

func (q *demoQueue) pop() demoEvent {
	sort.SliceStable(q.events, func(i, j int) bool {
		if q.events[i].at != q.events[j].at {
			return q.events[i].at < q.events[j].at
		}
		return q.events[i].seq < q.events[j].seq
	})
	e := q.events[0]
	q.events = q.events[1:]
	return e
}

func (q *demoQueue) empty() bool { return len(q.events) == 0 }

func (q *demoQueue) delayLink(l demoLink, ticks int64) []demoDelivery {
	var affected []demoDelivery
	for i := range q.events {
		if d := q.events[i].delivery; d != nil && makeLink(d.from, d.to) == l {
			q.events[i].at += ticks
			affected = append(affected, *d)
		}
	}
	return affected
}

func (q *demoQueue) dropLink(l demoLink) []demoDelivery {
	var affected []demoDelivery
	kept := q.events[:0]
	for _, e := range q.events {
		if d := e.delivery; d != nil && makeLink(d.from, d.to) == l {
			affected = append(affected, *d)
			continue
		}
		kept = append(kept, e)
	}
	q.events = kept
	return affected
}

func makeLink(a, b int) demoLink {
	if a > b {
		a, b = b, a
	}
	return demoLink{a, b}
}

func semanticTrace(schedule sim.Schedule, newStepper func() sim.Stepper) sim.Trace {
	stepper := newStepper()
	crashed := make(map[int]bool)
	partitioned := make(map[demoLink]bool)
	queue := &demoQueue{}

	for _, ev := range schedule.Events {
		queue.push(demoEvent{at: ev.At, op: ev.Op, fault: ev.Fault})
	}

	rng := rand.New(rand.NewSource(schedule.Seed))
	trace := sim.Trace{}

	for !queue.empty() {
		ev := queue.pop()
		if ev.fault != nil {
			trace = append(trace, semanticFault(ev.at, ev.fault, queue, crashed, partitioned, stepper, rng)...)
		}
		if ev.op != nil {
			trace = append(trace, semanticOp(ev.at, ev.op, crashed, stepper, queue, rng)...)
		}
		if ev.delivery != nil {
			trace = append(trace, semanticDeliver(ev.at, ev.delivery, crashed, partitioned, stepper, queue, rng)...)
		}
	}
	return trace
}

func semanticFault(at int64, f *sim.Fault, queue *demoQueue, crashed map[int]bool, partitioned map[demoLink]bool, stepper sim.Stepper, rng *rand.Rand) sim.Trace {
	switch f.Kind {
	case "crash":
		crashed[f.Node] = true
		return sim.Trace{{At: at, Kind: "crash", Node: intptr(f.Node)}}
	case "restart":
		delete(crashed, f.Node)
		trace := sim.Trace{{At: at, Kind: "restart", Node: intptr(f.Node)}}
		effects := stepper.Step(store.Event{Kind: "restart", Node: f.Node})
		return append(trace, semanticEffects(at, effects, queue, rng)...)
	case "partition":
		l := makeLink(f.A, f.B)
		partitioned[l] = true
		return sim.Trace{{At: at, Kind: "partition", A: intptr(f.A), B: intptr(f.B)}}
	case "heal":
		delete(partitioned, makeLink(f.A, f.B))
		return sim.Trace{{At: at, Kind: "heal", A: intptr(f.A), B: intptr(f.B)}}
	case "delay":
		l := makeLink(f.A, f.B)
		affected := queue.delayLink(l, f.Ticks)
		trace := make(sim.Trace, 0, len(affected))
		for _, d := range affected {
			trace = append(trace, sim.Entry{At: at, Kind: "delay", From: intptr(d.from), To: intptr(d.to), Ticks: int64ptr(f.Ticks)})
		}
		return trace
	case "drop":
		l := makeLink(f.A, f.B)
		affected := queue.dropLink(l)
		trace := make(sim.Trace, 0, len(affected))
		for _, d := range affected {
			trace = append(trace, sim.Entry{At: at, Kind: "drop", From: intptr(d.from), To: intptr(d.to)})
		}
		return trace
	default:
		return nil
	}
}

func semanticOp(at int64, op *sim.Op, crashed map[int]bool, stepper sim.Stepper, queue *demoQueue, rng *rand.Rand) sim.Trace {
	if crashed[op.To] {
		return semanticEffects(at, []store.Effect{{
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
	return semanticEffects(at, effects, queue, rng)
}

func semanticDeliver(at int64, d *demoDelivery, crashed map[int]bool, partitioned map[demoLink]bool, stepper sim.Stepper, queue *demoQueue, rng *rand.Rand) sim.Trace {
	if crashed[d.from] || crashed[d.to] || partitioned[makeLink(d.from, d.to)] {
		return sim.Trace{{At: at, Kind: "drop", From: intptr(d.from), To: intptr(d.to)}}
	}
	trace := sim.Trace{{At: at, Kind: "deliver", From: intptr(d.from), To: intptr(d.to)}}
	effects := stepper.Step(store.Event{
		Kind: "deliver",
		Node: d.to,
		From: d.from,
		To:   d.to,
		Op:   opFromMsg(d.msg),
		Msg:  d.msg,
	})
	return append(trace, semanticEffects(at, effects, queue, rng)...)
}

func semanticEffects(at int64, effects []store.Effect, queue *demoQueue, rng *rand.Rand) sim.Trace {
	trace := make(sim.Trace, 0, len(effects))
	for _, effect := range effects {
		entry, ok := semanticEffectToEntry(at, effect)
		if !ok {
			continue
		}
		trace = append(trace, entry)
		if effect.Kind == "send" {
			queue.push(demoEvent{
				at: at + semanticDelay(effect.From, effect.To, rng),
				delivery: &demoDelivery{
					from: effect.From,
					to:   effect.To,
					msg:  copyMsg(effect.Msg),
				},
			})
		}
	}
	return trace
}

func semanticEffectToEntry(at int64, effect store.Effect) (sim.Entry, bool) {
	entry := sim.Entry{At: at, Kind: effect.Kind}
	switch effect.Kind {
	case "accept", "ack":
		entry.Node = intptr(effect.Node)
		entry.Op = intptr(effect.Op)
	case "reject":
		entry.Node = intptr(effect.Node)
		entry.Op = intptr(effect.Op)
		entry.Reason = effect.Reason
	case "read":
		entry.Node = intptr(effect.Node)
		entry.Op = intptr(effect.Op)
		entry.Value = stringptr(effect.Value)
		entry.Found = boolptr(effect.Found)
	case "send":
		entry.From = intptr(effect.From)
		entry.To = intptr(effect.To)
		entry.Msg = copyMsg(effect.Msg)
	case "confirm":
		entry.From = intptr(effect.From)
		entry.To = intptr(effect.To)
		entry.Op = intptr(effect.Op)
	case "recover":
		entry.Node = intptr(effect.Node)
		entry.State = effect.State
	default:
		return sim.Entry{}, false
	}
	return entry, true
}

func semanticDelay(from, to int, rng *rand.Rand) int64 {
	base := int64(2)
	if l := makeLink(from, to); l.a == 1 && l.b == 2 {
		base = 3
	}
	return base + rng.Int63n(2)
}

func opFromMsg(msg map[string]any) int {
	switch v := msg["op"].(type) {
	case int:
		return v
	case float64:
		return int(v)
	}
	return 0
}

func copyMsg(msg map[string]any) map[string]any {
	if msg == nil {
		return nil
	}
	out := make(map[string]any, len(msg))
	for k, v := range msg {
		out[k] = v
	}
	return out
}

func intptr(v int) *int          { return &v }
func int64ptr(v int64) *int64    { return &v }
func boolptr(v bool) *bool       { return &v }
func stringptr(v string) *string { return &v }
