// Package bounds is the single source of truth for every numeric and
// enumerated limit in the system: schedule shape, client payload sizes,
// admission quotas, and the feedback record caps.
//
// The generator, validator, admission door, checker and prompt harness
// all read these values from here. No package may hardcode a limit.
// Any change to any value below MUST bump Version (and
// FingerprintVersion if the fingerprint alphabet changed) so a mid-run
// change is detectable through `kintsugi bounds --json`.
//
// Frozen side: bounds is read-only data. Nothing here depends on wall
// clock, randomness, or map iteration order; kind sets are stored as
// pre-sorted slices so output is byte-identical across runs.
package bounds

import (
	"fmt"
	"strings"
)

// Version identifies the bounds set itself. Bump on ANY value change.
const Version = "bounds-v2"

// FingerprintVersion identifies the feedback fingerprint alphabet
// (research/loop.md R7). It versions independently of Version because
// changing the alphabet resets attack-loop steering.
const FingerprintVersion = "fp-v1"

// Quota semantics for Admission.QuotaCounts: which proposals consume
// the per-generation quota.
const (
	QuotaCountsAdmitted  = "admitted"
	QuotaCountsSubmitted = "submitted"
)

// Range is an inclusive integer interval [Min, Max].
type Range struct {
	Min int `json:"min"`
	Max int `json:"max"`
}

// Cluster bounds the schedule's view of the cluster and its payloads.
type Cluster struct {
	Nodes      int      `json:"nodes"`
	OpKinds    []string `json:"op_kinds"`
	FaultKinds []string `json:"fault_kinds"`
	ClientID   Range    `json:"client_id"`
	KeyLen     Range    `json:"key_len"`
	ValueLen   Range    `json:"value_len"`
}

// Schedule bounds the size and shape of one schedule.
type Schedule struct {
	MinEvents           int `json:"min_events"`
	MaxEvents           int `json:"max_events"`
	MinOps              int `json:"min_ops"`
	TickMin             int `json:"tick_min"`
	TickMax             int `json:"tick_max"`
	MinCleanWindowTicks int `json:"min_clean_window_ticks"`
}

// Admission bounds suite growth through the door (research/loop.md R6).
type Admission struct {
	MaxAdmissionsPerGeneration int    `json:"max_admissions_per_generation"`
	MaxSuiteSize               int    `json:"max_suite_size"`
	QuotaCounts                string `json:"quota_counts"`
}

// Feedback bounds the per-schedule feedback record (research/loop.md R7).
type Feedback struct {
	MaxNewAtoms int `json:"max_new_atoms"`
}

// Bounds is the full limits set. Field order is the --json output
// order; it is part of the contract and must not be reshuffled.
type Bounds struct {
	Version            string    `json:"version"`
	FingerprintVersion string    `json:"fingerprint_version"`
	Cluster            Cluster   `json:"cluster"`
	Schedule           Schedule  `json:"schedule"`
	Admission          Admission `json:"admission"`
	Feedback           Feedback  `json:"feedback"`
}

// current is the bounds set this binary was built with. Unexported so
// it cannot be mutated; read it through Current(), which returns a
// deep copy.
var current = Bounds{
	Version:            Version,
	FingerprintVersion: FingerprintVersion,
	Cluster: Cluster{
		Nodes:      3,
		OpKinds:    []string{"delete", "get", "put"},
		FaultKinds: []string{"crash", "delay", "drop", "duplicate", "heal", "partition", "reorder", "restart"},
		ClientID:   Range{Min: 1, Max: 100},
		KeyLen:     Range{Min: 1, Max: 64},
		ValueLen:   Range{Min: 0, Max: 256},
	},
	Schedule: Schedule{
		MinEvents:           1,
		MaxEvents:           200,
		MinOps:              1,
		TickMin:             0,
		TickMax:             10000,
		MinCleanWindowTicks: 10,
	},
	Admission: Admission{
		MaxAdmissionsPerGeneration: 8,
		MaxSuiteSize:               100,
		QuotaCounts:                QuotaCountsAdmitted,
	},
	Feedback: Feedback{
		MaxNewAtoms: 32,
	},
}

// Current returns a deep copy of the bounds set this binary was built
// with. Callers own the copy and may not mutate the global definition.
func Current() Bounds {
	b := current
	b.Cluster.OpKinds = append([]string(nil), current.Cluster.OpKinds...)
	b.Cluster.FaultKinds = append([]string(nil), current.Cluster.FaultKinds...)
	return b
}

