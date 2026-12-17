package deployments

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"aether/internal/auth"
	"aether/internal/database"
	"aether/internal/database/db"
	"aether/internal/github"
)

// TokenSource returns a user's GitHub token (refreshing it if needed). It returns
// auth.ErrNoGitHubToken when the user has none, e.g. a development-login account.
type TokenSource interface {
	Get(ctx context.Context, userID uuid.UUID) (string, error)
}

// Syncer turns GitHub Actions runs of a project's aether.yml workflow into deployment
// rows. It is called on a timer for every project (Run) and on demand for one project
// (the "Check now" button). Every step is safe to repeat, so a crash, a restart or two
// API replicas polling at once cannot create duplicates or move a deployment twice.
type Syncer struct {
	store    *database.Store
	tokens   TokenSource
	gh       github.Actions
	contents github.Contents
	gitops   GitOps
	deploys  bool
	log      *slog.Logger
}

// NewSyncer returns a Syncer that records builds. Call EnableDeploys to also deploy them.
func NewSyncer(store *database.Store, tokens TokenSource, gh github.API, log *slog.Logger) *Syncer {
	return &Syncer{store: store, tokens: tokens, gh: gh, contents: gh, log: log}
}

// SetGitOps records the GitOps repository (also used to clean up deleted projects).
// deploy says whether built images should be rolled out: only when Aether can also
// watch the cluster, so every deployment it starts ends as healthy or failed.
func (s *Syncer) SetGitOps(g GitOps, deploy bool) {
	s.gitops = g
	s.deploys = deploy && g.Repo != ""
}

// DeploysEnabled reports whether built images are deployed.
func (s *Syncer) DeploysEnabled() bool { return s.deploys }

// SyncAll polls every project whose owner signed in with GitHub.
func (s *Syncer) SyncAll(ctx context.Context) {
	projects, err := s.store.Q.ListProjectsToSync(ctx)
	if err != nil {
		s.log.ErrorContext(ctx, "listing projects to sync failed", "err", err)
		return
	}
	for _, p := range projects {
		pctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		if err := s.SyncProject(pctx, p); err != nil {
			s.log.ErrorContext(ctx, "sync failed", "project", p.Slug, "err", err)
		}
		cancel()
	}
}

// SyncProject reads the project's recent workflow runs and records them. Problems the
// user can fix (no GitHub sign-in, workflow file missing, GitHub unreachable) are saved
// on the project as sync_error for the dashboard; only internal failures (database)
// are returned as errors.
func (s *Syncer) SyncProject(ctx context.Context, p db.Project) error {
	err := s.sync(ctx, p)
	var problem *string
	if err != nil {
		msg, userFixable := describe(err, p)
		if !userFixable {
			return err
		}
		problem = &msg
		s.log.InfoContext(ctx, "sync problem", "project", p.Slug, "err", err)
	}
	return s.store.Q.SetProjectSyncResult(ctx, db.SetProjectSyncResultParams{ID: p.ID, SyncError: problem})
}

var shaPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)

