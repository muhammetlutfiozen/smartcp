// Package public serves the endpoints available without authentication:
// sign-up, sign-in, the storefront catalogue and gateway webhooks.
package public

import (
	"errors"
	"net/http"
	"time"

	"github.com/smartcp/smartcp/internal/auth"
	"github.com/smartcp/smartcp/internal/config"
	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/services"
)

// Handler serves the public API surface.
type Handler struct {
	svc *services.Container
	cfg *config.Config
}

// New builds the public handler.
func New(svc *services.Container, cfg *config.Config) *Handler {
	return &Handler{svc: svc, cfg: cfg}
}

// loginRequest is a sign-in submission.
type loginRequest struct {
	Email     string `json:"email" validate:"required,max=190"`
	Password  string `json:"password" validate:"required,max=200"`
	Code      string `json:"code" validate:"max=32"`
	Challenge string `json:"challenge" validate:"max=2000"`
}

// ClientLogin authenticates a customer.
func (h *Handler) ClientLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	result, err := h.svc.Auth.ClientLogin(r.Context(), services.LoginInput{
		Email:     req.Email,
		Password:  req.Password,
		Code:      req.Code,
		Challenge: req.Challenge,
		IP:        httpx.ClientIP(r, h.cfg.HTTP.TrustedProxies),
		UserAgent: r.UserAgent(),
	})
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, result)
}

// AdminLogin authenticates a staff member.
func (h *Handler) AdminLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	result, err := h.svc.Auth.AdminLogin(r.Context(), services.LoginInput{
		Email:     req.Email,
		Password:  req.Password,
		Code:      req.Code,
		Challenge: req.Challenge,
		IP:        httpx.ClientIP(r, h.cfg.HTTP.TrustedProxies),
		UserAgent: r.UserAgent(),
	})
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, result)
}

// Register creates a new client account.
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var req services.RegisterInput
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	req.IPAddress = httpx.ClientIP(r, h.cfg.HTTP.TrustedProxies)

	client, err := h.svc.Clients.Register(r.Context(), req)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Created(w, map[string]any{
		"client":  client,
		"message": "Hesabınız oluşturuldu. Giriş yapabilirsiniz.",
	})
}

// refreshRequest carries a refresh token.
type refreshRequest struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}

// Refresh exchanges a refresh token for a new session.
func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	var req refreshRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	result, err := h.svc.Auth.Refresh(r.Context(), req.RefreshToken, services.LoginInput{
		IP:        httpx.ClientIP(r, h.cfg.HTTP.TrustedProxies),
		UserAgent: r.UserAgent(),
	})
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, result)
}

// Logout revokes a refresh token.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	var req refreshRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.Auth.Logout(r.Context(), req.RefreshToken); err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.Message(w, "Oturum kapatıldı")
}

// forgotRequest asks for a password reset link.
type forgotRequest struct {
	Email  string `json:"email" validate:"required,email"`
	Answer string `json:"answer" validate:"max=255"`
}

// ForgotPassword sends a reset link without revealing whether the account exists.
func (h *Handler) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	var req forgotRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.Clients.RequestPasswordReset(r.Context(), req.Email, req.Answer); err != nil {
		var question *services.ErrSecurityQuestion
		if errors.As(err, &question) {
			// Not an error to the form: it now has a question to ask.
			httpx.OK(w, map[string]any{"security_question": question.Question, "answer_required": true})
			return
		}
		httpx.Error(w, r, err)
		return
	}
	httpx.Message(w, "Kayıtlı bir hesap varsa şifre sıfırlama bağlantısı gönderildi.")
}

// resetRequest carries a reset token and the new password.
type resetRequest struct {
	Token    string `json:"token" validate:"required"`
	Password string `json:"password" validate:"required,min=8,max=128"`
}

// ResetPassword consumes a reset token.
func (h *Handler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	var req resetRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.Clients.ResetPassword(r.Context(), req.Token, req.Password); err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Message(w, "Şifreniz güncellendi. Yeni şifrenizle giriş yapabilirsiniz.")
}

// verifyRequest carries an e-mail verification token.
type verifyRequest struct {
	Token string `json:"token" validate:"required"`
}

