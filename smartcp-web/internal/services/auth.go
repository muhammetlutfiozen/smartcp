package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/smartcp/smartcp/internal/auth"
	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
)

// AuthService implements the login, registration and session lifecycle for both
// the client area and the admin area.
type AuthService struct{ c *Container }

// LoginResult is what a successful authentication returns to the transport.
type LoginResult struct {
	AccessToken  string      `json:"access_token"`
	RefreshToken string      `json:"refresh_token"`
	ExpiresAt    time.Time   `json:"expires_at"`
	TokenType    string      `json:"token_type"`
	Requires2FA  bool        `json:"requires_2fa,omitempty"`
	Challenge    string      `json:"challenge,omitempty"`
	Actor        *auth.Actor `json:"actor,omitempty"`
}

// LoginInput carries the credentials and request metadata of a login attempt.
type LoginInput struct {
	Email     string
	Password  string
	Code      string // TOTP or recovery code
	Challenge string // set on the second step of a two factor login
	IP        string
	UserAgent string
}

// ClientLogin authenticates a client area user.
func (s *AuthService) ClientLogin(ctx context.Context, in LoginInput) (*LoginResult, error) {
	email := strings.ToLower(strings.TrimSpace(in.Email))

	var user models.User
	err := s.c.DB.WithContext(ctx).Where("email = ?", email).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		// Hash a dummy password so a missing account and a wrong password take
		// the same time, which stops account enumeration by timing.
		auth.VerifyPassword("$2a$12$0000000000000000000000000000000000000000000000000000", in.Password)
		s.c.Activity.LoginAttempt(ctx, email, "client", in.IP, in.UserAgent, "kullanıcı bulunamadı", false)
		return nil, httpx.Unauthorized("E-posta veya şifre hatalı")
	}
	if err != nil {
		return nil, httpx.FromDB(err)
	}

	if user.Locked() {
		s.c.Activity.LoginAttempt(ctx, email, "client", in.IP, in.UserAgent, "hesap kilitli", false)
		return nil, httpx.TooMany(fmt.Sprintf("Çok fazla hatalı deneme. %s sonra tekrar deneyin.",
			time.Until(*user.LockedUntil).Round(time.Minute)))
	}

	if !auth.VerifyPassword(user.PasswordHash, in.Password) {
		s.registerFailure(ctx, &user)
		s.c.Activity.LoginAttempt(ctx, email, "client", in.IP, in.UserAgent, "şifre hatalı", false)
		return nil, httpx.Unauthorized("E-posta veya şifre hatalı")
	}

	if s.c.Settings.Bool(ctx, SetClientEmailVerify, true) && !user.EmailVerified {
		return nil, httpx.Forbidden("E-posta adresinizi doğrulamanız gerekiyor. Gelen kutunuzu kontrol edin.")
	}

	// Two factor: hand back a short lived challenge instead of a session.
	if user.TwoFactor && in.Challenge == "" {
		challenge, _, err := s.c.Tokens.Issue(user.ID, auth.ScopeClient, func(cl *auth.Claims) {
			cl.Email = user.Email
			cl.TwoFactorOK = false
			cl.ExpiresAt = jwtExpiry(5 * time.Minute)
		})
		if err != nil {
			return nil, httpx.FromDB(err)
		}
		return &LoginResult{Requires2FA: true, Challenge: challenge, TokenType: "Bearer"}, nil
	}
	if user.TwoFactor {
		if err := s.verifySecondFactor(ctx, &user, in); err != nil {
			s.c.Activity.LoginAttempt(ctx, email, "client", in.IP, in.UserAgent, "2FA hatalı", false)
			return nil, err
		}
	}

	// A legacy WHMCS hash is upgraded transparently on first successful login.
	if auth.NeedsRehash(user.PasswordHash, s.c.Cfg.Auth.BcryptCost) {
		if hash, hErr := auth.HashPassword(in.Password, s.c.Cfg.Auth.BcryptCost); hErr == nil {
			user.PasswordHash = hash
		}
	}

	clientID, contactID, err := s.resolveAccess(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	if clientID == 0 {
		return nil, httpx.Forbidden("Bu giriş hiçbir müşteri hesabına bağlı değil")
	}

	now := time.Now()
	user.FailedLogins = 0
	user.LockedUntil = nil
	user.LastLoginAt = &now
	user.LastLoginIP = in.IP
	if err := s.c.DB.WithContext(ctx).Save(&user).Error; err != nil {
		return nil, httpx.FromDB(err)
	}
	s.c.DB.WithContext(ctx).Model(&models.Client{}).Where("id = ?", clientID).
		Updates(map[string]any{"last_login_at": now, "ip_address": in.IP})

	s.c.Activity.LoginAttempt(ctx, email, "client", in.IP, in.UserAgent, "", true)
	return s.issueSession(ctx, auth.ScopeClient, user.ID, in, func(cl *auth.Claims) {
		cl.Email = user.Email
		cl.Name = user.FullName()
		cl.TwoFactorOK = true
		cl.ClientID = clientID
		cl.ContactID = contactID
	})
}

