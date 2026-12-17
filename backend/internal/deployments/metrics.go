package deployments

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"time"

	"aether/internal/kube"
	"aether/internal/metrics"
	"aether/internal/platform/httpx"
	"aether/internal/projects"
)

// The dashboard's charts: CPU, memory and restarts of a project's app, from Prometheus.
// Every number comes from a PromQL query run on request; nothing is stored or made up.

var metricRanges = map[string]time.Duration{"15m": 15 * time.Minute, "1h": time.Hour, "6h": 6 * time.Hour, "24h": 24 * time.Hour}

type metricsDTO struct {
	// connected | not_configured | unreachable
	Prometheus  string `json:"prometheus"`
	Message     string `json:"message,omitempty"`
	Range       string `json:"range"`
	StepSeconds int64  `json:"step_seconds"`
	Start       int64  `json:"start"` // Unix seconds
	End         int64  `json:"end"`
	// The busiest pod's CPU (millicores) and memory (MiB) at each step, and container restarts
	// in each step (all pods). Steps with no data are missing, not zero.
	CPU      []metrics.Point `json:"cpu_millicores"`
	Memory   []metrics.Point `json:"memory_mib"`
	Restarts []metrics.Point `json:"restarts"`
	// What the chart asks Kubernetes for, per pod (from kube-state-metrics); null if unknown.
	CPURequest  *float64 `json:"cpu_request_millicores"`
	MemoryLimit *float64 `json:"memory_limit_mib"`
}

// Metrics answers GET /projects/{id}/metrics?range=15m|1h|6h|24h (default 1h).
func (h *Handler) Metrics(w http.ResponseWriter, r *http.Request) error {
	p := projects.FromContext(r.Context())
	name := r.URL.Query().Get("range")
	if name == "" {
		name = "1h"
	}
	length, ok := metricRanges[name]
	if !ok {
		return httpx.BadRequest("range must be 15m, 1h, 6h or 24h.")
	}
	// About 120 points per chart; never finer than Prometheus' 15 s scrape interval.
	step := max(length/120, 15*time.Second)
	end := time.Now().Truncate(step)
	start := end.Add(-length)
	out := metricsDTO{Range: name, StepSeconds: int64(step.Seconds()), Start: start.Unix(), End: end.Unix(),
		CPU: []metrics.Point{}, Memory: []metrics.Point{}, Restarts: []metrics.Point{}}

	if h.metrics == nil {
		out.Prometheus = "not_configured"
		if h.kube == nil {
			out.Message = "Aether has no access to a Kubernetes cluster. Run `make cluster-up` and restart the API."
		} else {
			out.Message = "No Prometheus configured: set PROMETHEUS_SERVICE and restart the API."
		}
		httpx.WriteJSON(w, http.StatusOK, out)
		return nil
	}

	err := h.queryMetrics(r.Context(), p.Namespace, start, end, step, &out)
	var apiErr *kube.APIError
	var queryErr *metrics.QueryError
	switch {
	case err == nil:
		out.Prometheus = "connected"
	case errors.As(err, &queryErr):
		return httpx.Upstream("Prometheus refused Aether's query: " + queryErr.Message)
	case errors.As(err, &apiErr) && apiErr.Status == http.StatusForbidden:
		out.Prometheus, out.Message = "unreachable", "Aether isn't allowed to query Prometheus. Run `make monitoring-up` to add its read-only role."
	case errors.As(err, &apiErr):
		// The API server's proxy answers 404 or 503 when the Service or its pod isn't there.
		out.Prometheus, out.Message = "unreachable", "Prometheus isn't running in the cluster. Run `make monitoring-up`."
	default:
		out.Prometheus, out.Message = "unreachable", "Couldn't reach Prometheus: "+err.Error()
	}
	if err != nil {
		out.CPU, out.Memory, out.Restarts = []metrics.Point{}, []metrics.Point{}, []metrics.Point{}
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (h *Handler) queryMetrics(ctx context.Context, namespace string, start, end time.Time, step time.Duration, out *metricsDTO) error {
	// The namespace comes from Aether's database (aether-<slug>-<id>), never from the request.
	sel := fmt.Sprintf(`namespace=%q, container=%q`, namespace, appName)
	window := max(step, time.Minute) // rate() needs a few 15 s samples
	single := func(q string, scale float64) ([]metrics.Point, error) {
		series, err := h.metrics.Range(ctx, q, start, end, step)
		if err != nil || len(series) == 0 {
			return []metrics.Point{}, err
		}
		pts := series[0].Points
		for i := range pts {
			pts[i].V = round(pts[i].V*scale, 2)
		}
		return pts, nil
	}
	var err error
	// cAdvisor (in the kubelet) counts CPU seconds used; rate() turns that into cores.
	if out.CPU, err = single(fmt.Sprintf(`max(rate(container_cpu_usage_seconds_total{%s}[%s]))`, sel, promDuration(window)), 1000); err != nil {
		return err
	}
	// Working set: the memory the kernel counts against the container's limit.
	if out.Memory, err = single(fmt.Sprintf(`max(container_memory_working_set_bytes{%s})`, sel), 1.0/(1<<20)); err != nil {
		return err
	}
	// kube-state-metrics' restart counter per pod; the differences are computed exactly in Go.
	counters, err := h.metrics.Range(ctx, fmt.Sprintf(`kube_pod_container_status_restarts_total{%s}`, sel), start, end, step)
	if err != nil {
		return err
	}
	out.Restarts = metrics.Increases(counters)

	instant := func(q string, scale float64) (*float64, error) {
		v, err := h.metrics.Instant(ctx, q, end)
		if v != nil {
			x := round(*v*scale, 2)
			v = &x
		}
		return v, err
	}
	if out.CPURequest, err = instant(fmt.Sprintf(`max(kube_pod_container_resource_requests{%s, resource="cpu"})`, sel), 1000); err != nil {
		return err
	}
	out.MemoryLimit, err = instant(fmt.Sprintf(`max(kube_pod_container_resource_limits{%s, resource="memory"})`, sel), 1.0/(1<<20))
	return err
}

func promDuration(d time.Duration) string { return fmt.Sprintf("%ds", int64(d.Seconds())) }

func round(v float64, places int) float64 {
	p := math.Pow(10, float64(places))
	return math.Round(v*p) / p
}
