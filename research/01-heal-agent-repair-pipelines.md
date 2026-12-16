# 01 — Heal-agent repair pipelines (LLM-based APR) for Kintsugi

Research digest, Dec 16 2026. Scope: prompt/pipeline/ensemble design for the HEAL agent.
Setting reminder: 3-node Go store grown from a **64-line stub floor** (`store/store.go`),
`step(state,event)->(state,effects)`, deterministic simulator, trace prefix = failing test,
patch scored mechanically by full-suite survival + regression gate, model = Fireworks Nexus `auto`
(varying served model), each attempt one call.

---

## TL;DR (decisions)

- **Use a fixed 3-phase pipeline (diagnose → patch → validate), not a free-form agent loop.** Agentless beat agent scaffolds on SWE-bench Lite at $0.70/issue with zero tool decisions ([arXiv:2407.01489](https://arxiv.org/abs/2407.01489)); our store is 3 files, so an agent loop only adds failure modes and non-determinism.
- **Include the whole `store/` code every time.** Agentless minimized context only because repos are huge; here the whole store is tiny and cross-file protocol invariants need full visibility. Spend tokens on the trace, not retrieval.
- **Order the prompt: invariant/contract → minimized failing trace prefix (with annotations) → whole store code → prior accepted patches → output format.** Trace first (after the violated invariant), code second — DDBench found curated debugging context lifted distributed-bug pass rate +18.1pp, and warns misleading context hurts most when observation is far from cause ([arXiv:2608.14863](https://arxiv.org/html/2608.14863v1)).
- **Do not spend a phase "localizing" in the Agentless sense** (file→class→line). With 3 files and a trace, localization is the trace plus the failing invariant; a separate localization call is a week-long detour and risks anchoring on the wrong function.
- **Do add one cheap diagnostic step** ("state the root cause in 3 bullets, then patch") only if it costs one call; combine it into the same prompt as the patch to keep latency at one call per candidate.
- **Sample K=8–10 candidates per failure cluster**: 1 greedy (temp 0) + 7–9 sampled (temp ~0.8, Agentless used 0.8 for 9/10 samples). Dedupe by normalized diff/AST; rank mechanically by full-suite survival, then regression gate, then diff size (Agentless normalized+AST dedupe/majority vote; we have a strictly better mechanical oracle).
- **Keep the free-tier selection signal mechanical**: full-suite survival is strictly stronger than Agentless's LLM-generated reproduction tests + majority vote. Do **not** add LLM-as-judge to selection.
- **Patch format: whole-file replacement is acceptable at this size; prefer `search/replace` blocks or unified diff otherwise.** Agentless's search/replace format reduced hallucination; for a <300-line Go file either works, but structured diff makes dedupe and path-allowlist trivial.
- **Risk is real and must be stated honestly**: protocol/recovery bugs are the hardest family for LLM agents. DDBench tier-1 protocol/recovery symptom-only pass rate 27.7% (39.5% with context) vs 67.7% top model on concurrency+context ([arXiv:2608.14863](https://arxiv.org/html/2608.14863v1)). Budget for many attempts + retries with failure feedback, not one-shot magic.
- **Do not do fine-tuning, retrieval-over-repo, or multi-agent role-play this week.** Fine-tuned APR (RepairLLaMA) needs training data/GPUs; retrieval APR (AlphaRepair) targets single-line Java bugs; multi-agent repair adds coordination cost with no evidence it beats 3-phase + mechanical selection.

---

## Per-source: what to steal

### Agentless — Xia et al., 2024 (arXiv 2407.01489)
URL: https://arxiv.org/abs/2407.01489 · HTML: https://arxiv.org/html/2407.01489v2
Read: full HTML paper (v2).

- **Fixed three-phase pipeline beats agent loops**: localization → repair → validation, no LLM-chosen tools. 32.00% on SWE-bench Lite (96 fixes) at $0.70 avg vs 26 agent baselines; adopted by OpenAI for GPT-4o/o1 evals.
- **Hierarchical context minimization (repo tree → file skeletons → ±10-line edit windows)**: this exists because SWE-bench repos have hundreds of files. Steal the *principle* ("give only what's needed to decide the edit") but apply it to the trace, not the code.
- **Repair sampling + normalization for ensembles**: 1 greedy + 9 samples at temp 0.8 per localized location (4 location sets → 40 patches/bug); Search/Replace edit format (less hallucination than full-file rewrite); selection by regression tests → reproduction test → **AST-normalized majority vote** to dedupe lookalike patches.

### SWE-bench / SWE-agent — Jimenez et al. 2024; Yang et al. 2024
URLs: https://arxiv.org/abs/2310.06770 (SWE-bench; *from memory, not fetched this session*) · https://arxiv.org/html/2405.15793 (SWE-agent) · https://github.com/swe-agent/mini-swe-agent

- **Harness convention worth copying**: task = repo snapshot + problem statement, patch evaluated by hidden test suite with `FAIL_TO_PASS` (failing test now passes) and `PASS_TO_PASS` (regression gate). Our suite survival + regression gate is exactly this, already stronger because schedules are generated.
- **ACI lesson (SWE-agent)**: what makes agents work is a *clean interface*, not freedom. Our interface is `store/` + diff + trace, so keep the model's output channel rigid (diff only, no shell).
- **mini-swe-agent (~100 lines) shows minimal scaffolds suffice when the environment returns crisp feedback** — supports keeping our heal harness thin; the simulator/checker is the real intelligence.

### RepairLLaMA — Silva, Fang, Monperrus, ICSE/TSE 2025 (arXiv 2312.15698)
URL: https://arxiv.org/abs/2312.15698 · HTML: https://arxiv.org/html/2312.15698v6
Read: full HTML paper (v6).

- **Fault localization as a *region* (span), not a line** — and include the buggy code itself, not just a mask. Best representation IR4×OR2 = buggy code shown in a comment + `<FILL_ME>` infill marker + output only the replacement chunk. Fixes 144/488 Defects4J-v2 vs 79 for naive full-function fine-tuning.
- **"Representations matter more than raw model size"**: showing FL signal + buggy code beat buggy-code-only even with fine-tuning. For us: annotate the trace (mark the `ack` and the violating `read`) rather than dumping raw JSONL.
- **Output the minimal fixed chunk (OR2) instead of full function/diff**: shorter outputs → fewer hallucinated edits. Even without fine-tuning, ask for a minimal replacement chunk keyed to a located function.

### AlphaRepair — Xia & Zhang, FSE 2022 (arXiv 2207.08281)
URL: https://arxiv.org/abs/2207.08281 · ICSE 2023 follow-up: https://doi.org/10.1109/ICSE48619.2023.00129

- **Cloze/infilling formulation**: mask the suspicious line(s), let a code model infill. Works for single-line bugs; cheap and zero-shot.
- **Repair templates/context matters**: line-level masking wins on single-line bugs and collapses on multi-line/protocol bugs — a warning for us, our bugs are multi-line state-machine bugs.
- **Not transferable** as an architecture (CodeBERT-era infilling, Java single-line); steal only the idea of making the suspicious region explicit in the prompt.

### Self-Debug — Chen et al., ICLR 2024 (arXiv 2304.05128)
URL: https://arxiv.org/abs/2304.05128

- **Rubber-duck explanation + execution feedback** improves repair: asking the model to explain code and reason over execution output gave +2–3% on Spider and up to +12% on benchmarks with unit tests.
- **Sample efficiency**: feedback + reusing failed predictions matched baselines generating 10× more candidates. Implication: a second-round retry that feeds *the actual new verdict/trace* back into the prompt is high value per token.
- **Few-shot demonstrations of the debugging format** matter; include one tiny worked example of "trace → root cause → patch" in the prompt.

### DDBench — Yan et al., USC, Aug 2026 (arXiv 2608.14863)
URL: https://arxiv.org/html/2608.14863v1
Read: full HTML paper (v1). **This is the closest evidence to our setting** (60 distributed-system bugs, 13 systems, 25 Go, KV stores + consensus libs; mini-swe-agent scaffold; 10 models).

- **Distributed bugs are a genuinely harder, differently-ranked axis**: tier-1 pass rates span 61pp across models that are within 7pp on SWE-bench Verified. Do not assume a model's SWE-bench rank transfers to our heal agent.
- **Curated debug context helps a lot, but must be near the fault**: aggregate pass rate 32.6% → 50.6% (+18.1pp) with median ~321-token context bundles (logs/traces/runtime state). Protocol & recovery bugs gained least (+11.8pp, 27.7%→39.5%); concurrency hazards gained most (+42.5pp). "Abstraction distance" between observation and fault is the key design axis — a high-level symptom far from the fault can *mislead* strong models.
- **Actionable**: our minimized failing trace prefix is exactly the kind of bounded debug context that helps — but annotate it so the observation points at the actual protocol step (e.g., the `send`/`vote`/`recover` entries around the violation), not just the final wrong `get`. Add a short runtime-state snapshot (terms, logs, leader) at the failing tick.

### MASR (multi-agent software repair, ICSE 2025?)
**Not located.** Searches for "MASR" return an unrelated video-understanding paper (arXiv 2504.17213) and "Multi-Agent System Routing". No credible multi-agent-software-repair paper named MASR found. Closest verified multi-agent APR: RepairAgent (ICSE 2025, https://arxiv.org/abs/2403.17134) — an autonomous agent with a finite-state machine over tools, fixes 164/175 Defects4J bugs but is a *tool-using loop* we do not need. Treat MASR as unverified.

### Surveys / benchmark hygiene
- Systematic review of LLM-based APR: https://arxiv.org/pdf/2405.01466 (taxonomy: cloze-style vs generative, FL-based vs FL-free; **from memory for specifics, not read in full**).
- 2025 APR review: https://link.springer.com/article/10.1007/s10115-025-02383-9 (not read).
- SWE-rebench (NeurIPS 2025 D&B, https://openreview.net/forum?id=nMpJoVmRy1): decontaminated, continuously refreshed SWE task pipeline. Relevant only as methodology hygiene: our fitness is a generated simulator suite, not static GitHub issues, so training-data contamination of the *answer* is near-zero; contamination would only mean the model knows generic Raft patterns — which is fine and even desired.

### Adjacent distributed-systems LLM work (not repair pipelines, context only)
- Agora (arXiv 2605.29910): LLM agents for bug detection in consensus protocols (Raft/EPaxos/HotStuff/BullShark) — supports using structured runtime evidence, not raw code reading.
- DistDebug-Bench (arXiv 2611.03523): LLM agents diagnosing distributed bugs — **not fetched**, titles only.
- PatchyBFT (arXiv 2609.18512): LLM diversification of BFT/Raft implementations — not fetched.

---

## Recommended heal-agent pipeline for Kintsugi

### Phase 0 — cluster (Go side, no LLM)
Cluster failures by `(invariant, trace signature)`. For each cluster pick one representative seed and minimize its trace prefix (already specified in contract). Pass to heal agent.

### Phase 1+2 — single-call diagnose+patch (fixed, no agent loop)
One call = one candidate. No tool use. The prompt contains everything needed:

```
SYSTEM
You are repairing a 3-node replicated key-value store in Go inside a deterministic
fault simulator. You may only edit files under store/. The client API
(Put/Get/Delete signatures) is frozen. Return ONLY the patch in the requested format.

[1] CONTRACT & INVARIANT VIOLATED
- Invariant name + one-line definition (e.g. no-lost-acknowledged-write).
- Semantics note: refusal under faults is legal; liveness floor applies only in
  fault-free windows. Acks are promises.
- Exact verdict: seed, tick, op id, expected vs observed.

[2] MINIMIZED FAILING TRACE PREFIX  (the failing test)
- JSONL entries up to and including the violating entry.
- Annotate: mark the ack that created the promise, the fault window boundary,
  and the violating read/claim. Include a compact state snapshot at failing tick
  (per node: term, votedFor, log entries, commitIndex, leader).

[3] STORE CODE (whole package)
- Every file in store/, with line numbers.

[4] PRIOR ACCEPTED PATCHES (one-line summaries + diff stat)
- So the model does not re-introduce a fixed bug or repeat a rejected idea.

[5] OUTPUT
- <ROOT_CAUSE> 2-3 sentences naming the mechanism (e.g. "follower acks write
  without quorum confirmation") </ROOT_CAUSE>
- <PATCH> minimal search/replace blocks or unified diff touching only store/ </PATCH>
```

Why this order: invariant gives the goal, trace gives the evidence (DDBench: bounded runtime context near the fault is the single largest lever), code lets the model verify against actual symbols, prior patches prevent regressions, output spec keeps parsing mechanical.

### Phase 3 — validate + select (Go side, mechanical)
1. Apply patch in fresh worktree; reject non-compiling or out-of-allowlist paths.
2. Run full train suite + regression gate (previously fixed seeds).
3. Score = (regression pass, full-suite survival, diff size, cost). No LLM judge.

### Candidate ensemble strategy
- **K = 8 per cluster** initially (1 greedy temp 0 + 7 sampled temp 0.8). Bump to 12–16 only if acceptance rate <20%.
- **Prompt variants for diversity** (cheap, better than temperature alone): (a) base prompt; (b) base + "focus on message handling / fencing"; (c) base + "focus on election and term logic"; (d) base + "focus on restart recovery and commit index". Use variants to steer coverage across the 5 invariants.
- **Dedupe**: normalize patch (strip whitespace/comments; or canonicalize Go AST via `go/format` + `go/ast`) and drop exact duplicates before running the suite.
- **Retry loop (Self-Debug)**: if all K fail, take the best candidate's *new* verdict + failing trace and issue one follow-up round of K=4 with the previous attempt + its failure trace appended. Max 2 rounds per cluster.
- **Selection**: full-suite survival is the ground truth; ties broken by regression-gate margin, then diff size, then cost. This strictly dominates Agentless's reproduction-test/majority-vote selection because our "test" is exact and replayable.

### 1-day vs week-long
- **1 day (do now)**: fixed 3-phase prompt above; K=8 sampling; dedupe; mechanical selection; retry round with new trace; logging of served model per attempt (Nexus routing).
- **Week detour (skip)**: fine-tuning (RepairLLaMA), embedding/retrieval localization, multi-agent role-play (MASR-style), LLM-generated reproduction tests, AST-based patch equivalence beyond basic dedupe, training a custom reranker.

---

## What does not apply to us and why

- **Agentless's hierarchical localization** (repo tree → skeletons → edit windows): built for 1000-file repos. Our store is 1–3 small files; the trace *is* the localization. Adding a localization call wastes latency and risks anchoring on the wrong function (DDBench abstraction-distance warning).
- **Agentless's reproduction-test generation**: SWE-bench has no failing test; we already have the minimized failing trace and a deterministic suite. LLM-generated tests would be strictly weaker and slower.
- **Agentless majority-vote selection**: used only because their validation is noisy/absent. Our full-suite survival is an exact oracle.
- **RepairLLaMA fine-tuning / RepairLLaMA adapters**: needs a labelled corpus (Megadiff) and GPUs; also its target is single-function Java bugs. Not compatible with "each attempt is one Nexus `auto` call".
- **AlphaRepair cloze infilling**: single-line bug assumption; our bugs are protocol state-machine bugs spanning functions. Keep only the "mark the suspicious region" idea.
- **RepairAgent-style autonomous tool loop**: adds turns/tool-call errors; Agentless evidence says fixed pipeline wins on small, well-specified tasks. Our model is `auto` (routing varies) — a rigid single-call contract is far safer under unknown served models.
- **SWE-bench contamination discussion (SWE-rebench)**: our fitness is generated schedules, not GitHub issues; no benchmark-gaming path. Only generic Raft knowledge may be memorized — desirable, not contamination.

---

## Open questions

1. **Stub-floor synthesis vs repair**: early on there are no planted bugs — the heal agent is implementing from an empty `step` function. Does the trace prefix help at all when the failure is "liveness floor: no acks"? Likely the first prompts need a spec-oriented variant ("implement minimal leader+replication to satisfy liveness and invariants") rather than bug-fix phrasing. Worth a 10-minute A/B on prompt wording.
2. **How much trace is enough?** DDBench used median ~321 tokens; our minimized prefix may be larger under partitions. Measure acceptance vs prefix length (truncate to last N events before violation + full faults) to find the sweet spot.
3. **Served-model variance under `auto`**: DDBench shows 61pp spread across models on distributed bugs. Should the orchestrator increase K when the served model is weaker, or simply rely on mechanical scoring? (Likely just increase K; scoring already filters bad patches.)
4. **Retry feedback value**: Self-Debug shows gains from execution feedback, but our failure is a suite verdict + new trace; measure whether round-2 retries actually improve acceptance or just burn budget.
5. **Prior-patch summary length**: the "list of previously accepted patches" can grow; does it help (prevents regressions) or anchor/hurt when many? Cap at last N with one-line diffstat and invariant fixed.
6. **Is there any published benchmark specifically on *repair* (not detection) of consensus/Raft bugs?** DDBench is the best found (60 bugs incl. Raft, 2026) but uses historical fixes with hidden oracles, not deterministic simulator traces; our setting (trace-replay oracle) may be easier than DDBench's symptom-only condition — worth stating as a caveat in the demo.
