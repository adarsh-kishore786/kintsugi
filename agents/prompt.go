package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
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

// storeFiles returns every non-test Go file in store/ plus its contract,
// sorted by path. The store is small enough to include whole in prompts.
func storeFiles(root string) (map[string]string, error) {
	files := map[string]string{}
	entries, err := os.ReadDir(filepath.Join(root, "store"))
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		rel := "store/" + e.Name()
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return nil, err
		}
		files[rel] = string(raw)
	}
	if raw, err := os.ReadFile(filepath.Join(root, "store", "contract.md")); err == nil {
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
	return strings.Contains(api, "Put(key, value string) bool { return false }")
}

// acceptedSummary is a one-line description of a previously accepted patch.
type acceptedSummary struct {
	AttemptID string
	Invariant string
	Summary   string
}

// retryInfo carries the failed previous attempt back into the prompt.
type retryInfo struct {
	PriorPatch string
	Failure    string
	Round      int
}

type healInput struct {
	Root      string
	ClassID   string
	Invariant string
	Target    scheduleResult
	Accepted  []acceptedSummary
	Retry     *retryInfo
	Slot      int
}

func buildHealMessages(in healInput) ([]chatMessage, error) {
	files, err := storeFiles(in.Root)
	if err != nil {
		return nil, err
	}
	stub := isStubStore(files)

	system := `You are a distributed-systems engineer evolving a 3-node replicated key-value store in Go inside a deterministic fault simulator.

The protocol is not prescribed: leader-based, leaderless, and quorum-based designs are all valid.

Rules:
- You may ONLY edit files under store/.
- The client API signatures (Put/Get/Delete) are frozen contracts. The existing store.Event / store.Effect field names are compatibility surfaces, not protocol recommendations; you may add new fields, methods and files under store/, but do not rename or remove existing ones.
- The simulator owns physical facts; the store owns every decision. Emit effects through Cluster.Step.
- Return ONLY edit blocks. No prose outside the blocks.

Edit block format (one per change):
FILE: store/<name>.go
<<<<<<< SEARCH
<exact old lines copied from the file>
=======
<replacement lines>
>>>>>>> REPLACE

For whole-file rewrites use:
FILE: store/<name>.go
<<<<<<< FULL
<complete new file content>
>>>>>>> END`

	var user strings.Builder
	inv := in.Invariant
	if inv == "" {
		inv = in.ClassID
	}
	fmt.Fprintf(&user, "## 1. VIOLATED INVARIANT\n%s: %s\n\n", inv, invariantDefs[inv])
	fmt.Fprintf(&user, "Verdict: schedule=%s seed=%d invariant=%s op=%d trace_line=%d\n", in.Target.Schedule, in.Target.Seed, in.Target.Invariant, in.Target.Op, in.Target.TraceLine)
	if in.Target.Detail != "" {
		fmt.Fprintf(&user, "Detail: %s\n", in.Target.Detail)
	}
	user.WriteString("\n## 2. FAILING TRACE PREFIX (the failing test)\n")
	if len(in.Target.Prefix) == 0 {
		user.WriteString("(empty)\n")
	}
	for i, line := range in.Target.Prefix {
		fmt.Fprintf(&user, "%d: %s\n", i+1, line)
	}

	user.WriteString("\n## 3. STORE CODE (current, whole package)\n")
	user.WriteString(renderStoreFiles(files))

	user.WriteString("\n## 4. PREVIOUSLY ACCEPTED PATCHES (do not regress these)\n")
	if len(in.Accepted) == 0 {
		user.WriteString("(none yet)\n")
	}
	for _, a := range in.Accepted {
		fmt.Fprintf(&user, "- %s [%s]: %s\n", a.AttemptID, a.Invariant, a.Summary)
	}

	if in.Retry != nil {
		fmt.Fprintf(&user, "\n## 5. YOUR PREVIOUS ATTEMPT FAILED (retry round %d)\nFailure: %s\nPrevious patch:\n```\n%s\n```\n", in.Retry.Round, in.Retry.Failure, truncate(in.Retry.PriorPatch, 6000))
	}

	user.WriteString("\n## TASK\n")
	if stub {
		user.WriteString(`The store is at the stub floor: Put/Get/Delete return false and Step emits no ack/read effects. Implement the minimal protocol needed so the suite passes: in fault-free windows every put must be acknowledged and every get must return the last acknowledged value for that key; the safety invariants must still hold. Keep it simple and correct. Emit the proper effects (accept, ack, read, reject) from Cluster.Step and make Put/Get/Delete work as the contract describes.`)
	} else {
		fmt.Fprintf(&user, "Fix the failure above without breaking any previously passing schedule. The violated invariant is %s. Keep the change minimal and correct; emit the proper effects from Cluster.Step.", inv)
	}
	switch in.Slot {
	case 0:
		user.WriteString(" Prefer the smallest change that makes the failure go away.")
	case 1:
		user.WriteString(" Try a structurally different approach from previous attempts; a clean minimal design is preferred.")
	case 2:
		user.WriteString(" Focus specifically on the protocol rule named by the invariant.")
	default:
		user.WriteString(" If incremental edits keep failing, rewrite the affected store files cleanly.")
	}
	user.WriteString("\n\nReturn ONLY edit blocks (FILE: + SEARCH/REPLACE or FULL).\n")

	return []chatMessage{
		{Role: "system", Content: system},
		{Role: "user", Content: user.String()},
	}, nil
}

type attackInput struct {
	Root       string
	Suite      []suiteEntry
	Generation int
}

type suiteEntry struct {
	Name string
	Raw  string
}

func buildAttackMessages(in attackInput) ([]chatMessage, error) {
	files, err := storeFiles(in.Root)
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

Constraints: nodes = 3; 1..40 events; ticks 0..1000; op ids unique and > 0; keys <= 64 chars; values <= 256 chars.
The client operation ` + "`to`" + ` is the node the client contacts (it may be any node, including one that is not currently coordinating).
Fault-free windows are judged by the liveness floor; all windows are judged by the safety invariants.
`)

	user.WriteString("\n## EXISTING SUITE (do not merely repeat these)\n")
	if len(in.Suite) == 0 {
		user.WriteString("(empty)\n")
	}
	for _, e := range in.Suite {
		fmt.Fprintf(&user, "### %s\n%s\n", e.Name, e.Raw)
	}

	fmt.Fprintf(&user, "\n## TASK\nGeneration %d. Propose a schedule that the existing suite misses and that breaks the current store. Prefer a concrete mechanism visible in the code. Return ONLY the JSON object.\n", in.Generation)

	return []chatMessage{
		{Role: "system", Content: system},
		{Role: "user", Content: user.String()},
	}, nil
}
