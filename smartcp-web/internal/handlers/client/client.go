// Package client serves the customer area API.
package client

import (
	"net/http"
	"time"

	"github.com/smartcp/smartcp/internal/auth"
	"github.com/smartcp/smartcp/internal/config"
	"github.com/smartcp/smartcp/internal/handlers"
	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/services"
)

// Handler serves the client area endpoints.
type Handler struct {
	svc *services.Container
	cfg *config.Config
}

// New builds the client area handler.
func New(svc *services.Container, cfg *config.Config) *Handler {
	return &Handler{svc: svc, cfg: cfg}
}

// Dashboard returns the client home screen figures.
func (h *Handler) Dashboard(w http.ResponseWriter, r *http.Request) {
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	summary, err := h.svc.Clients.Summary(r.Context(), clientID)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}

	// The dashboard also surfaces the items needing attention.
	db := h.svc.DB.WithContext(r.Context())
	var unpaid []models.Invoice
	db.Where("client_id = ? AND status = ?", clientID, models.InvoiceUnpaid).
		Order("due_date asc").Limit(5).Find(&unpaid)

	var services []models.Service
	db.Preload("Product").Where("client_id = ? AND status IN ?", clientID,
		[]models.ServiceStatus{models.SvcActive, models.SvcSuspended}).
		Order("next_due_date asc").Limit(5).Find(&services)

	var tickets []models.Ticket
	db.Preload("Department").Where("client_id = ? AND status <> ?", clientID, models.TicketClosed).
		Order("last_reply desc").Limit(5).Find(&tickets)

	var domains []models.Domain
	db.Where("client_id = ? AND status = ?", clientID, models.DomainActive).
		Order("expiry_date asc").Limit(5).Find(&domains)

	var announcements []models.Announcement
	db.Where("published = ?", true).Order("date desc").Limit(3).Find(&announcements)

	httpx.OK(w, map[string]any{
		"summary":         summary,
		"unpaid_invoices": unpaid,
		"services":        services,
		"tickets":         tickets,
		"domains":         domains,
		"announcements":   announcements,
	})
}

// Profile returns the signed-in client's account details.
func (h *Handler) Profile(w http.ResponseWriter, r *http.Request) {
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	client, err := h.svc.Clients.Get(r.Context(), clientID)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, client)
}

// profileUpdate is the set of fields a customer may change themselves.
type profileUpdate struct {
	FirstName      string `json:"first_name" validate:"required,max=120"`
	LastName       string `json:"last_name" validate:"required,max=120"`
	CompanyName    string `json:"company_name" validate:"max=180"`
	Address1       string `json:"address1" validate:"required,max=190"`
	Address2       string `json:"address2" validate:"max=190"`
	City           string `json:"city" validate:"required,max=120"`
	State          string `json:"state" validate:"max=120"`
	PostCode       string `json:"postcode" validate:"max=32"`
	Country        string `json:"country" validate:"required,len=2"`
	PhoneNumber    string `json:"phone_number" validate:"required,max=40"`
	TaxID          string `json:"tax_id" validate:"max=64"`
	TaxOffice      string `json:"tax_office" validate:"max=120"`
	IsCompany      bool   `json:"is_company"`
	Language       string `json:"language" validate:"max=8"`
	MarketingOptIn bool   `json:"marketing_opt_in"`
}

// UpdateProfile applies a customer's own profile changes.
func (h *Handler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req profileUpdate
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}

	client, err := h.svc.Clients.Update(r.Context(), clientID, map[string]any{
		"first_name": req.FirstName, "last_name": req.LastName,
		"company_name": req.CompanyName, "address1": req.Address1, "address2": req.Address2,
		"city": req.City, "state": req.State, "postcode": req.PostCode,
		"country": req.Country, "phone_number": req.PhoneNumber,
		"tax_id": req.TaxID, "tax_office": req.TaxOffice, "is_company": req.IsCompany,
		"language": req.Language, "marketing_opt_in": req.MarketingOptIn,
	})
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, client)
}

