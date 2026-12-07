-- name: CreateAgentRun :one
INSERT INTO agent_runs (
    id, workspace_id, project_id, issue_id, triggered_by,
    runner_type, model, reasoning_effort, sandbox_provider, branch_mode, status
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING *;

-- name: GetAgentRunByID :one
SELECT ar.*, i.issue_key, i.title AS issue_title, p.key AS project_key, p.name AS project_name
FROM agent_runs ar
JOIN issues i ON i.id = ar.issue_id
JOIN projects p ON p.id = ar.project_id
WHERE ar.id = $1 AND ar.workspace_id = $2
LIMIT 1;

-- name: GetAgentRunRawByID :one
SELECT * FROM agent_runs
WHERE id = $1
LIMIT 1;

-- name: HasActiveAgentRunForIssue :one
SELECT EXISTS(
    SELECT 1 FROM agent_runs
    WHERE issue_id = $1
      AND status IN ('queued', 'provisioning', 'running')
) AS has_active;

-- name: HasActiveInPlaceRunForProject :one
SELECT EXISTS(
    SELECT 1 FROM agent_runs
    WHERE project_id = $1
      AND sandbox_provider = 'local_worktree'
      AND branch_mode = 'active_branch'
      AND status IN ('queued', 'provisioning', 'running')
) AS has_active;

-- name: ListAgentRunsByWorkspace :many
SELECT ar.*, i.issue_key, i.title AS issue_title, p.key AS project_key, p.name AS project_name
FROM agent_runs ar
JOIN issues i ON i.id = ar.issue_id
JOIN projects p ON p.id = ar.project_id
WHERE ar.workspace_id = $1
  AND (sqlc.narg('issue_id')::uuid IS NULL OR ar.issue_id = sqlc.narg('issue_id'))
  AND (sqlc.narg('status')::varchar IS NULL OR ar.status = sqlc.narg('status'))
ORDER BY ar.created_at DESC
LIMIT $2 OFFSET $3;

-- name: UpdateAgentRunState :one
UPDATE agent_runs
SET status = $2,
    sandbox_provider = COALESCE(sqlc.narg('sandbox_provider'), sandbox_provider),
    sandbox_id = COALESCE(sqlc.narg('sandbox_id'), sandbox_id),
    branch_name = COALESCE(sqlc.narg('branch_name'), branch_name),
    base_branch = COALESCE(sqlc.narg('base_branch'), base_branch),
    pr_url = COALESCE(sqlc.narg('pr_url'), pr_url),
    summary = COALESCE(sqlc.narg('summary'), summary),
    error_message = COALESCE(sqlc.narg('error_message'), error_message),
    worktree_path = COALESCE(sqlc.narg('worktree_path'), worktree_path),
    diff_summary = COALESCE(sqlc.narg('diff_summary'), diff_summary),
    base_commit_sha = COALESCE(sqlc.narg('base_commit_sha'), base_commit_sha),
    head_commit_sha = COALESCE(sqlc.narg('head_commit_sha'), head_commit_sha),
    started_at = COALESCE(sqlc.narg('started_at'), started_at),
    finished_at = COALESCE(sqlc.narg('finished_at'), finished_at)
WHERE id = $1
RETURNING *;

-- name: GetMaxAgentRunEventSeq :one
SELECT COALESCE(MAX(seq), 0)::integer AS max_seq
FROM agent_run_events
WHERE agent_run_id = $1;

-- name: InsertAgentRunEvent :one
INSERT INTO agent_run_events (agent_run_id, seq, event_type, payload)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: ListAgentRunEvents :many
SELECT * FROM agent_run_events
WHERE agent_run_id = $1 AND seq > $2
ORDER BY seq ASC;
