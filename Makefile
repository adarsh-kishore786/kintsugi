.PHONY: build test run demo demo-reset serve serve-testbed
all: build run

build:
	go build ./...

test:
	go test ./...

run:
	go run ./cmd/kintsugi

demo-reset:
	go run ./agents reset

demo:
	go run ./cmd/kintsugi/demo -addr ""
	go run ./agents reset
	go run ./agents -cycles 2
	go run ./agents report

serve:
	go run ./agents serve

serve-testbed:
	go run ./cmd/kintsugi/demo

serve:
	go run ./agents serve
