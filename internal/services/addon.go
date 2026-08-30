package services

import (
	"context"
	"fmt"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
)

// AddonService sells and manages the optional extras attached to a service:
// extra disk, dedicated IPs, backup plans and similar.
type AddonService struct{ c *Container }

// AddonOffer is an addon prepared for the client area, priced for one service.
type AddonOffer struct {
	Addon     models.Addon        `json:"addon"`
	Cycle     models.BillingCycle `json:"cycle"`
	Setup     models.Money        `json:"setup"`
	Recurring models.Money        `json:"recurring"`
	Currency  string              `json:"currency"`
	Owned     bool                `json:"owned"`
}

// Available lists the addons a service may buy, excluding ones already active.
func (s *AddonService) Available(ctx context.Context, serviceID uint) ([]AddonOffer, error) {
	var service models.Service
	if err := s.c.DB.WithContext(ctx).First(&service, serviceID).Error; err != nil {
		return nil, httpx.NotFound("Hizmet bulunamadı")
	}
	client, err := s.c.Clients.Get(ctx, service.ClientID)
	if err != nil {
		return nil, err
	}
	currency := s.c.Pricing.ClientCurrency(ctx, client)

	var addons []models.Addon
	if err := s.c.DB.WithContext(ctx).
		Where("retired = ? AND show_on_order = ?", false, true).
		Order("name asc").Find(&addons).Error; err != nil {
		return nil, httpx.Internal(err)
	}

	// Anything already bought for this service is marked, not hidden, so the
	// customer can see what they have.
	var existing []models.ServiceAddon
	s.c.DB.WithContext(ctx).
		Where("service_id = ? AND status IN ?", serviceID,
			[]models.ServiceStatus{models.SvcActive, models.SvcPending}).
		Find(&existing)
	owned := make(map[uint]bool, len(existing))
	for _, item := range existing {
		owned[item.AddonID] = true
	}

	productID := fmt.Sprint(service.ProductID)
	out := make([]AddonOffer, 0, len(addons))
	for _, addon := range addons {
		// An addon restricted to certain products only shows on those.
		if len(addon.ProductIDs) > 0 && !addon.ProductIDs.Contains(productID) {
			continue
		}

		setup, recurring := s.price(ctx, addon, addon.BillingCycle, currency)
		out = append(out, AddonOffer{
			Addon: addon, Cycle: addon.BillingCycle,
			Setup: setup, Recurring: recurring,
			Currency: currency.Code, Owned: owned[addon.ID],
		})
	}
	return out, nil
}

// price reads an addon's price row for a currency and cycle.
func (s *AddonService) price(ctx context.Context, addon models.Addon, cycle models.BillingCycle, currency models.Currency) (setup, recurring models.Money) {
	var row models.ProductPrice
	err := s.c.DB.WithContext(ctx).
		Where("rel_type = ? AND product_id = ? AND currency_id = ?", "addon", addon.ID, currency.ID).
		First(&row).Error
	if err != nil {
		return decimal.Zero, decimal.Zero
	}
	recurringPrice, setupFee, ok := row.For(cycle)
	if !ok {
		return decimal.Zero, decimal.Zero
	}
	return setupFee, recurringPrice
}

// Purchase orders an addon for a service and raises its invoice.
func (s *AddonService) Purchase(ctx context.Context, serviceID, addonID uint, paymentMethod string) (*models.ServiceAddon, *models.Invoice, error) {
	var service models.Service
	if err := s.c.DB.WithContext(ctx).First(&service, serviceID).Error; err != nil {
		return nil, nil, httpx.NotFound("Hizmet bulunamadı")
	}
	if service.Status != models.SvcActive {
		return nil, nil, httpx.BadRequest("Ek hizmet yalnızca aktif hizmetlere eklenebilir")
	}

	var addon models.Addon
	if err := s.c.DB.WithContext(ctx).First(&addon, addonID).Error; err != nil {
		return nil, nil, httpx.NotFound("Ek hizmet bulunamadı")
	}
	if addon.Retired {
		return nil, nil, httpx.BadRequest("Bu ek hizmet artık satılmıyor")
	}

	var duplicate int64
	s.c.DB.WithContext(ctx).Model(&models.ServiceAddon{}).
		Where("service_id = ? AND addon_id = ? AND status IN ?", serviceID, addonID,
			[]models.ServiceStatus{models.SvcActive, models.SvcPending}).Count(&duplicate)
	if duplicate > 0 {
		return nil, nil, httpx.Conflict("Bu ek hizmet zaten eklenmiş")
	}

	client, err := s.c.Clients.Get(ctx, service.ClientID)
	if err != nil {
		return nil, nil, err
	}
	currency := s.c.Pricing.ClientCurrency(ctx, client)
	setup, recurring := s.price(ctx, addon, addon.BillingCycle, currency)

	now := s.c.Today()
	nextDue := addon.BillingCycle.Next(now)

	record := models.ServiceAddon{
		ClientID: service.ClientID, ServiceID: service.ID, AddonID: addon.ID,
		Name: addon.Name, Status: models.SvcPending,
		Setup: setup, Recurring: recurring, BillingCycle: addon.BillingCycle,
		RegDate: &now, NextDueDate: &nextDue, NextInvoiceDate: &nextDue,
	}
	if err := s.c.DB.WithContext(ctx).Create(&record).Error; err != nil {
		return nil, nil, httpx.Internal(err)
	}

	invoice, err := s.c.Invoices.Create(ctx, CreateInput{
		ClientID: service.ClientID,
		Items: []LineInput{{
			Type: "addon", RelID: record.ID,
			Description: fmt.Sprintf("%s — %s (%s)", addon.Name, service.Domain, addon.BillingCycle.Label()),
			Quantity:    1, UnitAmount: setup.Add(recurring), Taxed: addon.Taxed,
		}},
		PaymentMethod: paymentMethod, ApplyCredit: true, SendEmail: true,
	})
	if err != nil {
		return nil, nil, err
	}

	s.c.Activity.Recordf(ctx, "addon.purchase", "service_addon", record.ID,
		"Ek hizmet sipariş edildi: %s (%s)", addon.Name, service.Domain)

	// Credit may already have settled the invoice, which activates the addon.
	if refreshed, err := s.c.Invoices.Get(ctx, invoice.ID); err == nil &&
		refreshed.Status == models.InvoicePaid {
		if actErr := s.Activate(ctx, record.ID); actErr != nil {
			s.c.Log.Warn("ek hizmet aktifleştirilemedi", "error", actErr)
		}
		invoice = refreshed
	}
	return &record, invoice, nil
}

