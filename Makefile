.PHONY: build test run replay serve web

build:
	go build ./...

test:
	go test ./...

run:
	go run ./cmd/kintsugi sim -suite suites/train

replay:
	go run ./cmd/kintsugi replay -schedule suites/train/seed-001.json

serve:
	go run ./cmd/kintsugi serve -addr :8080

web:
	cd web && npm install && npm run dev
