package admin

import (
	"net/http"
	"time"

	"github.com/smartcp/smartcp/internal/auth"
	"github.com/smartcp/smartcp/internal/handlers"
	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/services"
)

// Profile returns the signed-in staff member's own record.
func (h *Handler) Profile(w http.ResponseWriter, r *http.Request) {
	actor := handlers.Actor(r)

	var admin models.Admin
	if err := h.svc.DB.WithContext(r.Context()).
		Preload("Role").First(&admin, actor.ID).Error; err != nil {
		httpx.Error(w, r, httpx.NotFound("Yönetici bulunamadı"))
		return
	}
	httpx.OK(w, map[string]any{
		"admin":       admin,
		"permissions": actor.Permissions,
	})
}

// UpdateProfile edits the fields a staff member may change about themselves.
func (h *Handler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	actor := handlers.Actor(r)

	var req struct {
		FirstName           string `json:"first_name" validate:"required,max=120"`
		LastName            string `json:"last_name" validate:"required,max=120"`
		Email               string `json:"email" validate:"required,email,max=190"`
		Signature           string `json:"signature" validate:"max=2000"`
		Language            string `json:"language" validate:"max=8"`
		Timezone            string `json:"timezone" validate:"max=64"`
		TicketNotifications bool   `json:"ticket_notifications"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}

	// A staff member can never change their own role or active flag here.
	if err := h.svc.DB.WithContext(r.Context()).Model(&models.Admin{}).
		Where("id = ?", actor.ID).Updates(map[string]any{
		"first_name": req.FirstName, "last_name": req.LastName,
		"email": req.Email, "signature": req.Signature,
		"language": req.Language, "timezone": req.Timezone,
		"ticket_notifications": req.TicketNotifications,
	}).Error; err != nil {
		httpx.Error(w, r, httpx.Internal(err))
		return
	}
	httpx.Message(w, "Profiliniz güncellendi")
}

// ChangeOwnPassword updates the signed-in staff member's password.
func (h *Handler) ChangeOwnPassword(w http.ResponseWriter, r *http.Request) {
	actor := handlers.Actor(r)

	var req struct {
		CurrentPassword string `json:"current_password" validate:"required"`
		NewPassword     string `json:"new_password" validate:"required,min=8,max=128"`
		ConfirmPassword string `json:"confirm_password" validate:"required,eqfield=NewPassword"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}

	var admin models.Admin
	if err := h.svc.DB.WithContext(r.Context()).First(&admin, actor.ID).Error; err != nil {
		httpx.Error(w, r, httpx.NotFound("Yönetici bulunamadı"))
		return
	}
	if !auth.VerifyPassword(admin.PasswordHash, req.CurrentPassword) {
		httpx.Error(w, r, httpx.Unauthorized("Mevcut şifre hatalı"))
		return
	}

	hash, err := auth.HashPassword(req.NewPassword, h.cfg.Auth.BcryptCost)
	if err != nil {
		httpx.Error(w, r, httpx.Unprocessable("Şifre politikaya uymuyor",
			map[string]string{"new_password": err.Error()}))
		return
	}
	if err := h.svc.DB.WithContext(r.Context()).Model(&admin).
		Update("password_hash", hash).Error; err != nil {
		httpx.Error(w, r, httpx.Internal(err))
		return
	}

	// Every other session of this staff member is ended.
	if err := h.svc.Auth.RevokeAll(r.Context(), auth.ScopeAdmin, admin.ID); err != nil {
		h.svc.Log.Warn("yönetici oturumları iptal edilemedi", "error", err)
	}
	h.svc.Activity.Recordf(r.Context(), "admin.password_change", "admin", admin.ID,
		"Yönetici şifresi değiştirildi")
	httpx.Message(w, "Şifreniz güncellendi. Diğer oturumlarınız kapatıldı.")
}

