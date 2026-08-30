package admin

import (
	"net/http"
	"time"

	"github.com/smartcp/smartcp/internal/handlers"
	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/services"
)

// Invoices lists invoices.
func (h *Handler) Invoices(w http.ResponseWriter, r *http.Request) {
	page := httpx.ParsePage(r)
	invoices, total, err := h.svc.Invoices.List(r.Context(), page, httpx.QueryUint(r, "client_id"))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.List(w, invoices, httpx.NewMeta(page, total))
}

// Invoice returns one invoice with its lines and payments.
func (h *Handler) Invoice(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	invoice, err := h.svc.Invoices.Get(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, invoice)
}

// CreateInvoice issues a new invoice.
func (h *Handler) CreateInvoice(w http.ResponseWriter, r *http.Request) {
	var req services.CreateInput
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	invoice, err := h.svc.Invoices.Create(r.Context(), req)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Created(w, invoice)
}

// UpdateInvoice edits an invoice's own fields.
func (h *Handler) UpdateInvoice(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		DueDate       *time.Time           `json:"due_date"`
		Status        models.InvoiceStatus `json:"status"`
		Notes         string               `json:"notes" validate:"max=5000"`
		AdminNotes    string               `json:"admin_notes" validate:"max=5000"`
		PaymentMethod string               `json:"payment_method" validate:"max=64"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}

	updates := map[string]any{
		"notes": req.Notes, "admin_notes": req.AdminNotes,
	}
	if req.DueDate != nil {
		updates["due_date"] = *req.DueDate
	}
	if req.Status != "" {
		updates["status"] = req.Status
	}
	if req.PaymentMethod != "" {
		updates["payment_method"] = req.PaymentMethod
	}
	if err := h.svc.DB.WithContext(r.Context()).Model(&models.Invoice{}).
		Where("id = ?", id).Updates(updates).Error; err != nil {
		httpx.Error(w, r, httpx.Internal(err))
		return
	}
	invoice, err := h.svc.Invoices.Get(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, invoice)
}

// SaveInvoiceItem adds or edits a line on an invoice and re-totals it.
func (h *Handler) SaveInvoiceItem(w http.ResponseWriter, r *http.Request) {
	invoiceID, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var item models.InvoiceItem
	if err := httpx.Decode(r, &item); err != nil {
		httpx.Error(w, r, err)
		return
	}

	invoice, err := h.svc.Invoices.Get(r.Context(), invoiceID)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	item.InvoiceID = invoiceID
	item.ClientID = invoice.ClientID
	if item.Quantity < 1 {
		item.Quantity = 1
	}
	item.Amount = item.UnitAmount.Mul(decimalFromInt(item.Quantity)).Round(2)

	if err := h.svc.DB.WithContext(r.Context()).Save(&item).Error; err != nil {
		httpx.Error(w, r, httpx.Internal(err))
		return
	}
	updated, err := h.svc.Invoices.Recalculate(r.Context(), invoiceID)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, updated)
}

// DeleteInvoiceItem removes a line and re-totals the invoice.
func (h *Handler) DeleteInvoiceItem(w http.ResponseWriter, r *http.Request) {
	invoiceID, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	itemID, err := handlers.ParamUint(r, "itemID")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.DB.WithContext(r.Context()).
		Where("id = ? AND invoice_id = ?", itemID, invoiceID).
		Delete(&models.InvoiceItem{}).Error; err != nil {
		httpx.Error(w, r, httpx.Internal(err))
		return
	}
	updated, err := h.svc.Invoices.Recalculate(r.Context(), invoiceID)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, updated)
}

// AddInvoicePayment records money received against an invoice.
func (h *Handler) AddInvoicePayment(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		Amount        models.Money `json:"amount" validate:"required"`
		Gateway       string       `json:"gateway" validate:"max=64"`
		TransactionID string       `json:"transaction_id" validate:"max=190"`
		Fees          models.Money `json:"fees"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	invoice, err := h.svc.Payments.AddManualPayment(r.Context(), id,
		req.Amount, req.Gateway, req.TransactionID, req.Fees)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, invoice)
}

// CaptureInvoice charges the client's stored payment method.
func (h *Handler) CaptureInvoice(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	result, err := h.svc.Payments.CaptureStored(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, result)
}

// ApplyInvoiceCredit consumes the client's balance against an invoice.
func (h *Handler) ApplyInvoiceCredit(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	applied, err := h.svc.Invoices.ApplyCredit(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, map[string]any{"applied": applied})
}

