-- name: CreateProject :one
INSERT INTO projects (
    id, workspace_id, key, name, description,
    github_installation_id, repo_owner, repo_name, default_branch,
    default_runner, default_model, default_effort, agent_instructions,
    execution_mode, local_repo_path, local_branch_mode, auto_dispatch_on_todo
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)
RETURNING *;

-- name: ListProjectsByWorkspace :many
SELECT * FROM projects
WHERE workspace_id = $1
ORDER BY created_at ASC;

-- name: GetProjectByID :one
SELECT * FROM projects
WHERE id = $1 AND workspace_id = $2
LIMIT 1;

-- name: GetProjectByKey :one
SELECT * FROM projects
WHERE workspace_id = $1 AND key = $2
LIMIT 1;

-- name: UpdateProject :one
UPDATE projects
SET name = COALESCE(sqlc.narg('name'), name),
    description = COALESCE(sqlc.narg('description'), description),
    repo_owner = COALESCE(sqlc.narg('repo_owner'), repo_owner),
    repo_name = COALESCE(sqlc.narg('repo_name'), repo_name),
    default_branch = COALESCE(sqlc.narg('default_branch'), default_branch),
    default_runner = COALESCE(sqlc.narg('default_runner'), default_runner),
    default_model = COALESCE(sqlc.narg('default_model'), default_model),
    default_effort = COALESCE(sqlc.narg('default_effort'), default_effort),
    agent_instructions = COALESCE(sqlc.narg('agent_instructions'), agent_instructions),
    execution_mode = COALESCE(sqlc.narg('execution_mode'), execution_mode),
    local_repo_path = COALESCE(sqlc.narg('local_repo_path'), local_repo_path),
    local_branch_mode = COALESCE(sqlc.narg('local_branch_mode'), local_branch_mode),
    auto_dispatch_on_todo = COALESCE(sqlc.narg('auto_dispatch_on_todo'), auto_dispatch_on_todo),
    updated_at = NOW()
WHERE id = $1 AND workspace_id = $2
RETURNING *;

-- name: IncrementProjectIssueSeq :one
UPDATE projects
SET issue_seq = issue_seq + 1,
    updated_at = NOW()
WHERE id = $1
RETURNING issue_seq, key;

-- name: DeleteProject :execrows
DELETE FROM projects
WHERE id = $1 AND workspace_id = $2;

-- name: UpsertGitHubInstallation :one
INSERT INTO github_installations (id, workspace_id, installation_id, account_login, auth_mode, encrypted_token)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: ListGitHubInstallationsByWorkspace :many
SELECT id, workspace_id, installation_id, account_login, auth_mode, created_at, updated_at
FROM github_installations
WHERE workspace_id = $1
ORDER BY created_at DESC;

-- name: GetGitHubInstallationByID :one
SELECT * FROM github_installations
WHERE id = $1 AND workspace_id = $2
LIMIT 1;
