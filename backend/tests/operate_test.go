package tests

import (
	"context"
	"strings"
	"testing"
	"time"

	"aether/internal/deployments"
	"aether/internal/kube"
)

// addPod puts a pod of the app into the fake cluster.
func (f *fakeCluster) addPod(ns, name, image string, ready bool, restarts int32, lastExit *int32) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := kube.Pod{}
	p.Metadata.Name = name
	p.Metadata.CreationTimestamp = time.Now().Add(-time.Duration(len(f.pods[ns])+1) * time.Minute)
	p.Spec.Containers = []kube.Container{{Name: "app", Image: image}}
	p.Spec.NodeName = "aether-control-plane"
	p.Status.Phase = "Running"
	cs := kube.ContainerStatus{Name: "app", Ready: ready, RestartCount: restarts}
	if lastExit != nil {
		cs.LastState.Terminated = &struct {
			Reason   string `json:"reason"`
			ExitCode int32  `json:"exitCode"`
		}{Reason: "Error", ExitCode: *lastExit}
	}
	p.Status.ContainerStatuses = []kube.ContainerStatus{cs}
	f.pods[ns] = append(f.pods[ns], p)
}

func TestPodStatusAndLogs(t *testing.T) {
	gh := &fakeGitHub{}
	e := setup(t, gh)
	c := githubUser(t, e, gh, 7, "ada")
	id := c.createProject("app")
	ns := c.do("GET", "/api/v1/projects/"+id, nil).Body["namespace"].(string)
	image := "ghcr.io/octo/app:" + sha(5)

	// Not deployed yet: connected, but nothing there.
	r := c.do("GET", "/api/v1/projects/"+id+"/status", nil)
	expect(t, r, 200)
	if r.Body["cluster"] != "connected" || r.Body["deployment"] != nil || len(r.Body["pods"].([]any)) != 0 {
		t.Fatalf("expected an empty connected status: %v", r.Body)
	}

	e.kube.rolledOut(ns, image)
	exit := int32(1)
	e.kube.addPod(ns, "app-abc-1", image, true, 2, &exit)
	e.kube.logs[ns+"/app-abc-1/false"] = "2026-12-17T10:00:00Z listening on :8080\n"
	e.kube.logs[ns+"/app-abc-1/true"] = "2026-12-17T09:59:00Z panic: boom\n"

	r = c.do("GET", "/api/v1/projects/"+id+"/status", nil)
	dep := r.Body["deployment"].(map[string]any)
	pod := r.Body["pods"].([]any)[0].(map[string]any)
	if dep["version"] != sha(5) || dep["ready"].(float64) != 1 || pod["name"] != "app-abc-1" || pod["restarts"].(float64) != 2 ||
		pod["last_exit_code"].(float64) != 1 || pod["version"] != sha(5) || pod["ready"] != true {
		t.Fatalf("unexpected status: %v", r.Body)
	}

	r = c.do("GET", "/api/v1/projects/"+id+"/pods/app-abc-1/logs", nil)
	expect(t, r, 200)
	if !strings.Contains(r.Body["logs"].(string), "listening on :8080") || e.kube.logArgs != ns+"/app-abc-1 container=app tail=200 previous=false" {
		t.Fatalf("logs: %v (%s)", r.Body, e.kube.logArgs)
	}
	// Why did it restart? The previous container's logs.
	r = c.do("GET", "/api/v1/projects/"+id+"/pods/app-abc-1/logs?previous=true&tail=50", nil)
	if !strings.Contains(r.Body["logs"].(string), "panic: boom") || !strings.HasSuffix(e.kube.logArgs, "tail=50 previous=true") {
		t.Fatalf("previous logs: %v (%s)", r.Body, e.kube.logArgs)
	}

	// Only this project's pods, valid names and sizes.
	delete(e.kube.logs, ns+"/app-abc-1/true")
	expect(t, c.do("GET", "/api/v1/projects/"+id+"/pods/app-abc-1/logs?previous=true", nil), 404)
	expect(t, c.do("GET", "/api/v1/projects/"+id+"/pods/coredns-1/logs", nil), 404)
	expect(t, c.do("GET", "/api/v1/projects/"+id+"/pods/..%2Fsecret/logs", nil), 404)
	expect(t, c.do("GET", "/api/v1/projects/"+id+"/pods/app-abc-1/logs?tail=100000", nil), 400)
	other := e.newClient()
	other.login("mallory")
	expect(t, other.do("GET", "/api/v1/projects/"+id+"/status", nil), 404)
	expect(t, other.do("GET", "/api/v1/projects/"+id+"/pods/app-abc-1/logs", nil), 404)

	// Cluster down: said plainly, no stale data.
	e.kube.err = context.DeadlineExceeded
	r = c.do("GET", "/api/v1/projects/"+id+"/status", nil)
	if r.Body["cluster"] != "unreachable" || r.Body["deployment"] != nil {
		t.Fatalf("expected unreachable: %v", r.Body)
	}
}

