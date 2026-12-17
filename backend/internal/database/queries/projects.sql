-- Every query takes owner_id: a user can only ever read or change their own projects.

-- name: CreateProject :one
INSERT INTO projects (id, owner_id, slug, name, repo_full_name, branch, dockerfile_path, build_context,
                      port, health_check_path, replicas, cpu_millicores, memory_mib, namespace)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
RETURNING *;

-- name: ListProjects :many
SELECT * FROM projects WHERE owner_id = $1 ORDER BY created_at DESC;

-- name: GetProject :one
SELECT * FROM projects WHERE id = $1 AND owner_id = $2;

-- name: UpdateProject :one
UPDATE projects
SET name = $3, branch = $4, dockerfile_path = $5, build_context = $6, port = $7,
    health_check_path = $8, replicas = $9, cpu_millicores = $10, memory_mib = $11, updated_at = now()
WHERE id = $1 AND owner_id = $2
RETURNING *;

-- name: DeleteProject :execrows
DELETE FROM projects WHERE id = $1 AND owner_id = $2;

-- name: ProjectSlugExists :one
SELECT EXISTS (SELECT 1 FROM projects WHERE owner_id = $1 AND slug = $2);
