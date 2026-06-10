DATABASE_URL ?= postgres://app_user:securepassword@localhost:5432/course_service?sslmode=disable
ADDR ?= :8080

.PHONY: help db-up db-down generate run build test test-unit test-integration tidy fmt vet tools

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "}{printf "  %-18s %s\n", $$1, $$2}'

tools: ## Install the oapi-codegen code generator
	go install github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@latest

db-up: ## Start the local PostgreSQL container (creates the non-superuser app_user)
	docker compose up -d

db-down: ## Stop and remove the local PostgreSQL container and volume
	docker compose down -v

generate: ## Regenerate internal/api/api.gen.go from openapi.yaml (also validates the spec)
	oapi-codegen --config oapi-codegen.yaml openapi.yaml

diagrams: ## Re-render docs/diagrams/*.mmd to SVG (needs Node; downloads a headless browser on first run)
	@for f in docs/diagrams/*.mmd; do \
		echo "rendering $$f"; \
		npx -y @mermaid-js/mermaid-cli -i "$$f" -o "$${f%.mmd}.svg" -b white; \
	done

run: ## Run the API server (auto-migrates; serves Swagger UI at /docs)
	DATABASE_URL="$(DATABASE_URL)" ADDR="$(ADDR)" go run ./cmd/server

seed: ## Load sample providers, courses, chapters, lessons and videos (idempotent)
	DATABASE_URL="$(DATABASE_URL)" go run ./cmd/seed

build: ## Build the server binary into ./bin
	go build -o bin/server ./cmd/server

test-unit: ## Run the unit tests that need no database
	go test ./internal/domain/...

test-integration: ## Run the database-backed integration tests
	DATABASE_URL="$(DATABASE_URL)" go test ./internal/store/...

test: ## Run the whole test suite (integration tests skip without a database)
	DATABASE_URL="$(DATABASE_URL)" go test ./...

tidy: ## Sync go.mod/go.sum
	go mod tidy

fmt: ## Format the hand-written code
	gofmt -w cmd internal/api/router.go internal/api/server.go internal/api/convert.go internal/domain internal/store internal/tenant

vet: ## Run go vet
	go vet ./...
