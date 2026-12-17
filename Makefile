# Resolve go from PATH, falling back to the local toolchain install.
GO ?= $(shell command -v go 2>/dev/null || echo $(HOME)/.local/toolchain/go/bin/go)

.PHONY: build test run demo demo-reset serve serve-testbed
all: build run

build:
	$(GO) build ./...

test:
	$(GO) test ./...

run:
	$(GO) run ./cmd/kintsugi

demo-reset:
	$(GO) run ./agents reset

demo:
	$(GO) run ./cmd/kintsugi/demo -addr ""
	$(GO) run ./agents reset
	$(GO) run ./agents -cycles 2
	$(GO) run ./agents report

serve:
	$(GO) run ./agents serve

serve-testbed:
	$(GO) run ./cmd/kintsugi/demo
