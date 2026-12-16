# Kintsugi — a self-healing replicated key-value store

Dec 15, 2026 · @Adarsh · **Indie track**

## Overview

For a platform team that has to prove a store survives partitions before launch: a replicated key-value store is evolved by agents against a deterministic fault simulator. The simulator kills nodes, partitions the network, and delays, reorders and drops messages. Every failure is a **replayable trace**. Agents propose patches, each patch is scored by how many fault schedules it survives, and the survivors seed the next generation.

- **Store:** a minimal replicated KV store (3 nodes) with `Put`, `Get`, `Delete` and a small replication protocol.
- **Simulator:** a single-threaded discrete-event model with virtual time and seeded schedules. Same seed plus same code gives the same trace.
- **Two adversarial loops:** an attack loop proposes new fault schedules; a heal loop dispatches parallel fix agents, scores every candidate on the full suite, keeps the best, and repeats.
- **Fitness:** schedules survived. Binary, objective, and impossible to benchmark-game.

Throughput is structural, not decorative: thousands of schedules per run, a fan-out of attack attempts per cycle, and one bounded-turn heal agent per cycle. The central artifact is a **scaling curve** — more adversarial discovery throughput, better store, same budget. Nexus routes each call and the dashboard records which model served which attempt.

## What this is not

- **Not a production database.** It is a testbed for evolving one under adversarial schedules.
- **Not a Jepsen clone.** Jepsen tests real systems; we evolve one inside a model.
- **Not a general coding agent.** The agent edits the store, never the simulator or the checker.
- **Not unconstrained code generation.** The store starts as an honest stub floor — no hand-written protocol, no planted bugs — and the protocol evolves out of the repair loop inside a frozen verifier.

## User value

**User:** a platform or SRE team that operates a replicated key-value store and must prove it survives partitions, crashes and message reordering before a launch or an audit.

**Pain today:** building a deterministic fault harness is specialist work measured in weeks. Jepsen-style testing finds violations but leaves the repair to humans. Fixes regress because the failing trace is not kept as a test.

**What Kintsugi gives them:** a hardened store, a replayable trace for every fixed bug, and a regression suite that keeps each fix fixed. That bundle is the artifact they can put in front of a reviewer.

**Claim to prove in the demo:** time from "the store loses acknowledged writes under partition" to "the held-out suite passes" falls from weeks of manual work to under an hour, and every fix is reproducible from a seed.

Targets, not yet measured: 10,000+ schedules per run, time to first accepted fix under 10 minutes, 100% held-out survival, zero regressions, and a reported cost per fix from Nexus.

**Rubric consequence:** user value is 40% of the Indie score. The first 30 seconds of the video must be the user and the pain, not the architecture.

## The contract

These interfaces are fixed before any agent runs. Changing them mid-week is fatal.

| Piece | Decision |
| --- | --- |
| Store API | `Put(k, v)`, `Get(k)`, `Delete(k)`; per-client session IDs (`store/contract.md`) |
| Topology | 3 nodes, one protocol (the protocol itself evolves from the stub floor) |
| Language | **Go** for the core; **TypeScript** for the dashboard |
| Schedule format | JSON: seed, nodes, events (`at`, `op.to`, fault kinds crash/restart/partition/heal; delay/drop/reorder/duplicate later) — `sim/contract.md` |
| Trace format | JSONL: store effects vs physics entries, line-number identity, byte-identical replay — `sim/contract.md` |
| Invariants | Five safety invariants + the liveness floor (invariant 6) — `sim/invariants.md` |
| Linearizability | Invariant suite first; bounded linearizability (Porcupine) optional, not v1 |
| Agent write scope | `store/` only; simulator, checker and schedules are read-only to agents, enforced by a diff path allowlist; attack agents propose schedules only via the admission door (`research/loop.md`) |

## Components

Ten pieces. The first five are the testbed; the last five are the repair loop around it. Everything except the dashboard is Go.

