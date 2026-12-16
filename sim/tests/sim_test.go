package sim_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
)

func intPtr(v int) *int          { return &v }
func boolPtr(v bool) *bool       { return &v }
func stringPtr(v string) *string { return &v }

func TestParseSchedule(t *testing.T) {
	data := []byte(`{
		"seed": 42,
		"nodes": 3,
		"events": [
			{ "at": 0, "op": { "id": 1, "client": 1, "kind": "put", "key": "alpha", "value": "2", "to": 0 } },
			{ "at": 11, "fault": { "kind": "crash", "node": 0 } },
			{ "at": 20, "fault": { "kind": "partition", "a": 0, "b": 1 } }
		]
	}`)

	s, err := sim.ParseSchedule(data)
	if err != nil {
		t.Fatalf("ParseSchedule returned error: %v", err)
	}
	if s.Seed != 42 || s.Nodes != 3 || len(s.Events) != 3 {
		t.Fatalf("unexpected schedule header: %+v", s)
	}
	if s.Events[0].Op == nil {
		t.Fatal("first event has no op")
	}
	if s.Events[0].Op.ID != 1 || s.Events[0].Op.Client != 1 || s.Events[0].Op.To != 0 {
		t.Fatalf("unexpected op: %+v", s.Events[0].Op)
	}
	if s.Events[1].Fault == nil || s.Events[1].Fault.Kind != "crash" || s.Events[1].Fault.Node != 0 {
		t.Fatalf("unexpected crash fault: %+v", s.Events[1].Fault)
	}
	if s.Events[2].Fault == nil || s.Events[2].Fault.A != 0 || s.Events[2].Fault.B != 1 {
		t.Fatalf("unexpected partition fault: %+v", s.Events[2].Fault)
	}
}

func TestParseScheduleRejectsInvalidJSON(t *testing.T) {
	if _, err := sim.ParseSchedule([]byte(`{not json`)); err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestLoadSchedule(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "schedule.json")
	data := []byte(`{"seed":7,"nodes":1,"events":[]}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write schedule: %v", err)
	}

	s, err := sim.LoadSchedule(path)
	if err != nil {
		t.Fatalf("LoadSchedule returned error: %v", err)
	}
	if s.Seed != 7 || s.Nodes != 1 {
		t.Fatalf("unexpected schedule: %+v", s)
	}
}

func TestStubRunTrace(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  42,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
			{At: 11, Fault: &sim.Fault{Kind: "crash", Node: 0}},
			{At: 15, Op: &sim.Op{ID: 4, Client: 2, Kind: "get", Key: "alpha", To: 1}},
			{At: 20, Fault: &sim.Fault{Kind: "partition", A: 0, B: 1}},
		},
	}

	got, err := sim.Run(schedule).JSONL()
	if err != nil {
		t.Fatalf("JSONL returned error: %v", err)
	}
	want := strings.Join([]string{
		`{"at":0,"kind":"reject","node":0,"op":1,"reason":"refused"}`,
		`{"at":11,"kind":"crash","node":0}`,
		`{"at":15,"kind":"read","node":1,"op":4,"value":"","found":false}`,
		`{"at":20,"kind":"partition","a":0,"b":1}`,
		"",
	}, "\n")
	if string(got) != want {
		t.Fatalf("trace mismatch\n got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRunOrdersSameTickByFileOrder(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  1,
		Nodes: 3,
		Events: []sim.Event{
			{At: 5, Fault: &sim.Fault{Kind: "crash", Node: 0}},
			{At: 5, Fault: &sim.Fault{Kind: "restart", Node: 0}},
			{At: 5, Fault: &sim.Fault{Kind: "partition", A: 0, B: 1}},
		},
	}

	trace := sim.Run(schedule)
	if len(trace) != 3 {
		t.Fatalf("got %d trace entries, want 3", len(trace))
	}
	wantKinds := []string{"crash", "restart", "partition"}
	for i, want := range wantKinds {
		if trace[i].Kind != want {
			t.Fatalf("entry %d kind = %q, want %q", i, trace[i].Kind, want)
		}
	}
}

func TestRunAllFaults(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  2,
		Nodes: 3,
		Events: []sim.Event{
			{At: 1, Fault: &sim.Fault{Kind: "crash", Node: 0}},
			{At: 2, Fault: &sim.Fault{Kind: "restart", Node: 0}},
			{At: 3, Fault: &sim.Fault{Kind: "partition", A: 1, B: 2}},
			{At: 4, Fault: &sim.Fault{Kind: "heal", A: 1, B: 2}},
		},
	}

	got, err := sim.Run(schedule).JSONL()
	if err != nil {
		t.Fatalf("JSONL returned error: %v", err)
	}
	want := strings.Join([]string{
		`{"at":1,"kind":"crash","node":0}`,
		`{"at":2,"kind":"restart","node":0}`,
		`{"at":3,"kind":"partition","a":1,"b":2}`,
		`{"at":4,"kind":"heal","a":1,"b":2}`,
		"",
	}, "\n")
	if string(got) != want {
		t.Fatalf("trace mismatch\n got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRunIsDeterministic(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  99,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "k", Value: "v", To: 0}},
			{At: 2, Op: &sim.Op{ID: 2, Client: 1, Kind: "get", Key: "k", To: 1}},
			{At: 3, Op: &sim.Op{ID: 3, Client: 2, Kind: "delete", Key: "k", To: 2}},
			{At: 4, Fault: &sim.Fault{Kind: "crash", Node: 0}},
		},
	}

	first, err := sim.Run(schedule).JSONL()
	if err != nil {
		t.Fatalf("JSONL returned error: %v", err)
	}
	for i := 0; i < 100; i++ {
		got, err := sim.Run(schedule).JSONL()
		if err != nil {
			t.Fatalf("run %d JSONL returned error: %v", i, err)
		}
		if string(got) != string(first) {
			t.Fatalf("run %d produced different trace\n got:\n%s\nwant:\n%s", i, got, first)
		}
	}
}

func TestTracePreservesZeroIdentityFields(t *testing.T) {
	trace := sim.Trace{
		{
			At:   0,
			Kind: "send",
			From: intPtr(0),
			To:   intPtr(0),
			Msg:  map[string]any{"type": "replicate", "op": 0},
		},
		{
			At:    1,
			Kind:  "read",
			Node:  intPtr(0),
			Op:    intPtr(0),
			Value: stringPtr(""),
			Found: boolPtr(false),
		},
	}

	got, err := trace.JSONL()
	if err != nil {
		t.Fatalf("JSONL returned error: %v", err)
	}
	text := string(got)
	for _, want := range []string{
		`"from":0`,
		`"to":0`,
		`"node":0`,
		`"op":0`,
		`"value":""`,
		`"found":false`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("JSONL missing %s:\n%s", want, text)
		}
	}
}

func TestDelayStub(t *testing.T) {
	s := sim.New(sim.Schedule{Nodes: 3})
	if got := s.Delay(0, 1); got != 1 {
		t.Fatalf("Delay(0,1) = %d, want 1", got)
	}
	if got := s.Delay(2, 0); got != 1 {
		t.Fatalf("Delay(2,0) = %d, want 1", got)
	}
}

func TestNewDefaultsToAtLeastOneNode(t *testing.T) {
	s := sim.New(sim.Schedule{Nodes: 0})
	if len(s.Cluster.Nodes) != 1 {
		t.Fatalf("got %d nodes, want 1", len(s.Cluster.Nodes))
	}
}
