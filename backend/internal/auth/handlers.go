package auth

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"aether/internal/config"
	"aether/internal/database"
	"aether/internal/database/db"
	"aether/internal/github"
	"aether/internal/platform/crypto"
	"aether/internal/platform/httpx"
)

type Handler struct {
	cfg      config.Config
	store    *database.Store
	sessions *Sessions
	github   github.OAuth // nil when GitHub sign-in is not configured
	cipher   *crypto.Cipher
}

func NewHandler(cfg config.Config, store *database.Store, sessions *Sessions, gh github.OAuth, cipher *crypto.Cipher) *Handler {
	return &Handler{cfg: cfg, store: store, sessions: sessions, github: gh, cipher: cipher}
}

const (
	stateCookie = "aether_oauth"
	statePath   = "/api/v1/auth/github"
	stateTTL    = 10 * time.Minute
	stateAAD    = "oauth_state"
)

// oauthState travels in an encrypted, HttpOnly cookie between the login redirect and
// the callback. Encryption (AES-GCM) means the browser can neither read the PKCE
// verifier nor change the post-login redirect.
type oauthState struct {
	State    string `json:"s"`
	Verifier string `json:"v"`
	Next     string `json:"n"`
	Expires  int64  `json:"e"`
}

func (h *Handler) DevLoginEnabled() bool { return h.cfg.DevLogin && h.cfg.IsDevelopment() }

// Providers tells the sign-in page which buttons to show.
func (h *Handler) Providers(w http.ResponseWriter, r *http.Request) error {
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"github": h.github != nil, "dev_login": h.DevLoginEnabled()})
	return nil
}

// GitHubLogin starts the OAuth flow. Two protections are set up here:
//   - state: a random value sent to GitHub and also kept in a cookie on this browser.
//     The callback must carry the same value, which stops an attacker from finishing,
//     in the victim's browser, a login they started themselves (login CSRF).
//   - PKCE: GitHub gets only a hash of the verifier; the verifier itself is needed to
//     redeem the code, so a stolen authorization code is useless on its own.
func (h *Handler) GitHubLogin(w http.ResponseWriter, r *http.Request) error {
	if h.github == nil {
		return httpx.NotFound("GitHub sign-in is not configured on this server.")
	}
	state, verifier := NewToken(), NewToken()
	payload, _ := json.Marshal(oauthState{State: state, Verifier: verifier,
		Next: safeNext(r.URL.Query().Get("next")), Expires: time.Now().Add(stateTTL).Unix()})
	enc, err := h.cipher.Encrypt(payload, []byte(stateAAD))
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name: stateCookie, Value: base64.RawURLEncoding.EncodeToString(enc), Path: statePath, MaxAge: int(stateTTL.Seconds()),
		HttpOnly: true, Secure: h.cfg.CookieSecure(), SameSite: http.SameSiteLaxMode,
	})
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	http.Redirect(w, r, h.github.AuthorizeURL(state, challenge, h.cfg.OAuthCallbackURL()), http.StatusFound)
	return nil
}

// GitHubCallback finishes the OAuth flow. Errors redirect to the sign-in page with a
// short code rather than returning JSON, because a person's browser is on this URL.
func (h *Handler) GitHubCallback(w http.ResponseWriter, r *http.Request) error {
	fail := func(code string, err error) error {
		if err != nil {
			slog.WarnContext(r.Context(), "github sign-in failed", "reason", code, "err", err)
		}
		h.clearState(w)
		http.Redirect(w, r, h.cfg.Origin()+"/login?error="+url.QueryEscape(code), http.StatusFound)
		return nil
	}
	if h.github == nil {
		return httpx.NotFound("GitHub sign-in is not configured on this server.")
	}
	q := r.URL.Query()
	if e := q.Get("error"); e != "" {
		return fail("github_denied", nil)
	}
	state, code := q.Get("state"), q.Get("code")
	st, ok := h.readState(r)
	if !ok || state == "" || code == "" || subtle.ConstantTimeCompare([]byte(st.State), []byte(state)) != 1 {
		return fail("state_mismatch", nil)
	}
	if time.Now().Unix() > st.Expires {
		return fail("state_expired", nil)
	}
	// Clearing the cookie makes the state single-use: a replayed callback has no cookie.
	h.clearState(w)
	tok, err := h.github.Exchange(r.Context(), code, st.Verifier, h.cfg.OAuthCallbackURL())
	if err != nil {
		return fail("exchange_failed", err)
	}
	gu, err := h.github.GetUser(r.Context(), tok.AccessToken)
	if err != nil {
		return fail("profile_failed", err)
	}
	if err := h.signInGitHubUser(w, r, gu, tok); err != nil {
		return fail("server_error", err)
	}
	http.Redirect(w, r, h.cfg.Origin()+st.Next, http.StatusFound)
	return nil
}

