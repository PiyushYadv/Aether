package deployments

import (
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"aether/internal/database"
	"aether/internal/database/db"
	"aether/internal/kube"
	"aether/internal/metrics"
	"aether/internal/platform/httpx"
	"aether/internal/projects"
)

type Handler struct {
	store   *database.Store
	syncer  *Syncer
	kube    kube.Reader     // nil when Aether has no access to a cluster
	metrics metrics.Querier // nil without Prometheus
}

func NewHandler(store *database.Store, syncer *Syncer, k kube.Reader, m metrics.Querier) *Handler {
	return &Handler{store: store, syncer: syncer, kube: k, metrics: m}
}

type deploymentDTO struct {
	ID             uuid.UUID  `json:"id"`
	Kind           string     `json:"kind"`
	Status         string     `json:"status"`
	CommitSHA      string     `json:"commit_sha"`
	CommitMessage  string     `json:"commit_message"`
	CommitAuthor   string     `json:"commit_author"`
	Image          string     `json:"image"`
	WorkflowRunID  *int64     `json:"workflow_run_id"`
	RunAttempt     int32      `json:"run_attempt"`
	WorkflowRunURL *string    `json:"workflow_run_url"`
	Error          *string    `json:"error"`
	StartedAt      *time.Time `json:"started_at"`
	BuiltAt        *time.Time `json:"built_at"`
	FinishedAt     *time.Time `json:"finished_at"`
	// The GitOps commit that set this image tag, and when it was made (S3).
	GitOpsCommitSHA *string    `json:"gitops_commit_sha"`
	GitOpsCommitURL *string    `json:"gitops_commit_url"`
	DeployStartedAt *time.Time `json:"deploy_started_at"`
	RollbackOf      *uuid.UUID `json:"rollback_of"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

func (h *Handler) toDTO(d db.Deployment) deploymentDTO {
	var commitURL *string
	if d.GitopsCommitSha != nil && h.syncer.gitops.Repo != "" {
		u := "https://github.com/" + h.syncer.gitops.Repo + "/commit/" + *d.GitopsCommitSha
		commitURL = &u
	}
	return deploymentDTO{GitOpsCommitSHA: d.GitopsCommitSha, GitOpsCommitURL: commitURL, DeployStartedAt: d.DeployStartedAt, RollbackOf: d.RollbackOf, ID: d.ID, Kind: d.Kind, Status: d.Status, CommitSHA: d.CommitSha, CommitMessage: d.CommitMessage,
		CommitAuthor: d.CommitAuthor, Image: d.Image, WorkflowRunID: d.WorkflowRunID, RunAttempt: d.RunAttempt, WorkflowRunURL: d.WorkflowRunUrl,
		Error: d.Error, StartedAt: d.StartedAt, BuiltAt: d.BuiltAt, FinishedAt: d.FinishedAt, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt}
}

// Workflow returns the GitHub Actions workflow to commit to the project's repository.
func (h *Handler) Workflow(w http.ResponseWriter, r *http.Request) error {
	p := projects.FromContext(r.Context())
	httpx.WriteJSON(w, http.StatusOK, map[string]string{
		"path": WorkflowPath, "content": Workflow(p), "image_repository": ImageRepository(p.RepoFullName),
	})
	return nil
}

// List returns the 50 most recent deployments and the result of the last sync.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) error {
	return h.writeList(w, r, projects.FromContext(r.Context()).ID)
}

func (h *Handler) writeList(w http.ResponseWriter, r *http.Request, projectID uuid.UUID) error {
	ctx := r.Context()
	p, err := h.store.Q.GetProject(ctx, db.GetProjectParams{ID: projectID, OwnerID: projects.FromContext(ctx).OwnerID})
	if err != nil {
		return err
	}
	rows, err := h.store.Q.ListDeployments(ctx, db.ListDeploymentsParams{ProjectID: p.ID, Limit: 50})
	if err != nil {
		return err
	}
	out := make([]deploymentDTO, 0, len(rows))
	for _, d := range rows {
		out = append(out, h.toDTO(d))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"deployments": out, "last_synced_at": p.LastSyncedAt, "sync_error": p.SyncError,
		"deploys_enabled": h.syncer.DeploysEnabled(), "namespace": p.Namespace,
	})
	return nil
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(chi.URLParam(r, "deploymentID"))
	if err != nil {
		return httpx.NotFound("Deployment not found.")
	}
	d, err := h.store.Q.GetDeployment(r.Context(), db.GetDeploymentParams{ID: id, ProjectID: projects.FromContext(r.Context()).ID})
	if database.IsNotFound(err) {
		return httpx.NotFound("Deployment not found.")
	}
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, h.toDTO(d))
	return nil
}

// Sync checks GitHub now instead of waiting for the next poll, then returns the list.
func (h *Handler) Sync(w http.ResponseWriter, r *http.Request) error {
	p := projects.FromContext(r.Context())
	if err := h.syncer.SyncProject(r.Context(), p); err != nil {
		return err
	}
	return h.writeList(w, r, p.ID)
}

// Rollback starts a rollback to the deployment in the URL (see Syncer.Rollback).
func (h *Handler) Rollback(w http.ResponseWriter, r *http.Request) error {
	p := projects.FromContext(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "deploymentID"))
	if err != nil {
		return httpx.NotFound("Deployment not found.")
	}
	d, err := h.syncer.Rollback(r.Context(), p, id)
	var rbErr *RollbackError
	if errors.As(err, &rbErr) {
		switch rbErr.Status {
		case http.StatusNotFound:
			return httpx.NotFound(rbErr.Message)
		case http.StatusUnprocessableEntity:
			return httpx.Unprocessable(rbErr.Message)
		case http.StatusBadGateway:
			return httpx.Upstream(rbErr.Message)
		default:
			return httpx.Conflict(rbErr.Message)
		}
	}
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, h.toDTO(d))
	return nil
}
