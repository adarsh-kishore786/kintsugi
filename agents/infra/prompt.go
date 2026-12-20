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

// attackableInvariants are the five safety invariants that attack agents
// may target. liveness-floor is checked by the system as the testbed floor
// and is never an attack target.
var attackableInvariants = []string{
	"no-lost-acknowledged-write",
	"monotonic-reads",
	"coordination-uniqueness",
	"history-prefix-agreement",
	"durable-write-survive-restart",
}

func isAttackableInvariant(slug string) bool {
	for _, inv := range attackableInvariants {
		if inv == slug {
			return true
		}
	}
	return false
}

// checkerRegimeRules is the frozen checker contract from sim/invariants.md.
// The heal agent cannot read the checker, so the prompt states these rules
// once per session.
const checkerRegimeRules = `How verdicts are chosen (frozen checker rules):
- Fault entries (crash, restart, partition, heal, drop, delay) split the trace into fault-free and fault-active windows.
- Fault-free window: liveness floor. Every put/delete must be acked by the window end; every get must return the last acked state for that key so far. A write rejected during a fault window never happened and must not appear in later expected values.
- Fault-active window: safety invariants only. Refusal is legal. No expected values exist.
- A read concurrent with an in-flight write (accepted but not yet acked or rejected) has two legal answers and is skipped.
- A wrong value in a fault-free window is reported as liveness-floor, not as a lost write.`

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

Scope:
- You may ONLY edit files under store/.
- The client API signatures (Put/Get/Delete) and the existing store.Event / store.Effect field names are frozen contracts. You may add fields, methods and files under store/. Do not rename or remove existing ones.
- The simulator owns every physical fact: delivery, faults, timing. The store owns every decision. Emit effects through Cluster.Step. store/contract.md defines the effect vocabulary; read it with read_store_file.

Quality gates (a violating patch is rejected before compile):
- No comments in store/ files you touch; names carry meaning.
- Banned imports in store/: time, math/rand, os, net, fmt, sync.
- Cyclomatic complexity <= 7 per function; <= 50 statements per function; no duplicate function bodies; go vet clean.

` + checkerRegimeRules + `

Evidence tools:
- replay: one schedule against the current store; returns the verdict and the failing trace prefix.
- list_verdicts: verdicts for the whole suite.
- read_store_file: one file under store/ (e.g. store/step.go or store/contract.md).
- read_schedule: the JSON of one schedule.
- Tools always run. Each tool call uses one model call from your budget. Every tool response carries a budget note; follow it.
- Replay ONLY failing schedules. Never replay a schedule that already passes. After every patch the cascade re-runs the full suite (including previously passing schedules) and reports any regression.
- If a failure says the trace was truncated, the simulator hit its event cap. The trace is partial evidence. Look for unbounded message generation or retry loops: missing term/fencing checks, endless retries.

Patches - reply with edit blocks only, no prose. Each block needs a FILE: marker before it:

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
		b.WriteString("failing trace prefix (line numbers = trace lines):\n")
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

