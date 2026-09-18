package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"github.com/smartcp/smartcp/internal/auth"
	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
)

// ClientService manages customer accounts, their logins and their balances.
type ClientService struct{ c *Container }

// RegisterInput is the payload of a client area sign-up.
type RegisterInput struct {
	Email          string            `json:"email" validate:"required,email,max=190"`
	Password       string            `json:"password" validate:"required,min=8,max=128"`
	FirstName      string            `json:"first_name" validate:"required,max=120"`
	LastName       string            `json:"last_name" validate:"required,max=120"`
	CompanyName    string            `json:"company_name" validate:"max=180"`
	Address1       string            `json:"address1" validate:"required,max=190"`
	Address2       string            `json:"address2" validate:"max=190"`
	City           string            `json:"city" validate:"required,max=120"`
	State          string            `json:"state" validate:"max=120"`
	PostCode       string            `json:"postcode" validate:"max=32"`
	Country        string            `json:"country" validate:"required,len=2"`
	PhoneNumber    string            `json:"phone_number" validate:"required,max=40"`
	TaxID          string            `json:"tax_id" validate:"max=64"`
	TaxOffice      string            `json:"tax_office" validate:"max=120"`
	IsCompany      bool              `json:"is_company"`
	Currency       string            `json:"currency" validate:"max=3"`
	MarketingOptIn bool              `json:"marketing_opt_in"`
	CustomFields   map[string]string `json:"custom_fields"`
	AffiliateCode  string            `json:"affiliate_code" validate:"max=32"`
	IPAddress      string            `json:"-"`
}

// Register creates a login and its owning client account.
func (s *ClientService) Register(ctx context.Context, in RegisterInput) (*models.Client, error) {
	if !s.c.Settings.Bool(ctx, SetClientRegOpen, true) {
		return nil, httpx.Forbidden("Yeni kayıtlar şu anda kapalıdır")
	}

	email := strings.ToLower(strings.TrimSpace(in.Email))
	if s.c.Lists.EmailBanned(ctx, email) {
		return nil, httpx.Forbidden("Bu e-posta adresi veya alan adı ile kayıt olunamaz")
	}
	var existing int64
	if err := s.c.DB.WithContext(ctx).Model(&models.User{}).
		Where("email = ?", email).Count(&existing).Error; err != nil {
		return nil, httpx.FromDB(err)
	}
	if existing > 0 {
		return nil, httpx.Conflict("Bu e-posta adresi ile kayıtlı bir hesap zaten var")
	}

	hash, err := auth.HashPassword(in.Password, s.c.Cfg.Auth.BcryptCost)
	if err != nil {
		return nil, httpx.Unprocessable("Şifre politikaya uymuyor",
			map[string]string{"password": err.Error()})
	}

	currency := s.c.Pricing.CurrencyOrDefault(ctx, in.Currency)
	requireVerify := s.c.Settings.Bool(ctx, SetClientEmailVerify, true)
	now := time.Now()

	user := models.User{
		Email:             email,
		FirstName:         in.FirstName,
		LastName:          in.LastName,
		PasswordHash:      hash,
		Language:          s.c.Cfg.App.Locale,
		EmailVerified:     !requireVerify,
		PasswordChangedAt: &now,
	}
	if requireVerify {
		user.VerifyToken = auth.RandomToken(48)
	}

	client := models.Client{
		FirstName:      in.FirstName,
		LastName:       in.LastName,
		CompanyName:    in.CompanyName,
		Email:          email,
		Address1:       in.Address1,
		Address2:       in.Address2,
		City:           in.City,
		State:          in.State,
		PostCode:       in.PostCode,
		Country:        strings.ToUpper(in.Country),
		PhoneNumber:    in.PhoneNumber,
		TaxID:          in.TaxID,
		TaxOffice:      in.TaxOffice,
		IsCompany:      in.IsCompany,
		Currency:       currency.Code,
		CurrencyID:     currency.ID,
		Credit:         decimal.Zero,
		Status:         models.ClientActive,
		Language:       s.c.Cfg.App.Locale,
		MarketingOptIn: in.MarketingOptIn,
		IPAddress:      in.IPAddress,
	}
	if in.CustomFields != nil {
		fields := models.JSONMap{}
		for k, v := range in.CustomFields {
			fields[k] = v
		}
		client.CustomFields = fields
	}

	err = s.c.Tx(ctx, func(tx *gorm.DB) error {
		if err := tx.Create(&user).Error; err != nil {
			return err
		}
		client.UserID = user.ID
		client.ClientNumber = fmt.Sprintf("M%06d", user.ID)

		// Referral attribution happens at sign-up, before any order exists.
		if in.AffiliateCode != "" {
			var aff models.Affiliate
			if err := tx.Where("code = ? AND active = ?", in.AffiliateCode, true).
				First(&aff).Error; err == nil {
				client.AffiliateID = &aff.ID
			}
		}
		return tx.Create(&client).Error
	})
	if err != nil {
		return nil, httpx.FromDB(err)
	}

	s.c.Activity.Record(ctx, Entry{
		Action: "client.register", Entity: "client", EntityID: client.ID,
		ClientID: client.ID, Description: "Yeni müşteri kaydı: " + client.Email,
	})

	if requireVerify {
		go s.c.Mail.SendTemplate(context.WithoutCancel(ctx), "client_email_verify", client.ID, map[string]any{
			"client_name": client.FullName(),
			"verify_url":  s.c.Cfg.App.ClientURL + "/verify?token=" + user.VerifyToken,
		})
	} else {
		go s.c.Mail.SendTemplate(context.WithoutCancel(ctx), "client_welcome", client.ID, map[string]any{
			"client_name": client.FullName(),
			"login_url":   s.c.Cfg.App.ClientURL + "/login",
		})
	}

	return &client, nil
}

