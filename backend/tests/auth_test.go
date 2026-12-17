package tests

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/url"
	"strings"
	"testing"

	"aether/internal/github"
)

func TestDevLoginCreatesPersonalWorkspace(t *testing.T) {
	e := setup(t, nil)
	c := e.newClient()

	expect(t, c.do("GET", "/api/v1/me", nil), 401)
	c.login("alice")

	me := c.do("GET", "/api/v1/me", nil)
	expect(t, me, 200)
	if me.Body["login"] != "dev:alice" || me.Body["is_dev_account"] != true {
		t.Fatalf("unexpected /me: %v", me.Body)
	}
	ws := c.do("GET", "/api/v1/workspaces", nil)
	list := ws.Body["workspaces"].([]any)
	if len(list) != 1 {
		t.Fatalf("want 1 workspace, got %v", list)
	}
	w := list[0].(map[string]any)
	if w["is_personal"] != true || w["role"] != "owner" || w["slug"] != "alice" {
		t.Fatalf("unexpected personal workspace: %v", w)
	}

	// Signing in again must not create a second workspace.
	c2 := e.newClient()
	c2.login("alice")
	if n := len(c2.do("GET", "/api/v1/workspaces", nil).Body["workspaces"].([]any)); n != 1 {
		t.Fatalf("second sign-in created another workspace: %d", n)
	}
}

func TestSessionCookieIsHardenedAndStoredHashed(t *testing.T) {
	e := setup(t, nil)
	c := e.newClient()
	r := c.do("POST", "/api/v1/auth/dev-login", map[string]string{"login": "alice"})
	cookie := r.Header.Get("Set-Cookie")
	for _, attr := range []string{"aether_session=", "HttpOnly", "SameSite=Lax", "Path=/"} {
		if !strings.Contains(cookie, attr) {
			t.Errorf("cookie missing %s: %s", attr, cookie)
		}
	}
	token := strings.SplitN(strings.TrimPrefix(cookie, "aether_session="), ";", 2)[0]
	var n int
	_ = e.pool.QueryRow(context.Background(), "SELECT count(*) FROM sessions WHERE token_hash = $1", []byte(token)).Scan(&n)
	if n != 0 {
		t.Fatal("raw session token found in the database")
	}
	sum := sha256.Sum256([]byte(token))
	_ = e.pool.QueryRow(context.Background(), "SELECT count(*) FROM sessions WHERE token_hash = $1", sum[:]).Scan(&n)
	if n != 1 {
		t.Fatal("hashed session token not found")
	}
}

func TestLogoutRevokesSession(t *testing.T) {
	e := setup(t, nil)
	c := e.newClient()
	c.login("alice")
	expect(t, c.do("POST", "/api/v1/auth/logout", nil), 204)
	expect(t, c.do("GET", "/api/v1/me", nil), 401)
}

func TestCrossOriginMutationRejected(t *testing.T) {
	e := setup(t, nil)
	c := e.newClient()
	c.login("alice")
	ws := c.personalWorkspace()
	body := map[string]any{"name": "x", "repo_full_name": "o/x", "port": 80}

	r := c.do("POST", "/api/v1/workspaces/"+ws+"/projects", body, "Origin", "https://evil.example")
	expect(t, r, 403)
	r = c.do("POST", "/api/v1/workspaces/"+ws+"/projects", body, "Sec-Fetch-Site", "cross-site")
	expect(t, r, 403)
	r = c.do("POST", "/api/v1/workspaces/"+ws+"/projects", body, "Origin", appOrigin)
	expect(t, r, 201)
}

func TestRateLimitOnAuthRoutes(t *testing.T) {
	e := setup(t, nil)
	c := e.newClient()
	for i := 0; i < 30; i++ {
		expect(t, c.do("GET", "/api/v1/auth/providers", nil), 200)
	}
	r := c.do("GET", "/api/v1/auth/providers", nil)
	expect(t, r, 429)
	if r.Header.Get("Retry-After") == "" {
		t.Error("429 must include Retry-After")
	}
	// A different client IP has its own budget.
	expect(t, e.newClient().do("GET", "/api/v1/auth/providers", nil), 200)
}

// fakeGitHub implements github.OAuth and checks the PKCE proof like GitHub does.
type fakeGitHub struct {
	challenge   string
	redirectURI string
	user        github.User
}

