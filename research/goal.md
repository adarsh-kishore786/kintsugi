# Kintsugi — the goal (anchor)

##  Overview

Agents grow a correct replicated key-value store out of an honest stub
floor, inside a deterministic fault simulator, under adversarial
schedules — and every step is reproducible from a seed.

Where things live: `store/` (the only directory agents may edit),
`agents/` (the attack/heal harness; design in `agents/DESIGN.md`),
`sim/` (simulator + contracts + invariants), `research/` (this anchor,
design docs, study questions, harness digests), `web/` (dashboard).
Frozen technical interfaces: `sim/contract.md`, `store/contract.md`,
`sim/invariants.md`. Admission-door policies: `research/loop.md` and
`research/spec-cli.md`. Harness research: `research/01`–`04`.

The name is the product. Kintsugi repairs broken pottery with visible
gold; every fix this system accepts leaves a seam — a replayable
trace, a regression seed, a generation in the record.

## The user and the pain

**User:** a platform or SRE team that operates a replicated store and
must prove it survives partitions, crashes and message reordering
before a launch or an audit.

**Pain today:** a deterministic fault harness is specialist work
measured in weeks. Jepsen-style testing finds violations but leaves the
repair to humans. Fixes regress because the failing trace is not kept
as a test.

**What Kintsugi hands them:** a hardened store, a replayable trace for
every fixed failure, and a regression suite that keeps each fix fixed —
an evidence bundle they can put in front of a reviewer.

**Rubric consequence:** user value is 40% of the Indie score. The video
opens with the user and the pain, not the architecture.

## What this is and is not

- A testbed for evolving a store under adversarial schedules. **Not a
  production database.**
- An evolutionary repair loop with an **executable verifier**. Not
  "vibe-code a database": every agent contribution is bounded by the
  frozen simulator, checker and suites, and scored mechanically. The
  creativity is real but it is *constrained* creativity — the verifier
  is what makes it science instead of noise.
- A Jepsen descendant with a different job: Jepsen finds violations and
  stops; Kintsugi clusters the failure, dispatches patches, scores,
  selects, and remembers.

## The strategic bet 

**The store starts as a stub floor** (commit 4cce3c1): the frozen API
exists, the implementation does nothing and honestly reports failure.
**No hand-written protocol, no planted bugs.** The protocol is expected
to evolve out of the repair loop.

Consequences we accept:

- The **liveness floor** (invariant 6) is the primary gradient the heal
  loop climbs: a store that does nothing fails loudly, a store that
  acks without safety fails invariant 1.
- The **attack loop is not optional.** With no planted bugs, the
  failure classes are exactly what the suite can find. A suite
  generated once by a random generator has a fixed blind-spot set.
- Failure difficulty is emergent, not pre-registered. We report what
  the loop actually climbed, in order.

## The two halves

**Infra — the frozen testbed** (Adarsh + Abhinav): the simulator
(integer virtual time, one seeded RNG owned by the simulator, per-link
faults, message delivery), the checker (five safety invariants + the
liveness floor, the oracle, the regime rules), the suites (train +
sealed held-out) with the validated append-only admission door
(`research/loop.md`, `research/spec-cli.md`), and the store API surface
(the stub floor).

**Agents — the harness, the product** (madhav): two adversarial loops
plus the glue that makes them honest — orchestrator, patch evaluation
(worktree + cascade + regression gate), results log, scoring/selection,
Nexus integration, dashboard.

- **One cycle:** run the suite → attack fan-out (2–3 attempts/cycle,
  mixed modes) → **one heal agent** → accept or exhaust → commit to a
  new branch. Each cycle branches from the previous cycle's branch
  (`kintsugi/gen-NNN`), so the evolution of the store is the branch
  chain.
- **The heal loop — one agent, bounded turns:** a single context
  carries **all** known failures (suite + admitted attacks), the whole
  (small) `store/` code from the current branch, prior accepted
  patches, and prior failed patches with their mechanical rejection
  reasons. Each turn the agent may call read-only deterministic tools
  (replay a schedule, list verdicts, read store code) and proposes one
  patch; the cascade runs and its feedback is the next turn. No
  parallel sampling. The heal agent never sees the attack reasoning:
  symptom yes, intent no.
