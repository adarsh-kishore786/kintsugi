# Kintsugi

A replicated key-value store evolved by agents against a deterministic
fault simulator. The product is the repair loop, not the database.

**For agents:** read `AGENTS.md` first. `research/` is human reading only.

**For humans:** start with `research/goal.md` (the anchor — what we are
building and why), then `sim/contract.md`, `store/contract.md`,
`sim/invariants.md` (frozen interfaces, neutral protocol vocabulary),
`agents/DESIGN.md` (harness design), `research/loop.md` +
`research/spec-cli.md` (admission door and CLI spec),
`research/kintsugi.md` (design/plan), `research/lessons.md` (design
knowledge), `research/questions.md` (open study questions).

## Status (Dec 19 2026)

- **Store:** `main` is still the honest stub floor (`Put`/`Get`/`Delete`
  refuse; frozen client API). The protocol evolves only through accepted
  harness patches on the evolution branches: `kintsugi/gen-001` (passes
  6/6 train) and `kintsugi/gen-002` (passes 9/9 train). `main` stays at
  the stub floor by design.
- **Simulator (`sim/`):** complete deterministic discrete-event
  simulator — seeded RNG, virtual ticks, crash / restart / partition /
  heal / delay / drop / duplicate / reorder physics, message delivery,
  deterministic per-link latency + jitter, `MaxProcessedEvents` (10,000)
  bound. Restart is delivered to the store as a `RestartEvent` (the
  recovery hook for `recover` effects); crash is intentionally not
  delivered to the store. Drops for crashed/partitioned links are emitted
  when delivery is attempted, not at fault time.
- **Checker (`tools/verify`):** implemented. `Check` enforces all five
  safety invariants plus the liveness floor over fault-free windows,
  including schedule fault boundaries that emit no trace entry
  (`duplicate`, `reorder`, no-op `drop`/`delay`) and same-tick fault/op
  ordering; `Run`, `Replay`, `ParseTrace`, `LoadTrace` are wired.
  `store/tests/invariants_test.go` remains as illustrative checker
  examples, not the production checker.
- **CLI (`tools/` + `main.go`):** real backends wired through
  `tools/cli/adapters`:
  - `attack generate`, `attack validate` (generator + bounds validator;
    `--seed` is required, `--generation` enforces the manifest quota,
    and batch validation deduplicates within the dry-run batch)
  - `verify run`, `verify check`, `verify replay` (trace/verdict/determinism)
  - `orchestrate admit`, `feedback`, `patch`, `loop`, `serve` (admission
    door + manifest, feedback records, scored patch evaluation,
    LLM-backed heal/attack dispatch in the live generation loop,
    candidate-diff dedup across generations, configurable
    `--attack-fanout`, read-only dashboard API)
- **Harness (`agents/`):** v3 implemented per `agents/DESIGN.md` —
  Google ADK Go v2 `LlmAgent`s + workflow graph, `nexusModel` adapter
  over Fireworks Nexus (`auto`), real verifier/validator via
  `agents/tools`, temp-copy cascade, branch chain, telemetry
  (`attempts.jsonl`, `cycles.jsonl`), `report`/`serve`/`reset`. Train
  suite now holds `seed-001..003` plus admitted `attack-001..006`; two
  cycles have been recorded (`gen-001`, `gen-002`).
  - **Remaining placeholder:** `agents/tools.Placeholder.Admit` still
    writes directly into `agents/suite/train/` and does not yet call the
    now-implemented `orchestrate.Admit` (no manifest/hash door). This is
    the one remaining stub in the harness.
- **Dashboards:** two read-only views:
  - `go run ./agents serve` — embedded live harness dashboard on `:8787`
    (`/`, `/api/state`), fed by `agents/results/`.
  - `go run . orchestrate serve` — read-only API on `:8080`
    (`/api/stats`, `/api/results`, `/api/events` SSE). `web/` is a minimal
    Vite/TypeScript page polling those endpoints (dev proxy in
    `web/vite.config.ts`); it is not yet embedded/served by the Go
    server.

