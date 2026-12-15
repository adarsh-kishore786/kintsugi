# Kintsugi — a self-healing replicated key-value store

Dec 15, 2026 · @Adarsh · **Indie track**

## Overview

For a platform team that has to prove a store survives partitions before launch: a replicated key-value store is evolved by agents against a deterministic fault simulator. The simulator kills nodes, partitions the network, and delays, reorders and drops messages. Every failure is a **replayable trace**. Agents propose patches, each patch is scored by how many fault schedules it survives, and the survivors seed the next generation.

- **Store:** a minimal replicated KV store (3 nodes) with `Put`, `Get`, `Delete` and a small replication protocol.
- **Simulator:** a single-threaded discrete-event model with virtual time and seeded schedules. Same seed plus same code gives the same trace.
- **Repair loop:** run the suite, cluster failures by invariant, dispatch parallel fix agents, score every candidate on the full suite, keep the best, repeat.
- **Fitness:** schedules survived. Binary, objective, and impossible to benchmark-game.

Throughput is structural, not decorative: thousands of schedules per generation and several candidate patches per failure class. The central artifact is a **scaling curve** — more agents, better store, same budget. Nexus routes each patch attempt and the dashboard records which model served which candidate.

## What this is not

- **Not a production database.** It is a testbed for evolving one under adversarial schedules.
- **Not a Jepsen clone.** Jepsen tests real systems; we evolve one inside a model.
- **Not a general coding agent.** The agent edits the store, never the simulator or the checker.
- **Not "AI writes a database from scratch."** It starts from a deliberately buggy store with planted bugs.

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
| Store API | `Put(k, v)`, `Get(k)`, `Delete(k)`; per-client session IDs for read-your-writes |
| Topology | 3 nodes, one protocol |
| Language | **Go** for the core; **TypeScript** for the dashboard |
| Schedule format | JSON: seed, client operations, fault events with virtual timestamps |
| Trace format | JSONL: every message, state transition and verdict, replayable by seed |
| Invariants | No lost acknowledged write; monotonic reads; one leader per term; log matching; committed entries survive restart |
| Linearizability | Bounded histories only (short op windows), not full Jepsen-style checking |
| Agent write scope | `store/` only; simulator, checker and schedules are read-only, enforced by a diff path allowlist |

## Components

Ten pieces. The first five are the testbed; the last five are the repair loop around it. Everything except the dashboard is Go.

| # | Component | Responsibility | In → Out | Owner |
| --- | --- | --- | --- | --- |
| 1 | **Store under test** (Go) | Replicated KV state machine and protocol | events → state, outgoing messages | P2 |
| 2 | **Deterministic simulator** (Go) | Event loop, virtual time, network and faults | schedule + code → trace | P1 |
| 3 | **Trace recorder / replayer** (Go) | Deterministic replay by seed and code hash | trace → identical trace | P1 |
| 4 | **Invariant checker** (Go) | Decide pass/fail and name the violation | trace → verdict | P2 |
| 5 | **Fault suite** (Go) | Versioned train and held-out schedules | seed → schedule | P1 |
| 6 | **Patch runner** (Go) | Isolated worktree, build, full-suite run | diff → results | P2 |
| 7 | **Agent orchestrator** (Go) | Cluster failures, fan out fix agents | failures → candidate diffs | P3 |
| 8 | **Scorer / selector** (Go) | Fitness, regression gate, selection | results → accepted patch | P3 |
| 9 | **Nexus integration** (Go) | Route each patch attempt, record serving model | prompt → patch + routing | P3 |
| 10 | **Dashboard / telemetry** (TypeScript) | Live counters, scaling curve, trace view, cost | results → screen | P3 |

### 1. Store under test

One language, three nodes, one protocol. The store is written as a pure state machine, `step(state, event) → (state, effects)`, so the simulator can drive it without real sockets or threads. Bugs are planted deliberately across election, log truncation, commit index, read path, duplicate suppression and restart recovery. The agent may edit `store/` only.

### 2. Deterministic simulator

A single-threaded discrete-event loop with a priority queue and virtual clock. The network is modelled per link: partition, delay, reorder, drop, duplicate. A seeded RNG drives every choice. The client workload generator issues `Put`/`Get`/`Delete` with session IDs so read-your-writes can be checked.

### 3. Trace recorder / replayer

Every message, state transition, fault and verdict is appended to a JSONL trace under `runs/<seed>/`. Replay takes the seed plus the code hash and must produce a byte-identical trace. A health check runs this on every build; if it fails, determinism is broken and nothing else matters.

### 4. Invariant checker

The invariant suite runs on every trace: no lost acknowledged write, monotonic reads, one leader per term, log matching, committed entries survive restart. Bounded linearizability is checked on short histories with **Porcupine** if the store is Go. The verdict names the violated invariant and the shortest failing prefix, which is what the fix agent receives.

### 5. Fault suite

Two directories: `suites/train/` and `suites/heldout/`. Each schedule is JSON with a seed, client operations and timed fault events. Profiles cover crash-only, partition-heavy, delay/reorder and mixed. Held-out seeds are never used for repair, only for the final number.

### 6. Patch runner

Each candidate diff is applied in a fresh **git worktree**, restricted to `store/` by a path allowlist. The runner builds it, executes the full suite with resource limits, and writes a results record. A patch that only passes the failing seed is rejected here.

### 7. Agent orchestrator

Failures are clustered by `(invariant, trace signature)`. For each cluster it assembles a compact context — violated invariant, shortest failing prefix, relevant code slice, prior accepted fixes — and fans out K fix agents in parallel. Each returns a unified diff. Nothing else in the repo is writable.

