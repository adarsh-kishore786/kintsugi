.PHONY: build test run demo demo-reset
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
	go run ./agents reset
	go run ./agents -cycles 2
	go run ./agents report
