package sim_test

import (
	"strings"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/store"
)

func TestIntegrationPartitionDelayDropAndHeal(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  42,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
			{At: 1, Fault: &sim.Fault{Kind: "partition", A: 0, B: 1}},
			{At: 2, Fault: &sim.Fault{Kind: "delay", A: 0, B: 1, Ticks: 1}},
			{At: 5, Fault: &sim.Fault{Kind: "heal", A: 0, B: 1}},
			{At: 6, Op: &sim.Op{ID: 2, Client: 1, Kind: "put", Key: "beta", Value: "3", To: 0}},
		},
	}

	trace := sim.NewWithStepper(schedule, func() sim.Stepper { return newContractStore(schedule.Nodes) }).Run()
	checkSemantics(t, schedule, func() sim.Stepper { return newContractStore(schedule.Nodes) }, trace)

	want := strings.Join([]string{
		`{"at":0,"kind":"accept","node":0,"op":1}`,
		`{"at":0,"kind":"send","from":0,"to":1,"msg":{"type":"replicate","op":1,"key":"alpha","value":"2"}}`,
		`{"at":0,"kind":"send","from":0,"to":2,"msg":{"type":"replicate","op":1,"key":"alpha","value":"2"}}`,
		`{"at":0,"kind":"ack","node":0,"op":1}`,
		`{"at":1,"kind":"partition","a":0,"b":1}`,
		`{"at":2,"kind":"delay","from":0,"to":1,"ticks":1}`,
		`{"at":3,"kind":"deliver","from":0,"to":2}`,
		`{"at":3,"kind":"confirm","from":2,"to":0,"op":1}`,
		`{"at":4,"kind":"drop","from":0,"to":1}`,
		`{"at":5,"kind":"heal","a":0,"b":1}`,
		`{"at":6,"kind":"accept","node":0,"op":2}`,
		`{"at":6,"kind":"send","from":0,"to":1,"msg":{"type":"replicate","op":2,"key":"beta","value":"3"}}`,
		`{"at":6,"kind":"send","from":0,"to":2,"msg":{"type":"replicate","op":2,"key":"beta","value":"3"}}`,
		`{"at":6,"kind":"ack","node":0,"op":2}`,
		`{"at":8,"kind":"deliver","from":0,"to":1}`,
		`{"at":8,"kind":"confirm","from":1,"to":0,"op":2}`,
		`{"at":9,"kind":"deliver","from":0,"to":2}`,
		`{"at":9,"kind":"confirm","from":2,"to":0,"op":2}`,
		"",
	}, "\n")
	assertTraceJSONL(t, trace, want)
}

func TestIntegrationCrashRestartQueuedDeliveryAndReject(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  42,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
			{At: 1, Fault: &sim.Fault{Kind: "crash", Node: 0}},
			{At: 2, Op: &sim.Op{ID: 2, Client: 1, Kind: "put", Key: "beta", Value: "3", To: 0}},
			{At: 3, Fault: &sim.Fault{Kind: "restart", Node: 0}},
		},
	}

	trace := sim.NewWithStepper(schedule, func() sim.Stepper { return newContractStore(schedule.Nodes) }).Run()
	checkSemantics(t, schedule, func() sim.Stepper { return newContractStore(schedule.Nodes) }, trace)

	want := strings.Join([]string{
		`{"at":0,"kind":"accept","node":0,"op":1}`,
		`{"at":0,"kind":"send","from":0,"to":1,"msg":{"type":"replicate","op":1,"key":"alpha","value":"2"}}`,
		`{"at":0,"kind":"send","from":0,"to":2,"msg":{"type":"replicate","op":1,"key":"alpha","value":"2"}}`,
		`{"at":0,"kind":"ack","node":0,"op":1}`,
		`{"at":1,"kind":"crash","node":0}`,
		`{"at":2,"kind":"reject","node":0,"op":2,"reason":"node crashed"}`,
		`{"at":3,"kind":"restart","node":0}`,
		`{"at":3,"kind":"recover","node":0,"state":{"entries":[]}}`,
		`{"at":3,"kind":"deliver","from":0,"to":1}`,
		`{"at":3,"kind":"confirm","from":1,"to":0,"op":1}`,
		`{"at":3,"kind":"deliver","from":0,"to":2}`,
		`{"at":3,"kind":"confirm","from":2,"to":0,"op":1}`,
		"",
	}, "\n")
	assertTraceJSONL(t, trace, want)
}

