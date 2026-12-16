# Agents — attack/heal harness design

Status: v0 core, built Dec 16 night for the Dec 17 early demo checkpoint.
All harness code lives in `agents/`. The anchor is `goal.md`; the frozen
technical truth is `sim/contract.md`, `store/contract.md`,
`sim/invariants.md`.

## 1. What this harness is

Two adversarial loops around the frozen testbed, plus the glue that
keeps them honest:

```
            ┌──────────────────────────── store/ (agent territory) ──────┐
            │                                                            │
  ATTACK    │   HEAL                                                     │
  propose   │   failure class → prompt → Nexus auto → patch              │
  schedule ─┼─► validate → run → violation? admit   apply+build → target │
            │                         │                 seed → full suite  │
            │                         │                 → regression gate │
            │                         ▼                 → merge (git)      │
            │                    train suite ◄──────────────┘             │
            └────────────────────────────────────────────────────────────┘
```

- **Inference-time compute with an executable verifier.** The model only
  proposes (a patch, a schedule); everything else is deterministic Go:
  validation, evaluation, scoring, merging, logging.
- **Separation.** Heal sees the symptom (invariant + minimized failing
  trace prefix + store code + accepted-patch list). It never sees the
  attack reasoning. Attack sees the store code and the existing suite,
  never the heal prompts.
- **Telemetry is code, not tokens.** Every model call becomes one row in
  `agents/results/attempts.jsonl`.

## 2. Alignment with infra (what exists, what is placeholder)

Infra's admission door is designed: policies in `research/loop.md`
(R1–R7: proposal channel, non-degeneracy floor, content-hash dedup,
append-only write rules, quotas, feedback/fingerprint read-back) and
mechanics in `research/spec-cli.md` (`generate/run/check/replay/
validate/admit/bounds/feedback/patch/loop/serve`). Implementation is
pending; the harness placeholders below mirror those shapes so the
swap is mechanical.

| Piece | Owner | State Dec 16 night | Harness uses |
| --- | --- | --- | --- |
| `sim/` schedule → trace | Adarsh/Abhinav | Exists: schedule JSON, physics for crash/restart/partition/heal, trace JSONL. **Missing: message delivery loop** (`send` is recorded but not delivered back as events) | `sim.LoadSchedule`, `sim.Run` |
| `store/` stub floor | Adarsh/Abhinav | Exists: `Put/Get/Delete` return false; `Step` handles client ops only | read code into prompts, patch via harness |
| Checker / verdict | Adarsh/Abhinav | **Not built yet** (prototype checks live in `store/tests/invariants_test.go`) | `agents/devcheck` **PLACEHOLDER** |
| Suites + admission door | Adarsh/Abhinav | Policies specced (`research/loop.md`), implementation pending | `agents/suite/train/*.json` + `agents/devcheck.Validate` **PLACEHOLDER** |
| `cmd/kintsugi` commands | infra + harness | skeleton only | harness runs as `go run ./agents`; loop-side commands (`patch`, `loop`, `serve`) are the harness's future CLI surface |
| Nexus client | madhav | Built: `agents/nexus.go` (`auto` only, logs served model + usage) | every call |
| Heal loop | madhav | Built: single call + 1 retry, cascade, regression gate, merge+commit | `agents/main.go` |
| Attack loop | madhav | Built: M1 hypothesis mode + validator + admission/near-miss | `agents/main.go` |
| Results log | madhav | Built: `agents/results/attempts.jsonl` | `agents/log.go` |

### Placeholders to delete when infra lands

1. **`agents/devcheck`** — placeholder checker (mirrors the prototype
   checks) + placeholder schedule validator. Replace with infra's real
   checker verdict and `kintsugi validate` / `kintsugi admit` /
   `kintsugi bounds` / `kintsugi feedback`. Nothing outside `agents/`
   imports it.
