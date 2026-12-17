package tests

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"aether/internal/kube"
	"aether/internal/metrics"
)

// fakeProm answers PromQL by the metric name in the query, and records every query.
type fakeProm struct {
	mu      sync.Mutex
	queries []string
	steps   []time.Duration
	series  map[string][]metrics.Series
	values  map[string]float64
	err     error
}

func (f *fakeProm) find(q string) string {
	for _, name := range []string{"container_cpu_usage_seconds_total", "container_memory_working_set_bytes",
		"kube_pod_container_status_restarts_total", "kube_pod_container_resource_requests", "kube_pod_container_resource_limits"} {
		if strings.Contains(q, name) {
			return name
		}
	}
	return ""
}

func (f *fakeProm) Range(_ context.Context, q string, start, end time.Time, step time.Duration) ([]metrics.Series, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queries, f.steps = append(f.queries, q), append(f.steps, step)
	return f.series[f.find(q)], f.err
}

func (f *fakeProm) Instant(_ context.Context, q string, _ time.Time) (*float64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queries = append(f.queries, q)
	if v, ok := f.values[f.find(q)]; ok {
		return &v, f.err
	}
	return nil, f.err
}

func TestMetrics(t *testing.T) {
	e := setup(t, nil)
	c := e.newClient()
	c.login("alice")
	id := c.createProject("app")
	ns := c.do("GET", "/api/v1/projects/"+id, nil).Body["namespace"].(string)

	pts := func(vs ...float64) []metrics.Point {
		out := []metrics.Point{}
		for i, v := range vs {
			out = append(out, metrics.Point{T: int64(1000 + 30*i), V: v})
		}
		return out
	}
	e.prom.series = map[string][]metrics.Series{
		"container_cpu_usage_seconds_total":        {{Points: pts(0.0021, 0.0154)}},
		"container_memory_working_set_bytes":       {{Points: pts(5<<20, 5.5*(1<<20))}},
		"kube_pod_container_status_restarts_total": {{Points: pts(1, 1, 3)}, {Points: pts(0, 1)}},
	}
	e.prom.values = map[string]float64{"kube_pod_container_resource_requests": 0.25, "kube_pod_container_resource_limits": 256 << 20}

	r := c.do("GET", "/api/v1/projects/"+id+"/metrics?range=6h", nil)
	expect(t, r, 200)
	b := r.Body
	if b["prometheus"] != "connected" || b["range"] != "6h" || b["step_seconds"] != 180.0 || b["end"].(float64)-b["start"].(float64) != 6*3600 {
		t.Fatalf("body %v", b)
	}
	cpu := b["cpu_millicores"].([]any)
	if cpu[1].(map[string]any)["v"] != 15.4 { // cores → millicores
		t.Fatalf("cpu %v", cpu)
	}
	if mem := b["memory_mib"].([]any); mem[1].(map[string]any)["v"] != 5.5 {
		t.Fatalf("memory %v", mem)
	}
	// Restarts per step, summed over pods: +1 (second pod) at 1030, +2 at 1060.
	rs := b["restarts"].([]any)
	if len(rs) != 3 || rs[1].(map[string]any)["v"] != 1.0 || rs[2].(map[string]any)["v"] != 2.0 {
		t.Fatalf("restarts %v", rs)
	}
	if b["cpu_request_millicores"] != 250.0 || b["memory_limit_mib"] != 256.0 {
		t.Fatalf("limits %v", b)
	}
	// Every query is limited to this project's namespace and its app container.
	for _, q := range e.prom.queries {
		if !strings.Contains(q, `namespace="`+ns+`", container="app"`) {
			t.Fatalf("query not scoped: %s", q)
		}
	}
	if !strings.Contains(e.prom.queries[0], "[180s]") || e.prom.steps[0] != 3*time.Minute {
		t.Fatalf("rate window/step: %s %v", e.prom.queries[0], e.prom.steps[0])
	}

	// Short range: never finer than the 15 s scrape interval; rate() window at least 1 minute.
	e.prom.queries = nil
	r = c.do("GET", "/api/v1/projects/"+id+"/metrics?range=15m", nil)
	expect(t, r, 200)
	if r.Body["step_seconds"] != 15.0 || !strings.Contains(e.prom.queries[0], "[60s]") {
		t.Fatalf("15m: %v %s", r.Body["step_seconds"], e.prom.queries[0])
	}
	expect(t, c.do("GET", "/api/v1/projects/"+id+"/metrics?range=7d", nil), 400)

	// Another user's project: 404, and Prometheus is never asked.
	e.prom.queries = nil
	bob := e.newClient()
	bob.login("bob")
	expect(t, bob.do("GET", "/api/v1/projects/"+id+"/metrics", nil), 404)
	if len(e.prom.queries) != 0 {
		t.Fatalf("queried for another user: %v", e.prom.queries)
	}
}

func TestMetricsUnavailable(t *testing.T) {
	e := setup(t, nil)
	c := e.newClient()
	c.login("alice")
	id := c.createProject("app")

	cases := []struct {
		err  error
		want string
	}{
		{&kube.APIError{Status: 503, Message: "no endpoints available"}, "make monitoring-up"},
		{&kube.APIError{Status: 403, Message: "forbidden"}, "isn't allowed"},
	}
	for _, tc := range cases {
		e.prom.err = tc.err
		r := c.do("GET", "/api/v1/projects/"+id+"/metrics", nil)
		expect(t, r, 200)
		if r.Body["prometheus"] != "unreachable" || !strings.Contains(r.Body["message"].(string), tc.want) || len(r.Body["cpu_millicores"].([]any)) != 0 {
			t.Fatalf("%v: %v", tc.err, r.Body)
		}
	}
	e.prom.err = &metrics.QueryError{Message: "parse error"}
	expect(t, c.do("GET", "/api/v1/projects/"+id+"/metrics", nil), 502)

	e2 := setupWith(t, nil, false)
	c2 := e2.newClient()
	c2.login("alice")
	id2 := c2.createProject("app")
	r := c2.do("GET", "/api/v1/projects/"+id2+"/metrics", nil)
	expect(t, r, 200)
	if r.Body["prometheus"] != "not_configured" {
		t.Fatalf("%v", r.Body)
	}
}