- **Acceptance (partial fixes count):** a patch is accepted iff it
  causes **zero regressions** and a **strict improvement** (≥ 1
  previously failing schedule now passes). It does not need to fix
  every known failure; remaining failures roll into the next cycle.
  One accepted patch per cycle ⇒ no merge conflicts.
- **The attack loop:** agents propose **new schedules** through the
  admission door, never by editing suite files. Modes:
  *hypothesis-driven* ("this mechanism should break an invariant; here
  is the schedule that proves it"), *mutation* of near-misses, and
  *swarm-toggle* (randomly disable fault verbs). Curiosity is a
  first-class signal, not a hoped-for personality trait.
- **Co-evolution:** once heal fixes the shallow failures, every known
  attack stops working, and attack must invent nastier ones. That
  pressure is the product.
- **Selection, logging, Nexus:** every model call (attack or heal) is
  a separate `auto` call whose serving model, token counts and cost are
  recorded deterministically — no tokens spent on bookkeeping.

The framing that keeps us honest: this is **inference-time compute
with an executable verifier**. The headline claim — more adversarial
discovery throughput, better store, same budget — is a testable
scaling claim, not a vibe.

## Guardrails 

Each frozen surface closes a cheat path — the full table is in
`lessons.md`. The ones the harness enforces every generation:

1. **Two-sided fitness.** Safety invariants alone are satisfied
   vacuously by a store that acks nothing; the liveness floor makes
   absence of protocol a failing grade.
2. **Full-suite scoring,** never the failing seed alone — this is what
   exposes the false-fix rate.
3. **Regression gate.** This is separate from the invariants: the
   invariants are correctness rules judged per schedule; the regression
   gate is a rule about history — every schedule that passed before the
   patch must still pass after it. A patch that breaks a previously
   fixed seed is rejected no matter what else it survives.
4. **Held-out suite, sealed forever.** Never used for repair; its
   number is reported whatever it is.
5. **Attack/heal separation,** enforced by context, not by promises.
6. **Determinism.** Same schedule + same store code → byte-identical
   trace, pinned by seed + code hash, verified on every build. If
   replay fails, everything stops until it is fixed.
7. **Honesty.** Measured results are labeled measured, estimates are
   labeled estimates, on screen and in the README. Fabrication means
   disqualification. A flat scaling curve is a finding and gets
   published.

## The headline experiment 

The **scaling curve**: same stub-floor store, same starting suite, the
full cycle loop run for a **fixed wall clock** at **attack fan-out
{1, 5, 25}** (parallel attack attempts per cycle).

- Re-locked 2026-12-16 (was "heal concurrency {1,5,25}"): heal is
  fixed — one bounded-turn agent per cycle — and the parallel side is
  attack, whose proposals never conflict. The curve tests whether more
  adversarial discovery throughput produces a better store in the same
  budget.
- Isolated `scale-*` branch chains per arm.
- **One run per point, reported as single runs** (no median/IQR claim).
  Locked; if anything is revisited it is the wall clock or the repeat
  count — decided before the run, never after, and never by looking at
  which run looks best.
- Published even if it is flat.
- Usage note: total Nexus usage pauses Pro seats. Check remaining
  usage before the 25-fan-out run.

Secondary, also pre-registered: held-out survival at the end of the
final generation, reported whatever it is. The sealed held-out suite is
the benchmark; other benchmark flavors (golden-store parity, variance
study) are parked, not committed to this week.

## Evaluation & showcase

- **Growth curve:** per branch `kintsugi/gen-NNN` — schedules survived,
  failures remaining, generation timeline. The branch chain is the
  story; the curve is its quantitative shadow.
- **Sealed held-out run** at the end — the generalization number.
- **Nexus showcase:** routing table (heal vs attack calls by served
  model, acceptance rate per model), the favorite-feature beat from a
  real routing example, per-builder Analytics/Savings screenshots
  (eligibility gate, by Dec 18).

Aspirations, not promises: 10,000+ schedules per run, 100% held-out
survival, zero regressions.

## Timeline 

| Date | Goal |
| --- | --- |
| Dec 16 | Testbed skeleton on the stub floor (schedule → sim → trace). Harness v0 in `agents/`: heal + attack round-trip, cascade, attempts log. |
| **Dec 17 (Thu)** | **Early demo checkpoint — the first checkpoint.** The loop, on real agents, shown working end-to-end at small scale. |
| Dec 18 | First full generation cycle (~300 schedules). Nexus Analytics + Savings screenshots captured (eligibility gate). Submission registered — submissions open. |
| Dec 19 | Scale to 10k+ schedules. The scaling experiment. Sealed held-out final run. |
| Dec 20 | Buffer. README (setup, deps, model settings, reproduction, metrics methodology, prior-art credit). Video. Submission. |
| Dec 21, 07:59 UTC (13:29 IST) | Hard close. Judging Dec 21. |

## Submission requirements 

- Public GitHub repo; demo video with a real input.
- **Private, redacted Nexus dashboard screenshot per builder** (models
  used, usage/spend in window, estimated savings) — an eligibility
  gate. Capture by Dec 18, not on Dec 20.
- The video must contain the literal sentence **"My favorite feature
  about Fireworks Nexus is..."** followed by an example from this
  build.
- Token count, spend and estimated savings earn **no judging points**.
  Do not pitch savings; cost-per-fix stays an internal metric.
- Credit prior work in the README: FoundationDB deterministic
  simulation testing, TigerBeetle VOPR, Jepsen, Antithesis,
  madsim/turmoil, SWE-bench/Agentless, AlphaEvolve/Darwin Gödel
  Machine.
- Keep a timestamped copy of the submitted version.

## Nexus constraints 

- Model id **`auto`** via `https://api.fireworks.ai/inference`.
  Direct calls to specific model ids return 403 on Pro/Team seats;
  routing is observed, never controlled.
- Log the response's `model` field **per patch attempt** — it feeds
  the routing table and the "does `auto` escalate hard problems"
  analysis.
- Pro seats pause when included usage is exhausted. Check before any
  large fan-out.

## Vocabulary 

- **The store / the replicas** — the 3-node cluster under test. Never
  a bare "cluster".
- **Failure class** — a group of failing schedules that share one bug.
- **Failure signature** — the grouping key (invariant, prefix shape).
- **Attack agent / heal agent** — the two loops; never "the agent".
- Nouns, in order: **seed → schedule → run → trace → verdict**.

## Open items

- Admission door: policies are written (`research/loop.md`),
  mechanics are specced (`research/spec-cli.md`), and the CLI skeleton
  + `bounds` exist (`kintsugi bounds --json` works). Backends for
  `validate`, `admit`, `feedback`, `run`, `patch` are still unwired.
  Until they land the harness uses dev-only placeholders in
  `agents/devcheck/` and `agents/suite/` — see `agents/DESIGN.md` §2
  for the swap plan.
- Infra gaps on the harness critical path: the real checker/verdict;
  crash/restart events delivered to the store (message delivery, the
  discrete-event queue and crash physics landed Dec 17; `deliver` is
  fed to the store, crash/restart recovery is not yet); the remaining
  `kintsugi` command backends.
- Open decisions listed in `research/spec-cli.md` (runs/ path keying,
  fault-state legality in `validate`, quota semantics, fingerprint
  alphabet versioning) — decide with infra before wiring the real door.
- Vocabulary note (Dec 17): the frozen contracts now use neutral
  protocol terms — invariants `coordination-uniqueness`,
  `history-prefix-agreement`, `durable-write-survive-restart`; effects
  `claim-coordination`, `ballot`, `durable-write` (fields `epoch`,
  `sequence`). See `sim/invariants.md` and `store/contract.md`.
- Village-raid dashboard: wanted, but internals first — polish only
  after the loop works, and every visual element must map to a
  measured number.