// AdminLogin authenticates a staff user.
func (s *AuthService) AdminLogin(ctx context.Context, in LoginInput) (*LoginResult, error) {
	identity := strings.ToLower(strings.TrimSpace(in.Email))

	var admin models.Admin
	err := s.c.DB.WithContext(ctx).
		Preload("Role").
		Where("email = ? OR username = ?", identity, identity).
		First(&admin).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		auth.VerifyPassword("$2a$12$0000000000000000000000000000000000000000000000000000", in.Password)
		s.c.Activity.LoginAttempt(ctx, identity, "admin", in.IP, in.UserAgent, "yönetici bulunamadı", false)
		return nil, httpx.Unauthorized("Kullanıcı adı veya şifre hatalı")
	}
	if err != nil {
		return nil, httpx.FromDB(err)
	}

	if !admin.Active {
		return nil, httpx.Forbidden("Bu yönetici hesabı devre dışı")
	}
	if admin.Locked() {
		return nil, httpx.TooMany("Çok fazla hatalı deneme. Daha sonra tekrar deneyin.")
	}
	if len(admin.AllowedIPs) > 0 && !admin.AllowedIPs.Contains(in.IP) {
		s.c.Activity.LoginAttempt(ctx, identity, "admin", in.IP, in.UserAgent, "IP izinli değil", false)
		return nil, httpx.Forbidden("Bu IP adresinden yönetici girişine izin verilmiyor")
	}

	if !auth.VerifyPassword(admin.PasswordHash, in.Password) {
		s.registerAdminFailure(ctx, &admin)
		s.c.Activity.LoginAttempt(ctx, identity, "admin", in.IP, in.UserAgent, "şifre hatalı", false)
		return nil, httpx.Unauthorized("Kullanıcı adı veya şifre hatalı")
	}

	if s.c.Cfg.Auth.Require2FAAdmin && !admin.TwoFactor {
		return nil, httpx.Forbidden("Yönetici hesapları için iki adımlı doğrulama zorunludur. Lütfen kurulum için sistem yöneticinize başvurun.")
	}

	if admin.TwoFactor && in.Challenge == "" {
		challenge, _, cErr := s.c.Tokens.Issue(admin.ID, auth.ScopeAdmin, func(cl *auth.Claims) {
			cl.Email = admin.Email
			cl.TwoFactorOK = false
			cl.ExpiresAt = jwtExpiry(5 * time.Minute)
		})
		if cErr != nil {
			return nil, httpx.Internal(cErr)
		}
		return &LoginResult{Requires2FA: true, Challenge: challenge, TokenType: "Bearer"}, nil
	}
	if admin.TwoFactor {
		if vErr := s.verifyAdminSecondFactor(ctx, &admin, in); vErr != nil {
			s.c.Activity.LoginAttempt(ctx, identity, "admin", in.IP, in.UserAgent, "2FA hatalı", false)
			return nil, vErr
		}
	}

	now := time.Now()
	admin.FailedLogins = 0
	admin.LockedUntil = nil
	admin.LastLoginAt = &now
	admin.LastLoginIP = in.IP
	if err := s.c.DB.WithContext(ctx).Save(&admin).Error; err != nil {
		return nil, httpx.FromDB(err)
	}

	perms := []string{}
	if admin.Role != nil {
		if admin.Role.IsSuper {
			perms = []string{"*"}
		} else {
			perms = admin.Role.Permissions
		}
	}

	s.c.Activity.LoginAttempt(ctx, identity, "admin", in.IP, in.UserAgent, "", true)
	return s.issueSession(ctx, auth.ScopeAdmin, admin.ID, in, func(cl *auth.Claims) {
		cl.Email = admin.Email
		cl.Name = admin.FullName()
		cl.RoleID = admin.RoleID
		cl.Permissions = perms
		cl.TwoFactorOK = true
	})
}

