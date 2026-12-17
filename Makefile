SHELL := /bin/bash
.DEFAULT_GOAL := help
SQLC_IMAGE := sqlc/sqlc:1.29.0

help: ## Show targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-14s\033[0m %s\n",$$1,$$2}'

env: ## Create .env from .env.example with a fresh encryption key
	@test -f .env && echo ".env already exists" || (sed "s|^AETHER_ENCRYPTION_KEY=.*|AETHER_ENCRYPTION_KEY=$$(openssl rand -base64 32)|" .env.example > .env && echo "wrote .env")

up: ## Start postgres + redis
	docker compose up -d --wait postgres redis

up-all: ## Build and start the full stack in containers
	docker compose --profile app up -d --build --wait

down: ## Stop containers (keeps data)
	docker compose --profile app down

reset: ## Stop containers and delete volumes
	docker compose --profile app down -v

migrate: ## Apply database migrations
	cd backend && set -a && source ../.env && set +a && go run ./cmd/migrate up

sqlc: ## Regenerate Go code from SQL
	docker run --rm -v "$(CURDIR)/backend":/src -w /src $(SQLC_IMAGE) generate

api: ## Run the API on the host
	cd backend && set -a && source ../.env && set +a && go run ./cmd/api

worker: ## Run the background worker on the host
	cd backend && set -a && source ../.env && set +a && go run ./cmd/worker

web: ## Run the Next.js dev server
	cd apps/web && pnpm dev

test: test-backend test-web ## Run all tests

test-backend: ## Go unit + integration tests (needs `make up`)
	cd backend && set -a && source ../.env && set +a && go test -race -count=1 ./...

test-web: ## Frontend component tests
	cd apps/web && pnpm test

lint: ## Static checks
	cd backend && go vet ./...
	cd apps/web && pnpm lint && pnpm typecheck

.PHONY: help env up up-all down reset migrate sqlc api worker web test test-backend test-web lint
