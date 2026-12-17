-- name: CreateSession :one
INSERT INTO sessions (token_hash, user_id, ip, user_agent, expires_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetSessionUser :one
SELECT s.id AS session_id, s.expires_at, s.last_seen_at, u.*
FROM sessions s JOIN users u ON u.id = s.user_id
WHERE s.token_hash = $1 AND s.expires_at > now();

-- name: TouchSession :exec
-- Sliding expiry, written at most once per minute per session to avoid a write on every request.
UPDATE sessions SET last_seen_at = now(), expires_at = sqlc.arg(expires_at)
WHERE id = $1 AND last_seen_at < now() - interval '1 minute';

-- name: DeleteSessionByHash :exec
DELETE FROM sessions WHERE token_hash = $1;

-- name: DeleteExpiredSessions :execrows
DELETE FROM sessions WHERE expires_at <= now();
