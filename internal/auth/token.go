package auth

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/smartcp/smartcp/internal/config"
)

// Scope identifies which area a token grants access to.
type Scope string

// Token scopes.
const (
	ScopeClient Scope = "client"
	ScopeAdmin  Scope = "admin"
	ScopeAPI    Scope = "api"
)

// Errors returned by token verification.
var (
	ErrTokenInvalid = errors.New("geçersiz oturum belirteci")
	ErrTokenExpired = errors.New("oturum süresi doldu")
	ErrWrongScope   = errors.New("bu belirteç bu alan için geçerli değil")
)

// Claims is the Smart CP JWT payload.
type Claims struct {
	jwt.RegisteredClaims
	Scope       Scope    `json:"scope"`
	Email       string   `json:"email,omitempty"`
	Name        string   `json:"name,omitempty"`
	ClientID    uint     `json:"client_id,omitempty"`  // active client account
	ContactID   uint     `json:"contact_id,omitempty"` // set for sub-account logins
	RoleID      uint     `json:"role_id,omitempty"`
	Permissions []string `json:"perms,omitempty"`
	TwoFactorOK bool     `json:"2fa_ok,omitempty"`
}

// SubjectID returns the numeric subject of the token.
func (c Claims) SubjectID() uint {
	id, err := strconv.ParseUint(c.Subject, 10, 64)
	if err != nil {
		return 0
	}
	return uint(id)
}

// Can reports whether the token carries a permission.
func (c Claims) Can(perm string) bool {
	for _, p := range c.Permissions {
		if p == perm || p == "*" {
			return true
		}
	}
	return false
}

// TokenIssuer signs and verifies Smart CP access tokens.
type TokenIssuer struct {
	secret     []byte
	issuer     string
	accessTTL  time.Duration
	refreshTTL time.Duration
}

// NewTokenIssuer builds an issuer from auth configuration.
func NewTokenIssuer(cfg config.Auth) *TokenIssuer {
	return &TokenIssuer{
		secret:     []byte(cfg.JWTSecret),
		issuer:     cfg.Issuer,
		accessTTL:  cfg.AccessTTL,
		refreshTTL: cfg.RefreshTTL,
	}
}

// AccessTTL exposes the configured access token lifetime.
func (t *TokenIssuer) AccessTTL() time.Duration { return t.accessTTL }

// RefreshTTL exposes the configured refresh token lifetime.
func (t *TokenIssuer) RefreshTTL() time.Duration { return t.refreshTTL }

// Issue signs an access token for a principal.
func (t *TokenIssuer) Issue(subject uint, scope Scope, mutate func(*Claims)) (string, time.Time, error) {
	now := time.Now()
	exp := now.Add(t.accessTTL)
	claims := &Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatUint(uint64(subject), 10),
			Issuer:    t.issuer,
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now.Add(-30 * time.Second)),
			ExpiresAt: jwt.NewNumericDate(exp),
			ID:        RandomToken(16),
		},
		Scope: scope,
	}
	if mutate != nil {
		mutate(claims)
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(t.secret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("auth: sign: %w", err)
	}
	return signed, exp, nil
}

// Parse verifies a token's signature and expiry and returns its claims.
func (t *TokenIssuer) Parse(token string) (*Claims, error) {
	claims := &Claims{}
	parsed, err := jwt.ParseWithClaims(token, claims, func(tk *jwt.Token) (any, error) {
		if _, ok := tk.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("auth: unexpected signing method %v", tk.Header["alg"])
		}
		return t.secret, nil
	}, jwt.WithIssuer(t.issuer), jwt.WithValidMethods([]string{"HS256"}))

	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrTokenExpired
		}
		return nil, ErrTokenInvalid
	}
	if !parsed.Valid {
		return nil, ErrTokenInvalid
	}
	return claims, nil
}

// ParseScoped verifies a token and asserts it belongs to the expected scope.
func (t *TokenIssuer) ParseScoped(token string, want Scope) (*Claims, error) {
	claims, err := t.Parse(token)
	if err != nil {
		return nil, err
	}
	if claims.Scope != want {
		return nil, ErrWrongScope
	}
	return claims, nil
}