func (f *fakeGitHub) AuthorizeURL(state, challenge, redirectURI string) string {
	f.challenge, f.redirectURI = challenge, redirectURI
	return "https://github.example/login/oauth/authorize?state=" + url.QueryEscape(state)
}

func (f *fakeGitHub) Exchange(_ context.Context, code, verifier, redirectURI string) (github.Token, error) {
	sum := sha256.Sum256([]byte(verifier))
	if code != "good-code" || base64.RawURLEncoding.EncodeToString(sum[:]) != f.challenge || redirectURI != f.redirectURI {
		return github.Token{}, errors.New("bad code or PKCE verifier")
	}
	return github.Token{AccessToken: "ghu_faketokenvalue000000000000", RefreshToken: "ghr_fakerefresh"}, nil
}

func (f *fakeGitHub) GetUser(_ context.Context, token string) (github.User, error) {
	if token != "ghu_faketokenvalue000000000000" {
		return github.User{}, errors.New("bad token")
	}
	return f.user, nil
}

func TestGitHubOAuthFlow(t *testing.T) {
	gh := &fakeGitHub{user: github.User{ID: 42, Login: "octocat", Name: "The Octocat", AvatarURL: "https://avatars.example/1"}}
	e := setup(t, gh)
	c := e.newClient()

	r := c.do("GET", "/api/v1/auth/github/login?next=/w/abc", nil)
	expect(t, r, 302)
	loc, _ := url.Parse(r.Header.Get("Location"))
	state := loc.Query().Get("state")
	if state == "" || gh.redirectURI != appOrigin+"/api/v1/auth/github/callback" {
		t.Fatalf("bad authorize redirect: %s (redirect_uri %s)", loc, gh.redirectURI)
	}

	// A callback from a browser that did not start the flow (no state cookie) is rejected.
	attacker := e.newClient()
	r = attacker.do("GET", "/api/v1/auth/github/callback?code=good-code&state="+state, nil)
	if !strings.Contains(r.Header.Get("Location"), "error=state_mismatch") {
		t.Fatalf("login CSRF not blocked: %s", r.Header.Get("Location"))
	}

	r = c.do("GET", "/api/v1/auth/github/callback?code=good-code&state="+state, nil)
	expect(t, r, 302)
	if got := r.Header.Get("Location"); got != appOrigin+"/w/abc" {
		t.Fatalf("redirect after sign-in = %q", got)
	}
	me := c.do("GET", "/api/v1/me", nil)
	expect(t, me, 200)
	if me.Body["login"] != "octocat" || me.Body["is_dev_account"] != false {
		t.Fatalf("unexpected user: %v", me.Body)
	}

	// The state is single-use: replaying the callback fails.
	r = c.do("GET", "/api/v1/auth/github/callback?code=good-code&state="+state, nil)
	if !strings.Contains(r.Header.Get("Location"), "error=") {
		t.Fatalf("replayed callback should fail: %s", r.Header.Get("Location"))
	}

	// The GitHub token is stored encrypted, never in plaintext.
	var enc []byte
	if err := e.pool.QueryRow(context.Background(),
		"SELECT t.access_token_enc FROM github_tokens t JOIN users u ON u.id = t.user_id WHERE u.github_id = 42").Scan(&enc); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(enc), "ghu_") {
		t.Fatal("GitHub token stored in plaintext")
	}
}

func TestGitHubRenameFreesOldLogin(t *testing.T) {
	gh := &fakeGitHub{}
	e := setup(t, gh)
	signIn := func(id int64, login string) {
		gh.user = github.User{ID: id, Login: login}
		c := e.newClient()
		r := c.do("GET", "/api/v1/auth/github/login", nil)
		loc, _ := url.Parse(r.Header.Get("Location"))
		r = c.do("GET", "/api/v1/auth/github/callback?code=good-code&state="+loc.Query().Get("state"), nil)
		if strings.Contains(r.Header.Get("Location"), "error=") {
			t.Fatalf("sign-in %d/%s failed: %s", id, login, r.Header.Get("Location"))
		}
	}
	signIn(1, "sam")    // user 1 is "sam"
	signIn(1, "samuel") // user 1 renames
	signIn(2, "sam")    // someone else takes "sam"
	signIn(1, "sam-x")  // and user 1 can still sign in under another new name
	var n int
	_ = e.pool.QueryRow(context.Background(), "SELECT count(*) FROM users").Scan(&n)
	if n != 2 {
		t.Fatalf("want 2 users, got %d", n)
	}
}
