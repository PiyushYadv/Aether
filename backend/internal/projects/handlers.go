package projects

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"aether/internal/audit"
	"aether/internal/auth"
	"aether/internal/database"
	"aether/internal/database/db"
	"aether/internal/platform/crypto"
	"aether/internal/platform/httpx"
	"aether/internal/workspaces"
)

const maxVariableBytes = 32 << 10

type Handler struct {
	store  *database.Store
	cipher *crypto.Cipher
}

func NewHandler(store *database.Store, cipher *crypto.Cipher) *Handler {
	return &Handler{store: store, cipher: cipher}
}

type ctxKey struct{}

// Middleware loads {projectID}, scoped to the workspace already authorized by
// workspaces.Middleware. The workspace_id condition in the query is what stops a member
// of workspace A from reading a project of workspace B by putting B's project ID under
// A's URL.
func (h *Handler) Middleware(next http.Handler) http.Handler {
	return httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		a := workspaces.AccessFrom(r.Context())
		id, err := uuid.Parse(chi.URLParam(r, "projectID"))
		if err != nil {
			return httpx.NotFound("Project not found.")
		}
		p, err := h.store.Q.GetProject(r.Context(), db.GetProjectParams{ID: id, WorkspaceID: a.ID()})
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

func projectFrom(ctx context.Context) db.Project { return ctx.Value(ctxKey{}).(db.Project) }

type projectDTO struct {
	ID              uuid.UUID        `json:"id"`
	WorkspaceID     uuid.UUID        `json:"workspace_id"`
	Slug            string           `json:"slug"`
	Name            string           `json:"name"`
	RepoFullName    string           `json:"repo_full_name"`
	DefaultBranch   string           `json:"default_branch"`
	DockerfilePath  string           `json:"dockerfile_path"`
	BuildContext    string           `json:"build_context"`
	Port            int32            `json:"port"`
	HealthCheckPath string           `json:"health_check_path"`
	CreatedAt       time.Time        `json:"created_at"`
	UpdatedAt       time.Time        `json:"updated_at"`
	Environments    []environmentDTO `json:"environments,omitempty"`
}

func toProjectDTO(p db.Project) projectDTO {
	return projectDTO{ID: p.ID, WorkspaceID: p.WorkspaceID, Slug: p.Slug, Name: p.Name, RepoFullName: p.RepoFullName,
		DefaultBranch: p.DefaultBranch, DockerfilePath: p.DockerfilePath, BuildContext: p.BuildContext, Port: p.Port,
		HealthCheckPath: p.HealthCheckPath, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt}
}

type environmentDTO struct {
	Name                 string    `json:"name"`
	Branch               string    `json:"branch"`
	Namespace            string    `json:"namespace"`
	CPURequestMillicores int32     `json:"cpu_request_millicores"`
	CPULimitMillicores   int32     `json:"cpu_limit_millicores"`
	MemoryRequestMiB     int32     `json:"memory_request_mib"`
	MemoryLimitMiB       int32     `json:"memory_limit_mib"`
	MinReplicas          int32     `json:"min_replicas"`
	MaxReplicas          int32     `json:"max_replicas"`
	AutoDeploy           bool      `json:"auto_deploy"`
	UpdatedAt            time.Time `json:"updated_at"`
}

func toEnvDTO(e db.Environment) environmentDTO {
	return environmentDTO{Name: string(e.Name), Branch: e.Branch, Namespace: e.Namespace,
		CPURequestMillicores: e.CpuRequestMillicores, CPULimitMillicores: e.CpuLimitMillicores,
		MemoryRequestMiB: e.MemoryRequestMib, MemoryLimitMiB: e.MemoryLimitMib,
		MinReplicas: e.MinReplicas, MaxReplicas: e.MaxReplicas, AutoDeploy: e.AutoDeploy, UpdatedAt: e.UpdatedAt}
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) error {
	a := workspaces.AccessFrom(r.Context())
	rows, err := h.store.Q.ListProjects(r.Context(), a.ID())
	if err != nil {
		return err
	}
	out := make([]projectDTO, 0, len(rows))
	for _, p := range rows {
		out = append(out, toProjectDTO(p))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"projects": out})
	return nil
}

