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

## Status (Dec 17 2026)

- **Store:** honest stub floor — frozen client API (`Put`/`Get`/`Delete`),
  no protocol yet; the protocol evolves out of the repair loop.
- **Simulator (`sim/`):** discrete-event queue, seeded RNG, crash /
  restart / partition / heal physics, **message delivery** (sends are
  scheduled and delivered back as store events; drops emitted on crash or
  partition). Crash/restart recovery events are not yet delivered to the
  store.
- **Checker:** invariants frozen in `sim/invariants.md` (five safety
  invariants + the liveness floor, neutral slugs); the real checker
  package is pending — prototype checks live in
  `store/tests/invariants_test.go`.
- **CLI (`cmd/kintsugi/`):** command skeleton wired; `kintsugi bounds
  --json` works (single source of limits, `bounds-v1` / `fp-v1`); other
  commands return "not implemented" until their backends are injected.
- **Harness (`agents/`):** v0 code (heal/attack round-trip, cascade,
  attempts log) predates the locked v2 design in `agents/DESIGN.md`:
  cycle = suite → attack fan-out → one bounded-turn heal agent → accept
  (zero regressions + strict improvement) → commit to `kintsugi/gen-NNN`
  branch chain. Dev-only placeholders in `agents/devcheck/` and the
  temp-copy evaluator stand in for infra's checker/validator/runner.
- **Dashboard (`web/`):** skeleton (TypeScript).

## Layout

```
store/          the store under test — the ONLY directory agents may edit
agents/         attack/heal harness: loops, Nexus client, cascade, logs, placeholders
sim/            deterministic simulator, contracts, invariants
research/       human-only: anchor, design docs, study questions, digests
cmd/kintsugi/   CLI skeleton + bounds
demo/           demo runbook + simulator testbed demo
web/            TypeScript dashboard (reads results; never writes)
```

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
make test                              # all Go tests
make demo                              # dashboards + testbed verify + 2 live cycles + report
go run ./cmd/kintsugi bounds --json    # limits (bounds-v1, fp-v1)
go run ./agents                        # run the attack/heal harness (needs Nexus key)
go run ./agents/eval -schedules agents/suite/train   # evaluate schedules directly
```

See `demo/README.md` for the full demo runbook (testbed demo, live dashboard, presentation).

The harness resolves the Nexus key from `FIREWORKS_API_KEY` /
`NEXUS_API_KEY`, falling back to the local OpenCode Nexus provider
config for development.
