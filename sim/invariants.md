# Invariants — the frozen evaluation contract

Two regimes, two instruments. Safety invariants are judged on every
trace, under any conditions. The liveness floor is judged only in
fault-free windows. Expected values (oracle diffs) exist only where the
oracle has jurisdiction; everywhere else, only safety applies.

Team sign-off: 2026-12-15.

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

### 3. `one-leader-per-term`
At most one node may emit a leadership claim for any given term number. (can be zero also for a leaderless DB)
Two claims for the same term is split brain. A stale leader of an OLD
term acting while a newer term exists elsewhere is legal and is NOT a
violation of this invariant — it is policed by invariant 1, via lost
writes (see the fencing note).
Trace requires: `claim-leader` entries carrying term.

### 4. `log-matching`
If two nodes' logs contain an entry with the same index AND the same
term, their logs must be identical up to and including that index.
Same position + same term = same history prefix.
Trace requires: `commit` entries carrying (index, term) per node.

### 5. `committed-survive-restart`
If an entry was committed (quorum-held and acked) before a node
crashed, that node's recovered state after restart must still contain
it. This binds each member of the committing quorum individually. It is
the early-warning tripwire for invariant 1: it fires at the restart,
before any client observes the loss.
Trace requires: `commit` entries carrying (index, term); `recover`
entries carrying the recovered state's contents.

## Liveness floor (judged in fault-free windows only)

### 6. `liveness-floor`
In any fault-free window of sufficient length: every `put` must be
acknowledged, and every `get` must return the last value acked for that
key in the trace so far. A put addressed to a follower must still
result in an ack by the window's end — redirecting or proxying to the
leader is the store's business; the floor judges the outcome, not the
route.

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
   events in the schedule are the boundaries.
2. Fault-free window → liveness floor, via diff against the
   synchronous oracle's expected values.
3. Fault-active window → safety invariants only. No expected values
   exist there: refusal is legal, election outcomes are not
   predetermined, and an oracle asked in this window would punish
   correct behavior (the CAP inversion).
4. Bounded histories: expected values apply only to ops whose order is
   forced by an intervening ack. A read concurrent with an in-flight
   write has two legal answers and is not diffed.
5. Overlap: a wrong value in a clean window is both a #6 miss and a #1
   violation — assign it to #6 (the diff finds it first) so a verdict
   never double-names one failure.

## Fencing note (not a sixth invariant)

The rule that followers reject messages carrying a term lower than
their current term is a protocol mechanism, not a checkable promise.
When it is broken, the violation surfaces as invariant 1: two leaders
of different terms each collect a quorum sharing one confused node, two
conflicting writes get acked, and one must be lost. The checker judges
the promise; the store implements the mechanism.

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
