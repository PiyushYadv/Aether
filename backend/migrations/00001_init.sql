-- +goose Up
-- Aether schema: who you are (users, sessions, GitHub token) and what you deploy (projects).
-- Deployments are added in step S2.

CREATE EXTENSION IF NOT EXISTS citext;

CREATE TABLE users (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    github_id   bigint UNIQUE,                 -- NULL only for development-login users
    login       citext NOT NULL UNIQUE,
    name        text NOT NULL DEFAULT '',
    email       citext,
    avatar_url  text NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

-- The signed-in user's GitHub token, encrypted with AES-256-GCM (internal/platform/crypto).
-- Aether uses it to read workflow runs and commit to the GitOps repository (step S2/S3).
CREATE TABLE github_tokens (
    user_id             uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    access_token_enc    bytea NOT NULL,
    refresh_token_enc   bytea,
    access_expires_at   timestamptz,
    refresh_expires_at  timestamptz,
    updated_at          timestamptz NOT NULL DEFAULT now()
);

-- Server-side sessions. Only the SHA-256 of the cookie value is stored.
CREATE TABLE sessions (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    token_hash    bytea NOT NULL UNIQUE,
    user_id       uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    ip            inet,
    user_agent    text NOT NULL DEFAULT '',
    created_at    timestamptz NOT NULL DEFAULT now(),
    last_seen_at  timestamptz NOT NULL DEFAULT now(),
    expires_at    timestamptz NOT NULL
);
CREATE INDEX sessions_user_id_idx ON sessions (user_id);
CREATE INDEX sessions_expires_at_idx ON sessions (expires_at);

-- A project is one application: a GitHub repository, how to build it, and how to run it.
-- Each project has one owner and runs in its own Kubernetes namespace.
CREATE TABLE projects (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id           uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    slug               citext NOT NULL CHECK (slug ~ '^[a-z0-9]([a-z0-9-]{0,28}[a-z0-9])?$'),
    name               text NOT NULL CHECK (length(name) BETWEEN 1 AND 64),
    repo_full_name     text NOT NULL,
    branch             text NOT NULL DEFAULT 'main',
    dockerfile_path    text NOT NULL DEFAULT 'Dockerfile',
    build_context      text NOT NULL DEFAULT '.',
    port               integer NOT NULL CHECK (port BETWEEN 1 AND 65535),
    health_check_path  text NOT NULL DEFAULT '/healthz' CHECK (health_check_path LIKE '/%'),
    replicas           integer NOT NULL DEFAULT 1 CHECK (replicas BETWEEN 1 AND 5),
    cpu_millicores     integer NOT NULL DEFAULT 250 CHECK (cpu_millicores BETWEEN 50 AND 2000),
    memory_mib         integer NOT NULL DEFAULT 256 CHECK (memory_mib BETWEEN 64 AND 4096),
    namespace          text NOT NULL UNIQUE CHECK (length(namespace) <= 63),
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    UNIQUE (owner_id, slug)
);

-- +goose Down
DROP TABLE projects;
DROP TABLE sessions;
DROP TABLE github_tokens;
DROP TABLE users;
