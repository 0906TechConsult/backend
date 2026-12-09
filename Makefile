SHELL := /bin/bash
.PHONY: dev down logs build test test-race lint vuln fmt tidy migrate-up migrate-down docker-prod

APP_NAME := 0906-backend

## Start full local development stack (API, Worker, Postgres, Redis, MinIO, Mailpit)
dev:
	docker compose -f docker-compose.dev.yml up --build

## Stop local development stack
down:
	docker compose -f docker-compose.dev.yml down

## Tail local dev logs
logs:
	docker compose -f docker-compose.dev.yml logs -f

## Build production binaries locally
build:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/api ./cmd/api
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/worker ./cmd/worker
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/migrate ./cmd/migrate

## Run unit tests
test:
	go test -v ./...

## Run tests with Go race detector & coverage
test-race:
	go test -race -coverprofile=coverage.out ./...

## Run golangci-lint (installs via go run if not present)
lint:
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run ./...; \
	else \
		go vet ./...; \
	fi

## Run vulnerability check
vuln:
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...

## Format & tidy
fmt:
	gofmt -s -w .

tidy:
	go mod tidy

## Run database migrations up using the embedded Go migrator
migrate-up:
	go run ./cmd/migrate -direction=up

## Rollback database migrations using the embedded Go migrator
migrate-down:
	go run ./cmd/migrate -direction=down

## Build and start production compose stack
docker-prod:
	docker compose -f docker-compose.prod.yml up --build -d
