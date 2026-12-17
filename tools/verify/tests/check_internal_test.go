package verify_test

import (
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/tools/verify"
)

func TestCheckMonotonicReadsDirect(t *testing.T) {
	schedule := sim.Schedule{
		Events: []sim.Event{
			{Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "old", To: 0}},
			{Op: &sim.Op{ID: 2, Client: 1, Kind: "put", Key: "alpha", Value: "new", To: 0}},
			{Op: &sim.Op{ID: 3, Client: 1, Kind: "get", Key: "alpha", To: 0}},
			{Op: &sim.Op{ID: 4, Client: 1, Kind: "get", Key: "alpha", To: 1}},
		},
	}
	trace := verify.Trace{
		{At: 0, Kind: "ack", Node: intPtr(0), Op: intPtr(1)},
		{At: 1, Kind: "ack", Node: intPtr(0), Op: intPtr(2)},
		{At: 2, Kind: "read", Node: intPtr(0), Op: intPtr(3), Value: stringPtr("new"), Found: boolPtr(true)},
		{At: 3, Kind: "crash", Node: intPtr(0)},
		{At: 4, Kind: "read", Node: intPtr(1), Op: intPtr(4), Value: stringPtr("old"), Found: boolPtr(true)},
	}

	got := verify.Check(schedule, trace)
	if got.Pass {
		t.Fatal("missed stale-read violation")
	}
	if got.TraceLine != 5 {
		t.Fatalf("violation = %+v, want failure at line 5", got)
	}
}