// CancelInvoice voids an unpaid invoice.
func (h *Handler) CancelInvoice(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.Invoices.Cancel(r.Context(), id); err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Message(w, "Fatura iptal edildi")
}

// DeleteInvoice removes an invoice.
func (h *Handler) DeleteInvoice(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.Invoices.Delete(r.Context(), id); err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.NoContent(w)
}

// SendInvoiceEmail re-sends an invoice notice to the client.
func (h *Handler) SendInvoiceEmail(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	invoice, err := h.svc.Invoices.Get(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	template := "invoice_created"
	if invoice.Status == models.InvoicePaid {
		template = "invoice_payment_confirmation"
	} else if invoice.Overdue(h.svc.Today()) {
		template = "invoice_overdue_first"
	}
	h.svc.Mail.SendTemplate(r.Context(), template, invoice.ClientID, map[string]any{
		"invoice_number": invoice.Number,
		"invoice_total":  invoice.Total.StringFixed(2),
		"invoice_link":   h.cfg.App.ClientURL + "/faturalar/" + uintText(invoice.ID),
	})
	httpx.Message(w, "Fatura e-postası gönderildi")
}

// Transactions lists payment movements.
func (h *Handler) Transactions(w http.ResponseWriter, r *http.Request) {
	listRecords[models.Transaction](h, w, r, crudOptions{
		Entity: "transaction", Searchable: []string{"transaction_id", "description"},
		Sortable: []string{"date", "id", "amount"},
	})
}

// SaveTransaction records a manual transaction.
func (h *Handler) SaveTransaction(w http.ResponseWriter, r *http.Request) {
	saveRecord[models.Transaction](h, w, r, crudOptions{Entity: "transaction"})
}

// RefundTransaction returns money for a payment.
func (h *Handler) RefundTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		Amount   models.Money `json:"amount"`
		Reason   string       `json:"reason" validate:"required,max=500"`
		ToCredit bool         `json:"to_credit"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	refund, err := h.svc.Payments.Refund(r.Context(), id, req.Amount, req.Reason, req.ToCredit)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Created(w, refund)
}

// BillableItems lists ad-hoc charges queued for the next invoice.
func (h *Handler) BillableItems(w http.ResponseWriter, r *http.Request) {
	listRecords[models.BillableItem](h, w, r, crudOptions{
		Entity: "billable_item", Searchable: []string{"description"},
		Sortable: []string{"due_date", "id"},
	})
}

// SaveBillableItem creates or updates an ad-hoc charge.
func (h *Handler) SaveBillableItem(w http.ResponseWriter, r *http.Request) {
	saveRecord[models.BillableItem](h, w, r, crudOptions{Entity: "billable_item"})
}

// DeleteBillableItem removes an ad-hoc charge.
func (h *Handler) DeleteBillableItem(w http.ResponseWriter, r *http.Request) {
	deleteRecord[models.BillableItem](h, w, r, crudOptions{Entity: "billable_item"})
}

// Quotes lists proposals.
func (h *Handler) Quotes(w http.ResponseWriter, r *http.Request) {
	listRecords[models.Quote](h, w, r, crudOptions{
		Entity: "quote", Searchable: []string{"number", "subject", "email"},
		Sortable: []string{"date_created", "id"}, Preload: []string{"Items"},
	})
}

// SaveQuote creates or updates a proposal and its lines.
func (h *Handler) SaveQuote(w http.ResponseWriter, r *http.Request) {
	var req struct {
		models.Quote
		Lines []models.QuoteItem `json:"lines"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	quote := req.Quote
	if quote.Number == "" {
		var count int64
		h.svc.DB.WithContext(r.Context()).Model(&models.Quote{}).Unscoped().Count(&count)
		quote.Number = "TKF-" + uintText(uint(count+1000))
	}
	if quote.DateCreated.IsZero() {
		quote.DateCreated = time.Now()
	}

	subtotal := decimalZero()
	taxable := decimalZero()
	for _, line := range req.Lines {
		amount := line.UnitPrice.Mul(decimalFromInt(maxInt(line.Quantity, 1)))
		subtotal = subtotal.Add(amount)
		if line.Taxable {
			taxable = taxable.Add(amount)
		}
	}
	var client *models.Client
	if quote.ClientID > 0 {
		client, _ = h.svc.Clients.Get(r.Context(), quote.ClientID)
	}
	tax, err := h.svc.Pricing.CalculateTax(r.Context(), client, taxable)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	quote.Subtotal, quote.Tax, quote.Tax2 = subtotal, tax.Tax1, tax.Tax2
	quote.Total = subtotal.Add(tax.Total)

	if err := h.svc.DB.WithContext(r.Context()).Save(&quote).Error; err != nil {
		httpx.Error(w, r, httpx.Internal(err))
		return
	}
	if req.Lines != nil {
		h.svc.DB.WithContext(r.Context()).Where("quote_id = ?", quote.ID).Delete(&models.QuoteItem{})
		for i := range req.Lines {
			req.Lines[i].ID = 0
			req.Lines[i].QuoteID = quote.ID
			h.svc.DB.WithContext(r.Context()).Create(&req.Lines[i])
		}
	}
	httpx.OK(w, quote)
}

