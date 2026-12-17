-- name: CreateEnvironment :one
INSERT INTO environments (project_id, name, branch, namespace, cpu_request_millicores, cpu_limit_millicores,
                          memory_request_mib, memory_limit_mib, min_replicas, max_replicas, auto_deploy)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING *;

-- name: ListEnvironments :many
SELECT * FROM environments WHERE project_id = $1 ORDER BY name;

-- name: GetEnvironment :one
SELECT * FROM environments WHERE project_id = $1 AND name = $2;

-- name: UpdateEnvironment :one
UPDATE environments
SET branch = $3, cpu_request_millicores = $4, cpu_limit_millicores = $5, memory_request_mib = $6,
    memory_limit_mib = $7, min_replicas = $8, max_replicas = $9, auto_deploy = $10, updated_at = now()
WHERE project_id = $1 AND name = $2
RETURNING *;

-- name: ListEnvironmentVariables :many
SELECT * FROM environment_variables WHERE environment_id = $1 ORDER BY key;

-- name: UpsertEnvironmentVariable :one
INSERT INTO environment_variables (environment_id, key, value_enc, is_secret, updated_by)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (environment_id, key) DO UPDATE
SET value_enc = EXCLUDED.value_enc, is_secret = EXCLUDED.is_secret,
    updated_by = EXCLUDED.updated_by, updated_at = now()
RETURNING *, (xmax = 0) AS inserted;

-- name: DeleteEnvironmentVariable :execrows
DELETE FROM environment_variables WHERE environment_id = $1 AND key = $2;
