package middleware

import (
	"encoding/base64"
	"net/http"
	"strings"
	"time"

	"github.com/smartcp/smartcp/internal/auth"
	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
)

// RequireAdminOrAPI accepts either a staff bearer token or a machine
// credential, so integrations can call the admin API without a human session.
//
// A machine credential is presented as `Authorization: Basic <id:secret>` or as
// the X-API-Identifier / X-API-Secret header pair.
func (a *Authenticator) RequireAdminOrAPI() func(http.Handler) http.Handler {
	adminOnly := a.RequireAdmin()

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			identifier, secret, present := apiCredential(r)
			if !present {
				adminOnly(next).ServeHTTP(w, r)
				return
			}

			actor, err := a.resolveAPICredential(r, identifier, secret)
			if err != nil {
				httpx.Error(w, r, err)
				return
			}
			next.ServeHTTP(w, r.WithContext(auth.WithActor(r.Context(), actor)))
		})
	}
}

// apiCredential extracts a machine credential from the request, if present.
func apiCredential(r *http.Request) (identifier, secret string, ok bool) {
	if id := strings.TrimSpace(r.Header.Get("X-API-Identifier")); id != "" {
		return id, strings.TrimSpace(r.Header.Get("X-API-Secret")), true
	}

	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, "Basic ") {
		return "", "", false
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(header, "Basic "))
	if err != nil {
		return "", "", false
	}
	id, pass, found := strings.Cut(string(raw), ":")
	if !found {
		return "", "", false
	}
	return id, pass, true
}

// resolveAPICredential verifies a machine credential and builds its principal.
func (a *Authenticator) resolveAPICredential(r *http.Request, identifier, secret string) (*auth.Actor, error) {
	if identifier == "" || secret == "" {
		return nil, httpx.Unauthorized("API kimlik bilgileri eksik")
	}

	var credential models.APICredential
	err := a.svc.DB.WithContext(r.Context()).
		Where("identifier = ?", identifier).First(&credential).Error
	if err != nil {
		// Hashing anyway keeps the timing the same for unknown identifiers.
		auth.HashToken(secret)
		return nil, httpx.Unauthorized("API kimlik bilgileri geçersiz")
	}
	if !auth.SecureCompare(credential.SecretHash, auth.HashToken(secret)) {
		return nil, httpx.Unauthorized("API kimlik bilgileri geçersiz")
	}
	if !credential.Valid() {
		return nil, httpx.Forbidden("API kimlik bilgisi iptal edilmiş veya süresi dolmuş")
	}

	ip := httpx.ClientIP(r, a.cfg.HTTP.TrustedProxies)
	if len(credential.AllowedIPs) > 0 && !credential.AllowedIPs.Contains(ip) {
		return nil, httpx.Forbidden("Bu IP adresinden API erişimine izin verilmiyor")
	}

	// Last-used is written without blocking the request.
	go func(id uint) {
		now := time.Now()
		a.svc.DB.Model(&models.APICredential{}).
			Where("id = ?", id).Update("last_used_at", now)
	}(credential.ID)

	// A credential without an explicit permission list inherits its owner's
	// role, so a token can never exceed the staff member who created it.
	permissions := []string(credential.Permissions)
	if len(permissions) == 0 {
		var owner models.Admin
		if err := a.svc.DB.WithContext(r.Context()).
			Preload("Role").First(&owner, credential.AdminID).Error; err == nil && owner.Role != nil {
			if owner.Role.IsSuper {
				permissions = []string{"*"}
			} else {
				permissions = owner.Role.Permissions
			}
		}
	}

	return &auth.Actor{
		Scope:       auth.ScopeAPI,
		ID:          credential.AdminID,
		Email:       credential.Name,
		Name:        "API: " + credential.Name,
		Permissions: permissions,
		IP:          ip,
		APIKeyID:    credential.ID,
	}, nil
}

// RequireContactPermission gates a client-area route for delegated
// sub-accounts. The account owner always passes; a contact must hold the named
// permission on its own record.
func (a *Authenticator) RequireContactPermission(permission string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor := auth.FromRequest(r)
			if actor == nil {
				httpx.Error(w, r, httpx.Unauthorized("Oturum açmanız gerekiyor"))
				return
			}
			// A zero contact id means the principal owns the account outright.
			if actor.ContactID == 0 {
				next.ServeHTTP(w, r)
				return
			}

			var contact models.Contact
			if err := a.svc.DB.WithContext(r.Context()).
				First(&contact, actor.ContactID).Error; err != nil {
				httpx.Error(w, r, httpx.Forbidden("Alt hesap kaydı bulunamadı"))
				return
			}
			if !contactAllows(contact, permission) {
				httpx.Error(w, r, httpx.Forbidden("Bu işlem için hesap sahibinden yetki almalısınız"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// contactAllows reads one flag from a contact's permission map.
func contactAllows(contact models.Contact, permission string) bool {
	if contact.Permissions == nil {
		return false
	}
	switch value := contact.Permissions[permission].(type) {
	case bool:
		return value
	case string:
		return value == "true" || value == "1" || value == "on"
	case float64:
		return value != 0
	}
	return false
}
