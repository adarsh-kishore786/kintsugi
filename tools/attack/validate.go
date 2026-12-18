package attack

import (
	"fmt"
	"sort"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/tools/attack/internal"
)

// Issue is one machine-readable validation failure.
type Issue struct {
	Code   string `json:"code"`
	Event  *int   `json:"event,omitempty"`
	Detail string `json:"detail"`
}

// Decision is the result of validating one proposed schedule.
type Decision struct {
	Valid  bool     `json:"valid"`
	Codes  []string `json:"codes,omitempty"`
	Issues []Issue  `json:"issues,omitempty"`
}

type indexedEvent struct {
	event sim.Event
	index int
}

func sortedEvents(events []sim.Event) []indexedEvent {
	out := make([]indexedEvent, len(events))
	for i, ev := range events {
		out[i] = indexedEvent{event: ev, index: i}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].event.At < out[j].event.At
	})
	return out
}

// ValidateOptions carries optional suite/context checks for validation.
type ValidateOptions struct {
	ExistingHashes map[string]bool
	Generation     int
	Submitted      int
	Admitted       int
	SuiteSize      int
}

// Validate checks a schedule against the bounds, schema, fault-state
// legality, and the non-degeneracy floor. It does not write anything.
func Validate(s sim.Schedule) Decision {
	return ValidateWithOptions(s, ValidateOptions{})
}

