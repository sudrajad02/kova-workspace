-- name: CreateIssue :one
INSERT INTO issues (
    id, workspace_id, project_id, parent_issue_id, issue_key,
    title, description, acceptance_criteria, status, priority,
    labels, position, assignee_id, created_by
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
RETURNING *;

-- name: GetMaxIssuePositionInStatus :one
SELECT COALESCE(MAX(position), 0)::double precision AS max_pos
FROM issues
WHERE project_id = $1 AND status = $2;

-- name: ListIssuesByProject :many
SELECT * FROM issues
WHERE project_id = $1
  AND workspace_id = $2
  AND (sqlc.narg('status')::varchar IS NULL OR status = sqlc.narg('status'))
  AND (sqlc.narg('priority')::varchar IS NULL OR priority = sqlc.narg('priority'))
  AND (sqlc.narg('search')::text IS NULL OR title ILIKE '%' || sqlc.narg('search') || '%' OR issue_key ILIKE '%' || sqlc.narg('search') || '%')
ORDER BY position ASC, created_at ASC;

-- name: GetIssueByID :one
SELECT * FROM issues
WHERE id = $1 AND workspace_id = $2
LIMIT 1;

-- name: GetIssueByKey :one
SELECT * FROM issues
WHERE workspace_id = $1 AND issue_key = $2
LIMIT 1;

-- name: ListSubIssues :many
SELECT * FROM issues
WHERE parent_issue_id = $1 AND workspace_id = $2
ORDER BY position ASC, created_at ASC;

-- name: UpdateIssue :one
UPDATE issues
SET title = COALESCE(sqlc.narg('title'), title),
    description = COALESCE(sqlc.narg('description'), description),
    acceptance_criteria = COALESCE(sqlc.narg('acceptance_criteria'), acceptance_criteria),
    status = COALESCE(sqlc.narg('status'), status),
    priority = COALESCE(sqlc.narg('priority'), priority),
    labels = COALESCE(sqlc.narg('labels'), labels),
    position = COALESCE(sqlc.narg('position'), position),
    assignee_id = COALESCE(sqlc.narg('assignee_id'), assignee_id),
    pr_url = COALESCE(sqlc.narg('pr_url'), pr_url),
    pr_number = COALESCE(sqlc.narg('pr_number'), pr_number),
    branch_name = COALESCE(sqlc.narg('branch_name'), branch_name),
    updated_at = NOW()
WHERE id = $1 AND workspace_id = $2
RETURNING *;

-- name: DeleteIssue :execrows
DELETE FROM issues
WHERE id = $1 AND workspace_id = $2;

-- name: CreateIssueComment :one
INSERT INTO issue_comments (id, issue_id, author_type, author_id, agent_run_id, body)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: ListIssueComments :many
SELECT ic.*, COALESCE(u.full_name, 'AI Agent') AS author_name, COALESCE(u.avatar_url, '') AS author_avatar
FROM issue_comments ic
LEFT JOIN users u ON u.id = ic.author_id
WHERE ic.issue_id = $1
ORDER BY ic.created_at ASC;
