package infra

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/adarsh-kishore786/kintsugi/agents/infra/tools"
)

var invariantDefs = map[string]string{
	"no-lost-acknowledged-write":    "Once the trace shows an `ack` for a write op, every later `get` for that key (any window, any client) must return that value or the value of a later acked write to the same key.",
	"monotonic-reads":               "Per client session: once a client's `get` returns value v for key k, no later `get` by the same client returns an older value of k.",
	"coordination-uniqueness":       "Coordination uniqueness: at most one node may emit a coordination claim for a given epoch. Zero claims is also fine.",
	"history-prefix-agreement":      "History prefix agreement: if a store uses a replicated history, entries that share the same sequence and epoch must have identical prefixes.",
	"durable-write-survive-restart": "If a write was durable before a node crashed, that node's recovered state after restart must still contain it.",
	"liveness-floor":                "In any fault-free window: every `put` must be acknowledged, and every `get` must return the last value acked for that key in the trace so far. A fault may justify refusal; absence of protocol may not.",
}

var invariantOrder = []string{
	"liveness-floor",
	"no-lost-acknowledged-write",
	"monotonic-reads",
	"coordination-uniqueness",
	"history-prefix-agreement",
	"durable-write-survive-restart",
}

// storeFiles reads every non-test Go file in the store package directory
// plus its contract, keyed as "store/<name>".
func storeFiles(storeDir string) (map[string]string, error) {
	files := map[string]string{}
	entries, err := os.ReadDir(storeDir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		rel := "store/" + e.Name()
		raw, err := os.ReadFile(filepath.Join(storeDir, e.Name()))
		if err != nil {
			return nil, err
		}
		files[rel] = string(raw)
	}
	if raw, err := os.ReadFile(filepath.Join(storeDir, "contract.md")); err == nil {
		files["store/contract.md"] = string(raw)
	}
	return files, nil
}

// compactJSON removes insignificant whitespace from a JSON document.
func compactJSON(raw []byte) string {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return strings.TrimSpace(string(raw))
	}
	out, err := json.Marshal(v)
	if err != nil {
		return strings.TrimSpace(string(raw))
	}
	return string(out)
}

func isStubStore(files map[string]string) bool {
	api, ok := files["store/api.go"]
	if !ok {
		return false
	}
	if strings.Contains(api, "Put(key, value string) bool { return false }") {
		return true
	}
	return strings.Contains(api, "Put(key, value string) bool {\n\treturn false\n}")
}

// acceptedNote is a one-line description of a previously accepted patch.
type acceptedNote struct {
	AttemptID string
	Invariant string
	Summary   string
}

// failedNote is a failed patch + its mechanical rejection reason.
type failedNote struct {
	Summary string
	Reason  string
}

type healInput struct {
	StoreDir      string
	SuiteDir      string
	Branch        string
	Cycle         int
	Failures      []tools.ScheduleResult
	Accepted      []acceptedNote
	Failed        []failedNote
	PrevPassed    int
	Total         int
	ForceRewrite  bool
	Refactor      bool
	QualityBefore int
}

func healSystemPrompt() string {
	return `You are the heal agent for a 3-node replicated key-value store in Go inside a deterministic fault simulator.

Rules:
- You may ONLY edit files under store/.
- Quality gates reject patches that violate them: NO comments in store/ files you touch (names carry meaning); banned imports in store/: time, math/rand, os, net, fmt, sync; cyclomatic complexity <= 7 per function; function length <= 50 statements; no duplicate function bodies; go vet clean.
- The client API signatures (Put/Get/Delete) and existing store.Event / store.Effect field names are frozen contracts. You may add fields, methods and files under store/, but do not rename or remove existing ones.
- The simulator owns physical facts (message delivery, faults, timing); the store owns every decision. Emit effects through Cluster.Step (see store/contract.md).
- You have read-only tools (replay, list_verdicts, read_store_file, read_schedule) to inspect the current store and test schedules. Use them when you need evidence; they use a turn but help you avoid guessing.
- If a failure says the trace was truncated, the simulator hit its event cap. Look for unbounded message generation or retry loops in the store (for example missing term/fencing checks or endless retries). The trace is partial; do not trust it as complete evidence.
- When you propose a patch, reply with edit blocks ONLY (no prose):

FILE: store/<name>.go
<<<<<<< SEARCH
<exact old lines copied from the file>
=======
<replacement lines>
>>>>>>> REPLACE

or, for a whole-file rewrite:

FILE: store/<name>.go
<<<<<<< FULL
<complete new file content>
>>>>>>> END

Each patch is applied to a temporary copy and evaluated in isolation. A rejected patch is discarded; the store stays at its last accepted state. Every patch must be self-contained against the current store (do not assume a rejected patch was applied).
After each patch the deterministic cascade evaluates it and you receive the result; you may revise and propose again.`
}

