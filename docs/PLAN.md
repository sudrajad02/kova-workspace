# Engineering Architecture & Implementation Plan — TodoFlow v2

> Dokumen ini adalah panduan teknis operasional untuk pengerjaan TodoFlow v2 berdasarkan [PRD.md](./PRD.md). Setiap milestone dirancang agar bisa dibangun, dijalankan, dan diverifikasi secara independen.

---

## 1. Struktur Monorepo & Konvensi Kode

```text
todo_flow/
├── .gitignore
├── .env.example                    # Template env terpusat (DB, Redis, JWT, AES Master Key, GitHub App)
├── Makefile                        # Entrypoint standar semua operasi dev/build/test/codegen
├── README.md
│
├── docs/
│   ├── PRD.md                      # Product Requirements Document
│   └── PLAN.md                     # Dokumen ini (Engineering Plan & Checklist)
│
├── contracts/
│   └── openapi.yaml                # Single source of truth kontrak REST API v1
│
├── deploy/
│   ├── backend.Dockerfile          # Multi-stage build menghasilkan binary /api dan /worker
│   ├── web.Dockerfile              # Multi-stage Vite build + Nginx SPA
│   └── sandbox/
│       └── Dockerfile              # Base image container agent (non-root, git, node/go/python, CLI agents)
│
├── apps/
│   ├── backend/                    # 1 Go Module (go 1.26, module todoflow/backend)
│   │   ├── go.mod
│   │   ├── go.sum
│   │   ├── sqlc.yaml
│   │   ├── cmd/
│   │   │   ├── api/                # Entrypoint HTTP: Gin REST /api/v1 + MCP /mcp + SSE
│   │   │   └── worker/             # Entrypoint Asynq Worker: Sandbox Agent Orchestrator
│   │   ├── db/
│   │   │   ├── migrations/         # PostgreSQL SQL migrations (golang-migrate + embed.FS)
│   │   │   └── queries/            # File *.sql per domain untuk sqlc
│   │   └── internal/
│   │       ├── config/             # Env loader + strict validation
│   │       ├── platform/
│   │       │   ├── db/             # pgxpool, migrator, sqlc generated package `sqlcgen`
│   │       │   ├── redis/          # go-redis client, asynq client/server, SSE pubsub broker
│   │       │   ├── crypto/         # AES-256-GCM encrypt/decrypt + SHA-256 token hashing + UUIDv7
│   │       │   ├── response/       # Unified JSON envelope & domain error -> HTTP status mapping
│   │       │   └── middleware/     # RequestID, slog logger, CORS, JWT Auth, API Key Auth, Workspace RBAC
│   │       ├── auth/               # Register, Login, Refresh rotation, Logout, Me
│   │       ├── workspace/          # Workspace CRUD, Members RBAC, Encrypted BYOK Secrets
│   │       ├── apikey/             # Personal Access Keys (tf_...) & Scoped Run Tokens (tfr_...)
│   │       ├── project/            # Project CRUD, GitHub & local repo binding, execution_mode, auto_dispatch
│   │       ├── issue/              # Issue CRUD, status transition, drag position, comments, auto-dispatch hook
│   │       ├── agentrun/           # AgentRun service, Asynq enqueue, SSE stream, cancel & local review APIs
│   │       ├── mcpserver/          # Streamable HTTP MCP server + tool/resource handlers
│   │       ├── gitops/             # Safe git worktree validation, diff, local merge, push & cleanup
│   │       ├── github/             # HybridGitProvider (GitHub App + PAT fallback) + /github/verify
│   │       └── orchestrator/       # Executor + LocalWorktreeProvider + DockerSandboxProvider + Runners + Redactor
│   │
│   └── web/                        # React 19 + Vite 8 + TypeScript + MUI v9 + Tailwind CSS v4
│       ├── package.json
│       ├── tsconfig.json
│       ├── vite.config.ts
│       ├── index.html
│       ├── public/                 # Aset SVG & favicon hasil migrasi dari todoflow_fe/public
│       └── src/
│           ├── main.tsx
│           ├── index.css           # Tailwind CSS v4 (@import "tailwindcss"; + CSS layer order untuk MUI)
│           ├── app/
│           │   ├── router.tsx      # React Router v7 + ProtectedRoute
│           │   ├── theme.ts        # Unified MUI v9 theme (tipografi, palette, komponen)
│           │   └── providers.tsx   # StyledEngineProvider(enableCssLayer) + ThemeProvider + QueryClientProvider + AuthProvider
│           ├── shared/
│           │   ├── api/
│           │   │   ├── client.ts   # Axios instance + auto refresh token interceptor
│           │   │   └── schema.d.ts # AUTO-GENERATED dari contracts/openapi.yaml (jangan edit manual)
│           │   ├── components/     # AppShell (Sidebar, Topbar), StatusChip, PriorityBadge, EmptyState
│           │   └── hooks/          # useSSE, useActiveWorkspace
│           └── features/
│               ├── auth/           # LoginPage, SignupPage, auth hooks & api
│               ├── workspaces/     # WorkspaceSwitcher, CreateWorkspaceDialog
│               ├── projects/       # ProjectsPage, CreateProjectDialog, ConnectRepoDialog
│               ├── board/          # BoardPage (5 kolom DnD), BoardColumn, IssueCard, FilterBar
│               ├── issues/         # IssueDetailPage, SpecEditor, CommentsThread, RunAgentButton
│               ├── agent-runs/     # AgentRunsPage, LiveLogConsole (SSE), LocalRunReviewPanel
│               └── settings/       # SettingsPage (Members, MCP Keys + Snippets, BYOK Secrets, GitHub)
```

