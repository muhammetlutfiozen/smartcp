// Package secrets provides authenticated encryption for credentials that must
// be stored at rest (module API keys, server passwords, EPP codes).
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
)

// prefix marks values this package produced, so plaintext legacy values
// (for example rows imported from WHMCS before re-encryption) are detectable.
const prefix = "scp1:"

// ErrNotEncrypted reports that a value was not produced by this package.
var ErrNotEncrypted = errors.New("secrets: value is not encrypted")

// Cipher encrypts and decrypts short secrets with AES-256-GCM.
type Cipher struct {
	aead cipher.AEAD
}

// New derives an AES-256-GCM cipher from the application encryption key.
// The key is hashed to exactly 32 bytes, so any passphrase length works.
func New(key string) (*Cipher, error) {
	if strings.TrimSpace(key) == "" {
		return nil, errors.New("secrets: encryption key is empty")
	}
	sum := sha256.Sum256([]byte(key))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		return nil, fmt.Errorf("secrets: cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("secrets: gcm: %w", err)
	}
	return &Cipher{aead: aead}, nil
}

// Encrypt seals plaintext, returning a prefixed base64 string.
// Empty input yields empty output so optional fields stay empty.
func (c *Cipher) Encrypt(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("secrets: nonce: %w", err)
	}
	sealed := c.aead.Seal(nonce, nonce, []byte(plaintext), nil)
	return prefix + base64.RawURLEncoding.EncodeToString(sealed), nil
}

// Decrypt opens a value produced by Encrypt. Values without the Smart CP
// prefix are returned unchanged, which keeps freshly migrated rows readable.
func (c *Cipher) Decrypt(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	if !strings.HasPrefix(value, prefix) {
		return value, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(value, prefix))
	if err != nil {
		return "", fmt.Errorf("secrets: decode: %w", err)
	}
	ns := c.aead.NonceSize()
	if len(raw) < ns {
		return "", errors.New("secrets: ciphertext too short")
	}
	out, err := c.aead.Open(nil, raw[:ns], raw[ns:], nil)
	if err != nil {
		return "", fmt.Errorf("secrets: open: %w", err)
	}
	return string(out), nil
}

// MustDecrypt returns the plaintext, or an empty string when decryption fails.
// Use where a failed secret should degrade rather than abort the request.
func (c *Cipher) MustDecrypt(value string) string {
	out, err := c.Decrypt(value)
	if err != nil {
		return ""
	}
	return out
}

// EncryptMap seals every value of a settings map whose key looks sensitive.
func (c *Cipher) EncryptMap(in map[string]any, sensitive func(key string) bool) (map[string]any, error) {
	out := make(map[string]any, len(in))
	for k, v := range in {
		s, isStr := v.(string)
		if !isStr || !sensitive(k) {
			out[k] = v
			continue
		}
		enc, err := c.Encrypt(s)
		if err != nil {
			return nil, err
		}
		out[k] = enc
	}
	return out, nil
}

// DecryptMap opens every encrypted value in a settings map.
func (c *Cipher) DecryptMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		if s, ok := v.(string); ok && strings.HasPrefix(s, prefix) {
			out[k] = c.MustDecrypt(s)
			continue
		}
		out[k] = v
	}
	return out
}

// Mask renders a secret for display, keeping only the last four characters.
func Mask(s string) string {
	if s == "" {
		return ""
	}
	if len(s) <= 4 {
		return strings.Repeat("•", len(s))
	}
	return strings.Repeat("•", 8) + s[len(s)-4:]
}

// IsSensitiveKey reports whether a settings key should be encrypted at rest.
func IsSensitiveKey(key string) bool {
	k := strings.ToLower(key)
	for _, needle := range []string{"password", "secret", "token", "apikey", "api_key",
		"privatekey", "private_key", "accesshash", "access_hash", "hash", "credential", "pass"} {
		if strings.Contains(k, needle) {
			return true
		}
	}
	return false
}
