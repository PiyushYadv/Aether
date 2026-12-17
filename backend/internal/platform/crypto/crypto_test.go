package crypto

import (
	"bytes"
	"crypto/rand"
	"testing"
)

func newCipher(t *testing.T) *Cipher {
	t.Helper()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	c, err := New(key)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestRoundTrip(t *testing.T) {
	c := newCipher(t)
	ct, err := c.EncryptString("ghu_secret", "github_token:u1")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(ct, []byte("ghu_secret")) {
		t.Fatal("ciphertext contains plaintext")
	}
	pt, err := c.DecryptString(ct, "github_token:u1")
	if err != nil || pt != "ghu_secret" {
		t.Fatalf("got %q, %v", pt, err)
	}
}

func TestNonceIsRandom(t *testing.T) {
	c := newCipher(t)
	a, _ := c.EncryptString("same", "aad")
	b, _ := c.EncryptString("same", "aad")
	if bytes.Equal(a, b) {
		t.Fatal("two encryptions of the same value must differ")
	}
}

func TestWrongAADFails(t *testing.T) {
	c := newCipher(t)
	ct, _ := c.EncryptString("value", "env:1:API_KEY")
	if _, err := c.DecryptString(ct, "env:2:API_KEY"); err != ErrDecrypt {
		t.Fatalf("expected ErrDecrypt when the value is moved to another row, got %v", err)
	}
}

func TestTamperingFails(t *testing.T) {
	c := newCipher(t)
	ct, _ := c.EncryptString("value", "aad")
	ct[len(ct)-1] ^= 0xFF
	if _, err := c.DecryptString(ct, "aad"); err != ErrDecrypt {
		t.Fatalf("expected ErrDecrypt for tampered ciphertext, got %v", err)
	}
}

func TestWrongKeyFails(t *testing.T) {
	ct, _ := newCipher(t).EncryptString("value", "aad")
	if _, err := newCipher(t).DecryptString(ct, "aad"); err != ErrDecrypt {
		t.Fatalf("expected ErrDecrypt with a different key, got %v", err)
	}
}

func TestRejectsShortKey(t *testing.T) {
	if _, err := New(make([]byte, 16)); err == nil {
		t.Fatal("expected error for 16-byte key")
	}
}
