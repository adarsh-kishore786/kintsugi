# 02 — Evolutionary Loop Mechanics

Cluster: AlphaEvolve, OpenEvolve, ShinkaEvolve, Darwin Gödel Machine, FunSearch, novelty
search / MAP-Elites — what to steal for the HEAL loop (generations, prompt evolution,
archives, diversity) with ~1 day of harness time.

---

## TL;DR (decisions, not summaries)

1. **Smallest AlphaEvolve-shaped thing: append-only JSONL results log + git.** Program
   database = `results/attempts.jsonl` (one row per attempt) + accepted commits on the store
   branch. No service, no checkpoint framework.
2. **Islands = failure classes.** Each class owns its exemplar and rejected-attempt bucket.
   Cross-class propagation happens through merged `store/` HEAD + one-line summaries of
   globally accepted fixes — no migration machinery.
3. **Prompt evolution = 2–3 accepted exemplars + 2–3 rejects with mechanical failure reasons.**
   OpenEvolve defaults: 3 top + 2 diverse + last 3 previous attempts + 5 inspirations;
   AlphaEvolve feeds rendered evaluator results and diagnostic text into later prompts. Use
   compact diffs + score line + failure reason, not historical code.
4. **Include negative examples, but compactly.** Every system feeds failures back (OpenEvolve
   attempt outcomes + artifacts; AlphaEvolve "what NOT to do" lines; DGM discovered "history
   of what was tried and why it failed"). Phrase as "attempt → failed regression gate on seed
   N" with a one-line diff summary; don't paste several full failing patches.
5. **Diversity for K=3–5 per class is a prompt-slot trick, not infrastructure.** Slot 0 =
   elite exemplars; slot 1 = recent rejects/errors; slot 2 = fresh (no exemplars); optional
   slot 3 = full rewrite. Add normalized-diff-hash duplicate rejection before evaluation.
6. **MAP-Elites is overkill at our scale** (~10 classes, 300–10k schedules). Per-class
   "best accepted + last N rejected" is already a 1-D niche archive. Optional QD-lite: top-1
   per `(class, invariant_mask)` in a dict (<50 cells).
7. **Acceptance stays binary; expose graded diagnostics to the loop.** FunSearch says rich
   scoring beats binary; AlphaEvolve optimizes scalar dicts + diagnostic text. Gate = full
   suite + regression (frozen), but log `suite_passed/total`, per-invariant booleans,
   target-seed pass, compile/apply errors; use for ranking rejects and prompts.
8. **Use an evaluation cascade:** apply/build → target failing seed → full train suite →
   regression gate (OpenEvolve thresholds `[0.5, 0.75, 0.9]`; AlphaEvolve prunes faulty
   programs early). Saves wall clock at concurrency 25.
9. **Run async, not lockstep generations.** AlphaEvolve's pipeline is throughput-first; keep
   a logical `generation` in the log for the writeup, but let a worker pool pull
   `(class, slot)` jobs continuously — fits the fixed-wall-clock scaling experiment.
10. **1-day vs week detour:** adopt log+git archive, SEARCH/REPLACE diff prompts, per-class
    exemplars+rejects, slot-varied context, cascade, duplicate-diff filter, per-attempt
    telemetry. Defer: embeddings/novelty judge, bandit ensemble (Nexus `auto` already varies
    model), meta-scratchpad agent, meta-prompt co-evolution, adaptive MAP-Elites bins, island
    migration, crossover, self-modifying harness (DGM).

---

## Per-source notes (what to steal)

### AlphaEvolve — DeepMind whitepaper (Novikov et al., 2025)
URLs: https://arxiv.org/abs/2506.13131 · https://arxiv.org/html/2506.13131v1 · https://deepmind.google/blog/alphaevolve-a-gemini-powered-coding-agent-for-designing-advanced-algorithms/ · https://docs.cloud.google.com/gemini/enterprise/docs/alphaevolve/developer-guide/context-and-prompt-configuration

- Pipeline: prompt sampler → LLM(s) → evaluators → program database → prompts. Database is
  "inspired by a combination of MAP-Elites and island-based population models" (§2.5).
- Evaluator returns a **dict of scalar metrics** (multiple scores; diverse "definitions of
  good" in prompts improve even a single target, §2.4); supports evaluation cascade,
  LLM-graded feedback, parallel evaluation.
- Prompts: prior solutions + instructions + explicit context + **stochastic formatting** +
  rendered evaluation results + optional **meta prompt evolution** (§2.2). Cloud docs:
  evaluator diagnostic text "automatically appended to future prompt structures"; include
  "specific, explicit instructions detailing what NOT to do"; built-in prompt diversification.
- **Steal:** scalar dict evaluator (accept + diagnostics), cascade, rendered failure feedback,
  stochastic instruction variants, "what NOT to do" lines. Skip meta-prompt DB and the
  Flash+Pro ensemble (log Nexus `model_served` instead).

### OpenEvolve — open-source AlphaEvolve
URLs: https://github.com/algorithmicsuperintelligence/OpenEvolve · https://raw.githubusercontent.com/algorithmicsuperintelligence/openevolve/main/openevolve/config.py · https://raw.githubusercontent.com/algorithmicsuperintelligence/openevolve/main/openevolve/prompt/sampler.py · https://raw.githubusercontent.com/algorithmicsuperintelligence/openevolve/main/openevolve/prompt/templates.py · https://raw.githubusercontent.com/algorithmicsuperintelligence/openevolve/main/openevolve/database.py

- Defaults: `num_top_programs=3`, `num_diverse_programs=2`, `num_previous_attempts=3`,
  `num_inspirations=5`, `exploration_ratio=0.2`, `exploitation_ratio=0.7` (0.1 random/
  weighted), `num_islands=5`, `migration_interval=50`, `migration_rate=0.1`, `temperature=0.7`,
  `top_p=0.95`, `archive_size=100`, `population_size=1000`, cascade `[0.5, 0.75, 0.9]`.
- Prompt layout: current metrics + "areas identified for improvement" (current vs parent:
  improved/declined/stable, feature coords, "code too long, simplify") → artifacts/errors →
  history: **Previous Attempts** (changes, performance, outcome), **Top Performing Programs**
  (code, score, key features), **Inspiration Programs** (score, type, unique features) →
  current program → strict SEARCH/REPLACE diff task. Also `programs_as_changes_description`
  and per-island `island_system_messages` / `island_initial_programs`.
- Sampling: parent per island = 20% random / 70% elite archive / 10% fitness-weighted;
  inspirations only from parent's island (best + top `n*elite_selection_ratio` + nearby
  feature cells); dedupes programs across sections. Optional embedding novelty (0.99) + LLM
  judge (credits Shinka).
- **Steal:** prompt section order + diff format; parent-vs-current metric lines; counts
  3 top / 2 diverse / 3 previous as starting ratios; per-island system line; compact change
  summaries; cascade.

### ShinkaEvolve — Sakana AI (2025)
URLs: https://sakana.ai/shinka-evolve/ · https://arxiv.org/html/2509.19349 · https://sakanaai.github.io/ShinkaEvolve/core_concepts/ · https://sakanaai.github.io/ShinkaEvolve/configuration/

- Innovations: parent sampling balancing exploration/exploitation (power-law rank, or
  performance × `1/(1+N)` offspring count), **code novelty rejection sampling** (embedding
  cosine ~0.95 + optional LLM judge), UCB1 bandit over LLMs + **meta-scratchpad** (every T
  gens, summarize evaluations into recommendations appended to the mutation prompt).
- Archive/islands: fixed-size archive with elite cap; sample island uniformly, then parent +
  inspirations within it; island-best never migrates; mutations = diff, full rewrite,
  crossover. Reported: embedding novelty rejection gives substantial gains, LLM judge
  marginal; 150 samples for SOTA circle packing; 30 generations for MoE loss.
- **Steal:** parent weighting by `1/(1 + offspring_count)` (from log); duplicate filter before
  eval; one hand-written "known pitfalls" line per class (skip the meta-agent). Skip bandit
  (auto routing) and embeddings (use diff hashes).

### Darwin Gödel Machine — Sakana AI / UBC (2025–2026)
URLs: https://arxiv.org/abs/2505.22954 · https://arxiv.org/html/2505.22954 · https://sakana.ai/dgm/ · https://proceedings.iclr.cc/paper_files/paper/2026/file/aa5f5e6eb6f613ec412f1d948dfa21a5-Paper-Conference.pdf

- Growing archive of agents; parent selection ∝ performance and ∝ 1/(number of children);
  every archived agent keeps non-zero selection probability; only agents that compile / can
  edit are admitted; exploration policy itself is fixed (not self-modified).
- Finding: archived stepping stones that temporarily score *below* their parent later lead to
  breakthroughs; hill-climbing gets stuck; discovered improvements include patch validation,
  multi-attempt ranking, and "history of what has been tried before (and why it failed)".
- **Steal:** keep rejected patches (stepping stones + negative examples); give all archived
  patches non-zero probability; record failure reason. Don't self-modify the harness now.

### FunSearch — Romera-Paredes et al., Nature 2023
URLs: https://www.nature.com/articles/s41586-023-06924-6 · https://pmc.ncbi.nlm.nih.gov/articles/PMC10794145/

- Frozen LLM + systematic evaluator; "best-shot prompting" samples k=2 programs from a
  uniformly chosen island; skeleton with isolated evolve block; resets worst half of islands
  every 4h, seeding from best of surviving islands; favors higher-scoring and shorter programs.
- Requirements: efficient evaluator; **rich scoring quantifying improvements (not binary)**;
  skeleton with isolated mutable part. Limits: single evolved function, no archive/QD grid,
  no prompt evolution; high variance (4/140 runs found n=8 cap set); single-island ablation
  ("Less Diversity") mattered.
- **Steal:** isolated mutable block = `store/` only, frozen API skeleton; tie-break by shorter
  diff; report variance honestly. "Rich scoring" motivates our diagnostic vector.

### Novelty search & MAP-Elites — quality-diversity theory
URLs: https://www.frontiersin.org/journals/robotics-and-ai/articles/10.3389/frobt.2016.00040/full · https://arxiv.org/pdf/1504.04909 · https://doi.org/10.1162/evco_a_00025

- MAP-Elites: pick N feature dimensions (behavior characterization, BC), discretize into bins,
  each cell keeps the fittest individual ever mapped there; parents sampled uniformly from
  occupied cells; replace occupant only if fitter. Novelty search rewards distance to
  k-nearest behaviors (k=20 in review).
- Caveat (QD review): BC **alignment with quality** matters; aligned BCs help escape deception,
  unaligned BCs can *hurt* QD. Picking a BC is a design decision, not a free win.
- **Steal:** niche = failure class; warning that our class signature describes the *task/
  failure*, not candidate patch behavior. Any second descriptor must align with success
  (suite-pass bucket or changed-invariant mask).

---

## Recommended generation/prompt-evolution design for Kintsugi

### Archive schema (append-only, no service)

`results/attempts.jsonl` — one row per candidate patch:

```json
{
  "attempt_id": "c3-s1-0042", "ts": "...", "generation": 3, "slot": 1,
  "class_id": "inv1/partition-before-ack", "base_store_sha": "<git sha>",
  "parent_attempt_ids": ["c3-s0-0041"], "diff": "...", "diff_hash": "<sha256>",
  "model_served": "...", "tokens_in": 0, "tokens_out": 0, "cost_usd": 0.0,
  "eval": {
    "apply_ok": true, "compile_ok": true, "target_seed_pass": false,
    "suite_passed": 12, "suite_total": 40,
    "invariant_results": {"inv1": false, "inv2": true, "inv3": true, "inv4": true,
                          "inv5": true, "liveness": false},
    "regression_gate_ok": false, "failure_reason": "regression:seed_017",
    "stderr_excerpt": "...", "accepted": false
  }
}
```

Accepted patches also become commits on the store branch (log stores commit sha); rejected rows
are never deleted. Derived views: `accepted_for(class)` sorted by (suite_passed, -diff_size);
`rejected_for(class)` last 3 with failure reason + metric line; `accepted_global()` one-line
summaries; `offspring_count[id]` from `parent_attempt_ids`. Optional QD-lite:
`elite[(class_id, invariant_mask)] -> attempt_id` (top-1 dict, <50 cells).

### Prompt assembly pseudocode

```python
def build_prompt(cls, store_code, archive, slot, K):
    accepted = archive.accepted_for(cls.class_id)
    rejected = archive.rejected_for(cls.class_id)[-3:]
    if slot == 0:   exemplars = accepted[-2:]     # exploit elite
    elif slot == 1: exemplars = []                # fresh attempt
    elif slot == 2: exemplars = accepted[-1:]     # single exemplar
    else:           exemplars = accepted[-1:]     # + full-rewrite instruction

    system = HEAL_SYSTEM + SLOT_HINTS[slot] + cls.island_hint
    # island_hint: 1 line naming invariant + common pitfall for this class
    # SLOT_HINTS: minimal fix / untried approach / liveness focus / clean rewrite

    user = f"""
FAILURE CLASS: {cls.class_id} | INVARIANT: {cls.invariant_name}
MINIMIZED TRACE PREFIX: {cls.trace_prefix}
REGRESSION GATE (must keep passing): {cls.gate_seed_ids}
GLOBALLY ACCEPTED FIXES (do not regress):
{format_summaries(archive.accepted_global())}
PREVIOUS ATTEMPTS ON THIS CLASS (do not repeat):
{format_rejects(rejected)}  # "- summary -> failure_reason (suite p/t)"
EXEMPLAR PATCHES:
{format_exemplars(exemplars)}  # "### id suite p/t\\n{diff}"
CURRENT store/ CODE:
```go
{store_code}
```
TASK: Output SEARCH/REPLACE edits confined to store/. Do not touch frozen API.
If a prior attempt failed, state briefly why your change avoids that failure.
"""
    return system, user
```

Rules: dedupe exemplars across sections; never show attack reasoning (goal.md); use
diffs/summaries not historical store snapshots; always show current small `store/`; reject
exact duplicate `diff_hash` (and in-flight hash) before eval; optionally weight exemplars by
`1/(1 + offspring_count)`.

### Scheduler / generation structure

- Queue of failure classes; worker pool size `C` (1, 5, 25) pulls `(class_id, slot)` jobs;
  round-robin classes; cap in-flight attempts per class at K.
- Per job: build prompt → call Nexus `auto` → parse diff → apply in worktree → cascade:
  (1) apply + `go build`, (2) replay target failing seed, (3) full train suite
  (`suite_passed`, per-invariant), (4) regression gate. Always append a log row (even
  parse/apply failures, `apply_ok=false`). If accepted: commit to store branch, update
  `accepted_global`, mark class solved when its target seed passes.
- Logical `generation` = completed waves of K attempts per class; kept in the log for analysis
  while execution is async.
- Graded diagnostics (suite_passed, invariant mask, stderr) rank rejects/exemplars and feed
  prompts; **never** affect acceptance.

---

## What does not apply and why

- **Meta-prompt evolution / co-evolved prompt database:** needs a second evolutionary loop; hand-written slot hints + per-class system lines suffice.
- **Embedding novelty + LLM novelty judge:** extra service/LLM call per candidate; diff-hash + slot-varied prompts capture most value; Shinka says the judge is marginal.
- **Bandit LLM ensemble / Flash+Pro ensemble:** Nexus `auto` varies the model already; log it and analyze per-model outcomes.
- **Full MAP-Elites grid / adaptive bins / per-island feature maps:** overkill for ~10 classes and 300–10k schedules; class buckets are already niches; the class signature is a task descriptor, not a candidate-behavior BC (QD alignment warning).
- **Island migration topologies / periodic resets:** shared store HEAD propagates good ideas; a 4h reset schedule doesn't fit a 5-day hackathon.
- **Crossover mutations:** combining two patches to the same small store usually conflicts; diff + occasional full rewrite is enough.
- **DGM self-modifying harness:** expensive/risky in 1 day; the frozen simulator/checker is the product point (goal.md guardrails). Keep the harness fixed.
- **Meta-scratchpad summarizer agent:** one hand-written pitfalls line per class gives most benefit without another agent call.

---

## Open questions

1. **Class selection under fixed wall clock:** unsolved classes vs high-`suite_passed`
   near-misses vs round-robin? Default round-robin with in-flight cap K; log and compare.
2. **Exemplar count before anchoring/context bloat:** OpenEvolve defaults target large
   codebases; for tiny `store/`, 1–2 exemplars + 2–3 rejects is likely enough.
3. **Other classes' accepted patches as full exemplars?** Default: one-line summaries
   globally, full diffs only within the same class (avoids architecture bias).
4. **Does graded partial credit help selection or invite hacking?** Used only for ranking
   rejects/exemplars, never acceptance; watch for many-seed passes that miss the target invariant.
5. **Duplicate-diff filter scope:** exact duplicates global; near-duplicates per class, since
   a diff rejected for A may help B. **Stalled class:** keep in rotation, shift slot mix toward
   fresh/full-rewrite, optionally surface its reject summary into the attack novelty prompt.
