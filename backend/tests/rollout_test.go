package tests

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"aether/internal/deployments"
	"aether/internal/kube"
)

const gitopsRepo = "octo/gitops"

// fakeCluster is a kube.Reader whose Deployments and Pods the test sets directly.
type fakeCluster struct {
	mu      sync.Mutex
	deps    map[string]*kube.Deployment
	pods    map[string][]kube.Pod
	logs    map[string]string // "ns/pod/previous" → text
	err     error
	logArgs string // the last PodLogs call, to check what was asked for
}

func newFakeCluster() *fakeCluster {
	return &fakeCluster{deps: map[string]*kube.Deployment{}, pods: map[string][]kube.Pod{}, logs: map[string]string{}}
}

func (f *fakeCluster) PodLogs(_ context.Context, ns, pod, container string, tail int, previous bool) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.logArgs = fmt.Sprintf("%s/%s container=%s tail=%d previous=%v", ns, pod, container, tail, previous)
	text, ok := f.logs[fmt.Sprintf("%s/%s/%v", ns, pod, previous)]
	if !ok {
		return "", &kube.APIError{Status: 400, Message: "previous terminated container \"app\" in pod \"" + pod + "\" not found"}
	}
	return text, f.err
}

func (f *fakeCluster) GetDeployment(_ context.Context, ns, name string) (*kube.Deployment, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if name != "app" {
		return nil, nil
	}
	return f.deps[ns], f.err
}

func (f *fakeCluster) ListPods(_ context.Context, ns, selector string) ([]kube.Pod, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !strings.Contains(selector, "app.kubernetes.io/instance="+ns) {
		return nil, nil
	}
	return f.pods[ns], f.err
}

// rolledOut makes the namespace's Deployment report image as fully rolled out.
func (f *fakeCluster) rolledOut(ns, image string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	d := deploymentFor(image, 1)
	d.Status.Replicas, d.Status.UpdatedReplicas, d.Status.ReadyReplicas, d.Status.AvailableReplicas = 1, 1, 1, 1
	f.deps[ns] = d
}

// stuck makes the rollout of image fail the way Kubernetes reports it: the progress
// deadline passed while the new pod could not pull its image.
func (f *fakeCluster) stuck(ns, image string, oldStillRunning bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	d := deploymentFor(image, 1)
	d.Status.Replicas, d.Status.UpdatedReplicas = 2, 1
	if oldStillRunning {
		d.Status.AvailableReplicas = 1
	}
	d.Status.Conditions = []kube.Condition{{Type: "Progressing", Status: "False", Reason: "ProgressDeadlineExceeded"}}
	f.deps[ns] = d
	p := kube.Pod{}
	p.Spec.Containers = []kube.Container{{Name: "app", Image: image}}
	p.Status.Phase = "Pending"
	cs := kube.ContainerStatus{Name: "app"}
	cs.State.Waiting = &struct {
		Reason  string `json:"reason"`
		Message string `json:"message"`
	}{Reason: "ImagePullBackOff"}
	p.Status.ContainerStatuses = []kube.ContainerStatus{cs}
	f.pods[ns] = []kube.Pod{p}
}

func deploymentFor(image string, replicas int32) *kube.Deployment {
	d := &kube.Deployment{}
	d.Metadata.Generation, d.Status.ObservedGeneration = 2, 2
	d.Spec.Replicas = &replicas
	d.Spec.Template.Spec.Containers = []kube.Container{{Name: "app", Image: image}}
	return d
}

