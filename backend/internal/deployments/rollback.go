package deployments

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aether/internal/auth"
	"aether/internal/database/db"
)

// RollbackError is a rollback that is not allowed right now, with the reason in plain
// words. Status is the HTTP status the API answers with.
type RollbackError struct {
	Status  int
	Message string
}

func (e *RollbackError) Error() string { return e.Message }

// Rollback makes an earlier healthy version run again. It is the same as a deploy: one
// commit to the GitOps repository setting the older image tag, which Argo CD rolls out
// and the watcher follows. The image is not rebuilt: it was tested and built before.
//
// The new deployment (kind "rollback") starts at "deploying". The rollback stays in
// place until the next push is built and deployed.
func (s *Syncer) Rollback(ctx context.Context, p db.Project, targetID uuid.UUID) (db.Deployment, error) {
	if !s.DeploysEnabled() {
		return db.Deployment{}, &RollbackError{409, "Deploying is off: Aether has no GitOps repository or no access to the cluster."}
	}
	token, err := s.tokens.Get(ctx, p.OwnerID)
	if errors.Is(err, auth.ErrNoGitHubToken) {
		return db.Deployment{}, &RollbackError{409, "Sign in with GitHub so Aether can commit to the GitOps repository."}
	}
	if err != nil {
		return db.Deployment{}, err
	}

	var created db.Deployment
	err = s.store.InTx(ctx, func(q *db.Queries) error {
		if err := q.LockProjectDeploys(ctx, p.ID); err != nil {
			return err
		}
		target, err := q.GetDeployment(ctx, db.GetDeploymentParams{ID: targetID, ProjectID: p.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return &RollbackError{404, "Deployment not found."}
		}
		if err != nil {
			return err
		}
		if Status(target.Status) != StatusHealthy {
			return &RollbackError{422, "You can only roll back to a version that was healthy."}
		}
		if n, err := q.CountDeploying(ctx, p.ID); err != nil {
			return err
		} else if n > 0 {
			return &RollbackError{409, "A rollout is in progress. Wait for it to finish, then roll back."}
		}
		live, err := q.GetLiveDeployment(ctx, p.ID)
		if err == nil && live.Image == target.Image {
			return &RollbackError{409, "That version is already running."}
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		d := db.Deployment{ID: uuid.New(), Kind: "rollback", CommitSha: target.CommitSha, Image: target.Image}
		commit, err := s.commitValues(ctx, p, d, token)
		if err != nil {
			return err
		}
		created, err = q.InsertRollbackDeployment(ctx, db.InsertRollbackDeploymentParams{
			ID: d.ID, ProjectID: p.ID, CommitSha: target.CommitSha, CommitMessage: target.CommitMessage,
			CommitAuthor: target.CommitAuthor, Image: target.Image, RollbackOf: &target.ID, GitopsCommitSha: &commit,
		})
		return err
	})
	var gitopsErr *gitopsError
	if errors.As(err, &gitopsErr) {
		return db.Deployment{}, &RollbackError{502, describeGitOps(gitopsErr)}
	}
	if err == nil {
		s.log.InfoContext(ctx, "rollback started", "project", p.Slug, "to", created.CommitSha[:7], "deployment", created.ID)
	}
	return created, err
}
