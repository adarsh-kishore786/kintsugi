# Kintsugi run snapshot — 6 attack agents × 6 cycles

Saved from a live harness run on 2026-12-20 (`--agents 6 --loops 6 --spend-cap 20 --plateau 0`).
Attack agents were constrained to the five safety invariants (liveness-floor is system-checked and rejected at proposal, verdict, and admission), with randomized 3-of-5 invariant focus and unique invariant/fault-family cells per cycle.

## Branch chain

| Gen | Branch | Commit | Train at accept | Held-out | Diff hash |
|---:|---|---|---:|---:|---|
| 1 | `kintsugi/gen-001` | `e12d33f` | 8/63 | 3/30 | `39c25025c758d799` |
| 2 | `kintsugi/gen-002` | `6ab40ba` | 52/66 | 22/30 | `bd28712aaea7578b` |
| 3 | `kintsugi/gen-003` | `c6e01e3` | 66/66 | 29/30 | `2ba6020bd218af79` |
| 4 | `kintsugi/gen-004` | `2c4b6c4` | 66/66 (quality-only refactor) | 29/30 | `11744d784cb58346` |

## Cycles

| Cycle | Branch | Before | Total | Failures | Attacks admitted | Heal | After | Held-out | Patch attempts | Tool calls | Model calls | Tokens (p/c) | Cost USD |
|---:|---|---:|---:|---:|---:|---|---:|---:|---:|---:|---:|---|---:|
| 1 | `kintsugi/gen-001` | 0 | 63 | 63 | 0 | accepted | 8 | 3/30 | 3 | 15 | 36 | 202812 / 97072 | 0.171763 |
| 2 | `kintsugi/gen-002` | 8 | 66 | 58 | 3 | accepted | 52 | 22/30 | 1 | 8 | 34 | 250158 / 94730 | 0.224719 |
| 3 | `kintsugi/gen-003` | 52 | 66 | 14 | 0 | accepted | 66 | 29/30 | 3 | 16 | 59 | 621822 / 254900 | 0.449946 |
| 4 | `kintsugi/gen-004` | 66 | 66 | 0 | 0 | accepted (refactor) | 66 | 29/30 | 1 | 6 | 53 | 485048 / 427517 | 0.689105 |

Cycles 5 and 6 in the raw logs were green/no-branch cleanup cycles; the four committed generations above are the final chain.

## Admitted attacks (all safety invariants; liveness-floor blocked)

| Cycle | Attempt | Mode | Invariant | Faults | Seed | File |
|---:|---|---|---|---|---:|---|
| 2 | `attack-g2-1-r0` | hypothesis | `no-lost-acknowledged-write` | none (op interleaving) | 7001 | `b3a9eb86cfd3…json` |
| 2 | `attack-g2-3-r0` | swarm | `history-prefix-agreement` | crash, restart | 202 | `dd683d735204…json` |
| 2 | `attack-g2-4-r0` | hypothesis | `durable-write-survive-restart` | crash, restart | 4242 | `73fd66cac1b5…json` |

## Totals

- 281 model calls · 2,374,401 prompt tokens / 1,306,018 completion tokens · $2.27013
- Final suite: 66/66 train · 29/30 held-out (Δ gap ~3pp)
- Liveness-floor proposals/verdicts rejected: 9 (cycles 1–3); never admitted.

## Contents

- `run.log` — full harness stdout from the run
- `logs/` — `attempts.jsonl`, `cycles.jsonl`, `cells.jsonl`, `fingerprint.json`, `manifest.jsonl`
- `report/` — `report.json`, `report.html`
- `metrics/` — `metrics.json`
- `proposals/` — admitted attack envelopes
- `suites/train/` — admitted attack schedules
- `stores/gen-001..gen-004/` — store snapshots per committed generation
