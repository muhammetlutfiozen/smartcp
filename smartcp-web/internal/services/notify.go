package services

import (
	"context"
	"errors"
	"fmt"
	"html"
	"sort"
	"strings"
	"time"

	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/modules"
)

// NotifyService fans platform events out to the configured notification
// providers and to the in-app notification centre.
type NotifyService struct{ c *Container }

// Event names every notification rule can subscribe to.
const (
	EventOrderPlaced       = "order.placed"
	EventOrderPending      = "order.pending"
	EventOrderFraud        = "order.fraud"
	EventInvoicePaid       = "invoice.paid"
	EventInvoiceOverdue    = "invoice.overdue"
	EventPaymentFailed     = "payment.failed"
	EventTicketOpened      = "ticket.opened"
	EventTicketReplied     = "ticket.replied"
	EventServiceCreated    = "service.created"
	EventServiceSuspended  = "service.suspended"
	EventServiceTerminated = "service.terminated"
	EventProvisionFailed   = "service.provision_failed"
	EventDomainExpiring    = "domain.expiring"
	EventServerDown        = "server.down"
	EventCancellation      = "service.cancellation_requested"
)

// EventCatalog lists every event with a Turkish label for the rules editor.
func EventCatalog() []map[string]string {
	return []map[string]string{
		{"key": EventOrderPlaced, "label": "Yeni sipariş alındı"},
		{"key": EventOrderPending, "label": "Sipariş onay bekliyor"},
		{"key": EventOrderFraud, "label": "Sipariş dolandırıcılık şüphesi"},
		{"key": EventInvoicePaid, "label": "Fatura ödendi"},
		{"key": EventInvoiceOverdue, "label": "Fatura gecikti"},
		{"key": EventPaymentFailed, "label": "Otomatik tahsilat başarısız"},
		{"key": EventTicketOpened, "label": "Yeni destek talebi"},
		{"key": EventTicketReplied, "label": "Destek talebine yanıt"},
		{"key": EventServiceCreated, "label": "Hizmet oluşturuldu"},
		{"key": EventServiceSuspended, "label": "Hizmet askıya alındı"},
		{"key": EventServiceTerminated, "label": "Hizmet sonlandırıldı"},
		{"key": EventProvisionFailed, "label": "Sağlama işlemi başarısız"},
		{"key": EventDomainExpiring, "label": "Alan adı süresi doluyor"},
		{"key": EventServerDown, "label": "Sunucuya erişilemiyor"},
		{"key": EventCancellation, "label": "İptal talebi oluşturuldu"},
	}
}

// EmailProvider is the host's own channel. It is not a registered module: it
// sends through the platform mailer to the rule's recipients, which is what an
// operator expects the default "E-posta" choice in the rules editor to do.
const EmailProvider = "email"

// bulkEvents fire once per record from a nightly job. They go to the external
// channels a rule names, but not to the staff bell one by one: a hundred
// overdue invoices would bury everything else there. The job posts a single
// summary instead.
var bulkEvents = map[string]bool{
	EventInvoiceOverdue: true,
	EventDomainExpiring: true,
}

// Dispatch delivers an event to every matching, active notification rule and
// posts it to the staff notification centre. Delivery runs synchronously but
// never returns an error to the caller: a failing chat webhook must not abort
// a business operation.
func (s *NotifyService) Dispatch(ctx context.Context, event string, n modules.Notification) {
	if !bulkEvents[event] {
		s.Admin(ctx, 0, n.Title, n.Message, string(n.Level), n.URL)
	}

	var rules []models.NotificationRule
	if err := s.c.DB.WithContext(ctx).
		Where("event_type = ? AND active = ?", event, true).Find(&rules).Error; err != nil {
		s.c.Log.Warn("bildirim kuralları okunamadı", "event", event, "error", err)
		return
	}

	for _, rule := range rules {
		if !s.matches(rule, n) {
			continue
		}
		payload := n
		if len(rule.Recipients) > 0 {
			payload.Recipients = rule.Recipients
		}

		if rule.Provider == EmailProvider {
			if err := s.sendEmail(ctx, rule, payload); err != nil {
				s.c.Log.Warn("bildirim e-postası gönderilemedi", "event", event, "error", err.Error())
			}
			continue
		}

		provider, err := s.c.Registry.Notification(rule.Provider)
		if err != nil {
			s.c.Log.Warn("bildirim sağlayıcısı bulunamadı", "provider", rule.Provider)
			continue
		}
		params, ok := s.providerParams(ctx, rule)
		if !ok {
			// The module is switched off; the rule waits until it is back.
			continue
		}
		cfg := modules.NotificationConfig{Provider: rule.Provider, Params: params}
		if err := provider.Send(ctx, cfg, payload); err != nil {
			s.c.Log.Warn("bildirim gönderilemedi",
				"provider", rule.Provider, "event", event, "error", err.Error())
		}
	}
}

// providerParams resolves the settings a rule's provider runs with: the module
// configuration from the Modules page, with anything set on the rule itself on
// top. Credentials live on the module — the rules editor never asks for a
// webhook URL — so a rule with no settings of its own must still work. A
// configured module that the operator switched off silences its rules.
func (s *NotifyService) providerParams(ctx context.Context, rule models.NotificationRule) (modules.Params, bool) {
	base := modules.Params{}
	var module models.AddonModule
	if err := s.c.DB.WithContext(ctx).Where("module = ?", rule.Provider).First(&module).Error; err == nil {
		if !module.Active {
			return nil, false
		}
		base = modules.Params(s.c.Cipher.DecryptMap(module.Settings))
	}
	return base.Merge(modules.Params(s.c.Cipher.DecryptMap(rule.Settings))), true
}