## Layout

```
store/          the store under test (stub on main; gen branches carry protocol) — ONLY dir agents may edit
agents/         ADK Go v2 attack/heal harness, Nexus adapter, tools seam, eval, train suite, logs, embedded dashboard
sim/            deterministic simulator, contracts, invariants
tools/          CLI + backends: verify (checker), attack (generator/validator), orchestrate (admit/feedback/patch/loop/serve), cli
web/            minimal TypeScript stats dashboard (polls orchestrate serve /api; never writes)
demo/           human demo runbook, testbed, and 8 visualization pages (agents ignore)
research/       human-only: anchor, design docs, study questions, digests (agents ignore)
```

`make build` produces the `./kintsugi` CLI; `bin/` holds demo binaries
(`kintsugi-agents`, `kintsugi-testbed`).

## The frozen API

Cluster-level client API, signatures never change — only implementations:

```go
Put(key, value string) bool   // acknowledged?
Get(key string) (string, bool)
Delete(key string) bool       // acknowledged?
```

## Ownership (the wall)

- The store owns every **decision** (ack policy, replication, read
  routing, recovery). The simulator owns every **physical fact**
  (delivery, faults, timing).
- The simulator, checker and suites are frozen to agents; attack agents
  propose schedules only through the validated admission door.
- Infra: simulator, checker, suites + admission door, store API surface.
  Harness: attack/heal loops, orchestrator, patch evaluation, Nexus,
  results log, dashboard.
- After the stub floor, no human edits `store/` — only the repair loop
  does, via accepted patches.

## Run

```sh
make build                                      # build ./kintsugi CLI
make test                                       # all Go tests
make demo                                       # dashboards + testbed verify + 2 live cycles + report

go run . verify run --schedule agents/suite/train/seed-001.json
go run . verify check --schedule <file> --trace <file>
go run . verify replay --schedule <file> --times 100
go run . attack validate --proposal <file|dir|stdin>
go run . orchestrate admit --proposals <dir> --generation N
go run . orchestrate feedback --generation N
go run . orchestrate patch --diff <file> --suite train
go run . orchestrate loop --budget generations=2 --admission live --attack-fanout 3
go run . orchestrate serve --port 8080

go run ./agents -cycles 2                       # ADK attack/heal harness (needs Nexus key)
go run ./agents report                          # report.json + report.html
go run ./agents serve                           # live harness dashboard :8787
go run ./agents reset                           # clean runtime demo state
go run ./agents/eval -schedules agents/suite/train   # evaluate schedules directly

cd web && npm run dev                           # web stats page (proxies /api to :8080)

make viz                                        # visualization gallery hub (:8091)
make viz-village                                # gamified views: 2.5D isometric TH10 village, fortress, kintsugi,
make viz-fortress                               # trace-replay, evolution-tree, war-room,
make viz-kintsugi                               # network, forge (see demo/README.md)
```

`make demo` starts the harness dashboard (`:8787`) and the demo testbed
(`:8090`), runs reset + 2 cycles + report, and leaves the dashboards
running. `make serve`, `make serve-testbed`, `make demo-reset`, and
`make clean` are also available.

See `demo/README.md` for the full demo runbook (testbed demo, live dashboard, presentation).

The agents harness resolves the Nexus key from `FIREWORKS_API_KEY` /
`NEXUS_API_KEY`, falling back to the local OpenCode Nexus provider
config for development.

The CLI `orchestrate loop` dispatch layer uses explicit environment
configuration only: set `NEXUS_BASE_URL` (optional; defaults to
Fireworks) and `FIREWORKS_API_KEY` or `NEXUS_API_KEY` to enable heal /
attack model calls. Without them, the loop stays deterministic and
consumes the on-disk `proposals/` and `proposals/patches/` queues.
