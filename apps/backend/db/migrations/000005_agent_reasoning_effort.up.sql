ALTER TABLE projects
    ADD COLUMN default_effort VARCHAR(24) NOT NULL DEFAULT '';

ALTER TABLE agent_runs
    ADD COLUMN reasoning_effort VARCHAR(24) NOT NULL DEFAULT '';
