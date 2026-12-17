# Harness build report — Dec 17

> Demo/human artifact. Agent-facing design lives in `agents/DESIGN.md`.

Status: **v2 harness core built and tested (fake-Nexus end-to-end), nothing
pushed** (local commits only, as requested). No live Nexus cycle was run —
you said we are not running the loop now. Everything is ready for one
command: `go run ./agents`.

## What was done (commits, in order)

1. `bb30b15` **agents/tools: deterministic tools seam**
   - One `Tools` interface: `RunSuite`, `Cascade`, `Validate`, `Admit`,
     `Bounds`. One placeholder implementation (devcheck + temp-copy eval).
     No auto-detection; swap behind the seam manually later.
   - Patch parsing/apply moved into `agents/tools` (`SEARCH/REPLACE` or
     `FULL` blocks, `store/`-only allowlist, normalized hash).
   - Cascade: apply+build → failing schedules (at least one must now pass
     — partial fixes allowed) → full suite. Timings logged per stage.
   - `devcheck.Validate` now reads limits from the **real** `bounds`
     package (`tools/root/bounds`) and enforces the R3
     non-degeneracy floor (a clean window ≥ `MinCleanWindowTicks`
     containing a put/delete and a later get of the same key).
   - Seed schedules spread ticks so they pass the clean-window floor.
   - Tests: validate seeds/degenerate schedules, stub fails liveness,
     cascade accepts an improving patch.

2. `c7daeb7` **agents: harness v2 — bounded-turn heal agent, attack
   fan-out, branch chain**
   - `nexus.go`: OpenAI-compatible **function calling** (`tools` in
     request, `tool_calls` in assistant messages, `role: tool` results).
     Model is always `auto`; served model, tokens, cost, latency logged.
   - `heal.go`: ONE heal agent per cycle. One context with **all**
     failures (invariant + definition + verdict + trace prefix each),
     whole `store/` code + contract, accepted history, failed history
     with mechanical reasons, bounds, spec-variant task on the stub
     floor. Tools: `replay`, `list_verdicts`, `read_store_file` (read-only
     deterministic; each tool call logged, zero tokens). One patch per
     patch attempt; cascade result becomes the next turn's feedback.
     Acceptance = **zero regressions + strict improvement** (partial
     fixes accepted). Budgets: 8 patch proposals + 16 tool calls per
     cycle (flags).
   - `attack.go`: fan-out (default **3** per cycle, run in parallel),
     modes round-robin: **M1 hypothesis-from-invariant**, **M2 mutation**
     (near-miss pool examples), **M3 swarm-toggle** (deterministic fault
     subset from `bounds`). Proposal JSON validated; one self-repair call
     on rejection; violating schedules admitted via `Tools.Admit`,
     near-misses parked in `agents/suite/nearmiss/`.
   - `branch.go`: branch chain **`kintsugi/gen-NNN`** — gen-001 from
     `main`, each next cycle from the latest gen branch. Per-cycle git
     **worktree** under `agents/workspaces/gen-NNN`; the user's checkout
     is never touched. Accepted patch committed on the branch; failed
     cycle removes worktree + empty branch; accepted cycle keeps both.
   - `main.go`: cycle loop suite → attack fan-out → single heal → branch
     commit; writes `agents/results/attempts.jsonl` (model + tool calls)
     and `agents/results/cycles.jsonl` (growth data).
   - `report.go`: `go run ./agents report` → routing table per served
     model (calls, heal/attack split, heal accepted, attack violations,
     avg latency, tokens, cost), growth curve per cycle, writes
     `report.json` + `report.html`.
   - `prompt.go` v2: neutral invariant vocabulary, all-failures heal
     context, attack mode prompts, bounds embedded.
   - Tests (`harness_test.go`): branch/worktree lifecycle in a temp git
     repo; full cycle against a fake Nexus server (tool call → patch →
     accepted → committed on `kintsugi/gen-001`, worktree kept, main
     store untouched, logs written); attack fan-out admission.

3. This commit: `report_test.go`, docs sync (`agents/DESIGN.md`,
   `demo/plan.html`), this report.

## Decisions you gave before going AFK (implemented as stated)

- Heal tools via **API function calling**.
- Turn budget: **8 patch proposals + separate tool-call cap** (I set 16
  tool calls; assumption below).
