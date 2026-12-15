# The Contract — client API, schedule, trace, verdict

The frozen interfaces between the three layers: the store (agent
territory), the testbed (simulator + checker + suites), and the loop.
Everything in this file is decided. Changing it after freeze invalidates
every generated schedule, every stored trace, and every recorded
verdict — this is the Day-1 contract, and Day 1 has passed.

Team sign-off: 2026-12-15.

## 1. The client API (frozen)

Implemented in `store/`. Signatures never change; implementations are
agent-only territory.

| Operation | Signature | Meaning |
| --- | --- | --- |
| Put | `Put(key, value string) bool` | stores the value. `true` = acknowledged. An acknowledgment is a durability promise: this value, or a newer one, is visible to every future read and survives any single fault. `false` = honest refusal; refused writes may vanish freely and break no invariant. |
| Get | `Get(key string) (string, bool)` | returns the value and whether it was found. |
| Delete | `Delete(key string) bool` | removes the key. `true` = acknowledged; deleting a missing key is a no-op that acknowledges. |

The bool is load-bearing: it is the difference between a promise made
and a promise declined. A store that acks without durability violates
invariant 1; a store that declines in fault-free windows violates the
liveness floor. See `invariants.md`.

## 2. Input — the schedule

What happens TO the cluster. It never says what the store should do —
no acks, no expected values, no store behavior. Same schedule against
any store is the experiment.

```json
{
  "seed": 42,
  "nodes": 3,
  "events": [
    { "at": 0,  "op":    { "id": 1, "client": 1, "kind": "put", "key": "alpha", "value": "2", "to": 0 } },
    { "at": 11, "fault": { "kind": "crash", "node": 0 } },
    { "at": 15, "op":    { "id": 4, "client": 2, "kind": "get", "key": "alpha", "to": 1 } },
    { "at": 20, "fault": { "kind": "partition", "a": 0, "b": 1 } }
  ]
}
```

| Field | Meaning |
| --- | --- |
| `seed` | the generator's RNG seed; regenerates this schedule exactly. Meaningful only together with the generator's code hash. |
| `nodes` | cluster size (3). |
| `events[].at` | virtual tick, an integer. Ticks order events; same-tick ties break by file order. |
| `op.id` | operation id, unique within the schedule. Threads through every trace entry and the verdict. Also the dedup key if a client retries. |
| `op.client` | session id. Monotonic reads is judged per client. |
| `op.kind` | `put` / `get` / `delete`. |
| `op.key`, `op.value` | the payload. |
| `op.to` | the node the CLIENT contacts. Deliberately explicit: it may be a follower or a stale leader — that is bug surface, not an error. Never resolved to "the current leader": input must not depend on store state, or the same-schedule/different-store comparison breaks. |
| `fault.kind` | `crash`, `restart`, `partition`, `heal`. Later physics (delay, reorder, drop, duplicate) joins here. |

## 3. Output — the trace

`runs/<seed>/trace.jsonl`, one entry per line. The file line number is
the entry's identity; `at` inside an entry is descriptive (tick, for
humans, window segmentation, and the dashboard timeline). Append-only
and immutable once written. Replay contract: same seed + same store
code → byte-identical file.

Two families of entries, strictly separated by author:

**Store effects** — the store's decisions, emitted through
`step(state, event) → (state, effects)`. Agent-evolvable.

| kind | fields | meaning |
| --- | --- | --- |
| `accept` | node, op | the contacted node took the operation in. |
| `reject` | node, op, reason | refused (not leader, no quorum reachable...). Legal under faults; in fault-free windows it is a liveness-floor failure. |
| `send` | from, to, msg | the store emitted a message. `msg` carries at least `type` and `op`; grows with the protocol (`term`, entries). |
| `confirm` | from, to, op | a follower confirmed receipt to its leader. |
| `ack` | node, op | the client's operation was acknowledged — the promise moment. |
| `read` | node, op, value, found | a get was answered. |
| `claim-leader` | node, term | a leadership claim (invariant 3). |
| `vote` | from, to, term, granted | a vote was cast. |
| `commit` | node, index, term | an entry became committed (invariants 4, 5). |
| `recover` | node, state | what a restarted node recovered with (invariant 5). |

