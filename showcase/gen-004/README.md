# Kintsugi showcase — logs through generation 4

Deterministic snapshot of the harness runs that produced `kintsugi/gen-001` through `kintsugi/gen-004`.
All files are ordered and canonicalized. `runs/` holds verbatim copies of each run; `logs/` holds normalized, combined data.

## Branch chain

| Gen | Branch | Commit | Full commit | Train at accept | Held-out | Diff hash | Store snapshot |
|---:|---|---|---|---:|---:|---|---|
| 1 | `kintsugi/gen-001` | `1a94b21` | `1a94b21c237600e458710e2a88843fc128b1bc59` | 27/67 | 10/30 | `6c200b30c3a042ff` | `stores/gen-001/` |
| 2 | `kintsugi/gen-002` | `00bdcbd` | `00bdcbd29f7981e07b47f616fe83561cda98d59c` | 46/72 | 18/30 | `4f483e24d5f7e22c` | `stores/gen-002/` |
| 3 | `kintsugi/gen-003` | `c23d0a9` | `c23d0a91093ffa6a0b4fdebf938385797fa8765d` | 73/74 | 30/30 | `42d5c96308030737` | `stores/gen-003/` |
| 4 | `kintsugi/gen-004` | `759da4d` | `759da4d5d19f38e8871b3f9d4aeb4f0b50b8ee68` | 75/75 | 30/30 | `0a1e72c1f119e032` | `stores/gen-004/` |

## Runs

| Run | Artifacts | Cycles | Attempt rows | Attack model calls | Heal model calls | Tool rows | Cost USD | Branches produced |
|---|---|---:|---:|---:|---:|---:|---:|---|
| run-1 | `runs/run-1-gen001-002/` | 4 | 248 | 104 | 80 | 64 | 2.3414 | gen-001, gen-002; superseded gen-003 attempt (1c9801a) |
| run-2 | `runs/run-2-gen003/` | 4 | 274 | 190 | 33 | 51 | 1.3288 | gen-003 (c23d0a9); superseded gen-004 (710361f) and gen-005 cleanup |
| run-3 | `runs/run-3-gen004/` | 4 | 212 | 190 | 10 | 12 | 1.0694 | gen-004 (759da4d); cycles 2-4 green |

## Combined cycle timeline

`globalCycle` is the normalized cycle number used by `logs/cycles.jsonl`, `logs/attempts.jsonl`, and `report/`. `inFinalChain` marks rows that belong to the final gen-001..gen-004 chain (superseded rows stay in the logs and in `runs/`).

| Global | Run | Run cycle | Branch | Base | Before | Total | Failures | Attacks admitted | Heal | After | Held-out | Patch attempts | Tool calls | Commit | In final chain |
|---:|---|---:|---|---|---:|---:|---:|---:|---|---:|---:|---:|---:|---|---|
| 1 | run-1 | 1 | `kintsugi/gen-001` | `main` | 0 | 67 | 67 | 4 | accepted | 27 | 10/30 | 7 | 16 | `1a94b21` | yes |
| 2 | run-1 | 2 | `kintsugi/gen-002` | `kintsugi/gen-001` | 27 | 72 | 45 | 5 | accepted | 46 | 18/30 | 2 | 16 | `00bdcbd` | yes |
| 3 | run-1 | 3 | `kintsugi/gen-003` | `kintsugi/gen-002` | 46 | 72 | 26 | 0 | error | 46 | 18/30 | 0 | 0 | `` | no (superseded) |
| 4 | run-1 | 4 | `kintsugi/gen-003` | `kintsugi/gen-002` | 46 | 72 | 26 | 0 | accepted | 53 | 20/30 | 1 | 16 | `1c9801a` | no (superseded) |
| 5 | run-2 | 1 | `kintsugi/gen-003` | `kintsugi/gen-002` | 72 | 73 | 1 | 1 | error | 72 | 30/30 | 0 | 0 | `` | yes |
| 6 | run-2 | 2 | `kintsugi/gen-003` | `kintsugi/gen-002` | 72 | 74 | 2 | 1 | accepted | 73 | 30/30 | 1 | 18 | `c23d0a9` | yes |
| 7 | run-2 | 3 | `kintsugi/gen-004` | `kintsugi/gen-003` | 73 | 74 | 1 | 0 | accepted | 74 | 30/30 | 3 | 19 | `710361f` | no (superseded) |
| 8 | run-2 | 4 | `kintsugi/gen-005` | `kintsugi/gen-004` | 74 | 74 | 0 | 0 | none | 74 | 30/30 | 0 | 0 | `` | no (superseded) |
| 9 | run-3 | 1 | `kintsugi/gen-004` | `kintsugi/gen-003` | 73 | 75 | 2 | 1 | accepted | 75 | 30/30 | 1 | 12 | `759da4d` | yes |
| 10 | run-3 | 2 | `kintsugi/gen-005` | `kintsugi/gen-004` | 75 | 75 | 0 | 0 | none | 75 | 30/30 | 0 | 0 | `` | yes |
| 11 | run-3 | 3 | `kintsugi/gen-005` | `kintsugi/gen-004` | 75 | 75 | 0 | 0 | none | 75 | 30/30 | 0 | 0 | `` | yes |
| 12 | run-3 | 4 | `kintsugi/gen-005` | `759da4d5d19f38e8871b3f9d4aeb4f0b50b8ee68` | 75 | 75 | 0 | 0 | none | 75 | 30/30 | 0 | 0 | `` | yes |

