package sim_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
)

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
