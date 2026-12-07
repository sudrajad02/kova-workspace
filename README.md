# TodoFlow v2 — AI-Native Issue & Agent Workspace

Polyglot monorepo (**Go Backend + React/MUI v9 + Tailwind CSS v4 Frontend**) untuk manajemen issue berbasis Workspace/Project yang terhubung langsung ke AI Coding Agents melalui **Model Context Protocol (Streamable HTTP `/mcp`)** dan eksekusi agent di sandbox terisolasi.

Dokumentasi utama:
- [Product Requirements Document](docs/PRD.md)
- [Engineering Architecture & Implementation Plan](docs/PLAN.md)
- [OpenAPI Contract](contracts/openapi.yaml)

## Prasyarat Lokal

Pastikan **PostgreSQL** dan **Redis** sudah terpasang dan berjalan di lokal (atau sesuaikan `DATABASE_URL` & `REDIS_URL` di `.env`).

## Quick Start

```bash
cp .env.example .env
# sesuaikan DATABASE_URL & REDIS_URL dengan PostgreSQL & Redis lokalmu
make dev
# atau jalankan terpisah:
# make dev-api
# make dev-worker
# make dev-web
```

> Untuk mode `github_docker`, jalankan `make sandbox-image` sekali terlebih dahulu agar image `todoflow-sandbox:latest` tersedia di Docker lokal. Mode `local_worktree` dapat langsung dipakai pada repo lokal di dalam `LOCAL_REPO_ALLOWED_ROOTS`.

- Web App: http://localhost:5173
- REST API: http://localhost:8080/api/v1
- MCP Server (Streamable HTTP): http://localhost:8080/mcp
