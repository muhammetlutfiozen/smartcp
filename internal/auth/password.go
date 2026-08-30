// Package auth implements authentication: password hashing, JWT issuing,
// two factor verification and the login/lockout policy.
package auth

import (
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// ErrInvalidCredentials is returned when an identity or password does not match.
var ErrInvalidCredentials = errors.New("kullanıcı adı veya şifre hatalı")

// HashPassword produces a bcrypt hash at the configured cost.
func HashPassword(plain string, cost int) (string, error) {
	if len(plain) < 8 {
		return "", errors.New("şifre en az 8 karakter olmalıdır")
	}
	if cost < bcrypt.MinCost {
		cost = bcrypt.DefaultCost
	}
	b, err := bcrypt.GenerateFromPassword([]byte(plain), cost)
	if err != nil {
		return "", fmt.Errorf("auth: hash: %w", err)
	}
	return string(b), nil
}

// VerifyPassword compares a plaintext password against a stored hash.
// It transparently accepts hashes imported from WHMCS: PHP's `$2y$` bcrypt
// variant and the pre-5.x salted MD5 format.
func VerifyPassword(hash, plain string) bool {
	if hash == "" || plain == "" {
		return false
	}
	switch {
	case strings.HasPrefix(hash, "$2y$"), strings.HasPrefix(hash, "$2b$"), strings.HasPrefix(hash, "$2a$"):
		// x/crypto/bcrypt only understands the 2a prefix; the algorithm is identical.
		normalised := "$2a$" + hash[4:]
		return bcrypt.CompareHashAndPassword([]byte(normalised), []byte(plain)) == nil
	case len(hash) == 32:
		// Legacy WHMCS md5(password).
		sum := md5.Sum([]byte(plain))
		return subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(hash)) == 1
	case strings.Count(hash, ":") == 1:
		// Legacy WHMCS md5(salt + password):salt.
		parts := strings.SplitN(hash, ":", 2)
		sum := md5.Sum([]byte(parts[1] + plain))
		return subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(parts[0])) == 1
	default:
		return false
	}
}

// NeedsRehash reports whether a stored hash uses a legacy format or a weaker
// cost than the current policy, so it can be upgraded on the next login.
func NeedsRehash(hash string, cost int) bool {
	if !strings.HasPrefix(hash, "$2") {
		return true
	}
	current, err := bcrypt.Cost([]byte("$2a$" + hash[4:]))
	if err != nil {
		return true
	}
	return current < cost
}

const tokenAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"

// RandomToken returns a cryptographically random, URL safe token.
func RandomToken(n int) string {
	b := make([]byte, n)
	max := big.NewInt(int64(len(tokenAlphabet)))
	for i := range b {
		idx, err := rand.Int(rand.Reader, max)
		if err != nil {
			// crypto/rand failing is unrecoverable; a panic beats a weak token.
			panic("auth: secure random unavailable: " + err.Error())
		}
		b[i] = tokenAlphabet[idx.Int64()]
	}
	return string(b)
}

// GeneratePassword builds a random password that satisfies common panel policies.
func GeneratePassword(n int) string {
	if n < 12 {
		n = 12
	}
	const (
		lower   = "abcdefghijkmnopqrstuvwxyz"
		upper   = "ABCDEFGHJKLMNPQRSTUVWXYZ"
		digits  = "23456789"
		symbols = "!@#$%^&*-_=+"
	)
	all := lower + upper + digits + symbols
	out := make([]byte, 0, n)
	// Guarantee one character from each class before filling the remainder.
	for _, class := range []string{lower, upper, digits, symbols} {
		out = append(out, pick(class))
	}
	for len(out) < n {
		out = append(out, pick(all))
	}
	shuffle(out)
	return string(out)
}

func pick(set string) byte {
	idx, err := rand.Int(rand.Reader, big.NewInt(int64(len(set))))
	if err != nil {
		panic("auth: secure random unavailable: " + err.Error())
	}
	return set[idx.Int64()]
}

func shuffle(b []byte) {
	for i := len(b) - 1; i > 0; i-- {
		j, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			panic("auth: secure random unavailable: " + err.Error())
		}
		b[i], b[j.Int64()] = b[j.Int64()], b[i]
	}
}

// HashToken produces the storable digest of an opaque token.
// Refresh tokens and API secrets are only ever persisted in this form.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// SecureCompare compares two strings without leaking timing information.
func SecureCompare(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
