-- name: InsertBuildDeployment :execrows
-- Records a GitHub Actions run the first time polling sees it. Seeing it again is a no-op.
INSERT INTO deployments (project_id, kind, status, commit_sha, commit_message, commit_author, image,
                         workflow_run_id, run_attempt, workflow_run_url, started_at)
VALUES ($1, 'push', 'building', $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (project_id, workflow_run_id, run_attempt) DO NOTHING;

-- name: GetDeploymentByRun :one
SELECT * FROM deployments WHERE project_id = $1 AND workflow_run_id = $2 AND run_attempt = $3;

-- name: ListBuildingDeployments :many
SELECT * FROM deployments WHERE project_id = $1 AND status = 'building';

-- name: TransitionDeployment :execrows
-- Compare-and-set: only moves the row if it is still in the status the caller saw, so
-- two pollers (or a late update) can never move a deployment twice or backwards.
UPDATE deployments
SET status      = sqlc.arg(to_status),
    error       = COALESCE(sqlc.narg(error), error),
    started_at  = COALESCE(sqlc.narg(started_at), started_at),
    built_at    = COALESCE(sqlc.narg(built_at), built_at),
    finished_at = COALESCE(sqlc.narg(finished_at), finished_at),
    updated_at  = now()
WHERE id = sqlc.arg(id) AND status = sqlc.arg(from_status);

-- name: ListDeployments :many
SELECT * FROM deployments WHERE project_id = $1 ORDER BY created_at DESC, id DESC LIMIT $2;

-- name: GetDeployment :one
SELECT * FROM deployments WHERE id = $1 AND project_id = $2;
