package tests

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"aether/internal/github"
)

func sha(n int) string { return fmt.Sprintf("%040x", n) }

// githubUser signs a new browser in through the (fake) GitHub OAuth flow, so the user
// has a stored GitHub token that the syncer can use.
func githubUser(t *testing.T, e *env, gh *fakeGitHub, id int64, login string) *client {
	t.Helper()
	gh.user = github.User{ID: id, Login: login}
	c := e.newClient()
	r := c.do("GET", "/api/v1/auth/github/login", nil)
	loc, _ := url.Parse(r.Header.Get("Location"))
	r = c.do("GET", "/api/v1/auth/github/callback?code=good-code&state="+loc.Query().Get("state"), nil)
	if strings.Contains(r.Header.Get("Location"), "error=") {
		t.Fatalf("github sign-in failed: %s", r.Header.Get("Location"))
	}
	return c
}

func deploymentsOf(t *testing.T, c *client, projectID string, sync bool) resp {
	t.Helper()
	method, path := "GET", "/api/v1/projects/"+projectID+"/deployments"
	if sync {
		method, path = "POST", path+"/sync"
	}
	r := c.do(method, path, nil)
	expect(t, r, 200)
	return r
}

func list(r resp) []map[string]any {
	var out []map[string]any
	for _, d := range r.Body["deployments"].([]any) {
		out = append(out, d.(map[string]any))
	}
	return out
}

func TestWorkflowEndpoint(t *testing.T) {
	e := setup(t, nil)
	c := e.newClient()
	c.login("alice")
	r := c.do("POST", "/api/v1/projects", map[string]any{"name": "Web", "repo_full_name": "Octo/Web-App", "port": 3000, "test_command": "npm test"})
	expect(t, r, 201)
	if r.Body["test_command"] != "npm test" {
		t.Fatalf("test_command not saved: %v", r.Body)
	}
	wf := c.do("GET", "/api/v1/projects/"+r.Body["id"].(string)+"/workflow", nil)
	expect(t, wf, 200)
	content := wf.Body["content"].(string)
	if wf.Body["path"] != ".github/workflows/aether.yml" || wf.Body["image_repository"] != "ghcr.io/octo/web-app" ||
		!strings.Contains(content, "needs: test") || !strings.Contains(content, "npm test") {
		t.Fatalf("unexpected workflow: %v", wf.Body)
	}
	expect(t, c.do("POST", "/api/v1/projects", map[string]any{"name": "X", "repo_full_name": "o/x", "port": 80,
		"test_command": "echo ${{ secrets.GITHUB_TOKEN }}"}), 422)
}

