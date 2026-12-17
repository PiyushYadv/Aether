package auth

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"aether/internal/database"
	"aether/internal/database/db"
	"aether/internal/github"
	"aether/internal/platform/crypto"
)

// ErrNoGitHubToken means the user has no usable GitHub token: they signed in with the
// development login, or their token was revoked. The fix is signing in with GitHub.
var ErrNoGitHubToken = errors.New("no usable GitHub token; sign in with GitHub")

// Tokens hands out a user's GitHub token for calls Aether makes on their behalf
// (reading workflow runs, and from S3 committing to the GitOps repo). Tokens are
// decrypted only for the duration of the call and never leave the server.
type Tokens struct {
	store  *database.Store
	cipher *crypto.Cipher
	gh     github.OAuth
}

func NewTokens(store *database.Store, cipher *crypto.Cipher, gh github.OAuth) *Tokens {
	return &Tokens{store: store, cipher: cipher, gh: gh}
}

func tokenAAD(userID uuid.UUID) string { return "github_token:" + userID.String() }

// Get returns a valid access token, refreshing it first if it expires within a minute.
func (t *Tokens) Get(ctx context.Context, userID uuid.UUID) (string, error) {
	if t.gh == nil {
		return "", ErrNoGitHubToken
	}
	var token string
	err := t.store.InTx(ctx, func(q *db.Queries) error {
		row, err := q.GetGitHubTokenForUpdate(ctx, userID)
		if database.IsNotFound(err) {
			return ErrNoGitHubToken
		}
		if err != nil {
			return err
		}
		aad := tokenAAD(userID)
		if row.AccessExpiresAt == nil || time.Until(*row.AccessExpiresAt) > time.Minute {
			token, err = t.cipher.DecryptString(row.AccessTokenEnc, aad)
			return err
		}
		if row.RefreshTokenEnc == nil || (row.RefreshExpiresAt != nil && time.Now().After(*row.RefreshExpiresAt)) {
			return ErrNoGitHubToken
		}
		refresh, err := t.cipher.DecryptString(row.RefreshTokenEnc, aad+":refresh")
		if err != nil {
			return err
		}
		fresh, err := t.gh.Refresh(ctx, refresh)
		if errors.Is(err, github.ErrBadCode) {
			// Revoked or already used: forget it so the UI asks for a new sign-in.
			if derr := q.DeleteGitHubToken(ctx, userID); derr != nil {
				return derr
			}
			token = ""
			return nil
		}
		if err != nil {
			return err
		}
		return storeToken(ctx, q, t.cipher, userID, fresh, func(s string) { token = s })
	})
	if err == nil && token == "" {
		return "", ErrNoGitHubToken
	}
	return token, err
}

func storeToken(ctx context.Context, q *db.Queries, c *crypto.Cipher, userID uuid.UUID, tok github.Token, got func(string)) error {
	aad := tokenAAD(userID)
	access, err := c.EncryptString(tok.AccessToken, aad)
	if err != nil {
		return err
	}
	var refresh []byte
	if tok.RefreshToken != "" {
		if refresh, err = c.EncryptString(tok.RefreshToken, aad+":refresh"); err != nil {
			return err
		}
	}
	if err := q.UpsertGitHubToken(ctx, db.UpsertGitHubTokenParams{
		UserID: userID, AccessTokenEnc: access, RefreshTokenEnc: refresh,
		AccessExpiresAt: tok.AccessExpiresAt, RefreshExpiresAt: tok.RefreshExpiresAt,
	}); err != nil {
		return err
	}
	if got != nil {
		got(tok.AccessToken)
	}
	return nil
}
