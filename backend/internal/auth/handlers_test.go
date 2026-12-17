package auth

import "testing"

func TestSafeNext(t *testing.T) {
	cases := map[string]string{
		"":                       "/dashboard",
		"/w/123":                 "/w/123",
		"/w/123?tab=env":         "/w/123?tab=env",
		"//evil.example":         "/dashboard",
		"/\\evil.example":        "/dashboard",
		"https://evil.example":   "/dashboard",
		"javascript:alert(1)":    "/dashboard",
		"/ok\r\nSet-Cookie: x=1": "/dashboard",
	}
	for in, want := range cases {
		if got := safeNext(in); got != want {
			t.Errorf("safeNext(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTokenHashing(t *testing.T) {
	a, b := NewToken(), NewToken()
	if a == b || len(a) < 40 {
		t.Fatalf("tokens must be long and unique: %q %q", a, b)
	}
	if string(HashToken(a)) == a || len(HashToken(a)) != 32 {
		t.Fatal("hash must be a 32-byte SHA-256 digest")
	}
}
