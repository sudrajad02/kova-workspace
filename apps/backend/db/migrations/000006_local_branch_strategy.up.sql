ALTER TABLE projects
    ADD COLUMN local_branch_mode VARCHAR(24) NOT NULL DEFAULT 'new_branch'
        CHECK (local_branch_mode IN ('new_branch', 'active_branch'));

ALTER TABLE agent_runs
    ADD COLUMN branch_mode VARCHAR(24) NOT NULL DEFAULT 'new_branch'
        CHECK (branch_mode IN ('new_branch', 'active_branch')),
    ADD COLUMN base_branch VARCHAR(255) NOT NULL DEFAULT '';