| # | Component | Responsibility | In → Out | Owner |
| --- | --- | --- | --- | --- |
| 1 | **Store under test** (Go) | Replicated KV state machine and protocol, evolved from the stub floor | events → state, effects | Infra (stub floor) / agents (implementation) |
| 2 | **Deterministic simulator** (Go) | Event loop, virtual time, network and faults, delivery | schedule + code → trace | Infra |
| 3 | **Trace recorder / replayer** (Go) | Deterministic replay by seed and code hash | trace → identical trace | Infra |
| 4 | **Invariant checker** (Go) | Five safety invariants + liveness floor; name the violation | trace → verdict | Infra |
| 5 | **Fault suite + admission door** (Go) | Versioned train and sealed held-out schedules; validated append-only admission (`research/loop.md`) | proposal → schedule | Infra |
| 6 | **Attack loop** (Go) | Agents propose new schedules; validated admission; novelty/hypothesis steering | store + suite → proposals | Harness (madhav) |
| 7 | **Patch runner / cascade** (Go) | Isolated worktree, build, target seed, full suite, regression gate | diff → results | Harness (madhav) |
| 8 | **Heal loop / orchestrator** (Go) | Cluster failures, fan out fix agents, retry with feedback, merge | failures → candidate diffs → accepted patch | Harness (madhav) |
| 9 | **Nexus integration** (Go) | Route each patch attempt, record serving model, tokens, cost | prompt → patch + routing | Harness (madhav) |
| 10 | **Dashboard / telemetry** (TypeScript) | Live counters, scaling curve, trace view, cost | results → screen | Harness (madhav) |

### 1. Store under test

One language, three nodes, one protocol. The store is written as a pure state machine, `step(state, event) → (state, effects)`, so the simulator can drive it without real sockets or threads. It starts as an honest stub floor (frozen API, no protocol): every decision — ack policy, replication, read routing, recovery — is built by the repair loop. The agent may edit `store/` only.

### 2. Deterministic simulator

A single-threaded discrete-event loop with a priority queue and virtual clock. The network is modelled per link: partition, delay, reorder, drop, duplicate. A seeded RNG drives every choice. The client workload generator issues `Put`/`Get`/`Delete` with session IDs so read-your-writes can be checked.

### 3. Trace recorder / replayer

Every message, state transition, fault and verdict is appended to a JSONL trace under `runs/<seed>/`. Replay takes the seed plus the code hash and must produce a byte-identical trace. A health check runs this on every build; if it fails, determinism is broken and nothing else matters.

### 4. Invariant checker

The invariant suite runs on every trace: five safety invariants (`no-lost-acknowledged-write`, `monotonic-reads`, `coordination-uniqueness`, `history-prefix-agreement`, `durable-write-survive-restart`) plus the `liveness-floor` in fault-free windows (`sim/invariants.md`, neutral protocol vocabulary). Bounded linearizability with **Porcupine** is optional and not v1. The verdict names the violated invariant and the shortest failing prefix, which is what the heal agent receives.

### 5. Fault suite

Two directories: `suites/train/` and `suites/heldout/`. Each schedule is JSON (`sim/contract.md` §2). Profiles cover crash-only, partition-heavy, delay/reorder and mixed. Train grows append-only through the validated admission door (`research/loop.md`); held-out is sealed and only ever produces the final number.

### 6. Patch runner / evaluation cascade

Each candidate diff is applied in a fresh **git worktree** (temp copy in harness v0), restricted to `store/` by a path allowlist. The runner evaluates cheap-to-expensive and stops at the first failure: apply+build → replay the target failing seed → full train suite → regression gate. Timings per stage are logged so the scaling experiment can tell verify-bound from inference-bound.

### 7. Agent orchestrator (attack + heal)

