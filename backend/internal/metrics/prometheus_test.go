package metrics

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"
)

type fakeKube struct {
	paths []string
	body  string
	err   error
}

func (f *fakeKube) GetRaw(_ context.Context, path string) ([]byte, error) {
	f.paths = append(f.paths, path)
	return []byte(f.body), f.err
}

func TestRangeGoesThroughTheServiceProxy(t *testing.T) {
	k := &fakeKube{body: `{"status":"success","data":{"resultType":"matrix","result":[
		{"metric":{"pod":"a"},"values":[[100,"1.5"],[115,"NaN"],[130,"2"]]}]}}`}
	p, err := NewPrometheus(k, "monitoring/kps-prometheus:http-web")
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.Range(context.Background(), `sum(up{namespace="x"})`, time.Unix(100, 0), time.Unix(130, 0), 15*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	path, query, _ := strings.Cut(k.paths[0], "?")
	if path != "/api/v1/namespaces/monitoring/services/kps-prometheus:http-web/proxy/api/v1/query_range" {
		t.Fatalf("path %s", path)
	}
	q, _ := url.ParseQuery(query)
	if q.Get("query") != `sum(up{namespace="x"})` || q.Get("start") != "100" || q.Get("end") != "130" || q.Get("step") != "15" {
		t.Fatalf("query %v", q)
	}
	// NaN is dropped, not turned into 0.
	if len(got) != 1 || got[0].Labels["pod"] != "a" || len(got[0].Points) != 2 || got[0].Points[1] != (Point{T: 130, V: 2}) {
		t.Fatalf("got %+v", got)
	}
}

func TestInstantAndErrors(t *testing.T) {
	k := &fakeKube{body: `{"status":"success","data":{"resultType":"vector","result":[{"metric":{},"value":[100,"268435456"]}]}}`}
	p, _ := NewPrometheus(k, "monitoring/kps-prometheus:http-web")
	v, err := p.Instant(context.Background(), "x", time.Unix(100, 0))
	if err != nil || v == nil || *v != 268435456 {
		t.Fatalf("v=%v err=%v", v, err)
	}
	k.body = `{"status":"success","data":{"resultType":"vector","result":[]}}`
	if v, err := p.Instant(context.Background(), "x", time.Unix(100, 0)); err != nil || v != nil {
		t.Fatalf("no data: v=%v err=%v", v, err)
	}
	k.body = `{"status":"error","errorType":"bad_data","error":"parse error"}`
	var qe *QueryError
	if _, err := p.Instant(context.Background(), "x(", time.Unix(100, 0)); !errors.As(err, &qe) || qe.Message != "parse error" {
		t.Fatalf("err %v", err)
	}
	k.err = errors.New("down")
	if _, err := p.Range(context.Background(), "x", time.Unix(0, 0), time.Unix(1, 0), time.Second); err == nil {
		t.Fatal("want error")
	}
	if _, err := NewPrometheus(k, "kps-prometheus"); err == nil {
		t.Fatal("want error for a service without namespace")
	}
}

func TestIncreases(t *testing.T) {
	pts := func(vs ...float64) []Point {
		out := []Point{}
		for i, v := range vs {
			out = append(out, Point{T: int64(100 + 15*i), V: v})
		}
		return out
	}
	got := Increases([]Series{
		{Points: pts(3, 3, 4, 6, 6)},  // existed before: its 3 earlier restarts are not new
		{Points: pts(0, 2, 0, 1)[1:]}, // appears at t=115 with 2: not counted; reset to 0; then +1
	})
	want := []Point{{100, 0}, {115, 0}, {130, 1}, {145, 3}, {160, 0}}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}
