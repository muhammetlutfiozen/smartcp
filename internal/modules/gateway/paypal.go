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
	"sync"
	"time"

	"github.com/shopspring/decimal"

	"github.com/smartcp/smartcp/internal/modules"
)

func init() { modules.RegisterGateway(&PayPal{}) }

// PayPal drives the PayPal Orders v2 REST API.
// It replaces the WHMCS "paypal" and "paypalcheckout" gateway modules.
type PayPal struct {
	mu     sync.Mutex
	tokens map[string]paypalToken
}

type paypalToken struct {
	value   string
	expires time.Time
}

// Meta describes the module to the admin UI.
func (p *PayPal) Meta() modules.Meta {
	return modules.Meta{
		Name:            "paypal",
		DisplayName:     "PayPal",
		Kind:            modules.KindGateway,
		Version:         "1.0.0",
		Author:          "Smart CP",
		Description:     "PayPal Checkout ile ödeme alma, iade ve webhook desteği.",
		WHMCSEquivalent: []string{"paypal", "paypalcheckout", "paypalexpress"},
		Capabilities: []string{
			modules.CapPayRedirect, modules.CapPayRefund, modules.CapPayWebhook,
		},
		Fields: []modules.Field{
			{Name: "client_id", Label: "Client ID", Type: modules.FieldText, Required: true},
			{Name: "client_secret", Label: "Client Secret", Type: modules.FieldPassword, Required: true, Sensitive: true},
			{Name: "webhook_id", Label: "Webhook ID", Type: modules.FieldText,
				Description: "PayPal panelinde oluşturulan webhook kimliği; imza doğrulaması için gerekir."},
			{Name: "sandbox", Label: "Sandbox Modu", Type: modules.FieldCheckbox},
			{Name: "brand_name", Label: "Marka Adı", Type: modules.FieldText, Default: "Smart CP"},
		},
	}
}

// Type reports that PayPal collects payment off-site.
func (p *PayPal) Type() modules.GatewayType { return modules.GatewayRedirect }

func (p *PayPal) base(cfg modules.GatewayConfig) string {
	if cfg.Params.Bool("sandbox") || cfg.TestMode {
		return "https://api-m.sandbox.paypal.com"
	}
	return "https://api-m.paypal.com"
}

// accessToken fetches and caches an OAuth token per credential set.
func (p *PayPal) accessToken(ctx context.Context, cfg modules.GatewayConfig) (string, error) {
	if err := cfg.Params.Require("client_id", "client_secret"); err != nil {
		return "", err
	}
	key := cfg.Params.Str("client_id")

	p.mu.Lock()
	if p.tokens == nil {
		p.tokens = map[string]paypalToken{}
	}
	if t, ok := p.tokens[key]; ok && time.Now().Before(t.expires) {
		p.mu.Unlock()
		return t.value, nil
	}
	p.mu.Unlock()

	cl := modules.NewClient("paypal", 30*time.Second)
	cl.Action = "oauth2/token"
	cl.Redact = []string{cfg.Params.Str("client_secret")}

	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	resp, err := cl.Do(ctx, modules.Request{
		Method: "POST",
		URL:    p.base(cfg) + "/v1/oauth2/token",
		Headers: map[string]string{
			"Authorization": "Basic " + basicAuth(cfg.Params.Str("client_id"), cfg.Params.Str("client_secret")),
		},
		Form:   url.Values{"grant_type": {"client_credentials"}},
		Action: "oauth2/token",
	})
	if err != nil {
		return "", err
	}
	if !resp.OK() {
		return "", &modules.RemoteError{Module: "paypal", Action: "oauth2/token",
			Status: resp.Status, Message: strings.TrimSpace(resp.Text())}
	}
	if err := resp.JSON(&out); err != nil {
		return "", err
	}

	p.mu.Lock()
	// Refresh a minute early so an in-flight request never races the expiry.
	p.tokens[key] = paypalToken{
		value:   out.AccessToken,
		expires: time.Now().Add(time.Duration(out.ExpiresIn-60) * time.Second),
	}
	p.mu.Unlock()
	return out.AccessToken, nil
}