// Setup2FA generates a TOTP secret for a staff account.
func (h *Handler) Setup2FA(w http.ResponseWriter, r *http.Request) {
	actor := handlers.Actor(r)

	var admin models.Admin
	if err := h.svc.DB.WithContext(r.Context()).First(&admin, actor.ID).Error; err != nil {
		httpx.Error(w, r, httpx.NotFound("Yönetici bulunamadı"))
		return
	}
	if admin.TwoFactor {
		httpx.Error(w, r, httpx.BadRequest("İki adımlı doğrulama zaten etkin"))
		return
	}

	issuer := h.svc.Settings.GetOr(r.Context(), services.SetCompanyName, h.cfg.App.Name) + " Yönetim"
	setup, err := auth.GenerateTwoFactor(issuer, admin.Email)
	if err != nil {
		httpx.Error(w, r, httpx.Internal(err))
		return
	}

	// The secret is stored but stays inactive until a valid code confirms it,
	// so a failed enrolment cannot lock the operator out.
	encrypted, err := h.svc.Cipher.Encrypt(setup.Secret)
	if err != nil {
		httpx.Error(w, r, httpx.Internal(err))
		return
	}
	if err := h.svc.DB.WithContext(r.Context()).Model(&admin).Updates(map[string]any{
		"two_factor_secret": encrypted,
		"recovery_codes":    models.StringList(setup.RecoveryCodes),
	}).Error; err != nil {
		httpx.Error(w, r, httpx.Internal(err))
		return
	}
	httpx.OK(w, setup)
}

// Confirm2FA activates two factor authentication for a staff account.
func (h *Handler) Confirm2FA(w http.ResponseWriter, r *http.Request) {
	actor := handlers.Actor(r)

	var req struct {
		Code string `json:"code" validate:"required,min=6,max=9"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}

	var admin models.Admin
	if err := h.svc.DB.WithContext(r.Context()).First(&admin, actor.ID).Error; err != nil {
		httpx.Error(w, r, httpx.NotFound("Yönetici bulunamadı"))
		return
	}
	if !auth.VerifyTOTP(h.svc.Cipher.MustDecrypt(admin.TwoFactorSecret), req.Code) {
		httpx.Error(w, r, httpx.BadRequest("Doğrulama kodu geçersiz"))
		return
	}
	if err := h.svc.DB.WithContext(r.Context()).Model(&admin).
		Update("two_factor", true).Error; err != nil {
		httpx.Error(w, r, httpx.Internal(err))
		return
	}

	h.svc.Activity.Recordf(r.Context(), "admin.2fa_enabled", "admin", admin.ID,
		"İki adımlı doğrulama etkinleştirildi")
	httpx.Message(w, "İki adımlı doğrulama etkinleştirildi")
}

// Disable2FA turns two factor authentication off after a password check.
func (h *Handler) Disable2FA(w http.ResponseWriter, r *http.Request) {
	actor := handlers.Actor(r)

	var req struct {
		Password string `json:"password" validate:"required"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}

	var admin models.Admin
	if err := h.svc.DB.WithContext(r.Context()).First(&admin, actor.ID).Error; err != nil {
		httpx.Error(w, r, httpx.NotFound("Yönetici bulunamadı"))
		return
	}
	if !auth.VerifyPassword(admin.PasswordHash, req.Password) {
		httpx.Error(w, r, httpx.Unauthorized("Şifre hatalı"))
		return
	}
	if h.cfg.Auth.Require2FAAdmin {
		httpx.Error(w, r, httpx.Forbidden(
			"Sistem ayarları yönetici hesapları için iki adımlı doğrulamayı zorunlu kılıyor"))
		return
	}

	if err := h.svc.DB.WithContext(r.Context()).Model(&admin).Updates(map[string]any{
		"two_factor": false, "two_factor_secret": "", "recovery_codes": models.StringList{},
	}).Error; err != nil {
		httpx.Error(w, r, httpx.Internal(err))
		return
	}
	h.svc.Activity.Recordf(r.Context(), "admin.2fa_disabled", "admin", admin.ID,
		"İki adımlı doğrulama kapatıldı")
	httpx.Message(w, "İki adımlı doğrulama kapatıldı")
}

// Sessions lists the signed-in staff member's active refresh tokens, so a
// suspicious device can be spotted and revoked.
func (h *Handler) Sessions(w http.ResponseWriter, r *http.Request) {
	actor := handlers.Actor(r)

	var sessions []models.RefreshToken
	if err := h.svc.DB.WithContext(r.Context()).
		Where("scope = ? AND subject_id = ? AND revoked_at IS NULL AND expires_at > ?",
			"admin", actor.ID, time.Now()).
		Order("created_at desc").Find(&sessions).Error; err != nil {
		httpx.Error(w, r, httpx.Internal(err))
		return
	}
	httpx.OK(w, sessions)
}

// RevokeSessions ends every other session of the signed-in staff member.
func (h *Handler) RevokeSessions(w http.ResponseWriter, r *http.Request) {
	actor := handlers.Actor(r)
	if err := h.svc.Auth.RevokeAll(r.Context(), auth.ScopeAdmin, actor.ID); err != nil {
		httpx.Error(w, r, httpx.Internal(err))
		return
	}
	httpx.Message(w, "Tüm oturumlar kapatıldı")
}