### 8. Scorer / selector

Fitness is full-suite survival. A regression gate requires every previously fixed seed to keep passing. Ties break on cost and wall-clock time. The best patch per cluster is merged, its failing seeds join the regression set, and the next generation starts.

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
| Starting point | A deliberately buggy store with 8–12 planted bugs across election, log, commit, reads and recovery |
| Simulator | Discrete-event, virtual time, single-threaded, seeded RNG, no real sockets |
| Patch isolation | Git worktree per candidate, process limits, deterministic rerun |
| Reward-hacking guard | Agent cannot edit simulator, checker or schedules; patch diff is path-filtered |
| Overfitting guard | Held-out schedule suite; regression gate on every fixed seed |
| Person 1 | Simulator, virtual time, deterministic replay, fault-suite generator |
| Person 2 | Store, planted bugs, invariant checks, worktree runner |
| Person 3 | Agent orchestration, Nexus, scoring/selection, dashboard |

The trace and schedule formats are the shared contract. All three agree on them on Day 1 and do not change them. Person 1 owns the simulator's determinism; Person 2 owns the store's bug surface; Person 3 owns the fitness function. No one edits another's area without a review.

## Schedule

Building runs Dec 15–19 with Dec 17 as a rest day. Submissions close Dec 21 at 07:59 UTC (13:29 IST).

| Date | Goal |
| --- | --- |
| Dec 15 | Simulator skeleton, virtual time, deterministic replay, one planted bug, store interface |
| Dec 16 | Fault-suite generator, invariant checks, worktree runner, dashboard skeleton |
| Dec 17 | Rest |
| Dec 18 | Repair loop: parallel patches, full-suite scoring, regression gate, Nexus calls |
| Dec 19 | Scale to thousands of schedules, evaluation, demo recording |
| Dec 20 | Buffer and submission |

## Evaluation and demo

The headline is a **scaling curve**, not a single number: does more agent throughput produce a better store within a fixed budget? Everything else supports that claim.

### The scaling experiment

Run the same repair problem at concurrency **1, 5, 10, 25 and 50 agents**, twice: once with a fixed 10-minute wall clock and once with a fixed token budget. Report the median of three runs, with the interquartile range. The curve is the demo.

| Concurrency | Held-out survival | Time to first accepted fix | Fixes accepted | Tokens per fix | Cost per fix |
| --- | --- | --- | --- | --- | --- |
| 1 | | | | | |
| 5 | | | | | |
| 10 | | | | | |
| 25 | | | | | |
| 50 | | | | | |

### Metric table

| Metric | Definition | Baseline | Target | Where shown |
| --- | --- | --- | --- | --- |
| Held-out survival | Share of never-used seeds with no invariant violation | buggy store at start | 100% | dashboard, final slide |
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

- **Single agent** vs swarm at the same token budget.
- **Greedy first patch** vs scored selection over several candidates.
- **Full-suite scoring** vs scoring only the failing seed — this is what exposes the false-fix rate.
- **No regression gate** vs regression gate — show that patches otherwise break earlier fixes.
- **Random patches** as a sanity floor; if the agents do not beat random, the loop is not working.

### Guards against vanity metrics

- Do not report total tokens generated or agent count as outcomes. They are inputs.
- Pre-register the headline metric before the run; do not pick the best-looking one afterwards.
- Three repeats, median and IQR. No single cherry-picked run.
- The held-out suite is never used for repair, and its result is reported even if it is bad.
- Publish the scaling curve even if it is flat. A flat curve is a finding, not a failure.

**Demo, 2 minutes:**

1. **The user and the pain.** A platform team's store loses acknowledged writes under a partition; fixing this by hand is weeks of specialist work.
2. **The failure.** Show the replayable trace: partition, delayed message, lost write.
3. **The loop.** Scaling curve builds live: concurrency rising, survivors climbing, fixes accepted.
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
- **Agents may not fix deep protocol bugs.** Plant bugs of varying difficulty, keep partial progress visible, and keep a hard-bug backlog.
- **Reward hacking.** The agent must never edit the checker or the schedules; enforce path allowlists and review diffs.
- **Overfitting.** A patch that fixes one seed and nothing else is not a fix. The full suite and held-out suite decide.
- **Time.** A correct protocol is hard; a *simple* protocol with planted bugs is tractable. Keep the store small.

Prior work, checked by title only:

- [FoundationDB deterministic simulation testing](https://apple.github.io/foundationdb/testing)
- [TigerBeetle VOPR](https://github.com/tigerbeetle/tigerbeetle/blob/main/docs/internals/vopr.md)
- [Jepsen](https://jepsen.io/)
- [Antithesis](https://antithesis.com/)
- [`madsim`](https://github.com/madsim-rs/madsim), [`turmoil`](https://github.com/tokio-rs/turmoil) (deterministic network simulators)
- [SWE-bench](https://www.swebench.com/) and [Agentless](https://github.com/OpenAutoCoder/Agentless) (LLM program repair)
- [AlphaEvolve](https://deepmind.google/blog/alphaevolve-a-gemini-powered-coding-agent-for-designing-advanced-algorithms/) and [Darwin Gödel Machine](https://sakana.ai/dgm/) (evolutionary coding)

## Open decisions

- Protocol: Raft-lite, or primary-backup with quorum?
- Start from a store we write buggy, or fork a toy implementation?
- Invariant suite only, or bounded linearizability as well?
- Suite size and patch fan-out per generation.
- Whether each patch is a separate Nexus `auto` call or a pinned model.