### Aturan Kode & Kualitas
1. **Go Backend**:
   - Arsitektur per modul domain: `handler.go` (HTTP binding/validation) → `service.go` (business logic & authorization) → `sqlcgen.Querier` (data access).
   - Tidak ada SQL mentah tersebar di service/handler; semua query didefinisikan di `db/queries/*.sql` dan di-generate via `sqlc`.
   - Tidak ada secret/token dicetak ke log; gunakan `slog` terstruktur.
   - Seluruh error domain didefinisikan terpusat dan dipetakan konsisten ke status HTTP (`400`, `401`, `403`, `404`, `409`, `422`, `500`).
2. **React Frontend**:
   - **MUI v9 + Tailwind CSS v4**: gunakan **MUI v9** (`@mui/material`, `@mui/icons-material`) untuk komponen UI interaktif & theme token, dan **Tailwind CSS v4** (`@tailwindcss/vite`) untuk layout, spacing, responsive grid, dan utility styling.
   - Integrasi bersih tanpa bentrok specificity: aktifkan `StyledEngineProvider enableCssLayer` di `providers.tsx` dan deklarasikan urutan layer `@layer theme, base, mui, components, utilities;` di `src/index.css` agar utility class Tailwind selalu menang secara bersih atas default style MUI tanpa `!important`.
   - Semua server state dikelola lewat **TanStack Query** (`useQuery`, `useMutation`, query key factory per feature, optimistic update pada drag-and-drop Kanban).
   - Semua tipe request/response API mengimpor dari `shared/api/schema.d.ts` hasil OpenAPI codegen.
3. **Kontrak & Sinkronisasi**:
   - Setiap perubahan endpoint REST wajib diperbarui di `contracts/openapi.yaml` lalu jalankan `make codegen`.

---

## 2. Kontrak Interface Inti Backend Go

### A. `SandboxProvider` (`internal/orchestrator/sandbox.go`)
```go
type SandboxSpec struct {
    RunID        string
    Image        string
    Env          map[string]string
    CPULimitNano int64
    MemoryBytes  int64
    Timeout      time.Duration
    WorkDir      string
}

type SandboxProvider interface {
    Name() string
    Provision(ctx context.Context, spec SandboxSpec) (SandboxHandle, error)
    Exec(ctx context.Context, handle SandboxHandle, cmd []string, sink LogSink) (ExecResult, error)
    Destroy(ctx context.Context, handle SandboxHandle) error
}
```

### B. `AgentRunner` (`internal/orchestrator/runner.go`)
```go
type RunnerInput struct {
    IssueKey     string
    Prompt       string
    MCPEndpoint  string
    MCPRunToken  string
    Model        string
    LLMProvider  string
    LLMAPIKey    string
    RepoDir      string
}

type AgentRunner interface {
    Name() string // "opencode" | "claude_code" | "codex" | "mock"
    BuildEnv(in RunnerInput) map[string]string
    BuildCommand(in RunnerInput) []string
}
```