// sendEmail delivers a notification through the platform mailer. With no
// recipients on the rule it goes to every active staff member, so a rule
// created with the editor's defaults is never a silent no-op.
func (s *NotifyService) sendEmail(ctx context.Context, rule models.NotificationRule, n modules.Notification) error {
	to := make([]string, 0, len(n.Recipients))
	for _, address := range n.Recipients {
		if trimmed := strings.TrimSpace(address); strings.Contains(trimmed, "@") {
			to = append(to, trimmed)
		}
	}
	if len(to) == 0 {
		var admins []models.Admin
		s.c.DB.WithContext(ctx).Where("active = ?", true).Find(&admins)
		for _, admin := range admins {
			if admin.Email != "" {
				to = append(to, admin.Email)
			}
		}
	}
	if len(to) == 0 {
		return errors.New("alıcı yok")
	}

	var body strings.Builder
	body.WriteString(`<div style="font-family:system-ui,-apple-system,Segoe UI,sans-serif;color:#0f172a">`)
	fmt.Fprintf(&body, "<h2 style=\"margin:0 0 8px\">%s</h2>", html.EscapeString(n.Title))
	fmt.Fprintf(&body, "<p style=\"margin:0 0 12px;white-space:pre-line\">%s</p>",
		html.EscapeString(n.Message))
	if len(n.Attributes) > 0 {
		keys := make([]string, 0, len(n.Attributes))
		for key := range n.Attributes {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		body.WriteString(`<table cellpadding="6" cellspacing="0" style="border-collapse:collapse">`)
		for _, key := range keys {
			fmt.Fprintf(&body,
				"<tr><td style=\"color:#64748b;border-bottom:1px solid #e2e8f0\">%s</td>"+
					"<td style=\"border-bottom:1px solid #e2e8f0\">%s</td></tr>",
				html.EscapeString(key), html.EscapeString(n.Attributes[key]))
		}
		body.WriteString("</table>")
	}
	if n.URL != "" {
		fmt.Fprintf(&body, "<p style=\"margin-top:16px\"><a href=\"%s\">Panelde aç</a></p>",
			html.EscapeString(n.URL))
	}
	body.WriteString("</div>")

	return s.c.Mail.Send(ctx, Message{
		To: to, Subject: "[Smart CP] " + n.Title, HTMLBody: body.String(),
		Template: "notification:" + rule.EventType,
	})
}

// matches evaluates a rule's optional conditions against the notification.
func (s *NotifyService) matches(rule models.NotificationRule, n modules.Notification) bool {
	if len(rule.Conditions) == 0 {
		return true
	}
	for key, want := range rule.Conditions {
		got, present := n.Attributes[key]
		if !present {
			return false
		}
		switch expected := want.(type) {
		case string:
			if !strings.EqualFold(strings.TrimSpace(expected), strings.TrimSpace(got)) {
				return false
			}
		case []any:
			found := false
			for _, item := range expected {
				if strings.EqualFold(strings.TrimSpace(toStr(item)), strings.TrimSpace(got)) {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
	}
	return true
}

// Admin posts an in-app notification to one staff member, or to all when
// adminID is zero.
func (s *NotifyService) Admin(ctx context.Context, adminID uint, title, message, level, link string) {
	if adminID > 0 {
		s.create(ctx, models.Notification{
			AdminID: adminID, Title: title, Message: message, Level: level, Link: link,
		})
		return
	}
	var admins []models.Admin
	if err := s.c.DB.WithContext(ctx).Where("active = ?", true).Find(&admins).Error; err != nil {
		return
	}
	for _, a := range admins {
		s.create(ctx, models.Notification{
			AdminID: a.ID, Title: title, Message: message, Level: level, Link: link,
		})
	}
}

// Client posts an in-app notification to a customer.
func (s *NotifyService) Client(ctx context.Context, clientID uint, title, message, level, link string) {
	s.create(ctx, models.Notification{
		ClientID: clientID, Title: title, Message: message, Level: level, Link: link,
	})
}

func (s *NotifyService) create(ctx context.Context, n models.Notification) {
	if n.Level == "" {
		n.Level = "info"
	}
	if err := s.c.DB.WithContext(ctx).Create(&n).Error; err != nil {
		s.c.Log.Warn("bildirim oluşturulamadı", "error", err)
	}
}

// Unread lists the unread notifications of a staff member.
func (s *NotifyService) Unread(ctx context.Context, adminID uint, limit int) ([]models.Notification, error) {
	var out []models.Notification
	err := s.c.DB.WithContext(ctx).
		Where("admin_id = ? AND read_at IS NULL", adminID).
		Order("created_at desc").Limit(limit).Find(&out).Error
	return out, err
}

// MarkRead marks notifications as read.
func (s *NotifyService) MarkRead(ctx context.Context, adminID uint, ids []uint) error {
	now := time.Now()
	q := s.c.DB.WithContext(ctx).Model(&models.Notification{}).Where("admin_id = ?", adminID)
	if len(ids) > 0 {
		q = q.Where("id IN ?", ids)
	}
	return q.Update("read_at", now).Error
}

func toStr(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
