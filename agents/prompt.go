package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/adarsh-kishore786/kintsugi/agents/tools"
	"github.com/adarsh-kishore786/kintsugi/tools/root/bounds"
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

func renderStoreFiles(files map[string]string) string {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, name := range names {
		fmt.Fprintf(&b, "### %s\n```\n%s\n```\n\n", name, strings.TrimRight(files[name], "\n"))
	}
	return b.String()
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
	StoreDir   string
	Branch     string
	Cycle      int
	Failures   []tools.ScheduleResult
	Accepted   []acceptedNote
	Failed     []failedNote
	PrevPassed int
	Total      int
	Bounds     bounds.Bounds
}

func healToolDefs() []toolDef {
	return []toolDef{
		{
			Type: "function",
			Function: toolFunctionDef{
				Name:        "replay",
				Description: "Run one schedule against the current store and return its verdict (and the failing trace prefix if it fails).",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"schedule": map[string]any{"type": "string", "description": "schedule filename, e.g. seed-001.json"},
					},
					"required": []string{"schedule"},
				},
			},
		},
		{
			Type: "function",
			Function: toolFunctionDef{
				Name:        "list_verdicts",
				Description: "Return the verdicts of the whole current train suite for the current store.",
				Parameters:  map[string]any{"type": "object", "properties": map[string]any{}},
			},
		},
		{
			Type: "function",
			Function: toolFunctionDef{
				Name:        "read_store_file",
				Description: "Read one file under store/ (e.g. store/step.go).",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"path": map[string]any{"type": "string", "description": "path like store/step.go"},
					},
					"required": []string{"path"},
				},
			},
		},
	}
}

