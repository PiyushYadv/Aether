// Package workspaces is the tenancy boundary. Every resource (project, environment,
// deployment) belongs to exactly one workspace, and every request for one goes
// through Middleware, which proves the caller is a member before any handler runs.
package workspaces

import (
	"context"

	"github.com/google/uuid"

	"aether/internal/database/db"
	"aether/internal/platform/httpx"
)

type Permission string

const (
	PermRead          Permission = "workspace:read"    // see projects, environments, deployments, non-secret values
	PermProjectWrite  Permission = "project:write"     // create/edit projects, environments, variables
	PermProjectDelete Permission = "project:delete"    // delete a project
	PermDeploy        Permission = "deployment:create" // deploy, cancel, roll back
	PermManage        Permission = "workspace:manage"  // rename/delete workspace
	PermMembers       Permission = "members:manage"    // add/remove members, change roles
	PermAuditRead     Permission = "audit:read"        // read the audit log
)

// rolePermissions is the whole authorization policy in one table, so it can be reviewed
// (and tested) at a glance.
var rolePermissions = map[db.WorkspaceRole]map[Permission]bool{
	db.WorkspaceRoleOwner: {
		PermRead: true, PermProjectWrite: true, PermProjectDelete: true, PermDeploy: true,
		PermManage: true, PermMembers: true, PermAuditRead: true,
	},
	db.WorkspaceRoleDeveloper: {
		PermRead: true, PermProjectWrite: true, PermDeploy: true,
	},
	db.WorkspaceRoleViewer: {
		PermRead: true,
	},
}

func Can(role db.WorkspaceRole, p Permission) bool { return rolePermissions[role][p] }

func PermissionsFor(role db.WorkspaceRole) []Permission {
	out := []Permission{}
	for _, p := range []Permission{PermRead, PermProjectWrite, PermProjectDelete, PermDeploy, PermManage, PermMembers, PermAuditRead} {
		if Can(role, p) {
			out = append(out, p)
		}
	}
	return out
}

func ValidRole(r string) bool {
	_, ok := rolePermissions[db.WorkspaceRole(r)]
	return ok
}

// Access is what Middleware puts on the request context: the workspace and the caller's role in it.
type Access struct {
	Workspace db.Workspace
	Role      db.WorkspaceRole
}

func (a Access) ID() uuid.UUID { return a.Workspace.ID }

// Require returns 403 unless the caller's role grants p. The caller is already known to
// be a member (Middleware returned 404 otherwise), so 403 leaks nothing.
func (a Access) Require(p Permission) error {
	if !Can(a.Role, p) {
		return httpx.Forbidden("Your role (" + string(a.Role) + ") does not allow this action.")
	}
	return nil
}

type ctxKey struct{}

func WithAccess(ctx context.Context, a Access) context.Context {
	return context.WithValue(ctx, ctxKey{}, a)
}

func AccessFrom(ctx context.Context) Access {
	a, ok := ctx.Value(ctxKey{}).(Access)
	if !ok {
		panic("workspaces: handler reached without workspace access check")
	}
	return a
}
