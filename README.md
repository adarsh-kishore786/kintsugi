# Kintsugi

A replicated key-value store evolved by agents against a deterministic fault simulator.

The simulator kills nodes, partitions the network, and delays, reorders and drops messages. Every failure is a replayable trace. Agents propose patches, each patch is scored by how many fault schedules it survives, and the survivors seed the next generation.

## Layout

```
cmd/kintsugi/          CLI: sim, replay, serve
internal/model/        schedule, trace and verdict types
internal/store/        the replicated store under test
internal/sim/          deterministic event loop and network model
internal/check/        invariant checks
internal/suite/        schedule loading
internal/runner/       run a suite
internal/score/        fitness and regression gate
internal/agent/        fixer interface (stub)
internal/nexus/        Fireworks/Nexus client
internal/dashboard/    read-only stats API and SSE stream
suites/train/          schedules used for repair
suites/heldout/        schedules never used for repair
web/                   TypeScript dashboard
```

Planning documents are intentionally gitignored; only this README is tracked.

## Run

```sh
go run ./cmd/kintsugi sim -suite suites/train
go run ./cmd/kintsugi replay -schedule suites/train/seed-001.json
go run ./cmd/kintsugi serve -addr :8080
```

Dashboard:

```sh
cd web
npm install
npm run dev
```

The Go server serves `web/dist` when it exists, otherwise `web/`. The Vite dev server proxies `/api` to `localhost:8080`.

## Nexus

The repair loop calls an OpenAI-compatible endpoint, defaulting to Fireworks with model `auto`:

```sh
export FIREWORKS_API_KEY=...
export NEXUS_BASE_URL=https://api.fireworks.ai/inference/v1
export NEXUS_MODEL=auto
```

Each patch attempt is a separate call, and the response's serving model is recorded.

## Determinism rules

These are not optional. A non-deterministic simulator makes replay a lie.

- The store is a pure `step(state, event) -> (state, effects)`.
- Virtual time in integer ticks; no wall clock.
- One explicit seeded RNG; no global randomness.
- No goroutines or channels in the protocol logic.
- No map iteration order in protocol decisions.
- One event queue with a stable tie-breaker (sequence number).

## Status

Starter code. The simulator, store, checker and CLI run end to end. The repair loop, worktree runner and Nexus integration are stubs to fill in next.

The sample suite deliberately fails: `seed-001` and `seed-002` lose an acknowledged write because the store acknowledges before a quorum has the value.
