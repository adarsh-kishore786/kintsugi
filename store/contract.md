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

The store's decisions are emitted through
`step(state, event) → (state, effects)`. The simulator records each
effect as a trace entry; these kinds are agent-evolvable.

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

The trace file format, replay rules and simulator-authored physics
entries (`crash`, `restart`, `partition`, `heal`, `deliver`, `drop`,
`delay`) are specified in the simulator's `contract.md`.