func TestStatusWithoutCluster(t *testing.T) {
	e := setupWith(t, nil, false)
	c := e.newClient()
	c.login("alice")
	id := c.createProject("app")
	r := c.do("GET", "/api/v1/projects/"+id+"/status", nil)
	expect(t, r, 200)
	if r.Body["cluster"] != "not_configured" || !strings.Contains(r.Body["message"].(string), "make cluster-up") {
		t.Fatalf("expected not_configured: %v", r.Body)
	}
	expect(t, c.do("GET", "/api/v1/projects/"+id+"/pods/app-1/logs", nil), 409)
}

// deployHealthy records build n as a push and takes it to healthy.
func deployHealthy(t *testing.T, e *env, c *client, id, ns string, n int, w *deployments.Watcher) {
	t.Helper()
	e.gh.setRun("octo/app", runSpec{id: int64(n), sha: sha(n), status: "completed", conclusion: "success", created: time.Now().Add(time.Duration(n) * time.Millisecond)})
	deploymentsOf(t, c, id, true)
	e.kube.rolledOut(ns, "ghcr.io/octo/app:"+sha(n))
	w.CheckAll(context.Background())
	if d := byCommit(list(deploymentsOf(t, c, id, false)), sha(n)); d["status"] != "healthy" {
		t.Fatalf("build %d not healthy: %v", n, d)
	}
}

