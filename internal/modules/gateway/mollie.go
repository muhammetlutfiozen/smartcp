package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/smartcp/smartcp/internal/modules"
)

func init() { modules.RegisterGateway(&Mollie{}) }

// Mollie drives the Mollie Payments API v2, which covers iDEAL, SEPA, Bancontact
// and cards for the European market.
type Mollie struct{}

// Meta describes the module to the admin UI.
func (m *Mollie) Meta() modules.Meta {
	return modules.Meta{
		Name:            "mollie",
		DisplayName:     "Mollie",
		Kind:            modules.KindGateway,
		Version:         "1.0.0",
		Author:          "Smart CP",
		Description:     "Mollie ile iDEAL, SEPA, Bancontact ve kart ödemeleri; iade ve webhook desteği.",
		WHMCSEquivalent: []string{"mollie"},
		Capabilities: []string{
			modules.CapPayRedirect, modules.CapPayRefund, modules.CapPayWebhook,
			modules.CapPayRecurring, modules.CapPayCapture,
		},
		Fields: []modules.Field{
			{Name: "api_key", Label: "API Anahtarı", Type: modules.FieldPassword, Required: true, Sensitive: true,
				Description: "live_… veya test_… ile başlar."},
			{Name: "method", Label: "Ödeme Yöntemi", Type: modules.FieldDropdown,
				Options:     []string{"", "ideal", "creditcard", "banktransfer", "bancontact", "paypal", "sofort"},
				Description: "Boş bırakılırsa müşteri Mollie sayfasında seçer."},
			{Name: "locale", Label: "Dil", Type: modules.FieldText, Default: "tr_TR"},
		},
	}
}

// Type reports that Mollie collects payment off-site.
func (m *Mollie) Type() modules.GatewayType { return modules.GatewayRedirect }

const mollieAPI = "https://api.mollie.com/v2"

func (m *Mollie) call(ctx context.Context, cfg modules.GatewayConfig, method, path string, body any, out any) error {
	if err := cfg.Params.Require("api_key"); err != nil {
		return err
	}
	cl := modules.NewClient("mollie", 45*time.Second)
	cl.Action = path
	cl.Redact = []string{cfg.Params.Str("api_key")}

	resp, err := cl.Do(ctx, modules.Request{
		Method: method,
		URL:    mollieAPI + path,
		Headers: map[string]string{
			"Authorization": "Bearer " + cfg.Params.Str("api_key"),
			"Content-Type":  "application/json",
		},
		JSON:   body,
		Action: path,
	})
	if err != nil {
		return err
	}
	if !resp.OK() {
		var apiErr struct {
			Title  string `json:"title"`
			Detail string `json:"detail"`
		}
		_ = resp.JSON(&apiErr)
		return &modules.RemoteError{Module: "mollie", Action: path, Status: resp.Status,
			Code: apiErr.Title, Message: DefaultIfEmpty(apiErr.Detail, strings.TrimSpace(resp.Text()))}
	}
	if out == nil || len(resp.Body) == 0 {
		return nil
	}
	return resp.JSON(out)
}

// molliePayment is the subset of the payment resource Smart CP consumes.
type molliePayment struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Amount struct {
		Value    string `json:"value"`
		Currency string `json:"currency"`
	} `json:"amount"`
	Metadata map[string]string `json:"metadata"`
	Links    struct {
		Checkout struct {
			Href string `json:"href"`
		} `json:"checkout"`
	} `json:"_links"`
	Details struct {
		// Card and SEPA payments expose a reusable mandate for recurring charges.
		ConsumerAccount string `json:"consumerAccount"`
	} `json:"details"`
	CustomerID string `json:"customerId"`
	MandateID  string `json:"mandateId"`
}

// Checkout creates a Mollie payment and returns its checkout URL.
func (m *Mollie) Checkout(ctx context.Context, req modules.PaymentRequest) (modules.PaymentForm, error) {
	body := map[string]any{
		"amount": map[string]string{
			"currency": strings.ToUpper(DefaultIfEmpty(req.Currency, "EUR")),
			"value":    Amount2(req.Amount),
		},
		"description": Truncate(DefaultIfEmpty(req.Description, "Fatura "+req.InvoiceNumber), 255),
		"redirectUrl": req.Config.ReturnURL,
		"webhookUrl":  req.Config.NotifyURL,
		"locale":      req.Config.Params.StrOr("locale", "tr_TR"),
		"metadata": map[string]string{
			"invoice_id": strconv.FormatUint(uint64(req.InvoiceID), 10),
			"client_id":  strconv.FormatUint(uint64(req.ClientID), 10),
		},
	}
	if method := req.Config.Params.Str("method"); method != "" {
		body["method"] = method
	}

	var out molliePayment
	if err := m.call(ctx, req.Config, "POST", "/payments", body, &out); err != nil {
		return modules.PaymentForm{}, err
	}
	if out.Links.Checkout.Href == "" {
		return modules.PaymentForm{}, modules.Remote("mollie", "payments", "ödeme bağlantısı alınamadı")
	}
	return modules.PaymentForm{Method: "GET", URL: out.Links.Checkout.Href, ReferenceID: out.ID}, nil
}

