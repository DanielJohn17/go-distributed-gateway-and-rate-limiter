.PHONY: test test-race bench escape cover fmt vet help

PKGS := ./...

help: ## Show available targets
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-12s %s\n", $$1, $$2}'

test: ## Run unit tests
	go test -v $(PKGS)

test-race: ## Run unit tests with the race detector
	go test -v -race $(PKGS)

bench: ## Run benchmarks with memory allocation stats
	go test -bench=. -benchmem $(PKGS)

escape: ## Show compiler escape analysis decisions
	go build -gcflags="-m" $(PKGS)

cover: ## Run tests and display coverage summary
	go test -coverprofile=coverage.out $(PKGS)
	go tool cover -func=coverage.out
	@rm -f coverage.out

fmt: ## Format Go source files
	gofmt -s -w .

vet: ## Run go vet static analysis
	go vet $(PKGS)

up: ## Docker compose build and up
	docker compose -f deployments/docker-compose.yml up -d --build

down:
	docker compose -f deployments/docker-compose.yml down

restart:
	docker compose -f deployments/docker-compose.yml restart mock-upstream-1
