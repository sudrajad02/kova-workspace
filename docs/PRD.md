# Product Requirements Document (PRD) — TodoFlow v2

> **Versi:** 2.0.0  
> **Status:** Approved Architecture & Product Baseline  
> **Posisi Produk:** AI-Native Issue & Agent Workspace (Cloud Multi-Tenant SaaS)

---

## 1. Ringkasan Eksekutif & Visi Produk

TodoFlow v2 mentransformasi aplikasi personal todo lama menjadi **AI-Native Issue & Agent Workspace** berbasis Cloud Multi-Tenant SaaS. TodoFlow berfungsi sebagai pusat manajemen issue tim engineering yang terhubung dua arah (**Hybrid MCP + Agent Dispatch**) dengan AI Coding Agents:

1. **Sebagai MCP Server (Inbound)**: External AI coding agents milik developer (Cursor, Claude Code, Antigravity, Codex, dll.) dapat terhubung ke TodoFlow melalui **Streamable HTTP (`/mcp`)** untuk membaca konteks proyek/issue, memperbarui status, menulis komentar teknis, memecah sub-issue, dan menautkan Pull Request.
2. **Sebagai Hybrid Agent Orchestrator (Outbound)**: Developer dapat men-dispatch AI Coding Agent langsung dari Issue Detail atau otomatis saat issue masuk kolom **`Todo`** (`auto_dispatch_on_todo`). Mendukung dua mode eksekusi (**Hybrid**):
   - **Mode `local_worktree`**: Worker membuat branch & `git worktree` terisolasi pada repo lokal, menjalankan coding agent, memindahkan issue ke **`In Review`**, lalu developer bisa **View Diff**, **Merge Lokal** (→ `Done`), **Push & Create PR** ke GitHub, atau **Discard**.
   - **Mode `github_docker`**: Worker menjalankan **Docker sandbox container terisolasi**, melakukan clone repo GitHub, mengimplementasikan solusi pada branch baru, men-stream log secara real-time, lalu membuka **Pull Request** dan memindahkan issue ke status **`In Review`**.

---

## 2. Target Pengguna & Persona

| Persona | Kebutuhan Utama |
| :--- | :--- |
| **Solo Developer / Indie Hacker** | Ingin mencatat issue/spec fitur dengan rapi, klik "Run Agent" atau sambungkan Cursor/Claude Code via MCP, lalu cukup review PR di GitHub. |
| **Engineering Team / Startup** | Membutuhkan multi-user **Workspace** dengan RBAC, satu repo per **Project**, BYOK LLM keys terenkripsi per workspace, audit log eksekusi agent, serta review guardrail sebelum merge ke `main`. |
| **AI Coding Agent (First-Class Actor)** | Membutuhkan spesifikasi issue terstruktur (Markdown + Acceptance Criteria + Project Instructions), akses MCP yang cepat & ter-scope, serta kemampuan melaporkan progres dan PR link secara otomatis. |

---

## 3. Ruang Lingkup & Non-Goals

### In-Scope (v2.0)
- Multi-tenant **Workspace** dengan role (`owner`, `admin`, `member`).
- **Project** terhubung ke 1 repository GitHub (via GitHub App, dengan fallback PAT/OAuth untuk dev lokal).
- **Issue Management** berbasis Kanban 5 kolom (`Backlog`, `Todo`, `In Progress`, `In Review`, `Done`), prioritas, labels, sub-issues, acceptance criteria, dan komentar (`user` & `agent`).
- **Streamable HTTP MCP Server (`/mcp`)** dengan Personal API Keys (`tf_...`) dan short-lived Sandbox Run Tokens (`tfr_...`).
- **Pluggable Agent Runner & Hybrid SandboxProvider** (CLI coding agents: OpenCode, Claude Code, Codex, dan Mock) mendukung **Local Git Worktree (`local_worktree`)** dan **Docker Container Sandbox (`github_docker`)** secara hybrid (siap swap ke E2B/Daytona/Fly).
- **Live Agent Console** berbasis SSE (Server-Sent Events) + riwayat eksekusi (**Agent Runs Dashboard**).
- **Auto Branch + Pull Request** ke GitHub dengan guardrail wajib **Human-in-the-loop Review (`In Review`)**.
- **BYOK (Bring Your Own Key)** terenkripsi AES-256-GCM per workspace untuk LLM provider, dengan opsi platform fallback key.