func TestBuildsBecomeDeployments(t *testing.T) {
	gh := &fakeGitHub{}
	e := setup(t, gh)
	c := githubUser(t, e, gh, 1, "ada")
	proj := c.createProject("app")
	repo := "octo/app"

	// Runs from before the project existed, of other events, or other branches are ignored.
	e.gh.setRun(repo, runSpec{id: 1, sha: sha(1), status: "completed", conclusion: "success", created: time.Now().Add(-time.Hour)})
	e.gh.setRun(repo, runSpec{id: 2, sha: sha(2), status: "completed", conclusion: "success", event: "pull_request"})
	e.gh.setRun(repo, runSpec{id: 3, sha: sha(3), status: "completed", conclusion: "success", branch: "feature"})
	// A push being built right now.
	e.gh.setRun(repo, runSpec{id: 10, sha: sha(10), status: "in_progress", message: "Add greeting\n\nLonger body"})

	r := deploymentsOf(t, c, proj, true)
	ds := list(r)
	if len(ds) != 1 || ds[0]["status"] != "building" || ds[0]["commit_sha"] != sha(10) ||
		ds[0]["commit_message"] != "Add greeting" || ds[0]["commit_author"] != "Ada Lovelace" ||
		ds[0]["image"] != "ghcr.io/octo/app:"+sha(10) || ds[0]["started_at"] == nil {
		t.Fatalf("unexpected deployments: %v", ds)
	}
	if r.Body["sync_error"] != nil || r.Body["last_synced_at"] == nil {
		t.Fatalf("sync state: %v", r.Body)
	}

	// Polling the same run again changes nothing.
	if n := len(list(deploymentsOf(t, c, proj, true))); n != 1 {
		t.Fatalf("duplicate deployment after second sync: %d", n)
	}

	// The run passes: building → built.
	e.gh.setRun(repo, runSpec{id: 10, sha: sha(10), status: "completed", conclusion: "success", message: "Add greeting"})
	// A second push fails its tests; a third is cancelled.
	e.gh.setRun(repo, runSpec{id: 11, sha: sha(11), status: "completed", conclusion: "failure"})
	e.gh.setJobs(11, 1, map[string]string{"test": "failure", "build": "skipped"})
	e.gh.setRun(repo, runSpec{id: 12, sha: sha(12), status: "completed", conclusion: "cancelled"})

	ds = list(deploymentsOf(t, c, proj, true))
	if len(ds) != 3 {
		t.Fatalf("want 3 deployments, got %d: %v", len(ds), ds)
	}
	byRun := map[float64]map[string]any{}
	for _, d := range ds {
		byRun[d["workflow_run_id"].(float64)] = d
	}
	if d := byRun[10]; d["status"] != "built" || d["built_at"] == nil || d["error"] != nil {
		t.Fatalf("run 10: %v", d)
	}
	if d := byRun[11]; d["status"] != "failed" || !strings.HasPrefix(d["error"].(string), "Tests failed") || d["finished_at"] == nil {
		t.Fatalf("run 11: %v", d)
	}
	if d := byRun[12]; d["status"] != "failed" || !strings.Contains(d["error"].(string), "cancelled") {
		t.Fatalf("run 12: %v", d)
	}
	// Newest first.
	if ds[0]["workflow_run_id"].(float64) != 12 || ds[2]["workflow_run_id"].(float64) != 10 {
		t.Fatalf("wrong order: %v %v %v", ds[0]["workflow_run_id"], ds[1]["workflow_run_id"], ds[2]["workflow_run_id"])
	}

	// A failed deployment is final. Re-running the failed run on GitHub is a new attempt,
	// recorded as a new deployment instead of rewriting history.
	e.gh.setRun(repo, runSpec{id: 11, attempt: 2, sha: sha(11), status: "completed", conclusion: "success"})
	ds = list(deploymentsOf(t, c, proj, true))
	if len(ds) != 4 || ds[0]["workflow_run_id"].(float64) != 11 || ds[0]["run_attempt"].(float64) != 2 || ds[0]["status"] != "built" {
		t.Fatalf("re-run not recorded as a new attempt: %v", ds[0])
	}
	var stillFailed string
	_ = e.pool.QueryRow(context.Background(), "SELECT status FROM deployments WHERE workflow_run_id = 11 AND run_attempt = 1").Scan(&stillFailed)
	if stillFailed != "failed" {
		t.Fatalf("first attempt changed to %s", stillFailed)
	}

	// One deployment by ID; a random ID is 404.
	one := c.do("GET", "/api/v1/projects/"+proj+"/deployments/"+ds[0]["id"].(string), nil)
	expect(t, one, 200)
	expect(t, c.do("GET", "/api/v1/projects/"+proj+"/deployments/00000000-0000-0000-0000-000000000000", nil), 404)
}

// A build whose run dropped out of the latest page is still finished, by asking GitHub
// for that run attempt directly; a deleted run fails instead of staying "building".
func TestBuildingDeploymentsAreNotForgotten(t *testing.T) {
	gh := &fakeGitHub{}
	e := setup(t, gh)
	c := githubUser(t, e, gh, 1, "ada")
	proj := c.createProject("app")
	repo := "octo/app"

	e.gh.setRun(repo, runSpec{id: 20, sha: sha(20), status: "in_progress"})
	e.gh.setRun(repo, runSpec{id: 21, sha: sha(21), status: "in_progress"})
	deploymentsOf(t, c, proj, true)

	e.gh.removeRun(repo, 20)
	e.gh.finishRemovedAttempt(repo, 20, 1, "success")
	e.gh.removeRun(repo, 21)
	e.gh.deleteRun(repo, 21, 1)

	status := map[float64]map[string]any{}
	for _, d := range list(deploymentsOf(t, c, proj, true)) {
		status[d["workflow_run_id"].(float64)] = d
	}
	if status[20]["status"] != "built" {
		t.Fatalf("run 20: %v", status[20])
	}
	if status[21]["status"] != "failed" || !strings.Contains(status[21]["error"].(string), "deleted") {
		t.Fatalf("run 21: %v", status[21])
	}
}

