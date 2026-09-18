package services

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/modules"
)

// InvoiceService creates, totals and settles invoices.
type InvoiceService struct{ c *Container }

// LineInput is one line submitted for a new invoice.
type LineInput struct {
	Type        string       `json:"type"`
	RelID       uint         `json:"rel_id"`
	Description string       `json:"description" validate:"required,max=500"`
	Quantity    int          `json:"quantity"`
	UnitAmount  models.Money `json:"unit_amount"`
	Taxed       bool         `json:"taxed"`
	PeriodStart *time.Time   `json:"period_start"`
	PeriodEnd   *time.Time   `json:"period_end"`
}

// CreateInput describes a new invoice.
type CreateInput struct {
	ClientID      uint        `json:"client_id" validate:"required"`
	Items         []LineInput `json:"items" validate:"required,min=1,dive"`
	DueDate       *time.Time  `json:"due_date"`
	Notes         string      `json:"notes"`
	PaymentMethod string      `json:"payment_method"`
	ApplyCredit   bool        `json:"apply_credit"`
	SendEmail     bool        `json:"send_email"`
	Draft         bool        `json:"draft"`
}

// Create issues a new invoice, calculating tax and applying account credit.
func (s *InvoiceService) Create(ctx context.Context, in CreateInput) (*models.Invoice, error) {
	client, err := s.c.Clients.Get(ctx, in.ClientID)
	if err != nil {
		return nil, err
	}
	currency := s.c.Pricing.ClientCurrency(ctx, client)

	dueDate := s.c.Today().AddDate(0, 0, s.c.Settings.Int(ctx, SetInvoiceDueDays, 7))
	if in.DueDate != nil {
		dueDate = *in.DueDate
	}

	invoice := models.Invoice{
		ClientID:      client.ID,
		Status:        models.InvoiceUnpaid,
		InvoiceDate:   s.c.Today(),
		DueDate:       dueDate,
		Currency:      currency.Code,
		CurrencyID:    currency.ID,
		Notes:         in.Notes,
		PaymentMethod: in.PaymentMethod,
		TaxExempt:     client.TaxExempt,
		Subtotal:      decimal.Zero,
		Tax:           decimal.Zero,
		Tax2:          decimal.Zero,
		Total:         decimal.Zero,
		AmountPaid:    decimal.Zero,
		CreditUsed:    decimal.Zero,
	}
	if in.Draft {
		invoice.Status = models.InvoiceDraft
	}

	items := make([]models.InvoiceItem, 0, len(in.Items))
	subtotal, taxable := decimal.Zero, decimal.Zero
	for idx, line := range in.Items {
		qty := line.Quantity
		if qty < 1 {
			qty = 1
		}
		amount := line.UnitAmount.Mul(decimal.NewFromInt(int64(qty))).Round(2)
		subtotal = subtotal.Add(amount)
		if line.Taxed && !client.TaxExempt {
			taxable = taxable.Add(amount)
		}
		items = append(items, models.InvoiceItem{
			ClientID:    client.ID,
			Type:        line.Type,
			RelID:       line.RelID,
			Description: line.Description,
			Quantity:    qty,
			UnitAmount:  line.UnitAmount,
			Amount:      amount,
			Taxed:       line.Taxed,
			PeriodStart: line.PeriodStart,
			PeriodEnd:   line.PeriodEnd,
			SortOrder:   idx,
		})
	}

	tax, err := s.c.Pricing.CalculateTax(ctx, client, taxable)
	if err != nil {
		return nil, err
	}
	invoice.Subtotal = subtotal
	invoice.Tax, invoice.Tax2 = tax.Tax1, tax.Tax2
	invoice.TaxRate, invoice.TaxRate2 = tax.Rate1, tax.Rate2
	// An inclusive tax is already inside the line amounts, so it must not be
	// added again to the total.
	if tax.Inclusive {
		invoice.Total = subtotal
	} else {
		invoice.Total = subtotal.Add(tax.Total)
	}

	// Settings are read before the transaction opens; see nextNumber.
	numberPrefix := s.c.Settings.GetOr(ctx, SetInvoicePrefix, "SCP")
	numberStart := s.c.Settings.Int(ctx, SetInvoiceStartNo, 1000)

	err = s.c.Tx(ctx, func(tx *gorm.DB) error {
		number, err := s.nextNumber(tx, numberPrefix, numberStart)
		if err != nil {
			return err
		}
		invoice.Number = number
		if err := tx.Create(&invoice).Error; err != nil {
			return err
		}
		for i := range items {
			items[i].InvoiceID = invoice.ID
		}
		if len(items) > 0 {
			if err := tx.Create(&items).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, httpx.FromDB(err)
	}
	invoice.Items = items

	if in.ApplyCredit && client.Credit.IsPositive() && invoice.Status == models.InvoiceUnpaid {
		if _, err := s.ApplyCredit(ctx, invoice.ID); err != nil {
			s.c.Log.Warn("kredi uygulanamadı", "invoice_id", invoice.ID, "error", err)
		}
		refreshed, err := s.Get(ctx, invoice.ID)
		if err == nil {
			invoice = *refreshed
		}
	}

	s.c.Activity.Recordf(ctx, "invoice.create", "invoice", invoice.ID,
		"Fatura oluşturuldu: %s (%s)", invoice.Number, invoice.Total.StringFixed(2))

	if invoice.Status == models.InvoiceUnpaid {
		s.c.Notify.Client(ctx, client.ID, "Yeni fatura: "+invoice.Number,
			fmt.Sprintf("%s %s, son ödeme %s", invoice.Total.StringFixed(2), invoice.Currency,
				invoice.DueDate.Format("02.01.2006")),
			"info", "/panel/faturalar/"+strconv.FormatUint(uint64(invoice.ID), 10))
	}
	if in.SendEmail && invoice.Status == models.InvoiceUnpaid {
		go s.c.Mail.SendTemplate(context.WithoutCancel(ctx), "invoice_created", client.ID,
			s.templateVars(ctx, &invoice, client))
	}
	return &invoice, nil
}

// nextNumber allocates the next sequential invoice number.
// nextNumber allocates the next free invoice number. The prefix and starting
// sequence are passed in rather than read here: this runs inside a transaction,
// and a settings read from inside one would wait on the connection the
// transaction holds.
func (s *InvoiceService) nextNumber(tx *gorm.DB, prefix string, start int) (string, error) {
	var count int64
	if err := tx.Model(&models.Invoice{}).Unscoped().Count(&count).Error; err != nil {
		return "", err
	}
	seq := start + int(count)

	// Guard against a gap-free sequence colliding after a manual insert.
	for attempt := 0; attempt < 50; attempt++ {
		candidate := fmt.Sprintf("%s-%d", prefix, seq)
		var exists int64
		if err := tx.Model(&models.Invoice{}).Unscoped().
			Where("number = ?", candidate).Count(&exists).Error; err != nil {
			return "", err
		}
		if exists == 0 {
			return candidate, nil
		}
		seq++
	}
	return "", errors.New("fatura numarası üretilemedi")
}

// Get loads an invoice with its items and transactions.
func (s *InvoiceService) Get(ctx context.Context, id uint) (*models.Invoice, error) {
	var inv models.Invoice
	err := s.c.DB.WithContext(ctx).
		Preload("Client").
		Preload("Items", func(db *gorm.DB) *gorm.DB { return db.Order("sort_order asc, id asc") }).
		Preload("Transactions", func(db *gorm.DB) *gorm.DB { return db.Order("date desc") }).
		First(&inv, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, httpx.NotFound("Fatura bulunamadı")
	}
	if err != nil {
		return nil, httpx.FromDB(err)
	}
	return &inv, nil
}

// List returns a filtered page of invoices.
func (s *InvoiceService) List(ctx context.Context, page httpx.Page, clientID uint) ([]models.Invoice, int64, error) {
	q := s.c.DB.WithContext(ctx).Model(&models.Invoice{})
	if clientID > 0 {
		q = q.Where("client_id = ?", clientID)
	}
	if page.Search != "" {
		term := httpx.LikeTerm(page.Search)
		q = q.Where("number LIKE ?", term)
	}
	if status := page.Filter("status"); status != "" {
		if status == "overdue" {
			q = q.Where("status = ? AND due_date < ?", models.InvoiceUnpaid, s.c.Today())
		} else {
			q = q.Where("status = ?", status)
		}
	}
	if from := page.Filter("from"); from != "" {
		q = q.Where("invoice_date >= ?", from)
	}
	if to := page.Filter("to"); to != "" {
		q = q.Where("invoice_date <= ?", to)
	}
	if cid := page.Filter("client_id"); cid != "" && clientID == 0 {
		q = q.Where("client_id = ?", cid)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, httpx.FromDB(err)
	}

	var out []models.Invoice
	err := q.Preload("Client").
		Order(page.OrderBy("id", "invoice_date", "due_date", "total", "status", "number")).
		Limit(page.Limit()).Offset(page.Offset()).Find(&out).Error
	if err != nil {
		return nil, 0, httpx.FromDB(err)
	}
	return out, total, nil
}

// AddPayment records money received against an invoice and settles it when the
// balance reaches zero.
func (s *InvoiceService) AddPayment(ctx context.Context, invoiceID uint, amount models.Money,
	gateway, transID string, fees models.Money) (*models.Invoice, error) {

	if !amount.IsPositive() {
		return nil, httpx.BadRequest("Ödeme tutarı sıfırdan büyük olmalıdır")
	}

	var invoice models.Invoice
	err := s.c.Tx(ctx, func(tx *gorm.DB) error {
		if err := tx.First(&invoice, invoiceID).Error; err != nil {
			return err
		}
		if invoice.Status == models.InvoiceCancelled {
			return httpx.BadRequest("İptal edilmiş faturaya ödeme eklenemez")
		}

		// A duplicate gateway callback must never double-credit an invoice.
		if transID != "" {
			var dup int64
			if err := tx.Model(&models.Transaction{}).
				Where("transaction_id = ? AND gateway = ?", transID, gateway).
				Count(&dup).Error; err != nil {
				return err
			}
			if dup > 0 {
				return nil
			}
		}

		txn := models.Transaction{
			ClientID:      invoice.ClientID,
			InvoiceID:     invoice.ID,
			Gateway:       gateway,
			TransactionID: transID,
			Date:          time.Now(),
			Description:   "Fatura ödemesi: " + invoice.Number,
			Amount:        amount,
			Fees:          fees,
			Currency:      invoice.Currency,
			CurrencyID:    invoice.CurrencyID,
			Rate:          decimal.NewFromInt(1),
		}
		if err := tx.Create(&txn).Error; err != nil {
			return err
		}

		invoice.AmountPaid = invoice.AmountPaid.Add(amount)
		if invoice.AmountPaid.GreaterThanOrEqual(invoice.Total) {
			now := time.Now()
			invoice.Status = models.InvoicePaid
			invoice.DatePaid = &now
			invoice.PaymentMethod = gateway
		}
		return tx.Save(&invoice).Error
	})
	if err != nil {
		var apiErr *httpx.APIError
		if errors.As(err, &apiErr) {
			return nil, apiErr
		}
		return nil, httpx.FromDB(err)
	}

	s.c.Activity.Recordf(ctx, "invoice.payment", "invoice", invoiceID,
		"Ödeme alındı: %s (%s)", amount.StringFixed(2), gateway)

	if invoice.Status == models.InvoicePaid {
		if err := s.onPaid(ctx, &invoice); err != nil {
			s.c.Log.Error("fatura ödendi işlemleri başarısız",
				"invoice_id", invoice.ID, "error", err.Error())
		}
	}
	return &invoice, nil
}

// onPaid runs everything that must happen once an invoice is settled:
// activating pending orders, extending due dates and notifying.
func (s *InvoiceService) onPaid(ctx context.Context, invoice *models.Invoice) error {
	client, err := s.c.Clients.Get(ctx, invoice.ClientID)
	if err != nil {
		return err
	}

	var items []models.InvoiceItem
	if err := s.c.DB.WithContext(ctx).Where("invoice_id = ?", invoice.ID).Find(&items).Error; err != nil {
		return err
	}

	for _, item := range items {
		switch item.Type {
		case "hosting":
			if err := s.advanceService(ctx, item); err != nil {
				s.c.Log.Warn("hizmet dönemi ilerletilemedi", "service_id", item.RelID, "error", err)
			}
		case "domain", "domainrenew":
			if err := s.advanceDomain(ctx, item); err != nil {
				s.c.Log.Warn("alan adı dönemi ilerletilemedi", "domain_id", item.RelID, "error", err)
			}
		case "addon":
			// The first payment activates the addon; later ones renew it.
			if s.isInitialAddonInvoice(ctx, item) {
				if err := s.c.Addons.Activate(ctx, item.RelID); err != nil {
					s.c.Log.Warn("ek hizmet aktifleştirilemedi", "addon_id", item.RelID, "error", err)
				}
				continue
			}
			if err := s.advanceAddon(ctx, item); err != nil {
				s.c.Log.Warn("ek hizmet dönemi ilerletilemedi", "addon_id", item.RelID, "error", err)
			}
		case "upgrade":
			if err := s.applyPaidUpgrade(ctx, item); err != nil {
				s.c.Log.Warn("yükseltme uygulanamadı", "service_id", item.RelID, "error", err)
			}
		}
	}

	// Provision anything the payment unblocked.
	var order models.Order
	if err := s.c.DB.WithContext(ctx).Where("invoice_id = ?", invoice.ID).First(&order).Error; err == nil {
		if order.Status == models.OrderPending {
			if err := s.c.Orders.Accept(ctx, order.ID, true); err != nil {
				s.c.Log.Error("sipariş otomatik onaylanamadı", "order_id", order.ID, "error", err.Error())
			}
		}
	}

	// Auto-unsuspend services that were suspended for non-payment.
	if s.c.Settings.Bool(ctx, SetAutoUnsuspend, true) {
		go s.c.Provisioning.UnsuspendOverdue(context.WithoutCancel(ctx), invoice.ClientID)
	}

	s.c.Affiliates.OnInvoicePaid(ctx, invoice)

	go s.c.Mail.SendTemplate(context.WithoutCancel(ctx), "invoice_payment_confirmation",
		client.ID, s.templateVars(ctx, invoice, client))

	s.c.Notify.Dispatch(ctx, EventInvoicePaid, modules.Notification{
		Title:   "Fatura ödendi: " + invoice.Number,
		Message: fmt.Sprintf("%s tarafından %s %s ödendi.", client.DisplayName(), invoice.Total.StringFixed(2), invoice.Currency),
		Level:   modules.LevelSuccess,
		URL:     s.c.Cfg.App.URL + "/admin/faturalar/" + strconv.FormatUint(uint64(invoice.ID), 10),
		Attributes: map[string]string{
			"Fatura": invoice.Number, "Müşteri": client.DisplayName(),
			"Tutar": invoice.Total.StringFixed(2) + " " + invoice.Currency,
		},
	})
	return nil
}

// isInitialInvoice reports whether an invoice is the one an order was created
// with. The first payment already covers the opening billing period, so the
// renewal date must not be advanced again for it.
func (s *InvoiceService) isInitialInvoice(ctx context.Context, orderID, invoiceID uint) bool {
	if orderID == 0 || invoiceID == 0 {
		return false
	}
	var order models.Order
	if err := s.c.DB.WithContext(ctx).Select("invoice_id").First(&order, orderID).Error; err != nil {
		return false
	}
	return order.InvoiceID == invoiceID
}

// isInitialAddonInvoice reports whether an invoice line pays for an addon's
// first term, in which case the addon is activated rather than renewed.
func (s *InvoiceService) isInitialAddonInvoice(ctx context.Context, item models.InvoiceItem) bool {
	var addon models.ServiceAddon
	if err := s.c.DB.WithContext(ctx).First(&addon, item.RelID).Error; err != nil {
		return false
	}
	return addon.Status == models.SvcPending
}

// applyPaidUpgrade moves a service onto the product its upgrade invoice paid for.
func (s *InvoiceService) applyPaidUpgrade(ctx context.Context, item models.InvoiceItem) error {
	var order models.Order
	if err := s.c.DB.WithContext(ctx).
		Where("invoice_id = ?", item.InvoiceID).First(&order).Error; err != nil {
		return err
	}

	var orderItem models.OrderItem
	if err := s.c.DB.WithContext(ctx).
		Where("order_id = ? AND type = ?", order.ID, models.ItemUpgrade).
		First(&orderItem).Error; err != nil {
		return err
	}

	if err := s.c.Upgrades.Complete(ctx, orderItem.ServiceID,
		orderItem.ProductID, orderItem.BillingCycle); err != nil {
		return err
	}
	return s.c.DB.WithContext(ctx).Model(&order).
		Update("status", models.OrderActive).Error
}

// advanceService moves a service's next due date forward by one billing cycle.
func (s *InvoiceService) advanceService(ctx context.Context, item models.InvoiceItem) error {
	var svc models.Service
	if err := s.c.DB.WithContext(ctx).First(&svc, item.RelID).Error; err != nil {
		return err
	}
	if !svc.BillingCycle.Recurring() {
		return nil
	}
	if s.isInitialInvoice(ctx, svc.OrderID, item.InvoiceID) {
		return nil
	}
	base := s.c.Today()
	if svc.NextDueDate != nil && svc.NextDueDate.After(base) {
		base = *svc.NextDueDate
	}
	next := svc.BillingCycle.Next(base)
	return s.c.DB.WithContext(ctx).Model(&svc).Updates(map[string]any{
		"next_due_date": next, "next_invoice_date": next,
	}).Error
}

func (s *InvoiceService) advanceAddon(ctx context.Context, item models.InvoiceItem) error {
	var addon models.ServiceAddon
	if err := s.c.DB.WithContext(ctx).First(&addon, item.RelID).Error; err != nil {
		return err
	}
	if !addon.BillingCycle.Recurring() {
		return nil
	}
	if s.isInitialInvoice(ctx, addon.OrderID, item.InvoiceID) {
		return nil
	}
	base := s.c.Today()
	if addon.NextDueDate != nil && addon.NextDueDate.After(base) {
		base = *addon.NextDueDate
	}
	next := addon.BillingCycle.Next(base)
	return s.c.DB.WithContext(ctx).Model(&addon).Updates(map[string]any{
		"next_due_date": next, "next_invoice_date": next,
	}).Error
}

// advanceDomain renews a domain at the registrar and moves its dates forward.
func (s *InvoiceService) advanceDomain(ctx context.Context, item models.InvoiceItem) error {
	var domain models.Domain
	if err := s.c.DB.WithContext(ctx).First(&domain, item.RelID).Error; err != nil {
		return err
	}
	years := domain.RegistrationPeriod
	if years < 1 {
		years = 1
	}
	// The initial order invoice pays for the term the domain was registered
	// with; only a later invoice is a renewal.
	if s.isInitialInvoice(ctx, domain.OrderID, item.InvoiceID) {
		return nil
	}

	// The registrar call is the authoritative renewal; local dates follow it.
	if domain.Status == models.DomainActive || domain.Status == models.DomainExpired {
		if err := s.c.Domains.Renew(ctx, domain.ID, years); err != nil {
			return err
		}
		return nil
	}

	base := s.c.Today()
	if domain.NextDueDate != nil && domain.NextDueDate.After(base) {
		base = *domain.NextDueDate
	}
	next := base.AddDate(years, 0, 0)
	return s.c.DB.WithContext(ctx).Model(&domain).Updates(map[string]any{
		"next_due_date": next, "expiry_date": next,
	}).Error
}

// ApplyCredit consumes a client's account balance against an unpaid invoice.
func (s *InvoiceService) ApplyCredit(ctx context.Context, invoiceID uint) (models.Money, error) {
	applied := decimal.Zero

	err := s.c.Tx(ctx, func(tx *gorm.DB) error {
		var invoice models.Invoice
		if err := tx.First(&invoice, invoiceID).Error; err != nil {
			return err
		}
		if invoice.Status != models.InvoiceUnpaid {
			return httpx.BadRequest("Sadece ödenmemiş faturalara kredi uygulanabilir")
		}

		var client models.Client
		if err := tx.First(&client, invoice.ClientID).Error; err != nil {
			return err
		}
		if !client.Credit.IsPositive() {
			return nil
		}

		balance := invoice.Total.Sub(invoice.AmountPaid)
		applied = decimal.Min(client.Credit, balance)
		if !applied.IsPositive() {
			return nil
		}

		if err := tx.Model(&client).Update("credit", client.Credit.Sub(applied)).Error; err != nil {
			return err
		}
		if err := tx.Create(&models.Credit{
			ClientID: client.ID, InvoiceID: invoice.ID, Date: time.Now(),
			Description: "Fatura " + invoice.Number + " için kullanıldı",
			Amount:      applied.Neg(), AdminID: actorAdminID(ctx),
		}).Error; err != nil {
			return err
		}

		invoice.CreditUsed = invoice.CreditUsed.Add(applied)
		invoice.AmountPaid = invoice.AmountPaid.Add(applied)
		if invoice.AmountPaid.GreaterThanOrEqual(invoice.Total) {
			now := time.Now()
			invoice.Status = models.InvoicePaid
			invoice.DatePaid = &now
			invoice.PaymentMethod = "credit"
		}
		return tx.Save(&invoice).Error
	})
	if err != nil {
		var apiErr *httpx.APIError
		if errors.As(err, &apiErr) {
			return decimal.Zero, apiErr
		}
		return decimal.Zero, httpx.FromDB(err)
	}

	if applied.IsPositive() {
		invoice, err := s.Get(ctx, invoiceID)
		if err == nil && invoice.Status == models.InvoicePaid {
			if err := s.onPaid(ctx, invoice); err != nil {
				s.c.Log.Error("kredi ile ödeme sonrası işlemler başarısız", "error", err.Error())
			}
		}
	}
	return applied, nil
}

// Cancel voids an unpaid invoice.
func (s *InvoiceService) Cancel(ctx context.Context, invoiceID uint) error {
	invoice, err := s.Get(ctx, invoiceID)
	if err != nil {
		return err
	}
	if invoice.Status == models.InvoicePaid {
		return httpx.BadRequest("Ödenmiş fatura iptal edilemez; iade işlemi kullanın")
	}
	now := time.Now()
	if err := s.c.DB.WithContext(ctx).Model(invoice).Updates(map[string]any{
		"status": models.InvoiceCancelled, "date_cancelled": now,
	}).Error; err != nil {
		return httpx.FromDB(err)
	}
	s.c.Activity.Recordf(ctx, "invoice.cancel", "invoice", invoiceID, "Fatura iptal edildi: %s", invoice.Number)
	return nil
}

// Delete removes an invoice, returning any credit it consumed.
func (s *InvoiceService) Delete(ctx context.Context, invoiceID uint) error {
	invoice, err := s.Get(ctx, invoiceID)
	if err != nil {
		return err
	}
	err = s.c.Tx(ctx, func(tx *gorm.DB) error {
		if invoice.CreditUsed.IsPositive() {
			var client models.Client
			if err := tx.First(&client, invoice.ClientID).Error; err == nil {
				if err := tx.Model(&client).
					Update("credit", client.Credit.Add(invoice.CreditUsed)).Error; err != nil {
					return err
				}
			}
		}
		if err := tx.Where("invoice_id = ?", invoiceID).Delete(&models.InvoiceItem{}).Error; err != nil {
			return err
		}
		return tx.Delete(&models.Invoice{}, invoiceID).Error
	})
	if err != nil {
		return httpx.FromDB(err)
	}
	s.c.Activity.Recordf(ctx, "invoice.delete", "invoice", invoiceID, "Fatura silindi: %s", invoice.Number)
	return nil
}

// Recalculate re-totals an invoice after its lines changed.
func (s *InvoiceService) Recalculate(ctx context.Context, invoiceID uint) (*models.Invoice, error) {
	invoice, err := s.Get(ctx, invoiceID)
	if err != nil {
		return nil, err
	}
	client, err := s.c.Clients.Get(ctx, invoice.ClientID)
	if err != nil {
		return nil, err
	}

	subtotal, taxable := decimal.Zero, decimal.Zero
	for _, item := range invoice.Items {
		subtotal = subtotal.Add(item.Amount)
		if item.Taxed && !client.TaxExempt {
			taxable = taxable.Add(item.Amount)
		}
	}
	tax, err := s.c.Pricing.CalculateTax(ctx, client, taxable)
	if err != nil {
		return nil, err
	}

	total := subtotal
	if !tax.Inclusive {
		total = subtotal.Add(tax.Total)
	}
	updates := map[string]any{
		"subtotal": subtotal, "tax": tax.Tax1, "tax2": tax.Tax2,
		"tax_rate": tax.Rate1, "tax_rate2": tax.Rate2, "total": total,
	}
	if invoice.AmountPaid.GreaterThanOrEqual(total) && invoice.Status == models.InvoiceUnpaid {
		now := time.Now()
		updates["status"] = models.InvoicePaid
		updates["date_paid"] = now
	}
	if err := s.c.DB.WithContext(ctx).Model(invoice).Updates(updates).Error; err != nil {
		return nil, httpx.FromDB(err)
	}
	return s.Get(ctx, invoiceID)
}

// templateVars builds the placeholders invoice e-mail templates may use.
func (s *InvoiceService) templateVars(ctx context.Context, invoice *models.Invoice, client *models.Client) map[string]any {
	currency := s.c.Pricing.ByID(ctx, invoice.CurrencyID)
	return map[string]any{
		"invoice_id":       invoice.ID,
		"invoice_number":   invoice.Number,
		"invoice_date":     invoice.InvoiceDate.Format("02.01.2006"),
		"invoice_due_date": invoice.DueDate.Format("02.01.2006"),
		"invoice_subtotal": s.c.Pricing.Format(invoice.Subtotal, currency),
		"invoice_tax":      s.c.Pricing.Format(invoice.Tax.Add(invoice.Tax2), currency),
		"invoice_total":    s.c.Pricing.Format(invoice.Total, currency),
		"invoice_balance":  s.c.Pricing.Format(invoice.Balance(), currency),
		"invoice_status":   string(invoice.Status),
		"invoice_link":     s.c.Cfg.App.ClientURL + "/faturalar/" + strconv.FormatUint(uint64(invoice.ID), 10),
		"client_name":      client.DisplayName(),
	}
}

// MarkOverdueCollections moves long-unpaid invoices into collections.
func (s *InvoiceService) MarkOverdueCollections(ctx context.Context, afterDays int) (int64, error) {
	cutoff := s.c.Today().AddDate(0, 0, -afterDays)
	res := s.c.DB.WithContext(ctx).Model(&models.Invoice{}).
		Where("status = ? AND due_date < ?", models.InvoiceUnpaid, cutoff).
		Update("status", models.InvoiceCollections)
	if res.Error != nil {
		return 0, httpx.Internal(res.Error)
	}
	return res.RowsAffected, nil
}

// AddLateFee appends a late payment fee to an overdue invoice.
func (s *InvoiceService) AddLateFee(ctx context.Context, invoiceID uint) error {
	invoice, err := s.Get(ctx, invoiceID)
	if err != nil {
		return err
	}
	for _, item := range invoice.Items {
		if item.Type == "late_fee" {
			return nil // only ever charged once
		}
	}

	feeType := s.c.Settings.GetOr(ctx, SetLateFeeType, "percentage")
	raw := s.c.Settings.Get(ctx, SetLateFeeAmount)
	configured, err := decimal.NewFromString(strings.TrimSpace(raw))
	if err != nil || !configured.IsPositive() {
		return nil
	}

	fee := configured
	if feeType == "percentage" {
		fee = invoice.Total.Mul(configured).Div(decimal.NewFromInt(100)).Round(2)
	}
	if !fee.IsPositive() {
		return nil
	}

	item := models.InvoiceItem{
		InvoiceID:   invoice.ID,
		ClientID:    invoice.ClientID,
		Type:        "late_fee",
		Description: "Gecikme bedeli",
		Quantity:    1,
		UnitAmount:  fee,
		Amount:      fee,
		SortOrder:   999,
	}
	if err := s.c.DB.WithContext(ctx).Create(&item).Error; err != nil {
		return httpx.FromDB(err)
	}
	if _, err := s.Recalculate(ctx, invoice.ID); err != nil {
		return err
	}
	s.c.Activity.Recordf(ctx, "invoice.late_fee", "invoice", invoice.ID,
		"Gecikme bedeli eklendi: %s", fee.StringFixed(2))
	return nil
}