### C. `GitProvider` (`internal/github/provider.go`)
```go
type GitProvider interface {
    GetCloneToken(ctx context.Context, installation Installation) (string, error)
    ListRepositories(ctx context.Context, installation Installation) ([]Repository, error)
    CreatePullRequest(ctx context.Context, installation Installation, req CreatePRRequest) (PRResult, error)
}
```

---

## 3. Perintah Root `Makefile`

| Perintah | Fungsi |
| :--- | :--- |
| `make sqlc` | Generate Go SQL code from `apps/backend/db/queries`. |
| `make codegen` | Generate TypeScript types `apps/web/src/shared/api/schema.d.ts` dari `contracts/openapi.yaml`. |
| `make dev-api` | Menjalankan `cmd/api` secara lokal (auto-migrate PostgreSQL saat startup). |
| `make dev-worker` | Menjalankan `cmd/worker` secara lokal. |
| `make dev-web` | Menjalankan Vite dev server untuk `apps/web`. |
| `make build-backend` | Build binary Go `api` & `worker`. |
| `make build-web` | Build bundle produksi `apps/web`. |
| `make test` | Menjalankan `go test ./...` dan lint/typecheck/build frontend. |
| `make sandbox-image` | Build Docker image sandbox lokal (`todoflow-sandbox:latest`, Milestone 2). |

---

## 4. Checklist Implementasi Bertahap

### Milestone 1 — Monorepo Foundation, Core Domain, MUI v9 UI & MCP Server (`/mcp`)

#### Fase 1.1: Monorepo Scaffold & Konfigurasi
- [x] Inisialisasi Git di root `/home/angg/Projects/Fullstack/todo_flow` + buat `.gitignore` & `.env.example`.
- [x] Konfigurasikan `DATABASE_URL` & `REDIS_URL` via `.env` agar terhubung ke PostgreSQL & Redis yang dikelola terpisah oleh user.
- [x] Buat `Makefile` root dengan target standar (`sqlc`, `codegen`, `dev-*`, `build-*`, `test`).
- [x] Siapkan struktur direktori `apps/backend`, `apps/web`, `contracts/`.
- [x] Migrasi aset & file reusable dari `todoflow_be/` dan `todoflow_fe/`, lalu bersihkan folder lama.

#### Fase 1.2: Database Schema & `sqlc` (`apps/backend/db/`)
- [x] Buat migrasi `000001_init_core.up.sql` & `.down.sql` untuk tabel:
  - `users`, `refresh_tokens`
  - `workspaces`, `workspace_members`, `workspace_secrets`, `api_keys`
  - `github_installations`, `projects`
  - `issues`, `issue_comments`
  - `agent_runs`, `agent_run_events`
- [x] Tulis query SQL terstruktur di `db/queries/` (`users.sql`, `workspaces.sql`, `apikeys.sql`, `projects.sql`, `issues.sql`, `agent_runs.sql`).
- [x] Konfigurasi `sqlc.yaml` dan generate `internal/platform/db/sqlcgen`.

#### Fase 1.3: OpenAPI Contract & Codegen
- [x] Tulis `contracts/openapi.yaml` mencakup seluruh endpoint `/api/v1/*` (Auth, Workspaces, Members, Secrets, API Keys, Projects, Issues, Comments, Agent Runs).
- [x] Setup `openapi-typescript` di `apps/web` untuk menghasilkan `src/shared/api/schema.d.ts`.

#### Fase 1.4: Go Core Backend (`cmd/api`)
- [x] Platform layer: `config` (strict validation termasuk `ENCRYPTION_KEY_BASE64`, `JWT_SECRET`, `DATABASE_URL`, `REDIS_URL`), `pgxpool` + auto-migrate, Redis client, AES-256-GCM crypto helper, UUIDv7 helper, response envelope, dan middleware (`CORS`, `RequestID`, `JWTAuth`, `WorkspaceRBAC`).
- [x] Module `auth`: Register (auto-create default workspace), Login, Refresh Token rotation, Logout, `GET /me`.
- [x] Module `workspace`: Workspace CRUD, Members list/role, BYOK Secrets vault (create/list-with-hint/delete).
- [x] Module `apikey`: Generate Personal Access Key (`tf_live_...`, tampilkan plaintext sekali saat dibuat), list, revoke, serta generator/verifier short-lived Run Token (`tfr_...`).
- [x] Module `project`: Project CRUD per workspace, konfig repo GitHub & `agent_instructions`, atomic `issue_seq`.
- [x] Module `issue`: Issue CRUD, filter, reorder/status transition (`backlog` → `done`), sub-issues, comments (`user`/`agent`).
- [x] Module `agentrun` (foundation): List/Get runs & endpoint trigger run (enqueue ke Redis Asynq).

