# Agents — attack/heal harness design (v2)

Status: v2 design locked 2026-12-16; v2 core implemented Dec 17 in this
folder (cycle loop, single bounded-turn heal agent with function-calling
tools, attack fan-out, branch chain + worktrees, tools seam, reports) and
covered by fake-Nexus end-to-end tests. Not yet run live against Nexus.
Anchor: `research/goal.md`. Frozen
technical truth: `sim/contract.md`, `store/contract.md`,
`sim/invariants.md` (neutral protocol vocabulary: invariants
`coordination-uniqueness`, `history-prefix-agreement`,
`durable-write-survive-restart`; effects `claim-coordination`, `ballot`,
`durable-write`; fields `epoch`, `sequence`).

## 1. What this harness is

Two adversarial loops around the frozen testbed:

```
  PHASE 0            PHASE 1                 PHASE 2                      PHASE 3         PHASE 4
  run the suite  →   attack fan-out      →   ONE heal agent, bounded  →   accept or   →   commit to
  on current         (2-3 attempts/cycle,    turns: all failures in       exhaust         kintsugi/gen-NNN
  branch's store     mixed modes) →          one context; each turn:                      (branched from
                     validate → run →        read-only deterministic                      previous branch)
                     admit violations        tools + one proposed patch
                                             + cascade feedback
```

- **Inference-time compute with an executable verifier.** The model only
  proposes (a patch, a schedule); everything else is deterministic Go:
  validation, evaluation, scoring, merging, logging.
- **Separation.** Heal sees the symptom (invariant + failing trace prefix
  + store code + accepted/failed history). It never sees the attack
  reasoning. Attack sees the store code and the existing suite, never the
  heal prompts.
- **Telemetry is code, not tokens.** Every model call and every tool call
  becomes one row in `agents/results/attempts.jsonl`.

## 2. Locked decisions (Dec 16)

| Decision | Value |
| --- | --- |
| Heal loop shape | **One heal agent per cycle, bounded turns** (~8, a parameter). No parallel sampling. Each turn: read-only deterministic tools (replay a schedule, list verdicts, read store code) + one proposed patch + cascade feedback as the next turn. |
| Cycle order | Suite → **attack first** → heal (single context sees suite failures + fresh attack failures) → accept/exhaust → branch. |
| Acceptance | **Zero regressions + strict improvement** (≥ 1 previously failing schedule now passes). **Partial fixes are accepted**; remaining failures roll into the next cycle. One accepted patch per cycle ⇒ no merge conflicts. |
| Exhaustion | Turn budget exhausted with no acceptable patch ⇒ no new branch; failures + rejection reasons logged; next cycle retries with accumulated history. |
| Branches | `kintsugi/gen-001`, `kintsugi/gen-002`, … each branched from the previous cycle's branch (`main` is gen-0, the stub floor). Scaling arms use isolated `scale-*` chains. |
| Workspaces | Per-cycle git worktree under `agents/workspaces/<branch>` (gitignored). The user's checkout is never touched; parallel cycles are safe. |
| Attack rate | 2–3 attempts per cycle in demo/co-evolution, mixed modes round-robin; fixed per arm in scaling runs. |
| Tools layer | One `Tools` seam in `agents/tools/`. Placeholder implementation now; swap behind the seam manually when infra's `kintsugi` command backends land. **No auto-detect** (scrapped). |
| Feedback compression | **Deterministic first** (pure Go: top-N new atoms with counts, capped trace tails, sorted verdict summaries). LLM-compression call only if prompts demonstrably bloat. |
| Failed-fix history | Heal context includes prior accepted patches (one-liners), failed patches from earlier cycles with mechanical rejection reasons, and every failed turn within the current cycle. |
| Scaling experiment | **Attack fan-out {1, 5, 25}** at fixed wall clock, one run per point (single runs), heal fixed. Re-locked in `research/goal.md`. |
| Evaluation | Growth curve per branch; sealed held-out final run as the benchmark; Nexus routing table + routing-behavior analysis + HTML report page. |
| Regression gate | Separate from invariants: every schedule that passed before the patch must still pass after it. |

## 3. Alignment with infra (after Dec 17 pull)

| Piece | State | Harness uses |
| --- | --- | --- |
| `sim/` | Discrete-event queue, seeded RNG, crash/restart/partition/heal physics, **message delivery** (`send` effects scheduled with Delay and fed back as `deliver` store events; drops emitted on crash/partition). Crash/restart events are NOT yet delivered to the store. | `sim.LoadSchedule`, `sim.Run` |
| `store/` | Stub floor (`Put/Get/Delete` return false; `Step` handles put/get/delete only). Neutral `Event`/`Effect` fields (`Epoch`, `Granted`, `Sequence`). | read code into prompts; patch via harness |
| Checker / verdict | **Not built yet** (prototype checks in `store/tests/invariants_test.go`). | `agents/devcheck` **PLACEHOLDER** |
| `cmd/kintsugi` | CLI skeleton wired: `bounds` works (`kintsugi bounds --json`); `validate/admit/feedback/run/check/replay/generate/patch/loop/serve/version` exist but return "not implemented" until their backends are injected (`Deps`). | `bounds` values can be imported/read; other commands placeholder |
| Admission door | Policies `research/loop.md`, mechanics `research/spec-cli.md`; implementation pending. | `agents/devcheck.Validate` + `agents/suite/` **PLACEHOLDER** |
| Nexus client | `agents/nexus.go` (`auto` only, logs served model, tokens, cost, latency) | every call |

