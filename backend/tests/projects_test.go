package tests

import (
	"context"
	"strings"
	"testing"
)

func TestProjectLifecycle(t *testing.T) {
	e := setup(t, nil)
	c := e.newClient()
	c.login("alice")
	ws := c.personalWorkspace()
	base := "/api/v1/workspaces/" + ws + "/projects"

	r := c.do("POST", base, map[string]any{"name": "Payments API", "repo_full_name": "octo/payments", "port": 8080, "default_branch": "main"})
	expect(t, r, 201)
	id := r.Body["id"].(string)
	if r.Body["slug"] != "payments-api" || r.Body["dockerfile_path"] != "Dockerfile" || r.Body["health_check_path"] != "/healthz" {
		t.Fatalf("defaults not applied: %v", r.Body)
	}
	envs := r.Body["environments"].([]any)
	if len(envs) != 3 {
		t.Fatalf("want 3 environments, got %d", len(envs))
	}
	for _, x := range envs {
		env := x.(map[string]any)
		ns := env["namespace"].(string)
		if !strings.HasPrefix(ns, "ae-payments-api-") || len(ns) > 63 {
			t.Errorf("bad namespace %q", ns)
		}
		if env["name"] == "production" && (env["min_replicas"].(float64) != 2 || env["auto_deploy"] != false) {
			t.Errorf("production defaults wrong: %v", env)
		}
		if env["name"] == "development" && env["auto_deploy"] != true {
			t.Errorf("development should auto-deploy: %v", env)
		}
	}

	// Duplicate slug in the same workspace.
	r = c.do("POST", base, map[string]any{"name": "Payments API", "repo_full_name": "octo/payments", "port": 8080})
	expect(t, r, 422)

	// Partial update; immutable fields refused.
	r = c.do("PATCH", base+"/"+id, map[string]any{"port": 9090})
	expect(t, r, 200)
	if r.Body["port"].(float64) != 9090 || r.Body["name"] != "Payments API" {
		t.Fatalf("partial update failed: %v", r.Body)
	}
	expect(t, c.do("PATCH", base+"/"+id, map[string]any{"repo_full_name": "evil/repo"}), 422)

	// Environment validation: request > limit, min > max.
	r = c.do("PATCH", base+"/"+id+"/environments/production", map[string]any{"cpu_request_millicores": 900, "min_replicas": 9})
	expect(t, r, 422)
	fields := r.Body["error"].(map[string]any)["fields"].(map[string]any)
	if fields["cpu_request_millicores"] == nil || fields["min_replicas"] == nil {
		t.Fatalf("expected field errors, got %v", fields)
	}
	expect(t, c.do("PATCH", base+"/"+id+"/environments/qa", map[string]any{"min_replicas": 1}), 404)

	expect(t, c.do("DELETE", base+"/"+id, nil), 204)
	expect(t, c.do("GET", base+"/"+id, nil), 404)
}

func TestProjectInputValidation(t *testing.T) {
	e := setup(t, nil)
	c := e.newClient()
	c.login("alice")
	base := "/api/v1/workspaces/" + c.personalWorkspace() + "/projects"

	r := c.do("POST", base, map[string]any{
		"name": "x", "repo_full_name": "no-slash", "port": 0, "dockerfile_path": "../../etc/passwd",
		"default_branch": "-x", "health_check_path": "nope",
	})
	expect(t, r, 422)
	fields := r.Body["error"].(map[string]any)["fields"].(map[string]any)
	for _, f := range []string{"repo_full_name", "port", "dockerfile_path", "default_branch", "health_check_path"} {
		if fields[f] == nil {
			t.Errorf("expected error for %s: %v", f, fields)
		}
	}
	expect(t, c.do("POST", base, map[string]any{"name": "x", "unknown": true}), 400)
	r = c.do("POST", base, nil, "Content-Type", "text/plain")
	if r.Status != 415 && r.Status != 400 {
		t.Fatalf("non-JSON body should be rejected, got %d", r.Status)
	}
}

