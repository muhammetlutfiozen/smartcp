package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/smartcp/smartcp/internal/modules"
)

func init() { modules.RegisterGateway(&Stripe{}) }

// Stripe drives Stripe Checkout for redirects and the Payment Intents API for
// stored-card capture. It replaces the WHMCS "stripe" gateway module.
type Stripe struct{}

// Meta describes the module to the admin UI.
func (s *Stripe) Meta() modules.Meta {
	return modules.Meta{
		Name:            "stripe",
		DisplayName:     "Stripe",
		Kind:            modules.KindGateway,
		Version:         "1.0.0",
		Author:          "Smart CP",
		Description:     "Stripe Checkout ile kart ödemesi, kayıtlı kartla otomatik tahsilat, iade ve webhook desteği.",
		WHMCSEquivalent: []string{"stripe"},
		Capabilities: []string{
			modules.CapPayRedirect, modules.CapPayCapture, modules.CapPayRefund,
			modules.CapPayWebhook, modules.CapPayTokenise, modules.CapPayRecurring, modules.CapPay3DS,
		},
		Fields: []modules.Field{
			{Name: "secret_key", Label: "Secret Key", Type: modules.FieldPassword, Required: true, Sensitive: true,
				Description: "sk_live_… veya sk_test_… ile başlar."},
			{Name: "publishable_key", Label: "Publishable Key", Type: modules.FieldText, Required: true},
			{Name: "webhook_secret", Label: "Webhook İmza Anahtarı", Type: modules.FieldPassword, Sensitive: true,
				Description: "whsec_… Stripe panelinden webhook oluşturunca verilir."},
			{Name: "statement_descriptor", Label: "Ekstre Açıklaması", Type: modules.FieldText, Default: "SMARTCP"},
		},
	}
}

// Type reports that Stripe collects payment off-site by default.
func (s *Stripe) Type() modules.GatewayType { return modules.GatewayRedirect }

const stripeAPI = "https://api.stripe.com/v1"

func (s *Stripe) call(ctx context.Context, cfg modules.GatewayConfig, method, path string, form url.Values, out any) error {
	if err := cfg.Params.Require("secret_key"); err != nil {
		return err
	}
	cl := modules.NewClient("stripe", 45*time.Second)
	cl.Action = path
	cl.Redact = []string{cfg.Params.Str("secret_key")}

	resp, err := cl.Do(ctx, modules.Request{
		Method: method,
		URL:    stripeAPI + path,
		Headers: map[string]string{
			"Authorization":  "Bearer " + cfg.Params.Str("secret_key"),
			"Stripe-Version": "2024-06-20",
		},
		Form:   form,
		Action: path,
	})
	if err != nil {
		return err
	}
	if !resp.OK() {
		var apiErr struct {
			Error struct {
				Type        string `json:"type"`
				Code        string `json:"code"`
				Message     string `json:"message"`
				DeclineCode string `json:"decline_code"`
			} `json:"error"`
		}
		_ = resp.JSON(&apiErr)
		return &modules.RemoteError{Module: "stripe", Action: path, Status: resp.Status,
			Code:    DefaultIfEmpty(apiErr.Error.DeclineCode, apiErr.Error.Code),
			Message: DefaultIfEmpty(apiErr.Error.Message, strings.TrimSpace(resp.Text()))}
	}
	if out == nil {
		return nil
	}
	return resp.JSON(out)
}

// Checkout creates a Stripe Checkout session and returns its hosted URL.
func (s *Stripe) Checkout(ctx context.Context, req modules.PaymentRequest) (modules.PaymentForm, error) {
	cfg := req.Config
	currency := strings.ToLower(DefaultIfEmpty(req.Currency, "try"))

	form := url.Values{}
	form.Set("mode", "payment")
	form.Set("success_url", cfg.ReturnURL)
	form.Set("cancel_url", cfg.CancelURL)
	form.Set("client_reference_id", InvoiceRef(req.InvoiceID))
	form.Set("customer_email", req.Email)
	form.Set("metadata[invoice_id]", strconv.FormatUint(uint64(req.InvoiceID), 10))
	form.Set("metadata[client_id]", strconv.FormatUint(uint64(req.ClientID), 10))
	form.Set("payment_intent_data[metadata][invoice_id]", strconv.FormatUint(uint64(req.InvoiceID), 10))

	// Individual basket lines keep the Stripe receipt readable; when the items
	// do not add up (rounding, credits) a single summary line is used instead.
	lineTotal := decimal.Zero
	for _, item := range req.Items {
		lineTotal = lineTotal.Add(item.Amount.Mul(decimal.NewFromInt(int64(item.Quantity))))
	}
	if len(req.Items) > 0 && lineTotal.Equal(req.Amount) {
		for i, item := range req.Items {
			p := fmt.Sprintf("line_items[%d]", i)
			form.Set(p+"[quantity]", strconv.Itoa(item.Quantity))
			form.Set(p+"[price_data][currency]", currency)
			form.Set(p+"[price_data][unit_amount]", strconv.FormatInt(MinorUnits(item.Amount, currency), 10))
			form.Set(p+"[price_data][product_data][name]", Truncate(item.Name, 250))
		}
	} else {
		form.Set("line_items[0][quantity]", "1")
		form.Set("line_items[0][price_data][currency]", currency)
		form.Set("line_items[0][price_data][unit_amount]", strconv.FormatInt(MinorUnits(req.Amount, currency), 10))
		form.Set("line_items[0][price_data][product_data][name]",
			Truncate(DefaultIfEmpty(req.Description, "Fatura "+req.InvoiceNumber), 250))
	}

	var out struct {
		ID  string `json:"id"`
		URL string `json:"url"`
	}
	if err := s.call(ctx, cfg, "POST", "/checkout/sessions", form, &out); err != nil {
		return modules.PaymentForm{}, err
	}
	return modules.PaymentForm{Method: "GET", URL: out.URL, ReferenceID: out.ID}, nil
}

