-- name: InsertAuditEvent :exec
INSERT INTO audit_events (workspace_id, actor_user_id, action, target_type, target_id, metadata, ip, request_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: ListAuditEvents :many
SELECT a.id, a.action, a.target_type, a.target_id, a.metadata, a.created_at, a.request_id,
       u.login AS actor_login, u.avatar_url AS actor_avatar_url
FROM audit_events a LEFT JOIN users u ON u.id = a.actor_user_id
WHERE a.workspace_id = $1 AND (sqlc.narg(before_id)::bigint IS NULL OR a.id < sqlc.narg(before_id)::bigint)
ORDER BY a.id DESC
LIMIT $2;
