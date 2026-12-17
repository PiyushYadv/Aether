// Package metrics reads time series from Prometheus. Aether reaches Prometheus through the
// Kubernetes API server's service proxy, with the same read-only token it uses for pods:
// no extra port, password or network path. RBAC allows only GET on that one Service.
package metrics

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"time"
)

// Getter sends a GET to the Kubernetes API. *kube.Client implements it.
type Getter interface {
	GetRaw(ctx context.Context, path string) ([]byte, error)
}

// Querier runs PromQL. Aether builds every query itself; users never send PromQL.
type Querier interface {
	// Range evaluates the query at every step from start to end (Prometheus' query_range).
	Range(ctx context.Context, query string, start, end time.Time, step time.Duration) ([]Series, error)
	// Instant evaluates the query once; nil when it has no value.
	Instant(ctx context.Context, query string, at time.Time) (*float64, error)
}

// Point is one sample: Unix seconds and a value.
type Point struct {
	T int64   `json:"t"`
	V float64 `json:"v"`
}

// Series is one labelled time series. Steps with no data are simply missing.
type Series struct {
	Labels map[string]string
	Points []Point
}

// Prometheus queries one Prometheus Service through the API server's proxy.
type Prometheus struct {
	kube Getter
	base string // /api/v1/namespaces/<ns>/services/<name>:<port>/proxy
}

var servicePattern = regexp.MustCompile(`^([a-z0-9-]+)/([a-z0-9-]+(?::[a-z0-9-]+)?)$`)

// NewPrometheus takes the Service as "namespace/name:port", e.g. monitoring/kps-prometheus:http-web.
func NewPrometheus(k Getter, service string) (*Prometheus, error) {
	m := servicePattern.FindStringSubmatch(service)
	if m == nil {
		return nil, fmt.Errorf("prometheus service %q must look like namespace/name:port", service)
	}
	return &Prometheus{kube: k, base: "/api/v1/namespaces/" + m[1] + "/services/" + m[2] + "/proxy"}, nil
}

// QueryError is Prometheus refusing a query (a bug in Aether's PromQL, not an outage).
type QueryError struct{ Message string }

func (e *QueryError) Error() string { return "prometheus: " + e.Message }

type response struct {
	Status string `json:"status"`
	Error  string `json:"error"`
	Data   struct {
		Result []struct {
			Metric map[string]string `json:"metric"`
			Value  [2]any            `json:"value"`  // instant
			Values [][2]any          `json:"values"` // range
		} `json:"result"`
	} `json:"data"`
}

func (p *Prometheus) call(ctx context.Context, endpoint string, params url.Values) (*response, error) {
	body, err := p.kube.GetRaw(ctx, p.base+endpoint+"?"+params.Encode())
	if err != nil {
		return nil, err
	}
	var r response
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, fmt.Errorf("prometheus: unexpected answer: %w", err)
	}
	if r.Status != "success" {
		return nil, &QueryError{Message: r.Error}
	}
	return &r, nil
}

func (p *Prometheus) Range(ctx context.Context, query string, start, end time.Time, step time.Duration) ([]Series, error) {
	r, err := p.call(ctx, "/api/v1/query_range", url.Values{
		"query": {query},
		"start": {strconv.FormatInt(start.Unix(), 10)},
		"end":   {strconv.FormatInt(end.Unix(), 10)},
		"step":  {strconv.FormatFloat(step.Seconds(), 'f', -1, 64)},
	})
	if err != nil {
		return nil, err
	}
	out := make([]Series, 0, len(r.Data.Result))
	for _, res := range r.Data.Result {
		s := Series{Labels: res.Metric, Points: make([]Point, 0, len(res.Values))}
		for _, v := range res.Values {
			if pt, ok := toPoint(v); ok {
				s.Points = append(s.Points, pt)
			}
		}
		out = append(out, s)
	}
	return out, nil
}

func (p *Prometheus) Instant(ctx context.Context, query string, at time.Time) (*float64, error) {
	r, err := p.call(ctx, "/api/v1/query", url.Values{"query": {query}, "time": {strconv.FormatInt(at.Unix(), 10)}})
	if err != nil {
		return nil, err
	}
	if len(r.Data.Result) == 0 {
		return nil, nil
	}
	pt, ok := toPoint(r.Data.Result[0].Value)
	if !ok {
		return nil, nil
	}
	return &pt.V, nil
}

// toPoint reads Prometheus' [unixSeconds, "value"] pair; NaN and ±Inf are dropped.
func toPoint(v [2]any) (Point, bool) {
	t, ok1 := v[0].(float64)
	s, ok2 := v[1].(string)
	if !ok1 || !ok2 {
		return Point{}, false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return Point{}, false
	}
	return Point{T: int64(t), V: f}, true
}

// Increases turns per-pod counters sampled at each step (container restarts) into the number
// of new counts in each step, summed over pods. Exact, with no extrapolation. A value going
// down (a counter reset) counts as 0. A series' first sample counts as 0 too: it may be a pod
// that existed before Prometheus did, so its total isn't new. The cost: a new pod's restarts
// before its first scrape (15 s) are missed.
func Increases(series []Series) []Point {
	byT := map[int64]float64{}
	for _, s := range series {
		for i, pt := range s.Points {
			d := 0.0
			if i > 0 {
				d = math.Max(0, pt.V-s.Points[i-1].V)
			}
			byT[pt.T] += d
		}
	}
	out := make([]Point, 0, len(byT))
	for t, v := range byT {
		out = append(out, Point{T: t, V: v})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].T < out[j].T })
	return out
}
