package services

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/modules"
)

// AddonModuleService runs the addon modules: it hands each one its stored
// configuration, a private record store and the handful of host capabilities
// it is allowed to use, then routes admin actions to it.
//
// This is separate from AddonService, which sells product addons to clients.
type AddonModuleService struct{ c *Container }

// AddonPageView is one admin screen an active addon contributes.
type AddonPageView struct {
	Module      string `json:"module"`
	DisplayName string `json:"display_name"`
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Icon        string `json:"icon"`
	Permission  string `json:"permission,omitempty"`
}

// Pages lists the screens every configured and active addon contributes, in a
// stable order so the navigation does not shuffle between requests.
func (s *AddonModuleService) Pages(ctx context.Context) []AddonPageView {
	out := []AddonPageView{}
	for _, meta := range s.c.Registry.List(modules.KindAddon) {
		if !s.isActive(ctx, meta.Name) {
			continue
		}
		mod, err := s.c.Registry.Addon(meta.Name)
		if err != nil {
			continue
		}
		for _, page := range mod.Pages() {
			out = append(out, AddonPageView{
				Module: meta.Name, DisplayName: meta.DisplayName,
				Slug: page.Slug, Title: page.Title, Icon: page.Icon,
				Permission: page.Permission,
			})
		}
	}
	return out
}

// PageFor returns the page definition behind a slug, which the HTTP layer uses
// to apply the page's own permission before invoking an action.
func (s *AddonModuleService) PageFor(ctx context.Context, module, slug string) (AddonPageView, bool) {
	for _, page := range s.Pages(ctx) {
		if page.Module == module && page.Slug == slug {
			return page, true
		}
	}
	return AddonPageView{}, false
}

// Invoke runs one addon action. The addon must be configured and active: an
// operator who disabled it should not keep a working back door to it.
func (s *AddonModuleService) Invoke(
	ctx context.Context, module, action string, payload map[string]any,
) (any, error) {
	mod, err := s.c.Registry.Addon(module)
	if err != nil {
		return nil, httpx.NotFound("Eklenti bulunamadı: " + module)
	}
	if !s.isActive(ctx, module) {
		return nil, httpx.BadRequest("Eklenti etkin değil: " + module)
	}

	result, err := mod.Handle(ctx, s.Config(ctx, module), action, payload)
	if err != nil {
		return nil, addonError(err)
	}
	return result, nil
}

// Config assembles what an addon needs to run.
func (s *AddonModuleService) Config(ctx context.Context, module string) modules.AddonConfig {
	return modules.AddonConfig{
		Module: module,
		Params: modules.Params(s.settings(ctx, module)),
		Store:  &addonStore{c: s.c, module: module},
		Host:   &addonHost{c: s.c},
	}
}

// Activate runs an addon's first-time setup. It is called when an operator
// enables the module, and is safe to repeat.
func (s *AddonModuleService) Activate(ctx context.Context, module string) error {
	mod, err := s.c.Registry.Addon(module)
	if err != nil {
		return nil // not an addon; nothing to do
	}
	if err := mod.Activate(ctx, s.Config(ctx, module)); err != nil {
		return httpx.BadRequest("Eklenti etkinleştirilemedi: " + err.Error())
	}
	return nil
}

// Deactivate reverses Activate. A failure is logged rather than blocking the
// operator: they asked for the module to stop, and it has.
func (s *AddonModuleService) Deactivate(ctx context.Context, module string) {
	mod, err := s.c.Registry.Addon(module)
	if err != nil {
		return
	}
	if err := mod.Deactivate(ctx, s.Config(ctx, module)); err != nil {
		s.c.Log.Warn("eklenti devre dışı bırakılırken hata", "module", module, "error", err)
	}
}