// Capture charges a stored Mollie mandate for recurring billing.
func (m *Mollie) Capture(ctx context.Context, req modules.PaymentRequest) (modules.CaptureResult, error) {
	if req.Token == "" {
		return modules.CaptureResult{}, fmt.Errorf("mollie: kayıtlı ödeme yetkisi bulunamadı")
	}
	customerID, mandateID, found := strings.Cut(req.Token, "|")
	if !found {
		return modules.CaptureResult{}, fmt.Errorf("mollie: geçersiz ödeme yetkisi")
	}

	body := map[string]any{
		"amount": map[string]string{
			"currency": strings.ToUpper(DefaultIfEmpty(req.Currency, "EUR")),
			"value":    Amount2(req.Amount),
		},
		"description":  Truncate(req.Description, 255),
		"customerId":   customerID,
		"mandateId":    mandateID,
		"sequenceType": "recurring",
		"webhookUrl":   req.Config.NotifyURL,
		"metadata": map[string]string{
			"invoice_id": strconv.FormatUint(uint64(req.InvoiceID), 10),
		},
	}

	var out molliePayment
	if err := m.call(ctx, req.Config, "POST", "/payments", body, &out); err != nil {
		return modules.CaptureResult{}, err
	}
	switch out.Status {
	case "paid":
		return modules.CaptureResult{Success: true, TransactionID: out.ID,
			Amount: req.Amount, Message: "Ödeme alındı"}, nil
	case "pending", "open", "authorized":
		return modules.CaptureResult{Success: false, TransactionID: out.ID,
			Message: "Ödeme beklemede: " + out.Status}, nil
	default:
		return modules.CaptureResult{Success: false, Declined: true, TransactionID: out.ID,
			Message: "Ödeme reddedildi: " + out.Status}, nil
	}
}

// Refund returns money for a captured payment.
func (m *Mollie) Refund(ctx context.Context, cfg modules.GatewayConfig, transactionID string, amount decimal.Decimal, currency string) (modules.RefundResult, error) {
	var out struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		Amount struct {
			Value string `json:"value"`
		} `json:"amount"`
	}
	if err := m.call(ctx, cfg, "POST", "/payments/"+transactionID+"/refunds", map[string]any{
		"amount": map[string]string{
			"currency": strings.ToUpper(DefaultIfEmpty(currency, "EUR")),
			"value":    Amount2(amount),
		},
		"description": "Smart CP iadesi",
	}, &out); err != nil {
		return modules.RefundResult{}, err
	}
	refunded, _ := decimal.NewFromString(out.Amount.Value)
	return modules.RefundResult{
		Success: out.Status != "failed", TransactionID: out.ID,
		Amount: refunded, Message: "İade işlendi: " + out.Status,
	}, nil
}

// HandleWebhook resolves the payment Mollie referenced and normalises it.
// Mollie posts only the payment id, so the state is always fetched back.
func (m *Mollie) HandleWebhook(ctx context.Context, cfg modules.GatewayConfig, r *http.Request) (modules.WebhookResult, error) {
	paymentID := ""
	if err := r.ParseForm(); err == nil {
		paymentID = r.FormValue("id")
	}
	if paymentID == "" {
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<16))
		var payload struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(body, &payload)
		paymentID = payload.ID
	}
	if paymentID == "" {
		return modules.WebhookResult{}, fmt.Errorf("mollie: webhook ödeme kimliği içermiyor")
	}

	var payment molliePayment
	if err := m.call(ctx, cfg, "GET", "/payments/"+paymentID, nil, &payment); err != nil {
		return modules.WebhookResult{}, err
	}

	invoiceID := uint(0)
	if v, ok := payment.Metadata["invoice_id"]; ok {
		if n, err := strconv.ParseUint(v, 10, 64); err == nil {
			invoiceID = uint(n)
		}
	}
	amount, _ := decimal.NewFromString(payment.Amount.Value)

	res := modules.WebhookResult{
		InvoiceID:     invoiceID,
		TransactionID: payment.ID,
		Amount:        amount,
		Currency:      payment.Amount.Currency,
		Message:       payment.Status,
		ResponseCode:  http.StatusOK,
	}
	switch payment.Status {
	case "paid":
		res.Event = modules.EventPaymentSucceeded
	case "failed", "expired", "canceled":
		res.Event = modules.EventPaymentFailed
	case "open", "pending", "authorized":
		res.Event = modules.EventPaymentPending
	default:
		res.Event = modules.EventIgnored
	}
	return res, nil
}
