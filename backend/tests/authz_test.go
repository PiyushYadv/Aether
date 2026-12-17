package tests

import "testing"

func TestWorkspaceIsolation(t *testing.T) {
	e := setup(t, nil)
	alice, bob := e.newClient(), e.newClient()
	alice.login("alice")
	bob.login("bob")
	aliceWS := alice.personalWorkspace()
	bobWS := bob.personalWorkspace()
	proj := alice.createProject(aliceWS, "secret-app")

	// Bob cannot see Alice's workspace or project, and gets 404 (not 403) so he can't
	// tell whether the IDs exist.
	expect(t, bob.do("GET", "/api/v1/workspaces/"+aliceWS, nil), 404)
	expect(t, bob.do("GET", "/api/v1/workspaces/"+aliceWS+"/projects", nil), 404)
	expect(t, bob.do("GET", "/api/v1/workspaces/"+aliceWS+"/projects/"+proj, nil), 404)
	expect(t, bob.do("DELETE", "/api/v1/workspaces/"+aliceWS+"/projects/"+proj, nil), 404)
	// Putting Alice's project ID under Bob's own workspace does not work either.
	expect(t, bob.do("GET", "/api/v1/workspaces/"+bobWS+"/projects/"+proj, nil), 404)
	expect(t, bob.do("GET", "/api/v1/workspaces/"+bobWS+"/projects/"+proj+"/environments/production/variables", nil), 404)
	// Garbage IDs are 404 too, not 500.
	expect(t, bob.do("GET", "/api/v1/workspaces/not-a-uuid", nil), 404)

	if n := len(bob.do("GET", "/api/v1/workspaces", nil).Body["workspaces"].([]any)); n != 1 {
		t.Fatalf("bob should only see his own workspace, sees %d", n)
	}
}

func TestRoleEnforcement(t *testing.T) {
	e := setup(t, nil)
	alice, bob := e.newClient(), e.newClient()
	alice.login("alice")
	bobID := bob.login("bob")

	r := alice.do("POST", "/api/v1/workspaces", map[string]string{"name": "Acme Team"})
	expect(t, r, 201)
	team := r.Body["id"].(string)
	base := "/api/v1/workspaces/" + team

	// Members must have signed in once.
	r = alice.do("POST", base+"/members", map[string]string{"login": "dev:nobody", "role": "viewer"})
	expect(t, r, 422)
	expect(t, alice.do("POST", base+"/members", map[string]string{"login": "dev:bob", "role": "viewer"}), 201)
	expect(t, alice.do("POST", base+"/members", map[string]string{"login": "dev:bob", "role": "viewer"}), 409)
	proj := alice.createProject(team, "web")

	// Viewer: read-only.
	expect(t, bob.do("GET", base+"/projects", nil), 200)
	expect(t, bob.do("GET", base+"/projects/"+proj, nil), 200)
	r = bob.do("POST", base+"/projects", map[string]any{"name": "x", "repo_full_name": "o/x", "port": 80})
	expect(t, r, 403)
	if errCode(r) != "forbidden" {
		t.Fatalf("want forbidden, got %v", r.Body)
	}
	expect(t, bob.do("PUT", base+"/projects/"+proj+"/environments/development/variables/A", map[string]any{"value": "1"}), 403)
	expect(t, bob.do("GET", base+"/audit-events", nil), 403)
	expect(t, bob.do("PATCH", base, map[string]string{"name": "Hacked"}), 403)

	// Developer: can build and configure, cannot delete or manage people.
	expect(t, alice.do("PATCH", base+"/members/"+bobID, map[string]string{"role": "developer"}), 204)
	bob.createProject(team, "api")
	expect(t, bob.do("PATCH", base+"/projects/"+proj+"/environments/staging", map[string]any{"max_replicas": 4}), 200)
	expect(t, bob.do("DELETE", base+"/projects/"+proj, nil), 403)
	expect(t, bob.do("POST", base+"/members", map[string]string{"login": "dev:alice", "role": "owner"}), 403)

	// The last owner cannot be demoted or removed.
	aliceID := alice.do("GET", "/api/v1/me", nil).Body["id"].(string)
	expect(t, alice.do("PATCH", base+"/members/"+aliceID, map[string]string{"role": "viewer"}), 409)
	expect(t, alice.do("DELETE", base+"/members/"+aliceID, nil), 409)
	// With a second owner, the first can step down.
	expect(t, alice.do("PATCH", base+"/members/"+bobID, map[string]string{"role": "owner"}), 204)
	expect(t, alice.do("PATCH", base+"/members/"+aliceID, map[string]string{"role": "developer"}), 204)

	// Removing a member takes effect immediately.
	expect(t, bob.do("DELETE", base+"/members/"+aliceID, nil), 204)
	expect(t, alice.do("GET", base, nil), 404)
}

func TestPersonalWorkspaceRules(t *testing.T) {
	e := setup(t, nil)
	alice, bob := e.newClient(), e.newClient()
	alice.login("alice")
	bob.login("bob")
	ws := alice.personalWorkspace()
	expect(t, alice.do("POST", "/api/v1/workspaces/"+ws+"/members", map[string]string{"login": "dev:bob", "role": "viewer"}), 409)
	expect(t, alice.do("DELETE", "/api/v1/workspaces/"+ws, nil), 409)
}