func failureScheduleJSON(suiteDir string, f tools.ScheduleResult) string {
	if f.MinimizedJSON != "" {
		return f.MinimizedJSON
	}
	if raw, err := os.ReadFile(filepath.Join(suiteDir, f.Schedule)); err == nil {
		return compactJSON(raw)
	}
	return ""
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

		present := map[string]bool{}
		for _, f := range in.Failures {
			inv := f.Invariant
			if inv == "" {
				inv = "unknown"
			}
			present[inv] = true
		}
		user.WriteString("## Invariant definitions (for this cycle's failures)\n")
		for _, inv := range invariantOrder {
			if present[inv] {
				fmt.Fprintf(&user, "- %s: %s\n", inv, invariantDefs[inv])
			}
		}
		if present["unknown"] {
			user.WriteString("- unknown: the verdict did not report an invariant slug\n")
		}
		user.WriteString("\n")

		var exemplars, rest []tools.ScheduleResult
		exemplarInv := map[string]bool{}
		for _, f := range in.Failures {
			inv := f.Invariant
			if inv == "" {
				inv = "unknown"
			}
			if !exemplarInv[inv] && len(exemplars) < 3 {
				exemplarInv[inv] = true
				exemplars = append(exemplars, f)
			} else {
				rest = append(rest, f)
			}
		}
		if len(exemplars) > 0 {
			user.WriteString("## Exemplar failure per invariant\n\n")
			for _, f := range exemplars {
				user.WriteString(formatFailure(f, failureScheduleJSON(in.SuiteDir, f), 40))
				user.WriteString("\n")
			}
		}
		if len(rest) > 0 {
			user.WriteString("## All failing schedules\n")
			lim := len(rest)
			if lim > 12 {
				lim = 12
			}
			for i := 0; i < lim; i++ {
				f := rest[i]
				inv := f.Invariant
				if inv == "" {
					inv = "unknown"
				}
				fmt.Fprintf(&user, "- schedule=%s invariant=%s op=%d trace_line=%d: %s\n",
					f.Schedule, inv, f.Op, f.TraceLine, truncate(f.Detail, 120))
			}
			if len(rest) > lim {
				fmt.Fprintf(&user, "(%d more failing schedules not shown; call list_verdicts for all verdicts, replay any schedule for its trace)\n", len(rest)-lim)
			}
			user.WriteString("\n")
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
	user.WriteString("\nStart by inspecting the failures. Use tools only if you need evidence, then reply with your patch edit blocks.\n")

	// Loud failure summary at the end of the prompt: brings the current
	// failures back into one place right before the agent acts.
	user.WriteString("\n# FAILURE SUMMARY\n")
	byInv := map[string]int{}
	for _, f := range in.Failures {
		inv := f.Invariant
		if inv == "" {
			inv = "unknown"
		}
		byInv[inv]++
	}
	counts := make([]string, 0, len(byInv))
	for _, inv := range invariantOrder {
		if byInv[inv] > 0 {
			counts = append(counts, fmt.Sprintf("%s=%d", inv, byInv[inv]))
		}
	}
	if byInv["unknown"] > 0 {
		counts = append(counts, fmt.Sprintf("unknown=%d", byInv["unknown"]))
	}
	fmt.Fprintf(&user, "%d failing schedule(s) on the current store: %s\n", len(in.Failures), strings.Join(counts, ", "))
	lim := len(in.Failures)
	if lim > 30 {
		lim = 30
	}
	for i := 0; i < lim; i++ {
		f := in.Failures[i]
		inv := f.Invariant
		if inv == "" {
			inv = "unknown"
		}
		fmt.Fprintf(&user, "- schedule=%s invariant=%s op=%d trace_line=%d: %s\n",
			f.Schedule, inv, f.Op, f.TraceLine, truncate(f.Detail, 120))
	}
	if len(in.Failures) > lim {
		fmt.Fprintf(&user, "(%d more; call list_verdicts for all verdicts)\n", len(in.Failures)-lim)
	}
	user.WriteString("Replay ONLY failing schedules. Do not replay schedules that already pass. After every patch the cascade re-runs the full suite and reports regressions.\n")
	return user.String(), nil
}

// rejectionGuidance returns one actionable line for a rejection reason.
func rejectionGuidance(rejection string) string {
	switch rejection {
	case "patch_apply":
		return "Your SEARCH block did not match the current file. Copy the old lines exactly from the current store, or send a FULL block for that file."
	case "quality_gate":
		return "The quality gate failed before compile. Fix every issue listed in the detail, in the files you touched."
	case "compile_error":
		return "Your patch does not build. Fix every compile/vet error in the detail; they come from your patch only."
	case "no_improvement":
		return "No previously failing schedule now passes. Attack a different failure or a deeper mechanism; the same edit cannot pass."
	case "regression":
		return "A schedule that passed before your patch now fails. Find what your change broke and keep that behavior intact."
	case "message_flood":
		return fmt.Sprintf("Efficiency cap exceeded: more than %d sends per committed write. Reduce messages per committed write.", tools.MsgsPerWriteCap)
	case "commit_latency":
		return fmt.Sprintf("Efficiency cap exceeded: p95 ticks-to-commit above %d. Commit faster.", tools.CommitLatencyCapTicks)
	}
	return ""
}

func formatVerdictList(vs []verdictLine) string {
	parts := make([]string, 0, len(vs))
	for _, v := range vs {
		inv := v.Invariant
		if inv == "" {
			inv = "unknown"
		}
		parts = append(parts, fmt.Sprintf("%s (%s)", v.Schedule, inv))
	}
	return strings.Join(parts, ", ")
}

// formatOutcomeFeedback renders the cascade result as the next user message.
func formatOutcomeFeedback(out tools.Outcome, rejection, detail, patchHash string, regressed, stillFailing []verdictLine, attempt, maxAttempts, prevPassed, total int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "PATCH REJECTED (%s): %s\n", rejection, detail)
	fmt.Fprintf(&b, "patch %s discarded; the store is unchanged; attempt %d/%d used.\n", patchHash, attempt, maxAttempts)
	if g := rejectionGuidance(rejection); g != "" {
		b.WriteString(g + "\n")
	}
	if out.CompileOK && len(out.Results) > 0 {
		suiteTotal := out.SuiteTotal
		if suiteTotal == 0 {
			suiteTotal = total
		}
		fmt.Fprintf(&b, "suite %d/%d (was %d/%d).\n", out.SuitePassed, suiteTotal, prevPassed, total)
		var sends, committed int
		for _, r := range out.Results {
			sends += r.Metrics.Sends
			committed += r.Metrics.CommittedWrite
		}
		if committed > 0 {
			fmt.Fprintf(&b, "msgs/write=%.1f\n", float64(sends)/float64(committed))
		}
		if len(regressed) > 0 {
			fmt.Fprintf(&b, "regressed (passed before, fail now): %s\n", formatVerdictList(regressed))
		}
		if len(stillFailing) > 0 {
			fmt.Fprintf(&b, "still failing: %s\n", formatVerdictList(stillFailing))
		}
	}
	b.WriteString("An identical resubmission is rejected without evaluation. Change the mechanism, not the wording. Reply with edit blocks for a self-contained patch against the current store.\n")
	return b.String()
}

