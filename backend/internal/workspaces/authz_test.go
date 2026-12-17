package workspaces

import (
	"testing"

	"aether/internal/database/db"
)

func TestRolePolicy(t *testing.T) {
	type row struct {
		perm                     Permission
		owner, developer, viewer bool
	}
	policy := []row{
		{PermRead, true, true, true},
		{PermProjectWrite, true, true, false},
		{PermDeploy, true, true, false},
		{PermProjectDelete, true, false, false},
		{PermManage, true, false, false},
		{PermMembers, true, false, false},
		{PermAuditRead, true, false, false},
	}
	for _, r := range policy {
		for role, want := range map[db.WorkspaceRole]bool{
			db.WorkspaceRoleOwner: r.owner, db.WorkspaceRoleDeveloper: r.developer, db.WorkspaceRoleViewer: r.viewer,
		} {
			if got := Can(role, r.perm); got != want {
				t.Errorf("Can(%s, %s) = %v, want %v", role, r.perm, got, want)
			}
		}
	}
	if Can("admin", PermRead) {
		t.Error("unknown role must have no permissions")
	}
}

func TestSlugify(t *testing.T) {
	cases := map[string]string{
		"Acme Corp":            "acme-corp",
		"dev:alice":            "dev-alice",
		"  --Hello__World--  ": "hello-world",
		"Ünïcödé":              "n-c-d",
		"":                     "workspace",
		"!!!":                  "workspace",
		"a-very-long-name-that-goes-on-and-on-and-on-forever": "a-very-long-name-that-goes-on-and-on-and",
	}
	for in, want := range cases {
		if got := Slugify(in, "workspace"); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", in, got, want)
		}
	}
}
