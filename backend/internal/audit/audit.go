// Package audit records security-relevant actions. Callers pass the transaction's
// queries so the audit row commits or rolls back together with the change it describes.
package audit

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	"aether/internal/database/db"
	"aether/internal/platform/httpx"
)

// Actions. Keep these stable: they are filtered on in the UI and in any log pipeline.
const (
	UserSignedIn       = "user.signed_in"
	UserSignedOut      = "user.signed_out"
	WorkspaceCreated   = "workspace.created"
	WorkspaceUpdated   = "workspace.updated"
	WorkspaceDeleted   = "workspace.deleted"
	MemberAdded        = "member.added"
	MemberRoleChanged  = "member.role_changed"
	MemberRemoved      = "member.removed"
	ProjectCreated     = "project.created"
	ProjectUpdated     = "project.updated"
	ProjectDeleted     = "project.deleted"
	EnvironmentUpdated = "environment.updated"
	VariableSet        = "variable.set"
	VariableDeleted    = "variable.deleted"
)

type Event struct {
	WorkspaceID *uuid.UUID
	ActorID     *uuid.UUID
	Action      string
	TargetType  string
	TargetID    string
	// Metadata must never contain secret values. Record keys and flags, not values.
	Metadata map[string]any
}

func Record(ctx context.Context, q *db.Queries, e Event) error {
	meta := []byte("{}")
	if len(e.Metadata) > 0 {
		var err error
		if meta, err = json.Marshal(e.Metadata); err != nil {
			return err
		}
	}
	return q.InsertAuditEvent(ctx, db.InsertAuditEventParams{
		WorkspaceID: e.WorkspaceID,
		ActorUserID: e.ActorID,
		Action:      e.Action,
		TargetType:  e.TargetType,
		TargetID:    e.TargetID,
		Metadata:    meta,
		Ip:          httpx.ClientIP(ctx),
		RequestID:   httpx.RequestID(ctx),
	})
}
