# `kintsugi` CLI spec (draft v0)

Status: draft for team review — not frozen. Once frozen, changes to
commands or output schemas are contract changes and follow the same
rule as `contract.md`: decided once, then never quietly.

One Go binary, one module. It contains the whole testbed (frozen side)
and the loop (product side). LLM calls happen **only** inside
`loop`/patch dispatch — no command in the frozen side ever touches
Nexus.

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
     (validator rejection, replay mismatch, regression-gate trip)
   - `2` — tool error (bad usage, IO, schema the tool itself cannot
     read)
3. **Every command takes `--json`** for machine output (stable struct
   field order); default output is human-readable.
4. **Write surfaces are the wall, enforced per command** (table
   below). No command edits a file outside its surface;
   `suites/train/` is writable **only** by `admit`;
   `suites/heldout/` is read-only for every command; `store/` is
   writable **only** by `loop`'s merge step.
5. **Immutability:** traces and suite files are create-only (O_EXCL);
   overwriting an existing path is a `2`, never a silent replace.

## Command map

| Command | Pipeline role | May write | Frozen side? |
| --- | --- | --- | --- |
| `generate` | seed → schedule | `suites/train/`, `suites/heldout/` (seeding only) | yes |
| `run` | schedule → trace + verdict | `runs/…` | yes |
| `check` | trace → verdict (re-check an existing trace) | nothing (or verdict file) | yes |
| `replay` | determinism health check | nothing | yes |
| `validate` | proposal → decision (dry-run door) | nothing | yes |
| `admit` | proposal → suite (the door) | `suites/train/` + manifest | yes |
| `bounds` | emit the limits | nothing | yes |
| `feedback` | per-schedule feedback records (R7) | nothing | yes |
| `patch` | diff → scored candidate | worktree, results store | loop side |
| `loop` | generations: the product | results store, `store/` (merge), proposals queue | loop side |
| `serve` | dashboard endpoint (read-only) | nothing | loop side |
| `version` | code hash, contract/bounds versions | nothing | — |

## Frozen-side commands

### `kintsugi generate --seed S --count N --profile P --out suites/train|suites/heldout`

Seeded generator, profiles: `crash-only`, `partition-heavy`,
`delay-reorder`, `mixed`. Same seed → byte-identical schedules.
Writes content-hash ids. Team-facing; used once to seed each suite.
Refuses to add to an existing suite unless `--seed-suite` is passed
explicitly (guarded, logged).

### `kintsugi run --schedule <file|id> [--store <dir>] [--json]`

Schedule → simulator → `trace.jsonl` → checker → verdict. Emits the
verdict object from `contract.md` §4. Trace written create-only. Exits
`0` whether the store passes or fails; `--fail-on-violation` flips it
for CI use.

### `kintsugi check --trace <file>`

Re-run the checker over an existing trace (no simulation). Same
verdict, byte-identical decision. Exists for the demo, for auditing,
and so the fingerprint pass can be recomputed without re-simulating.

### `kintsugi replay --schedule <file> --times 100`

The determinism health check from `lessons.md`: same schedule + same
code → byte-identical trace, N times in-process. Any mismatch exits
`1` and, per `goal.md` guardrail 6, everything downstream stops until
it is fixed. Also verifies a stored trace matches a fresh run
(`--against <file>`).

### `kintsugi validate --proposal <file|dir|stdin> [--json]`

The dry-run door. Full validation pipeline (schema → bounds → ops →
physics legality → R3 non-degeneracy → dedup), quota check only if
`--generation` is given. Emits the decision record with sorted
machine-readable reason codes. Never writes. This is what the harness
pre-checks with so it does not waste proposals.

### `kintsugi admit --proposals <dir> --generation N`

The door. Batch-only by design: validate all → sort by content hash →
dedup vs train + held-out + batch → apply per-generation quota and
suite ceiling → append survivors as `suites/train/<hash>.json` (pure
`contract.md` §2, no provenance inside) + one manifest line each
(`hash, generation, provenance`). Re-running with the same proposals
is idempotent (`duplicate`s). Suite-at-generation-N is a pure function
of the proposal set. Exit `1` only if nothing was admitted and at
least one proposal was rejected outright.

### `kintsugi bounds [--json]`

Emits the single-source limits (counts, tick max, lengths, fault-kind
set, `MinCleanWindowTicks`, quota, ceiling) plus a version number. The
harness embeds this in prompts; drift is impossible because there is
only one definition.

### `kintsugi feedback --generation N [--schedule <id>] [--json]`

R7: per-schedule feedback records — verdict, invariant + trace line on
failure, wall time (telemetry), fingerprint atoms, `new_atoms`
(capped), atom count. Read-only query over runs + manifest. The attack
loop's only steering signal.

## Loop-side commands

### `kintsugi patch --diff <file> [--suite train]`

One candidate, end to end: fresh worktree → apply diff (path
allowlist: `store/` only; stub-rejection check) → build → full suite →
regression gate → results record (schedules survived, regressions,
per-verdict breakdown). Never merges; selection is not this command's
job.

### `kintsugi loop [--heal-concurrency N] [--budget …] [--admission frozen|bank|live] [--attack-rate …]`

The orchestrator from `cmd/kintsugi/main.go`, made real: run suite →
cluster failures by (invariant, prefix shape) → dispatch heal agents →
`patch` each candidate → select best → merge into `store/` (the only
writer) → consume proposals → `admit` → next generation.
`--admission` exists so the scaling runs can pin the suite (`frozen`)
or consume a pre-harvested bank deterministically, while demo runs use
`live`.

### `kintsugi serve [--port …]`

Read-only HTTP: results JSON + SSE counters for the dashboard. Never
writes anything, anywhere.

### `kintsugi version`

Store code hash, contract version, bounds version, suite manifest
head. What "seed + code hash" pinning actually refers to.

## Open items (decide before coding, do not silently pick)

1. **`runs/` path keying.** `contract.md` §3 says
   `runs/<seed>/trace.jsonl`, but that predates the loop: the same
   schedule against an evolved store produces a *different* trace, and
   create-only writes would collide. Proposed: key by
   `(schedule-id, store code hash)` — but that is a deviation from a
   frozen doc, so it needs an explicit team decision, not a quiet fix.
2. **Fault-state legality in `validate`** — crash-only-when-up,
   restart-only-when-down, heal-only-when-partitioned: in, or does the
   simulator treat violations as no-ops?
3. **Quota semantics** — is the per-generation quota consumed by
   *submitted* proposals or *admitted* ones (affects how the harness
   batches).
4. **Fingerprint alphabet versioning** — `bounds --json` should carry
   its version so a mid-run change is at least detectable, even if
   forbidden.
