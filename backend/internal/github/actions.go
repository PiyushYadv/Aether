package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// Actions reads GitHub Actions workflow runs. It is an interface so tests can point it
// at a fake GitHub; the real implementation is ActionsClient.
type Actions interface {
	ListWorkflowRuns(ctx context.Context, token, repo, workflowFile, branch string) ([]Run, error)
	GetRunAttempt(ctx context.Context, token, repo string, runID int64, attempt int32) (Run, error)
	ListRunJobs(ctx context.Context, token, repo string, runID int64, attempt int32) ([]Job, error)
}

// Run is the part of a GitHub workflow run Aether uses.
type Run struct {
	ID           int64      `json:"id"`
	RunAttempt   int32      `json:"run_attempt"` // 1, then 2, 3… for each "Re-run"
	HeadSHA      string     `json:"head_sha"`
	HeadBranch   string     `json:"head_branch"`
	Event        string     `json:"event"`      // push, workflow_dispatch, …
	Status       string     `json:"status"`     // queued, in_progress, completed, …
	Conclusion   *string    `json:"conclusion"` // success, failure, cancelled, … once completed
	HTMLURL      string     `json:"html_url"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	RunStartedAt *time.Time `json:"run_started_at"`
	HeadCommit   *struct {
		Message string `json:"message"`
		Author  struct {
			Name string `json:"name"`
		} `json:"author"`
	} `json:"head_commit"`
}

func (r Run) Completed() bool { return r.Status == "completed" }

// Job is one job of a run ("test" or "build" in Aether's workflow).
type Job struct {
	Name       string  `json:"name"`
	Status     string  `json:"status"`
	Conclusion *string `json:"conclusion"`
}

// APIError is a non-2xx answer from GitHub.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string { return fmt.Sprintf("github: %d %s", e.Status, e.Message) }

// StatusOf returns the HTTP status of a GitHub API error, or 0 for other errors
// (network failures, timeouts).
func StatusOf(err error) int {
	var e *APIError
	if errors.As(err, &e) {
		return e.Status
	}
	return 0
}

type ActionsClient struct {
	APIBaseURL string
	HTTP       *http.Client
}

func NewActionsClient(apiBaseURL string) *ActionsClient {
	return &ActionsClient{APIBaseURL: apiBaseURL, HTTP: &http.Client{Timeout: 15 * time.Second}}
}

// ListWorkflowRuns returns the 20 most recent runs of one workflow file on a branch,
// newest first. repo is "owner/name".
func (c *ActionsClient) ListWorkflowRuns(ctx context.Context, token, repo, workflowFile, branch string) ([]Run, error) {
	q := url.Values{"branch": {branch}, "per_page": {"20"}, "exclude_pull_requests": {"true"}}
	var out struct {
		WorkflowRuns []Run `json:"workflow_runs"`
	}
	err := c.get(ctx, token, "/repos/"+repo+"/actions/workflows/"+url.PathEscape(workflowFile)+"/runs?"+q.Encode(), &out)
	return out.WorkflowRuns, err
}

// GetRunAttempt returns one specific attempt of a run (the list endpoint only shows
// the latest attempt).
func (c *ActionsClient) GetRunAttempt(ctx context.Context, token, repo string, runID int64, attempt int32) (Run, error) {
	var r Run
	err := c.get(ctx, token, "/repos/"+repo+"/actions/runs/"+strconv.FormatInt(runID, 10)+"/attempts/"+strconv.Itoa(int(attempt)), &r)
	return r, err
}

// ListRunJobs returns the jobs of one attempt of a run.
func (c *ActionsClient) ListRunJobs(ctx context.Context, token, repo string, runID int64, attempt int32) ([]Job, error) {
	var out struct {
		Jobs []Job `json:"jobs"`
	}
	err := c.get(ctx, token, "/repos/"+repo+"/actions/runs/"+strconv.FormatInt(runID, 10)+"/attempts/"+strconv.Itoa(int(attempt))+"/jobs", &out)
	return out.Jobs, err
}

func (c *ActionsClient) get(ctx context.Context, token, path string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.APIBaseURL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", "aether")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		var e struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(body, &e)
		if e.Message == "" {
			e.Message = http.StatusText(res.StatusCode)
		}
		return &APIError{Status: res.StatusCode, Message: e.Message}
	}
	return json.Unmarshal(body, into)
}