### Placeholders to delete when infra lands

1. **`agents/devcheck`** — placeholder checker (mirrors the prototype
   checks, neutral vocabulary) + placeholder schedule validator. Replace
   with infra's checker verdict and `kintsugi validate` / `admit` /
   `bounds` / `feedback`. Nothing outside `agents/` imports it.
2. **Temp-copy evaluation** — copies `go.mod`, `sim/`, `store/`,
   `agents/devcheck`, `agents/eval` to a temp dir, applies the candidate
   patch there, builds, runs the evaluator. Replace with `kintsugi patch`
   / worktree runner. The cascade shape stays.
3. **Direct suite writes** — the placeholder attack loop writes admitted
   schedules into `agents/suite/train/`; the real door takes
   `proposals/<attempt-id>.json` (schedule + provenance: `attempt_id`,
   `mode`, `parent_hash`, `targeted_invariant`, `hypothesis`) and only
   `kintsugi admit` writes `suites/train/<hash>.json` + manifest.
4. **Bounds** — placeholder constants in devcheck should read the
   `bounds` package (`cmd/kintsugi/commands/bounds`) instead of
   duplicating numbers.

## 4. Layout (target v2)

```
agents/
  DESIGN.md          this file
  plan.html          visual plan (human reading)
  main.go            CLI + orchestrator: cycle loop (suite → attack → heal → branch)
  nexus.go           Fireworks Nexus client (model "auto"; served model + usage logged)
  branch.go          branch chain + per-cycle worktrees under agents/workspaces/
  tools/             Tools seam: runSuite, validateProposal, admit, feedback, evalPatch, bounds, version
  heal.go            single bounded-turn heal agent: context builder, tools, turn loop
  attack.go          attack fan-out: M1 hypothesis / M2 mutation / M3 swarm-toggle
  prompt.go          prompt templates (versioned, hash-logged) + invariant definitions
  patch.go           parse/apply edit blocks (SEARCH/REPLACE or FULL); store/-only allowlist
  runner.go          evaluation cascade: apply+build → targeted failures → full suite → regression gate
  log.go             attempts.jsonl record + append (model calls + tool calls)
  report/            insights: routing table, growth curve, HTML report
  devcheck/          PLACEHOLDER checker + schedule validator (infra will replace)
  eval/              evaluator program run inside temp copies: schedules → verdict JSON
  suite/train/       train suite schedules (placeholder location)
  suite/nearmiss/    runtime only, gitignored
  results/           runtime only, gitignored: attempts.jsonl, reports
  workspaces/        runtime only, gitignored: per-cycle worktrees
```

## 5. Cycle protocol

### Phase 0 — run the suite
Evaluate all train schedules against the store at the latest branch head.
Group failures into failure classes by `(invariant, prefix shape)`. Record
the passing set (for the regression gate).

### Phase 1 — attack fan-out
Run 2–3 attack attempts (demo) in parallel, modes round-robin:
- **M1 hypothesis-from-invariant:** invariants + current store code +
  schedule format + existing suite; model states the mechanism first, then
  the schedule: `{"hypothesis", "targeted_invariant", "schedule"}`.
- **M2 mutate-near-miss:** 2–3 near-miss schedules as examples; strategy
  ∈ {`mutate-existing`, `semantic-equiv`, `generate-new`}.
- **M3 swarm-toggle:** forbid a random subset of fault verbs in the
  prompt; occasionally the full set.
Each proposal is validated (placeholder validator now; `kintsugi
validate` later), run against the current store, and either admitted
(violation → stays in train suite; next heal context includes it) or
parked in `agents/suite/nearmiss/`. Rejections are logged with machine-
readable reasons; one self-repair attempt per proposal.

### Phase 2 — one heal agent, bounded turns
Single context (built once, grown per turn):
1. `VIOLATED INVARIANTS` — all current failures: slug + definition +
   verdict (schedule, seed, op, trace line, detail) + failing trace prefix.
2. `STORE CODE` — every non-test file in `store/` plus
   `store/contract.md` from the cycle's branch.
3. `HISTORY` — previously accepted patches (one-liners); failed patches
   from earlier cycles on these failures with mechanical rejection
   reasons; this cycle's failed turns (patch + feedback).