### Non-Goals (Dikeluarkan dari v2.0)
- Personal calendar / personal reminder (halaman `Calendar` lama dihapus).
- Auto-merge otomatis ke `main`/`master` tanpa review manusia.
- Membuat LLM tool-calling loop internal dari nol untuk editing kode (menggunakan CLI coding agent engine melalui adapter `AgentRunner`).
- Billing/subscription payment gateway (disiapkan untuk fase pasca-MVP).

---

## 4. Hierarki Domain & State Machine

```text
User ──< WorkspaceMember >── Workspace
                                ├── WorkspaceSecrets (BYOK LLM Keys / Fallback Tokens)
                                ├── APIKeys (MCP Personal Access Keys: tf_...)
                                ├── GitHubInstallations (GitHub App / PAT Fallback)
                                └── Projects (1 Repo GitHub + Agent Instructions)
                                       └── Issues (KEY-1, KEY-2, ..., Parent/Sub-issues)
                                              ├── IssueComments (user / agent)
                                              └── AgentRuns (queued -> running -> PR)
                                                     └── AgentRunEvents (stdout/stderr/status/artifact)
```

### Issue Status Lifecycle
1. `backlog` — Ide atau issue belum dijadwalkan.
2. `todo` — Siap dikerjakan (oleh manusia atau AI Agent).
3. `in_progress` — Sedang dikerjakan (otomatis ter-set saat Agent Run dimulai).
4. `in_review` — Agent selesai dan **Pull Request** sudah terbuka di GitHub (menunggu review & merge manusia).
5. `done` — Issue selesai & PR telah di-merge / diverifikasi.

### Agent Run Lifecycle
`queued` → `provisioning` → `running` → (`succeeded` | `failed` | `cancelled`)

---

## 5. Persyaratan Fungsional (Functional Requirements)

### FR-1: Autentikasi & Manajemen Workspace
- **FR-1.1**: Registrasi & login dengan Email + Password (`bcrypt`), menerbitkan JWT Access Token + Refresh Token (dengan rotasi & revoke di DB).
- **FR-1.2**: Saat registrasi pertama, sistem otomatis membuat default personal Workspace untuk user.
- **FR-1.3**: User dapat membuat Workspace baru, berpindah Workspace aktif, dan mengelola anggota (`owner`, `admin`, `member`).
- **FR-1.4**: Seluruh resource (Project, Issue, Secret, API Key, Agent Run) wajib terisolasi ketat berdasarkan `workspace_id`.

### FR-2: Manajemen Project & Integrasi GitHub
- **FR-2.1**: User dapat membuat Project dengan key unik per workspace (contoh: `TF`, `API`), memilih **Execution Mode** (`hybrid`, `local_worktree`, `github_docker`), menghubungkan path repo lokal (`local_repo_path`) dan/atau 1 repo GitHub (`repo_owner/repo_name`, `default_branch`), memilih `default_runner`, menuliskan `agent_instructions`, serta mengaktifkan opsi `auto_dispatch_on_todo` (auto-run saat issue masuk kolom `Todo`).
- **FR-2.2**: Koneksi GitHub mendukung **GitHub App** (fine-grained per repo via short-lived installation token) dan **GitHub PAT Fallback** (`github_pat` di workspace secrets + endpoint verifikasi di Settings → GitHub).

