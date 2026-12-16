# 04 — Test-Time Compute / Inference-Time Scaling

Cluster: theory and empirical shape of repeated sampling / best-of-N with verifier, for Kintsugi's
headline experiment (same start state, fixed wall clock, heal concurrency {1, 5, 25}, one run per
point, Nexus `auto` routing varies the served model).

## TL;DR (decisions)

1. **Expect an S-curve on log-attempts, not a straight line in wall-clock.** Coverage rises near-log-linearly with independent attempts then saturates at a policy/verifier ceiling (Brown et al. 2024; Wu et al. 2024). With 3 points and fixed wall clock, prior is "gain 1→5, ambiguous/flat 5→25."
2. **Our loop is pass@k-shaped (coverage + selection), not pass^k (reliability).** We need one good candidate per failure class; deterministic full-suite verifier selects. Report pass@k-style coverage per class; treat pass^k as run-reliability, unestimable from N=1 runs.
3. **Our deterministic verifier is an advantage; its ceiling is the story.** Math/reward-model selectors plateau ~100 samples (Brown §4.1); our verifier is exact on train suite. Flat curves should point first to **diversity collapse**, **verification throughput**, or **problem exhaustion**, not "verifier noise."
4. **Log per-attempt rows, not only per-run aggregates.** Per candidate: class id, generation, served model, tokens/cost, compile ok, suite pass count, regression-gate result, accepted, diff hash, queue/generate/verify time, rejection reason. Hundreds of candidate rows enable bootstrap error bars from N=1 run per point.
5. **Log the bottleneck split.** If attempts/sec at 25× is not >5× that at 5×, you are measuring build/worktree/full-suite serialization, not inference scaling.
6. **Log diversity.** Unique-diff rate, normalized-AST/hash duplicate rate, per-class spread separate "same wrong patch repeated" from "model cannot solve class."
7. **Use positive temperature, fixed across points; vary context/prompts.** Evidence: code temp 0.6/top-p 0.95 (CodeContests), temp 1.6 for SWE-bench agent trajectories (Brown App. A). Don't use greedy when sampling K.
8. **K per iteration is coverage; more generations compound via regression gate/context.** With fixed wall clock, log both concurrency and effective K completed per class/generation so the curve isn't confounded.
9. **`auto` routing makes this a concurrency/budget experiment, not a model-quality experiment.** Log served model + token spend per attempt and report mix per point. Claim: "under `auto`-routed serving, raising concurrency … changed X," never "more compute/stronger model causes …."
10. **Publish flatness as a valid result with the telemetry explaining it.** Flat + bottleneck evidence is a finding about agentic repair loops; flat without attempt telemetry is an uninterpretable null.

## Per-source notes (URL + what to steal)

### Large Language Monkeys (Brown et al., 2024) — https://arxiv.org/abs/2407.21787
Full HTML read: https://arxiv.org/html/2407.21787v3
- **Coverage vs precision.** Coverage = fraction solved by any sample; precision = ability to
  identify correct sample. With automatic verifiers, coverage gains translate directly to
  success; without them, majority vote/reward models plateau (~100 samples) while coverage rises
  past 95%.
- **Scaling shape.** `log(coverage) ≈ a·k^b` (exponentiated power law) over up to 10k samples;
  family S-curves share slope, differ by horizontal offset. Plot accepted fixes vs cumulative
  attempts on log-x; fit only descriptively.
- **Anchors.** SWE-bench Lite 15.9% (1) → 56% (250) with DeepSeek-Coder-V2; Gemma-2B CodeContests
  0.02% → 7.1% over 10k; Pythia-160M MATH 0.27% → 57%. Tail gains are expensive.
- **Software verifier caveats.** 11.3% SWE-bench Lite problems had flaky tests; CodeContests had
  false negatives from malformed tests. Our simulator/checker is deterministic — an advantage;
  still log suite-pass counts, and check held-out generalization of accepted patches.
- **Sampling settings.** CodeContests temp 0.6/top-p 0.95; SWE-bench agent trajectories temp 1.6
  (swept on 50 problems); MATH/GSM8K 0.6; Lean 0.5. Do a tiny temp sweep, freeze one.
- **Diversity/multi-turn are stated next levers.** Positive temp was their only diversity
  mechanism; conditioning tags + execution feedback proposed. Kintsugi's failure-class context +
  prior fixes is such conditioning — measure whether candidates are actually distinct.

