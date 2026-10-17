include .env
export

DB_URL ?= postgres://postgres:postgres@localhost:5432/exchange?sslmode=disable
MIGRATIONS_DIR ?= db/migrations

.PHONY: help up down logs ps run build test sqlc migrate-up migrate-down migrate-status migrate-create

help: ## Show this help message
	@echo "Usage: make [target]"
	@echo ""
	@echo "Targets:"
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

## Docker & Database commands
up: ## Start TimescaleDB in background
	docker compose up -d

down: ## Stop TimescaleDB container
	docker compose down

down-v: ## Stop TimescaleDB container and remove volumes
	docker compose down -v

logs: ## Follow TimescaleDB container logs
	docker compose logs -f timescaledb

ps: ## Check docker containers status
	docker compose ps

## Migration commands (Goose)
migrate-up: ## Apply all pending goose migrations
	goose -dir $(MIGRATIONS_DIR) postgres "$(DB_URL)" up

migrate-down: ## Roll back the latest migration
	goose -dir $(MIGRATIONS_DIR) postgres "$(DB_URL)" down

migrate-status: ## Check goose migration status
	goose -dir $(MIGRATIONS_DIR) postgres "$(DB_URL)" status

migrate-version: ## Print current database migration version
	goose -dir $(MIGRATIONS_DIR) postgres "$(DB_URL)" version

migrate-create: ## Create a new migration: make migrate-create name=migration_name
	@if [ -z "$(name)" ]; then echo "Error: 'name' is required. Example: make migrate-create name=create_orders"; exit 1; fi
	goose -dir $(MIGRATIONS_DIR) create $(name) sql

## SQLC commands
sqlc: ## Generate Go code from SQL queries with sqlc
	sqlc generate

## Application commands
run: ## Run the API server
	go run ./cmd/api

run-db: ## Run the db service (trade processor + kline view refresh)
	go run ./cmd/db

run-mm: ## Run the market-maker bot (quotes TATA_INR via the API)
	go run ./cmd/mm

run-ws: ## Run the WebSocket gateway (port 3001)
	go run ./cmd/ws

frontend: ## Run the Next.js frontend with Bun (port 3000)
	cd frontend && bun run dev

feed: ## Feed initial symbols, ticks, resting orders & crossing trades into the API
	go run ./cmd/feed

feed-watch: ## Feed data and stream live ticks & trades continuously into the API
	go run ./cmd/feed -watch




build: ## Build the API binary
	go build -o bin/api ./cmd/api

test: ## Run unit tests
	go test -v ./...