// Get loads a client by id.
func (s *ClientService) Get(ctx context.Context, id uint) (*models.Client, error) {
	var client models.Client
	err := s.c.DB.WithContext(ctx).Preload("Group").Preload("User").First(&client, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, httpx.NotFound("Müşteri bulunamadı")
	}
	if err != nil {
		return nil, httpx.FromDB(err)
	}
	return &client, nil
}

// List returns a filtered, paginated page of clients.
func (s *ClientService) List(ctx context.Context, page httpx.Page) ([]models.Client, int64, error) {
	q := s.c.DB.WithContext(ctx).Model(&models.Client{})

	if page.Search != "" {
		term := httpx.LikeTerm(page.Search)
		q = q.Where(`email LIKE ? OR first_name LIKE ? OR last_name LIKE ?
			OR company_name LIKE ? OR client_number LIKE ? OR phone_number LIKE ?`,
			term, term, term, term, term, term)
	}
	if status := page.Filter("status"); status != "" {
		q = q.Where("status = ?", status)
	}
	if group := page.Filter("group_id"); group != "" {
		q = q.Where("group_id = ?", group)
	}
	if country := page.Filter("country"); country != "" {
		q = q.Where("country = ?", strings.ToUpper(country))
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, httpx.FromDB(err)
	}

	var out []models.Client
	err := q.Preload("Group").
		Order(page.OrderBy("id", "created_at", "email", "last_name", "company_name", "status", "credit")).
		Limit(page.Limit()).Offset(page.Offset()).
		Find(&out).Error
	if err != nil {
		return nil, 0, httpx.FromDB(err)
	}
	return out, total, nil
}

// Update applies a partial change set to a client account.
func (s *ClientService) Update(ctx context.Context, id uint, updates map[string]any) (*models.Client, error) {
	client, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	before := *client

	// Only fields staff may edit are accepted; anything else is dropped.
	allowed := map[string]bool{
		"first_name": true, "last_name": true, "company_name": true, "email": true,
		"address1": true, "address2": true, "city": true, "state": true, "postcode": true,
		"country": true, "phone_number": true, "tax_id": true, "tax_office": true,
		"is_company": true, "einvoice_user": true, "status": true, "group_id": true,
		"notes": true, "language": true, "late_fee_exempt": true, "tax_exempt": true,
		"override_due_notices": true, "separate_invoices": true, "disable_auto_cc": true,
		"marketing_opt_in": true, "currency_id": true, "custom_fields": true,
		"default_gateway_id": true,
	}
	clean := map[string]any{}
	for key, value := range updates {
		if allowed[key] {
			clean[key] = value
		}
	}
	if len(clean) == 0 {
		return client, nil
	}

	if err := s.c.DB.WithContext(ctx).Model(client).Updates(clean).Error; err != nil {
		return nil, httpx.FromDB(err)
	}

	updated, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	s.c.Activity.Record(ctx, Entry{
		Action: "client.update", Entity: "client", EntityID: id, ClientID: id,
		Description: "Müşteri bilgileri güncellendi",
		Changes:     Diff(before, *updated),
	})
	return updated, nil
}