### FR-3: Issue & Kanban Board
- **FR-3.1**: Setiap issue otomatis mendapatkan `issue_key` berurutan per project (contoh: `TF-1`, `TF-2`).
- **FR-3.2**: Kanban Board menampilkan 5 kolom status dengan drag-and-drop (`@hello-pangea/dnd`) yang langsung tersimpan ke backend (termasuk ordering `position`).
- **FR-3.3**: Issue Detail mendukung editor Markdown untuk deskripsi/spesifikasi, checklist `acceptance_criteria`, labels, priority (`low`, `medium`, `high`, `urgent`), parent/sub-issue, serta thread komentar yang membedakan badge **User** vs **AI Agent**.
- **FR-3.4**: Issue yang memiliki PR aktif menampilkan tautan branch (`todoflow/tf-42-...`) dan tombol langsung ke Pull Request GitHub.

### FR-4: Streamable HTTP MCP Server (`/mcp`)
- **FR-4.1**: Endpoint `/mcp` mengimplementasikan MCP Streamable HTTP specification.
- **FR-4.2**: Mendukung dua skema Bearer token:
  - **Personal API Key (`tf_...`)**: dibuat user di Settings → MCP, terikat ke workspace & scopes (`issues:read`, `issues:write`, `agents:run`).
  - **Scoped Run Token (`tfr_...`)**: JWT short-lived yang hanya memiliki izin terhadap 1 `issue_id` dan 1 `agent_run_id` saat sandbox berjalan.
- **FR-4.3**: Menyediakan MCP Tools:
  - `list_projects`, `list_issues`, `get_issue`, `create_issue`, `update_issue`, `add_issue_comment`, `attach_pr`, `trigger_agent_run`, `get_agent_run`.
- **FR-4.4**: Menyediakan MCP Resources:
  - `todoflow://projects/{id}/context`
  - `todoflow://issues/{issue_key}`
- **FR-4.5**: Halaman Settings menyediakan generator konfigurasi JSON siap-salin untuk Cursor, Claude Code, dan Antigravity.

### FR-5: Hybrid Sandbox Agent Execution, Live Console & Local Review
- **FR-5.1**: User dapat memicu Agent Run dari tombol **"Run Agent"** pada Issue Detail (dengan pilihan `runner_type`: `opencode`, `claude_code`, `codex`, `mock` dan `execution_mode`: `local_worktree` / `github_docker` untuk project `hybrid`), atau secara otomatis ketika issue baru dibuat / dipindahkan ke kolom **`Todo`** saat `auto_dispatch_on_todo` aktif.
- **FR-5.2**: Worker mengeksekusi agent dalam mode yang dipilih:
  1. Menyiapkan isolasi (`git worktree` pada `local_repo_path` atau `git clone` di Docker container) dengan branch baru `todoflow/<issue-key>-<slug>-<run>`.
  2. Menyuntikkan config MCP balik ke TodoFlow (`tfr_...`) dan LLM BYOK key.
  3. Menjalankan CLI coding agent dengan prompt konteks issue + acceptance criteria + `agent_instructions`.
  4. Men-stream log ter-redact secara real-time ke Frontend melalui SSE (`GET /api/v1/workspaces/:workspaceId/agent-runs/:runId/stream`).
  5. Melakukan auto-commit perubahan jika ada dan memindahkan status issue ke **`in_review`**:
     - Pada **`github_docker`**: `git push` branch baru, membuat **Pull Request** di GitHub, menautkan PR ke issue, dan menghapus container sandbox.
     - Pada **`local_worktree`**: mempertahankan worktree untuk review lokal (`View Diff`), lalu user dapat memilih **Merge Local** (→ `done`), **Push & Create PR** ke GitHub, atau **Discard** worktree.
- **FR-5.3**: User dapat membatalkan (`Cancel`) run yang sedang queued/berjalan; worker menghentikan process group / menghancurkan container.
- **FR-5.4**: Halaman **Agent Runs** menampilkan seluruh riwayat eksekusi lintas project beserta filter status, badge mode & runner, link PR, dan Live SSE Console.

