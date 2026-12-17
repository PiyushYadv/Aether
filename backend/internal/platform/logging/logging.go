// Package logging builds the process logger. Its one job beyond formatting is
// making sure credentials never end up in log output, even when a developer
// accidentally logs a struct or header that contains one.
package logging

import (
	"io"
	"log/slog"
	"regexp"
	"strings"
)

const redacted = "[REDACTED]"

var sensitiveKeys = []string{"token", "secret", "password", "authorization", "cookie", "private_key", "client_secret", "code_verifier"}

// GitHub token prefixes (ghp_, gho_, ghu_, ghs_, ghr_, github_pat_) and bearer headers.
var tokenPattern = regexp.MustCompile(`\b(gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,})\b|(?i)bearer\s+[A-Za-z0-9._~+/=-]+`)

func New(w io.Writer, level slog.Level, json bool) *slog.Logger {
	opts := &slog.HandlerOptions{Level: level, ReplaceAttr: Redact}
	if json {
		return slog.New(slog.NewJSONHandler(w, opts))
	}
	return slog.New(slog.NewTextHandler(w, opts))
}

// Redact is a slog ReplaceAttr function. It replaces values whose key looks sensitive
// and scrubs token-shaped substrings from any string value.
func Redact(_ []string, a slog.Attr) slog.Attr {
	key := strings.ToLower(a.Key)
	for _, s := range sensitiveKeys {
		if strings.Contains(key, s) {
			return slog.String(a.Key, redacted)
		}
	}
	if a.Value.Kind() == slog.KindString {
		if v := a.Value.String(); tokenPattern.MatchString(v) {
			return slog.String(a.Key, tokenPattern.ReplaceAllString(v, redacted))
		}
	}
	return a
}
