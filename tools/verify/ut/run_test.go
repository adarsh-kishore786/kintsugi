package verify_test

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/tools/verify"
)

func TestRunInProcessStubFailsLiveness(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  1,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
			{At: 2, Op: &sim.Op{ID: 2, Client: 1, Kind: "get", Key: "alpha", To: 1}},
		},
	}

	got, err := verify.Run(schedule, "")
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if len(got.Trace) != 2 {
		t.Fatalf("got %d trace entries, want 2: %+v", len(got.Trace), got.Trace)
	}
	if got.Truncated {
		t.Fatal("Run unexpectedly reported truncation")
	}
	if got.Verdict.Pass || got.Verdict.Invariant != "liveness-floor" || got.Verdict.Op != 1 {
		t.Fatalf("verdict = %+v, want liveness-floor op 1", got.Verdict)
	}
}

func TestRunStoreDirUsesTempModule(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  1,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
			{At: 2, Op: &sim.Op{ID: 2, Client: 1, Kind: "get", Key: "alpha", To: 1}},
		},
	}

	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	got, err := verify.Run(schedule, filepath.Join(root, "store"))
	if err != nil {
		t.Fatalf("Run with storeDir returned error: %v", err)
	}

	want, err := verify.Run(schedule, "")
	if err != nil {
		t.Fatalf("in-process Run returned error: %v", err)
	}
	if !reflect.DeepEqual(got.Trace, want.Trace) {
		t.Fatalf("temp-module trace differs:\n got: %+v\nwant: %+v", got.Trace, want.Trace)
	}
	if got.Verdict != want.Verdict || got.Truncated != want.Truncated {
		t.Fatalf("temp-module result differs: got %+v, want %+v", got, want)
	}
}
