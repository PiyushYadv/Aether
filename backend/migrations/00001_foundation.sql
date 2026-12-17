-- +goose Up
-- Phase 1: identity, tenancy, project configuration and audit trail.

CREATE EXTENSION IF NOT EXISTS citext;

CREATE TABLE users (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    github_id   bigint UNIQUE,                 -- NULL only for dev-login users
    login       citext NOT NULL UNIQUE,
    name        text NOT NULL DEFAULT '',
    email       citext,
    avatar_url  text NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

-- GitHub user-to-server tokens. Ciphertext only (AES-256-GCM, see internal/platform/crypto).
CREATE TABLE github_tokens (
    user_id             uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    access_token_enc    bytea NOT NULL,
    refresh_token_enc   bytea,
    access_expires_at   timestamptz,
    refresh_expires_at  timestamptz,
    updated_at          timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    token_hash    bytea NOT NULL UNIQUE,        -- sha256(opaque cookie token)
    user_id       uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    ip            inet,
    user_agent    text NOT NULL DEFAULT '',
    created_at    timestamptz NOT NULL DEFAULT now(),
    last_seen_at  timestamptz NOT NULL DEFAULT now(),
    expires_at    timestamptz NOT NULL
);
CREATE INDEX sessions_user_id_idx ON sessions (user_id);
CREATE INDEX sessions_expires_at_idx ON sessions (expires_at);

CREATE TYPE workspace_role AS ENUM ('owner', 'developer', 'viewer');

CREATE TABLE workspaces (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug         citext NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9]([a-z0-9-]{0,38}[a-z0-9])?$'),
    name         text NOT NULL CHECK (length(name) BETWEEN 1 AND 64),
    is_personal  boolean NOT NULL DEFAULT false,
    created_by   uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE workspace_members (
    workspace_id  uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id       uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role          workspace_role NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id, user_id)
);
CREATE INDEX workspace_members_user_id_idx ON workspace_members (user_id);

CREATE TABLE projects (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id       uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    slug               citext NOT NULL CHECK (slug ~ '^[a-z0-9]([a-z0-9-]{0,38}[a-z0-9])?$'),
    name               text NOT NULL CHECK (length(name) BETWEEN 1 AND 64),
    repo_full_name     text NOT NULL,
    repo_github_id     bigint,
    default_branch     text NOT NULL,
    dockerfile_path    text NOT NULL DEFAULT 'Dockerfile',
    build_context      text NOT NULL DEFAULT '.',
    port               integer NOT NULL CHECK (port BETWEEN 1 AND 65535),
    health_check_path  text NOT NULL DEFAULT '/healthz' CHECK (health_check_path LIKE '/%'),
    created_by         uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, slug)
);

CREATE TYPE environment_name AS ENUM ('development', 'staging', 'production');

CREATE TABLE environments (
    id                      uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id              uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name                    environment_name NOT NULL,
    branch                  text NOT NULL,
    namespace               text NOT NULL UNIQUE CHECK (length(namespace) <= 63),
    cpu_request_millicores  integer NOT NULL DEFAULT 100,
    cpu_limit_millicores    integer NOT NULL DEFAULT 500,
    memory_request_mib      integer NOT NULL DEFAULT 128,
    memory_limit_mib        integer NOT NULL DEFAULT 256,
    min_replicas            integer NOT NULL DEFAULT 1,
    max_replicas            integer NOT NULL DEFAULT 3,
    auto_deploy             boolean NOT NULL DEFAULT false,
    created_at              timestamptz NOT NULL DEFAULT now(),
    updated_at              timestamptz NOT NULL DEFAULT now(),
    UNIQUE (project_id, name),
    CHECK (cpu_request_millicores BETWEEN 10 AND 8000),
    CHECK (cpu_limit_millicores BETWEEN 10 AND 8000),
    CHECK (cpu_request_millicores <= cpu_limit_millicores),
    CHECK (memory_request_mib BETWEEN 16 AND 16384),
    CHECK (memory_limit_mib BETWEEN 16 AND 16384),
    CHECK (memory_request_mib <= memory_limit_mib),
    CHECK (min_replicas >= 0 AND min_replicas <= max_replicas AND max_replicas BETWEEN 1 AND 20)
);

CREATE TABLE environment_variables (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    environment_id  uuid NOT NULL REFERENCES environments(id) ON DELETE CASCADE,
    key             text NOT NULL CHECK (key ~ '^[A-Za-z_][A-Za-z0-9_]{0,127}$'),
    value_enc       bytea NOT NULL,
    is_secret       boolean NOT NULL DEFAULT false,
    updated_by      uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (environment_id, key)
);

CREATE TABLE audit_events (
    id             bigserial PRIMARY KEY,
    workspace_id   uuid REFERENCES workspaces(id) ON DELETE SET NULL,
    actor_user_id  uuid REFERENCES users(id) ON DELETE SET NULL,
    action         text NOT NULL,
    target_type    text NOT NULL,
    target_id      text NOT NULL,
    metadata       jsonb NOT NULL DEFAULT '{}'::jsonb,
    ip             inet,
    request_id     text NOT NULL DEFAULT '',
    created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_events_workspace_created_idx ON audit_events (workspace_id, created_at DESC);

-- +goose Down
DROP TABLE audit_events;
DROP TABLE environment_variables;
DROP TABLE environments;
DROP TYPE environment_name;
DROP TABLE projects;
DROP TABLE workspace_members;
DROP TABLE workspaces;
DROP TYPE workspace_role;
DROP TABLE sessions;
DROP TABLE github_tokens;
DROP TABLE users;
