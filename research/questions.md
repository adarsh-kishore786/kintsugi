# Questions — open until I can answer them from first principles

Each question is self-contained. When I can answer one cleanly, I write
the answer under it and mark it DONE. Do not read answers elsewhere
first; derive, then verify.

---

## Elections and terms

### Q1 — the stale-leader write (done)

A 3-node cluster. Node 0 was leader of term 3. The network partitions
into {0} and {1,2}. Node 1 starts term 4, node 2 votes for it — votes
{1,2} is a majority, so node 1 is leader of term 4. Then the partition
HEALS. Node 0 never saw term 4 (it was isolated while the election
happened, and no higher-term message reached it), so it still believes
it is leader of term 3. It sends a client write to node 2 — and buggy
node 2 ACCEPTS it.

Is "one leader per term" violated? Read the invariant literally and
decide what it actually constrains. (Related: is anything ELSE violated
here? Name it if so.)

[Scenario corrected: the original said node 2 accepts the write DURING
the partition, which is physically impossible — a partitioned link
drops the delivery. The fix is heal-then-write. Caught by me, not the
question author.]

#### Answer (main part, correct)
One leader per term is not violated. As 0 was the leader of term 3 and 1
of term 4.

But wait you said the partition is {0} and {1,2}. How then can 2 accept a
write from node 0?

[Yes — that was a flaw in the original scenario, now fixed above. With
the corrected heal-then-write scenario, re-answer the parenthetical:
what ELSE is violated? Hint: track the client's write on BOTH sides of
the heal, and count who holds each write when each leader considers its
own quorum satisfied.]

In this case, one leader per term is still not violated. Nodes 0 and 1 are
leaders in different terms. Node 2 should not have accepted from an old
leader. It should compare the term numbers before doing anything. This violates
no lost acknowledged error.

### Q2 — whose restart breaks the promise (done)

A 3-node cluster. A client Put is acknowledged (leader + one follower
have the entry — quorum, committed). Then the leader crashes and
restarts WITH the entry intact, but the two followers each crash and
restart WITHOUT it.

Is "committed entries survive restart" violated? If yes: which nodes'
restarts broke it — all three, or only some? What exactly was each node
promising when the entry was committed?

#### Answer
Yes, committed entries did not survive for the follower which had the 
entry before crashing.

Leader - Promises the value, keeps promise
Follower 1 - Promises the value, but drops it in restarting
Follower 2 - Did not promise anything

### Q3 — why majorities, precisely (done)

Two quorums, each of size q, drawn from n nodes. Prove they must
intersect. Then use that proof to explain why an election in a 3-node
cluster can never fairly produce two leaders in one term, and why a
write acknowledged by 2 of 3 can never be missed by a read of any 2.

#### Answer
Mathematical proof done already.

In a 3-node cluster, two leaders mean two quorums selected them, and
any two quorums must intersect. The intersecting node cannot vote for BOTH
leaders.

Write by 2 of 3. Any read of 2 will include at least one updated node.

---

## Protocol design

### Q4 — the minimal quorum-before-ack protocol (open)

3 nodes, one client Put. Design the smallest message vocabulary that
lets the leader acknowledge ONLY once the write is safe: which messages
exist, who sends them, and after exactly which message may the ack be
emitted? Then answer: what does the leader do if the ack was sent but
a follower's confirmation never arrives — and why does the answer not
matter for correctness?

### Q5 — what a restart must recover (open)

A node crashes and restarts. What, at minimum, must it remember to
rejoin the cluster safely: the data map, the log, the term number, the
vote it cast this term? For each, describe a failure that happens if it
is lost. (Hint: one of them connects directly to Q1.)

### Q6 — the effect vocabulary (open)

The store will become step(state, event) -> (state, effects). List the
Event kinds the store must accept and the Effect kinds it must emit so
that ALL of these are checkable from the trace alone: no lost
acknowledged write, monotonic reads, one leader per term, log matching,
committed entries survive restart. For each invariant, name the effect
that makes it visible.

---

## The simulator

### Q7 — when does a seed become load-bearing (open)

The seed field in a schedule JSON is inert while nothing in the
simulation is random. What is the first feature that makes the seed
necessary, and what breaks if that feature uses unseeded randomness
instead? Be precise about WHERE the RNG must live and who owns it.

### Q8 — the knife-edge (open)

A schedule does: Put at t=0, crash of the primary at t=1, replication
(completes at t=5), Get at t=20. Predict the verdict if the Get moves
to t=4. Predict whether moving the restart to t=10 changes anything,
and explain why in terms of what the queue pops after the Get.

### Q9 — trace fidelity (open)

A message is dropped because the sender is dead, or a link is
partitioned. If that drop emits NO trace line, name two different
consumers of the trace that are harmed, and what each loses. Then state
the rule: which events MUST produce trace entries?

---

## Challenges (work these on paper or in the simulator)

### C1 — is 3 nodes enough? (open)

Find one invariant violation, from the five in the contract, that is
categorically impossible at n=3 but constructible at n>=5. Not "more
likely" — impossible at 3, possible at 9. A win is a concrete failure
sketch plus a one-line argument for why 3 nodes cannot produce it.
(Working position: none exists — failure species are set by asynchrony,
not node count. Attack it.)

### C2 — kill the lookalike fix (open)

Fix under test: a restarting node rebuilds its state by copying the
data map of the lowest-ID live peer. Plausible, passes thousands of
crash-restart schedules, and wrong. Write the minimal schedule (ops +
faults, with ticks) in which this fix loses a committed entry.

Constraints: must involve a partition plus a heal/restart in the right
order (a plain crash-restart will not do it); name the invariant that
fires and the trace line where it fires; minimize ops and faults.
(The heuristic's hidden assumption: node ID order correlates with data
freshness. Break exactly that correlation.)

---

## Decisions for the team (settled 2026-12-16 — see `research/goal.md`)

- ~~Raft-lite vs primary-backup-with-quorum as the store's protocol~~ → the protocol is not prescribed; it evolves out of the loop from the stub floor.
- ~~Invariant suite only, or also bounded linearizability (Porcupine)~~ → invariant suite (five safety + liveness floor) first; Porcupine optional, not v1.
- ~~Suite size and patch fan-out per generation~~ → target 10k+ schedules; one heal agent with bounded turns (no parallel sampling); attack fan-out 2–3 attempts/cycle (mixed modes).
- ~~One Nexus `auto` call per patch attempt vs a pinned model~~ → one `auto` call per attempt (pinned ids are 403 on Pro/Team); served model logged per attempt.
- **Scaling experiment (re-locked Dec 16):** attack fan-out {1, 5, 25}, fixed wall clock, one run per point; held-out suite is the benchmark.
- **Vocabulary (Dec 17):** invariant slugs were neutralised in `sim/invariants.md` (`coordination-uniqueness`, `history-prefix-agreement`, `durable-write-survive-restart`); the study questions below keep their original wording.
