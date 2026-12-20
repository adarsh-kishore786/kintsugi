# Agents — attack/heal harness design (v3, Google ADK Go v2)

Status: v3 implemented Dec 19. The root `main.go` is the agent-loop
entry point (`go run . --agents N --loops M`); the agent-facing `kintsugi`
tool binary lives in `cmd/kintsugi` and exposes only `verify` and
`attack`. The harness is built on **Google ADK Go v2**
(`google.golang.org/adk/v2`): heal and attack agents are ADK `LlmAgent`s
with typed function tools, and one generation cycle is an ADK workflow
graph. Model calls go through a custom ADK `model.LLM` (`nexusModel`)
over Fireworks Nexus (`auto`), with a 10-minute timeout and retry with
backoff on transient failures.

## 1. What this harness is

Two adversarial loops around the frozen testbed:

```
  cycle (ADK workflow graph):
  suite -> attack fan-out -> ONE heal agent -> route -> commit | cleanup
```

- **Heal agent** — one ADK `LlmAgent` with read-only function tools
  (`replay`, `list_verdicts`, `read_store_file`, `read_schedule`). ADK
  runs the tool loop; an outer Go loop bounds patch proposals (default 8)
  and sends each cascade result back as the next user message in the same
  session. Tools always run; each patch attempt is bounded by a model-call
  cap (default 10, `--heal-llm-calls`). Every tool response carries a
  budget note (early/mid/final tiers). Identical patches are rejected by
  diff hash within a cycle. The system prompt includes the frozen checker
  regime rules.
- **Attack agents** — ADK `LlmAgent`s with tools (`read_store_file`,
  `read_schedule`, `list_schedules`), parallel per cycle, modes
  round-robin: M1 hypothesis-from-invariant, M2 mutation of one parent
  schedule, M3 swarm (fault-kind subset from the target cell, enforced
  after parsing). Each round is capped at 12 model calls
  (`--attack-llm-calls`); every attack tool response carries a budget
  note. One self-repair round on validator rejection. Each
  agent gets a target cell from the deterministic cell ledger
  (`agents/results/cells.jsonl`): 24 cells (6 invariants x 4 fault
  families), split ~50% empty / 30% sparse / 20% free, sorted by
  (attempts, admissions, cell key). The prompt renders one cell
  descriptor, one parent (mutation only), one failure for the cell, the
  code map, and fault-timing rules; suite, history, near-miss, and atom
  dumps are gone (on-demand tools replace them). Per-mode temperature
  defaults: hypothesis 0.8, mutation 0.2, swarm 1.0; `--temperature`
  overrides.
- **Cycle graph** — ADK `workflow`: `suite` → `attack` → `heal` →
  emitting `route` node (conditional edges) → `commit` or `cleanup`,
  executed via `workflowagent` + `runner`.
- **Model** — `agents/infra/adkmodel.go`: `nexusModel` implements
  `model.LLM`, converting genai requests/responses to OpenAI chat
  completions (system instruction, contents, function calls/responses,
  tool declarations). Exact telemetry (served model, tokens, cost,
  latency, retries) travels in `LLMResponse.CustomMetadata` and is logged
  by `AfterModelCallbacks`.
- **Tools layer** — `agents/infra/tools` seam (`InfraTools`): temp-copy
  evaluation using the **real** verifier (`tools/verify`: `verify.Run`),
  the **real** validator (`tools/attack`: `attack.ValidateWithOptions`
  with canonical `ContentHash` dedup + quota context), and the infra
  admission door (`Admit`): attack proposals are written as envelopes to
  `proposals/`, admitted schedules land in `suites/train/<content-hash>.json`
  with a `suites/manifest.jsonl` line.