// Create stores the project and its three environments in one transaction, so a
// project never exists without its environments.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) error {
	a := workspaces.AccessFrom(r.Context())
	if err := a.Require(workspaces.PermProjectWrite); err != nil {
		return err
	}
	var in projectInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	in.normalize()
	if in.Slug == "" {
		in.Slug = workspaces.Slugify(in.Name, "app")
	}
	if f := in.validate(true); len(f) > 0 {
		return httpx.Validation(f)
	}
	u := auth.MustUser(r.Context())
	var dto projectDTO
	err := h.store.InTx(r.Context(), func(q *db.Queries) error {
		p, err := q.CreateProject(r.Context(), db.CreateProjectParams{
			WorkspaceID: a.ID(), Slug: in.Slug, Name: in.Name, RepoFullName: in.RepoFullName, DefaultBranch: in.DefaultBranch,
			DockerfilePath: in.DockerfilePath, BuildContext: in.BuildContext, Port: in.Port, HealthCheckPath: in.HealthCheckPath,
			CreatedBy: &u.ID,
		})
		if err != nil {
			return err
		}
		dto = toProjectDTO(p)
		for _, params := range environmentDefaults(p.ID, p.Slug, p.DefaultBranch) {
			e, err := q.CreateEnvironment(r.Context(), params)
			if err != nil {
				return err
			}
			dto.Environments = append(dto.Environments, toEnvDTO(e))
		}
		wsID := a.ID()
		return audit.Record(r.Context(), q, audit.Event{WorkspaceID: &wsID, ActorID: &u.ID, Action: audit.ProjectCreated,
			TargetType: "project", TargetID: p.ID.String(), Metadata: map[string]any{"slug": p.Slug, "repo": p.RepoFullName}})
	})
	if database.IsUniqueViolation(err) {
		return httpx.Validation(map[string]string{"slug": "a project with this slug already exists in the workspace"})
	}
	if database.IsCheckViolation(err) {
		return httpx.Validation(map[string]string{"_": "the database rejected these values"})
	}
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, dto)
	return nil
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) error {
	p := projectFrom(r.Context())
	envs, err := h.store.Q.ListEnvironments(r.Context(), p.ID)
	if err != nil {
		return err
	}
	dto := toProjectDTO(p)
	for _, e := range envs {
		dto.Environments = append(dto.Environments, toEnvDTO(e))
	}
	httpx.WriteJSON(w, http.StatusOK, dto)
	return nil
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) error {
	a := workspaces.AccessFrom(r.Context())
	if err := a.Require(workspaces.PermProjectWrite); err != nil {
		return err
	}
	cur := projectFrom(r.Context())
	// Start from the current values so clients may send only what changes.
	in := projectInput{Name: cur.Name, DefaultBranch: cur.DefaultBranch, DockerfilePath: cur.DockerfilePath,
		BuildContext: cur.BuildContext, Port: cur.Port, HealthCheckPath: cur.HealthCheckPath}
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
	u := auth.MustUser(r.Context())
	var p db.Project
	err := h.store.InTx(r.Context(), func(q *db.Queries) error {
		var err error
		p, err = q.UpdateProject(r.Context(), db.UpdateProjectParams{ID: cur.ID, WorkspaceID: cur.WorkspaceID, Name: in.Name,
			DefaultBranch: in.DefaultBranch, DockerfilePath: in.DockerfilePath, BuildContext: in.BuildContext,
			Port: in.Port, HealthCheckPath: in.HealthCheckPath})
		if err != nil {
			return err
		}
		wsID := a.ID()
		return audit.Record(r.Context(), q, audit.Event{WorkspaceID: &wsID, ActorID: &u.ID, Action: audit.ProjectUpdated,
			TargetType: "project", TargetID: p.ID.String()})
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, toProjectDTO(p))
	return nil
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) error {
	a := workspaces.AccessFrom(r.Context())
	if err := a.Require(workspaces.PermProjectDelete); err != nil {
		return err
	}
	p := projectFrom(r.Context())
	u := auth.MustUser(r.Context())
	err := h.store.InTx(r.Context(), func(q *db.Queries) error {
		if _, err := q.DeleteProject(r.Context(), db.DeleteProjectParams{ID: p.ID, WorkspaceID: p.WorkspaceID}); err != nil {
			return err
		}
		wsID := a.ID()
		return audit.Record(r.Context(), q, audit.Event{WorkspaceID: &wsID, ActorID: &u.ID, Action: audit.ProjectDeleted,
			TargetType: "project", TargetID: p.ID.String(), Metadata: map[string]any{"slug": p.Slug}})
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ---- Environments -------------------------------------------------------------

func (h *Handler) environment(r *http.Request) (db.Environment, error) {
	name := db.EnvironmentName(chi.URLParam(r, "environment"))
	if _, ok := envShort[name]; !ok {
		return db.Environment{}, httpx.NotFound("Environment not found. Use development, staging or production.")
	}
	e, err := h.store.Q.GetEnvironment(r.Context(), db.GetEnvironmentParams{ProjectID: projectFrom(r.Context()).ID, Name: name})
	if database.IsNotFound(err) {
		return db.Environment{}, httpx.NotFound("Environment not found.")
	}
	return e, err
}

func (h *Handler) ListEnvironments(w http.ResponseWriter, r *http.Request) error {
	envs, err := h.store.Q.ListEnvironments(r.Context(), projectFrom(r.Context()).ID)
	if err != nil {
		return err
	}
	out := make([]environmentDTO, 0, len(envs))
	for _, e := range envs {
		out = append(out, toEnvDTO(e))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"environments": out})
	return nil
}

func (h *Handler) UpdateEnvironment(w http.ResponseWriter, r *http.Request) error {
	a := workspaces.AccessFrom(r.Context())
	if err := a.Require(workspaces.PermProjectWrite); err != nil {
		return err
	}
	cur, err := h.environment(r)
	if err != nil {
		return err
	}
	var in environmentInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	params, f := in.apply(cur)
	if len(f) > 0 {
		return httpx.Validation(f)
	}
	u := auth.MustUser(r.Context())
	var e db.Environment
	err = h.store.InTx(r.Context(), func(q *db.Queries) error {
		var err error
		if e, err = q.UpdateEnvironment(r.Context(), params); err != nil {
			return err
		}
		wsID := a.ID()
		return audit.Record(r.Context(), q, audit.Event{WorkspaceID: &wsID, ActorID: &u.ID, Action: audit.EnvironmentUpdated,
			TargetType: "environment", TargetID: e.ID.String(), Metadata: map[string]any{"environment": string(e.Name), "project_id": e.ProjectID}})
	})
	if database.IsCheckViolation(err) {
		return httpx.Validation(map[string]string{"_": "the database rejected these values"})
	}
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, toEnvDTO(e))
	return nil
}

// ---- Variables ----------------------------------------------------------------
//
// Every value is encrypted at rest. Secret values are write-only: the API never returns
// them, not even to owners. The AAD binds each ciphertext to its environment and key.

func variableAAD(envID uuid.UUID, key string) string { return "env_var:" + envID.String() + ":" + key }

type variableDTO struct {
	Key       string    `json:"key"`
	Value     *string   `json:"value"` // null for secrets
	IsSecret  bool      `json:"is_secret"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (h *Handler) ListVariables(w http.ResponseWriter, r *http.Request) error {
	e, err := h.environment(r)
	if err != nil {
		return err
	}
	rows, err := h.store.Q.ListEnvironmentVariables(r.Context(), e.ID)
	if err != nil {
		return err
	}
	out := make([]variableDTO, 0, len(rows))
	for _, v := range rows {
		d := variableDTO{Key: v.Key, IsSecret: v.IsSecret, UpdatedAt: v.UpdatedAt}
		if !v.IsSecret {
			pt, err := h.cipher.DecryptString(v.ValueEnc, variableAAD(e.ID, v.Key))
			if err != nil {
				return err
			}
			d.Value = &pt
		}
		out = append(out, d)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"variables": out})
	return nil
}

func (h *Handler) PutVariable(w http.ResponseWriter, r *http.Request) error {
	a := workspaces.AccessFrom(r.Context())
	if err := a.Require(workspaces.PermProjectWrite); err != nil {
		return err
	}
	e, err := h.environment(r)
	if err != nil {
		return err
	}
	key := chi.URLParam(r, "key")
	if !varKeyPattern.MatchString(key) {
		return httpx.Validation(map[string]string{"key": "use letters, digits and underscores, not starting with a digit"})
	}
	var in struct {
		Value    *string `json:"value"`
		IsSecret bool    `json:"is_secret"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	if in.Value == nil {
		return httpx.Validation(map[string]string{"value": "is required"})
	}
	if len(*in.Value) > maxVariableBytes {
		return httpx.Validation(map[string]string{"value": "must be at most 32 KiB"})
	}
	enc, err := h.cipher.EncryptString(*in.Value, variableAAD(e.ID, key))
	if err != nil {
		return err
	}
	u := auth.MustUser(r.Context())
	var row db.UpsertEnvironmentVariableRow
	err = h.store.InTx(r.Context(), func(q *db.Queries) error {
		var err error
		row, err = q.UpsertEnvironmentVariable(r.Context(), db.UpsertEnvironmentVariableParams{
			EnvironmentID: e.ID, Key: key, ValueEnc: enc, IsSecret: in.IsSecret, UpdatedBy: &u.ID,
		})
		if err != nil {
			return err
		}
		wsID := a.ID()
		// The value is deliberately not recorded, secret or not.
		return audit.Record(r.Context(), q, audit.Event{WorkspaceID: &wsID, ActorID: &u.ID, Action: audit.VariableSet,
			TargetType: "environment", TargetID: e.ID.String(),
			Metadata: map[string]any{"environment": string(e.Name), "key": key, "is_secret": in.IsSecret, "created": row.Inserted}})
	})
	if err != nil {
		return err
	}
	d := variableDTO{Key: key, IsSecret: row.IsSecret, UpdatedAt: row.UpdatedAt}
	if !row.IsSecret {
		d.Value = in.Value
	}
	status := http.StatusOK
	if row.Inserted {
		status = http.StatusCreated
	}
	httpx.WriteJSON(w, status, d)
	return nil
}

func (h *Handler) DeleteVariable(w http.ResponseWriter, r *http.Request) error {
	a := workspaces.AccessFrom(r.Context())
	if err := a.Require(workspaces.PermProjectWrite); err != nil {
		return err
	}
	e, err := h.environment(r)
	if err != nil {
		return err
	}
	key := chi.URLParam(r, "key")
	u := auth.MustUser(r.Context())
	err = h.store.InTx(r.Context(), func(q *db.Queries) error {
		n, err := q.DeleteEnvironmentVariable(r.Context(), db.DeleteEnvironmentVariableParams{EnvironmentID: e.ID, Key: key})
		if err != nil {
			return err
		}
		if n == 0 {
			return httpx.NotFound("Variable not found.")
		}
		wsID := a.ID()
		return audit.Record(r.Context(), q, audit.Event{WorkspaceID: &wsID, ActorID: &u.ID, Action: audit.VariableDeleted,
			TargetType: "environment", TargetID: e.ID.String(), Metadata: map[string]any{"environment": string(e.Name), "key": key}})
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
