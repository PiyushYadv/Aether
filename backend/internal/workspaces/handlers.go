package workspaces

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"aether/internal/audit"
	"aether/internal/auth"
	"aether/internal/database"
	"aether/internal/database/db"
	"aether/internal/platform/httpx"
)

type Handler struct {
	store *database.Store
}

func NewHandler(store *database.Store) *Handler { return &Handler{store: store} }

// Middleware resolves {workspaceID} and checks membership in a single query. A missing
// workspace and a workspace the caller is not a member of both produce the same 404,
// so workspace IDs cannot be probed.
func (h *Handler) Middleware(next http.Handler) http.Handler {
	return httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		u := auth.MustUser(r.Context())
		id, err := uuid.Parse(chi.URLParam(r, "workspaceID"))
		if err != nil {
			return httpx.NotFound("Workspace not found.")
		}
		row, err := h.store.Q.GetWorkspaceForMember(r.Context(), db.GetWorkspaceForMemberParams{ID: id, UserID: u.ID})
		if database.IsNotFound(err) {
			return httpx.NotFound("Workspace not found.")
		}
		if err != nil {
			return err
		}
		ws := db.Workspace{ID: row.ID, Slug: row.Slug, Name: row.Name, IsPersonal: row.IsPersonal,
			CreatedBy: row.CreatedBy, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt}
		next.ServeHTTP(w, r.WithContext(WithAccess(r.Context(), Access{Workspace: ws, Role: row.Role})))
		return nil
	})
}

type workspaceDTO struct {
	ID           uuid.UUID    `json:"id"`
	Slug         string       `json:"slug"`
	Name         string       `json:"name"`
	IsPersonal   bool         `json:"is_personal"`
	Role         string       `json:"role"`
	Permissions  []Permission `json:"permissions"`
	ProjectCount *int32       `json:"project_count,omitempty"`
	MemberCount  *int32       `json:"member_count,omitempty"`
	CreatedAt    time.Time    `json:"created_at"`
}

func toDTO(ws db.Workspace, role db.WorkspaceRole) workspaceDTO {
	return workspaceDTO{ID: ws.ID, Slug: ws.Slug, Name: ws.Name, IsPersonal: ws.IsPersonal, Role: string(role),
		Permissions: PermissionsFor(role), CreatedAt: ws.CreatedAt}
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) error {
	u := auth.MustUser(r.Context())
	rows, err := h.store.Q.ListWorkspacesForUser(r.Context(), u.ID)
	if err != nil {
		return err
	}
	out := make([]workspaceDTO, 0, len(rows))
	for _, row := range rows {
		d := toDTO(db.Workspace{ID: row.ID, Slug: row.Slug, Name: row.Name, IsPersonal: row.IsPersonal, CreatedAt: row.CreatedAt}, row.Role)
		d.ProjectCount, d.MemberCount = &row.ProjectCount, &row.MemberCount
		out = append(out, d)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"workspaces": out})
	return nil
}

