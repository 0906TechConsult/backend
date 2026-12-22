SHELL := /bin/bash
.DEFAULT_GOAL := help

COMPOSE_DEV  := docker compose -f docker-compose.dev.yml
COMPOSE_PROD := docker compose -f docker-compose.prod.yml

.PHONY: help dev dev-up dev-down dev-logs dev-ps down logs clean \
        build test test-race lint vuln fmt tidy migrate-up migrate-down \
        docker-prod docker-prod-down

help: ## Show available Make targets
	@awk 'BEGIN {FS = ":.*## "; printf "\nUsage:\n  make \033[36m<target>\033[0m\n\nTargets:\n"} /^[a-zA-Z0-9_-]+:.*?## / { printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

dev: ## Start local dev stack in foreground with build
	$(COMPOSE_DEV) up --build

dev-up: ## Start local dev stack in background (detached)
	$(COMPOSE_DEV) up -d --build

dev-down: ## Stop local dev stack and remove networks
	$(COMPOSE_DEV) down --remove-orphans

dev-logs: ## Tail local dev stack logs
	$(COMPOSE_DEV) logs -f

dev-ps: ## Show local dev container status
	$(COMPOSE_DEV) ps

down: dev-down ## Alias for dev-down

logs: dev-logs ## Alias for dev-logs

clean: ## Remove all dev/prod containers, networks, volumes, images, and build artifacts
	$(COMPOSE_DEV) down -v --rmi all --remove-orphans
	$(COMPOSE_PROD) down -v --rmi all --remove-orphans
	rm -rf bin/ tmp/ tmp_worker/ coverage.out

build: ## Build production binaries locally (api, worker, migrate)
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/api ./cmd/api
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/worker ./cmd/worker
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/migrate ./cmd/migrate

test: ## Run unit tests
	go test -v ./...

test-race: ## Run tests with Go race detector & coverage
	go test -race -coverprofile=coverage.out ./...

lint: ## Run golangci-lint (falls back to go vet if not installed)
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run ./...; \
	else \
		go vet ./...; \
	fi

vuln: ## Run govulncheck security vulnerability scan
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...

fmt: ## Format Go source files
	gofmt -s -w .

tidy: ## Tidy Go module dependencies
	go mod tidy

migrate-up: ## Apply embedded SQL migrations up
	go run ./cmd/migrate -direction=up

migrate-down: ## Rollback embedded SQL migrations down
	go run ./cmd/migrate -direction=down

docker-prod: ## Build and start production compose stack
	$(COMPOSE_PROD) up --build -d

docker-prod-down: ## Stop production compose stack and remove networks
	$(COMPOSE_PROD) down --remove-orphans