// formatRefactorFeedback renders the refactor cascade result as the next
// user message.
func formatRefactorFeedback(out tools.Outcome, rejection, detail, patchHash string, attempt, maxAttempts int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "PATCH REJECTED (%s): %s\n", rejection, detail)
	if out.QualityBefore != 0 || out.QualityAfter != 0 {
		fmt.Fprintf(&b, "quality %d -> %d; behavior identical: %v\n", out.QualityBefore, out.QualityAfter, out.BehaviorIdentical)
	}
	fmt.Fprintf(&b, "patch %s discarded; the store is unchanged; attempt %d/%d used.\n", patchHash, attempt, maxAttempts)
	switch rejection {
	case "behavior_changed":
		b.WriteString("A trace line differs. An effect, its fields, or its order changed. Revert that part; simplify only what the trace cannot see.\n")
	case "quality_no_gain":
		b.WriteString("The score did not drop. Merge duplicate logic, split complex functions, or remove dead code.\n")
	default:
		if g := rejectionGuidance(rejection); g != "" {
			b.WriteString(g + "\n")
		}
	}
	b.WriteString("An identical resubmission is rejected without evaluation. Reply with edit blocks.\n")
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
	StoreDir        string
	Generation      int
	Mode            string // hypothesis | mutation | swarm
	AllowedFaults   []string
	Cell            attackCell
	Parent          *suiteEntry
	Failure         *tools.ScheduleResult
	Coverage        map[string]int
	RecentAttacks   []string
}

func attackSystemPrompt() string {
	return `You are an adversarial distributed-systems researcher attacking a 3-node replicated key-value store in Go inside a deterministic fault simulator.

You propose ONE new fault schedule that makes the current store violate one of the five attackable safety invariants. liveness-floor is checked by the system as the testbed floor and is NOT an attack target: never set targeted_invariant to "liveness-floor" and never submit a schedule whose failure is only a liveness-floor violation.

Targeted invariants must be one of:
- no-lost-acknowledged-write
- monotonic-reads
- coordination-uniqueness
- history-prefix-agreement
- durable-write-survive-restart

State the mechanism in the code first, then the schedule. Maintain variety: vary the invariant, fault family, and mechanism across attempts; do not repeatedly submit near-identical acknowledgement-loss attacks.

You have tools: read_store_file (read files under store/), read_schedule (read one suite or near-miss schedule), and list_schedules (list schedule names). Use them when the code map or the prompt is not enough.
Return ONLY a JSON object, no prose and no markdown fences:
{"hypothesis": "<mechanism in the current store code that should fail>", "targeted_invariant": "<one of the five safety slugs>", "schedule": {"seed": <int>, "nodes": 3, "events": [...]}}`
}

