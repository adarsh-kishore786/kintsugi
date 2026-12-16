package sim_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/store"
)

// contractStore is a test-only naive store used to reproduce the trace
// examples in the simulator contract. It acks before replication, applies
// writes locally on put, and applies replicated writes on deliver.
type contractStore struct {
	nodes []map[string]string
}

func newContractStore(n int) *contractStore {
	c := &contractStore{nodes: make([]map[string]string, n)}
	for i := range c.nodes {
		c.nodes[i] = make(map[string]string)
	}
	return c
}

func (c *contractStore) Step(ev store.Event) []store.Effect {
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

	case "delete":
		delete(c.nodes[ev.Node], ev.Key)
		return []store.Effect{
			{Kind: "accept", Node: ev.Node, Op: ev.Op},
			{Kind: "ack", Node: ev.Node, Op: ev.Op},
		}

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
		return []store.Effect{{Kind: "recover", Node: ev.Node, State: map[string]any{"entries": []any{}}}}

	default:
		return []store.Effect{{Kind: "reject", Node: ev.Node, Op: ev.Op, Reason: "unknown op"}}
	}
}

func tracesEqual(t *testing.T, got, want string) bool {
	t.Helper()

	gotLines := strings.Split(strings.TrimSpace(got), "\n")
	wantLines := strings.Split(strings.TrimSpace(want), "\n")
	if len(gotLines) != len(wantLines) {
		return false
	}

	for i := range gotLines {
		var g, w map[string]any
		if err := json.Unmarshal([]byte(gotLines[i]), &g); err != nil {
			t.Fatalf("bad generated trace line %d: %v\n%s", i+1, err, gotLines[i])
		}
		if err := json.Unmarshal([]byte(wantLines[i]), &w); err != nil {
			t.Fatalf("bad expected trace line %d: %v\n%s", i+1, err, wantLines[i])
		}
		if !reflect.DeepEqual(g, w) {
			return false
		}
	}
	return true
}

func TestContractPassingTrace(t *testing.T) {
	scheduleJSON := `{
		"seed": 42,
		"nodes": 3,
		"events": [
			{ "at": 0,  "op":    { "id": 1, "client": 1, "kind": "put", "key": "alpha", "value": "2", "to": 0 } },
			{ "at": 11, "fault": { "kind": "crash", "node": 0 } },
			{ "at": 15, "op":    { "id": 4, "client": 2, "kind": "get", "key": "alpha", "to": 1 } },
			{ "at": 20, "fault": { "kind": "partition", "a": 0, "b": 1 } }
		]
	}`

	schedule, err := sim.ParseSchedule([]byte(scheduleJSON))
	if err != nil {
		t.Fatalf("ParseSchedule returned error: %v", err)
	}

	trace := sim.NewWithStepper(schedule, newContractStore(schedule.Nodes)).Run()
	checkSemantics(t, schedule, func() sim.Stepper { return newContractStore(schedule.Nodes) }, trace)
	got, err := trace.JSONL()
	if err != nil {
		t.Fatalf("JSONL returned error: %v", err)
	}

	want := strings.Join([]string{
		`{"at":0,"kind":"accept","node":0,"op":1}`,
		`{"at":0,"kind":"send","from":0,"to":1,"msg":{"type":"replicate","op":1,"key":"alpha","value":"2"}}`,
		`{"at":0,"kind":"send","from":0,"to":2,"msg":{"type":"replicate","op":1,"key":"alpha","value":"2"}}`,
		`{"at":0,"kind":"ack","node":0,"op":1}`,
		`{"at":3,"kind":"deliver","from":0,"to":1}`,
		`{"at":3,"kind":"confirm","from":1,"to":0,"op":1}`,
		`{"at":3,"kind":"deliver","from":0,"to":2}`,
		`{"at":3,"kind":"confirm","from":2,"to":0,"op":1}`,
		`{"at":11,"kind":"crash","node":0}`,
		`{"at":15,"kind":"read","node":1,"op":4,"value":"2","found":true}`,
		`{"at":20,"kind":"partition","a":0,"b":1}`,
		"",
	}, "\n")

	if !tracesEqual(t, string(got), want) {
		t.Fatalf("contract trace mismatch\n got:\n%s\nwant:\n%s", got, want)
	}
}

func TestContractFailingTrace(t *testing.T) {
	scheduleJSON := `{
		"seed": 108,
		"nodes": 3,
		"events": [
			{ "at": 0, "op":    { "id": 1, "client": 1, "kind": "put", "key": "beta", "value": "1", "to": 0 } },
			{ "at": 4, "op":    { "id": 2, "client": 2, "kind": "get", "key": "beta", "to": 1 } },
			{ "at": 5, "op":    { "id": 3, "client": 1, "kind": "put", "key": "alpha", "value": "2", "to": 0 } },
			{ "at": 6, "fault": { "kind": "crash", "node": 0 } },
			{ "at": 8, "op":    { "id": 4, "client": 2, "kind": "get", "key": "alpha", "to": 1 } }
		]
	}`

	schedule, err := sim.ParseSchedule([]byte(scheduleJSON))
	if err != nil {
		t.Fatalf("ParseSchedule returned error: %v", err)
	}

	trace := sim.NewWithStepper(schedule, newContractStore(schedule.Nodes)).Run()
	checkSemantics(t, schedule, func() sim.Stepper { return newContractStore(schedule.Nodes) }, trace)
	got, err := trace.JSONL()
	if err != nil {
		t.Fatalf("JSONL returned error: %v", err)
	}

	want := strings.Join([]string{
		`{"at":0,"kind":"accept","node":0,"op":1}`,
		`{"at":0,"kind":"send","from":0,"to":1,"msg":{"type":"replicate","op":1,"key":"beta","value":"1"}}`,
		`{"at":0,"kind":"send","from":0,"to":2,"msg":{"type":"replicate","op":1,"key":"beta","value":"1"}}`,
		`{"at":0,"kind":"ack","node":0,"op":1}`,
		`{"at":2,"kind":"deliver","from":0,"to":1}`,
		`{"at":2,"kind":"confirm","from":1,"to":0,"op":1}`,
		`{"at":3,"kind":"deliver","from":0,"to":2}`,
		`{"at":3,"kind":"confirm","from":2,"to":0,"op":1}`,
		`{"at":4,"kind":"read","node":1,"op":2,"value":"1","found":true}`,
		`{"at":5,"kind":"accept","node":0,"op":3}`,
		`{"at":5,"kind":"send","from":0,"to":1,"msg":{"type":"replicate","op":3,"key":"alpha","value":"2"}}`,
		`{"at":5,"kind":"send","from":0,"to":2,"msg":{"type":"replicate","op":3,"key":"alpha","value":"2"}}`,
		`{"at":5,"kind":"ack","node":0,"op":3}`,
		`{"at":6,"kind":"crash","node":0}`,
		`{"at":7,"kind":"drop","from":0,"to":2}`,
		`{"at":8,"kind":"read","node":1,"op":4,"value":"","found":false}`,
		`{"at":8,"kind":"drop","from":0,"to":1}`,
		"",
	}, "\n")

	if !tracesEqual(t, string(got), want) {
		t.Fatalf("contract trace mismatch\n got:\n%s\nwant:\n%s", got, want)
	}
}
