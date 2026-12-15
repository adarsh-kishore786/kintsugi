# Lessons — design knowledge from scaffold v1

What we learned from the first scaffold (preserved at commit `ee5dfbb`)
so we never repeat it. Read this before writing any new code.

## The one fatal flaw of v1

**All protocol logic lived in the simulator.** `sim.go` decided when to
ack, who to replicate to, and what a received message did. `store/` was
three maps with no decisions in it. Consequence: no agent could fix any
bug, because the bugs were on the frozen side of the wall.

Rule: **the store owns every decision; the simulator owns every physical
fact.** The moment a simulator exists, the store becomes
`step(state, event) -> (state, effects)` and the simulator becomes a
generic pump that delivers events and relays effects. v0 may use direct
methods (`Put`/`Get`/`Delete`) only because there is no simulator yet.

## The wall (who may change what)

| Component              | Agents            | Team                        | The loop                  |
| ----------------------- | ----------------- | --------------------------- | ------------------------- |
| Simulator (physics)    | never             | until suites are generated  | never                     |
| Checker (invariants)   | never             | until suites are generated  | never                     |
| Schedules / held-out   | never             | generated once              | never                     |
| Orchestrator/runner/etc| never             | freely — it is the product  | never                     |
| Store API surface      | never             | never                       | never                     |
| Store implementation   | **only this**     | once: plant bugs, then stop | exclusively, via patches  |
| Trace format           | never             | once, Day 1                 | never                     |

- API = the promise's *wording* (frozen). Implementation = whether the
  promise is *kept* (the variable; the entire point of the project).
- After bugs are planted, **no human edits `store/`** — not typos, not
  cleanups. Otherwise the claim "agents fixed it" is contaminated.
- Freeze the apparatus at pre-registration, not at build time.

## Every frozen surface closes a cheat path

| Frozen thing     | Cheat it closes                                           |
| ---------------- | ---------------------------------------------------------- |
| Store API        | "fix" lost writes by never acknowledging                   |
| Trace format     | hide the failing read / forge the ack line                 |
| Checker          | `return Pass` always                                       |
| Simulator        | drop the crash fault, shorten delays                       |
| Schedules        | restart the node earlier (tested: it passes, it is fraud)  |
| Held-out seeds   | `if key == "beta" return "2"`                              |
| Regression gate  | fix the new bug by reintroducing an old one                |

The boundary is frozen so the interior can vary meaningfully.

## Determinism rules (non-negotiable, carried from v1)

- Virtual time in integer ticks; no wall clock, no `time.Now` anywhere.
- Exactly one seeded RNG, owned by the simulator. The store never
  randomizes; if it must, randomness arrives as an event.
- No goroutines or channels in the store or protocol logic.
- No map iteration order in any protocol decision — sort keys first.
- Event queue: pop by `(at, seq)`; `seq` is monotonic insertion order.
- Replay test: same schedule + same code => byte-identical trace, run
  100x in-process (catches map-order leaks a 2-run diff will miss).

## Trace schema mistakes from v1 — do not reproduce

- `omitempty` on `Node`/`From`/`To`/`OpID` **silently drops node 0** from
  JSON traces. A crash of node 0 was untraceable. Use explicit fields,
  pointer-free, no omitempty on identity fields.
- Dropped messages were silent (`continue` with no trace line). Every
  drop, delay, and reorder must be a trace entry — the fix agent and the
  demo both need to see them.
- The checker linked acks to reads **by key**, ignoring `op_id`. Works
  for one key per schedule; breaks with two clients on one key. Link by
  `op_id` (+ client session) from day one.
- v1's checker used one global `crashed` bool that never reset. Checker
  state must be per-key and time-aware.

## Nouns (keep them separate)

`seed -> schedule -> run -> trace -> verdict`

- A **seed** is only meaningful once something is random. v1 had no RNG,
  so its `"seed"` field was inert (verified: changing it changed nothing).
- The **schedule** is the script (what happens *to* the cluster). The
  **store** is the code (what the cluster *does* about it). Never merge
  them: two stores + one schedule = different traces is the whole
  experiment.
- Replay is pinned by **seed + code hash**, never seed alone.

## Distributed-systems facts we established

- **Lost acknowledged write** is the cardinal sin: worse than an error,
  because the client acted on a broken promise.
- **Quorum = floor(n/2)+1** (2 of 3 for us). The reason is intersection:
  two majorities must share a node (2q > n), so a reader's quorum always
  meets the writer's quorum. Fault tolerance = floor((n-1)/2).
- The correct fix for the v1 headline bug is **quorum-before-ack**, never
  "restart the node sooner" — the latter edits the test, and the store
  does not control how long it stays down.
- KV-ness is trivial; replication is the entire difficulty. The data
  model stays `map[string]string` forever. All growth goes into protocol
  decisions: when to ack, who to send to, what a received message means,
  how a read is routed, how a restart recovers.

## Tooling/integration notes from v1

- `.env` held a `DISCORD_BOT_TOKEN`, not `FIREWORKS_API_KEY`; the Nexus
  path has never been exercised end-to-end. Smoke-test it early — the
  Analytics/Savings screenshots are a submission blocker.
- The Nexus client must capture the `usage` block (tokens, cost) per
  patch attempt; v1 dropped it on the floor.