// Capture charges a stored payment method without any customer interaction.
func (s *Stripe) Capture(ctx context.Context, req modules.PaymentRequest) (modules.CaptureResult, error) {
	if req.Token == "" {
		return modules.CaptureResult{}, fmt.Errorf("stripe: kayıtlı ödeme yöntemi bulunamadı")
	}
	currency := strings.ToLower(DefaultIfEmpty(req.Currency, "try"))

	// A stored token is "customer_id|payment_method_id"; off-session charges
	// need both so Stripe can apply the saved mandate.
	customerID, methodID, found := strings.Cut(req.Token, "|")
	if !found {
		methodID = req.Token
		customerID = ""
	}

	form := url.Values{}
	form.Set("amount", strconv.FormatInt(MinorUnits(req.Amount, currency), 10))
	form.Set("currency", currency)
	form.Set("payment_method", methodID)
	form.Set("confirm", "true")
	form.Set("off_session", "true")
	form.Set("description", Truncate(req.Description, 200))
	form.Set("metadata[invoice_id]", strconv.FormatUint(uint64(req.InvoiceID), 10))
	if customerID != "" {
		form.Set("customer", customerID)
	}
	if d := req.Config.Params.Str("statement_descriptor"); d != "" {
		form.Set("statement_descriptor_suffix", Truncate(d, 22))
	}

	var out struct {
		ID         string `json:"id"`
		Status     string `json:"status"`
		NextAction struct {
			RedirectToURL struct {
				URL string `json:"url"`
			} `json:"redirect_to_url"`
		} `json:"next_action"`
		Charges struct {
			Data []struct {
				ID      string `json:"id"`
				Receipt string `json:"receipt_url"`
			} `json:"data"`
		} `json:"charges"`
	}
	if err := s.call(ctx, req.Config, "POST", "/payment_intents", form, &out); err != nil {
		var remote *modules.RemoteError
		if ok := asRemote(err, &remote); ok {
			return modules.CaptureResult{Success: false, Declined: true, Message: remote.Message}, nil
		}
		return modules.CaptureResult{}, err
	}

	switch out.Status {
	case "succeeded":
		return modules.CaptureResult{Success: true, TransactionID: out.ID,
			Amount: req.Amount, Message: "Ödeme alındı"}, nil
	case "requires_action":
		return modules.CaptureResult{Success: false, TransactionID: out.ID,
			RedirectURL: out.NextAction.RedirectToURL.URL,
			Message:     "3D Secure doğrulaması gerekiyor"}, nil
	default:
		return modules.CaptureResult{Success: false, Declined: true, TransactionID: out.ID,
			Message: "Ödeme tamamlanamadı: " + out.Status}, nil
	}
}

// Tokenise vaults a card against a Stripe customer for future charges.
func (s *Stripe) Tokenise(ctx context.Context, req modules.PaymentRequest) (modules.TokenResult, error) {
	if req.Card == nil {
		return modules.TokenResult{}, fmt.Errorf("stripe: kart bilgisi gerekli")
	}

	// Raw card data may only be sent to Stripe from a PCI compliant server; the
	// hosted Checkout flow is preferred and this path exists for migrated
	// tokens and manual entry by staff.
	var customer struct {
		ID string `json:"id"`
	}
	if err := s.call(ctx, req.Config, "POST", "/customers", url.Values{
		"email":               {req.Email},
		"name":                {FullName(req.FirstName, req.LastName)},
		"metadata[client_id]": {strconv.FormatUint(uint64(req.ClientID), 10)},
	}, &customer); err != nil {
		return modules.TokenResult{}, err
	}

	var method struct {
		ID   string `json:"id"`
		Card struct {
			Brand    string `json:"brand"`
			Last4    string `json:"last4"`
			ExpMonth int    `json:"exp_month"`
			ExpYear  int    `json:"exp_year"`
		} `json:"card"`
	}
	if err := s.call(ctx, req.Config, "POST", "/payment_methods", url.Values{
		"type":            {"card"},
		"card[number]":    {req.Card.Number},
		"card[exp_month]": {strconv.Itoa(req.Card.ExpMonth)},
		"card[exp_year]":  {strconv.Itoa(req.Card.ExpYear)},
		"card[cvc]":       {req.Card.CVV},
	}, &method); err != nil {
		return modules.TokenResult{}, err
	}

	if err := s.call(ctx, req.Config, "POST", "/payment_methods/"+method.ID+"/attach",
		url.Values{"customer": {customer.ID}}, nil); err != nil {
		return modules.TokenResult{}, err
	}

	return modules.TokenResult{
		Token:       customer.ID + "|" + method.ID,
		CardType:    method.Card.Brand,
		LastFour:    method.Card.Last4,
		ExpiryMonth: method.Card.ExpMonth,
		ExpiryYear:  method.Card.ExpYear,
		Message:     "Kart kaydedildi",
	}, nil
}

