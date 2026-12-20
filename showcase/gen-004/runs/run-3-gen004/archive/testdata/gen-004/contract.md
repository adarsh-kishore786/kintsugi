# Store Contract — client API and store effects

This is the store-owned half of the contract. The simulator's schedule, physics trace entries, verdict and end-to-end examples live in the simulator's `contract.md`. The frozen evaluation rules live in `invariants.md`. 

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

## Store effects (store side of the trace)

The store's decisions are emitted through the Go seam in `store/`:

```go
func (c *Cluster) Step(event Event) []Effect
```

Protocol state lives on `Cluster`/`Node`. The simulator delivers events
as `PutEvent`, `GetEvent`, `DeleteEvent`, `DeliverEvent`, and
`RestartEvent` (see `store/event.go`), and records each returned `Effect`
as a trace entry; these kinds are agent-evolvable.

The simulator may also synthesize a `reject` entry itself when a client
operation is addressed to a crashed node, without calling `Step`; the
store never sees that operation.

The effect vocabulary is a trace-level contract, not a protocol
prescription. A store may be leader-based, leaderless, quorum-based, or
any other design that satisfies the invariants.

| kind | fields | meaning |
| --- | --- | --- |
| `accept` | node, op | the contacted node took the operation in. |
| `reject` | node, op, reason | refused (no quorum reachable, protocol refusal, ...), or synthesized by the simulator for an operation addressed to a crashed node. Legal under faults; in fault-free windows a store refusal is a liveness-floor failure. |
| `send` | from, to, msg | the store emitted a message. `msg` carries at least `type` and `op`; the payload is protocol-defined. |
| `confirm` | from, to, op | a node confirmed receipt of a message to its sender. |
| `ack` | node, op | the client's operation was acknowledged — the promise moment. |
| `read` | node, op, value, found | a get was answered. |
| `claim-coordination` | node, epoch | a node claimed coordination for an epoch (coordination-uniqueness). Optional; leaderless stores never emit it. |
| `ballot` | from, to, epoch, granted | a peer responded to a coordination claim in an epoch (coordination-uniqueness). Optional; leaderless stores never emit it. |
| `durable-write` | node, sequence, epoch | a write became durable on a node (history-prefix-agreement, durable-write-survive-restart). |
| `recover` | node, state | what a restarted node recovered with (durable-write-survive-restart). |

## Simulator behavior visible to the store

- A client operation addressed to a crashed node is rejected by the
  simulator and never reaches `Step`.
- Crash itself is not delivered to the store. Restart is delivered as a
  `RestartEvent`; the store may emit `recover`.
- Store `send` effects are scheduled on links. Partition/heal,
  crash/restart, delay, drop, duplicate, and reorder can affect delivery.
- Only messages that survive physics reach the store, as `DeliverEvent`s
  carrying `Node`, `From`, `To`, `Msg`, and `Op` (extracted from
  `msg["op"]` when present).
- Message payloads are copied when emitted and when queued; later mutation
  of a `Msg` map by the store cannot change already-recorded trace entries
  or in-flight deliveries.

The trace file format, replay rules and simulator-authored physics
entries (`crash`, `restart`, `partition`, `heal`, `deliver`, `drop`,
`delay`) are specified in the simulator's `contract.md`.