4. `BOUNDS` — from `kintsugi bounds` / bounds package (counts, tick max,
   lengths, fault kinds).
5. `TASK` — stub-floor spec variant when `store/api.go` is still the stub;
   repair variant otherwise.

Per turn: the model may call read-only deterministic tools (zero tokens):
`replay(schedule)` → verdict + trace, `list_verdicts()`,
`read_store_file(path)` (or the whole code is already in context),
`trace_tail(schedule, n)`. Then it emits one patch as edit blocks
(`FILE: store/x.go` + `SEARCH/REPLACE` or `FULL`; paths outside `store/`
rejected at parse time). The cascade runs; the result is appended as the
next turn's feedback. Turns continue until accepted or the turn budget is
exhausted.

### Phase 3 — cascade (per proposed patch)
1. apply patch in the cycle worktree (fails → `patch_apply`)
2. build `go build ./store` (fails → `compile_error`)
3. targeted failures: at least one previously-failing schedule now passes
   (fails → `no_improvement`)
4. full train suite
5. regression gate: every previously passing schedule still passes
   (fails → `regression`, naming the schedule)
6. accept iff zero regressions + strict improvement (`suite_passed`
   increased). Stage timings logged for the bottleneck split.

### Phase 4 — commit the cycle branch
Accepted patch is committed on the new branch `kintsugi/gen-NNN` (created
from the previous cycle's branch), message `store: accept <attempt-id>
(<invariant(s)>) — suite X/Y`. Rejected/exhausted cycle: no branch; log
records the reasons.

## 6. Branch & worktree logic

- `latestBranch()`: walk `kintsugi/gen-*` (or `scale-*` chain) heads;
  next cycle branches from the latest. Base is `main` (stub floor).
- Create `agents/workspaces/<branch>` via `git worktree add`; all build /
  eval / commit work happens there. Never touch the user's checkout.
- Cleanup: remove worktrees on demand (flag); keep branches forever — the
  chain is the evolution artifact.

## 7. Telemetry & Nexus insights

`agents/results/attempts.jsonl` — one row per model call (heal turn or
attack attempt) or tool call: `attemptId`, `kind` (heal|attack|tool),
`cycle`, `branch`, `turn`, `mode`, `classIds`, `modelRequested` ("auto"),
`modelServed`, `promptTokens`, `completionTokens`, `costUsd`,
`latencyMs`, `toolName`/`toolArgs`/`toolResult`/`toolMs`, phase timings,
`patch`/`diffHash`/`changedFiles`, `hypothesis`/`scheduleJson`,
cascade outcomes (`applyOk`, `compileOk`, `suitePassed`, `suiteTotal`,
`regressionOk`, `accepted`, `rejectionReason`), `commit`.

`agents/results/cycles.jsonl` — one row per cycle: branch, base,
passedBefore, total, failures, attackAdmitted, healAccepted,
passedAfter, patchAttempts, toolCalls, diffHash, commit, detail.

Derived views (`go run ./agents report` → `report.json` + `report.html`):
- **Routing table** — per served model: calls, heal/attack split, heal
  accepted, attack violations, avg latency, tokens, cost.
- **Routing behavior** — heal vs attack prompts routed differently? hard
  classes to bigger models? latency over time.
- **Growth curve** — per branch: suite survival, failures remaining,
  timeline.
- **HTML report** — one generated page for the demo/README.

## 8. Scaling experiment runner

`agents/scaling` (later, Dec 18–19): runs the cycle loop at attack fan-out
{1, 5, 25}, fixed wall clock, one run per arm, isolated `scale-*` branch
chains; heal fixed (one bounded-turn agent); attack rate = the fan-out;
emits the curve data from attempts.jsonl. Published even if flat; single
runs labeled as single runs.

## 9. Evaluation & showcase

- Growth curve per branch (the branch chain is the story).
- Sealed held-out final run — the benchmark, reported whatever it is.
- Nexus showcase: routing table, favorite-feature beat from a real routing
  example, per-builder Analytics/Savings screenshots (by Dec 18).

## 10. Dec 17 early demo

`go run ./agents` — full cycle on the branch chain: suite on stub floor →
attack fan-out proposes/validates schedules → single heal agent with tools
fixes all failures → accepted patch commits to `kintsugi/gen-001` → next
cycle (if failures remain) branches `kintsugi/gen-002`. Console shows
model served, tokens/cost, timings, verdicts, branch commits;
`agents/results/attempts.jsonl` holds the full log.

## 11. Next increments

1. v2 rebuild: branch chain + worktrees, single bounded-turn heal agent
   with tools, attack fan-out, acceptance = zero regression + improvement.
2. Bounds from the `bounds` package; neutral vocabulary already in
   devcheck/prompt.
3. Attack M2/M3 + near-miss corpus + feedback atoms when `kintsugi
   feedback` lands.
4. Insights report (`agents/report`) + HTML report page.
5. Scaling runner; swap placeholders when infra's command backends land.