// passwordChange carries a self-service password change.
type passwordChange struct {
	CurrentPassword string `json:"current_password" validate:"required"`
	NewPassword     string `json:"new_password" validate:"required,min=8,max=128"`
	ConfirmPassword string `json:"confirm_password" validate:"required,eqfield=NewPassword"`
}

// ChangePassword updates the signed-in user's password.
func (h *Handler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	actor := handlers.Actor(r)
	var req passwordChange
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.Clients.ChangePassword(r.Context(), actor.ID,
		req.CurrentPassword, req.NewPassword); err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Message(w, "Şifreniz güncellendi. Diğer oturumlarınız kapatıldı.")
}

// Setup2FA generates a TOTP secret and its QR code for enrolment.
func (h *Handler) Setup2FA(w http.ResponseWriter, r *http.Request) {
	actor := handlers.Actor(r)

	var user models.User
	if err := h.svc.DB.WithContext(r.Context()).First(&user, actor.ID).Error; err != nil {
		httpx.Error(w, r, httpx.NotFound("Kullanıcı bulunamadı"))
		return
	}
	if user.TwoFactor {
		httpx.Error(w, r, httpx.BadRequest("İki adımlı doğrulama zaten etkin"))
		return
	}

	setup, err := auth.GenerateTwoFactor(
		h.svc.Settings.GetOr(r.Context(), services.SetCompanyName, h.cfg.App.Name), user.Email)
	if err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}

	// The secret is stored encrypted but stays inactive until it is confirmed
	// with a valid code, so a failed enrolment cannot lock the user out.
	enc, err := h.svc.Cipher.Encrypt(setup.Secret)
	if err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	if err := h.svc.DB.WithContext(r.Context()).Model(&user).Updates(map[string]any{
		"two_factor_secret": enc,
		"recovery_codes":    models.StringList(setup.RecoveryCodes),
	}).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.OK(w, setup)
}