- **Signals** — heal failures use a two-tier render: invariant
  definitions once, one exemplar per invariant (up to 3, trace prefix
  capped at 40, schedule JSON included), and one-line entries for the
  rest (up to 12); `replay` / `read_schedule` fetch details on demand.
  Attack context is cell-scoped: one failure example for the cell's
  invariant, one parent schedule (mutation), and the current code map.
  The prompt ends with a loud FAILURE SUMMARY block. `replay` accepts
  only currently failing schedules; the cascade re-runs the full suite
  after every patch. The novelty ledger (`agents/results/fingerprint.json`)
  is still recorded but no longer enters attack prompts. Limits snapshot in
  `agents/infra/limits.go` mirrors `tools/attack/internal/bounds`.
- **Scaling runner** — `go run . scale -fanouts 1,5,25 -wall 10m` clones
  the repo per arm (`results/scale/c<N>/repo`) so branches, worktrees,
  suites, proposals and manifest are isolated; writes
  `agents/results/scale/summary.jsonl`.
- **Telemetry** — one row per model call or tool call (heal and attack
  tool loops included) in `agents/results/attempts.jsonl`; one row per
  cycle in `agents/results/cycles.jsonl` (cycle identity = attempt
  number, so retries do not collide; branch column carries the
  generation); `go run . report` / `go run . serve` derive the routing
  table, growth curve, HTML report and live dashboard.

## 2. Locked decisions (Dec 16–17)

| Decision | Value |
| --- | --- |
| Orchestration | Google ADK Go v2: `llmagent` + `functiontool` + `runner` + `workflow` graph |
| Heal loop | ONE bounded-turn agent per cycle, all failures in one context; no parallel sampling |
| Cycle order | Suite → attack first → heal → accept/exhaust → branch |
| Acceptance | Zero regressions + strict improvement (partial fixes accepted) |
| Exhaustion | No new branch; failures + reject reasons logged; next cycle retries |
| Branches | `kintsugi/gen-001`, `kintsugi/gen-002`, … chained from previous branch; `main` = stub floor |
| Workspaces | Per-cycle git worktree under `agents/workspaces/gen-NNN` |
| Attack rate | 3 attempts per cycle in demo; fixed per arm in scaling runs |
| Scaling experiment | Attack fan-out {1, 5, 25}, fixed wall clock, one run per point |
| Reliability | 10m HTTP timeout, 3 attempts with exponential backoff on timeout/transport/429/5xx; length retry doubles token budget once |
| Failure history | Accepted patches (one-liners) + failed patches with mechanical reasons, across cycles and turns |
| Feedback compression | Deterministic two-tier heal render (definitions once, ≤ 3 exemplars with prefix ≤ 40 lines, ≤ 12 one-liners; tool result ≤ 1200 chars); no LLM compression call |
| Heal budget | No tool-call cap; one model-call cap per patch attempt (default 10, `--heal-llm-calls`); budget note on every tool response; duplicate diff hashes skipped |
| Attack targeting | Deterministic cell ledger (24 cells, 50/30/20 empty/sparse/free); per-mode temperature defaults 0.8/0.2/1.0 |
| Code exploration | Codemap YAML in prompts; heal/attack read files via `read_store_file` (no whole-code dumps) |
| Schedule generator | Deterministic seeded Go generator; 60 anchor train + 30 sealed held-out (distinct seed lineage); held-out never enters prompts, feeds Δ gap only |
| Efficiency axis | msgs/committed-write (cap 50) and p95 ticks-to-commit (cap 400) gate rejection; full performance metrics recorded (see Telemetry) |
| Linearizability | Offline Wing-Gong-style checker on the completed-op history (acknowledged writes + completed reads), per-key backtracking |
| Minimization | ddmin shrinking of failing schedules (same invariant); minimized JSON feeds heal prompts |
| Quality gates | Banned imports (time, math/rand, os, net, fmt, sync), comment ban, cyclomatic ≤ 7, funlen ≤ 50 statements, duplicate bodies, go vet |
| Refactor generations | Every 5th cycle with a green suite: quality-only patch accepted iff byte-identical traces + strict quality score drop |
| Archive | `agents/archive.json` + store snapshots per generation; stagnation (2 no-accept cycles) forces full-rewrite prompt and branches from best ancestor |
| Discriminating admission | A proposed schedule must be passed by ≥ 1 archived variant (not-too-hard); current store fails it by construction |
| Autonomy stop rules | `-spend-cap` USD, `-plateau` N cycles without accept/admit (default 5), `-max-errors` consecutive model errors; idle cycles continue the loop (same generation slot retried) |
| Δ gap freeze | Suite growth (attack admission) pauses while the last 2 archive generations have train − heldout > 15pp |
| Refactor cadence | Attempt-indexed across runs (persisted via cycles.jsonl count), fires only on a green suite |