2. **Temp-copy evaluation (`agents/runner.go`)** — copies
   `go.mod`, `sim/`, `store/`, `agents/devcheck`, `agents/eval` to a
   temp dir, applies the candidate patch there, builds, runs
   `agents/eval`. Replace with infra's worktree runner / `kintsugi
   patch` when it exists. The cascade shape stays.
3. **Direct suite writes** — the placeholder attack loop writes
   admitted schedules into `agents/suite/train/`; the real door takes
   `proposals/<attempt-id>.json` (schedule + provenance) and only
   `kintsugi admit` writes `suites/train/<hash>.json` + manifest
   (`research/loop.md` R1/R5). The proposal JSON shape already matches:
   `hypothesis`, `targeted_invariant`, `schedule`.
4. **No message delivery** means the store's first correct patch can
   only use the synchronous cluster surface (`Cluster.Step` applying to
   all nodes); protocol evolution with coordination/messages waits on
   infra's delivery loop.

## 3. Layout

```
agents/
  DESIGN.md          this file
  main.go            CLI + orchestrator: demo loop (heal → attack → heal)
  nexus.go           Fireworks Nexus client (model "auto"; served model + usage logged)
  prompt.go          heal + attack prompt builders; invariant definitions
  patch.go           parse/apply SEARCH/REPLACE or FULL file edit blocks; path allowlist
  runner.go          eval cascade: temp copy, build, target seed, full suite
  log.go             attempts.jsonl record + append
  devcheck/          PLACEHOLDER checker + schedule validator (infra will replace)
  eval/              evaluator program run inside the temp copy: schedule(s) → verdict JSON
  suite/train/       train suite schedules (seed-001..003 hand-written; attack admissions append here)
  suite/nearmiss/    runtime only, gitignored: valid attack schedules that did not violate
  results/           runtime only, gitignored: attempts.jsonl