#### Fase 1.5: Streamable HTTP MCP Server (`/mcp`)
- [x] Integrasikan official Go MCP SDK (`github.com/modelcontextprotocol/go-sdk`) dengan Streamable HTTP transport di `/mcp`.
- [x] Pasang dual-token auth middleware (`tf_...` PAT & `tfr_...` scoped Run Token).
- [x] Implementasi seluruh MCP Tools: `list_projects`, `list_issues`, `get_issue`, `create_issue`, `update_issue`, `add_issue_comment`, `attach_pr`, `trigger_agent_run`, `get_agent_run`.
- [x] Implementasi MCP Resources: `todoflow://projects/{id}/context` dan `todoflow://issues/{issue_key}`.
- [x] Tulis unit & integration tests untuk auth, crypto, issue service, dan MCP tool calls.

#### Fase 1.6: Frontend Redesign (`apps/web` — MUI v9 + Tailwind CSS v4 + TanStack Query)
- [x] Hapus `react-big-calendar`, `seed.ts`, dan halaman `Calendar`; rapikan konfigurasi **Tailwind CSS v4** (`@tailwindcss/vite`, hapus konfigurasi PostCSS/autoprefixer lama yang tidak diperlukan) + integrasi CSS layer (`enableCssLayer`) dengan **MUI v9**.
- [x] Konfigurasi `theme.ts` MUI v9 (palette modern developer tool, typography, clean surfaces) + `index.css` Tailwind v4 theme tokens + `QueryClientProvider`.
- [x] Bangun `shared/api/client.ts` (Axios + automatic JWT refresh queue) terhubung ke `schema.d.ts`.
- [x] Bangun `AppShell` (Sidebar dengan Workspace switcher, Project nav, Agent Runs, Settings; Topbar).
- [x] Bangun fitur:
  - `features/auth`: Login & Signup terhubung ke `/api/v1/auth/*`.
  - `features/projects`: Daftar & pembuatan Project + konfigurasi repo & `agent_instructions`.
  - `features/board`: Kanban 5 kolom (`Backlog`, `Todo`, `In Progress`, `In Review`, `Done`) dengan drag-and-drop optimistic update.
  - `features/issues`: Issue Detail (Markdown spec, acceptance criteria, sub-issues, comments thread, PR status card, tombol Run Agent).
  - `features/settings`: Tab MCP API Keys (dengan snippet JSON siap-copy untuk Cursor, Claude Code, Antigravity), BYOK LLM Keys, dan Workspace Members.

#### Verifikasi Milestone 1
- [x] Auto-migrate embedded PostgreSQL di `cmd/api` berjalan bersih tanpa error.
- [x] `go test ./...` di `apps/backend` 100% pass.
- [x] `make codegen && npm run build` di `apps/web` pass tanpa TypeScript/ESLint error.
- [x] Smoke test MCP: panggil `POST /mcp` (`initialize`, `tools/list`, `tools/call` `create_issue`) menggunakan `tf_...` API Key dan pastikan issue langsung muncul di Kanban Board UI.

---

### Milestone 2 — Hybrid Agent Harness (`local_worktree` + `github_docker`), Live SSE & Local Review

#### Fase 2.0: Schema, Config & OpenAPI Hybrid
- [x] Tambah migrasi `000002_hybrid_agent_harness.up.sql` & `.down.sql` (`projects`: `execution_mode`, `local_repo_path`, `auto_dispatch_on_todo`; `agent_runs`: `worktree_path`, `diff_summary`, `base_commit_sha`, `head_commit_sha`, constraint `sandbox_provider`).
- [x] Perbarui query `sqlc`, DTO backend, `config.go` (`LOCAL_REPO_ALLOWED_ROOTS`, `WORKTREE_BASE_DIR`, `MCP_SANDBOX_URL`, `SANDBOX_*`, `GITHUB_APP_*`), `contracts/openapi.yaml`, dan `make codegen`.

