package services

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
)

// MarketingService sends bulk announcements to a filtered set of clients,
// the Smart CP counterpart of the WHMCS mass mailer.
type MarketingService struct{ c *Container }

// AudienceFilter narrows which clients a campaign reaches.
type AudienceFilter struct {
	Status     string `json:"status"`
	GroupID    uint   `json:"group_id"`
	Country    string `json:"country"`
	ProductID  uint   `json:"product_id"`
	HasActive  bool   `json:"has_active_services"`
	HasOverdue bool   `json:"has_overdue_invoices"`
	// OptedInOnly restricts the send to clients who accepted marketing e-mail,
	// which is what consent rules require for anything promotional.
	OptedInOnly bool `json:"opted_in_only"`
}

// CampaignInput is a bulk send request.
type CampaignInput struct {
	Subject  string         `json:"subject" validate:"required,max=255"`
	Body     string         `json:"body" validate:"required"`
	Filter   AudienceFilter `json:"filter"`
	TestOnly bool           `json:"test_only"`
	TestTo   string         `json:"test_to" validate:"omitempty,email"`
}

// CampaignResult reports what a send did.
type CampaignResult struct {
	Recipients int      `json:"recipients"`
	Sent       int      `json:"sent"`
	Failed     int      `json:"failed"`
	Errors     []string `json:"errors,omitempty"`
	Preview    bool     `json:"preview"`
}

// audience builds the recipient query from a filter.
func (s *MarketingService) audience(ctx context.Context, filter AudienceFilter) ([]models.Client, error) {
	query := s.c.DB.WithContext(ctx).Model(&models.Client{})

	if filter.Status != "" {
		query = query.Where("clients.status = ?", filter.Status)
	} else {
		// A campaign never reaches closed accounts by accident.
		query = query.Where("clients.status = ?", models.ClientActive)
	}
	if filter.GroupID > 0 {
		query = query.Where("clients.group_id = ?", filter.GroupID)
	}
	if filter.Country != "" {
		query = query.Where("clients.country = ?", strings.ToUpper(filter.Country))
	}
	if filter.OptedInOnly {
		query = query.Where("clients.marketing_opt_in = ?", true)
	}
	if filter.ProductID > 0 {
		query = query.Where(`EXISTS (SELECT 1 FROM services
			WHERE services.client_id = clients.id AND services.product_id = ?
			AND services.status = ?)`, filter.ProductID, models.SvcActive)
	}
	if filter.HasActive {
		query = query.Where(`EXISTS (SELECT 1 FROM services
			WHERE services.client_id = clients.id AND services.status = ?)`, models.SvcActive)
	}
	if filter.HasOverdue {
		query = query.Where(`EXISTS (SELECT 1 FROM invoices
			WHERE invoices.client_id = clients.id AND invoices.status = ? AND invoices.due_date < ?)`,
			models.InvoiceUnpaid, s.c.Today())
	}

	var clients []models.Client
	if err := query.Order("clients.id asc").Find(&clients).Error; err != nil {
		return nil, httpx.Internal(err)
	}
	return clients, nil
}

// Count reports how many clients a filter would reach.
func (s *MarketingService) Count(ctx context.Context, filter AudienceFilter) (int, error) {
	clients, err := s.audience(ctx, filter)
	if err != nil {
		return 0, err
	}
	return len(clients), nil
}

// Send delivers a campaign. A test send goes to one address only.
func (s *MarketingService) Send(ctx context.Context, in CampaignInput) (*CampaignResult, error) {
	result := &CampaignResult{}

	if in.TestOnly {
		if in.TestTo == "" {
			return nil, httpx.BadRequest("Test için bir e-posta adresi girin")
		}
		vars := map[string]any{
			"client_name": "Örnek Müşteri", "client_first_name": "Örnek",
			"client_email": in.TestTo, "company_name": s.c.Settings.GetOr(ctx, SetCompanyName, "Smart CP"),
		}
		subject, err := s.c.Mail.Render(in.Subject, vars)
		if err != nil {
			return nil, httpx.BadRequest("Konu şablonu hatalı: " + err.Error())
		}
		body, err := s.c.Mail.Render(in.Body, vars)
		if err != nil {
			return nil, httpx.BadRequest("İçerik şablonu hatalı: " + err.Error())
		}
		if err := s.c.Mail.Send(ctx, Message{
			To: []string{in.TestTo}, Subject: subject, HTMLBody: body, Template: "campaign_test",
		}); err != nil {
			return nil, httpx.BadRequest("Test gönderilemedi: " + err.Error())
		}
		result.Recipients, result.Sent, result.Preview = 1, 1, true
		return result, nil
	}

	clients, err := s.audience(ctx, in.Filter)
	if err != nil {
		return nil, err
	}
	result.Recipients = len(clients)
	if len(clients) == 0 {
		return result, nil
	}

	// The send runs in the background: thousands of messages must not hold an
	// HTTP request open.
	go s.deliver(context.WithoutCancel(ctx), in, clients)

	s.c.Activity.Recordf(ctx, "marketing.campaign", "campaign", 0,
		"Toplu e-posta gönderimi başlatıldı: %d alıcı", len(clients))
	return result, nil
}

func (s *MarketingService) deliver(ctx context.Context, in CampaignInput, clients []models.Client) {
	sent, failed := 0, 0

	for _, client := range clients {
		vars := map[string]any{
			"client_name":       client.DisplayName(),
			"client_first_name": client.FirstName,
			"client_last_name":  client.LastName,
			"client_email":      client.Email,
			"client_company":    client.CompanyName,
			"company_name":      s.c.Settings.GetOr(ctx, SetCompanyName, "Smart CP"),
			"client_url":        s.c.Cfg.App.ClientURL,
		}

		subject, err := s.c.Mail.Render(in.Subject, vars)
		if err != nil {
			failed++
			continue
		}
		body, err := s.c.Mail.Render(in.Body, vars)
		if err != nil {
			failed++
			continue
		}

		if err := s.c.Mail.Send(ctx, Message{
			To: []string{client.Email}, Subject: subject, HTMLBody: body,
			ClientID: client.ID, Template: "campaign",
		}); err != nil {
			failed++
		} else {
			sent++
		}

		// A short pause keeps the outbound queue inside typical SMTP limits.
		time.Sleep(120 * time.Millisecond)
	}

	s.c.Log.Info("toplu e-posta tamamlandı",
		"sent", sent, "failed", failed, "total", len(clients))

	s.c.Notify.Admin(ctx, 0, "Toplu e-posta tamamlandı",
		fmt.Sprintf("%d gönderildi, %d başarısız (toplam %d alıcı).", sent, failed, len(clients)),
		"info", "")
}
