# Invariants — the frozen evaluation contract

## Safety invariants (judged everywhere)

### 1. `no-lost-acknowledged-write`
Once the trace shows an `ack` for a write op, every later `get` for
that key — any window, any client — must return that value or the value
of a later acked write to the same key. A write that was rejected or
never acked may vanish freely.
Trace requires: `ack` entries carrying op; `read` entries carrying
value.

### 2. `monotonic-reads`
Per client session: once a client's `get` returns value v for key k, no
later `get` by the same client returns an older value of k. A client
that has seen the future cannot be sent back to the past.
Trace requires: op + client on reads; values on reads.

### 3. `coordination-uniqueness`
At most one node may emit a coordination claim for any given epoch. Zero claims is also legal; leaderless stores pass this invariant vacuously.
Two claims for the same epoch is split brain. A stale claim of an OLD
epoch acting while a newer epoch exists elsewhere is legal and is NOT a
violation of this invariant — it is policed by invariant 1, via lost
writes (see the fencing note).
Trace requires: `claim-coordination` entries carrying epoch.

### 4. `history-prefix-agreement`
If a store uses a replicated history, then whenever two nodes' histories contain
an entry with the same sequence AND the same epoch, their histories must be
identical up to and including that sequence.
Leaderless stores that do not emit `durable-write` entries pass this invariant
vacuously.
Trace requires: `durable-write` entries carrying (sequence, epoch) per node.

### 5. `durable-write-survive-restart`
If a write was durable (quorum-held and acked) before a node
crashed, that node's recovered state after restart must still contain
it. This binds each member of the writing quorum individually. It is
the early-warning tripwire for invariant 1: it fires at the restart,
before any client observes the loss.
Trace requires: `durable-write` entries carrying (sequence, epoch); `recover`
entries carrying the recovered state's contents.

## Liveness floor (judged in fault-free windows only)

### 6. `liveness-floor`
In any fault-free window of sufficient length: every `put` and `delete`
must be acknowledged, and every `get` must return the last acked state
for that key in the trace so far (the acked value, or a miss after an
acked delete). An operation addressed to any node must still result in
an ack by the window's end — how the store routes, proxies, or
coordinates internally is its own business; the floor judges the
outcome, not the route.

"Last acked in the trace so far" matters on mixed schedules: a write
rejected during a fault window never happened and must not appear in
later expected values.

WHY THIS EXISTS: all five safety invariants are satisfied vacuously by
a store that does nothing — no acks means no broken promises. The floor
is what makes absence of protocol a failing grade instead of a perfect
score. A fault may always justify refusal; absence of protocol may not.

"Sufficient length" is a suite-design parameter (clean windows must be
long enough that a correct store has no excuse), not a checker rule.

## Regime rules (how the checker chooses its instrument)

1. Segment the trace into fault-free and fault-active windows; fault
   trace entries (`crash`, `restart`, `partition`, `heal`, `drop`,
   `delay`) are the boundaries. A window is fault-active while any node
   is crashed or any link is partitioned.
2. Fault-free window → liveness floor, via the checker's clean-window
   rules: every scheduled `put`/`delete` must be acked by the window's
   end, and reads are compared against the last acked write/delete for
   that key (conditioned on the trace's own acks/rejects).
3. Fault-active window → safety invariants only. No expected values
   exist there: refusal is legal and coordination outcomes are not
   predetermined.
4. Bounded histories: expected values apply only to ops whose order is
   forced by an intervening ack. A read concurrent with an in-flight
   (accepted but not yet acked or rejected) write has two legal answers
   and is skipped.
5. Overlap: a wrong value in a clean window is both a #6 miss and a #1
   violation — assign it to #6 (the diff finds it first) so a verdict
   never double-names one failure.

## Fencing note (not a sixth invariant)

Some protocols use epochs for fencing. That is a protocol mechanism, not
a checkable promise. When fencing is broken, the violation surfaces as
invariant 1: conflicting writes get acked and one must be lost. The
checker judges the promise; the store implements whatever mechanism it
chooses.

## Consistency choice (team decision, 2026-12-15)

The invariants chose consistency over availability, confirmed:
under faults, refusal is legal; availability is demanded only in
fault-free windows. This is fail-safe semantics and it is not open for
reopening mid-week — the fitness function is built on these invariants,
and weakening them invalidates the pre-registered experiment.

## Determinism (the precondition for all of the above)

Same schedule + same store code → byte-identical trace, pinned by seed
+ code hash, verified on every build. One seeded RNG, owned by the
simulator; the store never randomizes. Every physics event (crash,
restart, partition, heal, deliver, drop, delay) emits a trace entry — a
message that vanishes silently is invisible to the checker, the fix
agent, and the demo.
