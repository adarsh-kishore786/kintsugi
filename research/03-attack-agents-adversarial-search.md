# Research Digest 03 — LLM-Guided Adversarial Discovery & Creative Search (for the Kintsugi ATTACK loop)

Cluster: how real systems find bugs nobody hypothesized. Written for: 3-node Raft-like store grown from a stub floor, deterministic fault simulator, append-only train suite, validator quota, Fireworks Nexus `auto` calls. Deadline pressure: attack loop at small scale by Dec 17.

## TL;DR — decisions, not summaries

1. **Implement 3 attack modes, not 1**: (a) hypothesis-from-invariant (mechanism-first, Big Sleep style), (b) mutate-near-miss (corpus-mining, Fuzz4All/WhiteFox style), (c) swarm-toggle (randomly disable fault types, Groce/FDB style). These are cheap to implement as *prompt variants over the same schedule-JSON harness* — not separate code paths.
2. **The single most evidence-backed trick for our domain is swarm toggling**: FoundationDB *actually runs* swarm testing in production simulation ("each run enables and disables a different random subset of buggification points"). It's a 1-day adoption and directly maps to our fault verbs (crash/restart/partition/heal/delay/reorder/drop/duplicate).
3. **Feedback ordering that worked in LLM-fuzzing**: coverage/trigger fingerprints as few-shot example *selection* + the raw verdict in the prompt. WhiteFox's feedback loop alone gave 2.6x more triggering tests; Thompson-sampling example selection added another 1.3x over uniform. Feed back *examples of schedules that reached new protocol states*, not just pass/fail.
4. **Make the LLM state its hypothesis BEFORE the schedule JSON** (mechanism-first-then-input). Big Sleep's winning trajectory reads exactly like this: vague mechanism → explore → concrete hypothesis → targeted testcase → root-cause. The output format should be `{hypothesis, invariant_targeted, schedule, predicted_violation}`.
5. **CodaMosa's rule for when to call the LLM**: only on stall. Don't burn Nexus calls while cheap mutation is still finding new coverage. Stall-triggered LLM escalation is a quota guardrail with published evidence behind it.
6. **Delta debugging (ddmin) is the tool for schedule minimization once a violation is found** — 1-minimal schedules (remove any event, violation disappears) make the train suite dense and cheap, and the *removal outcomes are themselves signal* for the attack agent. Worst case |c|²+3|c| runs; best case 2log₂|c|; deterministic simulator makes this affordable. Implement as post-processing, not day 1.
7. **XBOW's operational lessons**: short-lived fresh-context attack agents with ONE objective each, a persistent coordinator that tells agents what's already been covered, and deterministic non-LLM validators that bounce false positives back. Our architecture already has the validator; add the "agent N didn't know agent M went there" fix — pass coverage fingerprint deltas into every prompt.
8. **TigerBeetle's liveness-mode trick generalizes**: phase-structured schedules (chaos phase → heal a quorum → freeze all other faults → assert progress) found liveness bugs that uniform fault injection provably could not (the asymmetric-partition livelock). Add a "liveness finale" template to the schedule generator. 1-day adoption.
9. **Fuzz4All's 3 generation strategies are the right mutation vocabulary**: `generate-new`, `mutate-existing`, `semantic-equiv` (same schedule, different timings — perfect for timing-sensitive Raft races). Randomly select one per attempt.
10. **What does NOT apply**: scale (XBOW's thousands of agents, FDB's "trillion CPU-hours"), bug-class breadth (pentesting web surface), and Big Sleep's giant-codebase code browsing. We have a small, legible Go codebase the agent can read in one shot — that's our unfair advantage; put the *current store source in the prompt* when it fits.

## Per-source sections

### Big Sleep / Naptime (Google Project Zero, 2024–2025)
URL: https://projectzero.google/2024/10/from-naptime-to-big-sleep.html
URL: https://projectzero.google/2024/06/project-naptime.html

