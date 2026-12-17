package deployments

import (
	"strings"
	"testing"

	"aether/internal/kube"
)

const img = "ghcr.io/o/r:new"

func dep(image string, replicas int32, mutate func(*kube.Deployment)) *kube.Deployment {
	d := &kube.Deployment{}
	d.Metadata.Generation, d.Status.ObservedGeneration = 3, 3
	d.Spec.Replicas = &replicas
	d.Spec.Template.Spec.Containers = []kube.Container{{Name: "app", Image: image}}
	if mutate != nil {
		mutate(d)
	}
	return d
}

func pod(image, phase string, ready bool, waiting string, restarts int32) kube.Pod {
	p := kube.Pod{}
	p.Spec.Containers = []kube.Container{{Name: "app", Image: image}}
	p.Status.Phase = phase
	cs := kube.ContainerStatus{Name: "app", Ready: ready, RestartCount: restarts}
	if waiting != "" {
		cs.State.Waiting = &struct {
			Reason  string `json:"reason"`
			Message string `json:"message"`
		}{Reason: waiting, Message: "container has runAsNonRoot and image will run as root"}
	}
	p.Status.ContainerStatuses = []kube.ContainerStatus{cs}
	return p
}

func withMessage(p kube.Pod, msg string) kube.Pod {
	p.Status.ContainerStatuses[0].State.Waiting.Message = msg
	return p
}

func done(d *kube.Deployment) {
	n := *d.Spec.Replicas
	d.Status.Replicas, d.Status.UpdatedReplicas, d.Status.ReadyReplicas, d.Status.AvailableReplicas = n, n, n, n
}

func deadline(d *kube.Deployment) {
	d.Status.Conditions = []kube.Condition{{Type: "Progressing", Status: "False", Reason: "ProgressDeadlineExceeded"}}
}

func TestEvaluate(t *testing.T) {
	cases := []struct {
		name   string
		d      *kube.Deployment
		pods   []kube.Pod
		state  RolloutState
		reason string
	}{
		{"not created yet", nil, nil, RolloutWaiting, "Argo CD to create"},
		{"old image still in spec", dep("ghcr.io/o/r:old", 1, done), nil, RolloutWaiting, "apply the new image"},
		{"spec not observed yet", dep(img, 1, func(d *kube.Deployment) { done(d); d.Status.ObservedGeneration = 2 }), nil, RolloutWaiting, "start the rollout"},
		{"all replicas updated and available", dep(img, 3, done), nil, RolloutHealthy, ""},
		{"old pod still terminating", dep(img, 2, func(d *kube.Deployment) { done(d); d.Status.Replicas = 3 }), nil, RolloutWaiting, ""},
		{"some unavailable", dep(img, 2, func(d *kube.Deployment) { done(d); d.Status.UnavailableReplicas = 1 }), nil, RolloutWaiting, ""},
		{"progress shown while waiting", dep(img, 2, func(d *kube.Deployment) { d.Status.UpdatedReplicas, d.Status.ReadyReplicas = 1, 1 }), nil, RolloutWaiting, "1 of 2 new pods ready"},
		{"image can't be pulled", dep(img, 1, deadline), []kube.Pod{pod(img, "Pending", false, "ImagePullBackOff", 0)}, RolloutFailed, "can't pull the image " + img},
		{"image for another CPU only", dep(img, 1, deadline), []kube.Pod{withMessage(pod(img, "Pending", false, "ImagePullBackOff", 0),
			`Back-off pulling image "x": ErrImagePull: failed to pull and unpack image "x": no match for platform in manifest: not found`)}, RolloutFailed, "no build for this cluster's CPU type"},
		{"private image", dep(img, 1, deadline), []kube.Pod{withMessage(pod(img, "Pending", false, "ErrImagePull", 0),
			"failed to authorize: 401 Unauthorized")}, RolloutFailed, "Make the package public"},
		{"crash loop", dep(img, 1, deadline), []kube.Pod{pod(img, "Running", false, "CrashLoopBackOff", 4)}, RolloutFailed, "keeps crashing (restarted 4 times"},
		{"image runs as root", dep(img, 1, deadline), []kube.Pod{pod(img, "Pending", false, "CreateContainerConfigError", 0)}, RolloutFailed, "the image runs as root"},
		{"named user", dep(img, 1, deadline), []kube.Pod{withMessage(pod(img, "Pending", false, "CreateContainerConfigError", 0),
			"container has runAsNonRoot and image has non-numeric user (nonroot), cannot verify user is non-root")}, RolloutFailed, "USER 65532:65532"},
		{"other config error", dep(img, 1, deadline), []kube.Pod{withMessage(pod(img, "Pending", false, "CreateContainerConfigError", 0),
			"secret \"x\" not found")}, RolloutFailed, "can't start the container: secret"},
		{"health check failing", dep(img, 1, deadline), []kube.Pod{pod(img, "Running", false, "", 0)}, RolloutFailed, "GET /healthz"},
		{"old pods are ignored", dep(img, 1, deadline), []kube.Pod{pod("ghcr.io/o/r:old", "Running", false, "CrashLoopBackOff", 9)}, RolloutFailed, "did not become ready in time"},
		{"previous version keeps serving", dep(img, 1, func(d *kube.Deployment) { deadline(d); d.Status.AvailableReplicas = 1 }), nil, RolloutFailed, "previous version is still running"},
		{"problem shown before the deadline", dep(img, 1, nil), []kube.Pod{pod(img, "Pending", false, "ErrImagePull", 0)}, RolloutWaiting, "can't pull"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			state, reason := Evaluate(tc.d, tc.pods, img, "/healthz")
			if state != tc.state || !strings.Contains(reason, tc.reason) {
				t.Fatalf("got (%d, %q), want (%d, …%q…)", state, reason, tc.state, tc.reason)
			}
		})
	}
}
