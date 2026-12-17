-- +goose Up
-- Step S3: built images are deployed through the GitOps repository.

-- gitops_commit_sha: the commit in the GitOps repo that set this deployment's image tag.
-- deploy_started_at: when that commit was made (the rollout timeout counts from here).
ALTER TABLE deployments
    ADD COLUMN gitops_commit_sha text CHECK (gitops_commit_sha ~ '^[0-9a-f]{40}$'),
    ADD COLUMN deploy_started_at timestamptz;

-- At most one rollout per project at a time: the database refuses a second "deploying" row.
CREATE UNIQUE INDEX deployments_one_deploying_idx ON deployments (project_id) WHERE status = 'deploying';

-- +goose Down
DROP INDEX deployments_one_deploying_idx;
ALTER TABLE deployments DROP COLUMN deploy_started_at, DROP COLUMN gitops_commit_sha;