func formatFailure(f tools.ScheduleResult, maxPrefix int) string {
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

func buildHealInit(in healInput) ([]chatMessage, error) {
	files, err := storeFiles(in.StoreDir)
	if err != nil {
		return nil, err
	}
	stub := isStubStore(files)

	system := `You are the heal agent for a 3-node replicated key-value store in Go inside a deterministic fault simulator.

Rules:
- You may ONLY edit files under store/.
- The client API signatures (Put/Get/Delete) and the typed store.Event / store.Effect variants and their field names are frozen contracts. You may add methods and files under store/, but do not rename or remove existing variants or fields.
- The simulator owns physical facts (message delivery, faults, timing); the store owns every decision. Emit effects through Cluster.Step (see store/contract.md).
- You can call the provided read-only tools (replay, list_verdicts, read_store_file) to inspect the current store and test schedules.
- When you propose a patch, reply with edit blocks ONLY (no prose, no tool calls in that message):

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

After each patch the deterministic cascade evaluates it and you receive the result; you may revise and propose again.`

	var user strings.Builder
	user.WriteString("# FAILURES TO FIX\n\n")
	for _, f := range in.Failures {
		user.WriteString(formatFailure(f, 60))
		user.WriteString("\n")
	}

	user.WriteString("# CURRENT STORE CODE (from branch " + in.Branch + ")\n\n")
	user.WriteString(renderStoreFiles(files))

	user.WriteString("# HISTORY\n\n")
	if len(in.Accepted) == 0 {
		user.WriteString("Previously accepted patches: (none yet)\n")
	} else {
		user.WriteString("Previously accepted patches (do not regress them):\n")
		for _, a := range in.Accepted {
			fmt.Fprintf(&user, "- %s [%s]: %s\n", a.AttemptID, a.Invariant, a.Summary)
		}
	}
	if len(in.Failed) > 0 {
		user.WriteString("\nPreviously failed patches (do not repeat them):\n")
		for _, f := range in.Failed {
			fmt.Fprintf(&user, "- %s -> rejected: %s\n", f.Summary, f.Reason)
		}
	}

	user.WriteString("\n# BOUNDS\n")
	fmt.Fprintf(&user, "nodes=%d op_kinds=%v fault_kinds=%v events<=%d ticks=[%d,%d] key_len<=%d value_len<=%d\n",
		in.Bounds.Cluster.Nodes, in.Bounds.Cluster.OpKinds, in.Bounds.Cluster.FaultKinds,
		in.Bounds.Schedule.MaxEvents, in.Bounds.Schedule.TickMin, in.Bounds.Schedule.TickMax,
		in.Bounds.Cluster.KeyLen.Max, in.Bounds.Cluster.ValueLen.Max)

	user.WriteString("\n# TASK\n")
	if stub {
		user.WriteString("The store is at the stub floor: Put/Get/Delete return false and Step emits no ack/read effects. Implement the minimal protocol needed so the suite passes: in fault-free windows every put must be acknowledged and every get must return the last acknowledged value for that key; the safety invariants must still hold. Emit the proper effects (accept, ack, read, reject) from Cluster.Step and make Put/Get/Delete work as the contract describes.")
	} else {
		user.WriteString("Fix the failures above without breaking any previously passing schedule. Keep the change minimal and correct; emit the proper effects from Cluster.Step.")
	}
	user.WriteString("\n\nAcceptance rule: a patch is accepted iff it causes zero regressions (every previously passing schedule still passes) and a strict improvement (at least one previously failing schedule now passes). You do not need to fix every failure at once; partial fixes are accepted and remaining failures roll into the next cycle.\n")
	user.WriteString("\nStart by inspecting the failures; call a tool if you need evidence, or reply with your patch edit blocks.\n")

	return []chatMessage{
		{Role: "system", Content: system},
		{Role: "user", Content: user.String()},
	}, nil
}

// formatOutcomeFeedback renders the cascade result as the next turn's
// user message.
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
	if out.ApplyOK {
		fmt.Fprintf(&b, "apply=ok build=%v", out.CompileOK)
		if out.CompileOK && len(out.Results) > 0 {
			fmt.Fprintf(&b, " suite=%d/%d", out.SuitePassed, out.SuiteTotal)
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
	b.WriteString("Revise your patch or call a tool. Reply with edit blocks for the next patch attempt.\n")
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
}

func buildAttackMessages(in attackInput) ([]chatMessage, error) {
	files, err := storeFiles(in.StoreDir)
	if err != nil {
		return nil, err
	}

	system := `You are an adversarial distributed-systems researcher attacking a 3-node replicated key-value store in Go inside a deterministic fault simulator.

You propose ONE new fault schedule that makes the current store violate one of the invariants or the liveness floor. State the mechanism in the code first, then the schedule.

Return ONLY a JSON object, no prose and no markdown fences:
{"hypothesis": "<mechanism in the current store code that should fail>", "targeted_invariant": "<invariant slug>", "schedule": {"seed": <int>, "nodes": 3, "events": [...]}}`

	var user strings.Builder
	user.WriteString("## INVARIANTS\n")
	for _, inv := range invariantOrder {
		fmt.Fprintf(&user, "- %s: %s\n", inv, invariantDefs[inv])
	}

	user.WriteString("\n## CURRENT STORE CODE\n")
	user.WriteString(renderStoreFiles(files))

	user.WriteString("\n## SCHEDULE FORMAT\n")
	user.WriteString(`A schedule is JSON: {"seed": <int>, "nodes": 3, "events": [ ... ]}.
Each event has "at" (integer tick) and either "op" or "fault":
- op:    {"at": <tick>, "op": {"id": <unique int>, "client": <session int>, "kind": "put"|"get"|"delete", "key": "<string>", "value": "<string>", "to": <node 0..2>}}
- fault: {"at": <tick>, "fault": {"kind": "crash", "node": <node 0..2>}}
- fault: {"at": <tick>, "fault": {"kind": "restart", "node": <node 0..2>}}
- fault: {"at": <tick>, "fault": {"kind": "partition", "a": <node>, "b": <node>}}
- fault: {"at": <tick>, "fault": {"kind": "heal", "a": <node>, "b": <node>}}

Constraints: nodes = 3; 1..200 events; ticks 0..10000; op ids unique and > 0; keys <= 64 chars; values <= 256 chars.
IMPORTANT validator rule (non-degeneracy floor): the schedule must contain at least one fault-free window of length >= 10 ticks with a put (or delete) of a key followed by a LATER get of the SAME key, and NO fault event between them. Example: put k at t=0, then get k at t=20 with no faults between.
The client operation ` + "`to`" + ` is the node the client contacts (it may be any node).
`)

	switch in.Mode {
	case "mutation":
		user.WriteString("\n## MUTATION MODE\n")
		user.WriteString("Use strategy: mutate-existing / semantic-equiv / generate-new. Perturb timing, fault placement, or op order of the examples below so that a new failure appears.\n")
		if len(in.NearMisses) > 0 {
			user.WriteString("\n### NEAR-MISS SCHEDULES (valid, did not violate; mutate one)\n")
			for _, e := range in.NearMisses {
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
	for _, e := range in.Suite {
		fmt.Fprintf(&user, "### %s\n%s\n", e.Name, e.Raw)
	}

	fmt.Fprintf(&user, "\n## TASK\nGeneration %d. Mode: %s. Propose a schedule that the existing suite misses and that breaks the current store. Prefer a concrete mechanism visible in the code. Return ONLY the JSON object.\n", in.Generation, in.Mode)

	return []chatMessage{
		{Role: "system", Content: system},
		{Role: "user", Content: user.String()},
	}, nil
}
