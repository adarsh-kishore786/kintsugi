# Simulator Contract — schedule, trace, verdict

This is the simulator-owned half of the contract. The store's client API
and store-authored trace effects live in the store's `contract.md`. The
frozen evaluation rules live in `invariants.md`. This is read-only to 
agents.

## Input schedule

What happens TO the cluster. It never says what the store should do —
no acks, no expected values, no store behavior. Same schedule against
any store is the experiment.

| Field | Meaning |
| --- | --- |
| `seed` | the generator's RNG seed; regenerates this schedule exactly. Meaningful only together with the generator's code hash. Also seeds simulator-side physics randomness. |
| `nodes` | cluster size (3). |
| `events[].at` | virtual tick, an integer. Ticks order events; same-tick ties break by file order. |
| `op.id` | operation id, unique within the schedule. Threads through every trace entry and the verdict. Also the dedup key if a client retries. |
| `op.client` | session id. Monotonic reads is judged per client. |
| `op.kind` | `put` / `get` / `delete`. |
| `op.key`, `op.value` | the payload. |
| `op.to` | the node the CLIENT contacts. Deliberately explicit: it may be any node, including one that is not currently coordinating — that is bug surface, not an error. Never resolved to "the current coordinator": input must not depend on store state, or the same-schedule/different-store comparison breaks. |
| `fault.kind` | `crash`, `restart`, `partition`, `heal`, `delay`, `drop`, `duplicate`, `reorder`. |

## Output

The simulator returns a `Trace`; its JSONL encoding is one entry per
line. The file line number is the entry's identity; `at` inside an entry
is descriptive (tick, for humans, window segmentation, and the dashboard
timeline). Traces are append-only and immutable once written.

There is no implicit `runs/` directory: `verify run` writes a trace only
when given an explicit create-only `--out <trace.jsonl>` path, and the
harness/evaluator consumes the trace in memory. Replay contract: same
schedule + same store code → byte-identical trace.

Two families of entries, strictly separated by author:

**Store effects** — the store's decisions, emitted through
`(*Cluster).Step(event Event) []Effect`. Agent-evolvable. Their kinds
and fields are listed in the store's `contract.md`.

**Physics** — the simulator's facts. Frozen; never store-authored.

| kind | fields | meaning |
| --- | --- | --- |
| `crash`, `restart` | node | a node went down / came back. |
| `partition`, `heal` | a, b | a link was cut / repaired. |
| `deliver` | from, to | a message arrived at its destination. |
| `drop` | from, to | a message vanished|
| `delay` | from, to, ticks | a message was held by the network (later). |

The author split is a security boundary: a store that could emit
physics entries could forge evidence.

### Fault semantics

All faults take effect at their scheduled tick. `delay`, `drop`, `duplicate`,
and `reorder` operate on messages already in flight on the undirected link
between `a` and `b`:

- `delay` shifts those deliveries later by `ticks` and emits a `delay` entry per affected message.
- `drop` removes them and emits a `drop` entry per affected message.
- `duplicate` enqueues an extra copy of each affected delivery; the duplicate is visible as a repeated `deliver`.
- `reorder` reverses the arrival order of affected deliveries; it is visible through the changed order of `deliver` entries and has no separate trace kind.

Message latency is deterministic from the link and schedule seed: a per-link
base latency plus seeded integer jitter. A run processes at most
`MaxProcessedEvents` (10,000) events.


What this trace is: the naive store (acks before quorum) — note the
premature `ack` on line 4, before any `confirm`. The crash on line 9
landed after replication had completed (confirms on lines 6 and 8), so
the promise was kept: the read on line 10 returns `"2"` and this
schedule **passes**. Move the crash one tick after the ack (before the
delivers) and the same store loses the write — the schedule, not the
store, decided which ack became a lie.

The stub store would instead produce `reject` entries and
`read ... "found":false`.

## Result

Whether the trace responds correctly to the schedule. 


| Field | Meaning |
| --- | --- |
| `pass` | `true` iff every invariant and the liveness floor held. A passing verdict needs no other fields. |
| `invariant` | the slug from `invariants.md`. The harness clusters failures on (invariant, prefix shape). |
| `op` | the operation id whose promise was broken. |
| `trace_line` | the file line where the violation first became provable. |
| `detail` | one human-readable sentence. |
| `truncated` | `verify run` output only: whether the run hit `MaxProcessedEvents` before draining the queue. |

The **prefix** is `trace[0..trace_line]` — everything up to and
including the convicting line. It is a derived slice, never a stored
field. It always starts at line 1 because conviction requires the whole record: the read that missed proves nothing unless the ack that
promised is on the same page.

## 5. Example

