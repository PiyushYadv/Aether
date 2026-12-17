package github

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestActionsClient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" || r.Header.Get("X-GitHub-Api-Version") == "" {
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"message":"Bad credentials"}`))
			return
		}
		switch r.URL.Path {
		case "/repos/octo/app/actions/workflows/aether.yml/runs":
			if r.URL.Query().Get("branch") != "main" {
				t.Errorf("branch filter missing: %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"workflow_runs":[{"id":7,"head_sha":"abc","event":"push","status":"completed","conclusion":"success",
				"head_commit":{"message":"fix: thing","author":{"name":"Ada"}}}]}`))
		case "/repos/octo/app/actions/runs/7/attempts/1/jobs":
			_, _ = w.Write([]byte(`{"jobs":[{"name":"test","status":"completed","conclusion":"failure"}]}`))
		default:
			w.WriteHeader(404)
			_, _ = w.Write([]byte(`{"message":"Not Found"}`))
		}
	}))
	defer srv.Close()
	c := NewActionsClient(srv.URL)
	ctx := context.Background()

	runs, err := c.ListWorkflowRuns(ctx, "tok", "octo/app", "aether.yml", "main")
	if err != nil || len(runs) != 1 || runs[0].ID != 7 || !runs[0].Completed() || *runs[0].Conclusion != "success" ||
		runs[0].HeadCommit.Author.Name != "Ada" {
		t.Fatalf("runs=%+v err=%v", runs, err)
	}
	jobs, err := c.ListRunJobs(ctx, "tok", "octo/app", 7, 1)
	if err != nil || len(jobs) != 1 || jobs[0].Name != "test" {
		t.Fatalf("jobs=%+v err=%v", jobs, err)
	}
	if _, err := c.GetRunAttempt(ctx, "tok", "octo/app", 99, 1); StatusOf(err) != 404 {
		t.Fatalf("want 404, got %v", err)
	}
	if _, err := c.ListWorkflowRuns(ctx, "bad", "octo/app", "aether.yml", "main"); StatusOf(err) != 401 || err.Error() != "github: 401 Bad credentials" {
		t.Fatalf("want 401, got %v", err)
	}
}
