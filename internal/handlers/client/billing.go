package client

import (
	"net/http"

	"github.com/smartcp/smartcp/internal/handlers"
	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/modules"
	"github.com/smartcp/smartcp/internal/services"
)

// Invoices lists the client's invoices.
func (h *Handler) Invoices(w http.ResponseWriter, r *http.Request) {
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	page := httpx.ParsePage(r)
	invoices, total, err := h.svc.Invoices.List(r.Context(), page, clientID)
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
	if _, err := h.owns(r, "invoices", id); err != nil {
		httpx.Error(w, r, err)
		return
	}
	invoice, err := h.svc.Invoices.Get(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	gateways, _ := h.svc.Payments.Gateways(r.Context(), true)

	// Only the safe presentation fields of a gateway reach the browser.
	options := make([]map[string]any, 0, len(gateways))
	for _, g := range gateways {
		options = append(options, map[string]any{
			"module": g.Module, "display_name": g.DisplayName,
			"type": g.Type, "instructions": g.Instructions,
		})
	}
	httpx.OK(w, map[string]any{"invoice": invoice, "gateways": options})
}

// PayInvoice starts a gateway checkout for an invoice.
func (h *Handler) PayInvoice(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if _, err := h.owns(r, "invoices", id); err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		Gateway string `json:"gateway" validate:"required,max=64"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}

	form, err := h.svc.Payments.StartCheckout(r.Context(), id, req.Gateway,
		httpx.ClientIP(r, h.cfg.HTTP.TrustedProxies))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, form)
}

// PayInvoiceWithCredit settles an invoice from the account balance.
func (h *Handler) PayInvoiceWithCredit(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if _, err := h.owns(r, "invoices", id); err != nil {
		httpx.Error(w, r, err)
		return
	}
	applied, err := h.svc.Payments.PayWithCredit(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, map[string]any{
		"applied": applied,
		"message": "Bakiyenizden " + applied.StringFixed(2) + " kullanıldı",
	})
}

// Transactions lists the client's payment history.
func (h *Handler) Transactions(w http.ResponseWriter, r *http.Request) {
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	page := httpx.ParsePage(r)

	q := h.svc.DB.WithContext(r.Context()).Model(&models.Transaction{}).Where("client_id = ?", clientID)
	var total int64
	q.Count(&total)

	var out []models.Transaction
	if err := q.Order("date desc").Limit(page.Limit()).Offset(page.Offset()).
		Find(&out).Error; err != nil {
		httpx.Error(w, r, httpx.Internal(err))
		return
	}
	httpx.List(w, out, httpx.NewMeta(page, total))
}

// Credits lists the client's balance movements.
func (h *Handler) Credits(w http.ResponseWriter, r *http.Request) {
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var out []models.Credit
	if err := h.svc.DB.WithContext(r.Context()).
		Where("client_id = ?", clientID).Order("date desc").Limit(100).
		Find(&out).Error; err != nil {
		httpx.Error(w, r, httpx.Internal(err))
		return
	}
	httpx.OK(w, out)
}

// Quotes lists the proposals sent to the client.
func (h *Handler) Quotes(w http.ResponseWriter, r *http.Request) {
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var out []models.Quote
	if err := h.svc.DB.WithContext(r.Context()).Preload("Items").
		Where("client_id = ? AND stage <> ?", clientID, models.QuoteDraft).
		Order("date_created desc").Find(&out).Error; err != nil {
		httpx.Error(w, r, httpx.Internal(err))
		return
	}
	httpx.OK(w, out)
}

// AcceptQuote marks a quote as accepted and converts it into an invoice.
func (h *Handler) AcceptQuote(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}

	var quote models.Quote
	if err := h.svc.DB.WithContext(r.Context()).Preload("Items").
		Where("id = ? AND client_id = ?", id, clientID).First(&quote).Error; err != nil {
		httpx.Error(w, r, httpx.NotFound("Teklif bulunamadı"))
		return
	}
	if quote.Stage == models.QuoteAccepted {
		httpx.Error(w, r, httpx.BadRequest("Bu teklif zaten kabul edilmiş"))
		return
	}

	items := make([]services.LineInput, 0, len(quote.Items))
	for _, item := range quote.Items {
		items = append(items, services.LineInput{
			Type: "item", Description: item.Description,
			Quantity: item.Quantity, UnitAmount: item.UnitPrice, Taxed: item.Taxable,
		})
	}
	invoice, err := h.svc.Invoices.Create(r.Context(), services.CreateInput{
		ClientID: clientID, Items: items, SendEmail: true, ApplyCredit: true,
	})
	if err != nil {
		httpx.Error(w, r, err)
		return
	}

	now := h.svc.Now()
	if err := h.svc.DB.WithContext(r.Context()).Model(&quote).Updates(map[string]any{
		"stage": models.QuoteAccepted, "date_accepted": now, "invoice_id": invoice.ID,
	}).Error; err != nil {
		httpx.Error(w, r, httpx.Internal(err))
		return
	}
	httpx.OK(w, map[string]any{"quote": quote, "invoice": invoice})
}

// PayMethods lists the client's stored payment instruments.
func (h *Handler) PayMethods(w http.ResponseWriter, r *http.Request) {
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var out []models.PayMethod
	if err := h.svc.DB.WithContext(r.Context()).
		Where("client_id = ?", clientID).Order("is_default desc, id desc").
		Find(&out).Error; err != nil {
		httpx.Error(w, r, httpx.Internal(err))
		return
	}
	httpx.OK(w, out)
}

// AddPayMethod vaults a card for future automatic payments.
func (h *Handler) AddPayMethod(w http.ResponseWriter, r *http.Request) {
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		Gateway     string `json:"gateway" validate:"required,max=64"`
		Holder      string `json:"holder" validate:"required,max=120"`
		Number      string `json:"number" validate:"required,min=12,max=19"`
		ExpMonth    int    `json:"exp_month" validate:"required,min=1,max=12"`
		ExpYear     int    `json:"exp_year" validate:"required,min=2024,max=2100"`
		CVV         string `json:"cvv" validate:"required,min=3,max=4"`
		MakeDefault bool   `json:"make_default"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}

	method, err := h.svc.Payments.StoreCard(r.Context(), clientID, req.Gateway, modules.Card{
		Holder: req.Holder, Number: req.Number,
		ExpMonth: req.ExpMonth, ExpYear: req.ExpYear, CVV: req.CVV,
	}, req.MakeDefault)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Created(w, method)
}

// DeletePayMethod removes a stored payment instrument.
func (h *Handler) DeletePayMethod(w http.ResponseWriter, r *http.Request) {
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
	if err := h.svc.Payments.DeleteCard(r.Context(), clientID, id); err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.NoContent(w)
}

// Orders lists the client's orders.
func (h *Handler) Orders(w http.ResponseWriter, r *http.Request) {
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	page := httpx.ParsePage(r)
	orders, total, err := h.svc.Orders.List(r.Context(), page, clientID)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.List(w, orders, httpx.NewMeta(page, total))
}

// Checkout places an order for the signed-in client.
func (h *Handler) Checkout(w http.ResponseWriter, r *http.Request) {
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req services.PlaceInput
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	req.ClientID = clientID
	req.IPAddress = httpx.ClientIP(r, h.cfg.HTTP.TrustedProxies)

	result, err := h.svc.Orders.Place(r.Context(), req)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Created(w, result)
}
