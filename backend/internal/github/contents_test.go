package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestContents(t *testing.T) {
	var last struct {
		method, path, ref string
		body              map[string]string
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		last.method, last.path, last.ref = r.Method, r.URL.EscapedPath(), r.URL.Query().Get("ref")
		last.body = nil
		_ = json.NewDecoder(r.Body).Decode(&last.body)
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repos/o/g/contents/apps/ns/values.yaml":
			// GitHub wraps base64 content at 60 characters.
			enc := base64.StdEncoding.EncodeToString([]byte("image:\n  tag: \"abc\"\n"))
			_ = json.NewEncoder(w).Encode(map[string]string{"type": "file", "encoding": "base64", "sha": "blob1", "content": enc[:10] + "\n" + enc[10:]})
		case r.Method == http.MethodGet:
			w.WriteHeader(404)
			_, _ = w.Write([]byte(`{"message":"Not Found"}`))
		case r.Method == http.MethodPut:
			_, _ = w.Write([]byte(`{"commit":{"sha":"c0ffee"}}`))
		case r.Method == http.MethodDelete:
			_, _ = w.Write([]byte(`{"commit":{"sha":"d00d"}}`))
		}
	}))
	defer srv.Close()
	c := NewActionsClient(srv.URL)
	ctx := context.Background()

	content, sha, err := c.GetFile(ctx, "t", "o/g", "apps/ns/values.yaml", "main")
	if err != nil || sha != "blob1" || string(content) != "image:\n  tag: \"abc\"\n" || last.ref != "main" {
		t.Fatalf("GetFile: %q %q %v", content, sha, err)
	}
	if _, _, err := c.GetFile(ctx, "t", "o/g", "apps/other/values.yaml", "main"); StatusOf(err) != 404 {
		t.Fatalf("expected 404, got %v", err)
	}

	commit, err := c.PutFile(ctx, "t", "o/g", "apps/ns/values.yaml", "main", "Deploy", []byte("x: 1\n"), "blob1")
	if err != nil || commit != "c0ffee" || last.method != http.MethodPut || last.body["sha"] != "blob1" || last.body["branch"] != "main" ||
		last.body["content"] != base64.StdEncoding.EncodeToString([]byte("x: 1\n")) {
		t.Fatalf("PutFile: %q %v %+v", commit, err, last)
	}
	if _, err := c.PutFile(ctx, "t", "o/g", "apps/new/values.yaml", "main", "Deploy", []byte("x"), ""); err != nil {
		t.Fatal(err)
	}
	if _, ok := last.body["sha"]; ok {
		t.Fatal("creating a file must not send a sha")
	}
	if err := c.DeleteFile(ctx, "t", "o/g", "apps/ns/values.yaml", "main", "Remove", "blob1"); err != nil || last.method != http.MethodDelete || last.body["sha"] != "blob1" {
		t.Fatalf("DeleteFile: %v %+v", err, last)
	}
}
