package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"time"

	"github.com/google/uuid"

	"aether/internal/database"
	"aether/internal/database/db"
	"aether/internal/platform/httpx"
)

const SessionCookie = "aether_session"

// Sessions issues and validates opaque session tokens. The browser holds the token in
// an HttpOnly cookie; the database holds only its SHA-256 hash.
type Sessions struct {
	store  *database.Store
	ttl    time.Duration
	secure bool
}

func NewSessions(store *database.Store, ttl time.Duration, secureCookie bool) *Sessions {
	return &Sessions{store: store, ttl: ttl, secure: secureCookie}
}

func NewToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand failing means the OS entropy source is broken
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func HashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// Create stores a new session using q (so it can join the sign-in transaction) and sets the cookie.
func (s *Sessions) Create(ctx context.Context, q *db.Queries, w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	token := NewToken()
	expires := time.Now().Add(s.ttl)
	ua := r.UserAgent()
	if len(ua) > 512 {
		ua = ua[:512]
	}
	if _, err := q.CreateSession(ctx, db.CreateSessionParams{
		TokenHash: HashToken(token), UserID: userID, Ip: httpx.ClientIP(ctx), UserAgent: ua, ExpiresAt: expires,
	}); err != nil {
		return err
	}
	s.setCookie(w, token, expires)
	return nil
}

// Authenticate resolves a cookie token to a user, extending the session (sliding expiry).
func (s *Sessions) Authenticate(ctx context.Context, token string) (User, bool, error) {
	row, err := s.store.Q.GetSessionUser(ctx, HashToken(token))
	if database.IsNotFound(err) {
		return User{}, false, nil
	}
	if err != nil {
		return User{}, false, err
	}
	if err := s.store.Q.TouchSession(ctx, db.TouchSessionParams{ID: row.SessionID, ExpiresAt: time.Now().Add(s.ttl)}); err != nil {
		return User{}, false, err
	}
	return User{ID: row.ID, Login: row.Login, Name: row.Name, Email: row.Email, AvatarURL: row.AvatarUrl, SessionID: row.SessionID}, true, nil
}

func (s *Sessions) Destroy(ctx context.Context, w http.ResponseWriter, r *http.Request) error {
	if c, err := r.Cookie(SessionCookie); err == nil && c.Value != "" {
		if err := s.store.Q.DeleteSessionByHash(ctx, HashToken(c.Value)); err != nil {
			return err
		}
	}
	http.SetCookie(w, &http.Cookie{Name: SessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteLaxMode})
	return nil
}

func (s *Sessions) setCookie(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookie,
		Value:    token,
		Path:     "/",
		Expires:  expires,
		MaxAge:   int(time.Until(expires).Seconds()),
		HttpOnly: true,                 // not readable by JavaScript, so XSS cannot steal it
		Secure:   s.secure,             // HTTPS only outside local development
		SameSite: http.SameSiteLaxMode, // not sent on cross-site POST/PUT/DELETE
	})
}

// RequireUser rejects requests without a valid session with 401 and attaches the user otherwise.
func (s *Sessions) RequireUser(next http.Handler) http.Handler {
	return httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		c, err := r.Cookie(SessionCookie)
		if err != nil || c.Value == "" {
			return httpx.Unauthorized("Sign in to continue.")
		}
		u, ok, err := s.Authenticate(r.Context(), c.Value)
		if err != nil {
			return err
		}
		if !ok {
			return httpx.Unauthorized("Your session has expired. Sign in again.")
		}
		next.ServeHTTP(w, r.WithContext(WithUser(r.Context(), u)))
		return nil
	})
}