func TestRollback(t *testing.T) {
	gh := &fakeGitHub{}
	e := setup(t, gh)
	e.syncer.SetGitOps(deployments.GitOps{Repo: gitopsRepo, Branch: "main"}, true)
	w := watcher(e, e.kube, 10*time.Minute)
	c := githubUser(t, e, gh, 7, "ada")
	id := c.createProject("app")
	ns := c.do("GET", "/api/v1/projects/"+id, nil).Body["namespace"].(string)
	valuesKey := gitopsRepo + "/apps/" + ns + "/values.yaml"

	deployHealthy(t, e, c, id, ns, 1, w)
	deployHealthy(t, e, c, id, ns, 2, w)
	e.gh.setRun("octo/app", runSpec{id: 3, sha: sha(3), status: "completed", conclusion: "failure", created: time.Now().Add(time.Second)})
	e.gh.setJobs(3, 1, map[string]string{"test": "failure"})
	ds := list(deploymentsOf(t, c, id, true))
	v1, v2, v3 := byCommit(ds, sha(1))["id"].(string), byCommit(ds, sha(2))["id"].(string), byCommit(ds, sha(3))["id"].(string)
	rb := func(target string) resp {
		return c.do("POST", "/api/v1/projects/"+id+"/deployments/"+target+"/rollback", nil)
	}

	// Not allowed: the version that is running, one that never ran, an unknown one.
	if r := rb(v2); r.Status != 409 || !strings.Contains(r.Body["error"].(map[string]any)["message"].(string), "already running") {
		t.Fatalf("expected already running: %v", r.Body)
	}
	expect(t, rb(v3), 422)
	expect(t, rb("00000000-0000-0000-0000-000000000000"), 404)
	commits := e.gh.commitCount()

	// Roll back to v1: one GitOps commit with v1's tag, a new deployment that starts at deploying.
	r := rb(v1)
	expect(t, r, 201)
	if r.Body["kind"] != "rollback" || r.Body["status"] != "deploying" || r.Body["rollback_of"] != v1 || r.Body["commit_sha"] != sha(1) ||
		r.Body["workflow_run_id"] != nil || r.Body["gitops_commit_sha"] == nil {
		t.Fatalf("unexpected rollback: %v", r.Body)
	}
	if values, _ := e.gh.file(valuesKey); !strings.Contains(values, `tag: "`+sha(1)+`"`) || e.gh.commitCount() != commits+1 {
		t.Fatalf("values not rolled back:\n%s", values)
	}
	if msg := e.gh.lastCommit(); !strings.HasPrefix(msg, "Roll back app to "+sha(1)[:7]) {
		t.Fatalf("commit message: %q", msg)
	}
	// One rollout at a time.
	if r := rb(v2); r.Status != 409 || !strings.Contains(r.Body["error"].(map[string]any)["message"].(string), "in progress") {
		t.Fatalf("expected in progress: %v", r.Body)
	}

	// The watcher takes it to healthy like any rollout; polling doesn't redeploy v2 over it.
	e.kube.rolledOut(ns, "ghcr.io/octo/app:"+sha(1))
	w.CheckAll(context.Background())
	deploymentsOf(t, c, id, true)
	ds = list(deploymentsOf(t, c, id, false))
	if ds[0]["kind"] != "rollback" || ds[0]["status"] != "healthy" || e.gh.commitCount() != commits+1 {
		t.Fatalf("rollback should be healthy and stay: %v", ds[0])
	}

	// The next push deploys normally.
	e.gh.setRun("octo/app", runSpec{id: 4, sha: sha(4), status: "completed", conclusion: "success", created: time.Now().Add(2 * time.Second)})
	if d := byCommit(list(deploymentsOf(t, c, id, true)), sha(4)); d["status"] != "deploying" {
		t.Fatalf("next push should deploy: %v", d)
	}

	// Someone else's project: not found.
	other := e.newClient()
	other.login("mallory")
	expect(t, other.do("POST", "/api/v1/projects/"+id+"/deployments/"+v1+"/rollback", nil), 404)
}

func TestRollbackProblems(t *testing.T) {
	gh := &fakeGitHub{}
	e := setup(t, gh)
	e.syncer.SetGitOps(deployments.GitOps{Repo: gitopsRepo, Branch: "main"}, true)
	w := watcher(e, e.kube, 10*time.Minute)
	c := githubUser(t, e, gh, 7, "ada")
	id := c.createProject("app")
	ns := c.do("GET", "/api/v1/projects/"+id, nil).Body["namespace"].(string)
	deployHealthy(t, e, c, id, ns, 1, w)
	deployHealthy(t, e, c, id, ns, 2, w)
	v1 := byCommit(list(deploymentsOf(t, c, id, false)), sha(1))["id"].(string)
	before := len(list(deploymentsOf(t, c, id, false)))

	// GitHub refuses the commit: 502 with the reason, and no deployment is created.
	e.gh.setWriteStatus(403)
	r := c.do("POST", "/api/v1/projects/"+id+"/deployments/"+v1+"/rollback", nil)
	expect(t, r, 502)
	if !strings.Contains(r.Body["error"].(map[string]any)["message"].(string), "can't write to the GitOps repository") ||
		len(list(deploymentsOf(t, c, id, false))) != before {
		t.Fatalf("expected 502 and no new deployment: %v", r.Body)
	}
	e.gh.setWriteStatus(0)

	// Deploying turned off: refused.
	e.syncer.SetGitOps(deployments.GitOps{Repo: gitopsRepo, Branch: "main"}, false)
	expect(t, c.do("POST", "/api/v1/projects/"+id+"/deployments/"+v1+"/rollback", nil), 409)
}
