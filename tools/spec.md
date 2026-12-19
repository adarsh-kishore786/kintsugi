# `kintsugi` CLI spec (draft v1)

The agent-facing tool binary lives in `cmd/kintsugi`. It exposes
deterministic capabilities over explicit inputs (the frozen testbed side).
The agent loop infrastructure — admission, mandatory feedback, patch
evaluation, worktrees/branches, loop control, and dashboard — lives in
`agents/infra` and is started by the root `main.go`
(`go run . --agents N --loops M`). LLM calls happen only inside the agent
infra, never in the `kintsugi` tool.

Frozen means frozen to the agent. No edits allowed.

## Global behavior rules

1. **Determinism is a contract, not a property.** No command's
   *decision or output* depends on wall clock, map iteration order, or
   unseeded randomness. Collections in JSON output are sorted or
   order-preserving by construction. Wall time appears only in
   telemetry fields, never in anything identity-bearing.
2. **Exit codes, uniform meaning:**
   - `0` — command succeeded at its own job (a failing *verdict* is a
     successful *run*; data, not exit status)
   - `1` — the thing under test failed the command's criterion
     (validator rejection, replay mismatch)
   - `2` — tool error (bad usage, IO, schema the tool itself cannot
     read)
3. **Every command takes `--json`** for machine output (stable struct
   field order); default output is human-readable.
4. **Write surfaces are the wall, enforced per command** (table below).
   No command edits a file outside its surface; the tool works blindly
   over explicit paths — it does not create worktrees, branches, commits,
   or merges. Admission into `suites/train/` and accepted merges into
   `store/` are owned by `agents/infra`, not by a tool command.
5. **Immutability:** traces and suite files are create-only (O_EXCL);
   overwriting an existing path is a `2`, never a silent replace.

## Command map

| Command | Pipeline role | May write | Frozen side? |
| --- | --- | --- | --- |
| `attack generate` | seed → schedule | `suites/train/`, `suites/heldout/` (seeding only) | yes |
| `attack validate` | proposal → decision (dry-run door) | nothing | yes |
| `verify run` | schedule → trace + verdict | trace only when `--out` is given | yes |
| `verify check` | trace → verdict (re-check an existing trace) | nothing | yes |
| `verify replay` | determinism health check | nothing | yes |

## Action commands

### `kintsugi attack generate --seed S --count N --profile P --out suites/train|suites/heldout`

Seeded generator, profiles: `crash-only`, `partition-heavy`,
`delay-reorder`, `mixed`. Same seed → byte-identical schedules.
Writes content-hash ids. Team-facing; used once to seed each suite.
Refuses to add to an existing suite unless `--seed-suite` is passed
explicitly (guarded, logged).

### `kintsugi verify run --schedule <file|id> [--out <trace.jsonl>] [--json] [--fail-on-violation]`

Schedule → simulator → trace → checker → verdict. Runs the
compiled-in store. Emits the verdict object from `contract.md` §4.
Trace is written create-only to `--out` when given; otherwise nothing is
written. Exits `0` whether the store passes or fails;
`--fail-on-violation` flips it for CI use.

### `kintsugi verify check --schedule <file> --trace <file> [--json]`

Re-run the checker over an existing trace (no simulation). Requires
the schedule because trace entries carry operation ids, not keys,
clients, or operation kinds. Same verdict, byte-identical decision.
Exists for the demo, for auditing, and so the fingerprint pass can be
recomputed without re-simulating.

### `kintsugi verify replay --schedule <file> --times 100 [--against <file>] [--json]`

Determinism health check: same schedule + same code → byte-identical
trace, N times in-process. Any mismatch exits `1`. Also verifies a stored
trace matches a fresh run (`--against <file>`).

### `kintsugi attack validate --proposal <file|dir|stdin> [--generation N] [--json]`

The dry-run door. Full validation pipeline (schema → limits → ops →
physics legality → R3 non-degeneracy → dedup vs train + held-out +
manifest + earlier entries in the batch), with the per-generation
quota/suite-ceiling check enabled only when `--generation N` is given.
The quota counts already-admitted manifest entries for generation N
(and batch validation advances the counter as proposals would be
admitted). Emits the decision record with sorted machine-readable
reason codes. Never writes. This is what the harness pre-checks with so
it does not waste proposals.

## Infra-owned operations (not tool commands)

These live in `agents/infra` and run automatically as part of the cycle:

- **Admission** — every attack proposal passes validate + dedup/quota +
  content-hash door before entering the suite and manifest. Mandatory,
  not optional.
- **Feedback / novelty** — fingerprint atoms and `new_atoms` are computed
  from suite runs each generation and injected into attack-agent context
  by default.
- **Patch evaluation** — temp-copy cascade: apply (`store/` allowlist) →
  quality gates → build/vet → strict improvement on failing schedules →
  full train suite → zero-regression gate → efficiency caps. Accepted
  patches are committed by infra to the generation branch/worktree.
- **Loop & branch lifecycle** — `go run . --agents N --loops M` drives the
  ADK workflow graph, per-cycle worktrees, branch chain, archive, held-out
  evaluation, and stop rules.
- **Dashboard** — `go run . serve` serves the read-only harness dashboard
  from `agents/results/`.

## Open items (decide before coding, do not silently pick)

1. **Fault-state legality in `validate`** — crash-only-when-up,
   restart-only-when-down, heal-only-when-partitioned: in, or does the
   simulator treat violations as no-ops?
2. **Quota semantics** — is the per-generation quota consumed by
   *submitted* proposals or *admitted* ones (affects how the harness
   batches). The implementation supports both via
   `admission.quota_counts`; the built-in bounds currently use
   `admitted`.
