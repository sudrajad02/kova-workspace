ALTER TABLE agent_runs
    DROP COLUMN IF EXISTS reasoning_effort;

ALTER TABLE projects
    DROP COLUMN IF EXISTS default_effort;
