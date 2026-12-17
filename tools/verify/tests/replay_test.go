package verify_test

import (
	"strings"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/tools/verify"
)

func replaySchedule() sim.Schedule {
	return sim.Schedule{
		Seed:  1,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
			{At: 2, Op: &sim.Op{ID: 2, Client: 1, Kind: "get", Key: "alpha", To: 1}},
		},
	}
}

func TestReplayDeterministic(t *testing.T) {
	got, err := verify.Replay(replaySchedule(), 5, nil)
	if err != nil {
		t.Fatalf("Replay returned error: %v", err)
	}
	if !got.OK || got.Runs != 5 {
		t.Fatalf("result = %+v, want OK with 5 runs", got)
	}
}

func TestReplayAgainstMatchingStoredTrace(t *testing.T) {
	schedule := replaySchedule()
	raw, err := sim.New(schedule).Run().JSONL()
	if err != nil {
		t.Fatal(err)
	}

	got, err := verify.Replay(schedule, 3, raw)
	if err != nil {
		t.Fatalf("Replay returned error: %v", err)
	}
	if !got.OK {
		t.Fatalf("result = %+v, want OK", got)
	}
}

func TestReplayAgainstMismatchedStoredTrace(t *testing.T) {
	schedule := replaySchedule()
	raw, err := sim.New(schedule).Run().JSONL()
	if err != nil {
		t.Fatal(err)
	}
	bad := []byte(strings.Replace(string(raw), `"kind":"reject"`, `"kind":"accept"`, 1))

	got, err := verify.Replay(schedule, 2, bad)
	if err != nil {
		t.Fatalf("Replay returned error: %v", err)
	}
	if got.OK || got.FailedRun != 0 || got.FailedLine != 1 {
		t.Fatalf("result = %+v, want stored trace mismatch at line 1", got)
	}
}

func TestReplayRejectsNonPositiveTimes(t *testing.T) {
	if _, err := verify.Replay(replaySchedule(), 0, nil); err == nil {
		t.Fatal("Replay accepted times=0")
	}
}