func formatFailure(f tools.ScheduleResult, scheduleJSON string, maxPrefix int) string {
	var b strings.Builder
	inv := f.Invariant
	if inv == "" {
		inv = "unknown"
	}
	fmt.Fprintf(&b, "### schedule=%s seed=%d invariant=%s op=%d trace_line=%d\n", f.Schedule, f.Seed, inv, f.Op, f.TraceLine)
	fmt.Fprintf(&b, "definition: %s\n", invariantDefs[inv])
	if f.Detail != "" {
		fmt.Fprintf(&b, "verdict detail: %s\n", f.Detail)
	}
	if f.Truncated {
		b.WriteString("warning: trace hit the simulator event cap and was truncated\n")
	}
	if scheduleJSON != "" {
		fmt.Fprintf(&b, "schedule JSON: %s\n", scheduleJSON)
	}
	if len(f.Prefix) > 0 {
		b.WriteString("failing trace prefix:\n")
		end := len(f.Prefix)
		if end > maxPrefix {
			end = maxPrefix
		}
		for i := 0; i < end; i++ {
			fmt.Fprintf(&b, "%d: %s\n", i+1, f.Prefix[i])
		}
		if len(f.Prefix) > end {
			fmt.Fprintf(&b, "... (%d more lines)\n", len(f.Prefix)-end)
		}
	}
	return b.String()
}