func (p *PayPal) call(ctx context.Context, cfg modules.GatewayConfig, method, path string, body any, out any) error {
	token, err := p.accessToken(ctx, cfg)
	if err != nil {
		return err
	}
	cl := modules.NewClient("paypal", 45*time.Second)
	cl.Action = path
	cl.Redact = []string{token, cfg.Params.Str("client_secret")}

	resp, err := cl.Do(ctx, modules.Request{
		Method: method,
		URL:    p.base(cfg) + path,
		Headers: map[string]string{
			"Authorization": "Bearer " + token,
			"Content-Type":  "application/json",
			"Prefer":        "return=representation",
		},
		JSON:   body,
		Action: path,
	})
	if err != nil {
		return err
	}
	if !resp.OK() {
		var apiErr struct {
			Name    string `json:"name"`
			Message string `json:"message"`
			Details []struct {
				Issue       string `json:"issue"`
				Description string `json:"description"`
			} `json:"details"`
		}
		_ = resp.JSON(&apiErr)
		msg := apiErr.Message
		if len(apiErr.Details) > 0 {
			msg += ": " + apiErr.Details[0].Description
		}
		return &modules.RemoteError{Module: "paypal", Action: path, Status: resp.Status,
			Code: apiErr.Name, Message: DefaultIfEmpty(msg, strings.TrimSpace(resp.Text()))}
	}
	if out == nil || len(resp.Body) == 0 {
		return nil
	}
	return resp.JSON(out)
}

// Checkout creates a PayPal order and returns its approval URL.
func (p *PayPal) Checkout(ctx context.Context, req modules.PaymentRequest) (modules.PaymentForm, error) {
	currency := strings.ToUpper(DefaultIfEmpty(req.Currency, "USD"))

	body := map[string]any{
		"intent": "CAPTURE",
		"purchase_units": []map[string]any{{
			"reference_id": InvoiceRef(req.InvoiceID),
			"custom_id":    strconv.FormatUint(uint64(req.InvoiceID), 10),
			"invoice_id":   req.InvoiceNumber,
			"description":  Truncate(DefaultIfEmpty(req.Description, "Fatura "+req.InvoiceNumber), 127),
			"amount": map[string]any{
				"currency_code": currency,
				"value":         Amount2(req.Amount),
			},
		}},
		"payment_source": map[string]any{
			"paypal": map[string]any{
				"experience_context": map[string]any{
					"brand_name":          req.Config.Params.StrOr("brand_name", "Smart CP"),
					"landing_page":        "LOGIN",
					"user_action":         "PAY_NOW",
					"shipping_preference": "NO_SHIPPING",
					"return_url":          req.Config.ReturnURL,
					"cancel_url":          req.Config.CancelURL,
				},
			},
		},
	}

	var out struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		Links  []struct {
			Href string `json:"href"`
			Rel  string `json:"rel"`
		} `json:"links"`
	}
	if err := p.call(ctx, req.Config, "POST", "/v2/checkout/orders", body, &out); err != nil {
		return modules.PaymentForm{}, err
	}
	for _, l := range out.Links {
		if l.Rel == "payer-action" || l.Rel == "approve" {
			return modules.PaymentForm{Method: "GET", URL: l.Href, ReferenceID: out.ID}, nil
		}
	}
	return modules.PaymentForm{}, modules.Remote("paypal", "orders", "onay bağlantısı alınamadı")
}

// CaptureOrder finalises an approved PayPal order. The client area calls this
// when the payer returns from PayPal with a token.
func (p *PayPal) CaptureOrder(ctx context.Context, cfg modules.GatewayConfig, orderID string) (modules.CaptureResult, error) {
	var out struct {
		ID            string `json:"id"`
		Status        string `json:"status"`
		PurchaseUnits []struct {
			CustomID string `json:"custom_id"`
			Payments struct {
				Captures []struct {
					ID     string `json:"id"`
					Status string `json:"status"`
					Amount struct {
						Value        string `json:"value"`
						CurrencyCode string `json:"currency_code"`
					} `json:"amount"`
					SellerReceivableBreakdown struct {
						PaypalFee struct {
							Value string `json:"value"`
						} `json:"paypal_fee"`
					} `json:"seller_receivable_breakdown"`
				} `json:"captures"`
			} `json:"payments"`
		} `json:"purchase_units"`
	}
	if err := p.call(ctx, cfg, "POST", "/v2/checkout/orders/"+orderID+"/capture", map[string]any{}, &out); err != nil {
		return modules.CaptureResult{}, err
	}
	if out.Status != "COMPLETED" {
		return modules.CaptureResult{Success: false, TransactionID: out.ID,
			Message: "PayPal siparişi tamamlanmadı: " + out.Status}, nil
	}
	if len(out.PurchaseUnits) == 0 || len(out.PurchaseUnits[0].Payments.Captures) == 0 {
		return modules.CaptureResult{Success: false, Message: "PayPal tahsilat kaydı bulunamadı"}, nil
	}

	c := out.PurchaseUnits[0].Payments.Captures[0]
	amount, _ := decimal.NewFromString(c.Amount.Value)
	fee, _ := decimal.NewFromString(c.SellerReceivableBreakdown.PaypalFee.Value)
	return modules.CaptureResult{
		Success: true, TransactionID: c.ID, Amount: amount, Fee: fee,
		Message: "PayPal ödemesi alındı",
	}, nil
}