func watcher(e *env, k kube.Reader, timeout time.Duration) *deployments.Watcher {
	return deployments.NewWatcher(e.store, k, timeout, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func byCommit(ds []map[string]any, sha string) map[string]any {
	for _, d := range ds {
		if d["commit_sha"] == sha {
			return d
		}
	}
	return nil
}

// projectWithBuild creates a project for a GitHub user and records one successful build.
func projectWithBuild(t *testing.T, e *env, gh *fakeGitHub) (*client, string, string) {
	t.Helper()
	c := githubUser(t, e, gh, 7, "ada")
	id := c.createProject("app")
	e.gh.setRun("octo/app", runSpec{id: 100, sha: sha(100), status: "completed", conclusion: "success", message: "First"})
	r := c.do("GET", "/api/v1/projects/"+id, nil)
	expect(t, r, 200)
	return c, id, r.Body["namespace"].(string)
}

func TestBuiltImagesAreDeployedOneAtATime(t *testing.T) {
	gh := &fakeGitHub{}
	e := setup(t, gh)
	e.syncer.SetGitOps(deployments.GitOps{Repo: gitopsRepo, Branch: "main"}, true)
	cluster := newFakeCluster()
	w := watcher(e, cluster, 10*time.Minute)
	c, id, ns := projectWithBuild(t, e, gh)
	valuesKey := gitopsRepo + "/apps/" + ns + "/values.yaml"

	// The build is recorded, then deployed in the same poll: one commit to the GitOps repo.
	r := deploymentsOf(t, c, id, true)
	if r.Body["deploys_enabled"] != true {
		t.Fatalf("deploys should be enabled: %v", r.Body)
	}
	first := byCommit(list(r), sha(100))
	if first["status"] != "deploying" || first["gitops_commit_sha"] == nil || first["deploy_started_at"] == nil ||
		!strings.HasPrefix(first["gitops_commit_url"].(string), "https://github.com/"+gitopsRepo+"/commit/") {
		t.Fatalf("expected deploying with a GitOps commit: %v", first)
	}
	values, ok := e.gh.file(valuesKey)
	image := "ghcr.io/octo/app:" + sha(100)
	if !ok || !strings.Contains(values, `tag: "`+sha(100)+`"`) || !strings.Contains(values, `repository: "ghcr.io/octo/app"`) ||
		!strings.Contains(values, "port: 8080") {
		t.Fatalf("values file not written as expected:\n%s", values)
	}

	// A newer build waits while the first rollout is running.
	e.gh.setRun("octo/app", runSpec{id: 101, sha: sha(101), status: "completed", conclusion: "success", message: "Second"})
	r = deploymentsOf(t, c, id, true)
	if byCommit(list(r), sha(101))["status"] != "built" || e.gh.commitCount() != 1 {
		t.Fatalf("second build must wait for the first rollout: %v", list(r))
	}

	// Not rolled out yet: still deploying.
	w.CheckAll(context.Background())
	if byCommit(list(deploymentsOf(t, c, id, false)), sha(100))["status"] != "deploying" {
		t.Fatal("deployment finished before Kubernetes reported anything")
	}
	// Argo CD applied the image and every replica is ready: healthy.
	cluster.rolledOut(ns, image)
	w.CheckAll(context.Background())
	first = byCommit(list(deploymentsOf(t, c, id, false)), sha(100))
	if first["status"] != "healthy" || first["finished_at"] == nil {
		t.Fatalf("expected healthy: %v", first)
	}

	// Now the waiting build is deployed: a second commit replaces the tag.
	r = deploymentsOf(t, c, id, true)
	if byCommit(list(r), sha(101))["status"] != "deploying" || e.gh.commitCount() != 2 {
		t.Fatalf("second build should deploy after the first finished: %v", list(r))
	}
	if values, _ := e.gh.file(valuesKey); !strings.Contains(values, sha(101)) {
		t.Fatalf("values file not updated:\n%s", values)
	}

	// Polling again changes nothing (idempotent).
	deploymentsOf(t, c, id, true)
	if e.gh.commitCount() != 2 {
		t.Fatalf("repeat poll made another commit: %d", e.gh.commitCount())
	}
}

func TestOlderBuildsAreNotDeployedOverNewerOnes(t *testing.T) {
	gh := &fakeGitHub{}
	e := setup(t, gh)
	e.syncer.SetGitOps(deployments.GitOps{Repo: gitopsRepo, Branch: "main"}, true)
	c, id, ns := projectWithBuild(t, e, gh)
	// Two builds finish before Aether looks: only the newest is deployed.
	e.gh.setRun("octo/app", runSpec{id: 101, sha: sha(101), status: "completed", conclusion: "success", created: time.Now().Add(time.Second)})
	ds := list(deploymentsOf(t, c, id, true))
	if byCommit(ds, sha(101))["status"] != "deploying" || byCommit(ds, sha(100))["status"] != "built" {
		t.Fatalf("expected only the newest build to deploy: %v", ds)
	}
	cluster := newFakeCluster()
	cluster.rolledOut(ns, "ghcr.io/octo/app:"+sha(101))
	watcher(e, cluster, time.Minute).CheckAll(context.Background())
	deploymentsOf(t, c, id, true)
	if byCommit(list(deploymentsOf(t, c, id, false)), sha(100))["status"] != "built" || e.gh.commitCount() != 1 {
		t.Fatal("an older build was deployed over a newer one")
	}
}

func TestFailedRolloutsAreExplained(t *testing.T) {
	gh := &fakeGitHub{}
	e := setup(t, gh)
	e.syncer.SetGitOps(deployments.GitOps{Repo: gitopsRepo, Branch: "main"}, true)
	c, id, ns := projectWithBuild(t, e, gh)
	deploymentsOf(t, c, id, true)

	cluster := newFakeCluster()
	cluster.stuck(ns, "ghcr.io/octo/app:"+sha(100), true)
	watcher(e, cluster, 10*time.Minute).CheckAll(context.Background())
	d := byCommit(list(deploymentsOf(t, c, id, false)), sha(100))
	msg, _ := d["error"].(string)
	if d["status"] != "failed" || !strings.Contains(msg, "can't pull the image") || !strings.Contains(msg, "previous version is still running") {
		t.Fatalf("expected an explained failure: %v", d)
	}
}

func TestRolloutTimeout(t *testing.T) {
	gh := &fakeGitHub{}
	e := setup(t, gh)
	e.syncer.SetGitOps(deployments.GitOps{Repo: gitopsRepo, Branch: "main"}, true)
	c, id, _ := projectWithBuild(t, e, gh)
	deploymentsOf(t, c, id, true)
	// Argo CD never applies the change (the cluster has no Deployment at all).
	time.Sleep(10 * time.Millisecond)
	watcher(e, newFakeCluster(), time.Millisecond).CheckAll(context.Background())
	d := byCommit(list(deploymentsOf(t, c, id, false)), sha(100))
	msg, _ := d["error"].(string)
	if d["status"] != "failed" || !strings.Contains(msg, "did not finish within") || !strings.Contains(msg, "Argo CD") {
		t.Fatalf("expected a timeout failure: %v", d)
	}
}

func TestGitOpsWriteProblemsAreShown(t *testing.T) {
	gh := &fakeGitHub{}
	e := setup(t, gh)
	e.syncer.SetGitOps(deployments.GitOps{Repo: gitopsRepo, Branch: "main"}, true)
	c, id, _ := projectWithBuild(t, e, gh)
	e.gh.setWriteStatus(403)
	r := deploymentsOf(t, c, id, true)
	problem, _ := r.Body["sync_error"].(string)
	if byCommit(list(r), sha(100))["status"] != "built" || !strings.Contains(problem, "can't write to the GitOps repository "+gitopsRepo) {
		t.Fatalf("expected the build to stay built with a GitOps problem: %v", r.Body)
	}
	// Once access is fixed, the next poll deploys it.
	e.gh.setWriteStatus(0)
	r = deploymentsOf(t, c, id, true)
	if byCommit(list(r), sha(100))["status"] != "deploying" || r.Body["sync_error"] != nil {
		t.Fatalf("expected deploy after the fix: %v", r.Body)
	}
}

func TestNoDeploysWithoutClusterAccess(t *testing.T) {
	gh := &fakeGitHub{}
	e := setup(t, gh)
	// GitOps repo configured, but Aether can't watch the cluster: nothing is deployed,
	// because a deployment that can never be confirmed would sit in "deploying".
	e.syncer.SetGitOps(deployments.GitOps{Repo: gitopsRepo, Branch: "main"}, false)
	c, id, _ := projectWithBuild(t, e, gh)
	r := deploymentsOf(t, c, id, true)
	if r.Body["deploys_enabled"] != false || byCommit(list(r), sha(100))["status"] != "built" || e.gh.commitCount() != 0 {
		t.Fatalf("expected no deploy: %v", r.Body)
	}
}

func TestDeletingAProjectRemovesItsApp(t *testing.T) {
	gh := &fakeGitHub{}
	e := setup(t, gh)
	e.syncer.SetGitOps(deployments.GitOps{Repo: gitopsRepo, Branch: "main"}, true)
	c, id, ns := projectWithBuild(t, e, gh)
	deploymentsOf(t, c, id, true)
	key := gitopsRepo + "/apps/" + ns + "/values.yaml"
	if _, ok := e.gh.file(key); !ok {
		t.Fatal("values file missing")
	}

	// If the app can't be removed from the GitOps repo, the project is kept.
	e.gh.setWriteStatus(403)
	r := c.do("DELETE", "/api/v1/projects/"+id, nil)
	expect(t, r, 502)
	if msg, _ := r.Body["error"].(map[string]any)["message"].(string); !strings.Contains(msg, "was not deleted") {
		t.Fatalf("unexpected message: %v", r.Body)
	}
	expect(t, c.do("GET", "/api/v1/projects/"+id, nil), 200)

	e.gh.setWriteStatus(0)
	expect(t, c.do("DELETE", "/api/v1/projects/"+id, nil), 204)
	if _, ok := e.gh.file(key); ok {
		t.Fatal("values file should be deleted with the project")
	}
}
