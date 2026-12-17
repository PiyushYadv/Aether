// Package config loads process configuration from environment variables.
// Every value has one place it is read, and invalid combinations fail at startup
// rather than at the first request that needs them.
package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type GitHub struct {
	ClientID     string
	ClientSecret string
	// WebBaseURL and APIBaseURL are overridable for GitHub Enterprise Server and for tests.
	WebBaseURL string
	APIBaseURL string
}

type Config struct {
	Env               string
	HTTPAddr          string
	LogLevel          slog.Level
	AppOrigin         *url.URL
	DatabaseURL       string
	EncryptionKey     []byte
	GitHub            GitHub
	DevLogin          bool
	SessionTTL        time.Duration
	TrustProxyHeaders bool
	MigrateOnStart    bool
	// SyncInterval is how often Aether polls GitHub Actions for new runs.
	SyncInterval time.Duration
	// GitOpsRepo (owner/name) is where Aether commits image tags. Empty: no deploys.
	GitOpsRepo   string
	GitOpsBranch string
	// Read-only access to the cluster, for watching rollouts. Empty URL: not configured.
	K8sAPIURL    string
	K8sTokenFile string
	K8sCAFile    string
	// Prometheus' Service as namespace/name:port, reached through the Kubernetes API proxy.
	PrometheusService string
	RolloutTimeout    time.Duration
}

func (c Config) IsDevelopment() bool { return c.Env == "development" }

// CookieSecure is true whenever the dashboard is served over HTTPS.
func (c Config) CookieSecure() bool { return c.AppOrigin.Scheme == "https" }

func (c Config) GitHubConfigured() bool {
	return c.GitHub.ClientID != "" && c.GitHub.ClientSecret != ""
}

// OAuthCallbackURL is the redirect URI registered on the GitHub App. It points at the
// dashboard origin because the dashboard proxies /api/* to this server.
func (c Config) OAuthCallbackURL() string {
	return strings.TrimRight(c.AppOrigin.String(), "/") + "/api/v1/auth/github/callback"
}

// Origin returns scheme://host[:port] of the dashboard, the value browsers send in the Origin header.
func (c Config) Origin() string { return c.AppOrigin.Scheme + "://" + c.AppOrigin.Host }

var repoPattern = regexp.MustCompile(`^[A-Za-z0-9-]{1,39}/[A-Za-z0-9._-]{1,100}$`)

func Load() (Config, error) {
	var errs []error
	c := Config{
		Env:               get("AETHER_ENV", "development"),
		HTTPAddr:          get("HTTP_ADDR", ":8080"),
		DatabaseURL:       os.Getenv("DATABASE_URL"),
		DevLogin:          getBool("AUTH_DEV_LOGIN", false),
		SessionTTL:        7 * 24 * time.Hour,
		MigrateOnStart:    getBool("MIGRATE_ON_START", false),
		TrustProxyHeaders: getBool("TRUST_PROXY_HEADERS", true),
		GitHub: GitHub{
			ClientID:     os.Getenv("GITHUB_CLIENT_ID"),
			ClientSecret: os.Getenv("GITHUB_CLIENT_SECRET"),
			WebBaseURL:   strings.TrimRight(get("GITHUB_WEB_URL", "https://github.com"), "/"),
			APIBaseURL:   strings.TrimRight(get("GITHUB_API_URL", "https://api.github.com"), "/"),
		},
	}

	if d, err := time.ParseDuration(get("SYNC_INTERVAL", "20s")); err != nil || d < 5*time.Second {
		errs = append(errs, errors.New("SYNC_INTERVAL must be a duration of at least 5s, e.g. 20s"))
	} else {
		c.SyncInterval = d
	}
	c.GitOpsRepo = os.Getenv("GITOPS_REPO")
	c.GitOpsBranch = get("GITOPS_BRANCH", "main")
	if c.GitOpsRepo != "" && !repoPattern.MatchString(c.GitOpsRepo) {
		errs = append(errs, errors.New("GITOPS_REPO must look like owner/name"))
	}
	c.K8sAPIURL = os.Getenv("K8S_API_URL")
	c.K8sTokenFile = get("K8S_TOKEN_FILE", "../.aether/k8s/token")
	c.K8sCAFile = get("K8S_CA_FILE", "../.aether/k8s/ca.crt")
	c.PrometheusService = get("PROMETHEUS_SERVICE", "monitoring/kps-prometheus:http-web")
	if u, err := url.Parse(c.K8sAPIURL); c.K8sAPIURL != "" && (err != nil || u.Scheme != "https" || u.Host == "") {
		errs = append(errs, errors.New("K8S_API_URL must be an https URL, e.g. https://127.0.0.1:6443"))
	}
	if d, err := time.ParseDuration(get("ROLLOUT_TIMEOUT", "10m")); err != nil || d < time.Minute {
		errs = append(errs, errors.New("ROLLOUT_TIMEOUT must be a duration of at least 1m, e.g. 10m"))
	} else {
		c.RolloutTimeout = d
	}
	if c.Env != "development" && c.Env != "production" {
		errs = append(errs, fmt.Errorf("AETHER_ENV must be development or production, got %q", c.Env))
	}
	if err := c.LogLevel.UnmarshalText([]byte(get("LOG_LEVEL", "info"))); err != nil {
		errs = append(errs, fmt.Errorf("LOG_LEVEL: %w", err))
	}
	origin, err := url.Parse(get("APP_ORIGIN", "http://localhost:3000"))
	if err != nil || (origin.Scheme != "http" && origin.Scheme != "https") || origin.Host == "" {
		errs = append(errs, errors.New("APP_ORIGIN must be an absolute http(s) URL"))
	}
	c.AppOrigin = origin
	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	key, err := base64.StdEncoding.DecodeString(os.Getenv("AETHER_ENCRYPTION_KEY"))
	if err != nil || len(key) != 32 {
		errs = append(errs, errors.New("AETHER_ENCRYPTION_KEY must be 32 bytes, base64 encoded (openssl rand -base64 32)"))
	}
	c.EncryptionKey = key
	// The dev login skips GitHub entirely. It must never be reachable in production.
	if c.DevLogin && c.Env != "development" {
		errs = append(errs, errors.New("AUTH_DEV_LOGIN=true is only allowed when AETHER_ENV=development"))
	}
	if c.Env == "production" && (origin == nil || origin.Scheme != "https") {
		errs = append(errs, errors.New("APP_ORIGIN must use https in production"))
	}
	return c, errors.Join(errs...)
}

func get(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

func getBool(key string, def bool) bool {
	v, err := strconv.ParseBool(get(key, strconv.FormatBool(def)))
	if err != nil {
		return def
	}
	return v
}
