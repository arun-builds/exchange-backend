-include .env
export

DB_URL ?= postgres://postgres:postgres@localhost:5432/exchange?sslmode=disable
MIGRATIONS_DIR ?= db/migrations

.PHONY: help up down down-v logs ps \
	migrate-up migrate-down migrate-status migrate-version migrate-create \
	sqlc run run-engine run-db run-ws run-mm feed feed-watch \
	build test fmt vet tidy clean

help: ## Show this help message
	@echo "Usage: make [target]"
	@echo ""
	@echo "Targets:"
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

## Docker

up: ## Start TimescaleDB, Redis, Prometheus, and Grafana
	docker compose up -d

down: ## Stop containers
	docker compose down

down-v: ## Stop containers and remove volumes
	docker compose down -v

logs: ## Follow container logs
	docker compose logs -f

ps: ## Show container status
	docker compose ps

## Migrations (Goose)

migrate-up: ## Apply all pending migrations
	goose -dir $(MIGRATIONS_DIR) postgres "$(DB_URL)" up

migrate-down: ## Roll back the latest migration
	goose -dir $(MIGRATIONS_DIR) postgres "$(DB_URL)" down

migrate-status: ## Show migration status
	goose -dir $(MIGRATIONS_DIR) postgres "$(DB_URL)" status

migrate-version: ## Print the current migration version
	goose -dir $(MIGRATIONS_DIR) postgres "$(DB_URL)" version

migrate-create: ## Create a migration: make migrate-create name=create_orders
	@if [ -z "$(name)" ]; then echo "Error: 'name' is required. Example: make migrate-create name=create_orders"; exit 1; fi
	goose -dir $(MIGRATIONS_DIR) create $(name) sql

## Code generation

sqlc: ## Generate type-safe database code
	sqlc generate

## Services

run: ## Run the HTTP API (port 8080)
	go run ./cmd/api

run-engine: ## Run the matching engine
	go run ./cmd/engine

run-db: ## Run the persistence worker + kline refresher
	go run ./cmd/db

run-ws: ## Run the WebSocket gateway (port 3001)
	go run ./cmd/ws

run-mm: ## Run the market-maker bot
	go run ./cmd/mm

feed: ## Seed demo symbols, ticks, orders and trades
	go run ./cmd/feed

feed-watch: ## Seed demo data and stream live ticks and trades
	go run ./cmd/feed -watch

## Development

build: ## Build the API binary into bin/api
	go build -o bin/api ./cmd/api

test: ## Run all tests
	go test ./...

fmt: ## Format all Go code
	gofmt -w ./cmd ./internal

vet: ## Run go vet
	go vet ./...

tidy: ## Tidy go.mod/go.sum
	go mod tidy

clean: ## Remove build artifacts
	rm -rf bin
