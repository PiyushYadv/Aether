-- name: CreateWorkspace :one
INSERT INTO workspaces (slug, name, is_personal, created_by)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: WorkspaceSlugExists :one
SELECT EXISTS (SELECT 1 FROM workspaces WHERE slug = $1);

-- name: ListWorkspacesForUser :many
SELECT w.*, m.role,
       (SELECT count(*) FROM projects p WHERE p.workspace_id = w.id)::int AS project_count,
       (SELECT count(*) FROM workspace_members m2 WHERE m2.workspace_id = w.id)::int AS member_count
FROM workspaces w
JOIN workspace_members m ON m.workspace_id = w.id
WHERE m.user_id = $1
ORDER BY w.is_personal DESC, w.created_at;

-- name: GetWorkspaceForMember :one
-- Single query used by the authorization middleware: the row only exists if the user is a member.
SELECT w.*, m.role
FROM workspaces w
JOIN workspace_members m ON m.workspace_id = w.id
WHERE w.id = $1 AND m.user_id = $2;

-- name: UpdateWorkspaceName :one
UPDATE workspaces SET name = $2, updated_at = now() WHERE id = $1 RETURNING *;

-- name: DeleteWorkspace :exec
DELETE FROM workspaces WHERE id = $1;

-- name: AddWorkspaceMember :exec
INSERT INTO workspace_members (workspace_id, user_id, role) VALUES ($1, $2, $3);

-- name: ListWorkspaceMembers :many
SELECT u.id, u.login, u.name, u.avatar_url, m.role, m.created_at
FROM workspace_members m JOIN users u ON u.id = m.user_id
WHERE m.workspace_id = $1
ORDER BY m.created_at;

-- name: GetWorkspaceMemberRole :one
SELECT role FROM workspace_members WHERE workspace_id = $1 AND user_id = $2;

-- name: UpdateWorkspaceMemberRole :execrows
UPDATE workspace_members SET role = $3 WHERE workspace_id = $1 AND user_id = $2;

-- name: RemoveWorkspaceMember :execrows
DELETE FROM workspace_members WHERE workspace_id = $1 AND user_id = $2;

-- name: CountWorkspaceOwnersForUpdate :one
-- Locks the owner rows so two concurrent demotions cannot both pass the "last owner" check.
SELECT count(*) FROM (
    SELECT 1 FROM workspace_members WHERE workspace_id = $1 AND role = 'owner' FOR UPDATE
) owners;