// ValidateWithOptions validates a schedule plus optional dedup and quota
// checks.
func ValidateWithOptions(s sim.Schedule, opts ValidateOptions) Decision {
	b := internal.Current()
	var issues []Issue
	add := func(code string, event *int, detail string) {
		issues = append(issues, Issue{Code: code, Event: event, Detail: detail})
	}
	evPtr := func(i int) *int { return &i }

	if err := b.Validate(); err != nil {
		add("bounds_invalid", nil, err.Error())
	}

	// Schema and limits.
	if s.Nodes != b.Cluster.Nodes {
		add("nodes_mismatch", nil, fmt.Sprintf("nodes must be %d, got %d", b.Cluster.Nodes, s.Nodes))
	}
	if len(s.Events) < b.Schedule.MinEvents {
		add("events_too_few", nil, fmt.Sprintf("schedule has %d events (min %d)", len(s.Events), b.Schedule.MinEvents))
	}
	if len(s.Events) > b.Schedule.MaxEvents {
		add("events_too_many", nil, fmt.Sprintf("schedule has %d events (max %d)", len(s.Events), b.Schedule.MaxEvents))
	}

	seenOpID := make(map[int]bool)
	ops := 0
	faultSchemaBad := make(map[int]bool)
	for i, e := range s.Events {
		idx := evPtr(i)
		if e.At < int64(b.Schedule.TickMin) || e.At > int64(b.Schedule.TickMax) {
			add("event_tick_out_of_range", idx, fmt.Sprintf("at=%d outside [%d,%d]", e.At, b.Schedule.TickMin, b.Schedule.TickMax))
		}
		if e.Op != nil && e.Fault != nil {
			add("event_has_both_op_and_fault", idx, "event has both op and fault")
		}
		if e.Op == nil && e.Fault == nil {
			add("event_has_neither_op_nor_fault", idx, "event has neither op nor fault")
		}

		if op := e.Op; op != nil {
			ops++
			if op.ID <= 0 {
				add("op_id_nonpositive", idx, fmt.Sprintf("op.id=%d must be > 0", op.ID))
			}
			if seenOpID[op.ID] {
				add("op_id_duplicate", idx, fmt.Sprintf("op.id=%d is not unique", op.ID))
			}
			seenOpID[op.ID] = true
			if op.Client < b.Cluster.ClientID.Min || op.Client > b.Cluster.ClientID.Max {
				add("op_client_out_of_range", idx, fmt.Sprintf("client=%d outside [%d,%d]", op.Client, b.Cluster.ClientID.Min, b.Cluster.ClientID.Max))
			}
			if !b.HasOpKind(op.Kind) {
				add("op_kind_invalid", idx, fmt.Sprintf("op.kind=%q invalid (want %v)", op.Kind, b.Cluster.OpKinds))
			}
			if len(op.Key) < b.Cluster.KeyLen.Min || len(op.Key) > b.Cluster.KeyLen.Max {
				add("op_key_length", idx, fmt.Sprintf("key length %d outside [%d,%d]", len(op.Key), b.Cluster.KeyLen.Min, b.Cluster.KeyLen.Max))
			}
			if len(op.Value) < b.Cluster.ValueLen.Min || len(op.Value) > b.Cluster.ValueLen.Max {
				add("op_value_length", idx, fmt.Sprintf("value length %d outside [%d,%d]", len(op.Value), b.Cluster.ValueLen.Min, b.Cluster.ValueLen.Max))
			}
			if op.To < 0 || op.To >= s.Nodes {
				add("op_to_out_of_range", idx, fmt.Sprintf("op.to=%d outside [0,%d)", op.To, s.Nodes))
			}
		}

		if f := e.Fault; f != nil {
			if !b.HasFaultKind(f.Kind) {
				add("fault_kind_invalid", idx, fmt.Sprintf("fault.kind=%q invalid (want %v)", f.Kind, b.Cluster.FaultKinds))
				faultSchemaBad[i] = true
			}
			switch f.Kind {
			case "crash", "restart":
				if f.Node < 0 || f.Node >= s.Nodes {
					add("fault_node_out_of_range", idx, fmt.Sprintf("fault.node=%d outside [0,%d)", f.Node, s.Nodes))
					faultSchemaBad[i] = true
				}
			case "partition", "heal", "delay", "drop", "duplicate", "reorder":
				if f.A < 0 || f.A >= s.Nodes || f.B < 0 || f.B >= s.Nodes || f.A == f.B {
					add("fault_invalid_link", idx, fmt.Sprintf("%s needs distinct nodes in [0,%d), got %d,%d", f.Kind, s.Nodes, f.A, f.B))
					faultSchemaBad[i] = true
				}
			}
			if f.Kind == "delay" && f.Ticks <= 0 {
				add("fault_delay_ticks_nonpositive", idx, fmt.Sprintf("delay ticks must be > 0, got %d", f.Ticks))
				faultSchemaBad[i] = true
			}
		}
	}
	if ops < b.Schedule.MinOps {
		add("op_count_too_few", nil, fmt.Sprintf("schedule has %d client operations (min %d)", ops, b.Schedule.MinOps))
	}

	// Fault-state legality in simulator order (at, file order).
	events := sortedEvents(s.Events)
	tracker := internal.NewFaultTracker(s.Nodes)
	for _, ie := range events {
		if ie.event.Fault == nil || faultSchemaBad[ie.index] {
			continue
		}
		if issue := tracker.Apply(*ie.event.Fault); issue != nil {
			add(issue.Code, evPtr(ie.index), issue.Detail)
		}
	}

	// R3 non-degeneracy floor.
	if !internal.HasQualifyingCleanWindow(s, b.Schedule.MinCleanWindowTicks) {
		add("schedule_no_clean_window", nil, fmt.Sprintf(
			"no clean window of length >= %d containing a put/delete and a subsequent get of the same key",
			b.Schedule.MinCleanWindowTicks))
	}

	// Dedup against already-known content hashes.
	if res, err := internal.Dedup([]sim.Schedule{s}, opts.ExistingHashes); err != nil {
		add("schedule_hash_error", nil, err.Error())
	} else if len(res.Duplicates) > 0 {
		add("schedule_duplicate", nil, fmt.Sprintf("schedule content hash %s already exists", res.Duplicates[0]))
	}

	// Per-generation quota and suite ceiling when generation context is given.
	if opts.Generation > 0 {
		if fail := internal.CheckQuota(b.Admission, internal.QuotaUsage{
			Submitted: opts.Submitted,
			Admitted:  opts.Admitted,
			SuiteSize: opts.SuiteSize,
		}); fail != nil {
			add(fail.Code, nil, fail.Detail)
		}
	}

	if len(issues) == 0 {
		return Decision{Valid: true}
	}
	codeSet := make(map[string]bool)
	for _, issue := range issues {
		codeSet[issue.Code] = true
	}
	codes := make([]string, 0, len(codeSet))
	for code := range codeSet {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	return Decision{Valid: false, Codes: codes, Issues: issues}
}

// ContentHash returns the canonical content hash used as a schedule id.
func ContentHash(s sim.Schedule) (string, error) {
	return internal.ContentHash(s)
}

// QuotaUsage carries admission counters for one door decision.
type QuotaUsage struct {
	Submitted int
	Admitted  int
	SuiteSize int
}

// QuotaFailure is one quota or suite-ceiling rejection.
type QuotaFailure struct {
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

// CheckQuota reports whether one more proposal may be admitted under the
// built-in admission limits. It returns nil when allowed.
func CheckQuota(usage QuotaUsage) *QuotaFailure {
	b := internal.Current()
	if fail := internal.CheckQuota(b.Admission, internal.QuotaUsage{
		Submitted: usage.Submitted,
		Admitted:  usage.Admitted,
		SuiteSize: usage.SuiteSize,
	}); fail != nil {
		return &QuotaFailure{Code: fail.Code, Detail: fail.Detail}
	}
	return nil
}

// MaxNewAtoms is the built-in cap on feedback new_atoms.
func MaxNewAtoms() int {
	return internal.Current().Feedback.MaxNewAtoms
}