// RunCron gives every active addon that asks for it a turn on the schedule.
func (s *AddonModuleService) RunCron(ctx context.Context) (int, error) {
	var ran int
	var failed []string
	for _, meta := range s.c.Registry.List(modules.KindAddon) {
		if !s.isActive(ctx, meta.Name) {
			continue
		}
		mod, err := s.c.Registry.Addon(meta.Name)
		if err != nil {
			continue
		}
		cronAware, ok := mod.(modules.CronAware)
		if !ok {
			continue
		}
		if err := cronAware.RunCron(ctx, s.Config(ctx, meta.Name)); err != nil {
			// One misbehaving addon must not stop the others.
			s.c.Log.Warn("eklenti görevi başarısız", "module", meta.Name, "error", err)
			failed = append(failed, meta.Name)
			continue
		}
		ran++
	}
	if len(failed) > 0 {
		return ran, errors.New("başarısız eklentiler: " + strings.Join(failed, ", "))
	}
	return ran, nil
}

func (s *AddonModuleService) isActive(ctx context.Context, module string) bool {
	var row models.AddonModule
	if err := s.c.DB.WithContext(ctx).Where("module = ?", module).First(&row).Error; err != nil {
		return false
	}
	return row.Active
}

func (s *AddonModuleService) settings(ctx context.Context, module string) map[string]any {
	var row models.AddonModule
	if err := s.c.DB.WithContext(ctx).Where("module = ?", module).First(&row).Error; err != nil {
		return map[string]any{}
	}
	return s.c.Cipher.DecryptMap(row.Settings)
}

// addonError turns an addon's plain error into a client-safe API error. An
// addon reports a caller mistake with plain text; nothing it returns should
// surface as an unexplained 500.
func addonError(err error) error {
	var apiErr *httpx.APIError
	if errors.As(err, &apiErr) {
		return err
	}
	return httpx.BadRequest(err.Error())
}

// ---------------------------------------------------------------- the store

// addonKey builds the lookup for one record. It is a map rather than raw SQL
// because "key" is a reserved word, and GORM quotes map keys for the dialect
// in use — a backtick would work on SQLite and MySQL but break on PostgreSQL.
func addonKey(module, collection, key string) map[string]any {
	return map[string]any{"module": module, "collection": collection, "key": key}
}

// addonStore is the GORM-backed modules.AddonStore, scoped to one addon.
type addonStore struct {
	c      *Container
	module string
}

func (s *addonStore) Put(ctx context.Context, collection, key string, data map[string]any) error {
	if strings.TrimSpace(key) == "" {
		return errors.New("kayıt anahtarı boş olamaz")
	}
	var row models.AddonRecord
	err := s.c.DB.WithContext(ctx).
		Where(addonKey(s.module, collection, key)).
		First(&row).Error

	row.Module, row.Collection, row.Key = s.module, collection, key
	row.Data = models.JSONMap(data)

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return s.c.DB.WithContext(ctx).Create(&row).Error
	}
	if err != nil {
		return err
	}
	return s.c.DB.WithContext(ctx).Save(&row).Error
}

func (s *addonStore) Get(ctx context.Context, collection, key string) (modules.AddonRecord, bool, error) {
	var row models.AddonRecord
	err := s.c.DB.WithContext(ctx).
		Where(addonKey(s.module, collection, key)).
		First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return modules.AddonRecord{}, false, nil
	}
	if err != nil {
		return modules.AddonRecord{}, false, err
	}
	return toAddonRecord(row), true, nil
}

func (s *addonStore) List(ctx context.Context, collection string) ([]modules.AddonRecord, error) {
	var rows []models.AddonRecord
	if err := s.c.DB.WithContext(ctx).
		Where("module = ? AND collection = ?", s.module, collection).
		Order("created_at asc, id asc").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]modules.AddonRecord, 0, len(rows))
	for _, row := range rows {
		out = append(out, toAddonRecord(row))
	}
	return out, nil
}

func (s *addonStore) Delete(ctx context.Context, collection, key string) error {
	return s.c.DB.WithContext(ctx).
		Where(addonKey(s.module, collection, key)).
		Delete(&models.AddonRecord{}).Error
}

