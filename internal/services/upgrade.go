package services

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
)

// UpgradeService moves a service between products or billing cycles, charging
// the customer only for the difference over the remaining term.
type UpgradeService struct{ c *Container }

// UpgradeQuote is the priced result of a proposed change.
type UpgradeQuote struct {
	ServiceID      uint   `json:"service_id"`
	CurrentProduct string `json:"current_product"`
	// NewProductID lets the client panel apply the option it was offered.
	NewProductID uint                `json:"new_product_id"`
	NewProduct   string              `json:"new_product"`
	CurrentCycle models.BillingCycle `json:"current_cycle"`
	NewCycle     models.BillingCycle `json:"new_cycle"`

	DaysRemaining int          `json:"days_remaining"`
	DaysInTerm    int          `json:"days_in_term"`
	UnusedCredit  models.Money `json:"unused_credit"`
	NewTermCharge models.Money `json:"new_term_charge"`
	SetupFee      models.Money `json:"setup_fee"`
	AmountDue     models.Money `json:"amount_due"`
	Currency      string       `json:"currency"`
	IsDowngrade   bool         `json:"is_downgrade"`
	// NextDueDate is where the service's billing period will land.
	NextDueDate time.Time `json:"next_due_date"`
}

// UpgradeInput describes a requested change.
type UpgradeInput struct {
	ServiceID     uint                `json:"-"`
	NewProductID  uint                `json:"product_id"`
	NewCycle      models.BillingCycle `json:"billing_cycle"`
	ConfigOptions map[uint]string     `json:"config_options"`
	PaymentMethod string              `json:"payment_method" validate:"max=64"`
}

// Quote prices a proposed upgrade or downgrade without changing anything.
//
// The unused portion of the current term is credited pro rata and set against
// the new product's charge, which is how WHMCS bills upgrades.
func (s *UpgradeService) Quote(ctx context.Context, in UpgradeInput) (*UpgradeQuote, error) {
	var service models.Service
	if err := s.c.DB.WithContext(ctx).Preload("Product").First(&service, in.ServiceID).Error; err != nil {
		return nil, httpx.NotFound("Hizmet bulunamadı")
	}
	if service.Status != models.SvcActive && service.Status != models.SvcSuspended {
		return nil, httpx.BadRequest("Sadece aktif hizmetler yükseltilebilir")
	}

	client, err := s.c.Clients.Get(ctx, service.ClientID)
	if err != nil {
		return nil, err
	}
	currency := s.c.Pricing.ClientCurrency(ctx, client)

	newProduct, err := s.c.Products.Get(ctx, in.NewProductID)
	if err != nil {
		return nil, err
	}
	if newProduct.Retired {
		return nil, httpx.BadRequest("Bu ürüne yükseltme yapılamaz")
	}

	newCycle := in.NewCycle
	if newCycle == "" {
		newCycle = service.BillingCycle
	}

	// Price the target configuration.
	target, err := s.c.Products.Quote(ctx, newProduct.ID, newCycle, currency, in.ConfigOptions, 1)
	if err != nil {
		return nil, err
	}

	quote := &UpgradeQuote{
		ServiceID:     service.ID,
		NewProductID:  newProduct.ID,
		NewProduct:    newProduct.Name,
		CurrentCycle:  service.BillingCycle,
		NewCycle:      newCycle,
		NewTermCharge: target.Recurring,
		SetupFee:      target.Setup,
		Currency:      currency.Code,
		UnusedCredit:  decimal.Zero,
	}
	if service.Product != nil {
		quote.CurrentProduct = service.Product.Name
	}

	// Credit the unused days of the current term.
	now := s.c.Today()
	termDays := service.BillingCycle.Months() * 30
	if termDays == 0 {
		termDays = 30
	}
	quote.DaysInTerm = termDays

	if service.NextDueDate != nil && service.NextDueDate.After(now) {
		remaining := int(service.NextDueDate.Sub(now).Hours() / 24)
		if remaining > termDays {
			remaining = termDays
		}
		quote.DaysRemaining = remaining

		if remaining > 0 && service.Recurring.IsPositive() {
			quote.UnusedCredit = service.Recurring.
				Mul(decimal.NewFromInt(int64(remaining))).
				Div(decimal.NewFromInt(int64(termDays))).
				Round(2)
		}
	}

	due := quote.NewTermCharge.Add(quote.SetupFee).Sub(quote.UnusedCredit)
	if due.IsNegative() {
		// A downgrade never produces a negative invoice; the surplus stays as
		// account credit instead.
		quote.IsDowngrade = true
		quote.AmountDue = decimal.Zero
	} else {
		quote.AmountDue = due.Round(2)
	}
	quote.NextDueDate = newCycle.Next(now)
	return quote, nil
}

