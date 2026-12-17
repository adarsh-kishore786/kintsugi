# Agents — attack/heal harness design (v3, Google ADK Go v2)

Status: v3 implemented Dec 17. The harness is built on **Google ADK Go
v2** (`google.golang.org/adk/v2`): the heal and attack agents are ADK
`LlmAgent`s with typed function tools, and one generation cycle is an ADK
workflow graph. Model calls go through a custom ADK `model.LLM`
(`nexusModel`) over Fireworks Nexus (`auto`), with a 10-minute timeout and
retry with backoff on transient failures.

## 1. What this harness is

Two adversarial loops around the frozen testbed:

```
  cycle (ADK workflow graph):
  suite -> attack fan-out -> ONE heal agent -> route -> commit | cleanup
```

- **Heal agent** — one ADK `LlmAgent` with three read-only function
  tools (`replay`, `list_verdicts`, `read_store_file`). ADK runs the
  tool loop; an outer Go loop bounds patch proposals (default 8) and
  sends each cascade result back as the next user message in the same
  session. Tool calls are capped (default 16) inside the handlers.
- **Attack agents** — ADK `LlmAgent`s (no tools), three per cycle in
  parallel, modes round-robin: M1 hypothesis-from-invariant, M2
  near-miss mutation, M3 swarm-toggle. One self-repair round on
  validator rejection.
- **Cycle graph** — ADK `workflow`: `suite` → `attack` → `heal` →
  emitting `route` node (conditional edges) → `commit` or `cleanup`,
  executed via `workflowagent` + `runner`.
- **Model** — `agents/adkmodel.go`: `nexusModel` implements
  `model.LLM`, converting genai requests/responses to OpenAI chat
  completions (system instruction, contents, function calls/responses,
  tool declarations). Exact telemetry (served model, tokens, cost,
  latency, retries) travels in `LLMResponse.CustomMetadata` and is logged
  by `AfterModelCallbacks`.
- **Tools layer** — `agents/tools` seam: temp-copy evaluation using the
  **real** verifier (`tools/verify`: `verify.Run`) and the **real**
  validator (`tools/attack`: `attack.Validate`). Only `Admit` (writing a
  violating schedule into the placeholder train suite `agents/suite/train`)
  is still a placeholder until `orchestrate admit` lands.
- **Telemetry** — one row per model call or tool call in
  `agents/results/attempts.jsonl`; one row per cycle in
  `agents/results/cycles.jsonl`; `agents report` / `agents serve` derive
  the routing table, growth curve, HTML report and live dashboard.

## 2. Locked decisions (Dec 16–17)

| Decision | Value |
| --- | --- |
| Orchestration | Google ADK Go v2: `llmagent` + `functiontool` + `runner` + `workflow` graph |
| Heal loop | ONE bounded-turn agent per cycle, all failures in one context; no parallel sampling |
| Cycle order | Suite → attack first → heal → accept/exhaust → branch |
| Acceptance | Zero regressions + strict improvement (partial fixes accepted) |
| Exhaustion | No new branch; failures + reject reasons logged; next cycle retries |
| Branches | `kintsugi/gen-001`, `kintsugi/gen-002`, … chained from previous branch; `main` = stub floor |
| Workspaces | Per-cycle git worktree under `agents/workspaces/gen-NNN` |
| Attack rate | 3 attempts per cycle in demo; fixed per arm in scaling runs |
| Scaling experiment | Attack fan-out {1, 5, 25}, fixed wall clock, one run per point |
| Reliability | 10m HTTP timeout, 3 attempts with exponential backoff on timeout/transport/429/5xx; length retry doubles token budget once |
| Failure history | Accepted patches (one-liners) + failed patches with mechanical reasons, across cycles and turns |
| Feedback compression | Deterministic capping (trace prefix ≤ 60 lines, tool result ≤ 1200 chars); no LLM compression call |

## 3. Layout

```
agents/
  DESIGN.md          this file
  main.go            CLI + cycle loop + subcommands (report, reset, serve)
  cycle.go           ADK workflow graph for one cycle (suite/attack/heal/route/commit/cleanup)
  heal.go            ADK LlmAgent heal loop + function tools + telemetry callbacks
  attack.go          ADK LlmAgent attack attempts + parallel fan-out
  adkmodel.go        nexusModel: model.LLM over our OpenAI-compatible client
  nexus.go           Fireworks Nexus HTTP client (timeout, retries, length retry, cost)
  prompt.go          system/user prompt builders (heal + attack modes)
  branch.go          branch chain kintsugi/gen-NNN + per-cycle worktrees
  tools/             Tools seam (RunSuite, Cascade, Validate, Admit, Patch)
  eval/              evaluator program run inside temp copies (uses tools/verify)
  log.go             attempts.jsonl + cycles.jsonl records
  report.go          report.json + report.html (routing table, growth curve)
  serve.go           live dashboard server (/ and /api/state)
  dashboard.html     embedded live dashboard UI
  reset.go           clean demo state (worktrees, branches, admitted attacks, results)
  suite/train/       placeholder train suite schedules (seed-001..003)
  results/           runtime only, gitignored
  workspaces/        runtime only, gitignored
```

## 4. Evaluation cascade (agents/tools)

For each proposed patch:
1. apply patch in temp copy (fails → `patch_apply`)
2. `go build ./store` (fails → `compile_error`)
3. evaluate failing schedules with `tools/verify` — at least one must now
   pass (fails → `no_improvement`)
4. evaluate full train suite with `tools/verify`
5. regression gate in heal loop: every previously passing schedule still
   passes (fails → `regression`)
6. accept iff zero regressions + `suite_passed` increased

## 5. Telemetry & insights

- `agents/results/attempts.jsonl`: one row per model call (heal/attack:
  attemptId, cycle, branch, turn, mode, modelServed, tokens, cost,
  latency, toolCallsRequested, patch/diffHash, cascade outcome, rejection,
  detail) and per tool call (toolName, toolArgs, toolResult, toolMs).
- `agents/results/cycles.jsonl`: cycle, branch, base, passedBefore,
  total, failures, attackAdmitted, healAccepted, passedAfter,
  patchAttempts, toolCalls, diffHash, commit, detail.
- `go run ./agents report` → routing table + growth curve in
  `report.json` / `report.html`.
- `go run ./agents serve` → live dashboard on :8787 (polls /api/state).
- `go run ./agents reset` → clean demo state (never touches `main`/`store/`).

## 6. Next steps

- Swap `Admit` placeholder when `orchestrate admit` backend lands.
- Feedback atoms (`orchestrate feedback`) for attack steering.
- Scaling runner (attack fan-out {1,5,25} arms, isolated `scale-*` chains).
- Wire the live demo flow (see `demo/`, human-facing).
