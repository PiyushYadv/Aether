-- name: GetUserByID :one
SELECT * FROM users WHERE id = $1;

-- name: GetUserByLogin :one
SELECT * FROM users WHERE login = $1;

-- name: MarkStaleLogin :exec
-- A GitHub login can move to a different account after a rename. Free it up
-- on the old row before upserting the new owner.
UPDATE users SET login = login || '~stale-' || substr(md5(random()::text), 1, 6), updated_at = now()
WHERE login = $1 AND (github_id IS DISTINCT FROM sqlc.arg(github_id)::bigint);

-- name: UpsertGitHubUser :one
INSERT INTO users (github_id, login, name, email, avatar_url)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (github_id) DO UPDATE
SET login = EXCLUDED.login, name = EXCLUDED.name, email = EXCLUDED.email,
    avatar_url = EXCLUDED.avatar_url, updated_at = now()
RETURNING *, (xmax = 0) AS inserted;

-- name: UpsertDevUser :one
INSERT INTO users (login, name)
VALUES ($1, $2)
ON CONFLICT (login) DO UPDATE SET updated_at = now()
RETURNING *, (xmax = 0) AS inserted;

-- name: UpsertGitHubToken :exec
INSERT INTO github_tokens (user_id, access_token_enc, refresh_token_enc, access_expires_at, refresh_expires_at)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (user_id) DO UPDATE
SET access_token_enc = EXCLUDED.access_token_enc, refresh_token_enc = EXCLUDED.refresh_token_enc,
    access_expires_at = EXCLUDED.access_expires_at, refresh_expires_at = EXCLUDED.refresh_expires_at,
    updated_at = now();

-- name: GetGitHubToken :one
SELECT * FROM github_tokens WHERE user_id = $1;

-- name: GetGitHubTokenForUpdate :one
-- The row lock serialises refreshes: GitHub refresh tokens are single-use, so two
-- concurrent refreshes would make one of them fail.
SELECT * FROM github_tokens WHERE user_id = $1 FOR UPDATE;

-- name: DeleteGitHubToken :exec
DELETE FROM github_tokens WHERE user_id = $1;