- Variant analysis: seed the agent with a *previously fixed bug / recent commit diff* and ask "find the sibling that wasn't fixed." Removes ambiguity — starts from a concrete well-founded theory.
- Found a real SQLite stack buffer underflow that 150 CPU-hours of AFL missed; "code coverage doesn't appear to be a reliable guide for this particular issue."
- Winning trajectory shape: vague hypothesis → tool exploration → **setback → adaptation** (the TCL-vtable testcase failed, agent pivoted to `generate_series`) → slightly *different* bug than hypothesized → clean root-cause after crash. "Understanding one bug often leads a researcher to other problems."
- Naptime explicitly advocates **multiple independent trajectories** sampling different hypotheses, with verification inside the loop, rather than exhaustive single-run search.
- 2025: Big Sleep + threat-intel foiled an in-the-wild exploitation of CVE-2025-6965 (https://blog.google/innovation-and-ai/technology/safety-security/cybersecurity-updates-summer-2025/).

**Steal**: variant-seeding maps perfectly to Kintsugi — every *fixed* violation in the suite history is a seed commit. Prompt: "the store used to fail invariant 3 like this: {minimized schedule}; the heal agent then changed {diff of store code}; find the sibling failure that fix didn't cover." Also steal the multi-trajectory point: N cheap independent attempts beat 1 long reasoning chain.

### XBOW (autonomous pentesting, 2025–2026)
URL: https://xbow.com/blog/alloy-agents
URL: https://xbow.com/blog/ai-pentesting-strengths-weaknesses-xbow-fills-gaps
URL: https://xbow.com/blog/we-ran-1060-autonomous-attacks
URL: https://blog.aidanjohn.org/2025/09/27/xbow-agentic-pentesting-with-zero.html

- "Prospecting, not progress-making": agentic tasks where the agent digs in many places, follows false leads, course-corrects. Over one challenge the agent must produce "a couple of great ideas" among dead ends. **Cap iterations (~80) and restart fresh** — agents "accumulate misunderstandings and false assumptions" and become ineffective.
- Fleet architecture: persistent **Coordinator** maintains global map, debriefs short-lived **attack agents** (one objective, fresh context, retired after mission — "to avoid bias"), deterministic **validators** confirm findings non-AI. The coordinator exists because "the same surface gets covered again and again because nobody told agent 3,000 that agent 400 already went there."
- Validation is *decomposed*, not end-only: verify each sub-step (endpoint exists → reference reachable → not accessible logged-out). "Verifiable bites."
- Redundancy as policy: a surface isn't "covered" until ~4 independent agents have assessed it (LLMs are nondeterministic and eager to please).
- Model alloys: randomly alternate models in one chat thread for variation; strengths mix.

**Steal**: fresh-context, single-objective attack attempts (don't let one Nexus conversation accumulate bad assumptions about the store); pass "already-covered states" into the prompt (our coverage fingerprint does this for free); decompose verification (our validator already is deterministic — keep it, never let the attack agent self-certify); run 2–4 independent attempts per mode before declaring a mode dead.

### WhiteFox (OOPSLA 2024, LLM compiler fuzzing)
URL: https://arxiv.org/html/2310.15991

- Two-agent split: **analysis LLM** reads the *implementation source* of an optimization and summarizes "requirements to trigger it"; **generation LLM** writes tests against those requirements. Directly analogous: analysis reads our Go store code and states what interleaving should break an invariant; generation emits the schedule JSON.
- Feedback loop: successful *triggering tests* (verified by instrumentation, not just coverage) are re-inserted as few-shot examples. 2.6x more triggering tests with feedback; Thompson-sampling example selection 1.3x over uniform selection of examples.
- "Coverage is just a proxy indicator and does not always correlate strongly with bug finding."

**Steal**: this is the closest published analog to our loop. Treat "touched protocol states no existing schedule touched" (our fingerprint) as WhiteFox's "optimization triggered" — a *middle signal between raw coverage and violation*. Cache triggering schedules, bandit-select 3 as few-shot examples per prompt. The analysis/generation split is also worth copying: one `auto` call to analyze the store diff → mechanism hypothesis; a second to emit schedules.

### Fuzz4All (ICSE 2024)
URL: https://arxiv.org/html/2308.04748v3

- **Autoprompting**: distill long user input (docs/specs) into a concise prompt; *score candidate prompts by number of unique valid inputs generated* in a mini-run; pick the best. Cheap prompt-selection experiment we could run once on Dec 17.
- Fuzzing loop: each iteration appends (a) one previously-generated valid input as an example, (b) one of three strategies: `generate-new` / `mutate-existing` / `semantic-equiv`. Keeps coverage climbing late ("does not suffer the same coverage saturation"); ablation shows strategies + examples beat examples alone.
- Lower validity rate and fewer inputs than classic fuzzers, but +36.8% coverage anyway — diversity beats volume. Relevant since our validator rejects invalid schedules: expect and tolerate rejection, it's not waste if the surviving ones are diverse.

**Steal**: the 3-strategy vocabulary verbatim (semantic-equiv ≡ same fault/op sequence, perturbed timings — exactly the class of Raft races where the ordering of two events flips the outcome); per-iteration example injection; don't over-index on validator rejection rate.

### CodaMosa (ICSE 2023)
URL: https://www.carolemieux.com/codamosa_icse23.pdf

- Search-based testing plateaus when it can't produce "expected manner" inputs. CodaMosa runs cheap mutation **until coverage stalls** (25 iterations default), then asks the LLM for a test hint targeting a *low-coverage callable*, deserializes it into the mutable representation, mutates around it. Motivating example: 18.4% → 91.8% coverage vs SBST-only, and beats Codex-only (64.5%) — the *combination* wins.
- Back-off: if targeted generation doesn't improve the population, double the stall threshold (spend LLM calls more sparingly as they stop paying).
- Targeting low-coverage callables beat random targeting, "consistent but low-magnitude."

**Steal**: the stall-trigger + back-off policy is our quota guardrail. Concretely: run a cheap non-LLM mutator (random timing perturbation of corpus schedules) whenever it's still producing new fingerprints; escalate to a Nexus `auto` hypothesis call only after k consecutive fingerprint-identical results; back off (2k) if the LLM call also produces nothing new. This is a 1-day build and directly answers "how do we not drown the suite."

### Swarm testing (Groce et al., ISSTA 2012) + suppressors (ISSRE 2013)
URL: https://agroce.github.io/issta12.pdf
URL: https://doi.org/10.1109/issre.2013.6698892 (suppressors, recall-level: abstract read via search result)

- Randomly *omit* features (50% coin flip per feature per configuration) and give each configuration equal budget. Found 42% more distinct compiler crashes in a week than the hand-tuned all-features default; strictly superior mutant detection on the file system study.
- Two mechanisms: **active suppression** (some features prevent the buggy behavior — `close` suppresses fd-exhaustion bugs, `pop` suppresses stack-overflow bugs) and **passive suppression / crowding-out** (features compete for space in a finite test, preventing deep states).
- Punchline: "our intuitions… did not serve us well in predicting which features would most often trigger and suppress bugs." 42 of 54 analyzed crashes had a *statistically significant suppressor feature*.
- Mitigation for bugs needing many features co-enabled: include the all-features config in the swarm set.

**Steal**: our schedule generator should sometimes be told "you may NOT use {random subset of: restart, heal, duplicate, reorder, …}" — e.g., a schedule with crashes and partitions but *no heals ever* (permanent-fault stress), or drops but no delays. Suppressor statistics over the corpus (which fault verbs are absent in violation-triggering schedules) is a free analysis worth logging from day 1 — it tells the hypothesis mode where to aim. This is nearly free to implement as a prompt parameter.

### Delta debugging / ddmin (Zeller & Hildebrandt, TSE 2002)
URL: https://www.st.cs.uni-saarland.de/publications/files/zeller-tse-2002.pdf
URL: https://www.debuggingbook.org/beta/DeltaDebugger.html

- ddmin: partition the failing test case into n chunks; try removing each chunk and each complement; on failure reduce into the smaller failing set, else increase granularity. Guarantees 1-minimality (every remaining element is significant). Worst case |c|²+3|c| test runs, best case 2·log₂|c|; Mozilla 95 user actions → 3 in 139 runs.
- Also supports *isolating the difference* between a passing and failing run (dd) — for us: near-miss schedule vs violation schedule, the delta is the mechanism.

**Steal**: two uses. (1) Post-violation: minimize the schedule before it enters the train suite — dense, fast, and it makes the heal agent's job maximally clear. (2) dd between near-miss and violation gives the attack agent a *narrated mechanism* ("the only difference is the reorder at t=40") — the highest-value prompt content we can produce. Determinism makes every ddmin query free of flakiness, which is the #1 practical problem ddmin has in nondeterministic settings.

### FoundationDB simulation testing (SIGMOD 2023 paper + docs)
URL: https://www.foundationdb.org/files/fdb-paper.pdf
URL: https://apple.github.io/foundationdb/testing
URL: https://transactional.blog/simulation/buggify

- Deterministic discrete-event simulation of the whole cluster; tens of thousands of runs per night; "roughly one trillion CPU-hours" equivalent. Bugs replay perfectly from seed + commit.
- **Buggification**: the *system cooperates with the simulator* — inline hooks that inject unusual-but-legal behavior (spurious errors, unusual tuning values, unnecessary delays), each enabled per-run with 25% fire probability. Exists because random network/disk faults rarely compose into high-level dangerous situations ("What's the chance of random packet loss causing a minimal quorum in two consecutive leader elections?").
- **Swarm testing used extensively**: every run randomizes cluster size, workloads, fault params, tuning params, AND a random subset of buggification points. Open-sourced.
- **Conditional coverage macros** (`TEST(buffer.is_full())`) report how many runs reached a condition; if low, devs add buggification/workload to reach it. This is a human-in-the-loop version of our fingerprint targeting.
- Fault-injection distributions are "carefully tuned to avoid driving the system into a small state-space caused by an excessive fault rate" — i.e., too many faults at once collapses the state space. Direct warning for our schedule density.
- Folklore winner "swizzle-clogging": clog a random subset of nodes' connections one by one, then unclog in random order one by one — empirically the best bug-finding fault pattern.

**Steal**: (a) swarm as a first-class schedule parameter (already decided above, now with FDB's production endorsement); (b) the *fault-rate warning* — cap faults per schedule or the store just sits in a degenerate "everything down" state; (c) swizzle-clog as a named schedule template (staged partition + staged heal in scrambled order) — 1-day; (d) the idea of `TEST()`-style reachability counters is exactly our fingerprint mechanism — keep fingerprints per protocol-state, and surface "states reached by < N schedules" as attack targets.

### TigerBeetle VOPR (deterministic simulation testing)
URL: https://github.com/tigerbeetle/tigerbeetle/blob/main/docs/internals/vopr.md
URL: https://tigerbeetle.com/blog/2023-07-06-simulation-testing-for-liveness/
URL: https://tigerbeetle.com/blog/2026-08-20-protocol-aware-dst/
URL: https://github.com/tigerbeetle/tigerbeetle/blob/main/src/vopr.zig (fault parameter ranges)

- Uniform random fault injection was great for **safety**, provably bad for **liveness**: an asymmetric partition (A can send, can't receive) caused a view-change livelock, but uniform mode always eventually healed the partition, so the bug was invisible. Fix: **two-phase schedules** — random chaos phase, then "liveness mode": pick a quorum core, restart downed core replicas, heal intra-core partitions, **make all non-core faults permanent**, assert the core makes progress. Found new bugs immediately.
- Fault classes in `vopr.zig`: packet loss up to 30%, replay (duplicate) up to 50%, path clogging, partition mode/symmetry/probability/stability, storage read/write faults, **misdirected writes**, per-zone fault atlas (corrupt only WAL headers, or only superblock), crash probability boosted 10x when a replica has queued writes.
- Protocol-aware DST (2026): random scenarios explore state space; simulator assertions catch meta-bugs (e.g., paused replicas accidentally still running).

**Steal**: the liveness two-phase template verbatim — it's the cleanest published recipe for attacking the liveness floor, which is one of our 6 targets and the one uniform sampling handles worst. Also steal "asymmetric partitions" as an explicit fault (send-only / receive-only split), and the crash-biasing idea (crash nodes *at moments they have pending work*, not uniformly in time — bias faults toward protocol mid-transitions). Both are prompt parameters, not code.

### TitanFuzz / FUEL (ISSTA 2023 / 2026)
URL: https://arxiv.org/html/2212.14834v4
URL: https://arxiv.org/html/2506.17642v4

- TitanFuzz: LLMs as zero-shot fuzzers for DL libraries; generative + infilling models; guided seed/mutation selection avoids the saturation classic fuzzers hit after 10–20s per API.
- FUEL (follow-up): the key upgrade is **multi-type feedback through an analysis LLM** — raw coverage/bug/exception logs are too long and unstructured for the generation LLM, so an *analysis* LLM first produces a concise "explanation, reasons, and next testing strategy," which is then injected into the generation prompt. Plus feedback-aware simulated annealing over operators, and self-repair of invalid tests. 104 previously-unknown bugs, 14 CVEs.
- Ablation: coverage-type feedback drives coverage; bug-type feedback drives bug finding — they're complementary, feed both.

**Steal**: don't paste raw fingerprints/trace summaries into the attack prompt. One `auto` call to compress ("here is the fingerprint delta and near-miss trace tail: state a next testing strategy in 3 sentences"), then the generation call. That's exactly our two-call budget. Also: self-repair — on validator rejection, feed the rejection reason back for one repair attempt before giving up (cheap validity win; Fuzz4All found invalid-but-close inputs still useful).

### Curiosity-driven exploration from RL (recall — unverified, not re-read)
- Count-based novelty (Bellemare et al. 2016), Intrinsic Curiosity Module (Pathak et al. 2017), Random Network Distillation (Burda et al. 2018): reward = predictability-error or state-novelty, drives exploration where extrinsic reward is sparse. Transferable principle only: **our binary violation signal is sparse (mostly "no violation"), so an intrinsic reward = fingerprint novelty is the correct shaping term** — i.e., "credit" the agent for touching new protocol states even without a violation. Concretely: log and praise new-fingerprint schedules in the corpus as near-misses worth mutating; don't discard them. No RL machinery needed — the selection policy (Thompson sampling over examples) already operationalizes this.

## Recommended attack-loop design for Kintsugi

**Modes (all = one prompt template + one param set over the shared harness):**

| Mode | Trigger | Prompt core | Cost |
|---|---|---|---|
| M1 hypothesis-from-invariant | round-robin / on store-code change | store source (or diff) + invariant text → "state the mechanism that should break this, then the schedule JSON" | 1–2 `auto` calls |
| M2 mutate-near-miss | always available (cheap) | pick 3 corpus schedules via Thompson sampling on new-fingerprint yield; strategy ∈ {mutate-existing, semantic-equiv, generate-new} | 1 call |
| M3 swarm-toggle | interleaved with M1/M2 | "produce a schedule that uses faults ONLY from this subset: {random 50% of verbs}" — occasionally the full set | 1 call |
| M4 liveness-finale (template, not agent) | when liveness floor is the target | chaos phase → heal quorum core → freeze non-core faults → assert progress | 0 extra calls (post-fixup of M1–M3 output or generated directly) |

**Feedback wiring (signal ordering):**
1. Binary verdict (kept/dropped, invariant violated: which) — always, cheap, from the deterministic validator.
2. Fingerprint delta (new protocol states touched) — the *primary* steering signal; drives example selection and mode credit (WhiteFox/FUEL/CodaMosa consensus: middle-tier signal beats raw binary, and compressed-by-LLM beats raw dumps).
3. Near-miss corpus — served as few-shot examples, bandit-selected; near-miss = highest fingerprint novelty without violation.
4. ddmin output ("the delta between this near-miss and this violation is event X at t") — the richest prompt content, computed offline for the top near-misses.

**Prompt skeleton (M1):**
```
You are a distributed-systems fault-injection researcher attacking a 3-node Raft-like KV store.
[store source or recent diff, truncated]
Invariant under attack: {invariant text}.
Hypothesis first: name the mechanism in the code that could violate it under faults
  (e.g., "commit index advances on a minority quorum during partition").
Then emit schedule JSON: timed client ops + timed faults.
Constraints: faults ⊆ {allowed-verb subset (swarm param)}, ≤ {F} fault events,
  total duration ≤ {T} sim-ticks (fault-rate cap — FDB's small-state-space warning).
Previously covered protocol states (do not merely re-touch): {fingerprint summary, compressed}.
Near-miss examples (reached new states, no violation): {2–3 minimized schedules}.
Strategy for this attempt: {generate-new | mutate-existing | semantic-equiv}.
Output: {hypothesis, targeted_invariant, schedule, predicted_first_divergence}.
```

**Quota policy:**
- CodaMosa stall-escalation: run cheap random-timing perturbation of corpus schedules locally (no LLM) while it still yields new fingerprints; escalate to `auto` after k=5 fingerprint-flat attempts; double k if the LLM call also yields nothing (back-off).
- Every accepted schedule enters the suite **after ddmin minimization**; keep both raw and minimized, train on minimized.
- Cap suite growth: only append schedules that (a) violate an invariant, or (b) touch ≥1 fingerprint state no existing schedule touches. Everything else goes to the near-miss pool (bounded, LRU-evicted by novelty yield). This is the "not drowning the suite" rule; it's also Fuzz4All's implicit policy (diversity over volume).
- 2–4 independent fresh-context attempts per mode before re-prompting with the same mode (XBOW redundancy rule); never reuse a long conversation across attempts.
- On validator rejection: one self-repair call with the rejection reason (FUEL), then drop.

## What does not apply and why

- **XBOW/FDB scale** (thousands of agents, trillion CPU-hours, 1,060-attack campaigns): we have a 5-day buildathon, 3 nodes, and a rate-limited validator. Adopt the *policies* (fresh context, redundancy, coverage-awareness), not the fleet.
- **Big Sleep's full agentic tool loop** (debugger, code browser over a huge codebase): our store is small enough to inline; and our feedback is a deterministic simulator verdict, which is *stronger* than Big Sleep's crash-reproduction. Keep the variant-analysis framing, drop the tool-scaffolding cost.
- **Web-pentest bug classes** (IDOR, XSS, canaries): nothing transfers except validation decomposition and the false-positive discipline.
- **Pure RL curiosity machinery**: no gradient updates in 5 days; the principle (novelty as intrinsic reward) is fully captured by fingerprint-driven example selection.
- **AFL-style byte-level coverage feedback**: Big Sleep explicitly showed coverage can be an unreliable guide, and our fingerprint (protocol states) is a semantically better unit; don't build line coverage infrastructure.
- **Directed swarm testing (ISSTA 2016, targeting code from bug-introducing commits)**: attractive later when the store has a real git history of fixes; week-long detour now — plain swarm toggling captures 90% of the value.

## Open questions

1. Does the heal agent benefit from *minimized* vs raw schedules differently? (ddmin cost is simulator runs, which are cheap for us — measure suite runtime growth before deciding whether to also ddmin non-violating accepted schedules.)
2. Should fingerprint novelty be counted per-invariant (six novelty ledgers) or global? Per-invariant gives better targeting but fragments the bandit statistics; start global, split if mode credit gets noisy.
3. Is `semantic-equiv` (timing-only perturbation) better implemented as a *local* non-LLM mutator (free, CodaMosa-style) with the LLM reserved for structural novelty? Probably yes — needs a half-day experiment.
4. Suppressor statistics: how many corpus schedules do we need before "verbs absent in violating schedules" is statistically meaningful (Groce needed ≥4 occurrences per crash symptom)? May only be a demo-days analysis, not a live signal.
5. Do we want asymmetric partitions (TigerBeetle's send-only/receive-only split) as first-class fault verbs, or expressible as partition+drop compositions? Affects both the JSON schema and the fingerprint alphabet — decide by Dec 17 since it's append-only after that.