- Demo attack fan-out: **3 per cycle** (scaling runs will override).
- Report location: `demo/REPORT.md`.
- Branch cleanup: keep worktrees too; failed cycles delete worktree +
  branch.
- One heal agent per cycle, all failures in one context, no sampling;
  attack-first cycle order; branches `kintsugi/gen-NNN`; per-cycle
  worktrees; acceptance = zero regressions + strict improvement (partial
  fixes accepted); tools seam without auto-detect; deterministic feedback
  compression first; scaling = attack fan-out {1,5,25}; benchmark =
  sealed held-out.

## Assumptions I had to make (explicit)

1. **Tool-call cap = 16 per cycle** (you chose "separate tool cap" but
   gave no number). Flag: `-heal-tools`.
2. **Model-call safety cap** = patches + tool calls + 6 per cycle (so a
   model returning neither tool calls nor patches cannot loop forever).
3. **Attack prompt does not use tools** — attack agents return the JSON
   proposal directly (as before); only the heal agent has function-calling
   tools. If `auto` routes a heal call to a model that ignores tools and
   emits text, the heal loop treats text as a patch attempt; parse errors
   are fed back as feedback.
4. **Placeholder suite locations** (infra `suites/` and `kintsugi admit`
   backends don't exist yet): train suite `agents/suite/train/`, admitted
   attack schedules written there as `attack-NNN.json`, near-misses in
   `agents/suite/nearmiss/`, temporary proposal files in
   `agents/results/proposals/`. All behind the `Tools` seam.
5. **Worktree path** `agents/workspaces/gen-NNN` (branch `kintsugi/gen-NNN`);
   worktree is created at cycle start before phase 0. If the suite has no
   failures at all, the branch/worktree is removed (no new generation).
6. **Seed schedules were adjusted** (ticks spread to 12–35) so they satisfy
   the bounds-driven R3 clean-window floor; they are placeholder schedules,
   not frozen suite files.
7. **Old v0 runtime artifacts were cleaned**: I deleted the gitignored
   `agents/results/*` and `agents/suite/nearmiss/*` left over from the
   reverted Dec 16 v0 demo so the report/log starts clean.
8. **No live loop run**: per your message we did not run real Nexus
   cycles; verification is by fake-Nexus end-to-end tests. No branches or
   worktrees were created in this repo.
9. **`kintsugi bounds` values** are read directly from the Go package
   (`tools/root/bounds`) rather than shelling out.

## Verification

- `go test ./...` — all packages pass (agents, tools, bounds, cli, sim,
  store tests).
- `go run ./agents/eval -schedules agents/suite/train` — stub floor fails
  all 3 seed schedules with `liveness-floor`.
- Fake-Nexus end-to-end test: heal agent calls `replay`, then emits patch →
  cascade accepts (3/3, zero regressions) → committed on
  `kintsugi/gen-001` in a temp git repo; main store untouched.
- Attack fan-out test: 2 parallel attempts proposed valid violating
  schedules → both admitted (`attack-001.json`, `attack-002.json`).
- Report test: routing table + growth curve JSON/HTML generated.

## Known gaps / next steps

- **Live run**: `go run ./agents -cycles 1` (creates `kintsugi/gen-001`,
  real Nexus calls; needs API key — resolves from `FIREWORKS_API_KEY` or
  local OpenCode config).
- **Real checker / CLI backends**: `agents/devcheck` + temp-copy cascade
  remain placeholders until infra wires `kintsugi run/validate/admit/
  feedback/patch`; swap behind `Tools` (manual, one commit).
- **Scaling runner** (attack fan-out {1,5,25} arms, fixed wall clock,
  isolated `scale-*` chains) not built yet.
- **Attack feedback atoms / fingerprint** not wired (needs `kintsugi
  feedback`); near-miss corpus is used for M2 prompts.
- **Deterministic feedback compression** is currently simple capping
  (trace prefix ≤ 60 lines, tool result ≤ 1200 chars) — no LLM
  compression call.
- **Dashboard** (`web/`) untouched; `report.html` is the current visual.
- **Model support risk**: if a model served by `auto` for a heal call
  rejects the `tools` parameter or never emits `tool_calls`, the heal
  call errors (logged) — would need a text-protocol fallback; not built
  because you chose API function calling.