### How Do Large Language Monkeys Get Their Power (Laws)? (Schaeffer et al., 2025)
https://arxiv.org/abs/2502.17578 (abstract read; details unverified)
- Per-problem failure falls exponentially in attempts; aggregate polynomial/log-linear scaling
  comes from a **heavy-tailed distribution of per-problem success probabilities**. A few very
  hard problems warp the aggregate.
- Steal: report per-failure-class curves. A few protocol-level planted bugs may have tiny p and
  dominate the tail; don't forecast from 3 points.

### Scaling LLM Test-Time Compute Optimally… (Snell et al., 2024)
https://arxiv.org/abs/2408.03314 (abstract read; details unverified)
- Compute-optimal allocation adapts per prompt difficulty; beats best-of-N baseline >4×
  efficiency; smaller model + test-time compute can beat 14× larger model when single-attempt
  success is non-trivial.
- Steal: fixed K per class wastes candidates on easy classes and starves hard ones. Log
  class-level p; adaptive K is follow-up, not headline run.

### Inference Scaling Laws: Compute-Optimal Inference (Wu et al., 2024)
https://arxiv.org/abs/2408.00724 · HTML: https://arxiv.org/html/2408.00724v3
- Under fixed FLOPs, smaller model + more samples often optimal early; larger models win once
  small model saturates. Fit `log10(C)=1.19 log10(N)+2.03` in their setting.
- **Saturation asymptotic:** voting/selection accuracy converges to a limit set by model output
  distribution (Theorems 1–2); sampling alone cannot exceed it without better search/repair.
- Steal: we can't control model size under `auto`, but log model/tokens per attempt to check
  whether 5→25 changes coincided with routing shifts. They repeat each config for variance; we
  substitute bootstrap over candidates/classes.

### When To Solve, When To Verify (Singhi et al., 2025)
https://arxiv.org/abs/2504.01005 (abstract read; details unverified)
- Under fixed inference budget, compute-optimal favors scaling solution generation more
  aggressively than verification count; SC beats GenRM at most practical budgets.
- Steal: with cheap deterministic verifier, spend on more candidate patches, not extra verifier
  passes. But measure verification wall-clock: full suite per candidate can dominate.

### Is Best-of-N the Best of Them? (Huang et al., 2025)
https://proceedings.mlr.press/v267/huang25c.html (abstract read; details unverified)
- Naive Best-of-N with imperfect reward model can degrade via reward hacking at large N;
  depends on policy coverage over good responses and verifier quality.
- Steal: track selector discrimination — candidates passing train suite but failing held-out;
  rejection breakdown (full-suite fail vs regression gate). Make selector ceiling visible.

### Tail Competition Explains Scaling in Best-of-N… (Yano et al., 2026)
https://arxiv.org/abs/2610.19362 (abstract read; details unverified)
- Best-of-N competes reward tails of correct vs incorrect responses; with incomplete selector,
  convergence can be polynomial not exponential; three regimes incl. incorrect-tail-dominant
  where more sampling hurts.
- Steal: our train-suite verifier is near-oracle; the real gap is held-out generalization. Log
  held-out pass for accepted patches; if held-out stops improving, extra sampling chases suite
  quirks (reward hacking the suite).

### Trust but Verify! Verification Design for Test-time Scaling (Venktesh et al., 2025)
https://arxiv.org/abs/2508.16665 (abstract read; details unverified)
- Taxonomy: prompt/discriminative/generative verifiers; process vs outcome. Verifier quality
  drives TTS gains.
- Steal: classify Kintsugi verifier as **outcome, execution-based, deterministic, with
  regression gate**; contrast with PRM/ORM best-of-N (no learned reward model to hack, but finite
  suite + hard conjunction gate can reject partial fixes).

### Self-Consistency (Wang et al., 2022)
https://arxiv.org/abs/2203.11171 (abstract read; details unverified)
- Majority voting over sampled reasoning paths when unique answer and no programmatic checker.
- Steal: do **not** use majority vote/modal patch. Fails when rare correct patches are
  outnumbered by common wrong ones (Brown Fig. 7); code diffs have many semantically equivalent
  texts. Verifier selects; break ties by fitness then cost/time per contract.

### τ-bench and pass^k (Yao et al., 2024)
https://arxiv.org/abs/2406.12045 · HTML: https://arxiv.org/html/2406.12045v1
- **pass@k** = chance at least one of k i.i.d. trials succeeds (discovery/coverage);
  **pass^k** = chance all k succeed (reliability). pass^k drops sharply (gpt-4o pass^8 <25%
  retail). Unbiased formulas given for both.
