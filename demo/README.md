# Showing the demo

Demo folder contents: `presentation.html` (showcase deck), `plan.html`
(visual plan), `REPORT.md` (harness build report), `testbed/` (simulator
testbed demo frontend), `kintsugi-overview.pptx`, and one focused
read-only visualization page under `kintsugi/` (the Kintsugi Kiln).
Shared assets live in `shared/`; `vizserver/` serves them. Harness code
lives in `agents/`; agents ignore this folder (see `AGENTS.md`).

One command starts both dashboards, resets demo state, runs two live
cycles with real Nexus `auto` calls, and builds the report:

```sh
make demo
```

It opens the live harness dashboard (`http://127.0.0.1:8787/`) and the
testbed demo frontend (`http://127.0.0.1:8090/`) in your browser, then
leaves both servers running until you press Ctrl-C.

The Makefile resolves `go` from `PATH` and falls back to
`$HOME/.local/toolchain/go/bin/go` automatically.

`make demo` starts with the **testbed demo** (`go run ./demo/testbed
-addr ""`): a hardcoded schedule runs through the simulator, and the trace
is verified against the independent semantic model and the hardcoded
expected trace (both must PASS) before the agent loop runs.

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

## Visual demo (live dashboard)

`make demo` starts both dashboards and drives the run in one terminal.
If you prefer separate terminals, start them individually:

```sh
make serve          # harness dashboard → http://127.0.0.1:8787/
make serve-testbed  # testbed frontend  → http://127.0.0.1:8090/
make demo           # drive the run
```

Open `http://127.0.0.1:8787/` — summary cards, growth curve, cycle
table, routing table and a live attempt feed, refreshed every 2s from
`agents/results/`. Watch it update live as attacks are admitted, the
heal agent calls tools, patches get rejected/accepted, and branches
appear. The harness dashboard links to the testbed demo page (and back).

## Visualization (Kintsugi Kiln)

One focused read-only view of the evidence (`agents/results/` with an
embedded demo snapshot fallback): the store is a ceramic vessel on a kiln
dais, attack schedules are fault hammers, invariant failures are cracks,
and accepted heal patches are permanent gold seams. One kintsugi artisan
represents the single heal agent, and the six-gate temper cascade runs from
patch apply to commit.

```sh
make viz                    # gallery hub → http://127.0.0.1:8091/viz-index.html
make viz-kintsugi           # Kintsugi Kiln → http://127.0.0.1:8103/kintsugi/
```

`make viz` / `make viz-kintsugi` only read `agents/results/` and serve
static files from `demo/`; they never mutate repo state.

The view uses `demo/shared/viz-shell.js`, `viz-motion.js`, and
`viz-three.js` (with vendored Three.js + addons in `shared/vendor/`): guided
tour, before/after compare modal, click-to-inspect evidence drawer,
live/snapshot badge, speed control, optional procedural audio (muted by
default), canvas ambient particles, and a 3D WebGL enhancement layer with
physical materials, environment lighting, bloom + custom holographic
post-processing, pointer parallax, GSAP intro/pulse timelines, and reactive
pulses. Keyboard controls (`Space`, `←`/`→`, `Esc`), reduced-motion support,
and responsive mobile layout are preserved. Run `make viz-check` to statically
verify local assets, inline JavaScript syntax, duplicate IDs, and gallery
links.

## What to show on screen

- **Terminal** — `make demo` output (phases, models served, tool calls,
  ACCEPTED line, branch commits).
- **Branch chain** — `git log --oneline --all --graph` and
  `git show kintsugi/gen-001` (the accepted store patch).
- **Evidence** — `agents/results/attempts.jsonl` (one row per model/tool
  call) and `agents/results/cycles.jsonl` (growth data).
- **Visual report** — the live dashboard (`go run . serve` →
  `http://127.0.0.1:8787/`), or the static `agents/results/report.html`.

## Reset only

```sh
go run . reset      # or: make demo-reset
```

## Useful flags

- `go run . --agents 3 --loops 2` — cycles and attack fan-out
- `-heal-patches 8 -heal-tools 16` — heal agent budgets
- `-max-tokens 32768` — completion budget per call (a call that burns the whole budget on reasoning is retried once, doubled)
- `go run . report` — rebuild report from the logs
