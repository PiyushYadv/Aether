package workspaces

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"aether/internal/audit"
	"aether/internal/database/db"
)

// Provisioner implements auth.Provisioner.
type Provisioner struct{}

func (Provisioner) CreatePersonalWorkspace(ctx context.Context, q *db.Queries, userID uuid.UUID, login string) error {
	_, err := createWorkspace(ctx, q, userID, login, "Personal", true)
	return err
}

// createWorkspace creates a workspace with the creator as owner, inside the caller's
// transaction. If the slug is taken it retries with a random suffix.
func createWorkspace(ctx context.Context, q *db.Queries, creator uuid.UUID, slugSource, name string, personal bool) (db.Workspace, error) {
	slug := Slugify(slugSource, "workspace")
	for attempt := 0; ; attempt++ {
		exists, err := q.WorkspaceSlugExists(ctx, slug)
		if err != nil {
			return db.Workspace{}, err
		}
		if !exists {
			break
		}
		if attempt == 5 {
			return db.Workspace{}, fmt.Errorf("could not find a free slug for %q", slugSource)
		}
		slug = WithSuffix(Slugify(slugSource, "workspace"))
	}
	ws, err := q.CreateWorkspace(ctx, db.CreateWorkspaceParams{Slug: slug, Name: name, IsPersonal: personal, CreatedBy: &creator})
	if err != nil {
		return db.Workspace{}, err
	}
	if err := q.AddWorkspaceMember(ctx, db.AddWorkspaceMemberParams{WorkspaceID: ws.ID, UserID: creator, Role: db.WorkspaceRoleOwner}); err != nil {
		return db.Workspace{}, err
	}
	err = audit.Record(ctx, q, audit.Event{WorkspaceID: &ws.ID, ActorID: &creator, Action: audit.WorkspaceCreated,
		TargetType: "workspace", TargetID: ws.ID.String(), Metadata: map[string]any{"slug": ws.Slug, "personal": personal}})
	return ws, err
}
