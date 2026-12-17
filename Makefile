SHELL := /bin/bash
.DEFAULT_GOAL := help
SQLC_IMAGE := sqlc/sqlc:1.29.0

help: ## Show targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-14s\033[0m %s\n",$$1,$$2}'

env: ## Create .env from .env.example with a fresh encryption key
	@test -f .env && echo ".env already exists" || (sed "s|^AETHER_ENCRYPTION_KEY=.*|AETHER_ENCRYPTION_KEY=$$(openssl rand -base64 32)|" .env.example > .env && echo "wrote .env")

up: ## Start postgres
	docker compose up -d --wait postgres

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

cluster-up: ## Create the local Kind cluster with Argo CD (free, runs in Docker)
	./scripts/cluster-up.sh

cluster-down: ## Delete the local Kind cluster
	./scripts/cluster-down.sh

gitops-init: ## Copy the Helm chart into the GitOps repository
	./scripts/gitops-init.sh

argocd-ui: ## Argo CD UI on http://localhost:8081 (prints the admin password)
	@echo "user: admin  password: $$(kubectl --context kind-aether -n argocd get secret argocd-initial-admin-secret -o jsonpath='{.data.password}' | base64 -d)"
	kubectl --context kind-aether -n argocd port-forward svc/argocd-server 8081:80

monitoring-up: ## Install Prometheus and Grafana in the Kind cluster (free, ~1 GB more memory)
	./scripts/monitoring-up.sh

grafana-ui: ## Grafana on http://localhost:3001 (prints the admin password)
	@echo "user: admin  password: $$(kubectl --context kind-aether -n monitoring get secret grafana-admin -o jsonpath='{.data.admin-password}' | base64 -d)"
	kubectl --context kind-aether -n monitoring port-forward svc/kps-grafana 3001:80

tf-check: ## Check the AWS Terraform without an AWS account (fmt, validate, tflint, mocked plan)
	./scripts/terraform.sh fmt -recursive -check
	./scripts/terraform.sh init -backend=false -input=false > /dev/null
	./scripts/terraform.sh validate
	./scripts/terraform.sh lint
	./scripts/terraform.sh test

app-forward: ## Reach a deployed app on http://localhost:8082 (NS=aether-<slug>-<id>)
	kubectl --context kind-aether -n $(NS) port-forward svc/app 8082:80

chart-lint: ## Lint and render the app Helm chart
	helm lint infrastructure/helm/app --set image.repository=ghcr.io/x/y,image.tag=abc
	helm template t infrastructure/helm/app --namespace aether-t --set image.repository=ghcr.io/x/y,image.tag=abc > /dev/null

.PHONY: tf-check monitoring-up grafana-ui cluster-up cluster-down gitops-init argocd-ui app-forward chart-lint help env up up-all down reset migrate sqlc api web test test-backend test-web lint
