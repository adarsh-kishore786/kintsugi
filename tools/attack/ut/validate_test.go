package attack_test

import (
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/tools/attack"
)

func baseSchedule() sim.Schedule {
	return sim.Schedule{
		Seed:  1,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "k", Value: "v", To: 0}},
			{At: 20, Op: &sim.Op{ID: 2, Client: 1, Kind: "get", Key: "k", To: 1}},
		},
	}
}

func hasCode(d attack.Decision, code string) bool {
	for _, c := range d.Codes {
		if c == code {
			return true
		}
	}
	return false
}

func TestValidateAcceptsValidSchedule(t *testing.T) {
	s := baseSchedule()
	s.Events = append(s.Events,
		sim.Event{At: 30, Fault: &sim.Fault{Kind: "crash", Node: 0}},
		sim.Event{At: 40, Fault: &sim.Fault{Kind: "restart", Node: 0}},
		sim.Event{At: 50, Fault: &sim.Fault{Kind: "partition", A: 0, B: 1}},
		sim.Event{At: 60, Fault: &sim.Fault{Kind: "heal", A: 0, B: 1}},
		sim.Event{At: 70, Fault: &sim.Fault{Kind: "delay", A: 0, B: 1, Ticks: 5}},
		sim.Event{At: 80, Fault: &sim.Fault{Kind: "drop", A: 0, B: 1}},
		sim.Event{At: 90, Fault: &sim.Fault{Kind: "duplicate", A: 0, B: 1}},
		sim.Event{At: 100, Fault: &sim.Fault{Kind: "reorder", A: 0, B: 1}},
	)
	got := attack.Validate(s)
	if !got.Valid {
		t.Fatalf("valid schedule rejected: %+v", got)
	}
}

func TestValidateFaultStateLegality(t *testing.T) {
	cases := []struct {
		name   string
		faults []sim.Fault
		want   string
	}{
		{
			name: "crash already down",
			faults: []sim.Fault{
				{Kind: "crash", Node: 0},
				{Kind: "crash", Node: 0},
			},
			want: "fault_crash_node_down",
		},
		{
			name:   "restart already up",
			faults: []sim.Fault{{Kind: "restart", Node: 0}},
			want:   "fault_restart_node_up",
		},
		{
			name:   "heal healthy link",
			faults: []sim.Fault{{Kind: "heal", A: 0, B: 1}},
			want:   "fault_heal_link_healthy",
		},
		{
			name: "partition already partitioned",
			faults: []sim.Fault{
				{Kind: "partition", A: 0, B: 1},
				{Kind: "partition", A: 1, B: 0},
			},
			want: "fault_partition_link_already_partitioned",
		},
		{
			name:   "delay nonpositive ticks",
			faults: []sim.Fault{{Kind: "delay", A: 0, B: 1, Ticks: 0}},
			want:   "fault_delay_ticks_nonpositive",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := baseSchedule()
			at := int64(30)
			for i := range tc.faults {
				f := tc.faults[i]
				s.Events = append(s.Events, sim.Event{At: at, Fault: &f})
				at += 10
			}
			got := attack.Validate(s)
			if got.Valid || !hasCode(got, tc.want) {
				t.Fatalf("decision = %+v, want code %q", got, tc.want)
			}
		})
	}
}

func TestValidateFaultOrderAtSameTick(t *testing.T) {
	s := baseSchedule()
	s.Events = append(s.Events,
		sim.Event{At: 30, Fault: &sim.Fault{Kind: "crash", Node: 0}},
		sim.Event{At: 30, Fault: &sim.Fault{Kind: "restart", Node: 0}},
	)
	if got := attack.Validate(s); !got.Valid {
		t.Fatalf("crash then restart at same tick rejected: %+v", got)
	}

	bad := baseSchedule()
	bad.Events = append(bad.Events,
		sim.Event{At: 30, Fault: &sim.Fault{Kind: "restart", Node: 0}},
		sim.Event{At: 30, Fault: &sim.Fault{Kind: "crash", Node: 0}},
	)
	got := attack.Validate(bad)
	if got.Valid || !hasCode(got, "fault_restart_node_up") {
		t.Fatalf("restart then crash at same tick = %+v, want fault_restart_node_up", got)
	}
}

func TestValidateSchemaAndLimits(t *testing.T) {
	s := baseSchedule()
	s.Nodes = 2
	s.Events = append(s.Events,
		sim.Event{At: 30, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "k", Value: "v", To: 0}},
		sim.Event{At: 40, Op: &sim.Op{ID: 3, Client: 1, Kind: "bogus", Key: "k", Value: "v", To: 0}},
		sim.Event{At: 50, Fault: &sim.Fault{Kind: "bogus"}},
	)
	got := attack.Validate(s)
	if got.Valid {
		t.Fatal("invalid schedule accepted")
	}
	for _, code := range []string{"nodes_mismatch", "op_id_duplicate", "op_kind_invalid", "fault_kind_invalid"} {
		if !hasCode(got, code) {
			t.Errorf("decision missing code %q: %+v", code, got)
		}
	}
}

func TestValidateNonDegeneracyFloor(t *testing.T) {
	tooShort := sim.Schedule{
		Seed:  1,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "k", Value: "v", To: 0}},
			{At: 5, Op: &sim.Op{ID: 2, Client: 1, Kind: "get", Key: "k", To: 1}},
		},
	}
	got := attack.Validate(tooShort)
	if got.Valid || !hasCode(got, "schedule_no_clean_window") {
		t.Fatalf("short clean window = %+v, want schedule_no_clean_window", got)
	}

	splitByFault := sim.Schedule{
		Seed:  1,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "k", Value: "v", To: 0}},
			{At: 5, Fault: &sim.Fault{Kind: "crash", Node: 0}},
			{At: 10, Fault: &sim.Fault{Kind: "restart", Node: 0}},
			{At: 20, Op: &sim.Op{ID: 2, Client: 1, Kind: "get", Key: "k", To: 1}},
		},
	}
	got = attack.Validate(splitByFault)
	if got.Valid || !hasCode(got, "schedule_no_clean_window") {
		t.Fatalf("fault-split schedule = %+v, want schedule_no_clean_window", got)
	}
}