// VerifyEmail confirms a client's e-mail address.
func (h *Handler) VerifyEmail(w http.ResponseWriter, r *http.Request) {
	var req verifyRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.Clients.VerifyEmail(r.Context(), req.Token); err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Message(w, "E-posta adresiniz doğrulandı.")
}

// Health reports service and datastore availability.
func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	status := map[string]any{
		"status":  "ok",
		"time":    time.Now().UTC().Format(time.RFC3339),
		"version": "1.0.0",
		"modules": h.svc.Registry.Count(),
	}
	if err := h.svc.DB.Health(); err != nil {
		status["status"] = "degraded"
		status["database"] = err.Error()
		httpx.JSON(w, http.StatusServiceUnavailable, status)
		return
	}
	status["database"] = "ok"
	httpx.JSON(w, http.StatusOK, status)
}

// Bootstrap returns the configuration the front end needs before login:
// branding, currencies, enabled features and the registration policy.
func (h *Handler) Bootstrap(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	httpx.OK(w, map[string]any{
		"company_name":      h.svc.Settings.GetOr(ctx, services.SetCompanyName, h.cfg.App.CompanyName),
		"support_email":     h.svc.Settings.GetOr(ctx, services.SetSupportEmail, h.cfg.App.SupportMail),
		"logo_url":          h.svc.Settings.Get(ctx, services.SetLogoURL),
		"registration_open": h.svc.Settings.Bool(ctx, services.SetClientRegOpen, true),
		"tos_url":           h.svc.Settings.Get(ctx, services.SetClientTOSURL),
		"affiliate_enabled": h.svc.Settings.Bool(ctx, services.SetAffiliateEnabled, true),
		"default_currency":  h.svc.Pricing.Default(ctx).Code,
		"currencies":        h.svc.Pricing.Currencies(ctx),
		"locale":            h.cfg.App.Locale,
		"client_url":        h.cfg.App.ClientURL,
	})
}

// Me returns the authenticated principal, for the front end to rehydrate state.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	actor := auth.FromRequest(r)
	if actor == nil {
		httpx.Error(w, r, httpx.Unauthorized("Oturum açmanız gerekiyor"))
		return
	}
	out := map[string]any{"actor": actor, "language": h.language(r, actor)}
	if actor.IsClient() && actor.ClientID > 0 {
		if client, err := h.svc.Clients.Get(r.Context(), actor.ClientID); err == nil {
			out["client"] = client
		}
	}
	httpx.OK(w, out)
}

// language reads the signed-in principal's UI language preference.
func (h *Handler) language(r *http.Request, actor *auth.Actor) string {
	db := h.svc.DB.WithContext(r.Context())
	var row struct{ Language string }
	switch actor.Scope {
	case auth.ScopeAdmin:
		db.Model(&models.Admin{}).Select("language").Where("id = ?", actor.ID).Scan(&row)
	case auth.ScopeClient:
		// The client profile's language is the one the user edits and the one
		// emails are sent in, so the UI follows it too.
		db.Model(&models.Client{}).Select("language").Where("id = ?", actor.ClientID).Scan(&row)
	}
	return row.Language
}

// SupportedLanguages is what the web UI ships translations for.
var SupportedLanguages = map[string]bool{"tr": true, "en": true}

// SetLanguage stores the UI language on the signed-in account so the choice
// follows the user across devices.
func (h *Handler) SetLanguage(w http.ResponseWriter, r *http.Request) {
	actor := auth.FromRequest(r)
	if actor == nil {
		httpx.Error(w, r, httpx.Unauthorized("Oturum açmanız gerekiyor"))
		return
	}
	var req struct {
		Language string `json:"language"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if !SupportedLanguages[req.Language] {
		httpx.Error(w, r, httpx.BadRequest("Desteklenmeyen dil"))
		return
	}
	db := h.svc.DB.WithContext(r.Context())
	var err error
	switch actor.Scope {
	case auth.ScopeAdmin:
		err = db.Model(&models.Admin{}).Where("id = ?", actor.ID).Update("language", req.Language).Error
	case auth.ScopeClient:
		err = db.Model(&models.Client{}).Where("id = ?", actor.ClientID).Update("language", req.Language).Error
	}
	if err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.OK(w, map[string]any{"language": req.Language})
}
