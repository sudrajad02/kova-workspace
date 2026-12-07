ALTER TABLE projects
    DROP CONSTRAINT IF EXISTS projects_default_runner_check;

ALTER TABLE projects
    ADD CONSTRAINT projects_default_runner_check
        CHECK (default_runner IN ('opencode', 'claude_code', 'codex', 'agy', 'mock'));

ALTER TABLE agent_runs
    DROP CONSTRAINT IF EXISTS agent_runs_runner_type_check;

ALTER TABLE agent_runs
    ADD CONSTRAINT agent_runs_runner_type_check
        CHECK (runner_type IN ('opencode', 'claude_code', 'codex', 'agy', 'mock'));
