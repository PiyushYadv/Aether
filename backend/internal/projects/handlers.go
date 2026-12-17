package projects

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"aether/internal/auth"
	"aether/internal/database"
	"aether/internal/database/db"
	"aether/internal/platform/httpx"
)

type Handler struct {
	store    *database.Store
	undeploy func(context.Context, db.Project) error
}

// NewHandler returns the project handlers. undeploy is called before a project is
// deleted, to remove its app from the cluster (through the GitOps repository); if it
// fails, the project is kept so nothing is left running without a project.
func NewHandler(store *database.Store, undeploy func(context.Context, db.Project) error) *Handler {
	return &Handler{store: store, undeploy: undeploy}
}

type ctxKey struct{}

// Middleware loads {projectID} for the signed-in user. The owner_id condition in the
// query is the authorization check: another user's project is simply "not found", so
// project IDs cannot be probed.
func (h *Handler) Middleware(next http.Handler) http.Handler {
	return httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		id, err := uuid.Parse(chi.URLParam(r, "projectID"))
		if err != nil {
			return httpx.NotFound("Project not found.")
		}
		p, err := h.store.Q.GetProject(r.Context(), db.GetProjectParams{ID: id, OwnerID: auth.MustUser(r.Context()).ID})
		if database.IsNotFound(err) {
			return httpx.NotFound("Project not found.")
		}
		if err != nil {
			return err
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, p)))
		return nil
	})
}

// FromContext returns the project loaded by Middleware.
func FromContext(ctx context.Context) db.Project { return ctx.Value(ctxKey{}).(db.Project) }

type projectDTO struct {
	ID              uuid.UUID  `json:"id"`
	Slug            string     `json:"slug"`
	Name            string     `json:"name"`
	RepoFullName    string     `json:"repo_full_name"`
	Branch          string     `json:"branch"`
	DockerfilePath  string     `json:"dockerfile_path"`
	BuildContext    string     `json:"build_context"`
	Port            int32      `json:"port"`
	HealthCheckPath string     `json:"health_check_path"`
	Replicas        int32      `json:"replicas"`
	CPUMillicores   int32      `json:"cpu_millicores"`
	MemoryMiB       int32      `json:"memory_mib"`
	TestCommand     string     `json:"test_command"`
	Namespace       string     `json:"namespace"`
	LastSyncedAt    *time.Time `json:"last_synced_at"`
	SyncError       *string    `json:"sync_error"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

func toDTO(p db.Project) projectDTO {
	return projectDTO{ID: p.ID, Slug: p.Slug, Name: p.Name, RepoFullName: p.RepoFullName, Branch: p.Branch,
		DockerfilePath: p.DockerfilePath, BuildContext: p.BuildContext, Port: p.Port, HealthCheckPath: p.HealthCheckPath,
		Replicas: p.Replicas, CPUMillicores: p.CpuMillicores, MemoryMiB: p.MemoryMib, TestCommand: p.TestCommand,
		Namespace: p.Namespace, LastSyncedAt: p.LastSyncedAt, SyncError: p.SyncError,
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt}
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) error {
	rows, err := h.store.Q.ListProjects(r.Context(), auth.MustUser(r.Context()).ID)
	if err != nil {
		return err
	}
	out := make([]projectDTO, 0, len(rows))
	for _, p := range rows {
		out = append(out, toDTO(p))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"projects": out})
	return nil
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) error {
	var in projectInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	in.normalize()
	ctx := r.Context()
	owner := auth.MustUser(ctx).ID
	if in.Slug == "" {
		// Derived from the name; add a short suffix if this user already has that slug.
		in.Slug = Slugify(in.Name)
		if taken, err := h.store.Q.ProjectSlugExists(ctx, db.ProjectSlugExistsParams{OwnerID: owner, Slug: in.Slug}); err != nil {
			return err
		} else if taken {
			in.Slug = withSuffix(in.Slug)
		}
	}
	if f := in.validate(true); len(f) > 0 {
		return httpx.Validation(f)
	}
	id := uuid.New()
	p, err := h.store.Q.CreateProject(ctx, db.CreateProjectParams{
		ID: id, OwnerID: owner, Slug: in.Slug, Name: in.Name, RepoFullName: in.RepoFullName, Branch: in.Branch,
		DockerfilePath: in.DockerfilePath, BuildContext: in.BuildContext, Port: in.Port, HealthCheckPath: in.HealthCheckPath,
		Replicas: in.Replicas, CpuMillicores: in.CPUMillicores, MemoryMib: in.MemoryMiB, Namespace: Namespace(id, in.Slug),
		TestCommand: in.TestCommand,
	})
	if database.IsUniqueViolation(err) {
		return httpx.Validation(map[string]string{"slug": "you already have a project with this slug"})
	}
	if database.IsCheckViolation(err) {
		return httpx.Validation(map[string]string{"_": "the database rejected these values"})
	}
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, toDTO(p))
	return nil
}

func withSuffix(slug string) string {
	b := make([]byte, 2)
	_, _ = rand.Read(b)
	if len(slug) > maxSlugLen-5 {
		slug = slug[:maxSlugLen-5]
	}
	return slug + "-" + hex.EncodeToString(b)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) error {
	httpx.WriteJSON(w, http.StatusOK, toDTO(FromContext(r.Context())))
	return nil
}

// Update changes settings. Slug, repository and namespace are fixed after creation:
// they identify where the project's images and workloads live.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) error {
	cur := FromContext(r.Context())
	in := projectInput{Name: cur.Name, Branch: cur.Branch, DockerfilePath: cur.DockerfilePath, BuildContext: cur.BuildContext,
		Port: cur.Port, HealthCheckPath: cur.HealthCheckPath, Replicas: cur.Replicas, CPUMillicores: cur.CpuMillicores, MemoryMiB: cur.MemoryMib,
		TestCommand: cur.TestCommand}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	if in.Slug != "" || in.RepoFullName != "" {
		return httpx.Validation(map[string]string{"slug": "slug and repository cannot be changed after creation"})
	}
	in.normalize()
	if f := in.validate(false); len(f) > 0 {
		return httpx.Validation(f)
	}
	p, err := h.store.Q.UpdateProject(r.Context(), db.UpdateProjectParams{ID: cur.ID, OwnerID: cur.OwnerID, Name: in.Name,
		Branch: in.Branch, DockerfilePath: in.DockerfilePath, BuildContext: in.BuildContext, Port: in.Port,
		HealthCheckPath: in.HealthCheckPath, Replicas: in.Replicas, CpuMillicores: in.CPUMillicores, MemoryMib: in.MemoryMiB,
		TestCommand: in.TestCommand})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, toDTO(p))
	return nil
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) error {
	p := FromContext(r.Context())
	if h.undeploy != nil {
		if err := h.undeploy(r.Context(), p); err != nil {
			return err
		}
	}
	if _, err := h.store.Q.DeleteProject(r.Context(), db.DeleteProjectParams{ID: p.ID, OwnerID: p.OwnerID}); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
