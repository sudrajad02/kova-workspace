-- name: CreateAPIKey :one
INSERT INTO api_keys (id, workspace_id, user_id, name, key_prefix, key_hash, scopes, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: ListAPIKeysByWorkspace :many
SELECT id, workspace_id, user_id, name, key_prefix, scopes, last_used_at, expires_at, revoked_at, created_at
FROM api_keys
WHERE workspace_id = $1
ORDER BY created_at DESC;

-- name: GetActiveAPIKeyByHash :one
SELECT * FROM api_keys
WHERE key_hash = $1
  AND revoked_at IS NULL
  AND (expires_at IS NULL OR expires_at > NOW())
LIMIT 1;

-- name: TouchAPIKeyLastUsed :exec
UPDATE api_keys
SET last_used_at = NOW()
WHERE id = $1;

-- name: RevokeAPIKey :execrows
UPDATE api_keys
SET revoked_at = NOW()
WHERE id = $1 AND workspace_id = $2 AND revoked_at IS NULL;
