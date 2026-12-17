package tests

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeActions is a stand-in for the GitHub Actions REST API: just the endpoints Aether
// calls, with responses shaped like GitHub's. Tests add runs and jobs, then sync.
type fakeActions struct {
	ts *httptest.Server

	mu       sync.Mutex
	runs     map[string][]map[string]any // repo → runs, newest first (as GitHub returns them)
	attempts map[string]map[string]any   // "repo/runID/attempt" → older attempts
	jobs     map[string][]map[string]any // "runID/attempt" → jobs
	missing  map[string]bool             // repos whose aether.yml does not exist
	tokens   []string                    // bearer tokens seen, to check which token was used
	calls    int

	// Contents API (the GitOps repository).
	files       map[string]string // "repo/path" → content
	fileSHAs    map[string]string // "repo/path" → blob SHA
	commits     []string          // commit messages, oldest first
	writeStatus int               // if set, PUT and DELETE answer with this status
}

func newFakeActions(t *testing.T) *fakeActions {
	f := &fakeActions{runs: map[string][]map[string]any{}, attempts: map[string]map[string]any{},
		jobs: map[string][]map[string]any{}, missing: map[string]bool{},
		files: map[string]string{}, fileSHAs: map[string]string{}}
	f.ts = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.ts.Close)
	return f
}

func (f *fakeActions) url() string { return f.ts.URL }

func (f *fakeActions) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	f.tokens = append(f.tokens, tok)
	if !strings.HasPrefix(tok, "ghu_") {
		writeGH(w, 401, map[string]any{"message": "Bad credentials"})
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/repos/"), "/")
	if len(parts) < 4 {
		writeGH(w, 404, map[string]any{"message": "Not Found"})
		return
	}
	repo := parts[0] + "/" + parts[1]
	if parts[2] == "contents" {
		f.serveContents(w, r, repo+"/"+strings.Join(parts[3:], "/"))
		return
	}
	switch {
	case len(parts) == 6 && parts[3] == "workflows" && parts[5] == "runs":
		if f.missing[repo] || parts[4] != "aether.yml" {
			writeGH(w, 404, map[string]any{"message": "Not Found"})
			return
		}
		var out []map[string]any
		for _, run := range f.runs[repo] {
			if run["head_branch"] == r.URL.Query().Get("branch") {
				out = append(out, run)
			}
		}
		writeGH(w, 200, map[string]any{"total_count": len(out), "workflow_runs": out})
	case len(parts) == 8 && parts[3] == "runs" && parts[5] == "attempts" && parts[7] == "jobs":
		writeGH(w, 200, map[string]any{"jobs": f.jobs[parts[4]+"/"+parts[6]]})
	case len(parts) == 7 && parts[3] == "runs" && parts[5] == "attempts":
		key := repo + "/" + parts[4] + "/" + parts[6]
		if run, ok := f.attempts[key]; ok {
			writeGH(w, 200, run)
			return
		}
		for _, run := range f.runs[repo] {
			if fmt.Sprint(run["id"]) == parts[4] && fmt.Sprint(run["run_attempt"]) == parts[6] {
				writeGH(w, 200, run)
				return
			}
		}
		writeGH(w, 404, map[string]any{"message": "Not Found"})
	default:
		writeGH(w, 404, map[string]any{"message": "Not Found"})
	}
}

func writeGH(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

type runSpec struct {
	id         int64
	attempt    int
	sha        string
	event      string
	branch     string
	status     string // queued, in_progress, completed
	conclusion string // when completed
	message    string
	created    time.Time
}

// setRun adds a run or replaces the run with the same ID (like GitHub updating it).
func (f *fakeActions) setRun(repo string, r runSpec) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.event == "" {
		r.event = "push"
	}
	if r.branch == "" {
		r.branch = "main"
	}
	if r.attempt == 0 {
		r.attempt = 1
	}
	if r.created.IsZero() {
		r.created = time.Now()
	}
	started := r.created.Add(2 * time.Second)
	run := map[string]any{
		"id": r.id, "run_attempt": r.attempt, "head_sha": r.sha, "head_branch": r.branch, "event": r.event,
		"status": r.status, "conclusion": nil, "html_url": fmt.Sprintf("https://github.example/%s/actions/runs/%d", repo, r.id),
		"created_at": r.created.UTC().Format(time.RFC3339), "run_started_at": started.UTC().Format(time.RFC3339),
		"updated_at":  time.Now().UTC().Format(time.RFC3339),
		"head_commit": map[string]any{"message": r.message, "author": map[string]any{"name": "Ada Lovelace"}},
	}
	if r.status == "completed" {
		run["conclusion"] = r.conclusion
	}
	list := f.runs[repo]
	for i, existing := range list {
		if existing["id"] == r.id {
			list[i] = run
			return
		}
	}
	f.runs[repo] = append([]map[string]any{run}, list...)
}

