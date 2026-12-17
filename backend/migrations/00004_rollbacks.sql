-- +goose Up
-- Step S4: manual rollback. A rollback is a new deployment (kind 'rollback') of an image
-- that was healthy before; rollback_of points at that earlier deployment.
ALTER TABLE deployments
    ADD COLUMN rollback_of uuid REFERENCES deployments(id) ON DELETE SET NULL,
    ADD CONSTRAINT deployments_rollback_has_target CHECK (kind <> 'rollback' OR workflow_run_id IS NULL);

-- +goose Down
ALTER TABLE deployments DROP CONSTRAINT deployments_rollback_has_target, DROP COLUMN rollback_of;