func (s *Syncer) sync(ctx context.Context, p db.Project) error {
	token, err := s.tokens.Get(ctx, p.OwnerID)
	if err != nil {
		return err
	}
	runs, err := s.gh.ListWorkflowRuns(ctx, token, p.RepoFullName, WorkflowFile, p.Branch)
	if err != nil {
		return err
	}
	type attempt struct {
		run int64
		n   int32
	}
	seen := map[attempt]bool{}
	// Oldest first, so deployments are recorded in the order the pushes happened.
	for i := len(runs) - 1; i >= 0; i-- {
		run := runs[i]
		// Only builds of pushes (or manual runs) made after the project was added to
		// Aether: connecting a repository does not import its whole history. The minute
		// of slack covers GitHub's whole-second timestamps and clock differences.
		if (run.Event != "push" && run.Event != "workflow_dispatch") || run.CreatedAt.Before(p.CreatedAt.Add(-time.Minute)) ||
			!shaPattern.MatchString(run.HeadSHA) {
			continue
		}
		seen[attempt{run.ID, run.RunAttempt}] = true
		if err := s.record(ctx, p, token, run); err != nil {
			return err
		}
	}
	// A deployment still building whose run attempt is not in the latest page (many
	// pushes in a row, or the run was re-run since) is looked up directly, so it never
	// stays "building" forever.
	building, err := s.store.Q.ListBuildingDeployments(ctx, p.ID)
	if err != nil {
		return err
	}
	for _, d := range building {
		if d.WorkflowRunID == nil || seen[attempt{*d.WorkflowRunID, d.RunAttempt}] {
			continue
		}
		run, err := s.gh.GetRunAttempt(ctx, token, p.RepoFullName, *d.WorkflowRunID, d.RunAttempt)
		if github.StatusOf(err) == 404 {
			now := time.Now()
			msg := "The GitHub Actions run was deleted before it finished. Nothing was deployed."
			if err := s.transition(ctx, d, StatusFailed, db.TransitionDeploymentParams{Error: &msg, FinishedAt: &now}); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if err := s.record(ctx, p, token, run); err != nil {
			return err
		}
	}
	return s.deployLatest(ctx, p, token)
}

// record inserts a run as a deployment the first time it is seen, and moves the
// deployment on once the run has finished.
func (s *Syncer) record(ctx context.Context, p db.Project, token string, run github.Run) error {
	msg, author := "", ""
	if run.HeadCommit != nil {
		msg, author = firstLine(run.HeadCommit.Message, 200), run.HeadCommit.Author.Name
	}
	n, err := s.store.Q.InsertBuildDeployment(ctx, db.InsertBuildDeploymentParams{
		ProjectID: p.ID, CommitSha: run.HeadSHA, CommitMessage: msg, CommitAuthor: author,
		Image: Image(p.RepoFullName, run.HeadSHA), WorkflowRunID: &run.ID, RunAttempt: max(run.RunAttempt, 1), WorkflowRunUrl: &run.HTMLURL,
		StartedAt: run.RunStartedAt,
	})
	if err != nil {
		return err
	}
	if n == 1 {
		s.log.InfoContext(ctx, "build recorded", "project", p.Slug, "sha", run.HeadSHA[:7], "run", run.ID, "attempt", run.RunAttempt)
	}
	if !run.Completed() {
		return nil
	}
	d, err := s.store.Q.GetDeploymentByRun(ctx, db.GetDeploymentByRunParams{ProjectID: p.ID, WorkflowRunID: &run.ID, RunAttempt: max(run.RunAttempt, 1)})
	if err != nil {
		return err
	}
	if Status(d.Status) != StatusBuilding {
		return nil // already handled on an earlier poll
	}
	finished := run.UpdatedAt
	if run.Conclusion != nil && *run.Conclusion == "success" {
		return s.transition(ctx, d, StatusBuilt, db.TransitionDeploymentParams{BuiltAt: &finished, StartedAt: run.RunStartedAt})
	}
	reason := s.failureReason(ctx, token, p, run)
	return s.transition(ctx, d, StatusFailed, db.TransitionDeploymentParams{Error: &reason, FinishedAt: &finished, StartedAt: run.RunStartedAt})
}

// transition moves a deployment from its current status; see transitionDeployment.
func (s *Syncer) transition(ctx context.Context, d db.Deployment, to Status, fields db.TransitionDeploymentParams) error {
	return transitionDeployment(ctx, s.store, s.log, d, to, fields)
}

// transitionDeployment checks the rules in state.go first and then does a
// compare-and-set in the database, so a move happens at most once.
func transitionDeployment(ctx context.Context, store *database.Store, log *slog.Logger, d db.Deployment, to Status, fields db.TransitionDeploymentParams) error {
	if err := CanTransition(Status(d.Status), to); err != nil {
		return err
	}
	fields.ID, fields.FromStatus, fields.ToStatus = d.ID, d.Status, string(to)
	n, err := store.Q.TransitionDeployment(ctx, fields)
	if err != nil {
		return err
	}
	if n == 1 {
		log.InfoContext(ctx, "deployment status changed", "deployment", d.ID, "sha", d.CommitSha[:7], "from", d.Status, "to", to)
	}
	return nil
}

// failureReason explains a failed run in plain words, using the job that failed.
func (s *Syncer) failureReason(ctx context.Context, token string, p db.Project, run github.Run) string {
	conclusion := "unknown"
	if run.Conclusion != nil {
		conclusion = *run.Conclusion
	}
	switch conclusion {
	case "cancelled":
		return "The GitHub Actions run was cancelled. Nothing was deployed."
	case "timed_out":
		return "The GitHub Actions run timed out. Nothing was deployed."
	}
	jobs, err := s.gh.ListRunJobs(ctx, token, p.RepoFullName, run.ID, max(run.RunAttempt, 1))
	if err == nil {
		for _, j := range jobs {
			if j.Conclusion == nil || (*j.Conclusion != "failure" && *j.Conclusion != "timed_out") {
				continue
			}
			switch j.Name {
			case "test":
				return "Tests failed, so no image was built. Nothing was deployed."
			case "build":
				return "Tests passed but the Docker image build or push failed. Nothing was deployed."
			default:
				return fmt.Sprintf("Job %q failed. Nothing was deployed.", j.Name)
			}
		}
	}
	return fmt.Sprintf("The GitHub Actions run finished with %q. Nothing was deployed.", conclusion)
}

// describe turns a sync error into a message for the dashboard, and says whether it
// is something the user can fix (true) or an internal failure (false).
func describe(err error, p db.Project) (string, bool) {
	var gitopsErr *gitopsError
	if errors.As(err, &gitopsErr) {
		return describeGitOps(gitopsErr), true
	}
	if errors.Is(err, auth.ErrNoGitHubToken) {
		return "Sign in with GitHub so Aether can read this repository's builds.", true
	}
	var apiErr *github.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.Status {
		case 404:
			return fmt.Sprintf("GitHub can't find %s in %s, or Aether's GitHub App can't see this repository. "+
				"Commit the workflow file, and check the App is installed on the repository.", WorkflowPath, p.RepoFullName), true
		case 401:
			return "GitHub rejected the saved sign-in. Sign out and sign in with GitHub again.", true
		case 403, 429:
			return "GitHub refused the request: " + apiErr.Message, true
		default:
			return fmt.Sprintf("GitHub returned an error (%d). Aether will retry.", apiErr.Status), true
		}
	}
	if errors.Is(err, context.DeadlineExceeded) || isNetwork(err) {
		return "Couldn't reach GitHub. Aether will retry.", true
	}
	return "", false
}

func isNetwork(err error) bool {
	var netErr interface{ Timeout() bool }
	return errors.As(err, &netErr) || strings.Contains(err.Error(), "dial tcp") || strings.Contains(err.Error(), "connection refused")
}

func firstLine(s string, max int) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > max {
		s = string(r[:max-1]) + "…"
	}
	return s
}
