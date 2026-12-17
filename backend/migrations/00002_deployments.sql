-- +goose Up
-- Step S2: builds from GitHub Actions become deployments.

-- test_command runs in the "test" job of the generated workflow; the image is only
-- built and pushed if it succeeds. last_synced_at / sync_error record the outcome of
-- the latest attempt to read this project's workflow runs from GitHub.
ALTER TABLE projects
    ADD COLUMN test_command   text NOT NULL DEFAULT 'go test ./...' CHECK (length(test_command) BETWEEN 1 AND 500),
    ADD COLUMN last_synced_at timestamptz,
    ADD COLUMN sync_error     text;

-- One row per attempt to run one commit. Status moves only forward; see
-- internal/deployments/state.go for the allowed moves.
CREATE TABLE deployments (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id        uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    kind              text NOT NULL CHECK (kind IN ('push', 'rollback')),
    status            text NOT NULL CHECK (status IN ('building', 'built', 'deploying', 'healthy', 'failed')),
    commit_sha        text NOT NULL CHECK (commit_sha ~ '^[0-9a-f]{40}$'),
    commit_message    text NOT NULL DEFAULT '',
    commit_author     text NOT NULL DEFAULT '',
    image             text NOT NULL,                -- ghcr.io/<owner>/<repo>:<commit_sha>
    workflow_run_id   bigint,                       -- NULL for rollbacks (no new build)
    run_attempt       integer NOT NULL DEFAULT 1,   -- "Re-run" on GitHub keeps the run ID, adds an attempt
    workflow_run_url  text,
    error             text,                         -- why it failed, in plain words
    started_at        timestamptz,                  -- when the GitHub Actions run started
    built_at          timestamptz,                  -- when the image was pushed
    finished_at       timestamptz,                  -- when it reached healthy or failed
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    -- Polling sees the same run many times; this makes recording it idempotent.
    -- Each re-run attempt is its own deployment.
    UNIQUE (project_id, workflow_run_id, run_attempt)
);
CREATE INDEX deployments_project_created_idx ON deployments (project_id, created_at DESC);
CREATE INDEX deployments_building_idx ON deployments (project_id) WHERE status = 'building';

-- +goose Down
DROP TABLE deployments;
ALTER TABLE projects DROP COLUMN sync_error, DROP COLUMN last_synced_at, DROP COLUMN test_command;