// DeleteToken detaches a stored payment method.
func (s *Stripe) DeleteToken(ctx context.Context, cfg modules.GatewayConfig, token string) error {
	_, methodID, found := strings.Cut(token, "|")
	if !found {
		methodID = token
	}
	return s.call(ctx, cfg, "POST", "/payment_methods/"+methodID+"/detach", nil, nil)
}

// Refund returns money for a captured payment.
func (s *Stripe) Refund(ctx context.Context, cfg modules.GatewayConfig, transactionID string, amount decimal.Decimal, currency string) (modules.RefundResult, error) {
	form := url.Values{"payment_intent": {transactionID}}
	if !amount.IsZero() {
		form.Set("amount", strconv.FormatInt(MinorUnits(amount, currency), 10))
	}

	var out struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		Amount int64  `json:"amount"`
	}
	if err := s.call(ctx, cfg, "POST", "/refunds", form, &out); err != nil {
		return modules.RefundResult{}, err
	}
	return modules.RefundResult{
		Success:       out.Status == "succeeded" || out.Status == "pending",
		TransactionID: out.ID,
		Amount:        FromMinorUnits(out.Amount, currency),
		Message:       "İade işlendi: " + out.Status,
	}, nil
}

// HandleWebhook verifies the Stripe signature and normalises the event.
func (s *Stripe) HandleWebhook(ctx context.Context, cfg modules.GatewayConfig, r *http.Request) (modules.WebhookResult, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return modules.WebhookResult{}, fmt.Errorf("stripe: webhook gövdesi okunamadı: %w", err)
	}

	secret := cfg.Params.Str("webhook_secret")
	if secret == "" {
		return modules.WebhookResult{}, fmt.Errorf("%w: Stripe webhook imza anahtarı tanımlı değil", modules.ErrNotConfigured)
	}
	if err := verifyStripeSignature(r.Header.Get("Stripe-Signature"), body, secret); err != nil {
		return modules.WebhookResult{}, err
	}

	var event struct {
		Type string `json:"type"`
		Data struct {
			Object json.RawMessage `json:"object"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &event); err != nil {
		return modules.WebhookResult{}, fmt.Errorf("stripe: webhook çözümlenemedi: %w", err)
	}

	var obj struct {
		ID            string            `json:"id"`
		AmountTotal   int64             `json:"amount_total"`
		Amount        int64             `json:"amount"`
		Currency      string            `json:"currency"`
		PaymentIntent string            `json:"payment_intent"`
		ClientRef     string            `json:"client_reference_id"`
		Metadata      map[string]string `json:"metadata"`
		PaymentStatus string            `json:"payment_status"`
	}
	_ = json.Unmarshal(event.Data.Object, &obj)

	invoiceID := uint(0)
	if v, ok := obj.Metadata["invoice_id"]; ok {
		if n, convErr := strconv.ParseUint(v, 10, 64); convErr == nil {
			invoiceID = uint(n)
		}
	}
	if invoiceID == 0 {
		invoiceID = ParseInvoiceRef(obj.ClientRef)
	}

	amountUnits := obj.AmountTotal
	if amountUnits == 0 {
		amountUnits = obj.Amount
	}
	res := modules.WebhookResult{
		InvoiceID:     invoiceID,
		TransactionID: DefaultIfEmpty(obj.PaymentIntent, obj.ID),
		Amount:        FromMinorUnits(amountUnits, obj.Currency),
		Currency:      strings.ToUpper(obj.Currency),
		Response:      `{"received":true}`,
		ResponseCode:  http.StatusOK,
		Raw:           string(body),
	}

	switch event.Type {
	case "checkout.session.completed":
		if obj.PaymentStatus == "paid" {
			res.Event = modules.EventPaymentSucceeded
		} else {
			res.Event = modules.EventPaymentPending
		}
	case "payment_intent.succeeded", "charge.succeeded":
		res.Event = modules.EventPaymentSucceeded
	case "payment_intent.payment_failed", "charge.failed":
		res.Event = modules.EventPaymentFailed
	case "charge.refunded", "refund.created":
		res.Event = modules.EventRefunded
	case "charge.dispute.created":
		res.Event = modules.EventChargeback
	default:
		res.Event = modules.EventIgnored
	}
	res.Message = event.Type
	return res, nil
}

func asRemote(err error, target **modules.RemoteError) bool {
	e, ok := err.(*modules.RemoteError)
	if ok {
		*target = e
	}
	return ok
}