One cycle: run the suite → attack fan-out (2–3 attempts per cycle, mixed modes: hypothesis / mutation / swarm-toggle) → one heal agent → accept or exhaust → commit to a new branch (`kintsugi/gen-NNN`, chained from the previous cycle's branch). The heal agent is a single bounded-turn agent: all failures in one context (violated invariant, failing trace prefix, whole store code, prior accepted fixes, prior failed patches with mechanical rejection reasons); each turn may call read-only deterministic tools and proposes one patch, with cascade feedback as the next turn. Heal never sees attack reasoning. Nothing else in the repo is writable.

### 8. Scorer / selector

Fitness is full-suite survival. A patch is accepted iff it causes **zero regressions** (every previously passing schedule still passes) and a **strict improvement** (≥ 1 previously failing schedule now passes) — partial fixes count, and remaining failures roll into the next cycle. One accepted patch per cycle ⇒ no merge conflicts. Ties break on cost and wall-clock time.

### 9. Nexus integration

Every patch attempt is a separate `auto` call, so a trivial fix and a protocol-level fix can route differently. The response's serving model, token counts and estimated cost are recorded per candidate and surfaced in the dashboard.

### 10. Dashboard / telemetry

Live counters (schedules run, survived, violations open, fixes accepted, regressions), the scaling curve, a replay timeline of nodes and partitions, and the per-patch Nexus routing table. Backed by a results store; a simple web page or TUI is enough.

## Stack

**Go core.** The store, deterministic simulator, trace recorder, invariant checker, patch runner, agent orchestrator, scorer and Nexus calls are all Go. One module, one build, one `go test`. Go wins here because the repair loop is build-bound: thousands of agent patches must compile fast, and Go's small language and quick compiler reject fewer plausible patches than Rust. Porcupine gives us bounded linearizability without writing a checker.

**TypeScript dashboard.** A separate frontend that reads results and streams live counters. It shares no code with the core — only the results schema. The core exposes a read-only HTTP endpoint (JSON plus server-sent events); the dashboard never writes to the core or the store.

**The seam.** The contract between the two halves is the results record and the trace format. If the dashboard needs a field the core does not emit, add it to the schema deliberately rather than reaching into Go internals.

**Determinism rules still apply in Go:** pure `step(state, event)`, virtual time in integer ticks, one explicit seeded RNG, no goroutines or channels in the protocol, no map iteration order in protocol logic, and a stable tie-breaker in the event queue.

## Integrations

| Integration | What we use it for | Required? |
| --- | --- | --- |
| **Fireworks Nexus** (`auto` or pinned model) | One call per patch attempt; routing and cost telemetry | Required |
| **Porcupine** (Go) | Bounded linearizability checks | Optional, if Go |
| **git worktrees** | One isolated checkout per candidate patch | Required |
| **SQLite or JSONL** | Results, traces, suite manifests | Required |
| **OpenCode SDK** | Alternative to direct Nexus calls for the fix agents | Optional |
| **Docker / microVMs** | Extra isolation for patches | Not needed; process limits and worktrees suffice |

## How it works

1. **Generate schedules.** Seeded fault schedules with crash/restart, partitions, delay, reorder, drop and duplicate. The suite is versioned; held-out seeds are never used for repair.
2. **Run the suite.** Execute every schedule against the current store. Record a trace and a verdict for each.
3. **Cluster failures.** Group by violated invariant plus trace signature. One cluster is one bug class.
4. **Dispatch patches.** For each cluster, launch several fix agents in parallel with the trace, the relevant code and the invariant. Each returns a unified diff against `store/`.
5. **Score and select.** Apply each candidate in an isolated worktree, run the **full** suite, and score by schedules survived. Reject any patch that regresses a previously fixed seed.
6. **Repeat.** Merge the best patch, add its failing seeds to the regression set, and start the next generation.

```
schedules ──> runner ──> traces ──> cluster ──> fix agents ──> patches
                  ^                                              │
                  └────────── full-suite score <─────────────────┘
```

## Scope and team split

| Area | Decision |
| --- | --- |
| Starting point | Honest stub floor: frozen API, no protocol, no planted bugs; protocol evolves out of the loop |
| Simulator | Discrete-event, virtual time, single-threaded, seeded RNG, no real sockets |
| Patch isolation | Git worktree per candidate, process limits, deterministic rerun |
| Reward-hacking guard | Agent cannot edit simulator, checker or suites; patch diff is path-filtered; attack schedules enter only via the validated admission door |
| Overfitting guard | Held-out schedule suite; regression gate on every fixed seed |
| Infra | Adarsh + Abhinav: simulator, checker, suites + admission door, store API surface |
| Harness | madhav: attack loop, heal loop, orchestrator, patch evaluation, Nexus, scoring/selection, results log, dashboard |

The schedule and trace formats are the shared contract (`sim/contract.md`, `store/contract.md`); all three agree on them and do not change them. Infra owns the testbed's determinism and verdicts; the harness owns the loops and the fitness function. No one edits another's area without a review. Design docs: `agents/DESIGN.md`, `research/loop.md`, `research/spec-cli.md`.

## Schedule

Building runs Dec 15–20, no rest days. Submissions close Dec 21 at 07:59 UTC (13:29 IST).

| Date | Goal |
| --- | --- |
| Dec 16 | Testbed skeleton on the stub floor; harness v0 in `agents/` (heal + attack round-trip, cascade, attempts log) |
| **Dec 17 (Thu)** | **Early demo checkpoint** — the loop on real agents, end-to-end at small scale |
| Dec 18 | First full generation cycle (~300 schedules); Nexus Analytics + Savings screenshots; submission registered |
| Dec 19 | Scale to 10k+ schedules; scaling experiment; sealed held-out final run |
| Dec 20 | Buffer, README, video, submission |

## Evaluation and demo

The headline is a **scaling curve**, not a single number: does more agent throughput produce a better store within a fixed budget? Everything else supports that claim.

### The scaling experiment

Run the same repair problem at **attack fan-out {1, 5, 25}** (parallel attack attempts per cycle), fixed wall clock, **one run per point reported as single runs** (no median/IQR claim). The heal agent is fixed (one bounded-turn agent per cycle); only the parallel attack side scales. Isolated `scale-*` branch chains per arm. Publish the curve even if it is flat. Re-locked 2026-12-16 (see `research/goal.md`).

| Attack fan-out | Held-out survival | Time to first accepted fix | Fixes accepted | Tokens per fix | Cost per fix |
| --- | --- | --- | --- | --- | --- |
| 1 | | | | | |
| 5 | | | | | |
| 25 | | | | | |

### Metric table

| Metric | Definition | Baseline | Target | Where shown |
| --- | --- | --- | --- | --- |
| Held-out survival | Share of never-used seeds with no invariant violation | stub floor at start | 100% | dashboard, final slide |
| Schedules survived | Absolute count on the full suite | 0 at start | 10,000+ | dashboard counter |
| Time to first fix | Wall clock from first failure to first accepted patch | — | < 10 min | scaling table |
| Fixes accepted | Patches that improved the suite with zero regressions | — | one per generation | generation timeline |
| Regression rate | Accepted patches that later fail a previously passing seed | — | 0 | dashboard |
| False-fix rate | Patches that pass the failing seed but fail the full suite | — | low, and falling | dashboard |
| Distinct violations | Count by invariant, over time | — | monotone down | chart |
| Determinism | Share of seeds replayed to an identical trace | — | 100% | health check |
| Throughput | Schedules/sec, patches/min, tokens/sec | — | scales with agents | scaling table |
| Cost per fix | USD and tokens per accepted patch | — | falling | scaling table |
| Nexus routing | Served model per patch, cache hit rate, savings | — | visible per patch | dashboard |

### Baselines we must beat

- **Low attack fan-out** vs high attack fan-out at the same token budget.
- **Single-turn heal** vs bounded-turn heal agent with tools and feedback.
- **Full-suite scoring** vs scoring only the failing seed — this is what exposes the false-fix rate.
- **No regression gate** vs regression gate — show that patches otherwise break earlier fixes.
- **Random patches** as a sanity floor; if the agents do not beat random, the loop is not working.

### Guards against vanity metrics

- Do not report total tokens generated or agent count as outcomes. They are inputs.
- Pre-register the headline metric before the run; do not pick the best-looking one afterwards.
- One run per point, reported as single runs (no median/IQR claim); no single cherry-picked run.
- The held-out suite is never used for repair, and its result is reported even if it is bad.
- Publish the scaling curve even if it is flat. A flat curve is a finding, not a failure.

**Demo, 2 minutes:**

1. **The user and the pain.** A platform team's store loses acknowledged writes under a partition; fixing this by hand is weeks of specialist work.
2. **The failure.** Show the replayable trace: partition, delayed message, lost write.
3. **The loop.** Scaling curve builds live: attack fan-out rising, survivors climbing, fixes accepted.
4. **The proof.** Accept a patch; rerun the full suite; violations drop and the regression counter stays at zero.
5. **The generalisation.** Run the held-out suite on screen.
6. **Nexus.** Show routing per candidate, Analytics, and Savings; name the favorite-feature example from the build.

## Dashboard concept — village raid (to revisit)

An optional, game-like layer for the demo. Not core; decide after the repair loop works.

| Game element | Real thing |
| --- | --- |
| Village | One candidate patch / store build |
| Buildings | Replicas (nodes) |
| Walls and roads | Network links |
| Red bombers | The fault simulator: crashes, partitions, reordering |
| Repair drones | The fix agents |
| Rubble | Crashed node |
| Village level | Consecutive schedules survived |
| Village destroyed | Invariant violation; candidate eliminated |
| Survivor | The patch that seeds the next generation |
| Drone badge | Serving model from Nexus |

Open choices: one village per candidate (recommended, makes parallelism visible) or one persistent village per generation. Keep a plain metrics strip and a Game/Metrics toggle; every animation must map to a number. Scope it as Day 4–5 polish with canvas or SVG, no game engine. Do not use Clash of Clans assets or name; keep the reference verbal.

## Judging alignment

Indie track, per the event rubric. Business value and market readiness are Startup-only and are not scored here; user value carries the most weight, so the demo leads with the user and the pain.

| Criterion | Weight | Our evidence |
| --- | --- | --- |
| User value | 40% | Named user, stated pain, before/after time, evidence bundle they can show a reviewer |
| Technical execution | 30% | Deterministic simulator, byte-identical replay, invariant checker, patch loop, held-out suite |
| Presentation and demo | 25% | Two-minute story that opens with the user, live scaling curve, replay timeline |
| Documentation | 5% | README with setup, dependencies, model settings, reproduction commands, Analytics and Savings screenshots |

## Nexus proof and documentation

The event requires proof of Nexus use, including **Analytics and Savings screenshots**. This is a submission blocker, not a nice-to-have.

- [ ] Nexus Analytics screenshot: requests, tokens, and usage broken down by model.
- [ ] Nexus Savings screenshot: estimated savings against the closed-model baseline.
- [ ] Our dashboard: serving model, token count and cost per patch attempt.
- [ ] Repo: model settings and routing configuration.
- [ ] Repo: setup steps, dependencies and reproduction commands.
- [ ] Repo: architecture diagram and the metrics methodology.

Documentation is only 5% of the score, but a missing Analytics or Savings screenshot is an eligibility risk. Capture both on Day 4, not at submission time.

## Risks, open questions and prior work

- **Determinism is the whole product.** Real concurrency, wall-clock time, map iteration order and floating point all break replay. Single-threaded event loop, virtual time, seeded RNG, deterministic containers.
- **The simulator is a model, not the network.** Fidelity limits what "survives" proves. Say so on screen.
- **Agents may not build deep protocol behavior.** Keep partial progress visible; hard failure classes emerge from the attack loop and form the backlog.
- **Reward hacking.** The agent must never edit the checker or the suites; enforce path allowlists, the admission door, and review diffs.
- **Overfitting.** A patch that fixes one seed and nothing else is not a fix. The full suite and held-out suite decide.
- **Time.** A correct protocol is hard; a *simple* protocol grown from a stub floor is tractable. Keep the store small.

Prior work, checked by title only:

- [FoundationDB deterministic simulation testing](https://apple.github.io/foundationdb/testing)
- [TigerBeetle VOPR](https://github.com/tigerbeetle/tigerbeetle/blob/main/docs/internals/vopr.md)
- [Jepsen](https://jepsen.io/)
- [Antithesis](https://antithesis.com/)
- [`madsim`](https://github.com/madsim-rs/madsim), [`turmoil`](https://github.com/tokio-rs/turmoil) (deterministic network simulators)
- [SWE-bench](https://www.swebench.com/) and [Agentless](https://github.com/OpenAutoCoder/Agentless) (LLM program repair)
- [AlphaEvolve](https://deepmind.google/blog/alphaevolve-a-gemini-powered-coding-agent-for-designing-advanced-algorithms/) and [Darwin Gödel Machine](https://sakana.ai/dgm/) (evolutionary coding)

## Decisions settled (2026-12-16)

- **Language:** Go for the core, TypeScript for the dashboard.
- **Starting point:** honest stub floor; the protocol evolves out of the loop (no planted bugs).
- **Invariants:** five safety invariants + liveness floor; bounded linearizability (Porcupine) optional, not v1.
- **Suite size / loops:** target 10k+ schedules; one heal agent with bounded turns (no parallel sampling); attack fan-out 2–3 attempts/cycle (mixed modes).
- **Nexus:** every model call is one `auto` call (pinned model ids are 403 on Pro/Team); serving model logged per call.
- **Scaling experiment:** attack fan-out {1, 5, 25}, fixed wall clock, one run per point; held-out suite is the benchmark.