// Refund returns money for a captured payment.
func (p *PayPal) Refund(ctx context.Context, cfg modules.GatewayConfig, transactionID string, amount decimal.Decimal, currency string) (modules.RefundResult, error) {
	body := map[string]any{}
	if !amount.IsZero() {
		body["amount"] = map[string]any{
			"value":         Amount2(amount),
			"currency_code": strings.ToUpper(currency),
		}
	}
	var out struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		Amount struct {
			Value string `json:"value"`
		} `json:"amount"`
	}
	if err := p.call(ctx, cfg, "POST", "/v2/payments/captures/"+transactionID+"/refund", body, &out); err != nil {
		return modules.RefundResult{}, err
	}
	refunded, _ := decimal.NewFromString(out.Amount.Value)
	return modules.RefundResult{
		Success:       out.Status == "COMPLETED" || out.Status == "PENDING",
		TransactionID: out.ID,
		Amount:        refunded,
		Message:       "İade işlendi: " + out.Status,
	}, nil
}

// HandleWebhook verifies a PayPal notification and normalises the event.
func (p *PayPal) HandleWebhook(ctx context.Context, cfg modules.GatewayConfig, r *http.Request) (modules.WebhookResult, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return modules.WebhookResult{}, fmt.Errorf("paypal: webhook gövdesi okunamadı: %w", err)
	}

	webhookID := cfg.Params.Str("webhook_id")
	if webhookID == "" {
		return modules.WebhookResult{}, fmt.Errorf("%w: PayPal webhook kimliği tanımlı değil", modules.ErrNotConfigured)
	}

	// PayPal verifies its own signatures server side; anything else would mean
	// re-implementing their certificate chain handling.
	var raw json.RawMessage = body
	verify := map[string]any{
		"auth_algo":         r.Header.Get("Paypal-Auth-Algo"),
		"cert_url":          r.Header.Get("Paypal-Cert-Url"),
		"transmission_id":   r.Header.Get("Paypal-Transmission-Id"),
		"transmission_sig":  r.Header.Get("Paypal-Transmission-Sig"),
		"transmission_time": r.Header.Get("Paypal-Transmission-Time"),
		"webhook_id":        webhookID,
		"webhook_event":     raw,
	}
	var verification struct {
		Status string `json:"verification_status"`
	}
	if err := p.call(ctx, cfg, "POST", "/v1/notifications/verify-webhook-signature", verify, &verification); err != nil {
		return modules.WebhookResult{}, err
	}
	if verification.Status != "SUCCESS" {
		return modules.WebhookResult{}, fmt.Errorf("paypal: webhook imzası doğrulanamadı")
	}

	var event struct {
		EventType string `json:"event_type"`
		Resource  struct {
			ID       string `json:"id"`
			CustomID string `json:"custom_id"`
			Status   string `json:"status"`
			Amount   struct {
				Value        string `json:"value"`
				CurrencyCode string `json:"currency_code"`
			} `json:"amount"`
			SellerReceivableBreakdown struct {
				PaypalFee struct {
					Value string `json:"value"`
				} `json:"paypal_fee"`
			} `json:"seller_receivable_breakdown"`
		} `json:"resource"`
	}
	if err := json.Unmarshal(body, &event); err != nil {
		return modules.WebhookResult{}, fmt.Errorf("paypal: webhook çözümlenemedi: %w", err)
	}

	invoiceID := uint(0)
	if n, convErr := strconv.ParseUint(event.Resource.CustomID, 10, 64); convErr == nil {
		invoiceID = uint(n)
	}
	amount, _ := decimal.NewFromString(event.Resource.Amount.Value)
	fee, _ := decimal.NewFromString(event.Resource.SellerReceivableBreakdown.PaypalFee.Value)

	res := modules.WebhookResult{
		InvoiceID:     invoiceID,
		TransactionID: event.Resource.ID,
		Amount:        amount,
		Fee:           fee,
		Currency:      event.Resource.Amount.CurrencyCode,
		Message:       event.EventType,
		Response:      "",
		ResponseCode:  http.StatusOK,
		Raw:           string(body),
	}
	switch event.EventType {
	case "PAYMENT.CAPTURE.COMPLETED", "CHECKOUT.ORDER.APPROVED":
		res.Event = modules.EventPaymentSucceeded
	case "PAYMENT.CAPTURE.DENIED", "PAYMENT.CAPTURE.DECLINED":
		res.Event = modules.EventPaymentFailed
	case "PAYMENT.CAPTURE.PENDING":
		res.Event = modules.EventPaymentPending
	case "PAYMENT.CAPTURE.REFUNDED":
		res.Event = modules.EventRefunded
	case "CUSTOMER.DISPUTE.CREATED":
		res.Event = modules.EventChargeback
	default:
		res.Event = modules.EventIgnored
	}
	return res, nil
}