// healUserPrompt renders the initial user message for the heal agent.
func healUserPrompt(in healInput) (string, error) {
	files, err := storeFiles(in.StoreDir)
	if err != nil {
		return "", err
	}
	stub := isStubStore(files)

	var user strings.Builder
	if in.Refactor {
		user.WriteString("# REFACTOR GENERATION\n\n")
		fmt.Fprintf(&user, "The suite is green (%d/%d). This generation improves code quality only: lower the store quality score (current: %d; sum of per-function cyclomatic complexity and statement counts) with NO behavior change. Simplify, merge duplicated logic, split oversized functions, remove dead code.\n\n", in.PrevPassed, in.Total, in.QualityBefore)
		user.WriteString("Acceptance rule: the patch is accepted iff every schedule produces a byte-identical trace before and after (zero behavior change) AND the quality score strictly drops. Any trace difference rejects the patch.\n\n")
	} else {
		user.WriteString("# FAILURES TO FIX\n\n")
		perInv := map[string]int{}
		shown := 0
		omitted := 0
		for _, f := range in.Failures {
			inv := f.Invariant
			if inv == "" {
				inv = "unknown"
			}
			if perInv[inv] >= 3 || shown >= 12 {
				omitted++
				continue
			}
			perInv[inv]++
			shown++
			scheduleJSON := f.MinimizedJSON
			if scheduleJSON == "" {
				if raw, err := os.ReadFile(filepath.Join(in.SuiteDir, f.Schedule)); err == nil {
					scheduleJSON = compactJSON(raw)
				}
			}
			user.WriteString(formatFailure(f, scheduleJSON, 60))
			user.WriteString("\n")
		}
		if omitted > 0 {
			fmt.Fprintf(&user, "(%d more failing schedules not shown; call list_verdicts to see all, replay to inspect one)\n\n", omitted)
		}
	}

	user.WriteString("# STORE CODE MAP (branch " + in.Branch + ")\n\n")
	codemap, err := codeMapYAML(in.StoreDir)
	if err != nil {
		return "", err
	}
	user.WriteString("```yaml\n" + codemap + "\n```\n\n")
	user.WriteString("The map lists every symbol and its line range. Explore the code with the read_store_file tool (path like store/step.go) before you patch. Read only what you need.\n")

	user.WriteString("# HISTORY\n\n")
	if len(in.Accepted) == 0 {
		user.WriteString("Previously accepted patches: (none yet)\n")
	} else {
		user.WriteString("Previously accepted patches (do not regress them):\n")
		acc := in.Accepted
		if len(acc) > 8 {
			acc = acc[len(acc)-8:]
			fmt.Fprintf(&user, "(%d earlier accepted patches omitted)\n", len(in.Accepted)-len(acc))
		}
		for _, a := range acc {
			fmt.Fprintf(&user, "- %s [%s]: %s\n", a.AttemptID, a.Invariant, a.Summary)
		}
	}
	if len(in.Failed) > 0 {
		user.WriteString("\nPreviously failed patches (do not repeat them):\n")
		failed := in.Failed
		if len(failed) > 8 {
			failed = failed[len(failed)-8:]
			fmt.Fprintf(&user, "(%d earlier failed patches omitted)\n", len(in.Failed)-len(failed))
		}
		for _, f := range failed {
			fmt.Fprintf(&user, "- %s -> rejected: %s\n", f.Summary, f.Reason)
		}
	}

	user.WriteString("\n# TASK\n")
	if in.Refactor {
		user.WriteString("Refactor the store for quality only. Do not change any observable behavior: every trace on every schedule must stay byte-identical. Reply with edit blocks.")
		user.WriteString("\n\nStart by reading the code with read_store_file; reply with your edit blocks.\n")
		return user.String(), nil
	}
	if stub {
		user.WriteString("The store is at the stub floor: Put/Get/Delete return false and Step emits no ack/read effects. Implement the minimal protocol needed so the suite passes: in fault-free windows every put must be acknowledged and every get must return the last acknowledged value for that key; the safety invariants must still hold. Emit the proper effects (accept, ack, read, reject) from Cluster.Step and make Put/Get/Delete work as the contract describes.")
	} else {
		user.WriteString("Fix the failures above without breaking any previously passing schedule. Keep the change minimal and correct; emit the proper effects from Cluster.Step.")
	}
	user.WriteString("\n\nAcceptance rule: a patch is accepted iff it causes zero regressions (every previously passing schedule still passes) and a strict improvement (at least one previously failing schedule now passes). You do not need to fix every failure at once; partial fixes are accepted and remaining failures roll into the next cycle.\n")
	user.WriteString("Efficiency target: once the suite is green, minimize messages per committed write and ticks-to-commit without breaking any invariant or the liveness floor. Flooding messages or stalling commits is rejected by caps.\n")
	if in.ForceRewrite {
		user.WriteString("STAGNATION: recent cycles produced no accepted patch. Consider a structural change: rewrite the affected store files cleanly (FULL blocks) instead of small edits.\n")
	}
	user.WriteString("\nStart by inspecting the failures; call a tool if you need evidence, or reply with your patch edit blocks.\n")
	return user.String(), nil
}

// formatOutcomeFeedback renders the cascade result as the next user message.
func formatOutcomeFeedback(out tools.Outcome, accepted bool, rejection, detail string, prevPassed, total int) string {
	var b strings.Builder
	if accepted {
		fmt.Fprintf(&b, "PATCH ACCEPTED. suite=%d/%d (was %d/%d).\n", out.SuitePassed, out.SuiteTotal, prevPassed, total)
		return b.String()
	}
	fmt.Fprintf(&b, "PATCH REJECTED: %s\n", rejection)
	if detail != "" {
		fmt.Fprintf(&b, "detail: %s\n", detail)
	}
	if out.ApplyOK && rejection == "quality_gate" {
		b.WriteString("apply=ok; quality gate failed before build\n")
	} else if out.ApplyOK {
		fmt.Fprintf(&b, "apply=ok build=%v", out.CompileOK)
		if out.CompileOK && len(out.Results) > 0 {
			fmt.Fprintf(&b, " suite=%d/%d", out.SuitePassed, out.SuiteTotal)
			var sends, committed int
			for _, r := range out.Results {
				sends += r.Metrics.Sends
				committed += r.Metrics.CommittedWrite
			}
			if committed > 0 {
				fmt.Fprintf(&b, " msgs/write=%.1f", float64(sends)/float64(committed))
			}
			var failing []string
			for _, r := range out.Results {
				if !r.Pass {
					inv := r.Invariant
					if inv == "" {
						inv = "unknown"
					}
					failing = append(failing, fmt.Sprintf("%s (%s)", r.Schedule, inv))
				}
			}
			if len(failing) > 0 {
				fmt.Fprintf(&b, " failing=[%s]", strings.Join(failing, ", "))
			}
		}
		fmt.Fprintf(&b, " (was %d/%d passing)\n", prevPassed, total)
	}
	b.WriteString("The rejected patch was discarded; the store is unchanged. Your next patch must be self-contained against the current store. Revise your patch or call a tool. Reply with edit blocks for the next patch attempt.\n")
	return b.String()
}

