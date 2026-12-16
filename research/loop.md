# Loop — the admission door and the agent interface

Status: implements the R1–R7 requirements handed from the harness side
(recorded in `goal.md` open items). This file owns the **policies**;
`spec-cli.md` owns the **mechanics** (commands, outputs, exit codes);
`contract.md` owns the **formats** (schedule §2, trace §3, verdict §4).
The frozen evaluation rules live in `invariants.md`.

The two adversarial halves: **heal** fixes `store/` against the suite;
**attack** proposes new schedules to find failures the suite cannot
see. They meet at exactly two surfaces: the proposals queue (in) and
the feedback record (out). Everything else is infra's.

## R1 — the proposal channel (in)

- Attack agents **never write `suites/`**. They emit one file per
  attempt into `proposals/`:
  `proposals/<attempt-id>.json`.
- Schema = `contract.md` §2 schedule **plus provenance fields**:
  - `attempt_id` (required; equals the filename stem)
  - `mode` — `hypothesis` | `novelty` | `mutation`
  - `parent_hash` (present iff mode = mutation: the content hash of
    the schedule it was derived from)
  - `targeted_invariant`, `hypothesis` (free text, optional)
- Provenance is **never seen by heal agents** — they receive the
  symptom only (violated invariant + minimized trace prefix), per the
  attack/heal separation. Provenance is for the record and the attack
  loop's own steering.
- The harness **never touches `suites/`**; the only writer is
  `kintsugi admit`. Proposals in the queue are immutable once written.
- Rejections are machine-readable reason codes (from `validate`) so
  the harness gets one self-repair attempt per proposal before giving
  up. Rejection is expected and budgeted — a low validity rate is
  fine if the survivors are diverse.

## Non-degeneracy floor (R3)

The validator rejects degenerate schedules — legal but useless:

1. **≥ 1 op.**
2. **≥ 1 clean window of length ≥ `MinCleanWindowTicks` containing at
   least one put or delete and a subsequent get of the same key.**

Why the second rule is stricter than "a clean window exists": under
the checker's regime rule 3, a fault-active window is judged
safety-only, and a clean window with no acked write expects misses.
So an all-fault schedule, or a get-only clean window, is a **vacuous
pass** for the stub store — admitting them dilutes the fitness signal.

"Sufficient length" is a suite-design parameter, not a checker rule
(`invariants.md`) — the door is the enforcement point. The window
segmentation is one shared function used by both validator and
checker, so the floor is never enforced against the wrong windows.

## Identity and dedup (R4)

- **Identity = sha256 of the canonical schedule content.** Not the
  filename, not the raw file bytes, not the proposal wrapper.
  Canonicalization: fixed field order, compact encoding, **preserve
  event array order** (same-tick ties are file-order semantic,
  `contract.md` §2), provenance excluded, seed normalized (it is inert
  for an explicit event list — `questions.md` Q7) so seed-shuffling
  cannot mint duplicate identities.
- **Dedup set = all of `suites/train/` + all of `suites/heldout/` +
  earlier items in the same admission batch.** A duplicate yields a
  `duplicate` status and is never appended; re-submission is
  idempotent.
- Held-out dedup is not hygiene — it protects the sealed metric. If a
  train schedule identical to a held-out one were admitted, the store
  would train on held-out content and the final held-out survival
  number would be inflated.

## Growth rules (R6)

- **Per-generation quota** (`MaxAdmissionsPerGeneration`) and a
  **hard suite-size ceiling** (`MaxSuiteSize`) — constants in the
  single bounds source (R2), exposed via `kintsugi bounds`.
- Applied to the batch **after** hash-sort, so suite-at-generation-N
  is a pure function of the proposal set.
- Why: (a) the attack loop must not drown the suite faster than heal
  can respond; (b) full-suite scoring per candidate means cost scales
  as `suite size × fan-out × candidates` — the quota bounds the
  growth rate, the ceiling bounds the total, and R2's per-schedule
  size bounds bound the per-run cost.
- For the pre-registered scaling runs, admission runs in `frozen` or
  `bank` mode (`kintsugi loop --admission`): either no admission
  during the measured window, or a pre-harvested proposal bank
  consumed deterministically per generation, so every concurrency arm
  trains on the same suite. `live` admission is for demo/co-evolution
  runs. Per-arm-divergent suite growth would contaminate the curve.
- Open: whether the quota counts submitted or admitted proposals.

## Write rules (R5)

- **Append-only:** the door only *creates* `suites/train/<hash>.json`
  (O_EXCL, never overwrite). Existing schedules — seeded or
  previously admitted — are never edited or deleted. An admitted
  schedule is as immutable as a seeded one from the moment it is
  written.
- **Held-out is sealed:** no door, no growth, read-only for every
  command and every actor.
- The admitted schedule file is **pure `contract.md` §2** — no
  provenance fields inside; provenance goes in the manifest.
- The **manifest** is append-only: one line per admission
  (`hash, file, generation, provenance`). It is the suite's permanent
  history.
- **Deterministic admission order:** batch admission, sorted by
  content hash. No admission decision depends on wall clock or
  arrival order.
- Admission is **legality-only, never verdict-conditioned.** A
  schedule that makes the store fail is the attack loop's product —
  it is admitted on physics legality and non-degeneracy, and its
  verdict lands in the feedback record. Admission may never require
  the store to pass.

## Read-back policy (R7 — out)

One feedback record per schedule, queryable via `kintsugi feedback`:

- **verdict** — pass/fail, with invariant + trace line on failure
  (already the `contract.md` §4 verdict object).
- **wall time** — telemetry only; excluded from identity and from
  steering.
- **fingerprint** — the set of protocol states the run touched, as a
  presence-set over a small, versioned alphabet of atoms:
  - op-outcome atoms: `(kind, clean|faulted, ack|reject|hit|miss)`
  - the fault-verb subset used by the schedule
  - trace-kind presence atoms (the ~12 `contract.md` §3 entry kinds)
  - cheap correlations, one small state machine each:
    `ack-without-prior-confirm`, `durable-write-during-fault-window`,
    `read-after-restart`, `ballot-during-partition`
- **novelty** = `atoms(run) \ atoms(all prior suite runs)`, against
  one global ledger (split per-invariant only if mode credit gets
  noisy). This is the attack loop's only steering signal.
- The fingerprint is **derived post-hoc from the trace** — one extra
  O(lines) pass, no changes to frozen surfaces (the trace format and
  the author split stay untouched).
- The **alphabet is frozen and versioned** once defined; changing it
  mid-run resets steering (same sin as changing the metric after
  seeing results).
- `new_atoms` is capped (~32) so records and prompts stay bounded;
  the harness compresses it through one analysis call before
  prompting, never pastes it raw.
- Fallback signals, in decreasing order of preference: trace-kind
  presence set alone (still store-aware, still free); a
  schedule-structural footprint computed from the JSON without a run
  (blind to store behavior — pre-run heuristic only, never the
  steering signal).

## Actor summary for schedules

| Actor | Train | Held-out |
| --- | --- | --- |
| Attack agents | propose (`proposals/` only) | never |
| The loop | validate, admit (append-only), run | run only, final scoring |
| Team | seed once at pre-registration | generate once, seal |