// Confirm2FA activates two factor authentication after verifying a code.
func (h *Handler) Confirm2FA(w http.ResponseWriter, r *http.Request) {
	actor := handlers.Actor(r)
	var req struct {
		Code string `json:"code" validate:"required,len=6"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}

	var user models.User
	if err := h.svc.DB.WithContext(r.Context()).First(&user, actor.ID).Error; err != nil {
		httpx.Error(w, r, httpx.NotFound("Kullanıcı bulunamadı"))
		return
	}
	if !auth.VerifyTOTP(h.svc.Cipher.MustDecrypt(user.TwoFactorSecret), req.Code) {
		httpx.Error(w, r, httpx.BadRequest("Doğrulama kodu geçersiz"))
		return
	}
	if err := h.svc.DB.WithContext(r.Context()).Model(&user).
		Update("two_factor", true).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	h.svc.Activity.Recordf(r.Context(), "client.2fa_enabled", "user", user.ID,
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

	var user models.User
	if err := h.svc.DB.WithContext(r.Context()).First(&user, actor.ID).Error; err != nil {
		httpx.Error(w, r, httpx.NotFound("Kullanıcı bulunamadı"))
		return
	}
	if !auth.VerifyPassword(user.PasswordHash, req.Password) {
		httpx.Error(w, r, httpx.Unauthorized("Şifre hatalı"))
		return
	}
	if err := h.svc.DB.WithContext(r.Context()).Model(&user).Updates(map[string]any{
		"two_factor": false, "two_factor_secret": "", "recovery_codes": models.StringList{},
	}).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	h.svc.Activity.Recordf(r.Context(), "client.2fa_disabled", "user", user.ID,
		"İki adımlı doğrulama kapatıldı")
	httpx.Message(w, "İki adımlı doğrulama kapatıldı")
}

// Contacts lists a client's additional contacts.
func (h *Handler) Contacts(w http.ResponseWriter, r *http.Request) {
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var contacts []models.Contact
	if err := h.svc.DB.WithContext(r.Context()).
		Where("client_id = ?", clientID).Order("id asc").Find(&contacts).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.OK(w, contacts)
}

// contactInput is a contact create or update payload.
type contactInput struct {
	FirstName    string `json:"first_name" validate:"required,max=120"`
	LastName     string `json:"last_name" validate:"required,max=120"`
	CompanyName  string `json:"company_name" validate:"max=180"`
	Email        string `json:"email" validate:"required,email,max=190"`
	Address1     string `json:"address1" validate:"max=190"`
	Address2     string `json:"address2" validate:"max=190"`
	City         string `json:"city" validate:"max=120"`
	State        string `json:"state" validate:"max=120"`
	PostCode     string `json:"postcode" validate:"max=32"`
	Country      string `json:"country" validate:"max=2"`
	PhoneNumber  string `json:"phone_number" validate:"max=40"`
	Type         string `json:"type" validate:"omitempty,oneof=general billing technical admin"`
	EmailGeneral bool   `json:"email_general"`
	EmailInvoice bool   `json:"email_invoice"`
	EmailSupport bool   `json:"email_support"`
	EmailProduct bool   `json:"email_product"`
	EmailDomain  bool   `json:"email_domain"`
}

// CreateContact adds a contact to the client account.
func (h *Handler) CreateContact(w http.ResponseWriter, r *http.Request) {
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req contactInput
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}

	contact := models.Contact{
		ClientID: clientID, FirstName: req.FirstName, LastName: req.LastName,
		CompanyName: req.CompanyName, Email: req.Email, Address1: req.Address1,
		Address2: req.Address2, City: req.City, State: req.State, PostCode: req.PostCode,
		Country: req.Country, PhoneNumber: req.PhoneNumber, Type: defaultStr(req.Type, "general"),
		EmailGeneral: req.EmailGeneral, EmailInvoice: req.EmailInvoice,
		EmailSupport: req.EmailSupport, EmailProduct: req.EmailProduct, EmailDomain: req.EmailDomain,
	}
	if err := h.svc.DB.WithContext(r.Context()).Create(&contact).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.Created(w, contact)
}

// UpdateContact edits a contact belonging to the client.
func (h *Handler) UpdateContact(w http.ResponseWriter, r *http.Request) {
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req contactInput
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}

	res := h.svc.DB.WithContext(r.Context()).Model(&models.Contact{}).
		Where("id = ? AND client_id = ?", id, clientID).
		Updates(map[string]any{
			"first_name": req.FirstName, "last_name": req.LastName,
			"company_name": req.CompanyName, "email": req.Email,
			"address1": req.Address1, "address2": req.Address2, "city": req.City,
			"state": req.State, "postcode": req.PostCode, "country": req.Country,
			"phone_number": req.PhoneNumber, "type": defaultStr(req.Type, "general"),
			"email_general": req.EmailGeneral, "email_invoice": req.EmailInvoice,
			"email_support": req.EmailSupport, "email_product": req.EmailProduct,
			"email_domain": req.EmailDomain,
		})
	if res.Error != nil {
		httpx.Error(w, r, httpx.Internal(res.Error))
		return
	}
	if res.RowsAffected == 0 {
		httpx.Error(w, r, httpx.NotFound("İletişim kaydı bulunamadı"))
		return
	}
	httpx.Message(w, "İletişim kaydı güncellendi")
}

// DeleteContact removes a contact.
func (h *Handler) DeleteContact(w http.ResponseWriter, r *http.Request) {
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	res := h.svc.DB.WithContext(r.Context()).
		Where("id = ? AND client_id = ?", id, clientID).Delete(&models.Contact{})
	if res.Error != nil {
		httpx.Error(w, r, httpx.Internal(res.Error))
		return
	}
	if res.RowsAffected == 0 {
		httpx.Error(w, r, httpx.NotFound("İletişim kaydı bulunamadı"))
		return
	}
	httpx.NoContent(w)
}

// Emails returns the messages the platform sent to this client.
func (h *Handler) Emails(w http.ResponseWriter, r *http.Request) {
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	page := httpx.ParsePage(r)

	q := h.svc.DB.WithContext(r.Context()).Model(&models.EmailLog{}).Where("client_id = ?", clientID)
	var total int64
	q.Count(&total)

	var out []models.EmailLog
	if err := q.Order("date desc").Limit(page.Limit()).Offset(page.Offset()).
		Find(&out).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.List(w, out, httpx.NewMeta(page, total))
}

// Affiliate returns the client's referral programme summary.
func (h *Handler) Affiliate(w http.ResponseWriter, r *http.Request) {
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	stats, err := h.svc.Affiliates.Stats(r.Context(), clientID)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}

	var commissions []models.AffiliateCommission
	h.svc.DB.WithContext(r.Context()).
		Where("affiliate_id = ?", stats.Affiliate.ID).
		Order("date desc").Limit(50).Find(&commissions)

	var withdrawals []models.AffiliateWithdrawal
	h.svc.DB.WithContext(r.Context()).
		Where("affiliate_id = ?", stats.Affiliate.ID).
		Order("date desc").Limit(20).Find(&withdrawals)

	httpx.OK(w, map[string]any{
		"stats": stats, "commissions": commissions, "withdrawals": withdrawals,
	})
}

// ActivateAffiliate enrols the client in the referral programme.
func (h *Handler) ActivateAffiliate(w http.ResponseWriter, r *http.Request) {
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	affiliate, err := h.svc.Affiliates.Activate(r.Context(), clientID)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Created(w, affiliate)
}

// RequestWithdrawal submits an affiliate payout request.
func (h *Handler) RequestWithdrawal(w http.ResponseWriter, r *http.Request) {
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		Amount  models.Money   `json:"amount" validate:"required"`
		Method  string         `json:"method" validate:"required,max=64"`
		Details map[string]any `json:"details"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}

	var affiliate models.Affiliate
	if err := h.svc.DB.WithContext(r.Context()).
		Where("client_id = ?", clientID).First(&affiliate).Error; err != nil {
		httpx.Error(w, r, httpx.NotFound("Ortaklık hesabınız bulunmuyor"))
		return
	}

	withdrawal, err := h.svc.Affiliates.RequestWithdrawal(r.Context(),
		affiliate.ID, req.Amount, req.Method, req.Details)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Created(w, withdrawal)
}

