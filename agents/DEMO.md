# Showing the demo

One command resets demo state, runs two live cycles with real Nexus
`auto` calls, and builds the report:

```sh
export PATH=$HOME/.local/toolchain/go/bin:$PATH   # if go is not on PATH
make demo
```

Needs the Nexus API key: the harness resolves `FIREWORKS_API_KEY` /
`NEXUS_API_KEY`, falling back to the local OpenCode Nexus provider
config for development.

Runtime: ~1–2 minutes, ~10 model calls, roughly $0.10 per demo run.

## What the run shows (in order)

1. `agents reset` — removes old `kintsugi/gen-*` branches, worktrees,
   admitted `attack-*.json` schedules, near-misses and results. `main`
   and its stub-floor `store/` are never touched.
2. **Cycle 1, branch `kintsugi/gen-001` from `main`:**
   - phase 0: suite on the stub floor → `0/3 pass` (liveness floor)
   - phase 1: attack fan-out 3 in parallel (hypothesis / mutation / swarm)
     → violating schedules admitted (`attack-001..003.json`)
   - phase 2: ONE heal agent, all 6 failures in one context; it calls
     read-only tools (`replay`, `read_store_file`) and proposes a patch
   - phase 3: cascade — apply+build → failing seeds → full suite →
     regression gate → accepted (`suite 6/6`)
   - phase 4: patch committed as `fc5b88c`-style commit on
     `kintsugi/gen-001`; worktree kept at `agents/workspaces/gen-001`
3. **Cycle 2, branch `kintsugi/gen-002` from `kintsugi/gen-001`:**
   suite `6/6`; attack tries again; if nothing breaks, no new branch is
   kept (gen-002 cleaned up).
4. `agents report` — routing table (served model per call) + growth curve
   into `agents/results/report.html` and `report.json`.

## What to show on screen

- **Terminal** — `make demo` output (phases, models served, tool calls,
  ACCEPTED line, branch commits).
- **Branch chain** — `git log --oneline --all --graph` and
  `git show kintsugi/gen-001` (the accepted store patch).
- **Evidence** — `agents/results/attempts.jsonl` (one row per model/tool
  call) and `agents/results/cycles.jsonl` (growth data).
- **Visual report** — open `agents/results/report.html` in a browser
  (routing table + growth curve), or serve it:
  `python3 -m http.server 8931 --directory agents` →
  `http://127.0.0.1:8931/results/report.html`.

## Reset only

```sh
go run ./agents reset      # or: make demo-reset
```

## Useful flags

- `go run ./agents -cycles 2 -attack-fanout 3` — cycles and attack fan-out
- `-heal-patches 8 -heal-tools 16` — heal agent budgets
- `-max-tokens 16384` — completion budget per call
- `go run ./agents report` — rebuild report from the logs
