# DeployPilot Makefile
# Run `make help` to see available commands

.PHONY: help run build test db-up db-down db-logs migrate-up migrate-down

help: ## Show this help message
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-20s\033[0m %s\n", $$1, $$2}'

# ── Development ──────────────────────────────────────────────────────

run: ## Run the Go API server
	cd backend && go run ./cmd/server/

build: ## Build the Go API server binary
	cd backend && go build -o ../bin/server ./cmd/server/

test: ## Run all Go tests
	cd backend && go test ./... -v

# ── Database ─────────────────────────────────────────────────────────

db-up: ## Start PostgreSQL, MongoDB, and Redis containers
	docker compose up -d

db-down: ## Stop all database containers
	docker compose down

db-logs: ## Tail database container logs
	docker compose logs -f

db-reset: ## Stop containers and delete all data volumes
	docker compose down -v

# ── Migrations ───────────────────────────────────────────────────────

POSTGRES_DSN ?= postgres://deploypilot:deploypilot@localhost:5432/deploypilot?sslmode=disable

migrate-up: ## Run all pending database migrations
	migrate -path backend/migrations -database "$(POSTGRES_DSN)" up

migrate-down: ## Rollback the last migration
	migrate -path backend/migrations -database "$(POSTGRES_DSN)" -verbose down 1

migrate-reset: ## Rollback ALL migrations (caution: drops all tables)
	migrate -path backend/migrations -database "$(POSTGRES_DSN)" down