func attackUserPrompt(in attackInput) (string, error) {
	var user strings.Builder
	user.WriteString("## ATTACKABLE INVARIANTS\n")
	for _, inv := range attackableInvariants {
		fmt.Fprintf(&user, "- %s: %s\n", inv, invariantDefs[inv])
	}
	user.WriteString("\n## SYSTEM-CHECKED FLOOR (NOT ATTACKABLE)\n")
	user.WriteString("- liveness-floor is checked by the system and must NOT be targeted. Do not set targeted_invariant to liveness-floor. The non-degeneracy clean-window rule below is still required, but your hypothesis and violation must be a safety invariant during a fault-active window or an interleaving the suite misses.\n")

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
Fault timing: delay/drop/duplicate/reorder only affect messages already in flight on the link a-b at the fault tick. They never affect messages sent later. A fault placed before any message is in flight has no effect.
IMPORTANT validator rule (non-degeneracy floor): the schedule must contain at least one fault-free window of length >= %d ticks with a put (or delete) of a key followed by a LATER get of the SAME key, and NO fault event between them. Example: put k at t=0, then get k at t=20 with no faults between.
The client operation `+"`to`"+` is the node the client contacts (it may be any node).
`,
		limitNodes, limitMinEvents, limitMaxEvents, limitTickMin, limitTickMax,
		limitKeyMin, limitKeyMax, limitValueMax, limitClientMin, limitClientMax,
		limitMinCleanWindowTicks)

	user.WriteString("\n## TARGET CELL\n")
	if in.Cell.Free || in.Cell.Key == "" {
		user.WriteString("Free exploration: choose an under-covered safety invariant and a fault family different from the other agents this cycle. Never choose liveness-floor.\n")
	} else {
		fmt.Fprintf(&user, "Target invariant: %s\n", in.Cell.Invariant)
		fmt.Fprintf(&user, "Fault family: %s (fault kinds: %s)\n", in.Cell.Family, strings.Join(in.Cell.Faults, ", "))
		user.WriteString("This cell is assigned to you uniquely for this cycle; no other agent is targeting the same invariant/fault-family cell. Aim for a schedule that uses this fault family and breaks this invariant.\n")
	}

	user.WriteString("\n## DIVERSITY\n")
	user.WriteString("Maintain variety across invariants, fault families, and failure mechanisms. Do not copy a recent hypothesis or repeat an already-covered cell. Prefer a mechanism the current suite does not already exercise.\n")
	if len(in.Coverage) > 0 {
		user.WriteString("Admitted attack coverage so far (count by invariant):\n")
		for _, inv := range attackableInvariants {
			fmt.Fprintf(&user, "- %s: %d\n", inv, in.Coverage[inv])
		}
	}
	if len(in.RecentAttacks) > 0 {
		user.WriteString("Recent attack attempts (avoid repeating these; vary invariant/family/mechanism):\n")
		lim := len(in.RecentAttacks)
		if lim > 8 {
			lim = 8
		}
		for _, line := range in.RecentAttacks[len(in.RecentAttacks)-lim:] {
			fmt.Fprintf(&user, "- %s\n", truncate(line, 180))
		}
	}

	switch in.Mode {
	case "mutation":
		user.WriteString("\n## MUTATION MODE\n")
		user.WriteString("Mutate the parent schedule below. Perturb timing, fault placement, or op order so that a new failure appears.\n")
		if in.Parent != nil {
			fmt.Fprintf(&user, "\n### PARENT SCHEDULE (mutate this)\n%s\n%s\n", in.Parent.Name, in.Parent.Raw)
		} else {
			user.WriteString("\n(No parent schedule available; build a new schedule.)\n")
		}
	case "swarm":
		user.WriteString("\n## SWARM MODE\n")
		if len(in.AllowedFaults) > 0 {
			fmt.Fprintf(&user, "This attempt may ONLY use fault kinds from this subset: %v. Do not use any other fault kind.\n", in.AllowedFaults)
		}
	}

	if in.Failure != nil {
		f := in.Failure
		user.WriteString("\n## CURRENT FAILURE FOR THIS CELL\n")
		fmt.Fprintf(&user, "- %s [%s] op=%d: %s\n", f.Schedule, f.Invariant, f.Op, truncate(f.Detail, 160))
	}

	fmt.Fprintf(&user, "\n## TASK\nGeneration %d. Mode: %s. Propose a schedule that the existing suite misses and that breaks the current store on a safety invariant (never liveness-floor). Prefer a concrete mechanism visible in the code. Return ONLY the JSON object.\n", in.Generation, in.Mode)
	return user.String(), nil
}