// Activate turns a paid addon on, running its module when it has one.
func (s *AddonService) Activate(ctx context.Context, serviceAddonID uint) error {
	var record models.ServiceAddon
	if err := s.c.DB.WithContext(ctx).First(&record, serviceAddonID).Error; err != nil {
		return httpx.NotFound("Ek hizmet kaydı bulunamadı")
	}
	if record.Status == models.SvcActive {
		return nil
	}

	if err := s.c.DB.WithContext(ctx).Model(&record).
		Update("status", models.SvcActive).Error; err != nil {
		return httpx.Internal(err)
	}

	s.c.Activity.Recordf(ctx, "addon.activate", "service_addon", record.ID,
		"Ek hizmet aktifleştirildi: %s", record.Name)

	go s.c.Mail.SendTemplate(context.WithoutCancel(ctx), "addon_activated", record.ClientID,
		map[string]any{"addon_name": record.Name})
	return nil
}

// Cancel terminates an addon.
func (s *AddonService) Cancel(ctx context.Context, serviceAddonID uint) error {
	now := time.Now()
	res := s.c.DB.WithContext(ctx).Model(&models.ServiceAddon{}).
		Where("id = ?", serviceAddonID).
		Updates(map[string]any{
			"status": models.SvcTerminated, "termination_date": now,
		})
	if res.Error != nil {
		return httpx.Internal(res.Error)
	}
	if res.RowsAffected == 0 {
		return httpx.NotFound("Ek hizmet kaydı bulunamadı")
	}
	s.c.Activity.Recordf(ctx, "addon.cancel", "service_addon", serviceAddonID,
		"Ek hizmet iptal edildi")
	return nil
}

// ForService lists the addons attached to a service.
func (s *AddonService) ForService(ctx context.Context, serviceID uint) ([]models.ServiceAddon, error) {
	var out []models.ServiceAddon
	if err := s.c.DB.WithContext(ctx).
		Where("service_id = ?", serviceID).Order("id asc").Find(&out).Error; err != nil {
		return nil, httpx.Internal(err)
	}
	return out, nil
}

// AssignManual attaches an addon to a service without charging for it, which
// staff use for goodwill extras and migrated records.
func (s *AddonService) AssignManual(ctx context.Context, serviceID, addonID uint) (*models.ServiceAddon, error) {
	var service models.Service
	if err := s.c.DB.WithContext(ctx).First(&service, serviceID).Error; err != nil {
		return nil, httpx.NotFound("Hizmet bulunamadı")
	}
	var addon models.Addon
	if err := s.c.DB.WithContext(ctx).First(&addon, addonID).Error; err != nil {
		return nil, httpx.NotFound("Ek hizmet bulunamadı")
	}

	now := s.c.Today()
	nextDue := addon.BillingCycle.Next(now)
	record := models.ServiceAddon{
		ClientID: service.ClientID, ServiceID: service.ID, AddonID: addon.ID,
		Name: addon.Name, Status: models.SvcActive, BillingCycle: addon.BillingCycle,
		RegDate: &now, NextDueDate: &nextDue, NextInvoiceDate: &nextDue,
		Notes: "Yönetici tarafından eklendi",
	}
	if err := s.c.DB.WithContext(ctx).Create(&record).Error; err != nil {
		return nil, httpx.Internal(err)
	}
	s.c.Activity.Recordf(ctx, "addon.assign", "service_addon", record.ID,
		"Ek hizmet elle atandı: %s", addon.Name)
	return &record, nil
}

// ensure the transaction helper stays referenced for future addon workflows.
var _ = func(tx *gorm.DB) {}