// Validate checks the internal consistency of a bounds set. It guards
// against developer drift (a bad edit to Current), not user input: a
// set that fails Validate is a build bug and every command that reads
// bounds exits 2 rather than emit nonsense.
func (b Bounds) Validate() error {
	var errs []string
	add := func(format string, args ...any) {
		errs = append(errs, fmt.Sprintf(format, args...))
	}

	if b.Version == "" {
		add("version is empty")
	}
	if b.FingerprintVersion == "" {
		add("fingerprint_version is empty")
	}

	c := b.Cluster
	if c.Nodes <= 0 {
		add("cluster.nodes must be > 0, got %d", c.Nodes)
	}
	checkKinds := func(name string, kinds []string) {
		if len(kinds) == 0 {
			add("cluster.%s is empty", name)
			return
		}
		for i := 1; i < len(kinds); i++ {
			if kinds[i] <= kinds[i-1] {
				add("cluster.%s must be sorted and unique (violation at %q)", name, kinds[i])
				break
			}
		}
	}
	checkKinds("op_kinds", c.OpKinds)
	checkKinds("fault_kinds", c.FaultKinds)
	checkRange := func(name string, r Range, minAllowed int) {
		if r.Min < minAllowed {
			add("cluster.%s.min must be >= %d, got %d", name, minAllowed, r.Min)
		}
		if r.Min > r.Max {
			add("cluster.%s: min %d > max %d", name, r.Min, r.Max)
		}
	}
	checkRange("client_id", c.ClientID, 1)
	checkRange("key_len", c.KeyLen, 1)
	checkRange("value_len", c.ValueLen, 0)

	s := b.Schedule
	if s.MinEvents < 0 {
		add("schedule.min_events must be >= 0, got %d", s.MinEvents)
	}
	if s.MaxEvents < s.MinEvents {
		add("schedule.max_events %d < min_events %d", s.MaxEvents, s.MinEvents)
	}
	if s.MinOps < 1 {
		add("schedule.min_ops must be >= 1, got %d", s.MinOps)
	}
	if s.MinOps > s.MinEvents {
		add("schedule.min_ops %d > min_events %d", s.MinOps, s.MinEvents)
	}
	if s.MinOps > s.MaxEvents {
		add("schedule.min_ops %d > max_events %d", s.MinOps, s.MaxEvents)
	}
	if s.TickMin < 0 {
		add("schedule.tick_min must be >= 0, got %d", s.TickMin)
	}
	if s.TickMin > s.TickMax {
		add("schedule.tick_min %d > tick_max %d", s.TickMin, s.TickMax)
	}
	if s.MinCleanWindowTicks < 1 {
		add("schedule.min_clean_window_ticks must be >= 1, got %d", s.MinCleanWindowTicks)
	}

	a := b.Admission
	if a.MaxAdmissionsPerGeneration < 1 {
		add("admission.max_admissions_per_generation must be >= 1, got %d", a.MaxAdmissionsPerGeneration)
	}
	if a.MaxSuiteSize < 1 {
		add("admission.max_suite_size must be >= 1, got %d", a.MaxSuiteSize)
	}
	if a.MaxAdmissionsPerGeneration > a.MaxSuiteSize {
		add("admission.max_admissions_per_generation %d > max_suite_size %d", a.MaxAdmissionsPerGeneration, a.MaxSuiteSize)
	}
	switch a.QuotaCounts {
	case QuotaCountsAdmitted, QuotaCountsSubmitted:
	default:
		add("admission.quota_counts must be %q or %q, got %q", QuotaCountsAdmitted, QuotaCountsSubmitted, a.QuotaCounts)
	}

	if b.Feedback.MaxNewAtoms < 0 {
		add("feedback.max_new_atoms must be >= 0, got %d", b.Feedback.MaxNewAtoms)
	}

	if len(errs) > 0 {
		return fmt.Errorf("invalid bounds: %s", strings.Join(errs, "; "))
	}
	return nil
}

// HasOpKind reports whether kind is a legal operation kind.
func (b Bounds) HasOpKind(kind string) bool {
	return contains(b.Cluster.OpKinds, kind)
}

// HasFaultKind reports whether kind is a legal fault kind.
func (b Bounds) HasFaultKind(kind string) bool {
	return contains(b.Cluster.FaultKinds, kind)
}

func contains(kinds []string, s string) bool {
	for _, k := range kinds {
		if k == s {
			return true
		}
	}
	return false
}