func TestIntegrationFaultStormIsDeterministic(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  42,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "1", To: 0}},
			{At: 1, Fault: &sim.Fault{Kind: "delay", A: 0, B: 1, Ticks: 1}},
			{At: 2, Op: &sim.Op{ID: 2, Client: 1, Kind: "put", Key: "beta", Value: "2", To: 0}},
			{At: 3, Fault: &sim.Fault{Kind: "duplicate", A: 0, B: 1}},
			{At: 4, Fault: &sim.Fault{Kind: "reorder", A: 0, B: 1}},
			{At: 5, Fault: &sim.Fault{Kind: "crash", Node: 0}},
			{At: 6, Fault: &sim.Fault{Kind: "restart", Node: 0}},
			{At: 7, Op: &sim.Op{ID: 3, Client: 2, Kind: "put", Key: "gamma", Value: "3", To: 0}},
			{At: 8, Fault: &sim.Fault{Kind: "partition", A: 0, B: 2}},
			{At: 9, Fault: &sim.Fault{Kind: "heal", A: 0, B: 2}},
			{At: 10, Op: &sim.Op{ID: 4, Client: 2, Kind: "get", Key: "alpha", To: 1}},
		},
	}

	trace := sim.NewWithStepper(schedule, func() sim.Stepper { return newContractStore(schedule.Nodes) }).Run()
	checkSemantics(t, schedule, func() sim.Stepper { return newContractStore(schedule.Nodes) }, trace)

	want := strings.Join([]string{
		`{"at":0,"kind":"accept","node":0,"op":1}`,
		`{"at":0,"kind":"send","from":0,"to":1,"msg":{"type":"replicate","op":1,"key":"alpha","value":"1"}}`,
		`{"at":0,"kind":"send","from":0,"to":2,"msg":{"type":"replicate","op":1,"key":"alpha","value":"1"}}`,
		`{"at":0,"kind":"ack","node":0,"op":1}`,
		`{"at":1,"kind":"delay","from":0,"to":1,"ticks":1}`,
		`{"at":2,"kind":"accept","node":0,"op":2}`,
		`{"at":2,"kind":"send","from":0,"to":1,"msg":{"type":"replicate","op":2,"key":"beta","value":"2"}}`,
		`{"at":2,"kind":"send","from":0,"to":2,"msg":{"type":"replicate","op":2,"key":"beta","value":"2"}}`,
		`{"at":2,"kind":"ack","node":0,"op":2}`,
		`{"at":3,"kind":"deliver","from":0,"to":2}`,
		`{"at":3,"kind":"confirm","from":2,"to":0,"op":1}`,
		`{"at":4,"kind":"deliver","from":0,"to":1}`,
		`{"at":4,"kind":"confirm","from":1,"to":0,"op":2}`,
		`{"at":4,"kind":"deliver","from":0,"to":1}`,
		`{"at":4,"kind":"confirm","from":1,"to":0,"op":1}`,
		`{"at":4,"kind":"deliver","from":0,"to":1}`,
		`{"at":4,"kind":"confirm","from":1,"to":0,"op":2}`,
		`{"at":4,"kind":"deliver","from":0,"to":1}`,
		`{"at":4,"kind":"confirm","from":1,"to":0,"op":1}`,
		`{"at":5,"kind":"crash","node":0}`,
		`{"at":5,"kind":"drop","from":0,"to":2}`,
		`{"at":6,"kind":"restart","node":0}`,
		`{"at":6,"kind":"recover","node":0,"state":{"entries":[]}}`,
		`{"at":7,"kind":"accept","node":0,"op":3}`,
		`{"at":7,"kind":"send","from":0,"to":1,"msg":{"type":"replicate","op":3,"key":"gamma","value":"3"}}`,
		`{"at":7,"kind":"send","from":0,"to":2,"msg":{"type":"replicate","op":3,"key":"gamma","value":"3"}}`,
		`{"at":7,"kind":"ack","node":0,"op":3}`,
		`{"at":8,"kind":"partition","a":0,"b":2}`,
		`{"at":9,"kind":"heal","a":0,"b":2}`,
		`{"at":10,"kind":"read","node":1,"op":4,"value":"1","found":true}`,
		`{"at":10,"kind":"deliver","from":0,"to":1}`,
		`{"at":10,"kind":"confirm","from":1,"to":0,"op":3}`,
		`{"at":10,"kind":"deliver","from":0,"to":2}`,
		`{"at":10,"kind":"confirm","from":2,"to":0,"op":3}`,
		"",
	}, "\n")

	for i := 0; i < 5; i++ {
		trace := sim.NewWithStepper(schedule, func() sim.Stepper { return newContractStore(schedule.Nodes) }).Run()
		assertTraceJSONL(t, trace, want)
	}
}

type mutatingMsgStepper struct {
	delivered []map[string]any
	pending   map[string]any
}

func (m *mutatingMsgStepper) Step(ev store.Event) []store.Effect {
	switch ev := ev.(type) {
	case store.PutEvent:
		msg := map[string]any{
			"type":  "replicate",
			"op":    ev.Op,
			"key":   ev.Key,
			"value": ev.Value,
		}
		m.pending = msg
		return []store.Effect{store.Send{
			From: ev.Node,
			To:   (ev.Node + 1) % 3,
			Msg:  msg,
		}}
	case store.GetEvent:
		// Mutate the previously emitted map on a later event; the
		// simulator must have frozen both the trace entry and the queued
		// delivery payload at emission/scheduling time.
		if m.pending != nil {
			m.pending["value"] = "mutated"
			m.pending["extra"] = "should-not-leak"
		}
		return nil
	case store.DeliverEvent:
		m.delivered = append(m.delivered, ev.Msg)
		return nil
	default:
		return nil
	}
}

func TestIntegrationMessagePayloadIsFrozenAfterStoreMutation(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  1,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "original", To: 0}},
			{At: 1, Op: &sim.Op{ID: 2, Client: 1, Kind: "get", Key: "alpha", To: 0}},
		},
	}

	var stepper *mutatingMsgStepper
	trace := sim.NewWithStepper(schedule, func() sim.Stepper {
		stepper = &mutatingMsgStepper{}
		return stepper
	}).Run()
	checkSemantics(t, schedule, func() sim.Stepper { return &mutatingMsgStepper{} }, trace)

	want := strings.Join([]string{
		`{"at":0,"kind":"send","from":0,"to":1,"msg":{"type":"replicate","op":1,"key":"alpha","value":"original"}}`,
		`{"at":2,"kind":"deliver","from":0,"to":1}`,
		"",
	}, "\n")
	assertTraceJSONL(t, trace, want)

	if len(stepper.delivered) != 1 {
		t.Fatalf("delivered %d messages, want 1", len(stepper.delivered))
	}
	got := stepper.delivered[0]
	if got["value"] != "original" {
		t.Fatalf("delivered message value = %v, want original", got["value"])
	}
	if _, ok := got["extra"]; ok {
		t.Fatalf("delivered message leaked post-emit mutation: %+v", got)
	}
}
