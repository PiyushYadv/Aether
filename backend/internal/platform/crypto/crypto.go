// Package crypto encrypts values that must be stored but never exposed in plaintext:
// GitHub tokens and environment variable values.
//
// Format: version(1 byte) || nonce(12 bytes) || AES-256-GCM ciphertext+tag.
//
// The version byte lets a future key be introduced without re-encrypting every row at once.
// The associated data (AAD) binds a ciphertext to the row it belongs to, so copying an
// encrypted value from one row to another in the database makes decryption fail.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
)

const keyVersion byte = 1

var ErrDecrypt = errors.New("crypto: unable to decrypt value")

type Cipher struct {
	aead cipher.AEAD
}

func New(key []byte) (*Cipher, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("crypto: key must be 32 bytes, got %d", len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Cipher{aead: aead}, nil
}

func (c *Cipher) Encrypt(plaintext, aad []byte) ([]byte, error) {
	ns := c.aead.NonceSize()
	out := make([]byte, 1+ns, 1+ns+len(plaintext)+c.aead.Overhead())
	out[0] = keyVersion
	if _, err := rand.Read(out[1 : 1+ns]); err != nil {
		return nil, err
	}
	return c.aead.Seal(out, out[1:1+ns], plaintext, aad), nil
}

func (c *Cipher) Decrypt(ciphertext, aad []byte) ([]byte, error) {
	ns := c.aead.NonceSize()
	if len(ciphertext) < 1+ns+c.aead.Overhead() || ciphertext[0] != keyVersion {
		return nil, ErrDecrypt
	}
	pt, err := c.aead.Open(nil, ciphertext[1:1+ns], ciphertext[1+ns:], aad)
	if err != nil {
		return nil, ErrDecrypt
	}
	return pt, nil
}

func (c *Cipher) EncryptString(s, aad string) ([]byte, error) {
	return c.Encrypt([]byte(s), []byte(aad))
}

func (c *Cipher) DecryptString(b []byte, aad string) (string, error) {
	pt, err := c.Decrypt(b, []byte(aad))
	return string(pt), err
}