- Steal: repair loop is pass@k semantics within a run; headline "store quality vs concurrency"
  is one realized run, not expected reliability. Label single-run curve explicitly.

### Evaluating LLMs Trained on Code (Chen et al., 2021)
https://arxiv.org/abs/2107.03374 (abstract read; details unverified)
- Origin of pass@k unbiased estimator `E[1 - C(n-c,k)/C(n,k)]`; HumanEval 28.8% → 70.2% with
  100 samples.
- Steal: report per-class pass@1 (single-candidate acceptance) and pass@k (at least one accepted
  in K) from candidate logs.

### Thinking Longer, Not Larger: SWE Agents via Scaling TTC (Ma et al., 2025)
https://arxiv.org/abs/2503.23803 · HTML: https://arxiv.org/html/2503.23803v2
- External TTC: generate candidate patches, execution verification (repro + regression tests),
  ORM tie-break. Dev-Search (PRM localization + execution verify + ORM) beats execution-only,
  voting, random tie-break at budgets 1,2,4,8. 32B model 37.6% → 46% with external TTC.
- "End-point only" verification underuses budget; process-level search helps. In Kintsugi,
  better failure-cluster context may matter more than raw K.
- Steal: log how often multiple candidates pass suite and need tie-break. Frequent ties = easy
  selection/K plentiful; rare ties = K is bottleneck.

### Scaling Inference-Time Compute with Teams of Coding Agents (Samway et al., 2026)
https://arxiv.org/abs/2610.17471 (abstract read; details unverified)
- More agents cause duplicate work/coordination failures/cost; implementers and verifiers
  plateau beyond ~4 workers while planners keep improving; cheap models help as planners not
  implementers.
- Steal: directly relevant to 25× token risk — log duplicate rate, per-phase time, verifier
  queueing. Plateau at 25× may be coordination/infrastructure, not capability.

### Surveys / diversity / temperature
- Survey of Test Time Scaling for Reasoning (Xia et al.): https://arxiv.org/abs/2504.13828
  (abstract read). Parallel sampling, tree search, multi-turn correction, long CoT; code/agents.
- Revisiting TTS: Diversity-Aware (Chung et al.): https://arxiv.org/abs/2506.04611 (abstract
  read). Reasoning models often low-diversity, limiting TTS; measure diversity, don't assume.
- Optimizing Temperature for Multi-Sample Inference (Du et al.):
  https://arxiv.org/abs/2502.05234 (abstract read). Temp strongly affects aggregation; tiny
  validation sweep recommended.
- Test-Time Calibration for Parallel Sampling (Tang et al.): https://arxiv.org/abs/2510.15674
  (abstract read). Verifier scores can recalibrate later sampling; future work.

## Experiment design & telemetry recommendations for Kintsugi

### 1. Log per attempt (candidate patch) — JSONL, never aggregate away
- `run_id`, `concurrency`, `generation`, `failure_class_id` (invariant + trace signature hash),
  `class_attempt_index`, `candidate_id`
- `model_served`, `prompt_tokens`, `completion_tokens`, `estimated_cost_usd`, `latency_ms`
- `wall_queue_ms`, `wall_generate_ms`, `wall_verify_ms` (worktree apply/build/full-suite/checker),
  `attempt_start_ts`, `attempt_end_ts`
- `diff_hash` (+ normalized AST hash / files+lines changed)
- `compile_ok`, `suite_total`, `suite_passed`, `suite_failed_by_invariant`,
  `regression_gate_pass`, `accepted`, `rejection_reason` enum
  (`compile_error|suite_fail|regression|duplicate|timeout|other`)
- `is_duplicate_of`, `final_heldout_pass` for accepted patches
- Per generation: attempts launched/completed, accepts, merges, active classes, remaining
  failures, budget/Nexus errors.

### 2. Plots & cheap robustness
- **Primary:** accepted fixes vs wall-clock (step plot, 3 concurrency points); cumulative
  accepted fixes vs cumulative attempts (log-x) with per-class thin lines; time-to-first-accept.
- **Secondary:** store quality (train survival %, held-out %, regression-set survival) vs
  concurrency; per-class survival small multiples/heatmap.
- **Diagnostics:** attempts/sec + verify-time share vs concurrency; unique-diff/duplicate rate;
  rejection-reason stacked bars; served-model mix; tokens/cost per accepted fix; histogram of
  candidate suite-pass counts (shows partial progress when binary accept = 0).
