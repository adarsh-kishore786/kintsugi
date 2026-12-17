package sim_test

import (
	"strings"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
)

func TestDelayFaultDelaysInFlightMessage(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  42,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
			{At: 1, Fault: &sim.Fault{Kind: "delay", A: 0, B: 1, Ticks: 2}},
		},
	}

	trace := sim.NewWithStepper(schedule, func() sim.Stepper { return newContractStore(schedule.Nodes) }).Run()
	checkSemantics(t, schedule, func() sim.Stepper { return newContractStore(schedule.Nodes) }, trace)

	want := strings.Join([]string{
		`{"at":0,"kind":"accept","node":0,"op":1}`,
		`{"at":0,"kind":"send","from":0,"to":1,"msg":{"type":"replicate","op":1,"key":"alpha","value":"2"}}`,
		`{"at":0,"kind":"send","from":0,"to":2,"msg":{"type":"replicate","op":1,"key":"alpha","value":"2"}}`,
		`{"at":0,"kind":"ack","node":0,"op":1}`,
		`{"at":1,"kind":"delay","from":0,"to":1,"ticks":2}`,
		`{"at":3,"kind":"deliver","from":0,"to":2}`,
		`{"at":3,"kind":"confirm","from":2,"to":0,"op":1}`,
		`{"at":5,"kind":"deliver","from":0,"to":1}`,
		`{"at":5,"kind":"confirm","from":1,"to":0,"op":1}`,
		"",
	}, "\n")
	assertTraceJSONL(t, trace, want)
}

func TestReorderFaultReversesInFlightDeliveryOrder(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  42,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "1", To: 0}},
			{At: 1, Op: &sim.Op{ID: 2, Client: 1, Kind: "put", Key: "beta", Value: "2", To: 0}},
			{At: 2, Fault: &sim.Fault{Kind: "reorder", A: 0, B: 1}},
		},
	}

	trace := sim.NewWithStepper(schedule, func() sim.Stepper { return newContractStore(schedule.Nodes) }).Run()
	checkSemantics(t, schedule, func() sim.Stepper { return newContractStore(schedule.Nodes) }, trace)

	want := strings.Join([]string{
		`{"at":0,"kind":"accept","node":0,"op":1}`,
		`{"at":0,"kind":"send","from":0,"to":1,"msg":{"type":"replicate","op":1,"key":"alpha","value":"1"}}`,
		`{"at":0,"kind":"send","from":0,"to":2,"msg":{"type":"replicate","op":1,"key":"alpha","value":"1"}}`,
		`{"at":0,"kind":"ack","node":0,"op":1}`,
		`{"at":1,"kind":"accept","node":0,"op":2}`,
		`{"at":1,"kind":"send","from":0,"to":1,"msg":{"type":"replicate","op":2,"key":"beta","value":"2"}}`,
		`{"at":1,"kind":"send","from":0,"to":2,"msg":{"type":"replicate","op":2,"key":"beta","value":"2"}}`,
		`{"at":1,"kind":"ack","node":0,"op":2}`,
		`{"at":3,"kind":"deliver","from":0,"to":1}`,
		`{"at":3,"kind":"confirm","from":1,"to":0,"op":2}`,
		`{"at":3,"kind":"deliver","from":0,"to":2}`,
		`{"at":3,"kind":"confirm","from":2,"to":0,"op":1}`,
		`{"at":3,"kind":"deliver","from":0,"to":1}`,
		`{"at":3,"kind":"confirm","from":1,"to":0,"op":1}`,
		`{"at":4,"kind":"deliver","from":0,"to":2}`,
		`{"at":4,"kind":"confirm","from":2,"to":0,"op":2}`,
		"",
	}, "\n")
	assertTraceJSONL(t, trace, want)
}

func TestDuplicateFaultDuplicatesInFlightMessage(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  42,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
			{At: 1, Fault: &sim.Fault{Kind: "duplicate", A: 0, B: 1}},
		},
	}

	trace := sim.NewWithStepper(schedule, func() sim.Stepper { return newContractStore(schedule.Nodes) }).Run()
	checkSemantics(t, schedule, func() sim.Stepper { return newContractStore(schedule.Nodes) }, trace)

	want := strings.Join([]string{
		`{"at":0,"kind":"accept","node":0,"op":1}`,
		`{"at":0,"kind":"send","from":0,"to":1,"msg":{"type":"replicate","op":1,"key":"alpha","value":"2"}}`,
		`{"at":0,"kind":"send","from":0,"to":2,"msg":{"type":"replicate","op":1,"key":"alpha","value":"2"}}`,
		`{"at":0,"kind":"ack","node":0,"op":1}`,
		`{"at":3,"kind":"deliver","from":0,"to":1}`,
		`{"at":3,"kind":"confirm","from":1,"to":0,"op":1}`,
		`{"at":3,"kind":"deliver","from":0,"to":2}`,
		`{"at":3,"kind":"confirm","from":2,"to":0,"op":1}`,
		`{"at":3,"kind":"deliver","from":0,"to":1}`,
		`{"at":3,"kind":"confirm","from":1,"to":0,"op":1}`,
		"",
	}, "\n")
	assertTraceJSONL(t, trace, want)
}

func TestDropFaultDropsInFlightMessage(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  42,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
			{At: 1, Fault: &sim.Fault{Kind: "drop", A: 0, B: 1}},
		},
	}

	trace := sim.NewWithStepper(schedule, func() sim.Stepper { return newContractStore(schedule.Nodes) }).Run()
	checkSemantics(t, schedule, func() sim.Stepper { return newContractStore(schedule.Nodes) }, trace)

	want := strings.Join([]string{
		`{"at":0,"kind":"accept","node":0,"op":1}`,
		`{"at":0,"kind":"send","from":0,"to":1,"msg":{"type":"replicate","op":1,"key":"alpha","value":"2"}}`,
		`{"at":0,"kind":"send","from":0,"to":2,"msg":{"type":"replicate","op":1,"key":"alpha","value":"2"}}`,
		`{"at":0,"kind":"ack","node":0,"op":1}`,
		`{"at":1,"kind":"drop","from":0,"to":1}`,
		`{"at":3,"kind":"deliver","from":0,"to":2}`,
		`{"at":3,"kind":"confirm","from":2,"to":0,"op":1}`,
		"",
	}, "\n")
	assertTraceJSONL(t, trace, want)
}