// verifySecondFactor validates the challenge token and the supplied code.
func (s *AuthService) verifySecondFactor(ctx context.Context, user *models.User, in LoginInput) error {
	claims, err := s.c.Tokens.ParseScoped(in.Challenge, auth.ScopeClient)
	if err != nil || claims.SubjectID() != user.ID {
		return httpx.Unauthorized("Doğrulama oturumu geçersiz, lütfen tekrar giriş yapın")
	}
	if auth.VerifyTOTP(s.c.Cipher.MustDecrypt(user.TwoFactorSecret), in.Code) {
		return nil
	}
	remaining, ok := auth.ConsumeRecoveryCode(user.RecoveryCodes, in.Code)
	if !ok {
		return httpx.Unauthorized("Doğrulama kodu geçersiz")
	}
	user.RecoveryCodes = remaining
	return s.c.DB.WithContext(ctx).Model(user).Update("recovery_codes", remaining).Error
}

func (s *AuthService) verifyAdminSecondFactor(ctx context.Context, admin *models.Admin, in LoginInput) error {
	claims, err := s.c.Tokens.ParseScoped(in.Challenge, auth.ScopeAdmin)
	if err != nil || claims.SubjectID() != admin.ID {
		return httpx.Unauthorized("Doğrulama oturumu geçersiz, lütfen tekrar giriş yapın")
	}
	if auth.VerifyTOTP(s.c.Cipher.MustDecrypt(admin.TwoFactorSecret), in.Code) {
		return nil
	}
	remaining, ok := auth.ConsumeRecoveryCode(admin.RecoveryCodes, in.Code)
	if !ok {
		return httpx.Unauthorized("Doğrulama kodu geçersiz")
	}
	admin.RecoveryCodes = remaining
	return s.c.DB.WithContext(ctx).Model(admin).Update("recovery_codes", remaining).Error
}

// issueSession mints the access and refresh tokens for an authenticated subject.
func (s *AuthService) issueSession(ctx context.Context, scope auth.Scope, subjectID uint, in LoginInput, mutate func(*auth.Claims)) (*LoginResult, error) {
	access, expires, err := s.c.Tokens.Issue(subjectID, scope, mutate)
	if err != nil {
		return nil, httpx.FromDB(err)
	}

	refresh := auth.RandomToken(48)
	row := models.RefreshToken{
		TokenHash: auth.HashToken(refresh),
		Scope:     string(scope),
		SubjectID: subjectID,
		ExpiresAt: time.Now().Add(s.c.Tokens.RefreshTTL()),
		IPAddress: in.IP,
		UserAgent: in.UserAgent,
	}
	if err := s.c.DB.WithContext(ctx).Create(&row).Error; err != nil {
		return nil, httpx.FromDB(err)
	}

	return &LoginResult{
		AccessToken:  access,
		RefreshToken: refresh,
		ExpiresAt:    expires,
		TokenType:    "Bearer",
	}, nil
}

