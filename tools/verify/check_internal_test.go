package verify

import (
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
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
	trace := Trace{
		{At: 0, Kind: "ack", Node: intPtr(0), Op: intPtr(1)},
		{At: 1, Kind: "ack", Node: intPtr(0), Op: intPtr(2)},
		{At: 2, Kind: "read", Node: intPtr(0), Op: intPtr(3), Value: stringPtr("new"), Found: boolPtr(true)},
		{At: 3, Kind: "read", Node: intPtr(1), Op: intPtr(4), Value: stringPtr("old"), Found: boolPtr(true)},
	}

	got := checkMonotonicReads(opMap(schedule), trace)
	if len(got) == 0 {
		t.Fatal("missed monotonic-reads violation")
	}
	if got[0].invariant != "monotonic-reads" || got[0].op != 4 || got[0].line != 4 {
		t.Fatalf("violation = %+v, want monotonic-reads op 4 line 4", got[0])
	}
}

func intPtr(v int) *int          { return &v }
func stringPtr(v string) *string { return &v }
func boolPtr(v bool) *bool       { return &v }