func (h *Handler) readState(r *http.Request) (oauthState, bool) {
	var st oauthState
	c, err := r.Cookie(stateCookie)
	if err != nil {
		return st, false
	}
	enc, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil {
		return st, false
	}
	raw, err := h.cipher.Decrypt(enc, []byte(stateAAD))
	if err != nil {
		return st, false // tampered or from another server key
	}
	return st, json.Unmarshal(raw, &st) == nil
}

func (h *Handler) clearState(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: stateCookie, Path: statePath, MaxAge: -1, HttpOnly: true,
		Secure: h.cfg.CookieSecure(), SameSite: http.SameSiteLaxMode})
}

func (h *Handler) signInGitHubUser(w http.ResponseWriter, r *http.Request, gu github.User, tok github.Token) error {
	ctx := r.Context()
	return h.store.InTx(ctx, func(q *db.Queries) error {
		if err := q.MarkStaleLogin(ctx, db.MarkStaleLoginParams{Login: gu.Login, GithubID: gu.ID}); err != nil {
			return err
		}
		ghID := gu.ID
		u, err := q.UpsertGitHubUser(ctx, db.UpsertGitHubUserParams{
			GithubID: &ghID, Login: gu.Login, Name: gu.Name, Email: gu.Email, AvatarUrl: gu.AvatarURL,
		})
		if err != nil {
			return err
		}
		aad := "github_token:" + u.ID.String()
		access, err := h.cipher.EncryptString(tok.AccessToken, aad)
		if err != nil {
			return err
		}
		var refresh []byte
		if tok.RefreshToken != "" {
			if refresh, err = h.cipher.EncryptString(tok.RefreshToken, aad+":refresh"); err != nil {
				return err
			}
		}
		if err := q.UpsertGitHubToken(ctx, db.UpsertGitHubTokenParams{
			UserID: u.ID, AccessTokenEnc: access, RefreshTokenEnc: refresh,
			AccessExpiresAt: tok.AccessExpiresAt, RefreshExpiresAt: tok.RefreshExpiresAt,
		}); err != nil {
			return err
		}
		return h.sessions.Create(ctx, q, w, r, u.ID)
	})
}

var devLoginPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,38}$`)

// DevLogin signs in as a local account without GitHub. The route is only registered
// when AETHER_ENV=development and AUTH_DEV_LOGIN=true (config refuses it otherwise).
func (h *Handler) DevLogin(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Login string `json:"login"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	in.Login = strings.ToLower(strings.TrimSpace(in.Login))
	if !devLoginPattern.MatchString(in.Login) {
		return httpx.Validation(map[string]string{"login": "use 1-39 lowercase letters, digits or hyphens"})
	}
	ctx := r.Context()
	return h.store.InTx(ctx, func(q *db.Queries) error {
		u, err := q.UpsertDevUser(ctx, db.UpsertDevUserParams{Login: DevLoginPrefix + in.Login, Name: in.Login})
		if err != nil {
			return err
		}
		if err := h.sessions.Create(ctx, q, w, r, u.ID); err != nil {
			return err
		}
		httpx.WriteJSON(w, http.StatusOK, toMe(User{ID: u.ID, Login: u.Login, Name: u.Name, Email: u.Email, AvatarURL: u.AvatarUrl}))
		return nil
	})
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) error {
	if err := h.sessions.Destroy(r.Context(), w, r); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

type meResponse struct {
	ID           uuid.UUID `json:"id"`
	Login        string    `json:"login"`
	Name         string    `json:"name"`
	Email        *string   `json:"email"`
	AvatarURL    string    `json:"avatar_url"`
	IsDevAccount bool      `json:"is_dev_account"`
}

func toMe(u User) meResponse {
	return meResponse{ID: u.ID, Login: u.Login, Name: u.Name, Email: u.Email, AvatarURL: u.AvatarURL, IsDevAccount: u.IsDevAccount()}
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) error {
	httpx.WriteJSON(w, http.StatusOK, toMe(MustUser(r.Context())))
	return nil
}

// safeNext only allows same-site relative paths, so the post-login redirect cannot be
// turned into an open redirect (e.g. next=//evil.example or next=https://evil.example).
func safeNext(next string) string {
	if next == "" || len(next) > 512 || !strings.HasPrefix(next, "/") ||
		strings.HasPrefix(next, "//") || strings.HasPrefix(next, "/\\") || strings.ContainsAny(next, "\r\n") {
		return "/dashboard"
	}
	return next
}
