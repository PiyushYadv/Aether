package deployments

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"text/template"
	"time"

	"github.com/jackc/pgx/v5"

	"aether/internal/database/db"
	"aether/internal/github"
)

// GitOps says where Aether commits image tags. Deploying is off when Repo is empty.
type GitOps struct {
	Repo   string // owner/name
	Branch string
}

// ValuesPath is the file Aether owns for a project in the GitOps repository. Argo CD's
// ApplicationSet turns every apps/<namespace>/ folder into one Application.
func ValuesPath(p db.Project) string { return "apps/" + p.Namespace + "/values.yaml" }

var valuesTemplate = template.Must(template.New("values").Delims("[[", "]]").Funcs(template.FuncMap{"q": quote}).Parse(
	`# Managed by Aether: every deploy and rollback rewrites this file. Do not edit by hand.
# Project: [[ q .Project.Name ]] ([[ .Project.ID ]])
# Deployment: [[ .Deployment.ID ]] ([[ .Deployment.Kind ]] of commit [[ .Deployment.CommitSha ]])
image:
  repository: [[ q .Repository ]]
  tag: [[ q .Deployment.CommitSha ]]
port: [[ .Project.Port ]]
replicas: [[ .Project.Replicas ]]
healthCheckPath: [[ q .Project.HealthCheckPath ]]
resources:
  cpuMillicores: [[ .Project.CpuMillicores ]]
  memoryMiB: [[ .Project.MemoryMib ]]
`))

// Values renders the Helm values for running deployment d of project p. Strings are
// JSON-quoted (valid YAML), so no project setting can add keys to the file.
func Values(p db.Project, d db.Deployment) []byte {
	var b bytes.Buffer
	err := valuesTemplate.Execute(&b, map[string]any{"Project": p, "Deployment": d, "Repository": ImageRepository(p.RepoFullName)})
	if err != nil {
		panic(err) // the template is fixed and its inputs are plain values
	}
	return b.Bytes()
}

// gitopsError marks a failure to read or write the GitOps repository, so the dashboard
// can say which repository is the problem.
type gitopsError struct {
	repo string
	err  error
}

func (e *gitopsError) Error() string { return "gitops " + e.repo + ": " + e.err.Error() }
func (e *gitopsError) Unwrap() error { return e.err }

// deployLatest starts a rollout of the newest built image, if there is one and no
// rollout is already running for the project (one at a time: the next one starts when
// the current one ends). Order matters: the commit is made first and the deployment is
// moved to "deploying" only once the commit exists. If the commit fails the deployment
// stays "built", the problem is shown on the dashboard, and the next poll tries again.
func (s *Syncer) deployLatest(ctx context.Context, p db.Project, token string) error {
	if !s.DeploysEnabled() {
		return nil
	}
	return s.store.InTx(ctx, func(q *db.Queries) error {
		// One deploy action per project at a time (this poll, "Check now", a rollback).
		if err := q.LockProjectDeploys(ctx, p.ID); err != nil {
			return err
		}
		running, err := q.CountDeploying(ctx, p.ID)
		if err != nil || running > 0 {
			return err
		}
		d, err := q.GetDeployCandidate(ctx, p.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		commit, err := s.commitValues(ctx, p, d, token)
		if err != nil {
			return err
		}
		now := time.Now()
		return transitionDeployment(ctx, q, s.log, d, StatusDeploying, db.TransitionDeploymentParams{GitopsCommitSha: &commit, DeployStartedAt: &now})
	})
}

// commitValues writes the project's values file for deployment d and returns the commit.
func (s *Syncer) commitValues(ctx context.Context, p db.Project, d db.Deployment, token string) (string, error) {
	path := ValuesPath(p)
	_, sha, err := s.contents.GetFile(ctx, token, s.gitops.Repo, path, s.gitops.Branch)
	if err != nil && github.StatusOf(err) != 404 {
		return "", &gitopsError{s.gitops.Repo, err}
	}
	verb := "Deploy"
	if d.Kind == "rollback" {
		verb = "Roll back"
	}
	msg := fmt.Sprintf("%s %s to %s\n\nAether %s deployment %s\nImage: %s", verb, p.Slug, d.CommitSha[:7], d.Kind, d.ID, d.Image)
	commit, err := s.contents.PutFile(ctx, token, s.gitops.Repo, path, s.gitops.Branch, msg, Values(p, d), sha)
	if err != nil {
		return "", &gitopsError{s.gitops.Repo, err}
	}
	s.log.InfoContext(ctx, "image tag committed", "project", p.Slug, "sha", d.CommitSha[:7], "gitops_commit", commit[:7])
	return commit, nil
}

// Undeploy removes the project's folder from the GitOps repository, so Argo CD deletes
// its Application and with it the Deployment and Service. It is called before a project
// is deleted; a project that was never deployed has nothing to remove.
func (s *Syncer) Undeploy(ctx context.Context, p db.Project) error {
	if s.gitops.Repo == "" {
		return nil
	}
	token, err := s.tokens.Get(ctx, p.OwnerID)
	if err != nil {
		return err
	}
	path := ValuesPath(p)
	_, sha, err := s.contents.GetFile(ctx, token, s.gitops.Repo, path, s.gitops.Branch)
	if github.StatusOf(err) == 404 {
		return nil
	}
	if err != nil {
		return &gitopsError{s.gitops.Repo, err}
	}
	if err := s.contents.DeleteFile(ctx, token, s.gitops.Repo, path, s.gitops.Branch, "Remove "+p.Slug+"\n\nThe project was deleted in Aether.", sha); err != nil {
		return &gitopsError{s.gitops.Repo, err}
	}
	s.log.InfoContext(ctx, "project removed from gitops", "project", p.Slug)
	return nil
}

// UndeployProblem turns an Undeploy error into a message for the user, or "" if it is
// an internal error.
func UndeployProblem(err error, p db.Project) string {
	msg, ok := describe(err, p)
	if !ok {
		return ""
	}
	return msg
}

func describeGitOps(e *gitopsError) string {
	switch github.StatusOf(e.err) {
	case 404, 403:
		return fmt.Sprintf("Aether can't write to the GitOps repository %s. Check that the GitHub App is installed on it "+
			"with Contents: Read and write.", e.repo)
	case 409:
		return fmt.Sprintf("The GitOps repository %s changed while Aether was writing to it. Aether will retry.", e.repo)
	case 0:
		return "Couldn't reach GitHub to update the GitOps repository. Aether will retry."
	default:
		return fmt.Sprintf("GitHub refused the change to the GitOps repository %s: %s", e.repo, strings.TrimSpace(e.err.Error()))
	}
}

// quote returns s as a JSON string, which is also a valid YAML double-quoted scalar.
func quote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
