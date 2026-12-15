.PHONY: build test run
all: build run

build:
	go build ./...

test:
	go test ./...

run:
	go run ./cmd/kintsugi
