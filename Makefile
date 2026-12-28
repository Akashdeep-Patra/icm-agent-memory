.PHONY: build ui-build test test-short test-cover test-e2e test-load test-ui-e2e bench docs-check vet release graph bench-compare icm clean help

GRAPHIFY ?= graphify
BENCH_PACKAGES ?= 64
BENCH_WARMUP ?= 3
BENCH_ITERATIONS ?= 15
BENCH_INGEST_ITERATIONS ?= 5

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo 0.0.0-dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

build: ## Build the self-contained icm binary for this OS
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/icm ./cmd/icm

ui-build: ## Rebuild the embedded workspace UI (needs Node and editors/vscode/node_modules)
	node ui/build.mjs

test: ## Run all unit and integration tests with the race detector
	go test -race ./...

test-short: ## Run unit tests only (skip integration tests)
	go test -race -short ./...

test-cover: ## Run all tests with coverage (writes coverage.out)
	go test -race -coverprofile=coverage.out -covermode=atomic ./...
	@go tool cover -func=coverage.out | tail -1

test-e2e: ## Run compiled-binary end-to-end tests (memory, handoffs, skills, UI HTTP, AI, MCP)
	go test -count=1 -run 'TestE2E' ./cmd/icm

test-load: ## Run load tests (memory store, conflicts, concurrent UI API, audit, processes)
	go test -count=1 -run 'TestLoad' ./cmd/icm

bench: ## Run Go microbenchmarks for memory, conflicts, UI status, and handoffs
	go test -run '^$$' -bench 'Benchmark(Memory|Conflict|UIStatus|Handoff)' -benchmem ./cmd/icm

test-ui-e2e: build ## Run the deterministic UI E2E and visual test with Playwright
	node ui/e2e/run.mjs

docs-check: ## Check Markdown links, anchors, and the docs index
	go test -run 'TestDocs' .

vet: ## Run go vet
	go vet ./...

release: ## Cross-compile icm for all targets into dist/ (VERSION=1.2.3 to stamp version)
	@mkdir -p dist
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/icm-darwin-amd64 ./cmd/icm
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/icm-darwin-arm64 ./cmd/icm
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/icm-linux-amd64 ./cmd/icm
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/icm-linux-arm64 ./cmd/icm
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/icm-windows-amd64.exe ./cmd/icm
	CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/icm-windows-arm64.exe ./cmd/icm

graph: ## Build the built-in graph for this repo
	go run ./cmd/icm graph update .

bench-compare: ## Compare icm and Graphify on the same generated Go corpus (needs graphify CLI)
	go build -trimpath -o bin/icm ./cmd/icm
	go run ./tools/graphbench -icm ./bin/icm -graphify "$(GRAPHIFY)" -packages $(BENCH_PACKAGES) -warmup $(BENCH_WARMUP) -iterations $(BENCH_ITERATIONS) -ingest-iterations $(BENCH_INGEST_ITERATIONS)

icm: ## Show ICM folder structure and CONTEXT.md
	@echo "ICM folders:"
	@ls -d icm*/ 2>/dev/null || echo "No ICM folders found"
	@echo ""
	@echo "CONTEXT.md files:"
	@find icm -name "CONTEXT.md" -exec echo "--- {} ---" \; -exec cat {} \;

clean: ## Auto-cleanup: remove artifacts selected by icm/auto.json
	@go run ./cmd/icm clean

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-20s\033[0m %s\n", $$1, $$2}'