// removeRun drops a run from the list endpoint, keeping it reachable by attempt.
func (f *fakeActions) removeRun(repo string, id int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	list := f.runs[repo]
	for i, run := range list {
		if run["id"] == id {
			f.attempts[fmt.Sprintf("%s/%d/%v", repo, id, run["run_attempt"])] = run
			f.runs[repo] = append(list[:i:i], list[i+1:]...)
			return
		}
	}
}

func (f *fakeActions) setJobs(runID int64, attempt int, jobs map[string]string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []map[string]any
	for name, conclusion := range jobs {
		out = append(out, map[string]any{"name": name, "status": "completed", "conclusion": conclusion})
	}
	f.jobs[fmt.Sprintf("%d/%d", runID, attempt)] = out
}

// finishRemovedAttempt completes an attempt that is no longer in the list endpoint
// (see removeRun), the way a run finishes on GitHub while Aether isn't looking.
func (f *fakeActions) finishRemovedAttempt(repo string, id int64, attempt int, conclusion string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	run := f.attempts[fmt.Sprintf("%s/%d/%d", repo, id, attempt)]
	run["status"], run["conclusion"] = "completed", conclusion
	run["updated_at"] = time.Now().UTC().Format(time.RFC3339)
}

// deleteRun removes a run entirely, as if it was deleted on GitHub.
func (f *fakeActions) deleteRun(repo string, id int64, attempt int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.attempts, fmt.Sprintf("%s/%d/%d", repo, id, attempt))
}

func (f *fakeActions) lastToken() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.tokens) == 0 {
		return ""
	}
	return f.tokens[len(f.tokens)-1]
}

func (f *fakeActions) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// serveContents fakes GET/PUT/DELETE /repos/{repo}/contents/{path}, including GitHub's
// check that an update names the file's current SHA.
func (f *fakeActions) serveContents(w http.ResponseWriter, r *http.Request, key string) {
	content, exists := f.files[key]
	switch r.Method {
	case http.MethodGet:
		if !exists {
			writeGH(w, 404, map[string]any{"message": "Not Found"})
			return
		}
		writeGH(w, 200, map[string]any{"type": "file", "encoding": "base64", "sha": f.fileSHAs[key],
			"content": base64.StdEncoding.EncodeToString([]byte(content))})
	case http.MethodPut, http.MethodDelete:
		if f.writeStatus != 0 {
			writeGH(w, f.writeStatus, map[string]any{"message": "Resource not accessible by integration"})
			return
		}
		var body struct{ Message, Content, SHA, Branch string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		if exists && body.SHA != f.fileSHAs[key] || !exists && body.SHA != "" {
			writeGH(w, 409, map[string]any{"message": "sha does not match"})
			return
		}
		commit := fmt.Sprintf("%040x", len(f.commits)+1000)
		f.commits = append(f.commits, body.Message)
		if r.Method == http.MethodDelete {
			delete(f.files, key)
			delete(f.fileSHAs, key)
		} else {
			data, _ := base64.StdEncoding.DecodeString(body.Content)
			f.files[key] = string(data)
			f.fileSHAs[key] = fmt.Sprintf("blob%d", len(f.commits))
		}
		writeGH(w, 200, map[string]any{"commit": map[string]any{"sha": commit}})
	}
}

func (f *fakeActions) file(key string) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.files[key]
	return c, ok
}

func (f *fakeActions) setWriteStatus(status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.writeStatus = status
}

func (f *fakeActions) commitCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.commits)
}

func (f *fakeActions) lastCommit() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.commits) == 0 {
		return ""
	}
	return f.commits[len(f.commits)-1]
}
