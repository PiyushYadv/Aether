-- name: CreateProject :one
INSERT INTO projects (workspace_id, slug, name, repo_full_name, default_branch, dockerfile_path,
                      build_context, port, health_check_path, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING *;

-- name: ListProjects :many
SELECT * FROM projects WHERE workspace_id = $1 ORDER BY created_at DESC;

-- name: GetProject :one
SELECT * FROM projects WHERE id = $1 AND workspace_id = $2;

-- name: UpdateProject :one
UPDATE projects
SET name = $3, default_branch = $4, dockerfile_path = $5, build_context = $6,
    port = $7, health_check_path = $8, updated_at = now()
WHERE id = $1 AND workspace_id = $2
RETURNING *;

-- name: DeleteProject :execrows
DELETE FROM projects WHERE id = $1 AND workspace_id = $2;

-- name: ProjectSlugExists :one
SELECT EXISTS (SELECT 1 FROM projects WHERE workspace_id = $1 AND slug = $2);
