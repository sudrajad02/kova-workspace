ALTER TABLE agent_runs
    DROP COLUMN IF EXISTS model;

ALTER TABLE projects
    DROP COLUMN IF EXISTS default_model;
