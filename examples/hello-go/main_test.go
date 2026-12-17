package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func get(t *testing.T, path string) (int, map[string]string) {
	t.Helper()
	rec := httptest.NewRecorder()
	newMux().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	var body map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return rec.Code, body
}

func TestHealthz(t *testing.T) {
	code, body := get(t, "/healthz")
	if code != http.StatusOK || body["status"] != "ok" {
		t.Fatalf("got %d %v", code, body)
	}
}

func TestHello(t *testing.T) {
	code, body := get(t, "/")
	if code != http.StatusOK || body["message"] != "Hello from Aether, v2!" || body["version"] == "" {
		t.Fatalf("got %d %v", code, body)
	}
}

func TestUnknownPath(t *testing.T) {
	if code, _ := get(t, "/nope"); code != http.StatusNotFound {
		t.Fatalf("got %d", code)
	}
}
