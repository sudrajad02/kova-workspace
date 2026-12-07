.PHONY: help sqlc codegen dev dev-api dev-worker dev-web test build-backend build-web sandbox-image

help:
	@echo "TodoFlow v2 Monorepo Commands:"
	@echo "  make sqlc           - Generate Go SQL code from apps/backend/db/queries"
	@echo "  make codegen        - Generate TypeScript types from contracts/openapi.yaml"
	@echo "  make dev            - Run API, Agent Worker, and Web UI together"
	@echo "  make dev-api        - Run Go API & MCP Server (apps/backend/cmd/api)"
	@echo "  make dev-worker     - Run Go Agent Worker (apps/backend/cmd/worker)"
	@echo "  make dev-web        - Run Vite Frontend (apps/web)"
	@echo "  make build-backend  - Build Go API & Worker binaries"
	@echo "  make build-web      - Build Vite frontend bundle"
	@echo "  make sandbox-image  - Build local Docker sandbox image (todoflow-sandbox:latest)"
	@echo "  make test           - Run backend Go tests and frontend lint/build"

sqlc:
	cd apps/backend && sqlc generate

codegen:
	cd apps/web && npm run codegen

dev:
	@bash -c 'trap "kill 0" EXIT; (cd apps/backend && go run ./cmd/api) & (cd apps/backend && go run ./cmd/worker) & (cd apps/web && npm run dev) & wait'

dev-api:
	cd apps/backend && go run ./cmd/api

dev-worker:
	cd apps/backend && go run ./cmd/worker

dev-web:
	cd apps/web && npm run dev

build-backend:
	cd apps/backend && go build ./cmd/api && go build ./cmd/worker

build-web:
	cd apps/web && npm run build

sandbox-image:
	docker build -t todoflow-sandbox:latest -f deploy/sandbox/Dockerfile .

test:
	cd apps/backend && go test -v ./...
	cd apps/web && npm run lint && npm run build