func TestSecretVariablesAreWriteOnlyAndEncrypted(t *testing.T) {
	e := setup(t, nil)
	c := e.newClient()
	c.login("alice")
	ws := c.personalWorkspace()
	proj := c.createProject(ws, "api")
	vars := "/api/v1/workspaces/" + ws + "/projects/" + proj + "/environments/production/variables"

	expect(t, c.do("PUT", vars+"/LOG_LEVEL", map[string]any{"value": "debug"}), 201)
	r := c.do("PUT", vars+"/DATABASE_PASSWORD", map[string]any{"value": "hunter2-very-secret", "is_secret": true})
	expect(t, r, 201)
	if r.Body["value"] != nil {
		t.Fatalf("secret echoed back on write: %v", r.Body)
	}
	expect(t, c.do("PUT", vars+"/LOG_LEVEL", map[string]any{"value": "info"}), 200)
	expect(t, c.do("PUT", vars+"/1BAD", map[string]any{"value": "x"}), 422)

	r = c.do("GET", vars, nil)
	expect(t, r, 200)
	got := map[string]any{}
	for _, v := range r.Body["variables"].([]any) {
		m := v.(map[string]any)
		got[m["key"].(string)] = m["value"]
	}
	if got["LOG_LEVEL"] != "info" || got["DATABASE_PASSWORD"] != nil {
		t.Fatalf("unexpected variables: %v", got)
	}

	// Nothing in the database or the audit log contains the plaintext.
	var leaks int
	_ = e.pool.QueryRow(context.Background(), `SELECT count(*) FROM environment_variables WHERE position('hunter2' in encode(value_enc,'escape')) > 0`).Scan(&leaks)
	if leaks != 0 {
		t.Fatal("secret stored in plaintext")
	}
	_ = e.pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_events WHERE metadata::text LIKE '%hunter2%'`).Scan(&leaks)
	if leaks != 0 {
		t.Fatal("secret written to the audit log")
	}

	// Ciphertext is bound to its row: copying it to another key makes it undecryptable.
	_, err := e.pool.Exec(context.Background(), `UPDATE environment_variables SET value_enc = (SELECT value_enc FROM environment_variables WHERE key='DATABASE_PASSWORD'), is_secret=false WHERE key='LOG_LEVEL'`)
	if err != nil {
		t.Fatal(err)
	}
	expect(t, c.do("GET", vars, nil), 500)

	expect(t, c.do("DELETE", vars+"/LOG_LEVEL", nil), 204)
	expect(t, c.do("DELETE", vars+"/LOG_LEVEL", nil), 404)
}

func TestAuditTrail(t *testing.T) {
	e := setup(t, nil)
	c := e.newClient()
	c.login("alice")
	ws := c.personalWorkspace()
	proj := c.createProject(ws, "api")
	c.do("PUT", "/api/v1/workspaces/"+ws+"/projects/"+proj+"/environments/staging/variables/TOKEN", map[string]any{"value": "abc", "is_secret": true})

	r := c.do("GET", "/api/v1/workspaces/"+ws+"/audit-events", nil)
	expect(t, r, 200)
	var actions []string
	for _, ev := range r.Body["events"].([]any) {
		m := ev.(map[string]any)
		actions = append(actions, m["action"].(string))
		if m["actor_login"] != "dev:alice" || m["request_id"] == "" {
			t.Errorf("event missing actor or request id: %v", m)
		}
	}
	want := []string{"variable.set", "project.created", "workspace.created"}
	if strings.Join(actions, ",") != strings.Join(want, ",") {
		t.Fatalf("audit actions = %v, want %v", actions, want)
	}

	// Keyset pagination.
	r = c.do("GET", "/api/v1/workspaces/"+ws+"/audit-events?limit=2", nil)
	if len(r.Body["events"].([]any)) != 2 || r.Body["next_before"] == nil {
		t.Fatalf("first page wrong: %v", r.Body)
	}
	next := int(r.Body["next_before"].(float64))
	r = c.do("GET", "/api/v1/workspaces/"+ws+"/audit-events?limit=2&before="+itoa(next), nil)
	if len(r.Body["events"].([]any)) != 1 {
		t.Fatalf("second page wrong: %v", r.Body)
	}
}