// Refresh exchanges a refresh token for a new session, rotating the token.
func (s *AuthService) Refresh(ctx context.Context, token string, in LoginInput) (*LoginResult, error) {
	var row models.RefreshToken
	err := s.c.DB.WithContext(ctx).Where("token_hash = ?", auth.HashToken(token)).First(&row).Error
	if err != nil {
		return nil, httpx.Unauthorized("Oturum yenileme belirteci geçersiz")
	}
	if !row.Active() {
		return nil, httpx.Unauthorized("Oturum yenileme belirtecinin süresi dolmuş")
	}

	// Rotation: the presented token is revoked as soon as it is redeemed, so a
	// stolen token can only ever be used once.
	now := time.Now()
	row.RevokedAt = &now
	if err := s.c.DB.WithContext(ctx).Save(&row).Error; err != nil {
		return nil, httpx.FromDB(err)
	}

	switch auth.Scope(row.Scope) {
	case auth.ScopeAdmin:
		var admin models.Admin
		if err := s.c.DB.WithContext(ctx).Preload("Role").First(&admin, row.SubjectID).Error; err != nil {
			return nil, httpx.Unauthorized("Yönetici hesabı bulunamadı")
		}
		if !admin.Active {
			return nil, httpx.Forbidden("Bu yönetici hesabı devre dışı")
		}
		perms := []string{}
		if admin.Role != nil {
			if admin.Role.IsSuper {
				perms = []string{"*"}
			} else {
				perms = admin.Role.Permissions
			}
		}
		return s.issueSession(ctx, auth.ScopeAdmin, admin.ID, in, func(cl *auth.Claims) {
			cl.Email, cl.Name, cl.RoleID, cl.Permissions, cl.TwoFactorOK =
				admin.Email, admin.FullName(), admin.RoleID, perms, true
		})
	default:
		var user models.User
		if err := s.c.DB.WithContext(ctx).First(&user, row.SubjectID).Error; err != nil {
			return nil, httpx.Unauthorized("Kullanıcı bulunamadı")
		}
		clientID, contactID, err := s.resolveAccess(ctx, user.ID)
		if err != nil {
			return nil, err
		}
		return s.issueSession(ctx, auth.ScopeClient, user.ID, in, func(cl *auth.Claims) {
			cl.Email, cl.Name, cl.TwoFactorOK = user.Email, user.FullName(), true
			cl.ClientID, cl.ContactID = clientID, contactID
		})
	}
}

// Logout revokes a refresh token.
func (s *AuthService) Logout(ctx context.Context, token string) error {
	now := time.Now()
	return s.c.DB.WithContext(ctx).Model(&models.RefreshToken{}).
		Where("token_hash = ? AND revoked_at IS NULL", auth.HashToken(token)).
		Update("revoked_at", now).Error
}

// RevokeAll revokes every session of a subject, used after a password change.
func (s *AuthService) RevokeAll(ctx context.Context, scope auth.Scope, subjectID uint) error {
	now := time.Now()
	return s.c.DB.WithContext(ctx).Model(&models.RefreshToken{}).
		Where("scope = ? AND subject_id = ? AND revoked_at IS NULL", string(scope), subjectID).
		Update("revoked_at", now).Error
}

func (s *AuthService) registerFailure(ctx context.Context, user *models.User) {
	user.FailedLogins++
	if user.FailedLogins >= s.c.Cfg.Auth.MaxLoginTries {
		until := time.Now().Add(s.c.Cfg.Auth.LockoutDuration)
		user.LockedUntil = &until
		user.FailedLogins = 0
	}
	s.c.DB.WithContext(ctx).Model(user).Updates(map[string]any{
		"failed_logins": user.FailedLogins, "locked_until": user.LockedUntil,
	})
}

func (s *AuthService) registerAdminFailure(ctx context.Context, admin *models.Admin) {
	admin.FailedLogins++
	if admin.FailedLogins >= s.c.Cfg.Auth.MaxLoginTries {
		until := time.Now().Add(s.c.Cfg.Auth.LockoutDuration)
		admin.LockedUntil = &until
		admin.FailedLogins = 0
	}
	s.c.DB.WithContext(ctx).Model(admin).Updates(map[string]any{
		"failed_logins": admin.FailedLogins, "locked_until": admin.LockedUntil,
	})
}

// primaryClient returns the client account a login owns.
func (s *AuthService) primaryClient(ctx context.Context, userID uint) (*models.Client, error) {
	var client models.Client
	err := s.c.DB.WithContext(ctx).Where("user_id = ?", userID).Order("id asc").First(&client).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, httpx.FromDB(err)
	}
	return &client, nil
}

