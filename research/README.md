# Research — digests for the agent harness

Parallel background digests, one per cluster. Each ends with concrete
design recommendations for our attack/heal harness, plus what does not
apply. Written 2026-12-16; read against `goal.md` (the anchor).

| # | File | Cluster | Feeds |
| --- | --- | --- | --- |
| 1 | `01-heal-agent-repair-pipelines.md` | LLM program repair (Agentless, SWE-bench/SWE-agent, RepairLLaMA, MASR, self-debugging) | Heal agent: pipeline shape, context engineering, patch ensembles |
| 2 | `02-evolutionary-loop-mechanics.md` | AlphaEvolve, OpenEvolve, Darwin Gödel Machine, ShinkaEvolve, FunSearch, novelty search / MAP-Elites | Generation orchestration: prompt evolution, archives, islands = failure classes, diversity |
| 3 | `03-attack-agents-adversarial-search.md` | Big Sleep, XBOW, LLM-guided fuzzing, swarm testing, ddmin, FDB/TigerBeetle adversarial simulation | Attack agent: search modes, feedback wiring, prompting for creativity, quotas |
| 4 | `04-test-time-compute.md` | Large Language Monkeys, best-of-N with verifiers, self-consistency, compute-optimal inference, pass@k vs pass^k | Scaling experiment: curve expectations, per-attempt telemetry, honest claim phrasing |

Rules for these files:

- Decisions, not literature reviews. If a mechanism isn't adoptable
  within the hackathon, it says so and moves on.
- Every claim carries a URL; recalled-from-memory claims are marked
  unverified.
- These digests inform the harness; they do not override `goal.md`,
  `contract.md` or `invariants.md`.
