ALTER TABLE agent_runs
    DROP COLUMN IF EXISTS base_branch,
    DROP COLUMN IF EXISTS branch_mode;

ALTER TABLE projects
    DROP COLUMN IF EXISTS local_branch_mode;
