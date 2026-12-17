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
    gitops_commit_sha = COALESCE(sqlc.narg(gitops_commit_sha), gitops_commit_sha),
    deploy_started_at = COALESCE(sqlc.narg(deploy_started_at), deploy_started_at),
    updated_at  = now()
WHERE id = sqlc.arg(id) AND status = sqlc.arg(from_status);

-- name: ListDeployments :many
SELECT * FROM deployments WHERE project_id = $1 ORDER BY created_at DESC, id DESC LIMIT $2;

-- name: GetDeployment :one
SELECT * FROM deployments WHERE id = $1 AND project_id = $2;

-- name: GetDeployCandidate :one
-- The newest built image that nothing newer has already been deployed over. Older built
-- images that were skipped stay "built" (they were built, never deployed).
SELECT d.* FROM deployments d
WHERE d.project_id = $1 AND d.status = 'built'
  AND NOT EXISTS (
      SELECT 1 FROM deployments n
      WHERE n.project_id = d.project_id AND n.deploy_started_at IS NOT NULL AND n.created_at > d.created_at)
ORDER BY d.created_at DESC
LIMIT 1;

-- name: CountDeploying :one
SELECT count(*) FROM deployments WHERE project_id = $1 AND status = 'deploying';

-- name: ListDeploying :many
-- Every rollout in progress, with what the watcher needs from its project.
SELECT sqlc.embed(d), p.namespace, p.health_check_path
FROM deployments d JOIN projects p ON p.id = d.project_id
WHERE d.status = 'deploying'
ORDER BY d.deploy_started_at;

-- name: LockProjectDeploys :exec
-- Held until the transaction ends. Every action that starts a rollout (the poller's
-- deploy, a rollback click) takes it first, so only one runs per project at a time.
SELECT pg_advisory_xact_lock(hashtextextended('deploy:' || sqlc.arg(project_id)::uuid::text, 0));

-- name: GetLiveDeployment :one
-- What runs now: the newest deployment that became healthy. A failed rollout after it
-- leaves it running (old pods are kept until new ones are ready).
SELECT * FROM deployments WHERE project_id = $1 AND status = 'healthy'
ORDER BY created_at DESC LIMIT 1;

-- name: InsertRollbackDeployment :one
-- A rollback starts at "deploying": its image was tested and built before, and the
-- GitOps commit that selects it has already been made.
INSERT INTO deployments (id, project_id, kind, status, commit_sha, commit_message, commit_author, image,
                         rollback_of, gitops_commit_sha, started_at, deploy_started_at)
VALUES ($1, $2, 'rollback', 'deploying', $3, $4, $5, $6, $7, $8, now(), now())
RETURNING *;
