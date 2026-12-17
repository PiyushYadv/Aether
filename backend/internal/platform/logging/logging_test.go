package logging

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestRedactsSensitiveKeysAndTokens(t *testing.T) {
	var buf bytes.Buffer
	log := New(&buf, slog.LevelInfo, true)
	log.Info("calling github",
		"access_token", "anything",
		"client_secret", "s3cr3t",
		slog.Group("req", slog.String("Authorization", "Bearer abc.def")),
		"detail", "upstream said: bad credentials for ghu_abcdefghijklmnopqrstuvwxyz0123",
		"note", "Bearer eyJhbGciOi.payload.sig",
		"repo", "octo/hello",
	)
	out := buf.String()
	for _, leaked := range []string{"anything", "s3cr3t", "abc.def", "ghu_abcdefghijklmnopqrstuvwxyz0123", "eyJhbGciOi"} {
		if strings.Contains(out, leaked) {
			t.Errorf("log output leaked %q: %s", leaked, out)
		}
	}
	if !strings.Contains(out, "octo/hello") {
		t.Errorf("non-sensitive value was removed: %s", out)
	}
}
