package infra

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/agents/infra/tools"
)

func TestAttackPromptUsesCellNotGlobalDumps(t *testing.T) {
	root := setupTempRepo(t)
	prompt, err := attackUserPrompt(attackInput{
		StoreDir:   filepath.Join(root, "store"),
		Generation: 1,
		Mode:       "mutation",
		Cell: attackCell{
			Key:       "no-lost-acknowledged-write|delay",
			Invariant: "no-lost-acknowledged-write",
			Family:    "delay",
			Faults:    []string{"delay"},
		},
		Parent: &suiteEntry{Name: "seed-001.json", Raw: `{"seed":1,"nodes":3,"events":[]}`},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"## ATTACKABLE INVARIANTS",
		"## SYSTEM-CHECKED FLOOR (NOT ATTACKABLE)",
		"liveness-floor is checked by the system and must NOT be targeted",
		"## TARGET CELL",
		"Target invariant: no-lost-acknowledged-write",
		"Fault family: delay",
		"## DIVERSITY",
		"Fault timing: delay/drop/duplicate/reorder only affect messages already in flight",
		"### PARENT SCHEDULE",
		"seed-001.json",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("attack prompt missing %q", want)
		}
	}
	for _, unwanted := range []string{
		"EXISTING SUITE",
		"PREVIOUS ATTEMPTS",
		"NOVEL BEHAVIOR ATOMS",
		"NEAR-MISS SCHEDULES",
		"CURRENT FAILURES (suite verdicts)",
	} {
		if strings.Contains(prompt, unwanted) {
			t.Fatalf("attack prompt still contains %q", unwanted)
		}
	}
}

func TestHealPromptTwoTierAndFeedback(t *testing.T) {
	root := setupTempRepo(t)
	storeDir := filepath.Join(root, "store")
	suiteDir := filepath.Join(root, "suites", "train")
	failures := []tools.ScheduleResult{
		{Schedule: "seed-001.json", Invariant: "liveness-floor", Op: 1, TraceLine: 3, Detail: "put k not acknowledged", Prefix: []string{`{"at":1,"kind":"accept","op":1}`}},
		{Schedule: "seed-002.json", Invariant: "liveness-floor", Op: 2, TraceLine: 4, Detail: "put k2 not acknowledged"},
		{Schedule: "seed-003.json", Invariant: "monotonic-reads", Op: 3, TraceLine: 5, Detail: "older value"},
		{Schedule: "seed-001.json", Invariant: "coordination-uniqueness", Op: 4, TraceLine: 6, Detail: "split brain"},
		{Schedule: "seed-002.json", Invariant: "durable-write-survive-restart", Op: 5, TraceLine: 7, Detail: "lost durable write"},
	}
	prompt, err := healUserPrompt(healInput{
		StoreDir:   storeDir,
		SuiteDir:   suiteDir,
		Branch:     "kintsugi/gen-001",
		Cycle:      1,
		Failures:   failures,
		PrevPassed: 0,
		Total:      5,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"## Invariant definitions (for this cycle's failures)",
		"## Exemplar failure per invariant",
		"## All failing schedules",
		"failing trace prefix (line numbers = trace lines):",
		"# FAILURE SUMMARY",
		"Replay ONLY failing schedules.",
		"After every patch the cascade re-runs the full suite and reports regressions.",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("heal prompt missing %q", want)
		}
	}
	// Four invariants present; only three get an exemplar, the fourth is a
	// one-liner.
	if got := strings.Count(prompt, "### schedule="); got != 3 {
		t.Fatalf("exemplars = %d, want 3", got)
	}
	if got := strings.Count(prompt, "- schedule=seed-002.json invariant=durable-write-survive-restart"); got < 1 {
		t.Fatalf("one-liner for 4th invariant missing (count %d)", got)
	}
	summaryIdx := strings.Index(prompt, "# FAILURE SUMMARY")
	if summaryIdx < 0 || !strings.Contains(prompt[summaryIdx:], "- schedule=seed-002.json invariant=durable-write-survive-restart") {
		t.Fatalf("failure summary does not repeat the failing schedule")
	}

	feedback := formatOutcomeFeedback(
		tools.Outcome{
			CompileOK:   true,
			Results:     []tools.ScheduleResult{{Schedule: "a.json", Pass: false, Invariant: "liveness-floor"}},
			SuitePassed: 1,
			SuiteTotal:  2,
		},
		"regression",
		"previously passing schedule a.json now fails",
		"abc123",
		[]verdictLine{{Schedule: "a.json", Invariant: "liveness-floor"}},
		[]verdictLine{{Schedule: "b.json", Invariant: "liveness-floor"}},
		2, 8, 2, 2,
	)
	for _, want := range []string{
		"PATCH REJECTED (regression):",
		"patch abc123 discarded; the store is unchanged; attempt 2/8 used.",
		"regressed (passed before, fail now): a.json (liveness-floor)",
		"still failing: b.json (liveness-floor)",
		"An identical resubmission is rejected without evaluation.",
	} {
		if !strings.Contains(feedback, want) {
			t.Fatalf("feedback missing %q:\n%s", want, feedback)
		}
	}
	if strings.Contains(feedback, "call a tool") {
		t.Fatalf("feedback still invites tool loops:\n%s", feedback)
	}

	capFeedback := formatOutcomeFeedback(tools.Outcome{}, "message_flood", "too many messages", "h1", nil, nil, 1, 8, 0, 1)
	if !strings.Contains(capFeedback, "more than 50 sends per committed write") {
		t.Fatalf("cap number missing:\n%s", capFeedback)
	}
}

func TestReplayGuardRejectsPassingSchedule(t *testing.T) {
	hs := &healSession{
		cfg: healConfig{
			SuitePaths: []string{"/tmp/x/seed-001.json"},
			ResultsDir: t.TempDir(),
		},
		failing: map[string]bool{"seed-002.json": true},
	}
	got, err := hs.replayTool(nil, replayArgs{Schedule: "seed-001.json"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.Detail, "already passes") || !strings.Contains(got.Detail, "replay only failing schedules") {
		t.Fatalf("replay guard detail = %q", got.Detail)
	}
}