// Apply creates the upgrade order and its invoice. The change itself is
// applied once the invoice is paid, or immediately when nothing is due.
func (s *UpgradeService) Apply(ctx context.Context, in UpgradeInput) (*models.Order, *models.Invoice, error) {
	quote, err := s.Quote(ctx, in)
	if err != nil {
		return nil, nil, err
	}

	var service models.Service
	if err := s.c.DB.WithContext(ctx).First(&service, in.ServiceID).Error; err != nil {
		return nil, nil, httpx.NotFound("Hizmet bulunamadı")
	}
	currency := s.c.Pricing.CurrencyOrDefault(ctx, quote.Currency)

	order := models.Order{
		ClientID:      service.ClientID,
		Status:        models.OrderPending,
		Date:          time.Now(),
		PaymentMethod: in.PaymentMethod,
		Amount:        quote.AmountDue,
		Currency:      currency.Code,
		CurrencyID:    currency.ID,
		Notes:         fmt.Sprintf("Yükseltme: %s → %s", quote.CurrentProduct, quote.NewProduct),
	}

	var invoice *models.Invoice
	err = s.c.Tx(ctx, func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&models.Order{}).Unscoped().Count(&count).Error; err != nil {
			return err
		}
		order.Number = fmt.Sprintf("SIP-%06d", count+1)
		if err := tx.Create(&order).Error; err != nil {
			return err
		}

		item := models.OrderItem{
			OrderID:      order.ID,
			ClientID:     service.ClientID,
			Type:         models.ItemUpgrade,
			ProductID:    in.NewProductID,
			ServiceID:    service.ID,
			Domain:       service.Domain,
			Description:  order.Notes,
			BillingCycle: quote.NewCycle,
			Quantity:     1,
			Recurring:    quote.NewTermCharge,
			Setup:        quote.SetupFee,
			Amount:       quote.AmountDue,
			Status:       "pending",
		}
		if in.ConfigOptions != nil {
			options := models.JSONMap{}
			for id, value := range in.ConfigOptions {
				options[strconv.FormatUint(uint64(id), 10)] = value
			}
			item.ConfigOptions = options
		}
		return tx.Create(&item).Error
	})
	if err != nil {
		return nil, nil, httpx.Internal(err)
	}

	// A zero-cost change needs no invoice at all.
	if !quote.AmountDue.IsPositive() {
		if err := s.applyChange(ctx, service.ID, in, quote); err != nil {
			return nil, nil, err
		}
		s.c.DB.WithContext(ctx).Model(&order).Update("status", models.OrderActive)

		// A downgrade's surplus becomes account credit.
		surplus := quote.UnusedCredit.Sub(quote.NewTermCharge).Sub(quote.SetupFee)
		if surplus.IsPositive() {
			if _, err := s.c.Clients.AddCredit(ctx, service.ClientID, surplus,
				"Paket düşürme farkı: "+quote.CurrentProduct+" → "+quote.NewProduct); err != nil {
				s.c.Log.Warn("düşürme farkı bakiyeye eklenemedi", "error", err)
			}
		}
		return &order, nil, nil
	}

	lines := []LineInput{{
		Type:        "upgrade",
		RelID:       service.ID,
		Description: order.Notes + " (" + quote.NewCycle.Label() + ")",
		Quantity:    1,
		UnitAmount:  quote.AmountDue,
		Taxed:       true,
	}}

	invoice, err = s.c.Invoices.Create(ctx, CreateInput{
		ClientID:      service.ClientID,
		Items:         lines,
		PaymentMethod: in.PaymentMethod,
		ApplyCredit:   true,
		SendEmail:     true,
	})
	if err != nil {
		return nil, nil, err
	}
	if err := s.c.DB.WithContext(ctx).Model(&order).
		Update("invoice_id", invoice.ID).Error; err != nil {
		return nil, nil, httpx.Internal(err)
	}
	order.InvoiceID = invoice.ID

	s.c.Activity.Recordf(ctx, "service.upgrade_requested", "service", service.ID,
		"Yükseltme talebi: %s → %s", quote.CurrentProduct, quote.NewProduct)

	// Credit may already have settled the invoice.
	refreshed, err := s.c.Invoices.Get(ctx, invoice.ID)
	if err == nil && refreshed.Status == models.InvoicePaid {
		invoice = refreshed
	}
	return &order, invoice, nil
}