**Physics** — the simulator's facts. Frozen; never store-authored.

| kind | fields | meaning |
| --- | --- | --- |
| `crash`, `restart` | node | a node went down / came back. |
| `partition`, `heal` | a, b | a link was cut / repaired. |
| `deliver` | from, to | a message arrived at its destination. |
| `drop` | from, to, reason | a message vanished. MUST emit a line — a silent drop makes the failure moment invisible to the checker, the fix agent, and the demo. |
| `delay` | from, to, ticks | a message was held by the network (later). |

The author split is a security boundary: a store that could emit
physics entries could forge evidence.

### Example — the trace for the §2 schedule

`runs/42/trace.jsonl` — 11 lines, one entry per line; a line's position
in the file is its identity:

```jsonl
{"at":0,"kind":"accept","node":0,"op":1}
{"at":0,"kind":"send","from":0,"to":1,"msg":{"type":"replicate","op":1,"key":"alpha","value":"2"}}
{"at":0,"kind":"send","from":0,"to":2,"msg":{"type":"replicate","op":1,"key":"alpha","value":"2"}}
{"at":0,"kind":"ack","node":0,"op":1}
{"at":2,"kind":"deliver","from":0,"to":1}
{"at":2,"kind":"confirm","from":1,"to":0,"op":1}
{"at":2,"kind":"deliver","from":0,"to":2}
{"at":2,"kind":"confirm","from":2,"to":0,"op":1}
{"at":11,"kind":"crash","node":0}
{"at":15,"kind":"read","node":1,"op":4,"value":"2","found":true}
{"at":20,"kind":"partition","a":0,"b":1}
```

What this trace is: the naive store (acks before quorum) — note the
premature `ack` on line 4, before any `confirm`. The crash on line 9
landed after replication had completed (confirms on lines 6 and 8), so
the promise was kept: the read on line 10 returns `"2"` and this
schedule **passes**. Move the crash one tick after the ack (before the
delivers) and the same store loses the write — the schedule, not the
store, decided which ack became a lie.

The stub store would instead produce `reject` entries and
`read ... "found":false`.

## 4. Result — the verdict

Failing (a different schedule — one where a crash lands between the ack
and replication):

```json
{
  "seed": 108,
  "schedule": "train/seed-019.json",
  "pass": false,
  "invariant": "no-lost-acknowledged-write",
  "op": 3,
  "trace_line": 17,
  "detail": "put alpha=2 acked at line 13; read at line 17 returned miss"
}
```

Passing (the §2 schedule's trace from §3):

```json
{ "seed": 42, "schedule": "train/seed-007.json", "pass": true }
```

| Field | Meaning |
| --- | --- |
| `pass` | `true` iff every invariant and the liveness floor held. A passing verdict needs no other fields; its trace is kept as the regression artifact. |
| `invariant` | the slug from `invariants.md`. The orchestrator clusters failures on (invariant, prefix shape). |
| `op` | the operation whose promise was broken. |
| `trace_line` | the file line where the violation first became provable. |
| `detail` | one human-readable sentence. |

The **prefix** is `trace[0..trace_line]` — everything up to and
including the convicting line. It is a derived slice, never a stored
field. It always starts at line 1 because conviction requires the whole
record: the read that missed proves nothing unless the ack that
promised is on the same page.

## 5. Derived — liveness expectations (clean windows only)

The checker folds each fault-free window through the synchronous oracle
(the `oracle` branch) to produce expected values. Two rules keep it
honest:

- expectations are conditioned on the trace's own acks — a put rejected
  during an earlier fault never happened, so its value must not be
  expected later;
- only sequenced operations are diffed — a read concurrent with an
  in-flight (un-acked) write has two legal answers and is not diffed.

The regime rules (which instrument runs where) are in `invariants.md`.
