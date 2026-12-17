package github

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// API is everything Aether uses from GitHub's REST API.
type API interface {
	Actions
	Contents
}

// Contents reads and writes single files in a repository through the GitHub Contents API.
// Aether uses it for the GitOps repository: every deploy is one commit to one file.
type Contents interface {
	// GetFile returns the file's content and its blob SHA (needed to update or delete
	// it). A missing file is an *APIError with Status 404.
	GetFile(ctx context.Context, token, repo, path, branch string) (content []byte, sha string, err error)
	// PutFile creates the file (sha "") or replaces it (sha = its current blob SHA) in
	// one commit, and returns that commit's SHA. GitHub answers 409 if sha is stale,
	// which stops two writers from silently overwriting each other.
	PutFile(ctx context.Context, token, repo, path, branch, message string, content []byte, sha string) (commitSHA string, err error)
	// DeleteFile removes the file in one commit.
	DeleteFile(ctx context.Context, token, repo, path, branch, message, sha string) error
}

// GetFile implements Contents.
func (c *ActionsClient) GetFile(ctx context.Context, token, repo, path, branch string) ([]byte, string, error) {
	var out struct {
		Type     string `json:"type"`
		SHA      string `json:"sha"`
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
	}
	if err := c.do(ctx, http.MethodGet, token, contentsPath(repo, path)+"?ref="+url.QueryEscape(branch), nil, &out); err != nil {
		return nil, "", err
	}
	if out.Type != "file" || out.Encoding != "base64" {
		return nil, "", &APIError{Status: http.StatusUnprocessableEntity, Message: path + " is not a file"}
	}
	content, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(out.Content, "\n", ""))
	return content, out.SHA, err
}

// PutFile implements Contents.
func (c *ActionsClient) PutFile(ctx context.Context, token, repo, path, branch, message string, content []byte, sha string) (string, error) {
	body := map[string]string{"message": message, "content": base64.StdEncoding.EncodeToString(content), "branch": branch}
	if sha != "" {
		body["sha"] = sha
	}
	var out struct {
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	err := c.do(ctx, http.MethodPut, token, contentsPath(repo, path), body, &out)
	return out.Commit.SHA, err
}

// DeleteFile implements Contents.
func (c *ActionsClient) DeleteFile(ctx context.Context, token, repo, path, branch, message, sha string) error {
	return c.do(ctx, http.MethodDelete, token, contentsPath(repo, path), map[string]string{"message": message, "sha": sha, "branch": branch}, nil)
}

func contentsPath(repo, path string) string {
	parts := strings.Split(path, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return "/repos/" + repo + "/contents/" + strings.Join(parts, "/")
}

// do sends one request to the GitHub API and decodes a 2xx JSON answer into `into`
// (if not nil). Anything else becomes an *APIError.
func (c *ActionsClient) do(ctx context.Context, method, token, path string, body, into any) error {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.APIBaseURL+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", "aether")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return err
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		var e struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(data, &e)
		if e.Message == "" {
			e.Message = http.StatusText(res.StatusCode)
		}
		return &APIError{Status: res.StatusCode, Message: e.Message}
	}
	if into == nil || len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, into)
}
