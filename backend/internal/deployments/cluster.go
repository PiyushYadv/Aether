package deployments

import (
	"errors"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"aether/internal/kube"
	"aether/internal/platform/httpx"
	"aether/internal/projects"
)

// The dashboard's view of a project's app in Kubernetes. Everything here is read live
// from the cluster on each request; nothing is stored or made up. When Aether can't
// reach the cluster, the answer says so instead of showing old data.

type podDTO struct {
	Name           string     `json:"name"`
	Phase          string     `json:"phase"` // Pending, Running, Succeeded, Failed
	Ready          bool       `json:"ready"`
	Restarts       int32      `json:"restarts"`
	CreatedAt      time.Time  `json:"created_at"`
	StartedAt      *time.Time `json:"started_at"` // when the current container started
	Image          string     `json:"image"`
	Version        string     `json:"version"` // the image tag (commit SHA)
	Node           string     `json:"node"`
	Waiting        string     `json:"waiting_reason,omitempty"`
	WaitingMessage string     `json:"waiting_message,omitempty"`
	LastExitCode   *int32     `json:"last_exit_code"`
	LastExitReason string     `json:"last_exit_reason,omitempty"`
}

type statusDTO struct {
	// connected | not_configured | unreachable
	Cluster    string            `json:"cluster"`
	Message    string            `json:"message,omitempty"`
	Namespace  string            `json:"namespace"`
	Deployment *deploymentStatus `json:"deployment"` // null when the app isn't in the cluster
	Pods       []podDTO          `json:"pods"`
}

type deploymentStatus struct {
	Image      string           `json:"image"`
	Version    string           `json:"version"`
	Replicas   int32            `json:"replicas"`
	Updated    int32            `json:"updated"`
	Ready      int32            `json:"ready"`
	Available  int32            `json:"available"`
	Conditions []kube.Condition `json:"conditions"`
}

func tagOf(image string) string {
	if i := strings.LastIndex(image, ":"); i >= 0 && !strings.Contains(image[i:], "/") {
		return image[i+1:]
	}
	return ""
}

func toPodDTO(p kube.Pod) podDTO {
	out := podDTO{Name: p.Metadata.Name, Phase: p.Status.Phase, CreatedAt: p.Metadata.CreationTimestamp, Node: p.Spec.NodeName}
	if len(p.Spec.Containers) > 0 {
		out.Image = p.Spec.Containers[0].Image
		out.Version = tagOf(out.Image)
	}
	for _, cs := range p.Status.ContainerStatuses {
		if cs.Name != appName {
			continue
		}
		out.Ready, out.Restarts = cs.Ready, cs.RestartCount
		if cs.State.Running != nil {
			t := cs.State.Running.StartedAt
			out.StartedAt = &t
		}
		if w := cs.State.Waiting; w != nil {
			out.Waiting, out.WaitingMessage = w.Reason, w.Message
		}
		if t := cs.LastState.Terminated; t != nil {
			code := t.ExitCode
			out.LastExitCode, out.LastExitReason = &code, t.Reason
		}
	}
	return out
}

// Status returns the app's Deployment and pods as Kubernetes reports them right now.
func (h *Handler) Status(w http.ResponseWriter, r *http.Request) error {
	p := projects.FromContext(r.Context())
	out := statusDTO{Namespace: p.Namespace, Pods: []podDTO{}}
	if h.kube == nil {
		out.Cluster, out.Message = "not_configured", "Aether has no access to a Kubernetes cluster. Run `make cluster-up` and restart the API."
		httpx.WriteJSON(w, http.StatusOK, out)
		return nil
	}
	d, err := h.kube.GetDeployment(r.Context(), p.Namespace, appName)
	var pods []kube.Pod
	if err == nil {
		pods, err = h.kube.ListPods(r.Context(), p.Namespace, podSelector(p.Namespace))
	}
	if err != nil {
		out.Cluster, out.Message = "unreachable", "Couldn't reach Kubernetes: "+err.Error()
		httpx.WriteJSON(w, http.StatusOK, out)
		return nil
	}
	out.Cluster = "connected"
	if d != nil {
		ds := &deploymentStatus{Updated: d.Status.UpdatedReplicas, Ready: d.Status.ReadyReplicas,
			Available: d.Status.AvailableReplicas, Conditions: d.Status.Conditions}
		if d.Spec.Replicas != nil {
			ds.Replicas = *d.Spec.Replicas
		}
		if len(d.Spec.Template.Spec.Containers) > 0 {
			ds.Image = d.Spec.Template.Spec.Containers[0].Image
			ds.Version = tagOf(ds.Image)
		}
		if ds.Conditions == nil {
			ds.Conditions = []kube.Condition{}
		}
		out.Deployment = ds
	}
	for _, pod := range pods {
		out.Pods = append(out.Pods, toPodDTO(pod))
	}
	sort.Slice(out.Pods, func(i, j int) bool { return out.Pods[i].CreatedAt.After(out.Pods[j].CreatedAt) })
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

var podNamePattern = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,251}[a-z0-9])?$`)

// Logs returns the last lines of one pod's app container. ?previous=true reads the
// container before its last restart (why did it crash?); ?tail=N, 10–1000, default 200.
func (h *Handler) Logs(w http.ResponseWriter, r *http.Request) error {
	p := projects.FromContext(r.Context())
	if h.kube == nil {
		return httpx.Conflict("Aether has no access to a Kubernetes cluster.")
	}
	pod := chi.URLParam(r, "pod")
	if !podNamePattern.MatchString(pod) {
		return httpx.NotFound("Pod not found.")
	}
	tail := 200
	if v := r.URL.Query().Get("tail"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 10 || n > 1000 {
			return httpx.BadRequest("tail must be a number from 10 to 1000.")
		}
		tail = n
	}
	previous := r.URL.Query().Get("previous") == "true"

	// Only pods of this project's app: the name must be in the project's pod list.
	pods, err := h.kube.ListPods(r.Context(), p.Namespace, podSelector(p.Namespace))
	if err != nil {
		return httpx.Upstream("Couldn't reach Kubernetes: " + err.Error())
	}
	found := false
	for _, x := range pods {
		found = found || x.Metadata.Name == pod
	}
	if !found {
		return httpx.NotFound("Pod not found. It may have been replaced by a newer one.")
	}
	text, err := h.kube.PodLogs(r.Context(), p.Namespace, pod, appName, tail, previous)
	var apiErr *kube.APIError
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusBadRequest {
		// Kubernetes answers 400 when there is no earlier container, or the container
		// hasn't started yet; its message says which.
		return httpx.NotFound("No logs: " + apiErr.Message)
	}
	if err != nil {
		return httpx.Upstream("Couldn't read logs from Kubernetes: " + err.Error())
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"pod": pod, "previous": previous, "tail": tail, "logs": text, "fetched_at": time.Now().UTC(),
	})
	return nil
}