// AddCredit moves a client's account balance and records the movement.
// A negative amount withdraws credit.
func (s *ClientService) AddCredit(ctx context.Context, clientID uint, amount models.Money, description string) (models.Money, error) {
	if amount.IsZero() {
		return decimal.Zero, httpx.BadRequest("Kredi tutarı sıfır olamaz")
	}

	var balance models.Money
	err := s.c.Tx(ctx, func(tx *gorm.DB) error {
		var client models.Client
		if err := tx.First(&client, clientID).Error; err != nil {
			return err
		}
		newBalance := client.Credit.Add(amount)
		if newBalance.IsNegative() {
			return httpx.BadRequest("Müşterinin bakiyesi bu işlem için yetersiz")
		}
		if err := tx.Model(&client).Update("credit", newBalance).Error; err != nil {
			return err
		}
		entry := models.Credit{
			ClientID:    clientID,
			Date:        time.Now(),
			Description: description,
			Amount:      amount,
			AdminID:     actorAdminID(ctx),
		}
		if err := tx.Create(&entry).Error; err != nil {
			return err
		}
		balance = newBalance
		return nil
	})
	if err != nil {
		var apiErr *httpx.APIError
		if errors.As(err, &apiErr) {
			return decimal.Zero, apiErr
		}
		return decimal.Zero, httpx.FromDB(err)
	}

	s.c.Activity.Recordf(ctx, "client.credit", "client", clientID,
		"Bakiye hareketi: %s (%s)", amount.StringFixed(2), description)
	return balance, nil
}

// ChangePassword updates a login's password and revokes every other session.
func (s *ClientService) ChangePassword(ctx context.Context, userID uint, current, next string) error {
	var user models.User
	if err := s.c.DB.WithContext(ctx).First(&user, userID).Error; err != nil {
		return httpx.NotFound("Kullanıcı bulunamadı")
	}
	if current != "" && !auth.VerifyPassword(user.PasswordHash, current) {
		return httpx.Unauthorized("Mevcut şifre hatalı")
	}

	hash, err := auth.HashPassword(next, s.c.Cfg.Auth.BcryptCost)
	if err != nil {
		return httpx.Unprocessable("Şifre politikaya uymuyor", map[string]string{"password": err.Error()})
	}

	now := time.Now()
	if err := s.c.DB.WithContext(ctx).Model(&user).Updates(map[string]any{
		"password_hash":       hash,
		"password_changed_at": now,
		"reset_token":         "",
		"reset_expires":       nil,
	}).Error; err != nil {
		return httpx.FromDB(err)
	}

	if err := s.c.Auth.RevokeAll(ctx, auth.ScopeClient, userID); err != nil {
		s.c.Log.Warn("oturumlar iptal edilemedi", "user_id", userID, "error", err)
	}
	s.c.Activity.Recordf(ctx, "client.password_change", "user", userID, "Şifre değiştirildi")
	return nil
}

// ErrSecurityQuestion is returned by RequestPasswordReset when the account
// has a security question and the answer is missing or wrong. The question
// text rides along so the form can ask it.
type ErrSecurityQuestion struct{ Question string }

func (e *ErrSecurityQuestion) Error() string { return "güvenlik sorusu yanıtı gerekli" }

// normaliseAnswer makes a security answer forgiving of case and spacing.
func normaliseAnswer(answer string) string {
	return strings.ToLower(strings.Join(strings.Fields(answer), " "))
}

// SetSecurityQuestion stores a user's question and hashed answer, or clears
// them when the question id is zero.
func (s *ClientService) SetSecurityQuestion(ctx context.Context, userID, questionID uint, answer string) error {
	updates := map[string]any{"security_question_id": 0, "security_answer_hash": ""}
	if questionID > 0 {
		var question models.ListEntry
		if err := s.c.DB.WithContext(ctx).Where("id = ? AND kind = ? AND active = ?",
			questionID, "security_question", true).First(&question).Error; err != nil {
			return httpx.BadRequest("Güvenlik sorusu bulunamadı")
		}
		if strings.TrimSpace(answer) == "" {
			return httpx.BadRequest("Güvenlik sorusunun yanıtı boş olamaz")
		}
		hash, err := auth.HashPassword(normaliseAnswer(answer), s.c.Cfg.Auth.BcryptCost)
		if err != nil {
			return httpx.FromDB(err)
		}
		updates["security_question_id"], updates["security_answer_hash"] = questionID, hash
	}
	if err := s.c.DB.WithContext(ctx).Model(&models.User{}).Where("id = ?", userID).Updates(updates).Error; err != nil {
		return httpx.FromDB(err)
	}
	return nil
}

