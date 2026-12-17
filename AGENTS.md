# AGENTS.md — Kintsugi

Kintsugi evolves a replicated key-value store under adversarial schedules
inside a deterministic fault simulator. Read the contracts before editing
code; they are the frozen interfaces.

## Ignore `research/` and `demo/`

`research/` and `demo/` are for human reading only. **Do not read, edit,
or rely on anything under `research/` or `demo/`** (anchor docs, study
questions, presentations, demo runbook, testbed demo frontend).
Agent-facing truth lives in code and in:

- `sim/contract.md` — schedule JSON, trace JSONL, verdict
- `store/contract.md` — client API + store effect vocabulary
- `sim/invariants.md` — the five safety invariants + liveness floor
- `agents/DESIGN.md` — harness design (attack/heal loops, branches, tools)

## Layout

```
store/      the store under test — the ONLY directory repair agents may edit
sim/        deterministic simulator (physics, queue, delivery, traces)
tools/          CLI skeleton + command backends (attack, verify, orchestrate)
agents/     attack/heal harness: loops, Nexus client, cascade, logs, placeholders
demo/       human/demo only: presentation, plan, report, runbook, testbed demo, pptx
web/        TypeScript dashboard
```

## The wall

- **Store owns every decision; simulator owns every physical fact.**
  Protocol logic (when to ack, who to send to, read routing, recovery)
  belongs in `store/`; delivery, faults and timing belong in `sim/`.
- Repair agents edit `store/` only. Never edit `sim/`, contracts,
  invariants, or suites from a repair agent.
- `store/` started as an honest stub floor. After the loop starts, no
  human edits `store/` — only accepted harness patches do.
- Harness code lives in `agents/` (gitignored runtime dirs:
  `agents/results/`, `agents/suite/nearmiss/`, `agents/workspaces/`).

## Determinism (non-negotiable in `sim/` and `store/`)

- Integer virtual time only; no `time.Now`, no floats in decisions.
- One seeded RNG owned by the simulator; the store never randomizes.
- No goroutines/channels in protocol logic.
- No map iteration order in decisions — sort keys first.
- Same schedule + same store code ⇒ byte-identical trace.
- Trace vocabulary: store effects (`accept`, `reject`, `send`, `confirm`,
  `ack`, `read`, `claim-coordination`, `ballot`, `durable-write`,
  `recover`) vs physics (`crash`, `restart`, `partition`, `heal`,
  `deliver`, `drop`, `delay`). The store may never emit physics kinds.
- Invariant slugs: `no-lost-acknowledged-write`, `monotonic-reads`,
  `coordination-uniqueness`, `history-prefix-agreement`,
  `durable-write-survive-restart`, `liveness-floor`.

## Placeholders (swap when infra lands)

`agents/devcheck/` (checker + schedule validator) and the temp-copy
evaluator are dev-only placeholders; the real checker and CLI backends
(`validate`, `admit`, `feedback`, `run`, `patch`) are being built in `tools/`.
Schedule limits live in `tools/attack/internal/bounds`, internal to `attack`.

## Commands

```sh
go test ./...                         # all Go tests
go run ./agents                       # run the attack/heal harness (needs Nexus key)
go run ./agents/eval -schedules agents/suite/train   # evaluate schedules directly
```

If `go` is not on PATH on this machine, use
`$HOME/.local/toolchain/go/bin/go`.