// Notifications lists the client's in-app messages.
func (h *Handler) Notifications(w http.ResponseWriter, r *http.Request) {
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var out []models.Notification
	if err := h.svc.DB.WithContext(r.Context()).
		Where("client_id = ?", clientID).
		Order("created_at desc").Limit(50).Find(&out).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.OK(w, out)
}

// MarkNotificationsRead marks the client's notifications as read.
func (h *Handler) MarkNotificationsRead(w http.ResponseWriter, r *http.Request) {
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	now := time.Now()
	if err := h.svc.DB.WithContext(r.Context()).Model(&models.Notification{}).
		Where("client_id = ? AND read_at IS NULL", clientID).
		Update("read_at", now).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.NoContent(w)
}

func defaultStr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

// SecurityQuestions lists the questions a customer may choose from.
func (h *Handler) SecurityQuestions(w http.ResponseWriter, r *http.Request) {
	var rows []models.ListEntry
	h.svc.DB.WithContext(r.Context()).Where("kind = ? AND active = ?", "security_question", true).
		Order("sort_order asc, id asc").Find(&rows)
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		out = append(out, map[string]any{"id": row.ID, "question": row.Value})
	}
	var user models.User
	current := uint(0)
	if h.svc.DB.WithContext(r.Context()).First(&user, handlers.Actor(r).ID).Error == nil {
		current = user.SecurityQuestionID
	}
	httpx.OK(w, map[string]any{"questions": out, "current": current})
}

// SetSecurityQuestion stores the customer's chosen question and answer.
func (h *Handler) SetSecurityQuestion(w http.ResponseWriter, r *http.Request) {
	var req struct {
		QuestionID uint   `json:"question_id"`
		Answer     string `json:"answer" validate:"max=255"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.Clients.SetSecurityQuestion(r.Context(), handlers.Actor(r).ID, req.QuestionID, req.Answer); err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Message(w, "Güvenlik sorusu kaydedildi")
}
