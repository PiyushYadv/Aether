package auth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"aether/internal/audit"
	"aether/internal/config"
	"aether/internal/database"
	"aether/internal/database/db"
	"aether/internal/github"
	"aether/internal/platform/crypto"
	"aether/internal/platform/httpx"
)

// Provisioner creates the personal workspace for a new user. It is an interface so the
// auth module does not import the workspaces module (which already imports auth).
type Provisioner interface {
	CreatePersonalWorkspace(ctx context.Context, q *db.Queries, userID uuid.UUID, login string) error
}

type Handler struct {
	cfg         config.Config
	store       *database.Store
	rdb         *redis.Client
	sessions    *Sessions
	github      github.OAuth // nil when no GitHub App is configured
	cipher      *crypto.Cipher
	provisioner Provisioner
}

func NewHandler(cfg config.Config, store *database.Store, rdb *redis.Client, sessions *Sessions,
	gh github.OAuth, cipher *crypto.Cipher, prov Provisioner) *Handler {
	return &Handler{cfg: cfg, store: store, rdb: rdb, sessions: sessions, github: gh, cipher: cipher, provisioner: prov}
}

const (
	stateCookie = "aether_oauth_state"
	stateTTL    = 10 * time.Minute
)

type oauthState struct {
	Verifier string `json:"v"`
	Next     string `json:"n"`
}

func (h *Handler) DevLoginEnabled() bool { return h.cfg.DevLogin && h.cfg.IsDevelopment() }

// Providers tells the sign-in page which buttons to show.
func (h *Handler) Providers(w http.ResponseWriter, r *http.Request) error {
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"github": h.github != nil, "dev_login": h.DevLoginEnabled()})
	return nil
}

// GitHubLogin starts the OAuth flow. Two protections are set up here:
//   - state: random, stored server-side in Redis AND in a cookie on this browser. The
//     callback must present both, which stops an attacker from completing a login
//     they started in the victim's browser (login CSRF).
//   - PKCE: the code_verifier never leaves the server, so a stolen authorization code
//     cannot be redeemed by anyone else.
func (h *Handler) GitHubLogin(w http.ResponseWriter, r *http.Request) error {
	if h.github == nil {
		return httpx.NotFound("GitHub sign-in is not configured on this server.")
	}
	state, verifier := NewToken(), NewToken()
	payload, _ := json.Marshal(oauthState{Verifier: verifier, Next: safeNext(r.URL.Query().Get("next"))})
	if err := h.rdb.Set(r.Context(), "oauth:state:"+state, payload, stateTTL).Err(); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name: stateCookie, Value: state, Path: "/api/v1/auth/github", MaxAge: int(stateTTL.Seconds()),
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
		http.SetCookie(w, &http.Cookie{Name: stateCookie, Path: "/api/v1/auth/github", MaxAge: -1})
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
	c, err := r.Cookie(stateCookie)
	if state == "" || code == "" || err != nil || subtle.ConstantTimeCompare([]byte(c.Value), []byte(state)) != 1 {
		return fail("state_mismatch", nil)
	}
	// GETDEL makes the state single-use even if the callback is replayed.
	raw, err := h.rdb.GetDel(r.Context(), "oauth:state:"+state).Bytes()
	if errors.Is(err, redis.Nil) {
		return fail("state_expired", nil)
	} else if err != nil {
		return fail("server_error", err)
	}
	var st oauthState
	if err := json.Unmarshal(raw, &st); err != nil {
		return fail("server_error", err)
	}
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
	http.SetCookie(w, &http.Cookie{Name: stateCookie, Path: "/api/v1/auth/github", MaxAge: -1})
	http.Redirect(w, r, h.cfg.Origin()+st.Next, http.StatusFound)
	return nil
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
		if u.Inserted {
			if err := h.provisioner.CreatePersonalWorkspace(ctx, q, u.ID, u.Login); err != nil {
				return err
			}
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
		if err := h.sessions.Create(ctx, q, w, r, u.ID); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{ActorID: &u.ID, Action: audit.UserSignedIn, TargetType: "user", TargetID: u.ID.String(),
			Metadata: map[string]any{"method": "github", "new_user": u.Inserted}})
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
		if u.Inserted {
			if err := h.provisioner.CreatePersonalWorkspace(ctx, q, u.ID, in.Login); err != nil {
				return err
			}
		}
		if err := h.sessions.Create(ctx, q, w, r, u.ID); err != nil {
			return err
		}
		if err := audit.Record(ctx, q, audit.Event{ActorID: &u.ID, Action: audit.UserSignedIn, TargetType: "user", TargetID: u.ID.String(),
			Metadata: map[string]any{"method": "dev_login", "new_user": u.Inserted}}); err != nil {
			return err
		}
		httpx.WriteJSON(w, http.StatusOK, toMe(User{ID: u.ID, Login: u.Login, Name: u.Name, Email: u.Email, AvatarURL: u.AvatarUrl}))
		return nil
	})
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) error {
	u := MustUser(r.Context())
	if err := h.sessions.Destroy(r.Context(), w, r); err != nil {
		return err
	}
	if err := audit.Record(r.Context(), h.store.Q, audit.Event{ActorID: &u.ID, Action: audit.UserSignedOut, TargetType: "user", TargetID: u.ID.String()}); err != nil {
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
