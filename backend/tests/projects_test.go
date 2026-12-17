package tests

import (
	"strings"
	"testing"
)

func TestProjectLifecycle(t *testing.T) {
	e := setup(t, nil)
	c := e.newClient()
	c.login("alice")

	expect(t, c.do("GET", "/api/v1/projects", nil), 200)
	r := c.do("POST", "/api/v1/projects", map[string]any{"name": "Payments API", "repo_full_name": "octo/payments", "port": 8080})
	expect(t, r, 201)
	id := r.Body["id"].(string)
	if r.Body["slug"] != "payments-api" || r.Body["branch"] != "main" || r.Body["dockerfile_path"] != "Dockerfile" ||
		r.Body["health_check_path"] != "/healthz" || r.Body["replicas"].(float64) != 1 {
		t.Fatalf("defaults not applied: %v", r.Body)
	}
	if ns := r.Body["namespace"].(string); !strings.HasPrefix(ns, "aether-payments-api-") || len(ns) > 63 {
		t.Fatalf("bad namespace %q", ns)
	}

	// Same name again: the derived slug gets a suffix instead of failing.
	r = c.do("POST", "/api/v1/projects", map[string]any{"name": "Payments API", "repo_full_name": "octo/payments", "port": 8080})
	expect(t, r, 201)
	if s := r.Body["slug"].(string); s == "payments-api" || !strings.HasPrefix(s, "payments-api-") {
		t.Fatalf("expected suffixed slug, got %q", s)
	}
	// An explicit duplicate slug is a validation error.
	expect(t, c.do("POST", "/api/v1/projects", map[string]any{"name": "P", "slug": "payments-api", "repo_full_name": "octo/p", "port": 80}), 422)

	list := c.do("GET", "/api/v1/projects", nil).Body["projects"].([]any)
	if len(list) != 2 {
		t.Fatalf("want 2 projects, got %d", len(list))
	}

	// Partial update; slug and repository are fixed.
	r = c.do("PATCH", "/api/v1/projects/"+id, map[string]any{"port": 9090, "replicas": 3})
	expect(t, r, 200)
	if r.Body["port"].(float64) != 9090 || r.Body["replicas"].(float64) != 3 || r.Body["name"] != "Payments API" {
		t.Fatalf("partial update failed: %v", r.Body)
	}
	expect(t, c.do("PATCH", "/api/v1/projects/"+id, map[string]any{"repo_full_name": "evil/repo"}), 422)
	expect(t, c.do("PATCH", "/api/v1/projects/"+id, map[string]any{"replicas": 50}), 422)

	expect(t, c.do("DELETE", "/api/v1/projects/"+id, nil), 204)
	expect(t, c.do("GET", "/api/v1/projects/"+id, nil), 404)
	expect(t, c.do("GET", "/api/v1/projects/not-a-uuid", nil), 404)
}

// TestProjectsArePrivateToTheirOwner is the authorization test: every route that takes
// a project ID must answer 404 to anyone but the owner, without changing anything.
func TestProjectsArePrivateToTheirOwner(t *testing.T) {
	e := setup(t, nil)
	alice, bob := e.newClient(), e.newClient()
	alice.login("alice")
	bob.login("bob")
	id := alice.createProject("secret-app")

	if n := len(bob.do("GET", "/api/v1/projects", nil).Body["projects"].([]any)); n != 0 {
		t.Fatalf("bob can list alice's projects (%d)", n)
	}
	for _, m := range []struct {
		method string
		body   any
	}{{"GET", nil}, {"PATCH", map[string]any{"name": "pwned"}}, {"DELETE", nil}} {
		r := bob.do(m.method, "/api/v1/projects/"+id, m.body)
		if r.Status != 404 || errCode(r) != "not_found" {
			t.Errorf("%s by non-owner: want 404 not_found, got %d %v", m.method, r.Status, r.Body)
		}
	}
	r := alice.do("GET", "/api/v1/projects/"+id, nil)
	expect(t, r, 200)
	if r.Body["name"] != "App secret-app" {
		t.Fatalf("project changed by non-owner: %v", r.Body)
	}
	// Anonymous callers get 401, not 404.
	expect(t, e.newClient().do("GET", "/api/v1/projects/"+id, nil), 401)
}

func TestProjectInputValidation(t *testing.T) {
	e := setup(t, nil)
	c := e.newClient()
	c.login("alice")

	r := c.do("POST", "/api/v1/projects", map[string]any{
		"name": "x", "repo_full_name": "no-slash", "port": 0, "dockerfile_path": "../../etc/passwd",
		"branch": "-x", "health_check_path": "nope", "cpu_millicores": 99999,
	})
	expect(t, r, 422)
	fields := r.Body["error"].(map[string]any)["fields"].(map[string]any)
	for _, f := range []string{"repo_full_name", "port", "dockerfile_path", "branch", "health_check_path", "cpu_millicores"} {
		if fields[f] == nil {
			t.Errorf("expected error for %s: %v", f, fields)
		}
	}
	expect(t, c.do("POST", "/api/v1/projects", map[string]any{"name": "x", "unknown": true}), 400)
	r = c.do("POST", "/api/v1/projects", nil, "Content-Type", "text/plain")
	if r.Status != 415 && r.Status != 400 {
		t.Fatalf("non-JSON body should be rejected, got %d", r.Status)
	}
}