func TestSyncProblemsAreShown(t *testing.T) {
	gh := &fakeGitHub{}
	e := setup(t, gh)

	// Development-login users have no GitHub token.
	dev := e.newClient()
	dev.login("dave")
	devProj := dev.createProject("devapp")
	before := e.gh.callCount()
	r := deploymentsOf(t, dev, devProj, true)
	if msg, _ := r.Body["sync_error"].(string); !strings.Contains(msg, "Sign in with GitHub") {
		t.Fatalf("dev user sync_error = %v", r.Body["sync_error"])
	}
	if e.gh.callCount() != before {
		t.Fatal("GitHub was called without a token")
	}

	// The workflow file is not in the repository yet.
	c := githubUser(t, e, gh, 1, "ada")
	proj := c.createProject("app")
	e.gh.missing["octo/app"] = true
	r = deploymentsOf(t, c, proj, true)
	if msg, _ := r.Body["sync_error"].(string); !strings.Contains(msg, ".github/workflows/aether.yml") {
		t.Fatalf("missing workflow sync_error = %v", r.Body["sync_error"])
	}
	// The project endpoint carries the same state for the dashboard.
	if p := c.do("GET", "/api/v1/projects/"+proj, nil); p.Body["sync_error"] == nil {
		t.Fatal("project does not show sync_error")
	}

	// Fixed: the error clears on the next sync.
	delete(e.gh.missing, "octo/app")
	r = deploymentsOf(t, c, proj, true)
	if r.Body["sync_error"] != nil {
		t.Fatalf("sync_error not cleared: %v", r.Body["sync_error"])
	}
}

// The background loop polls only projects whose owner has a GitHub token.
func TestBackgroundSync(t *testing.T) {
	gh := &fakeGitHub{}
	e := setup(t, gh)
	c := githubUser(t, e, gh, 1, "ada")
	proj := c.createProject("app")
	dev := e.newClient()
	dev.login("dave")
	devProj := dev.createProject("devapp")
	e.gh.setRun("octo/app", runSpec{id: 30, sha: sha(30), status: "completed", conclusion: "success"})

	e.syncer.SyncAll(context.Background())

	if ds := list(deploymentsOf(t, c, proj, false)); len(ds) != 1 || ds[0]["status"] != "built" {
		t.Fatalf("background sync did not record the build: %v", ds)
	}
	if r := deploymentsOf(t, dev, devProj, false); r.Body["last_synced_at"] != nil {
		t.Fatal("dev-login project should not be polled in the background")
	}
}

// An expired GitHub token is refreshed (once, under a row lock) before calling GitHub.
func TestExpiredTokenIsRefreshed(t *testing.T) {
	gh := &fakeGitHub{}
	e := setup(t, gh)
	c := githubUser(t, e, gh, 1, "ada")
	proj := c.createProject("app")
	ctx := context.Background()
	var before []byte
	_ = e.pool.QueryRow(ctx, "SELECT access_token_enc FROM github_tokens").Scan(&before)
	if _, err := e.pool.Exec(ctx, "UPDATE github_tokens SET access_expires_at = now() - interval '1 minute'"); err != nil {
		t.Fatal(err)
	}

	deploymentsOf(t, c, proj, true)
	if gh.refreshes != 1 || e.gh.lastToken() != "ghu_refreshedtoken" {
		t.Fatalf("refreshes=%d token used=%q", gh.refreshes, e.gh.lastToken())
	}
	var after []byte
	var expires time.Time
	_ = e.pool.QueryRow(ctx, "SELECT access_token_enc, access_expires_at FROM github_tokens").Scan(&after, &expires)
	if string(after) == string(before) || time.Until(expires) < 7*time.Hour || strings.Contains(string(after), "ghu_") {
		t.Fatal("refreshed token was not stored encrypted with its new expiry")
	}
	// The new token is valid now, so the next sync does not refresh again.
	deploymentsOf(t, c, proj, true)
	if gh.refreshes != 1 {
		t.Fatalf("refreshed again: %d", gh.refreshes)
	}
}

func TestDeploymentsArePrivate(t *testing.T) {
	gh := &fakeGitHub{}
	e := setup(t, gh)
	alice := githubUser(t, e, gh, 1, "alice")
	proj := alice.createProject("app")
	e.gh.setRun("octo/app", runSpec{id: 40, sha: sha(40), status: "in_progress"})
	did := list(deploymentsOf(t, alice, proj, true))[0]["id"].(string)

	bob := githubUser(t, e, gh, 2, "bob")
	for _, req := range [][2]string{
		{"GET", "/deployments"}, {"POST", "/deployments/sync"}, {"GET", "/workflow"}, {"GET", "/deployments/" + did},
	} {
		if r := bob.do(req[0], "/api/v1/projects/"+proj+req[1], nil); r.Status != 404 {
			t.Errorf("%s %s by non-owner: %d", req[0], req[1], r.Status)
		}
	}
}
