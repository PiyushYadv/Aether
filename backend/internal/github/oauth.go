// Package github talks to GitHub. In Phase 1 that is the user-authorization (OAuth)
// half of the GitHub App: exchanging a code for a user-to-server token and reading
// the signed-in user's profile. Installation tokens, repositories and webhooks are
// added in Phase 2.
package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// OAuth is the interface the auth module depends on, so tests can substitute a fake
// GitHub without network access.
type OAuth interface {
	AuthorizeURL(state, codeChallenge, redirectURI string) string
	Exchange(ctx context.Context, code, codeVerifier, redirectURI string) (Token, error)
	GetUser(ctx context.Context, accessToken string) (User, error)
}

type Token struct {
	AccessToken      string
	RefreshToken     string
	AccessExpiresAt  *time.Time // nil when the App has token expiry disabled
	RefreshExpiresAt *time.Time
}

type User struct {
	ID        int64   `json:"id"`
	Login     string  `json:"login"`
	Name      string  `json:"name"`
	Email     *string `json:"email"`
	AvatarURL string  `json:"avatar_url"`
}

type OAuthClient struct {
	ClientID     string
	ClientSecret string
	WebBaseURL   string
	APIBaseURL   string
	HTTP         *http.Client
}

func NewOAuthClient(clientID, clientSecret, webBaseURL, apiBaseURL string) *OAuthClient {
	return &OAuthClient{
		ClientID: clientID, ClientSecret: clientSecret,
		WebBaseURL: webBaseURL, APIBaseURL: apiBaseURL,
		HTTP: &http.Client{Timeout: 15 * time.Second},
	}
}

func (c *OAuthClient) AuthorizeURL(state, codeChallenge, redirectURI string) string {
	q := url.Values{
		"client_id":             {c.ClientID},
		"redirect_uri":          {redirectURI},
		"state":                 {state},
		"code_challenge":        {codeChallenge},
		"code_challenge_method": {"S256"},
		"allow_signup":          {"true"},
	}
	return c.WebBaseURL + "/login/oauth/authorize?" + q.Encode()
}

var ErrBadCode = errors.New("github: authorization code rejected")

func (c *OAuthClient) Exchange(ctx context.Context, code, codeVerifier, redirectURI string) (Token, error) {
	form := url.Values{
		"client_id":     {c.ClientID},
		"client_secret": {c.ClientSecret},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"code_verifier": {codeVerifier},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.WebBaseURL+"/login/oauth/access_token", strings.NewReader(form.Encode()))
	if err != nil {
		return Token{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return Token{}, fmt.Errorf("github token exchange: %w", err)
	}
	defer resp.Body.Close()
	var body struct {
		AccessToken           string `json:"access_token"`
		RefreshToken          string `json:"refresh_token"`
		ExpiresIn             int64  `json:"expires_in"`
		RefreshTokenExpiresIn int64  `json:"refresh_token_expires_in"`
		Error                 string `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&body); err != nil {
		return Token{}, fmt.Errorf("github token exchange: decode: %w", err)
	}
	// GitHub reports a bad or expired code as HTTP 200 with an "error" field.
	if body.Error != "" || body.AccessToken == "" {
		return Token{}, fmt.Errorf("%w (%s)", ErrBadCode, body.Error)
	}
	now := time.Now()
	t := Token{AccessToken: body.AccessToken, RefreshToken: body.RefreshToken}
	if body.ExpiresIn > 0 {
		e := now.Add(time.Duration(body.ExpiresIn) * time.Second)
		t.AccessExpiresAt = &e
	}
	if body.RefreshTokenExpiresIn > 0 {
		e := now.Add(time.Duration(body.RefreshTokenExpiresIn) * time.Second)
		t.RefreshExpiresAt = &e
	}
	return t, nil
}

func (c *OAuthClient) GetUser(ctx context.Context, accessToken string) (User, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.APIBaseURL+"/user", nil)
	if err != nil {
		return User{}, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return User{}, fmt.Errorf("github get user: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return User{}, fmt.Errorf("github get user: status %d", resp.StatusCode)
	}
	var u User
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&u); err != nil {
		return User{}, fmt.Errorf("github get user: decode: %w", err)
	}
	if u.ID == 0 || u.Login == "" {
		return User{}, errors.New("github get user: incomplete profile")
	}
	return u, nil
}
