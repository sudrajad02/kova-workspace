ALTER TABLE agent_runs
    DROP CONSTRAINT IF EXISTS agent_runs_sandbox_provider_check,
    DROP COLUMN IF EXISTS head_commit_sha,
    DROP COLUMN IF EXISTS base_commit_sha,
    DROP COLUMN IF EXISTS diff_summary,
    DROP COLUMN IF EXISTS worktree_path;

ALTER TABLE projects
    DROP COLUMN IF EXISTS auto_dispatch_on_todo,
    DROP COLUMN IF EXISTS local_repo_path,
    DROP COLUMN IF EXISTS execution_mode;
