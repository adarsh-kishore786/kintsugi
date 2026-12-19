# Resolve go from PATH, falling back to the local toolchain install.
GO ?= $(shell command -v go 2>/dev/null || echo $(HOME)/.local/toolchain/go/bin/go)

ARGS ?=

.PHONY: build test run clean demo demo-reset serve serve-testbed \
	viz viz-check viz-village viz-fortress viz-kintsugi viz-trace-replay \
	viz-evolution-tree viz-war-room viz-network viz-forge
all: build run

build:
	mkdir -p bin
	$(GO) build -o kintsugi ./cmd/kintsugi
	$(GO) build -o bin/kintsugi-agents .

test:
	$(GO) test ./...

run: build
	$(GO) run . $(ARGS)

clean:
	rm -f kintsugi bin/kintsugi-agents

demo-reset:
	$(GO) run ./agents reset

demo:
	@set -e; \
	mkdir -p bin; \
	$(GO) build -o bin/kintsugi-agents .; \
	$(GO) build -o bin/kintsugi-testbed ./demo/testbed; \
	./bin/kintsugi-agents serve >bin/serve.log 2>&1 & serve_pid=$$!; \
	./bin/kintsugi-testbed >bin/testbed.log 2>&1 & testbed_pid=$$!; \
	cleanup() { kill $$serve_pid $$testbed_pid 2>/dev/null || true; }; \
	trap cleanup EXIT INT TERM; \
	sleep 1; \
	if ! kill -0 $$serve_pid 2>/dev/null; then echo "harness dashboard failed to start:"; cat bin/serve.log; exit 1; fi; \
	if ! kill -0 $$testbed_pid 2>/dev/null; then echo "testbed demo failed to start:"; cat bin/testbed.log; exit 1; fi; \
	open_url() { \
		if command -v xdg-open >/dev/null 2>&1; then xdg-open "$$1" >/dev/null 2>&1 & \
		elif command -v open >/dev/null 2>&1; then open "$$1" >/dev/null 2>&1 & \
		elif command -v wslview >/dev/null 2>&1; then wslview "$$1" >/dev/null 2>&1 & \
		elif command -v python3 >/dev/null 2>&1; then python3 -m webbrowser "$$1" >/dev/null 2>&1 & \
		fi; \
	}; \
	echo "Dashboards:"; \
	echo "  harness: http://127.0.0.1:8787/"; \
	echo "  testbed: http://127.0.0.1:8090/"; \
	open_url http://127.0.0.1:8787/; \
	open_url http://127.0.0.1:8090/; \
	echo; \
	./bin/kintsugi-testbed -addr ""; \
	./bin/kintsugi-agents reset; \
	./bin/kintsugi-agents -cycles 2; \
	./bin/kintsugi-agents report; \
	echo; \
	echo "Demo complete. Dashboards still running; press Ctrl-C to stop."; \
	wait || true

serve:
	$(GO) run . serve

serve-testbed:
	$(GO) run ./demo/testbed

# --- Visualization gallery (each serves demo/ and opens its page) ---

viz-check:
	node demo/check-viz.js

viz:
	$(GO) run ./demo/vizserver -addr :8091 -open /viz-index.html

viz-village:
	$(GO) run ./demo/vizserver -addr :8101 -open /village/

viz-fortress:
	$(GO) run ./demo/vizserver -addr :8102 -open /fortress/

viz-kintsugi:
	$(GO) run ./demo/vizserver -addr :8103 -open /kintsugi/

viz-trace-replay:
	$(GO) run ./demo/vizserver -addr :8104 -open /trace-replay/

viz-evolution-tree:
	$(GO) run ./demo/vizserver -addr :8105 -open /evolution-tree/

viz-war-room:
	$(GO) run ./demo/vizserver -addr :8106 -open /war-room/

viz-network:
	$(GO) run ./demo/vizserver -addr :8107 -open /network/

viz-forge:
	$(GO) run ./demo/vizserver -addr :8108 -open /forge/
suite:
	$(GO) run ./agents suite -count 60 -heldout-count 30