// RequestPasswordReset issues a reset token and mails the link.
// It never reveals whether the address exists.
func (s *ClientService) RequestPasswordReset(ctx context.Context, email, answer string) error {
	var user models.User
	err := s.c.DB.WithContext(ctx).Where("email = ?", strings.ToLower(strings.TrimSpace(email))).
		First(&user).Error
	if err != nil {
		return nil
	}

	// A security question, when set, stands between a stolen mailbox and the
	// account; the answer is checked like a password.
	if user.SecurityQuestionID > 0 && user.SecurityAnswerHash != "" {
		var question models.ListEntry
		if s.c.DB.WithContext(ctx).First(&question, user.SecurityQuestionID).Error == nil {
			if answer == "" || !auth.VerifyPassword(user.SecurityAnswerHash, normaliseAnswer(answer)) {
				return &ErrSecurityQuestion{Question: question.Value}
			}
		}
	}

	token := auth.RandomToken(48)
	expires := time.Now().Add(2 * time.Hour)
	if err := s.c.DB.WithContext(ctx).Model(&user).Updates(map[string]any{
		"reset_token": token, "reset_expires": expires,
	}).Error; err != nil {
		return httpx.FromDB(err)
	}

	client, _ := s.byUser(ctx, user.ID)
	clientID := uint(0)
	if client != nil {
		clientID = client.ID
	}
	go s.c.Mail.SendTemplate(context.WithoutCancel(ctx), "password_reset", clientID, map[string]any{
		"client_name": user.FullName(),
		"reset_url":   s.c.Cfg.App.ClientURL + "/reset-password?token=" + token,
		"expires_at":  expires.Format("02.01.2006 15:04"),
	})
	return nil
}

// ResetPassword consumes a reset token and sets a new password.
func (s *ClientService) ResetPassword(ctx context.Context, token, next string) error {
	var user models.User
	err := s.c.DB.WithContext(ctx).Where("reset_token = ?", token).First(&user).Error
	if err != nil {
		return httpx.BadRequest("Sıfırlama bağlantısı geçersiz")
	}
	if user.ResetExpires == nil || user.ResetExpires.Before(time.Now()) {
		return httpx.BadRequest("Sıfırlama bağlantısının süresi dolmuş")
	}
	return s.ChangePassword(ctx, user.ID, "", next)
}

// VerifyEmail consumes an e-mail verification token.
func (s *ClientService) VerifyEmail(ctx context.Context, token string) error {
	var user models.User
	if err := s.c.DB.WithContext(ctx).Where("verify_token = ?", token).First(&user).Error; err != nil {
		return httpx.BadRequest("Doğrulama bağlantısı geçersiz")
	}
	if err := s.c.DB.WithContext(ctx).Model(&user).Updates(map[string]any{
		"email_verified": true, "verify_token": "",
	}).Error; err != nil {
		return httpx.FromDB(err)
	}
	s.c.Activity.Recordf(ctx, "client.email_verified", "user", user.ID, "E-posta doğrulandı")
	return nil
}

// Summary is the client area dashboard payload.
type Summary struct {
	Client         *models.Client `json:"client"`
	ActiveServices int64          `json:"active_services"`
	ActiveDomains  int64          `json:"active_domains"`
	UnpaidInvoices int64          `json:"unpaid_invoices"`
	UnpaidTotal    models.Money   `json:"unpaid_total"`
	OpenTickets    int64          `json:"open_tickets"`
	Credit         models.Money   `json:"credit"`
	DueSoon        int64          `json:"due_soon"`
}

// Summary builds the client area dashboard figures in one pass.
func (s *ClientService) Summary(ctx context.Context, clientID uint) (*Summary, error) {
	client, err := s.Get(ctx, clientID)
	if err != nil {
		return nil, err
	}
	db := s.c.DB.WithContext(ctx)
	out := &Summary{Client: client, Credit: client.Credit, UnpaidTotal: decimal.Zero}

	db.Model(&models.Service{}).Where("client_id = ? AND status = ?", clientID, models.SvcActive).Count(&out.ActiveServices)
	db.Model(&models.Domain{}).Where("client_id = ? AND status = ?", clientID, models.DomainActive).Count(&out.ActiveDomains)
	db.Model(&models.Invoice{}).Where("client_id = ? AND status = ?", clientID, models.InvoiceUnpaid).Count(&out.UnpaidInvoices)
	db.Model(&models.Ticket{}).Where("client_id = ? AND status <> ?", clientID, models.TicketClosed).Count(&out.OpenTickets)

	var totals struct{ Total decimal.Decimal }
	db.Model(&models.Invoice{}).
		Select("COALESCE(SUM(total - amount_paid), 0) AS total").
		Where("client_id = ? AND status = ?", clientID, models.InvoiceUnpaid).
		Scan(&totals)
	out.UnpaidTotal = totals.Total

	horizon := time.Now().AddDate(0, 0, 30)
	db.Model(&models.Service{}).
		Where("client_id = ? AND status = ? AND next_due_date <= ?", clientID, models.SvcActive, horizon).
		Count(&out.DueSoon)

	return out, nil
}

func (s *ClientService) byUser(ctx context.Context, userID uint) (*models.Client, error) {
	var client models.Client
	if err := s.c.DB.WithContext(ctx).Where("user_id = ?", userID).First(&client).Error; err != nil {
		return nil, err
	}
	return &client, nil
}

// actorAdminID returns the staff id acting on the request, or 0.
func actorAdminID(ctx context.Context) uint {
	if a := auth.FromContext(ctx); a != nil {
		return a.AdminID()
	}
	return 0
}