- **Error bars:** cluster bootstrap by failure class (and over candidates within run); label as
  *within-run variability*, not run-to-run. Report exact counts. If any repeats possible, spend
  them at the bend point; otherwise state single-run caveat prominently.

### 3. Flat-curve diagnostic tree
- **Verification/throughput bottleneck:** attempts/sec doesn't scale, queue time grows,
  `wall_verify_ms` dominates, builds serialized. Message: "verify-bound, not inference-bound."
- **Diversity collapse:** high duplicate/near-duplicate rate, same rejection reason/failing
  invariant. Tell: diff hash collisions, AST similarity. Fix: temperature/context variation,
  dedup.
- **Capability ceiling / exhaustion:** high unique rate, partial suite improvement but no
  full-suite/regression pass; remaining classes zero accepts at all points; easy classes fixed at
  concurrency 1. Message: hard classes need different context or multi-bug changes.
- **Gate/selector bottleneck:** candidates pass target seed but rejected by full suite/regression;
  or accepted fixes fail held-out. Tell: rejection breakdown, held-out delta.
- **Routing confound:** model mix or tokens/attempt shifts across concurrency points (load,
  budget exhaustion). Tell: routing table.
- **Coordination/startup:** fixed wall clock eaten by startup/build coordination; fewer full
  generations completed at high concurrency. Tell: utilization, generations completed.

### 4. Sampling strategy
- Positive temperature, frozen across concurrency points; sweep ~0.2/0.6/1.0 on a few classes
  if feasible (code evidence 0.6–1.6; our patches shorter, likely lower).
- Vary context across candidates in same generation (trace-prefix emphasis, prior-fix hints,
  prompt variants) to reduce duplicates; log duplicates regardless.
- Log both `concurrency` and effective `K_completed_per_class_generation`. Larger K helps when
  single-candidate p low but nonzero; if p high, smaller K + more generations may win. Don't
  tune K per concurrency point in headline run.
- Guardrail token budget per attempt/run; record budget/Nexus exhaustion events as first-class.

### 5. Honest claim phrasing under `auto`
- Manipulated variable is **concurrency of repair attempts at fixed wall clock under `auto`
  routing**, not model strength or clean FLOPs. Say: "With Nexus `auto` routing, raising heal
  concurrency 1→25 (fixed wall clock, one pre-registered run per point) changed accepted fixes
  X→Y and held-out survival A%→B%."
- Add: "Served models varied per attempt (routing table); cannot attribute curve to one model.
  Token spend and model mix reported per point." If mix stable, show counts; if not, flag confound.
- Separate **coverage** (at least one accepted per class) from **store quality** (merged store
  survives train/held-out). Concurrency may raise attempts without improving merged quality if
  gate/merge order dominates.
- No scaling-law claim from 3 points; call descriptive. No "more compute always improves";
  report flatness + explaining diagnostic.

## What does not apply and why
- **Majority vote/self-consistency selector:** exact programmatic verifier; majority picks
  common wrong patches and can't handle semantically equivalent diffs (Wang 2022; Brown §4.1).
- **Learned PRM/ORM debate as core lever:** no learned verifier; execution + regression gate is
  selector. Useful for framing/tie-break ideas only (Venktesh 2025; Ma 2025).
- **Reward hacking of learned verifier:** not applicable on train suite; analogous risk is
  **suite overfitting / held-out gap** — check held-out survival.
- **pass^k headline metric:** one run per point cannot estimate run-to-run reliability; pass^k
  measures all-k success, opposite of coverage-oriented repair. Use only to explain need for
  repeats.
- **FLOPs-matched model-size comparisons:** can't pin/control model under `auto`; only log
  served model/tokens/cost. Don't overclaim compute-optimality.
- **Tree search/MCTS/long-CoT internal TTC:** out of scope for 5-day build; related work/future.

## Open questions
1. What share of wall-clock at 25× is verification (build + full suite) vs generation? Can we
   early-reject compile failures or parallelize worktrees without violating contract?
2. What is per-class single-candidate acceptance p? If >10× spread, adaptive K is follow-up.
3. Does `auto` route different prompt shapes (protocol vs one-line fix) to different models? If
   so, concurrency may correlate with routing mix; quantify from per-attempt model log.
4. What is duplicate-diff rate at high concurrency? Which cheap diversity lever reduces it?
5. Does regression gate reject partial fixes passing target seed? If yes, conjunction gate is
   bottleneck, not generation.
6. How well does train-suite acceptance predict held-out survival? Large gap = suite overfit.
7. Would 2–3 repeats at one concurrency point show variance comparable to 1→5→25 differences?