#### Fase 2.1: GitHub Integration (`internal/github`)
- [x] Implementasi `HybridGitProvider` mendukung `GitHubAppProvider` (JWT App signing + Installation Access Token + list repos + create PR) dan `GitHubPATProvider` (workspace secret `github_pat`).
- [x] Endpoint `POST /api/v1/workspaces/:workspaceId/github/verify` & tab **GitHub** di Settings untuk memverifikasi akses repository.

#### Fase 2.2: Sandbox Image, Local Worktree & Worker Orchestrator (`cmd/worker`, `internal/gitops`, `internal/orchestrator`)
- [x] Buat `deploy/sandbox/Dockerfile` (non-root user `agent`, `git`, `ca-certificates`, runtime dasar, CLI coding agents) + target `make sandbox-image`.
- [x] Implementasi `LocalWorktreeProvider` (validasi whitelist `LOCAL_REPO_ALLOWED_ROOTS`, isolasi `git worktree`, process-group kill saat cancel, serta helper `gitops`: diff, merge lokal, push, cleanup).
- [x] Implementasi `DockerSandboxProvider` (Docker CLI container isolation dengan CPU/RAM limit, `--cap-drop=ALL`, `host.docker.internal`, streaming stdout/stderr, hard timeout, guaranteed cleanup `Destroy`).
- [x] Implementasi `Redactor` (masking BYOK LLM key, GitHub token, dan MCP run token beserta varian URL-encoded sebelum emit log).
- [x] Implementasi `AgentRunner` adapters: `OpenCodeRunner`, `ClaudeCodeRunner`, `CodexRunner`, dan `MockRunner` (untuk CI/testing).
- [x] Implementasi `cmd/worker` & `orchestrator.Executor` menjalankan full lifecycle hybrid (`provisioning` → `running` → auto-commit & diff capture → local review / GitHub PR → `in_review` → `succeeded`), plus hook `auto_dispatch_on_todo` di `issue.Service`.

#### Fase 2.3: Live SSE Log Stream, Cancel & Local Review UI
- [x] Endpoint `GET /api/v1/workspaces/:workspaceId/agent-runs/:runId/stream` (SSE) di `cmd/api`: replay dari `agent_run_events` lalu subscribe live ke Redis Pub/Sub hingga event terminal.
- [x] Endpoint `POST /cancel`, `GET /diff`, `POST /promote-pr`, `POST /merge-local`, dan `POST /cleanup`.
- [x] Bangun UI di `apps/web`:
  - `LiveLogConsole` (SSE fetch streaming, auto-scroll terminal UI, badge status live, tombol **Cancel**).
  - `LocalRunReviewPanel` (tampilan `diff_summary`, modal **View Diff**, **Merge Local**, **Push & Create PR**, **Discard**).
  - `ProjectsPage` (konfigurasi `execution_mode`, `local_repo_path`, toggle `auto_dispatch_on_todo`), `IssueDetailDrawer` (selector mode hybrid + inline console + review card), `AgentRunsPage`, dan tab **GitHub** di `SettingsPage`.

#### Verifikasi Milestone 2
- [x] Automated test `orchestrator` (`MockRunner` + temp git repo + PostgreSQL + Redis) & `github` (`httptest`) memverifikasi secret redaction, isolasi worktree, `auto_dispatch_on_todo`, state transition ke `in_review`, SSE replay, `GetDiff`, `MergeLocal`, dan cancellation.
- [ ] Verifikasi manual end-to-end dengan `make sandbox-image` + `DockerSandboxProvider` terhadap repository GitHub nyata (klik **Run Agent** mode `github_docker` → live log → branch & PR terbuka di GitHub → issue berpindah ke **`In Review`** → container terhapus bersih).

---

### Milestone 3 — Production SaaS Hardening (Pasca-MVP)
- [ ] Tambah Cloud Sandbox adapter (`E2BProvider` / `DaytonaProvider` / `FlyMachinesProvider`) mengimplementasikan `SandboxProvider`.
- [ ] Tambah GitHub Webhook receiver (`pull_request.closed` + `merged == true` → otomatis ubah status issue ke `done`).
- [ ] Tambah OAuth 2.1 MCP Authorization flow.
- [ ] Tambah token/duration usage metering & rate limiting per workspace.