### FR-6: Keamanan Secret & BYOK
- **FR-6.1**: User dapat menyimpan API Key LLM (`anthropic`, `openai`, `google`) di level Workspace.
- **FR-6.2**: Seluruh secret dienkripsi di database menggunakan **AES-256-GCM** dengan master encryption key dari environment variable; API hanya mengembalikan `key_hint` (4 karakter terakhir), tidak pernah plaintext.

---

## 6. Persyaratan Non-Fungsional (Non-Functional Requirements)

- **Keamanan Sandbox**:
  - Container berjalan sebagai non-root user dengan batas CPU, RAM, disk, dan hard timeout (default 20 menit).
  - Secret redaction wajib diterapkan pada seluruh stream stdout/stderr sebelum dikirim ke Redis/DB/SSE.
  - Tidak ada push langsung ke default branch (`main`/`master`).
- **Performa & Efisiensi**:
  - Backend Go (`cmd/api` & `cmd/worker`) terpisah agar dapat di-scale independen.
  - Query database menggunakan `pgx/v5` + `sqlc` (zero reflection/ORM overhead, compile-time SQL type safety).
  - Frontend menggunakan **MUI v9** (komponen interaktif & theme) dipadukan dengan **Tailwind CSS v4** (layout & utility styling) secara bersih lewat CSS Cascade Layers (`enableCssLayer` + `@layer theme, base, mui, components, utilities;`) serta caching & optimistic updates via **TanStack Query**.
- **Type Safety Lintas Bahasa**:
  - Kontrak REST API didefinisikan di `contracts/openapi.yaml` dan di-generate otomatis menjadi TypeScript types di `apps/web/src/shared/api/schema.d.ts`.
- **Observability**:
  - Structured JSON logging (`slog`) di Go, correlation `X-Request-ID`, serta endpoint `/healthz` dan `/readyz` (cek PostgreSQL & Redis).

---

## 7. Peta Halaman & Alur UX (Frontend MUI v9)

| Route | Halaman | Fungsi Utama |
| :--- | :--- | :--- |
| `/login`, `/signup` | Auth Pages | Login & pendaftaran akun dengan validasi form MUI. |
| `/app` | Redirect | Mengarahkan ke workspace & project aktif terakhir. |
| `/app/w/:workspaceSlug/projects` | Projects Overview | Daftar project, status koneksi repo GitHub, buat project baru. |
| `/app/w/:workspaceSlug/p/:projectKey/board` | Kanban Board | Board 5 kolom (`Backlog` → `Done`), filter priority/label/search, quick-create issue, drag-and-drop. |
| `/app/w/:workspaceSlug/p/:projectKey/issues/:issueKey` | Issue Detail + Agent Console | Edit spec Markdown, acceptance criteria, sub-issues, comments, tombol **Run/Cancel Agent**, Live SSE Console, PR card. |
| `/app/w/:workspaceSlug/runs` | Agent Runs Dashboard | Monitoring semua agent run (running/succeeded/failed), durasi, link issue & PR, log replay. |
| `/app/w/:workspaceSlug/settings` | Workspace Settings | Tab: **General & Members**, **MCP & API Keys** (snippet config), **LLM Keys (BYOK)**, **GitHub Integration**. |

---

## 8. Kriteria Penerimaan Global (Definition of Done)

1. Monorepo terhubung ke PostgreSQL & Redis eksternal/lokal via `.env` dan berjalan dengan `make dev-api` + `make dev-web` dari root repo.
2. External MCP client dapat terhubung ke `POST /mcp` dengan `tf_...`, membuat/membaca/memperbarui issue, dan perubahan langsung terlihat di Web UI.
3. Klik **"Run Agent"** (atau auto-dispatch saat masuk **`Todo`**) berhasil menjalankan agent di `local_worktree` maupun container `github_docker`, men-stream log secara live ke browser, menghasilkan branch/diff lokal atau PR di GitHub, memindahkan issue ke `In Review`, dan membersihkan resource setelah selesai.
4. Seluruh unit/integration test backend (`go test ./...`) dan build frontend (`npm run build`) lulus tanpa error.
