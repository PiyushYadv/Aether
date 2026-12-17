package workspaces

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
)

const maxSlugLen = 40

// Slugify turns a display name into a DNS-label-safe slug (lowercase letters, digits,
// single hyphens, at most 40 characters). Slugs end up in Kubernetes namespace names.
func Slugify(s, fallback string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
		} else if b.Len() > 0 && !dash {
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > maxSlugLen {
		out = strings.TrimRight(out[:maxSlugLen], "-")
	}
	if out == "" {
		return fallback
	}
	return out
}

// WithSuffix appends a short random suffix, used when a slug is already taken.
func WithSuffix(slug string) string {
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	base := slug
	if len(base) > maxSlugLen-7 {
		base = strings.TrimRight(base[:maxSlugLen-7], "-")
	}
	return base + "-" + hex.EncodeToString(b)
}
