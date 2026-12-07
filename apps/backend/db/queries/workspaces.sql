-- name: CreateWorkspace :one
INSERT INTO workspaces (id, name, slug, owner_id)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetWorkspaceByID :one
SELECT * FROM workspaces
WHERE id = $1
LIMIT 1;

-- name: GetWorkspaceBySlug :one
SELECT * FROM workspaces
WHERE slug = $1
LIMIT 1;

-- name: ListWorkspacesForUser :many
SELECT w.*, wm.role AS member_role
FROM workspaces w
JOIN workspace_members wm ON wm.workspace_id = w.id
WHERE wm.user_id = $1
ORDER BY w.created_at ASC;

-- name: AddWorkspaceMember :one
INSERT INTO workspace_members (workspace_id, user_id, role)
VALUES ($1, $2, $3)
ON CONFLICT (workspace_id, user_id) DO UPDATE SET role = EXCLUDED.role
RETURNING *;

-- name: GetWorkspaceMember :one
SELECT wm.*, u.full_name, u.email, u.avatar_url
FROM workspace_members wm
JOIN users u ON u.id = wm.user_id
WHERE wm.workspace_id = $1 AND wm.user_id = $2
LIMIT 1;

-- name: ListWorkspaceMembers :many
SELECT wm.*, u.full_name, u.email, u.avatar_url
FROM workspace_members wm
JOIN users u ON u.id = wm.user_id
WHERE wm.workspace_id = $1
ORDER BY wm.created_at ASC;

-- name: RemoveWorkspaceMember :exec
DELETE FROM workspace_members
WHERE workspace_id = $1 AND user_id = $2;

-- name: UpsertWorkspaceSecret :one
INSERT INTO workspace_secrets (id, workspace_id, provider, label, encrypted_value, key_hint, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (workspace_id, provider, label)
DO UPDATE SET
    encrypted_value = EXCLUDED.encrypted_value,
    key_hint = EXCLUDED.key_hint,
    updated_at = NOW()
RETURNING *;

-- name: ListWorkspaceSecrets :many
SELECT id, workspace_id, provider, label, key_hint, created_by, created_at, updated_at
FROM workspace_secrets
WHERE workspace_id = $1
ORDER BY provider ASC, created_at DESC;

-- name: GetWorkspaceSecretByProvider :one
SELECT * FROM workspace_secrets
WHERE workspace_id = $1 AND provider = $2
ORDER BY updated_at DESC
LIMIT 1;

-- name: DeleteWorkspaceSecret :execrows
DELETE FROM workspace_secrets
WHERE id = $1 AND workspace_id = $2;