// subAccount resolves a login that belongs to a contact rather than to an
// account owner, which is how a client delegates access to a colleague.
func (s *AuthService) subAccount(ctx context.Context, userID uint) (*models.Contact, *models.Client, error) {
	var contact models.Contact
	err := s.c.DB.WithContext(ctx).
		Where("user_id = ?", userID).Order("id asc").First(&contact).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, httpx.FromDB(err)
	}

	var client models.Client
	if err := s.c.DB.WithContext(ctx).First(&client, contact.ClientID).Error; err != nil {
		return nil, nil, httpx.Forbidden("Bağlı olduğunuz müşteri hesabı bulunamadı")
	}
	if client.Status != models.ClientActive {
		return nil, nil, httpx.Forbidden("Bağlı olduğunuz hesap aktif değil")
	}
	return &contact, &client, nil
}

// resolveAccess finds the account a login acts on, whether as its owner or as
// a delegated sub-account.
func (s *AuthService) resolveAccess(ctx context.Context, userID uint) (clientID, contactID uint, err error) {
	client, err := s.primaryClient(ctx, userID)
	if err != nil {
		return 0, 0, err
	}
	if client != nil {
		return client.ID, 0, nil
	}

	contact, parent, err := s.subAccount(ctx, userID)
	if err != nil {
		return 0, 0, err
	}
	if contact != nil && parent != nil {
		return parent.ID, contact.ID, nil
	}
	return 0, 0, nil
}

// ResolveActor loads the principal a verified token refers to, so revoked or
// disabled accounts lose access immediately rather than at token expiry.
func (s *AuthService) ResolveActor(ctx context.Context, claims *auth.Claims, ip string) (*auth.Actor, error) {
	if !claims.TwoFactorOK {
		return nil, httpx.Unauthorized("İki adımlı doğrulama tamamlanmadı")
	}

	actor := &auth.Actor{
		Scope:       claims.Scope,
		ID:          claims.SubjectID(),
		ClientID:    claims.ClientID,
		ContactID:   claims.ContactID,
		Email:       claims.Email,
		Name:        claims.Name,
		RoleID:      claims.RoleID,
		Permissions: claims.Permissions,
		IP:          ip,
	}

	switch claims.Scope {
	case auth.ScopeAdmin:
		var admin models.Admin
		if err := s.c.DB.WithContext(ctx).Preload("Role").First(&admin, actor.ID).Error; err != nil {
			return nil, httpx.Unauthorized("Yönetici hesabı bulunamadı")
		}
		if !admin.Active {
			return nil, httpx.Forbidden("Bu yönetici hesabı devre dışı")
		}
		// Permissions are re-read from the role so a revoked permission takes
		// effect without waiting for the access token to expire.
		if admin.Role != nil {
			if admin.Role.IsSuper {
				actor.Permissions = []string{"*"}
			} else {
				actor.Permissions = admin.Role.Permissions
			}
		}
		s.touchAdmin(ctx, &admin)
	case auth.ScopeClient:
		var user models.User
		if err := s.c.DB.WithContext(ctx).First(&user, actor.ID).Error; err != nil {
			return nil, httpx.Unauthorized("Kullanıcı bulunamadı")
		}
	}
	return actor, nil
}

func jwtExpiry(d time.Duration) *jwtTime { return newJWTTime(time.Now().Add(d)) }

// adminPresenceWindow bounds how often an authenticated request refreshes
// Admin.LastSeenAt, so the "staff online" widget works without a write per
// request.
const adminPresenceWindow = time.Minute

// touchAdmin records staff presence for the dashboard.
func (s *AuthService) touchAdmin(ctx context.Context, admin *models.Admin) {
	now := time.Now()
	if admin.LastSeenAt != nil && now.Sub(*admin.LastSeenAt) < adminPresenceWindow {
		return
	}
	s.c.DB.WithContext(ctx).Model(&models.Admin{}).Where("id = ?", admin.ID).
		UpdateColumn("last_seen_at", now)
}
