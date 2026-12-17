// Package auth handles sign-in (GitHub OAuth, plus a development-only login),
// server-side sessions, and the middleware that attaches the signed-in user to a request.
package auth

import (
	"context"
	"strings"

	"github.com/google/uuid"
)

type User struct {
	ID        uuid.UUID
	Login     string
	Name      string
	Email     *string
	AvatarURL string
	SessionID uuid.UUID
}

// DevLoginPrefix marks accounts created by the development login. GitHub logins can
// only contain letters, digits and hyphens, so a real account can never collide.
const DevLoginPrefix = "dev:"

func (u User) IsDevAccount() bool { return strings.HasPrefix(u.Login, DevLoginPrefix) }

type ctxKey struct{}

func WithUser(ctx context.Context, u User) context.Context {
	return context.WithValue(ctx, ctxKey{}, u)
}

func UserFrom(ctx context.Context) (User, bool) {
	u, ok := ctx.Value(ctxKey{}).(User)
	return u, ok
}

// MustUser is for handlers mounted behind RequireUser, where a missing user is a wiring bug.
func MustUser(ctx context.Context) User {
	u, ok := UserFrom(ctx)
	if !ok {
		panic("auth: handler reached without an authenticated user")
	}
	return u
}
