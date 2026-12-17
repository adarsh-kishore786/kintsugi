# Resolve go from PATH, falling back to the local toolchain install.
GO ?= $(shell command -v go 2>/dev/null || echo $(HOME)/.local/toolchain/go/bin/go)

ARGS ?=

.PHONY: build test run clean demo demo-reset serve serve-testbed
all: build run

build:
	$(GO) build -o kintsugi .

test:
	$(GO) test ./...

run: build
	./kintsugi $(ARGS)

clean:
	rm -f kintsugi

demo-reset:
	$(GO) run ./agents reset

demo:
	@set -e; \
	mkdir -p bin; \
	$(GO) build -o bin/kintsugi-agents ./agents; \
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
	$(GO) run ./agents serve

serve-testbed:
	$(GO) run ./demo/testbed