// Complete applies a paid upgrade to the service and its remote account.
func (s *UpgradeService) Complete(ctx context.Context, serviceID, newProductID uint, cycle models.BillingCycle) error {
	in := UpgradeInput{ServiceID: serviceID, NewProductID: newProductID, NewCycle: cycle}
	quote, err := s.Quote(ctx, in)
	if err != nil {
		// The service may already carry the new product; treat that as done.
		return nil
	}
	return s.applyChange(ctx, serviceID, in, quote)
}

// applyChange writes the new product onto the service and asks the module to
// move the remote account onto the new package.
func (s *UpgradeService) applyChange(ctx context.Context, serviceID uint, in UpgradeInput, quote *UpgradeQuote) error {
	var newProduct models.Product
	if err := s.c.DB.WithContext(ctx).First(&newProduct, in.NewProductID).Error; err != nil {
		return httpx.NotFound("Hedef ürün bulunamadı")
	}

	updates := map[string]any{
		"product_id":        in.NewProductID,
		"billing_cycle":     quote.NewCycle,
		"recurring":         quote.NewTermCharge,
		"next_due_date":     quote.NextDueDate,
		"next_invoice_date": quote.NextDueDate,
	}
	if err := s.c.DB.WithContext(ctx).Model(&models.Service{}).
		Where("id = ?", serviceID).Updates(updates).Error; err != nil {
		return httpx.Internal(err)
	}

	// Replace the stored configurable options with the newly chosen set.
	if in.ConfigOptions != nil {
		s.c.DB.WithContext(ctx).Where("service_id = ?", serviceID).
			Delete(&models.ServiceConfigOption{})
		options := models.JSONMap{}
		for id, value := range in.ConfigOptions {
			options[strconv.FormatUint(uint64(id), 10)] = value
		}
		if err := s.c.Orders.persistConfigOptions(ctx, serviceID, options); err != nil {
			s.c.Log.Warn("yükseltme seçenekleri kaydedilemedi", "error", err)
		}
	}

	// Tell the panel about the new package; a failure is queued for retry.
	newPackage := modulesParamString(s.c.Cipher.DecryptMap(newProduct.ModuleConfig), "package")
	if err := s.c.Provisioning.ChangePackage(ctx, serviceID, newPackage); err != nil {
		s.c.Log.Warn("yükseltmede paket değiştirilemedi",
			"service_id", serviceID, "error", err.Error())
	}

	s.c.Activity.Recordf(ctx, "service.upgraded", "service", serviceID,
		"Hizmet yükseltildi: %s", newProduct.Name)

	var service models.Service
	if err := s.c.DB.WithContext(ctx).First(&service, serviceID).Error; err == nil {
		go s.c.Mail.SendTemplate(context.WithoutCancel(ctx), "service_upgraded", service.ClientID,
			map[string]any{
				"service_domain": service.Domain,
				"product_name":   newProduct.Name,
				"billing_cycle":  quote.NewCycle.Label(),
			})
	}
	return nil
}

// AvailableUpgrades lists the products a service may move to, priced.
func (s *UpgradeService) AvailableUpgrades(ctx context.Context, serviceID uint) ([]UpgradeQuote, error) {
	var service models.Service
	if err := s.c.DB.WithContext(ctx).Preload("Product").First(&service, serviceID).Error; err != nil {
		return nil, httpx.NotFound("Hizmet bulunamadı")
	}
	if service.Product == nil {
		return nil, nil
	}

	// An explicit upgrade list wins; otherwise every other product in the same
	// group is offered, which is what most catalogues want.
	var products []models.Product
	query := s.c.DB.WithContext(ctx).Where("retired = ? AND hidden = ?", false, false)
	if len(service.Product.UpgradeProducts) > 0 {
		query = query.Where("id IN ?", []string(service.Product.UpgradeProducts))
	} else {
		query = query.Where("group_id = ? AND id <> ?", service.Product.GroupID, service.ProductID)
	}
	if err := query.Order("sort_order asc").Find(&products).Error; err != nil {
		return nil, httpx.Internal(err)
	}

	out := make([]UpgradeQuote, 0, len(products))
	for _, product := range products {
		quote, err := s.Quote(ctx, UpgradeInput{
			ServiceID:    serviceID,
			NewProductID: product.ID,
			NewCycle:     service.BillingCycle,
		})
		if err != nil {
			// A product without a price for this cycle simply is not offered.
			continue
		}
		out = append(out, *quote)
	}
	return out, nil
}

// modulesParamString reads a string from a decrypted module settings map.
func modulesParamString(params map[string]any, key string) string {
	if params == nil {
		return ""
	}
	if value, ok := params[key].(string); ok {
		return value
	}
	return ""
}
