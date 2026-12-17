package kube

import (
	"context"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestPodLogs(t *testing.T) {
	var query string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/namespaces/aether-a/pods/app-1/log" {
			w.WriteHeader(400)
			_, _ = w.Write([]byte(`{"kind":"Status","message":"previous terminated container \"app\" in pod \"app-2\" not found"}`))
			return
		}
		query = r.URL.RawQuery
		_, _ = w.Write([]byte("2026-12-17T10:00:00Z hello\n"))
	}))
	defer srv.Close()
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "ca.crt"), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "token"), []byte("t"), 0o600)
	c, err := NewClient(srv.URL, filepath.Join(dir, "token"), filepath.Join(dir, "ca.crt"))
	if err != nil {
		t.Fatal(err)
	}
	logs, err := c.PodLogs(context.Background(), "aether-a", "app-1", "app", 50, true)
	want := "container=app&limitBytes=262144&previous=true&tailLines=50&timestamps=true"
	if err != nil || logs != "2026-12-17T10:00:00Z hello\n" || query != want {
		t.Fatalf("PodLogs: %q %v, query %q", logs, err, query)
	}
	_, err = c.PodLogs(context.Background(), "aether-a", "app-2", "app", 50, true)
	if e, ok := err.(*APIError); !ok || e.Status != 400 || e.Message == "" {
		t.Fatalf("expected a 400 APIError with Kubernetes' message, got %v", err)
	}
}