## Attack summary

| Run | Proposal rounds | Admitted | No violation | Undiscriminating | Invalid | Error | Unique cells |
|---|---:|---:|---:|---:|---:|---:|---:|
| run-1 | 27 | 9 | 9 | 3 | 6 | 0 | 0 |
| run-2 | 25 | 2 | 14 | 0 | 2 | 7 | 15 |
| run-3 | 29 | 1 | 19 | 0 | 9 | 0 | 15 |

## Heal summary

| Run | Model calls | Accepted patches | Rejections |
|---|---:|---:|---|
| run-1 | 80 | 3 | compile_error=2, no_improvement=1, patch_apply=1, patch_parse=1, quality_gate=1, regression=5, tool/other=66 |
| run-2 | 33 | 2 | no_improvement=2, tool/other=29 |
| run-3 | 10 | 1 | tool/other=9 |

## Suite and artifacts

- Train suite: 75 schedules (63 seeds, 12 admitted attack schedules)
- Manifest entries: 12
- Near-miss pool: 19 schedules
- Proposal envelopes: 1
- Attempt rows: 734 (attack=484, heal=123, tool=127)
- Combined cycle rows: 12
- Store snapshots: `stores/gen-001` .. `stores/gen-004` (exported from the branch trees; hashes in `stores/INDEX.json`)
- Raw run directories: `runs/run-1-gen001-002`, `runs/run-2-gen003`, `runs/run-3-gen004`
- Generated views: `report/report.json`, `report/report.html` (combined timeline), `metrics/metrics.json` (run-3)

## Normalization rules

- `logs/cycles.jsonl`: one row per cycle across all runs in chronological order; adds `run`, `runCycle`, `globalCycle`, `inFinalChain`; keys sorted.
- `logs/attempts.jsonl`: all rows from all runs; adds `run`, `runCycle`, `globalCycle`, `inFinalChain`; `cycle` remapped to `globalCycle`; repo-absolute paths scrubbed; keys sorted; original row order preserved per run.
- `logs/archive.json`: all archive entries with `run` added; `snapshotDir` rewritten to a showcase-relative path.
- `logs/manifest.jsonl`, `logs/cells.jsonl`, `logs/fingerprint.json`, `logs/suites_index.json`: canonical JSON/JSONL, sorted keys/rows.
- `report/*` and `metrics/*`: generated by the real harness commands, then `generatedAt` pinned to the last cycle timestamp and repo-absolute paths scrubbed.
- `runs/**`: verbatim copies of the three run artifact sets, including superseded branches and their archive snapshots.
- `SHA256SUMS`: hashes of every file in this directory except itself.

## Superseded history

- Run-1 cycle 4 created an early `kintsugi/gen-003` (`1c9801a`) later replaced by `c23d0a9`; its rows are marked `inFinalChain=false`.
- Run-2 cycles 3-4 created an early `kintsugi/gen-004` (`710361f`) and cleaned `gen-005`; run-3 recreated `gen-004` as `759da4d` from `gen-003`.
- Run-1 cycles 1-2 (gen-001, gen-002), run-2 cycles 1-2 (gen-003 attempt + accept), and run-3 cycles 1-4 form the final chain.

## Reproduce

```sh
cd showcase/gen-004
sha256sum -c SHA256SUMS
# combined growth curve and routing table (writes into a copy of the combined logs)
cp -r logs /tmp/kintsugi-report && go run ../.. report -results /tmp/kintsugi-report
# final-run metrics (needs suites/train and the final store snapshot)
go run ../.. metrics -results runs/run-3-gen004/results -suite suites/train -eval=false -out /tmp/metrics.json
```

`report/` and `metrics/` committed here were produced from the same data; regenerating adds the current timestamp and local paths.