```

Run: `go run ./agents` (flags: `-generations`, `-k`, `-attack`, `-retry`,
`-commit`, `-max-tokens`, `-temperature`, `-suite`, `-results`, `-root`).

## 4. Heal loop

### 4.1 Shape (locked)

One candidate = one `auto` call with a fixed, rigid prompt; no tool
loop in v0. One **retry round** per slot when round 1 is rejected: the
prompt gets the previous patch + the mechanical failure reason (compile
error / target seed still failing with new verdict / regression / no
improvement). Max 2 calls per slot.

Upgrade path (not built): if acceptance stays low, rounds 2+ get a
bounded read-only tool set (replay seed N, dump trace tail, state at
tick T) — our deterministic commands only, max 3–5 turns, no shell.

### 4.2 Prompt structure

Order matters (DDBench: bounded runtime evidence near the fault is the
biggest lever):

1. `VIOLATED INVARIANT` — slug + definition + verdict (schedule, seed,
   op, trace line, detail).
2. `FAILING TRACE PREFIX` — numbered trace lines up to the convicting
   line (the failing test).
3. `STORE CODE` — every non-test file in `store/` plus
   `store/contract.md`. The store is tiny; include it whole.
4. `PREVIOUSLY ACCEPTED PATCHES` — one line each (attempt id, invariant,
   changed files + patch hash).
5. `YOUR PREVIOUS ATTEMPT FAILED` — retry round only: failure + patch.
6. `TASK` — stub-floor **spec variant** when `store/api.go` is still the
   stub ("implement the minimal protocol so puts are acked and reads
   return the last acked value"); bug-fix wording otherwise. Slot hints
   vary strategy for K > 1.

Output contract: edit blocks only.
`FILE: store/<name>.go` followed by `<<<<<<< SEARCH ... ======= ... >>>>>>> REPLACE`
or `<<<<<<< FULL ... >>>>>>> END` for whole-file rewrites. Paths outside
`store/` are rejected at parse time (the wall, enforced mechanically).

### 4.3 Evaluation cascade (`agents/runner.go`)

1. **apply** patch in temp copy (fails → `patch_apply`)
2. **build** `go build ./store` (fails → `compile_error`)
3. **target seed** — replay only the schedule that named the class
   (fails → `target_seed_fail`)
4. **full train suite** — suite survival + per-schedule verdicts
5. **regression gate** — every previously passing schedule must still
   pass (`regression`)
6. **improvement** — `suite_passed` must increase (`no_improvement`)

Timings for apply/build/verify are logged per attempt so the scaling
experiment can tell verify-bound from inference-bound.

### 4.4 Merge protocol

Accepted patch is applied to the real `store/` and committed
(`store: accept <attempt-id> (<invariant>) — suite X/Y`) with the
attempt log as the audit trail. One patch per class per generation;
sequential re-validation is the regression gate. Textual conflicts are
not merged cleverly in v0 — next generation retries.

### 4.5 Dedupe (next)

Normalized patch hash exists (`patchHash`) and is logged. Reject exact
duplicate `diffHash` before evaluation (todo: global map of seen hashes).

## 5. Attack loop

### 5.1 Modes

- **M1 hypothesis-from-invariant (built):** prompt includes invariants,
  current store code, schedule format, existing suite; model must state
  the mechanism first, then the schedule:
  `{"hypothesis", "targeted_invariant", "schedule"}`.
- **M2 mutate-near-miss (next):** pick 2–3 near-miss schedules, ask for
  `mutate-existing` / `semantic-equiv` / `generate-new`.
- **M3 swarm-toggle (next):** forbid a random subset of fault verbs in
  the prompt; occasionally full set.
- **Liveness-finale template (next):** chaos phase → heal a quorum core
  → permanent non-core faults → assert progress.

### 5.2 Admission (placeholder door)

1. Parse JSON proposal (first `{` to last `}`).
2. `devcheck.Validate`: schema + bounds (nodes 3, 1..200 events, ticks
   0..10000, unique op ids, valid fault kinds, key/value lengths,
   ≥1 op).
3. Write `agents/suite/train/attack-NNN.json` and run it against the
   current store.
4. **Violation** → admitted (stays in train suite; next generation heals
   it). **Pass** → moved to `agents/suite/nearmiss/` (near-miss pool,
   gitignored).
5. Every proposal logged (model, hypothesis, schedule, verdict).

Target interface (infra, `research/loop.md` + `research/spec-cli.md`):
proposal files under `proposals/<attempt-id>.json` with provenance
(`attempt_id`, `mode`, `parent_hash`, `targeted_invariant`, `hypothesis`),
dry-run `kintsugi validate` with machine-readable rejection reasons
(one self-repair attempt per proposal), batch `kintsugi admit` with
content-hash dedup + quotas + manifest, and `kintsugi feedback` for
verdict + fingerprint atoms (`new_atoms` = the attack loop's steering
signal). Research M2/M3 modes, ddmin minimization, stall-triggered
escalation and novelty steering land after the demo. None block it.

## 6. Telemetry (`attempts.jsonl`)

One JSON row per model call. Key fields: `attemptId`, `kind`
(heal|attack), `ts`, `generation`, `slot`, `retryRound`, `classId`,
`invariant`, `targetSchedule`, `mode`, `modelRequested` ("auto"),
`modelServed`, `promptTokens`, `completionTokens`, `costUsd`,
`latencyMs`, `applyMs`, `buildMs`, `verifyMs`, `patch`, `diffHash`,
`changedFiles`, `hypothesis`, `scheduleFile`, `scheduleJson`,
`applyOk`, `compileOk`, `targetPass`, `suitePassed`, `suiteTotal`,
`regressionOk`, `accepted`, `violation`, `rejectionReason`, `detail`,
`commit`, `error`.

Scaling experiment ({1, 5, 25} heal concurrency, fixed wall clock, 1
run per point) reads this log; the worker-pool concurrency knob lands
with the async scheduler (v0 is sequential per generation).

## 7. Dec 17 early demo script

1. `go run ./agents` — suite of 3 hand-written schedules on the stub
   floor: 0/3 pass, all `liveness-floor`.
2. Heal gen 1: one real Nexus `auto` call, stub-floor spec prompt →
   patch → cascade → accepted → `store/` committed.
3. Attack: one real `auto` call → hypothesis → schedule → validated →
   run against the new store → violation (or near-miss) → admitted (or
   parked).
4. If admitted: heal gen 2 on the new failure class → accepted.
5. Final: suite summary + `agents/results/attempts.jsonl` showing
   served model, tokens/cost, timings, cascade results, commits.

## 8. Next increments (after demo)

1. Swap placeholders when infra lands checker/validator/delivery.
2. K=8 slots with prompt variants + normalized-diff dedupe.
3. Attack M2/M3 + near-miss corpus + fingerprint feedback.
4. Async worker pool; concurrency = the {1,5,25} knob.
5. Scaling experiment runner (fixed wall clock) + dashboard feed.
