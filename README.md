# Kintsugi

A replicated key-value store evolved by agents against a deterministic
fault simulator. The product is the repair loop, not the database.

**Start here:** `research/goal.md` (the anchor — what we are building
and why), then `sim/contract.md`, `store/contract.md`,
`sim/invariants.md` (frozen interfaces), `agents/DESIGN.md` (harness
design), `research/loop.md` + `research/spec-cli.md` (admission door
and CLI spec), `research/kintsugi.md` (design/plan), `research/lessons.md`
(design knowledge), `research/questions.md` (open study questions).

## Status (Dec 16 2026)

- **Store:** honest stub floor — frozen client API (`Put`/`Get`/`Delete`),
  no protocol yet; the protocol evolves out of the repair loop.
- **Simulator (`sim/`):** schedule JSON → deterministic trace; physics
  for crash/restart/partition/heal. Message delivery loop and
  delay/drop/reorder/duplicate faults are still pending.
- **Checker:** invariants frozen in `sim/invariants.md` (five safety
  invariants + the liveness floor); the real checker package is pending
  — prototype checks live in `store/tests/invariants_test.go`.
- **Harness (`agents/`):** v0 attack/heal loops — Nexus `auto` heal
  agent with spec-variant prompt + retry round, evaluation cascade
  (apply+build → target seed → full suite → regression gate), merge to
  `store/`, attack agent proposing schedules through a placeholder
  validator, attempts log at `agents/results/attempts.jsonl`.
  Dev-only placeholders (`agents/devcheck`, temp-copy evaluator) stand
  in for the real checker/validator/runner — see `agents/DESIGN.md` §2.
- **CLI (`cmd/kintsugi/`):** orchestrator skeleton; the `kintsugi`
  commands are specced in `research/spec-cli.md`.
- **Dashboard (`web/`):** skeleton (TypeScript).

## Layout

```
store/          the store under test — the ONLY directory agents may edit
agents/         attack/heal harness: prompts, Nexus client, cascade, logs
sim/            deterministic simulator, contracts, invariants
research/       anchor, design docs, study questions, harness digests
cmd/kintsugi/   CLI / orchestrator entry point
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
- Infra (Adarsh + Abhinav): simulator, checker, suites + admission
  door, store API surface. Harness (madhav): attack/heal loops,
  orchestrator, patch evaluation, Nexus, results log, dashboard.
- After the stub floor, no human edits `store/` — only the repair loop
  does, via accepted patches.

## Run

```sh
make test        # all Go tests
go run ./agents  # run the attack/heal harness (needs a Nexus API key)
go run ./agents/eval -schedules agents/suite/train   # evaluate schedules directly
```

The harness resolves the Nexus key from `FIREWORKS_API_KEY` /
`NEXUS_API_KEY`, falling back to the local OpenCode Nexus provider
config for development.