func validName(name string) (string, map[string]string) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 64 {
		return name, map[string]string{"name": "must be 1-64 characters"}
	}
	return name, nil
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) error {
	u := auth.MustUser(r.Context())
	var in struct {
		Name string `json:"name"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	name, fields := validName(in.Name)
	if fields != nil {
		return httpx.Validation(fields)
	}
	var ws db.Workspace
	err := h.store.InTx(r.Context(), func(q *db.Queries) error {
		var err error
		ws, err = createWorkspace(r.Context(), q, u.ID, name, name, false)
		return err
	})
	if database.IsUniqueViolation(err) {
		return httpx.Conflict("That workspace name was just taken. Try again.")
	}
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, toDTO(ws, db.WorkspaceRoleOwner))
	return nil
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) error {
	a := AccessFrom(r.Context())
	httpx.WriteJSON(w, http.StatusOK, toDTO(a.Workspace, a.Role))
	return nil
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) error {
	a := AccessFrom(r.Context())
	if err := a.Require(PermManage); err != nil {
		return err
	}
	var in struct {
		Name string `json:"name"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	name, fields := validName(in.Name)
	if fields != nil {
		return httpx.Validation(fields)
	}
	u := auth.MustUser(r.Context())
	var ws db.Workspace
	err := h.store.InTx(r.Context(), func(q *db.Queries) error {
		var err error
		if ws, err = q.UpdateWorkspaceName(r.Context(), db.UpdateWorkspaceNameParams{ID: a.ID(), Name: name}); err != nil {
			return err
		}
		id := a.ID()
		return audit.Record(r.Context(), q, audit.Event{WorkspaceID: &id, ActorID: &u.ID, Action: audit.WorkspaceUpdated,
			TargetType: "workspace", TargetID: id.String(), Metadata: map[string]any{"name": name}})
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, toDTO(ws, a.Role))
	return nil
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) error {
	a := AccessFrom(r.Context())
	if err := a.Require(PermManage); err != nil {
		return err
	}
	if a.Workspace.IsPersonal {
		return httpx.Conflict("Personal workspaces cannot be deleted.")
	}
	u := auth.MustUser(r.Context())
	err := h.store.InTx(r.Context(), func(q *db.Queries) error {
		id := a.ID()
		// Recorded before the delete; workspace_id becomes NULL via ON DELETE SET NULL,
		// but the row (with slug in metadata) survives.
		if err := audit.Record(r.Context(), q, audit.Event{WorkspaceID: &id, ActorID: &u.ID, Action: audit.WorkspaceDeleted,
			TargetType: "workspace", TargetID: id.String(), Metadata: map[string]any{"slug": a.Workspace.Slug}}); err != nil {
			return err
		}
		return q.DeleteWorkspace(r.Context(), id)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

type memberDTO struct {
	UserID    uuid.UUID `json:"user_id"`
	Login     string    `json:"login"`
	Name      string    `json:"name"`
	AvatarURL string    `json:"avatar_url"`
	Role      string    `json:"role"`
	JoinedAt  time.Time `json:"joined_at"`
}

func (h *Handler) ListMembers(w http.ResponseWriter, r *http.Request) error {
	a := AccessFrom(r.Context())
	rows, err := h.store.Q.ListWorkspaceMembers(r.Context(), a.ID())
	if err != nil {
		return err
	}
	out := make([]memberDTO, 0, len(rows))
	for _, m := range rows {
		out = append(out, memberDTO{UserID: m.ID, Login: m.Login, Name: m.Name, AvatarURL: m.AvatarUrl, Role: string(m.Role), JoinedAt: m.CreatedAt})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"members": out})
	return nil
}

// AddMember adds an existing Aether user (someone who has signed in at least once) by login.
func (h *Handler) AddMember(w http.ResponseWriter, r *http.Request) error {
	a := AccessFrom(r.Context())
	if err := a.Require(PermMembers); err != nil {
		return err
	}
	if a.Workspace.IsPersonal {
		return httpx.Conflict("Personal workspaces have a single member. Create a team workspace to collaborate.")
	}
	var in struct {
		Login string `json:"login"`
		Role  string `json:"role"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	if !ValidRole(in.Role) {
		return httpx.Validation(map[string]string{"role": "must be owner, developer or viewer"})
	}
	login := strings.TrimPrefix(strings.TrimSpace(in.Login), "@")
	target, err := h.store.Q.GetUserByLogin(r.Context(), login)
	if database.IsNotFound(err) {
		return httpx.Validation(map[string]string{"login": "no Aether user with that login; they need to sign in once first"})
	}
	if err != nil {
		return err
	}
	u := auth.MustUser(r.Context())
	err = h.store.InTx(r.Context(), func(q *db.Queries) error {
		id := a.ID()
		if err := q.AddWorkspaceMember(r.Context(), db.AddWorkspaceMemberParams{WorkspaceID: id, UserID: target.ID, Role: db.WorkspaceRole(in.Role)}); err != nil {
			return err
		}
		return audit.Record(r.Context(), q, audit.Event{WorkspaceID: &id, ActorID: &u.ID, Action: audit.MemberAdded,
			TargetType: "user", TargetID: target.ID.String(), Metadata: map[string]any{"login": target.Login, "role": in.Role}})
	})
	if database.IsUniqueViolation(err) {
		return httpx.Conflict(target.Login + " is already a member.")
	}
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, memberDTO{UserID: target.ID, Login: target.Login, Name: target.Name, AvatarURL: target.AvatarUrl, Role: in.Role, JoinedAt: time.Now()})
	return nil
}

func memberParam(r *http.Request) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, "userID"))
	if err != nil {
		return uuid.Nil, httpx.NotFound("Member not found.")
	}
	return id, nil
}

// ensureOwnerRemains locks the owner rows, then fails if the change would leave none.
func ensureOwnerRemains(r *http.Request, q *db.Queries, wsID, target uuid.UUID) error {
	owners, err := q.CountWorkspaceOwnersForUpdate(r.Context(), wsID)
	if err != nil {
		return err
	}
	role, err := q.GetWorkspaceMemberRole(r.Context(), db.GetWorkspaceMemberRoleParams{WorkspaceID: wsID, UserID: target})
	if database.IsNotFound(err) {
		return httpx.NotFound("Member not found.")
	}
	if err != nil {
		return err
	}
	if role == db.WorkspaceRoleOwner && owners <= 1 {
		return httpx.Conflict("A workspace needs at least one owner. Promote someone else first.")
	}
	return nil
}

func (h *Handler) UpdateMember(w http.ResponseWriter, r *http.Request) error {
	a := AccessFrom(r.Context())
	if err := a.Require(PermMembers); err != nil {
		return err
	}
	target, err := memberParam(r)
	if err != nil {
		return err
	}
	var in struct {
		Role string `json:"role"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	if !ValidRole(in.Role) {
		return httpx.Validation(map[string]string{"role": "must be owner, developer or viewer"})
	}
	u := auth.MustUser(r.Context())
	err = h.store.InTx(r.Context(), func(q *db.Queries) error {
		id := a.ID()
		if in.Role != string(db.WorkspaceRoleOwner) {
			if err := ensureOwnerRemains(r, q, id, target); err != nil {
				return err
			}
		}
		n, err := q.UpdateWorkspaceMemberRole(r.Context(), db.UpdateWorkspaceMemberRoleParams{WorkspaceID: id, UserID: target, Role: db.WorkspaceRole(in.Role)})
		if err != nil {
			return err
		}
		if n == 0 {
			return httpx.NotFound("Member not found.")
		}
		return audit.Record(r.Context(), q, audit.Event{WorkspaceID: &id, ActorID: &u.ID, Action: audit.MemberRoleChanged,
			TargetType: "user", TargetID: target.String(), Metadata: map[string]any{"role": in.Role}})
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *Handler) RemoveMember(w http.ResponseWriter, r *http.Request) error {
	a := AccessFrom(r.Context())
	if err := a.Require(PermMembers); err != nil {
		return err
	}
	target, err := memberParam(r)
	if err != nil {
		return err
	}
	u := auth.MustUser(r.Context())
	err = h.store.InTx(r.Context(), func(q *db.Queries) error {
		id := a.ID()
		if err := ensureOwnerRemains(r, q, id, target); err != nil {
			return err
		}
		if _, err := q.RemoveWorkspaceMember(r.Context(), db.RemoveWorkspaceMemberParams{WorkspaceID: id, UserID: target}); err != nil {
			return err
		}
		return audit.Record(r.Context(), q, audit.Event{WorkspaceID: &id, ActorID: &u.ID, Action: audit.MemberRemoved,
			TargetType: "user", TargetID: target.String()})
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

type auditDTO struct {
	ID          int64          `json:"id"`
	Action      string         `json:"action"`
	TargetType  string         `json:"target_type"`
	TargetID    string         `json:"target_id"`
	Metadata    map[string]any `json:"metadata"`
	ActorLogin  *string        `json:"actor_login"`
	ActorAvatar *string        `json:"actor_avatar_url"`
	RequestID   string         `json:"request_id"`
	CreatedAt   time.Time      `json:"created_at"`
}

// ListAudit pages newest-first with a keyset cursor (?before=<id>), which stays fast
// however large the table grows, unlike OFFSET.
func (h *Handler) ListAudit(w http.ResponseWriter, r *http.Request) error {
	a := AccessFrom(r.Context())
	if err := a.Require(PermAuditRead); err != nil {
		return err
	}
	limit := int32(50)
	if l, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && l > 0 && l <= 200 {
		limit = int32(l)
	}
	var before *int64
	if b, err := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64); err == nil {
		before = &b
	}
	rows, err := h.store.Q.ListAuditEvents(r.Context(), db.ListAuditEventsParams{WorkspaceID: ptr(a.ID()), Limit: limit, BeforeID: before})
	if err != nil {
		return err
	}
	out := make([]auditDTO, 0, len(rows))
	for _, e := range rows {
		d := auditDTO{ID: e.ID, Action: e.Action, TargetType: e.TargetType, TargetID: e.TargetID, ActorLogin: e.ActorLogin,
			ActorAvatar: e.ActorAvatarUrl, RequestID: e.RequestID, CreatedAt: e.CreatedAt}
		_ = jsonUnmarshal(e.Metadata, &d.Metadata)
		out = append(out, d)
	}
	var next *int64
	if len(rows) == int(limit) {
		next = &rows[len(rows)-1].ID
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"events": out, "next_before": next})
	return nil
}