func toAddonRecord(row models.AddonRecord) modules.AddonRecord {
	return modules.AddonRecord{
		Key:       row.Key,
		Data:      map[string]any(row.Data),
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
}

// ----------------------------------------------------------------- the host

// addonHost gives addons mail delivery and platform metrics without handing
// them the database.
type addonHost struct{ c *Container }

func (h *addonHost) SendMail(ctx context.Context, to []string, subject, htmlBody string) error {
	clean := make([]string, 0, len(to))
	for _, address := range to {
		if trimmed := strings.TrimSpace(address); trimmed != "" {
			clean = append(clean, trimmed)
		}
	}
	if len(clean) == 0 {
		return errors.New("alıcı adresi yok")
	}
	return h.c.Mail.Send(ctx, Message{To: clean, Subject: subject, HTMLBody: htmlBody})
}

func (h *addonHost) Now() time.Time { return h.c.Now() }

func (h *addonHost) Money(amount decimal.Decimal) string {
	return h.c.Pricing.Format(amount, h.c.Pricing.Default(context.Background()))
}

// Invoice raises an invoice for a client from an addon's plain lines. The
// addon supplies descriptions and amounts; tax, credit and numbering stay with
// the billing service.
func (h *addonHost) Invoice(
	ctx context.Context, clientID uint, lines []modules.InvoiceLine, notes string,
) (uint, string, error) {
	items := make([]LineInput, 0, len(lines))
	for _, line := range lines {
		quantity := line.Quantity
		if quantity <= 0 {
			quantity = 1
		}
		items = append(items, LineInput{
			Type: "other", Description: line.Description,
			Quantity: quantity, UnitAmount: line.Amount, Taxed: true,
		})
	}
	if len(items) == 0 {
		return 0, "", errors.New("faturalanacak kalem yok")
	}

	invoice, err := h.c.Invoices.Create(ctx, CreateInput{
		ClientID: clientID, Items: items, Notes: notes, SendEmail: true,
	})
	if err != nil {
		return 0, "", err
	}
	return invoice.ID, invoice.Number, nil
}

func (h *addonHost) Metrics(ctx context.Context, from, to time.Time) (modules.Metrics, error) {
	db := h.c.DB.WithContext(ctx)
	out := modules.Metrics{
		From:     from,
		To:       to,
		Currency: h.c.Pricing.Default(ctx).Code,
		Revenue:  h.c.Reports.sumTransactions(ctx, from, to),
		MRR:      h.c.Reports.MRR(ctx),
	}

	var refunds struct{ Total decimal.Decimal }
	db.Model(&models.Transaction{}).Select("COALESCE(SUM(amount), 0) AS total").
		Where("date >= ? AND date < ? AND amount < 0", from, to).Scan(&refunds)
	out.Refunds = refunds.Total.Abs()

	var outstanding struct{ Total decimal.Decimal }
	db.Model(&models.Invoice{}).Select("COALESCE(SUM(total - amount_paid), 0) AS total").
		Where("status = ?", models.InvoiceUnpaid).Scan(&outstanding)
	out.Outstanding = outstanding.Total

	db.Model(&models.Client{}).Where("created_at >= ? AND created_at < ?", from, to).
		Count(&out.NewClients)
	db.Model(&models.Order{}).Where("date >= ? AND date < ?", from, to).Count(&out.NewOrders)
	db.Model(&models.Invoice{}).
		Where("status = ? AND date_paid >= ? AND date_paid < ?", models.InvoicePaid, from, to).
		Count(&out.PaidInvoices)
	db.Model(&models.Invoice{}).Where("status = ?", models.InvoiceUnpaid).Count(&out.UnpaidInvoices)
	db.Model(&models.Ticket{}).Where("status <> ?", models.TicketClosed).Count(&out.OpenTickets)
	db.Model(&models.Ticket{}).
		Where("status = ? AND last_reply >= ? AND last_reply < ?", models.TicketClosed, from, to).
		Count(&out.ClosedTickets)
	db.Model(&models.Service{}).Where("status = ?", models.SvcActive).Count(&out.ActiveServices)
	db.Model(&models.Service{}).Where("reg_date >= ? AND reg_date < ?", from, to).
		Count(&out.Signups)

	return out, nil
}
