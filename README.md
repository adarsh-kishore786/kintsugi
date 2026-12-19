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
- **Entry point:** root `main.go` starts the agent-loop infrastructure:
  `go run . --agents N --loops M` (aliases for `--attack-fanout` /
  `--cycles`, plus the existing harness flags and subcommands). The
  agent-facing `kintsugi` tool binary is built from `cmd/kintsugi`.
- **Tool CLI (`cmd/kintsugi`, `tools/`):** real backends wired through
  `tools/cli/adapters`:
  - `attack generate`, `attack validate` (generator + bounds validator;
    `--seed` is required, `--generation` enforces the manifest quota,
    and batch validation deduplicates within the dry-run batch)
  - `verify run`, `verify check`, `verify replay` (trace/verdict/determinism)
- **Agent infra (`agents/infra`):** v3 implemented per `agents/DESIGN.md` —
  Google ADK Go v2 `LlmAgent`s + workflow graph, `nexusModel` adapter
  over Fireworks Nexus (`auto`), admission/evaluation seam in
  `agents/infra/tools`, mandatory fingerprint/novelty feedback, temp-copy
  cascade, branch chain, telemetry (`attempts.jsonl`, `cycles.jsonl`),
  `report`/`serve`/`reset`/`scale`/`suite`. Train suite holds seeds plus
  admitted attacks; two cycles have been recorded (`gen-001`, `gen-002`).
- **Dashboard:** `go run . serve` — embedded live harness dashboard on
  `:8787` (`/`, `/api/state`), fed by `agents/results/`. `web/` is a
  standalone minimal Vite/TypeScript page (not wired to the harness).

## Layout

```
store/          the store under test (stub on main; gen branches carry protocol) — ONLY dir agents may edit
agents/infra/   agent-loop infra: ADK Go v2 harness, Nexus adapter, admission/eval tools, fingerprint, quality, eval
agents/         suite, results, workspaces, DESIGN.md
sim/            deterministic simulator, contracts, invariants
tools/          agent tool backends: verify (checker), attack (generator/validator), cli
cmd/kintsugi/   agent-facing kintsugi CLI binary
web/            minimal TypeScript stats dashboard (standalone; never writes)
demo/           human demo runbook, testbed, and 8 visualization pages (agents ignore)
research/       human-only: anchor, design docs, study questions, digests (agents ignore)
```

`make build` produces the agent-facing `./kintsugi` CLI (from
`cmd/kintsugi`) and the launcher `bin/kintsugi-agents` (from root
`main.go`); `bin/` also holds demo binaries (`kintsugi-testbed`).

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
make build                                      # build ./kintsugi tool + bin/kintsugi-agents launcher
make test                                       # all Go tests
make demo                                       # dashboards + testbed verify + 2 live cycles + report

go run . --agents 3 --loops 2                   # start the agent-loop infra (needs Nexus key)
go run . metrics                                # agent evaluation snapshot (results/metrics.json)
go run . report                                 # report.json + report.html
go run . serve                                  # live harness dashboard :8787
go run . reset                                  # clean runtime demo state
go run . suite                                  # generate anchor train + sealed heldout suites
go run . scale -fanouts 1,5,25 -wall 10m        # scaling experiment arms
go run ./agents/infra/eval -schedules suites/train   # evaluate schedules directly

./kintsugi verify run --schedule suites/train/seed-001.json
./kintsugi verify check --schedule <file> --trace <file>
./kintsugi verify replay --schedule <file> --times 100
./kintsugi attack generate --seed 5 --count 1 --profile mixed --out suites/train
./kintsugi attack validate --proposal <file|dir|stdin>
# or without building: go run ./cmd/kintsugi verify run ...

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
