package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func fakeServer(t *testing.T) *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /login/oauth/access_token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Form.Get("client_secret") != "sec" || r.Form.Get("code_verifier") != "ver" || r.Header.Get("Accept") != "application/json" {
			t.Errorf("bad exchange request: %v", r.Form)
		}
		if r.Form.Get("code") != "good" {
			// GitHub's real behaviour: HTTP 200 with an error field.
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "bad_verification_code"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "ghu_x", "refresh_token": "ghr_y", "expires_in": 28800, "refresh_token_expires_in": 15897600})
	})
	mux.HandleFunc("GET /user", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer ghu_x" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 7, "login": "octo", "name": "Octo", "avatar_url": "a"})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestOAuthClient(t *testing.T) {
	srv := fakeServer(t)
	c := NewOAuthClient("cid", "sec", srv.URL, srv.URL)
	ctx := context.Background()

	u, _ := url.Parse(c.AuthorizeURL("st", "ch", "http://cb"))
	q := u.Query()
	if q.Get("client_id") != "cid" || q.Get("code_challenge_method") != "S256" || q.Get("state") != "st" || q.Get("redirect_uri") != "http://cb" {
		t.Fatalf("authorize URL: %s", u)
	}

	if _, err := c.Exchange(ctx, "bad", "ver", "http://cb"); !errors.Is(err, ErrBadCode) {
		t.Fatalf("want ErrBadCode, got %v", err)
	}
	tok, err := c.Exchange(ctx, "good", "ver", "http://cb")
	if err != nil || tok.AccessToken != "ghu_x" || tok.AccessExpiresAt == nil || tok.RefreshExpiresAt == nil {
		t.Fatalf("exchange: %+v %v", tok, err)
	}
	user, err := c.GetUser(ctx, tok.AccessToken)
	if err != nil || user.ID != 7 || user.Login != "octo" {
		t.Fatalf("get user: %+v %v", user, err)
	}
	if _, err := c.GetUser(ctx, "wrong"); err == nil {
		t.Fatal("expected error for rejected token")
	}
}