These examples use one simple protocol shape for illustration. The
contract does not prescribe a leader-based, primary-based, or any other
specific protocol; leaderless and quorum-based designs are equally
valid.

### Passing

This is a naive DB that acks before replicating. Here, no error occured as the read was before it failed.

#### Schedule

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

#### Trace

```jsonl
{"at":0,"kind":"accept","node":0,"op":1}
{"at":0,"kind":"send","from":0,"to":1,"msg":{"type":"replicate","op":1,"key":"alpha","value":"2"}}
{"at":0,"kind":"send","from":0,"to":2,"msg":{"type":"replicate","op":1,"key":"alpha","value":"2"}}
{"at":0,"kind":"ack","node":0,"op":1}
{"at":3,"kind":"deliver","from":0,"to":1}
{"at":3,"kind":"confirm","from":1,"to":0,"op":1}
{"at":3,"kind":"deliver","from":0,"to":2}
{"at":3,"kind":"confirm","from":2,"to":0,"op":1}
{"at":11,"kind":"crash","node":0}
{"at":15,"kind":"read","node":1,"op":4,"value":"2","found":true}
{"at":20,"kind":"partition","a":0,"b":1}
```


#### Result

```json
{ "pass": true }
```
### Failing

We have the same naive DB as before, but now the failure happened *before* it could replicate the values.

#### Schedule

```json
{
  "seed": 108,
  "nodes": 3,
  "events": [
    { "at": 0, "op":    { "id": 1, "client": 1, "kind": "put", "key": "beta", "value": "1", "to": 0 } },
    { "at": 4, "op":    { "id": 2, "client": 2, "kind": "get", "key": "beta", "to": 1 } },
    { "at": 5, "op":    { "id": 3, "client": 1, "kind": "put", "key": "alpha", "value": "2", "to": 0 } },
    { "at": 6, "fault": { "kind": "crash", "node": 0 } },
    { "at": 8, "op":    { "id": 4, "client": 2, "kind": "get", "key": "alpha", "to": 1 } }
  ]
}
```

#### Trace

```jsonl
{"at":0,"kind":"accept","node":0,"op":1}
{"at":0,"kind":"send","from":0,"to":1,"msg":{"type":"replicate","op":1,"key":"beta","value":"1"}}
{"at":0,"kind":"send","from":0,"to":2,"msg":{"type":"replicate","op":1,"key":"beta","value":"1"}}
{"at":0,"kind":"ack","node":0,"op":1}
{"at":2,"kind":"deliver","from":0,"to":1}
{"at":2,"kind":"confirm","from":1,"to":0,"op":1}
{"at":3,"kind":"deliver","from":0,"to":2}
{"at":3,"kind":"confirm","from":2,"to":0,"op":1}
{"at":4,"kind":"read","node":1,"op":2,"value":"1","found":true}
{"at":5,"kind":"accept","node":0,"op":3}
{"at":5,"kind":"send","from":0,"to":1,"msg":{"type":"replicate","op":3,"key":"alpha","value":"2"}}
{"at":5,"kind":"send","from":0,"to":2,"msg":{"type":"replicate","op":3,"key":"alpha","value":"2"}}
{"at":5,"kind":"ack","node":0,"op":3}
{"at":6,"kind":"crash","node":0}
{"at":7,"kind":"drop","from":0,"to":2}
{"at":8,"kind":"read","node":1,"op":4,"value":"","found":false}
{"at":8,"kind":"drop","from":0,"to":1}
```


#### Result

```json
{
  "pass": false,
  "invariant": "no-lost-acknowledged-write",
  "op": 3,
  "trace_line": 16,
  "detail": "put \"alpha\"=\"2\" acked at line 13; read at line 16 returned (\"\", false)"
}
```

## 6. Liveness-floor evaluation (clean windows only)

`tools/verify/check.go` segments the trace into fault-free and
fault-active windows using fault entries (`crash`, `restart`, `partition`,
`heal`, `drop`, `delay`) as boundaries. A window is fault-active while any
node is crashed or any link is partitioned; `duplicate` and `reorder` emit
no trace entry and therefore do not create boundaries.

In each fault-free window:

- every scheduled `put`/`delete` in the window must be acknowledged by the
  window's end (a store refusal in a clean window is a liveness-floor
  violation);
- a `get` is compared against the last acked write/delete for that key in
  the trace so far: an acked delete requires `found=false`, and an acked
  put requires `found=true` with the acked value;
- expectations are conditioned on the trace's own acks/rejects — a put
  rejected during an earlier fault never happened and never becomes an
  expected value;
- a read concurrent with an in-flight (accepted but not yet acked or
  rejected) write for the same key has two legal answers and is skipped.