// ---------------------------------------------------------------------
// Attack prompts
// ---------------------------------------------------------------------

type suiteEntry struct {
	Name string
	Raw  string
}

type attackInput struct {
	StoreDir      string
	Suite         []suiteEntry
	NearMisses    []suiteEntry
	Generation    int
	Mode          string // hypothesis | mutation | swarm
	AllowedFaults []string
	Failures      []tools.ScheduleResult
	NovelAtoms    []string
	History       []string
}

func attackSystemPrompt() string {
	return `You are an adversarial distributed-systems researcher attacking a 3-node replicated key-value store in Go inside a deterministic fault simulator.

You propose ONE new fault schedule that makes the current store violate one of the invariants or the liveness floor. State the mechanism in the code first, then the schedule.

You have a read_store_file tool to read files under store/ (path like store/step.go). Use it when the code map is not enough.
Return ONLY a JSON object, no prose and no markdown fences:
{"hypothesis": "<mechanism in the current store code that should fail>", "targeted_invariant": "<invariant slug>", "schedule": {"seed": <int>, "nodes": 3, "events": [...]}}`
}

func attackUserPrompt(in attackInput) (string, error) {
	var user strings.Builder
	user.WriteString("## INVARIANTS\n")
	for _, inv := range invariantOrder {
		fmt.Fprintf(&user, "- %s: %s\n", inv, invariantDefs[inv])
	}

	user.WriteString("\n## STORE CODE MAP\n")
	codemap, err := codeMapYAML(in.StoreDir)
	if err != nil {
		return "", err
	}
	user.WriteString("```yaml\n" + codemap + "\n```\n\n")
	user.WriteString("The map lists every symbol and its line range. Use the read_store_file tool (path like store/step.go) to read the parts the map points at before you hypothesize a failure mechanism.\n")

	user.WriteString("\n## SCHEDULE FORMAT\n")
	fmt.Fprintf(&user, `A schedule is JSON: {"seed": <int>, "nodes": 3, "events": [ ... ]}.
Each event has "at" (integer tick) and either "op" or "fault":
- op:    {"at": <tick>, "op": {"id": <unique int>, "client": <session int>, "kind": "put"|"get"|"delete", "key": "<string>", "value": "<string>", "to": <node 0..2>}}
- fault: {"at": <tick>, "fault": {"kind": "crash", "node": <node 0..2>}}
- fault: {"at": <tick>, "fault": {"kind": "restart", "node": <node 0..2>}}
- fault: {"at": <tick>, "fault": {"kind": "partition", "a": <node>, "b": <node>}}
- fault: {"at": <tick>, "fault": {"kind": "heal", "a": <node>, "b": <node>}}
- fault: {"at": <tick>, "fault": {"kind": "delay", "a": <node>, "b": <node>, "ticks": <int>}}
- fault: {"at": <tick>, "fault": {"kind": "drop", "a": <node>, "b": <node>}}
- fault: {"at": <tick>, "fault": {"kind": "duplicate", "a": <node>, "b": <node>}}
- fault: {"at": <tick>, "fault": {"kind": "reorder", "a": <node>, "b": <node>}}

Constraints: nodes = %d; %d..%d events; ticks %d..%d; op ids unique and > 0; keys %d..%d chars; values <= %d chars; clients %d..%d.
Validator rules: crash only a running node, restart only a crashed node, heal only a partitioned link.
IMPORTANT validator rule (non-degeneracy floor): the schedule must contain at least one fault-free window of length >= %d ticks with a put (or delete) of a key followed by a LATER get of the SAME key, and NO fault event between them. Example: put k at t=0, then get k at t=20 with no faults between.
The client operation `+"`to`"+` is the node the client contacts (it may be any node).
`,
		limitNodes, limitMinEvents, limitMaxEvents, limitTickMin, limitTickMax,
		limitKeyMin, limitKeyMax, limitValueMax, limitClientMin, limitClientMax,
		limitMinCleanWindowTicks)

	switch in.Mode {
	case "mutation":
		user.WriteString("\n## MUTATION MODE\n")
		user.WriteString("Use strategy: mutate-existing / semantic-equiv / generate-new. Perturb timing, fault placement, or op order of the examples below so that a new failure appears.\n")
		if len(in.NearMisses) > 0 {
			user.WriteString("\n### NEAR-MISS SCHEDULES (valid, did not violate; mutate one)\n")
			nm := in.NearMisses
			if len(nm) > 6 {
				fmt.Fprintf(&user, "(showing last 6 of %d)\n", len(nm))
				nm = nm[len(nm)-6:]
			}
			for _, e := range nm {
				fmt.Fprintf(&user, "#### %s\n%s\n", e.Name, e.Raw)
			}
		} else {
			user.WriteString("\n(No near-miss pool yet; mutate one of the existing suite schedules below.)\n")
		}
	case "swarm":
		user.WriteString("\n## SWARM MODE\n")
		if len(in.AllowedFaults) > 0 {
			fmt.Fprintf(&user, "This attempt may ONLY use fault kinds from this subset: %v. Do not use any other fault kind.\n", in.AllowedFaults)
		}
	}

	user.WriteString("\n## EXISTING SUITE (do not merely repeat these)\n")
	if len(in.Suite) == 0 {
		user.WriteString("(empty)\n")
	}
	suite := in.Suite
	if len(suite) > 12 {
		fmt.Fprintf(&user, "(showing last 12 of %d schedules)\n", len(suite))
		suite = suite[len(suite)-12:]
	}
	for _, e := range suite {
		fmt.Fprintf(&user, "### %s\n%s\n", e.Name, e.Raw)
	}

	if len(in.Failures) > 0 {
		user.WriteString("\n## CURRENT FAILURES (suite verdicts)\n")
		lim := len(in.Failures)
		if lim > 8 {
			lim = 8
		}
		for i := 0; i < lim; i++ {
			f := in.Failures[i]
			fmt.Fprintf(&user, "- %s [%s] op=%d: %s\n", f.Schedule, f.Invariant, f.Op, truncate(f.Detail, 160))
		}
		if len(in.Failures) > lim {
			fmt.Fprintf(&user, "(%d more failing schedules)\n", len(in.Failures)-lim)
		}
	}
	if len(in.NovelAtoms) > 0 {
		user.WriteString("\n## NOVEL BEHAVIOR ATOMS (unseen before)\n")
		atoms := in.NovelAtoms
		if len(atoms) > 32 {
			atoms = atoms[:32]
		}
		user.WriteString(strings.Join(atoms, ", ") + "\n")
	}
	if len(in.History) > 0 {
		user.WriteString("\n## PREVIOUS ATTEMPTS\n")
		hist := in.History
		if len(hist) > 12 {
			hist = hist[len(hist)-12:]
		}
		for _, h := range hist {
			user.WriteString("- " + h + "\n")
		}
	}

	fmt.Fprintf(&user, "\n## TASK\nGeneration %d. Mode: %s. Propose a schedule that the existing suite misses and that breaks the current store. Prefer a concrete mechanism visible in the code. Return ONLY the JSON object.\n", in.Generation, in.Mode)
	return user.String(), nil
}

// formatRefactorFeedback renders the refactor cascade result as the next
// user message.
func formatRefactorFeedback(out tools.Outcome, rejection, detail string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "PATCH REJECTED: %s\n", rejection)
	if detail != "" {
		fmt.Fprintf(&b, "detail: %s\n", detail)
	}
	if out.BehaviorIdentical || out.QualityAfter > 0 {
		fmt.Fprintf(&b, "quality score %d -> %d; behavior identical: %v\n", out.QualityBefore, out.QualityAfter, out.BehaviorIdentical)
	}
	b.WriteString("Revise the patch: simplify further, and keep every trace byte-identical. Reply with edit blocks for the next attempt.\n")
	return b.String()
}
