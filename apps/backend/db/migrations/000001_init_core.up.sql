-- TodoFlow v2 Core Schema (PostgreSQL 17)

CREATE TABLE users (
    id            UUID         PRIMARY KEY,
    full_name     VARCHAR(120) NOT NULL,
    email         VARCHAR(255) NOT NULL UNIQUE,
    password_hash TEXT         NOT NULL,
    avatar_url    TEXT         NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE TABLE refresh_tokens (
    id         UUID        PRIMARY KEY,
    user_id    UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash VARCHAR(64) NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_refresh_tokens_user ON refresh_tokens(user_id);

CREATE TABLE workspaces (
    id         UUID         PRIMARY KEY,
    name       VARCHAR(120) NOT NULL,
    slug       VARCHAR(120) NOT NULL UNIQUE,
    owner_id   UUID         NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE TABLE workspace_members (
    workspace_id UUID        NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id      UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role         VARCHAR(20) NOT NULL CHECK (role IN ('owner', 'admin', 'member')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (workspace_id, user_id)
);
CREATE INDEX idx_workspace_members_user ON workspace_members(user_id);

CREATE TABLE workspace_secrets (
    id              UUID         PRIMARY KEY,
    workspace_id    UUID         NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    provider        VARCHAR(40)  NOT NULL CHECK (provider IN ('anthropic', 'openai', 'google', 'github_pat')),
    label           VARCHAR(120) NOT NULL,
    encrypted_value BYTEA        NOT NULL,
    key_hint        VARCHAR(16)  NOT NULL,
    created_by      UUID         NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, provider, label)
);
CREATE INDEX idx_workspace_secrets_ws ON workspace_secrets(workspace_id);

CREATE TABLE api_keys (
    id           UUID         PRIMARY KEY,
    workspace_id UUID         NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id      UUID         NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name         VARCHAR(120) NOT NULL,
    key_prefix   VARCHAR(24)  NOT NULL,
    key_hash     VARCHAR(64)  NOT NULL UNIQUE,
    scopes       TEXT[]       NOT NULL DEFAULT ARRAY['issues:read','issues:write','agents:run'],
    last_used_at TIMESTAMPTZ,
    expires_at   TIMESTAMPTZ,
    revoked_at   TIMESTAMPTZ,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_api_keys_workspace ON api_keys(workspace_id);

CREATE TABLE github_installations (
    id              UUID         PRIMARY KEY,
    workspace_id    UUID         NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    installation_id BIGINT,
    account_login   VARCHAR(120) NOT NULL,
    auth_mode       VARCHAR(20)  NOT NULL CHECK (auth_mode IN ('github_app', 'pat_fallback')),
    encrypted_token BYTEA,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_github_installations_ws ON github_installations(workspace_id);

CREATE TABLE projects (
    id                     UUID         PRIMARY KEY,
    workspace_id           UUID         NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    key                    VARCHAR(16)  NOT NULL,
    name                   VARCHAR(120) NOT NULL,
    description            TEXT         NOT NULL DEFAULT '',
    github_installation_id UUID         REFERENCES github_installations(id) ON DELETE SET NULL,
    repo_owner             VARCHAR(120) NOT NULL DEFAULT '',
    repo_name              VARCHAR(120) NOT NULL DEFAULT '',
    default_branch         VARCHAR(120) NOT NULL DEFAULT 'main',
    default_runner         VARCHAR(32)  NOT NULL DEFAULT 'opencode' CHECK (default_runner IN ('opencode', 'claude_code', 'codex', 'mock')),
    agent_instructions     TEXT         NOT NULL DEFAULT '',
    issue_seq              INTEGER      NOT NULL DEFAULT 0,
    created_at             TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at             TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, key)
);
CREATE INDEX idx_projects_workspace ON projects(workspace_id);

CREATE TABLE issues (
    id                  UUID             PRIMARY KEY,
    workspace_id        UUID             NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    project_id          UUID             NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    parent_issue_id     UUID             REFERENCES issues(id) ON DELETE SET NULL,
    issue_key           VARCHAR(32)      NOT NULL,
    title               VARCHAR(255)     NOT NULL,
    description         TEXT             NOT NULL DEFAULT '',
    acceptance_criteria JSONB            NOT NULL DEFAULT '[]'::jsonb,
    status              VARCHAR(24)      NOT NULL DEFAULT 'todo' CHECK (status IN ('backlog', 'todo', 'in_progress', 'in_review', 'done')),
    priority            VARCHAR(16)      NOT NULL DEFAULT 'medium' CHECK (priority IN ('low', 'medium', 'high', 'urgent')),
    labels              TEXT[]           NOT NULL DEFAULT ARRAY[]::TEXT[],
    position            DOUBLE PRECISION NOT NULL DEFAULT 1000,
    assignee_id         UUID             REFERENCES users(id) ON DELETE SET NULL,
    pr_url              TEXT             NOT NULL DEFAULT '',
    pr_number           INTEGER,
    branch_name         VARCHAR(255)     NOT NULL DEFAULT '',
    created_by          UUID             REFERENCES users(id) ON DELETE SET NULL,
    created_at          TIMESTAMPTZ      NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ      NOT NULL DEFAULT NOW(),
    UNIQUE (project_id, issue_key)
);
CREATE INDEX idx_issues_project_status ON issues(project_id, status, position);
CREATE INDEX idx_issues_workspace ON issues(workspace_id);
CREATE INDEX idx_issues_parent ON issues(parent_issue_id);

CREATE TABLE agent_runs (
    id               UUID         PRIMARY KEY,
    workspace_id     UUID         NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    project_id       UUID         NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    issue_id         UUID         NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    triggered_by     UUID         REFERENCES users(id) ON DELETE SET NULL,
    runner_type      VARCHAR(32)  NOT NULL CHECK (runner_type IN ('opencode', 'claude_code', 'codex', 'mock')),
    sandbox_provider VARCHAR(32)  NOT NULL DEFAULT 'docker',
    sandbox_id       VARCHAR(128) NOT NULL DEFAULT '',
    status           VARCHAR(24)  NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'provisioning', 'running', 'succeeded', 'failed', 'cancelled')),
    branch_name      VARCHAR(255) NOT NULL DEFAULT '',
    pr_url           TEXT         NOT NULL DEFAULT '',
    summary          TEXT         NOT NULL DEFAULT '',
    error_message    TEXT         NOT NULL DEFAULT '',
    started_at       TIMESTAMPTZ,
    finished_at      TIMESTAMPTZ,
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_agent_runs_workspace ON agent_runs(workspace_id, created_at DESC);
CREATE INDEX idx_agent_runs_issue ON agent_runs(issue_id, created_at DESC);

CREATE TABLE agent_run_events (
    id           BIGSERIAL   PRIMARY KEY,
    agent_run_id UUID        NOT NULL REFERENCES agent_runs(id) ON DELETE CASCADE,
    seq          INTEGER     NOT NULL,
    event_type   VARCHAR(24) NOT NULL CHECK (event_type IN ('status', 'stdout', 'stderr', 'tool', 'artifact')),
    payload      JSONB       NOT NULL DEFAULT '{}'::jsonb,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (agent_run_id, seq)
);

CREATE TABLE issue_comments (
    id           UUID        PRIMARY KEY,
    issue_id     UUID        NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    author_type  VARCHAR(16) NOT NULL CHECK (author_type IN ('user', 'agent')),
    author_id    UUID        REFERENCES users(id) ON DELETE SET NULL,
    agent_run_id UUID        REFERENCES agent_runs(id) ON DELETE SET NULL,
    body         TEXT        NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_issue_comments_issue ON issue_comments(issue_id, created_at ASC);
