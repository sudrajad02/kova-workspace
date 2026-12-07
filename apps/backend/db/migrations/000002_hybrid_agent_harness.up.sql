-- TodoFlow v2 Milestone 2: Hybrid Agent Harness (Local Worktree + GitHub Docker Sandbox)

ALTER TABLE projects
    ADD COLUMN execution_mode VARCHAR(24) NOT NULL DEFAULT 'github_docker'
        CHECK (execution_mode IN ('local_worktree', 'github_docker', 'hybrid')),
    ADD COLUMN local_repo_path TEXT NOT NULL DEFAULT '',
    ADD COLUMN auto_dispatch_on_todo BOOLEAN NOT NULL DEFAULT FALSE;

ALTER TABLE agent_runs
    DROP CONSTRAINT IF EXISTS agent_runs_sandbox_provider_check;

ALTER TABLE agent_runs
    ADD CONSTRAINT agent_runs_sandbox_provider_check
        CHECK (sandbox_provider IN ('docker', 'local_worktree')),
    ADD COLUMN worktree_path TEXT NOT NULL DEFAULT '',
    ADD COLUMN diff_summary TEXT NOT NULL DEFAULT '',
    ADD COLUMN base_commit_sha VARCHAR(64) NOT NULL DEFAULT '',
    ADD COLUMN head_commit_sha VARCHAR(64) NOT NULL DEFAULT '';