## 3. Layout

```
main.go            agent-loop entry point (--agents, --loops, subcommands)
cmd/kintsugi/      agent-facing kintsugi tool binary (verify, attack)
agents/
  DESIGN.md        this file
  infra/
    main.go        CLI + cycle loop + subcommands (run, report, metrics, reset, serve, scale, suite)
    cycle.go       ADK workflow graph for one cycle (suite/attack/heal/route/commit/cleanup)
    heal.go        ADK LlmAgent heal loop + function tools + telemetry callbacks
    attack.go      ADK LlmAgent attack attempts + parallel fan-out
    adkmodel.go    nexusModel: model.LLM over our OpenAI-compatible client
    nexus.go       Fireworks Nexus HTTP client (timeout, retries, length retry, cost)
    prompt.go      system/user prompt builders (heal + attack modes)
    cells.go       attack cell taxonomy + deterministic cell ledger/scheduler
    metrics.go     agent evaluation snapshot (attack/heal/diversity/mitigation/efficiency)
    codemap.go     go/ast -> YAML structure map for agent prompts
    generator.go   seeded deterministic schedule generator (train/held-out)
    archive.go     generation archive (archive.json, snapshots, best ancestor)
    branch.go      branch chain kintsugi/gen-NNN + per-cycle worktrees
    tools/         Tools seam (RunSuite, Cascade, CascadeRefactor, Validate, Admit, Patch)
    eval/          evaluator program run inside temp copies (tools/verify verdicts, performance metrics, linearizability check)
    log.go         attempts.jsonl + cycles.jsonl records
    report.go      report.json + report.html (routing table, growth curve)
    serve.go       live dashboard server (/ and /api/state)
    dashboard.html embedded live dashboard UI
    reset.go       clean demo state (worktrees, branches, admitted attacks, results)
    scaling.go     scaling experiment runner (attack fan-out arms, fixed wall clock)
    novelty.go     atom ledger (novelty signal, persisted fingerprint.json)
    limits.go      snapshot of tools/attack/internal/bounds limits
    fingerprint/   deterministic protocol-state atom set from schedule+trace
    quality/       static quality gates + quality score for store/
  results/         runtime only, gitignored
  workspaces/      runtime only, gitignored
suites/
  train/           train suite schedules (3 anchors + generated seeds + admitted attacks)
  heldout/         sealed held-out schedules (never enter prompts)
  nearmiss/        runtime near-miss pool, gitignored
  manifest.jsonl   admission ledger, gitignored
proposals/         runtime attack proposal envelopes, gitignored
tools/verify/      deterministic checker/runner/replay
tools/attack/      schedule generator + validator + bounds
tools/cli/         kintsugi tool command tree + adapters
```

## 4. Evaluation cascade (agents/infra/tools)

For each proposed patch:
1. apply patch in temp copy (fails → `patch_apply`)
2. quality gates on changed files (fails → `quality_gate`)
3. `go build` + `go vet ./store` (fails → `compile_error`)
4. evaluate failing schedules with `tools/verify` (minimized by ddmin) —
   at least one must now pass (fails → `no_improvement`)