// DeleteQuote removes a proposal.
func (h *Handler) DeleteQuote(w http.ResponseWriter, r *http.Request) {
	deleteRecord[models.Quote](h, w, r, crudOptions{Entity: "quote"})
}

// Currencies lists the billing currencies.
func (h *Handler) Currencies(w http.ResponseWriter, r *http.Request) {
	httpx.OK(w, h.svc.Pricing.Currencies(r.Context()))
}

// SaveCurrency creates or updates a currency.
func (h *Handler) SaveCurrency(w http.ResponseWriter, r *http.Request) {
	var currency models.Currency
	if err := httpx.Decode(r, &currency); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.DB.WithContext(r.Context()).Save(&currency).Error; err != nil {
		httpx.Error(w, r, httpx.Internal(err))
		return
	}
	// Only one currency may be the base currency.
	if currency.IsDefault {
		h.svc.DB.WithContext(r.Context()).Model(&models.Currency{}).
			Where("id <> ?", currency.ID).Update("is_default", false)
	}
	h.svc.Pricing.Invalidate()
	httpx.OK(w, currency)
}

// DeleteCurrency removes a currency.
func (h *Handler) DeleteCurrency(w http.ResponseWriter, r *http.Request) {
	deleteRecord[models.Currency](h, w, r, crudOptions{Entity: "currency"})
	h.svc.Pricing.Invalidate()
}

// UpdateExchangeRates refreshes rates from the reference feed.
func (h *Handler) UpdateExchangeRates(w http.ResponseWriter, r *http.Request) {
	updated, err := h.svc.Pricing.UpdateRates(r.Context())
	if err != nil {
		httpx.Error(w, r, httpx.BadRequest("Kurlar güncellenemedi: "+err.Error()))
		return
	}
	httpx.OK(w, map[string]any{"updated": updated})
}

// TaxRules lists the VAT rules.
func (h *Handler) TaxRules(w http.ResponseWriter, r *http.Request) {
	var rules []models.TaxRule
	if err := h.svc.DB.WithContext(r.Context()).
		Order("level asc, priority asc").Find(&rules).Error; err != nil {
		httpx.Error(w, r, httpx.Internal(err))
		return
	}
	httpx.OK(w, rules)
}

// SaveTaxRule creates or updates a VAT rule.
func (h *Handler) SaveTaxRule(w http.ResponseWriter, r *http.Request) {
	saveRecord[models.TaxRule](h, w, r, crudOptions{Entity: "tax_rule"})
}

// DeleteTaxRule removes a VAT rule.
func (h *Handler) DeleteTaxRule(w http.ResponseWriter, r *http.Request) {
	deleteRecord[models.TaxRule](h, w, r, crudOptions{Entity: "tax_rule"})
}

// Affiliates lists the referral partners.
func (h *Handler) Affiliates(w http.ResponseWriter, r *http.Request) {
	listRecords[models.Affiliate](h, w, r, crudOptions{
		Entity: "affiliate", Searchable: []string{"code"},
		Sortable: []string{"id", "balance", "visitors"}, Preload: []string{"Client"},
	})
}

// Withdrawals lists affiliate payout requests.
func (h *Handler) Withdrawals(w http.ResponseWriter, r *http.Request) {
	listRecords[models.AffiliateWithdrawal](h, w, r, crudOptions{
		Entity: "withdrawal", Sortable: []string{"date", "id"},
	})
}

// ProcessWithdrawal approves, pays or rejects a payout request.
func (h *Handler) ProcessWithdrawal(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		Status string `json:"status" validate:"required,oneof=approved paid rejected"`
		Notes  string `json:"notes" validate:"max=1000"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.Affiliates.ProcessWithdrawal(r.Context(), id, req.Status, req.Notes); err != nil {
		httpx.Error(w, r, httpx.Internal(err))
		return
	}
	httpx.Message(w, "Ödeme talebi işlendi")
}
