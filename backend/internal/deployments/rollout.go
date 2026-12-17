package deployments

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"aether/internal/database"
	"aether/internal/database/db"
	"aether/internal/kube"
)

// The chart names every app's Deployment "app" and labels its pods with the namespace.
const appName = "app"

func podSelector(namespace string) string {
	return "app.kubernetes.io/name=app,app.kubernetes.io/instance=" + namespace
}

// RolloutState is what the watcher concluded about one rollout.
type RolloutState int

const (
	RolloutWaiting RolloutState = iota // not finished yet: look again later
	RolloutHealthy                     // every replica runs the new image and is ready
	RolloutFailed                      // Kubernetes gave up on it
)

// Evaluate decides from what Kubernetes reports whether the rollout of image has finished.
// It returns a plain-words reason: why it failed, or what it is waiting for.
//
// Healthy means: the Deployment's spec has the new image, the controller has seen that
// spec (observedGeneration), every replica is updated and available, and no old pod is
// left. Failed means Kubernetes itself gave up: the Deployment's Progressing condition
// is False with reason ProgressDeadlineExceeded (no progress for progressDeadlineSeconds,
// 120 s in the chart).
func Evaluate(d *kube.Deployment, pods []kube.Pod, image, healthPath string) (RolloutState, string) {
	if d == nil {
		return RolloutWaiting, "Waiting for Argo CD to create the app in Kubernetes."
	}
	if len(d.Spec.Template.Spec.Containers) == 0 || d.Spec.Template.Spec.Containers[0].Image != image {
		return RolloutWaiting, "Waiting for Argo CD to apply the new image."
	}
	if d.Status.ObservedGeneration < d.Metadata.Generation {
		return RolloutWaiting, "Waiting for Kubernetes to start the rollout."
	}
	want := int32(1)
	if d.Spec.Replicas != nil {
		want = *d.Spec.Replicas
	}
	for _, c := range d.Status.Conditions {
		if c.Type == "Progressing" && c.Status == "False" && c.Reason == "ProgressDeadlineExceeded" {
			reason := podProblem(pods, image, healthPath)
			if reason == "" {
				reason = "The new pods did not become ready in time."
			}
			if d.Status.AvailableReplicas > 0 {
				reason += " The previous version is still running."
			}
			return RolloutFailed, reason
		}
	}
	if d.Status.UpdatedReplicas == want && d.Status.AvailableReplicas >= want && d.Status.Replicas == want && d.Status.UnavailableReplicas == 0 {
		return RolloutHealthy, ""
	}
	if p := podProblem(pods, image, healthPath); p != "" {
		return RolloutWaiting, p
	}
	return RolloutWaiting, fmt.Sprintf("%d of %d new pods ready.", min(d.Status.UpdatedReplicas, d.Status.ReadyReplicas), want)
}

// podProblem explains why pods running image are not ready, from their container status.
func podProblem(pods []kube.Pod, image, healthPath string) string {
	for _, p := range pods {
		if len(p.Spec.Containers) == 0 || p.Spec.Containers[0].Image != image {
			continue // a pod of the previous version
		}
		for _, cs := range p.Status.ContainerStatuses {
			if w := cs.State.Waiting; w != nil {
				switch w.Reason {
				case "ErrImagePull", "ImagePullBackOff":
					return pullProblem(image, w.Message)
				case "CrashLoopBackOff":
					exit := ""
					if t := cs.LastState.Terminated; t != nil {
						exit = fmt.Sprintf(", last exit code %d", t.ExitCode)
					}
					return fmt.Sprintf("The app keeps crashing (restarted %d times%s).", cs.RestartCount, exit)
				case "CreateContainerConfigError", "CreateContainerError":
					if strings.Contains(w.Message, "non-numeric user") {
						return "Kubernetes won't start the container: the image sets USER by name, so it can't check the app " +
							"doesn't run as root. Use a numeric user in the Dockerfile, e.g. USER 65532:65532."
					}
					if strings.Contains(w.Message, "will run as root") {
						return "Kubernetes won't start the container: the image runs as root. Add a non-root USER (numeric) to the Dockerfile."
					}
					return "Kubernetes can't start the container: " + w.Message
				}
			}
			if !cs.Ready && p.Status.Phase == "Running" {
				return fmt.Sprintf("The app is running but its health check (GET %s) is not passing.", healthPath)
			}
		}
	}
	return ""
}

// pullProblem explains an image pull failure from the kubelet's message.
func pullProblem(image, msg string) string {
	switch m := strings.ToLower(msg); {
	case strings.Contains(m, "no match for platform"):
		return "The image " + image + " has no build for this cluster's CPU type (e.g. only amd64 on an arm64 Mac). " +
			"Build it for both: platforms: linux/amd64,linux/arm64 in the workflow."
	case strings.Contains(m, "unauthorized") || strings.Contains(m, "denied") || strings.Contains(m, "403"):
		return "Kubernetes isn't allowed to pull the image " + image + ". Make the package public on GitHub."
	case strings.Contains(m, "not found"):
		return "The image " + image + " doesn't exist in the registry."
	}
	return "Kubernetes can't pull the image " + image + "."
}

// Watcher follows every rollout in progress until Kubernetes reports it healthy or
// failed, or until the timeout. It only reads from the cluster.
type Watcher struct {
	store   *database.Store
	kube    kube.Reader
	timeout time.Duration
	log     *slog.Logger
	now     func() time.Time
}

func NewWatcher(store *database.Store, k kube.Reader, timeout time.Duration, log *slog.Logger) *Watcher {
	return &Watcher{store: store, kube: k, timeout: timeout, log: log, now: time.Now}
}

// CheckAll looks at every deployment in status "deploying" once.
func (w *Watcher) CheckAll(ctx context.Context) {
	rows, err := w.store.Q.ListDeploying(ctx)
	if err != nil {
		w.log.ErrorContext(ctx, "listing rollouts failed", "err", err)
		return
	}
	for _, r := range rows {
		cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		if err := w.check(cctx, r); err != nil {
			w.log.ErrorContext(ctx, "rollout check failed", "deployment", r.Deployment.ID, "err", err)
		}
		cancel()
	}
}

func (w *Watcher) check(ctx context.Context, r db.ListDeployingRow) error {
	d := r.Deployment
	state, reason := RolloutWaiting, ""
	dep, err := w.kube.GetDeployment(ctx, r.Namespace, appName)
	if err == nil {
		var pods []kube.Pod
		if pods, err = w.kube.ListPods(ctx, r.Namespace, podSelector(r.Namespace)); err == nil {
			state, reason = Evaluate(dep, pods, d.Image, r.HealthCheckPath)
		}
	}
	if err != nil {
		reason = "Couldn't reach Kubernetes: " + err.Error()
	}
	now := w.now()
	switch {
	case state == RolloutHealthy:
		return transitionDeployment(ctx, w.store.Q, w.log, d, StatusHealthy, db.TransitionDeploymentParams{FinishedAt: &now})
	case state == RolloutFailed:
		msg := "Rollout failed: " + reason
		return transitionDeployment(ctx, w.store.Q, w.log, d, StatusFailed, db.TransitionDeploymentParams{Error: &msg, FinishedAt: &now})
	case d.DeployStartedAt != nil && now.Sub(*d.DeployStartedAt) > w.timeout:
		msg := fmt.Sprintf("The rollout did not finish within %s. Last state: %s", w.timeout, reason)
		return transitionDeployment(ctx, w.store.Q, w.log, d, StatusFailed, db.TransitionDeploymentParams{Error: &msg, FinishedAt: &now})
	}
	return nil
}