5. evaluate full train suite with `tools/verify` (efficiency caps:
   msgs/write ≤ 50, p95 ticks-to-commit ≤ 400)
6. regression gate in heal loop: every previously passing schedule still
   passes (fails → `regression`)
7. accept iff zero regressions + `suite_passed` increased

Refactor cascade (`CascadeRefactor`, quality-only generations): apply →
quality gates → build → byte-identical full traces on the whole suite
(fails → `behavior_changed`) → strict quality score drop (fails →
`quality_no_gain`).

## 5. Telemetry & insights

- `agents/results/attempts.jsonl`: one row per model call (heal/attack:
  attemptId, cycle, branch, turn, mode, modelServed, tokens, cost,
  latency, toolCallsRequested, patch/diffHash, cascade outcome, rejection,
  detail) and per tool call (toolName, toolArgs, toolResult, toolMs).
- `agents/results/cycles.jsonl`: cycle (attempt), branch, base,
  passedBefore, total, failures, attackAdmitted, healAccepted,
  passedAfter, patchAttempts, toolCalls, diffHash, commit, heldout,
  refactor, msgsPerWrite, ticksToCommitP95, ticksToReadP95,
  throughputAtSla, recoveryTicksP95, durableAmp, readAmp, detail.
- `go run . report` → routing table + growth curve in
  `report.json` / `report.html`.
- `go run . serve` → live dashboard on :8787 (polls /api/state).
- `go run . reset` → clean demo state (never touches `main`/`store/`).
- `go run . metrics` → agent evaluation snapshot (`results/metrics.json` + table):
  - **Attack**: model calls, valid proposals, admitted, ASR (per proposal and
    per call), outcome breakdown (admitted/near-miss/undiscriminating/
    duplicate/admit-rejected/invalid), duplicate & near-miss rates, unique
    failure classes (descriptor cells = invariant × fault kinds × op kinds),
    invariant coverage, novel-class rate.
  - **Diversity**: within-loop distinct invariants / fault kinds / descriptor
    cells per cycle; across-loop cross-cycle novel-cell rate.
  - **Heal**: heal cycles, success rate, plausible@1 (first-patch acceptance),
    patch-attempt mean/median, turns-to-fix mean/median/p95 (model turns),
    tool calls/cycle, rejection breakdown by gate.
  - **Mitigation**: in-cycle healed/failures from cycles; final-store
    evaluation of admitted schedules (deterministic `RunSuite` against the
    latest accepted archive snapshot or branch worktree) → mitigated rate and
    still-failing list.
  - **Held-out / growth / efficiency**: last held-out pass, Δ gap mean/max/min,
    held-out regression events; growth points and last train pass rate;
    model calls, tokens, cost per cycle / admitted attack / accepted heal /
    unique failure class, last performance metrics.

Per-schedule performance metrics (agents/infra/eval, YCSB/TPC-style
conventions in virtual ticks): sends, committed writes, reads;
msgs/committed-write, durable-write amplification (durable-writes per
committed write), read amplification (sends per read); p50/p95/p99
ticks-to-commit and ticks-to-read; throughput-at-SLA (committed writes
within the 400-tick SLA per active tick — open-loop, so no coordinated
omission); recovery ticks (RTO analogue: restart to first effect by that
node). Suites aggregate ratios from exact counts and take the max
per-schedule percentile. The linearizability checker verdict rides on
every eval result; `go run . metrics` reports linearizable schedules out
of the final-suite evaluation.

## 6. Next steps

- **Deferred sandbox:** evaluation currently isolates candidates with a
  git worktree + temp-copy (`agents/infra/tools`). That is VCS/build
  isolation, not a security boundary; containerizing evaluation is
  deferred for the hackathon demo. See `tools/spec.md` for the tool/infra
  split.
- **Live demo flow:** `make demo` wires reset, two live cycles, report
  and the dashboard; see `demo/` (human-facing).
