# Kintsugi

A replicated key-value store evolved by agents against a deterministic
fault simulator. The product is the repair loop, not the database.

## Status

Ground-up rebuild in progress. Current state: **store v0**, the
synchronous baseline.

## Layout

```
store/          the store under test — the ONLY directory agents may edit
cmd/kintsugi/   smoke test / CLI entry point
web/            TypeScript dashboard (shares only a results schema with the core)
```

Build order: store (protocol, no simulator) -> model (frozen trace and
schedule schema) -> simulator (virtual time, event queue, faults) ->
checker (invariants) -> repair loop (runner, orchestrator, scorer,
Nexus).

## The frozen API

Cluster-level client API, signatures never change — only implementations:

```go
Put(key, value string) bool   // acknowledged?
Get(key string) (string, bool)
Delete(key string) bool       // acknowledged?
```

Node helpers are internal. "Which node answers a Get" is an
implementation decision, not part of the API.

## Ownership (the wall)

- The store owns every **decision** (ack policy, replication, read
  routing, recovery). The simulator owns every **physical fact**
  (delivery, faults, timing).
- The simulator, checker and schedules are frozen to agents and frozen
  to the team once suites are generated.
- After bugs are planted in `store/`, no human edits `store/` again —
  only the repair loop does, via accepted patches.

## Run

```sh
make test   # unit tests
make run    # smoke test
```
