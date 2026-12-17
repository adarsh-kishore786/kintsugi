package sim_test

import (
	"strings"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
)

func TestScheduleEventsProcessBeforeGeneratedDeliveriesAtSameTick(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  42,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
			{At: 3, Op: &sim.Op{ID: 2, Client: 1, Kind: "get", Key: "alpha", To: 1}},
		},
	}

	trace := sim.NewWithStepper(schedule, func() sim.Stepper { return newContractStore(schedule.Nodes) }).Run()
	checkSemantics(t, schedule, func() sim.Stepper { return newContractStore(schedule.Nodes) }, trace)

	want := strings.Join([]string{
		`{"at":0,"kind":"accept","node":0,"op":1}`,
		`{"at":0,"kind":"send","from":0,"to":1,"msg":{"type":"replicate","op":1,"key":"alpha","value":"2"}}`,
		`{"at":0,"kind":"send","from":0,"to":2,"msg":{"type":"replicate","op":1,"key":"alpha","value":"2"}}`,
		`{"at":0,"kind":"ack","node":0,"op":1}`,
		`{"at":3,"kind":"read","node":1,"op":2,"value":"","found":false}`,
		`{"at":3,"kind":"deliver","from":0,"to":1}`,
		`{"at":3,"kind":"confirm","from":1,"to":0,"op":1}`,
		`{"at":3,"kind":"deliver","from":0,"to":2}`,
		`{"at":3,"kind":"confirm","from":2,"to":0,"op":1}`,
		"",
	}, "\n")
	assertTraceJSONL(t, trace, want)
}
