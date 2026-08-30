package gateway

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/smartcp/smartcp/internal/modules"
)

func init() { modules.RegisterGateway(&Iyzico{}) }

// Iyzico drives iyzico's Checkout Form API with HmacSHA256 (v2) authentication.
// It is the Turkish market counterpart of the WHMCS iyzico gateway module.
type Iyzico struct{}

// Meta describes the module to the admin UI.
func (i *Iyzico) Meta() modules.Meta {
	return modules.Meta{
		Name:            "iyzico",
		DisplayName:     "iyzico",
		Kind:            modules.KindGateway,
		Version:         "1.0.0",
		Author:          "Smart CP",
		Description:     "iyzico Checkout Form ile 3D Secure kart ödemesi, taksit ve iade desteği.",
		WHMCSEquivalent: []string{"iyzico", "iyzipay"},
		Capabilities: []string{
			modules.CapPayRedirect, modules.CapPayRefund, modules.CapPayWebhook, modules.CapPay3DS,
		},
		Fields: []modules.Field{
			{Name: "api_key", Label: "API Key", Type: modules.FieldText, Required: true},
			{Name: "secret_key", Label: "Secret Key", Type: modules.FieldPassword, Required: true, Sensitive: true},
			{Name: "sandbox", Label: "Sandbox Modu", Type: modules.FieldCheckbox},
			{Name: "installment", Label: "Taksit Desteği", Type: modules.FieldCheckbox, Default: "1"},
			{Name: "max_installment", Label: "Azami Taksit", Type: modules.FieldDropdown,
				Options: []string{"1", "2", "3", "6", "9", "12"}, Default: "12"},
		},
	}
}

// Type reports that iyzico collects payment on a hosted form.
func (i *Iyzico) Type() modules.GatewayType { return modules.GatewayRedirect }

func (i *Iyzico) base(cfg modules.GatewayConfig) string {
	if cfg.Params.Bool("sandbox") || cfg.TestMode {
		return "https://sandbox-api.iyzipay.com"
	}
	return "https://api.iyzipay.com"
}

// authHeader builds the IYZWSv2 authorization value. The signature covers the
// random key, the request path and the exact request body bytes.
func iyzicoAuth(apiKey, secretKey, randomKey, uriPath string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secretKey))
	mac.Write([]byte(randomKey + uriPath + string(body)))
	signature := hex.EncodeToString(mac.Sum(nil))

	params := strings.Join([]string{
		"apiKey:" + apiKey,
		"randomKey:" + randomKey,
		"signature:" + signature,
	}, "&")
	return "IYZWSv2 " + base64.StdEncoding.EncodeToString([]byte(params))
}

func randomKey() string {
	const alphabet = "0123456789abcdefghijklmnopqrstuvwxyz"
	b := make([]byte, 16)
	for idx := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			panic("iyzico: secure random unavailable: " + err.Error())
		}
		b[idx] = alphabet[n.Int64()]
	}
	return strconv.FormatInt(time.Now().UnixMilli(), 10) + string(b)
}

func (i *Iyzico) call(ctx context.Context, cfg modules.GatewayConfig, path string, payload any, out any) error {
	if err := cfg.Params.Require("api_key", "secret_key"); err != nil {
		return err
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("iyzico: istek kodlanamadı: %w", err)
	}

	rk := randomKey()
	cl := modules.NewClient("iyzico", 45*time.Second)
	cl.Action = path
	cl.Redact = []string{cfg.Params.Str("secret_key"), cfg.Params.Str("api_key")}

	resp, err := cl.Do(ctx, modules.Request{
		Method: "POST",
		URL:    i.base(cfg) + path,
		Headers: map[string]string{
			"Authorization": iyzicoAuth(cfg.Params.Str("api_key"), cfg.Params.Str("secret_key"), rk, path, body),
			"x-iyzi-rnd":    rk,
			"Content-Type":  "application/json",
		},
		Body:   body,
		Action: path,
	})
	if err != nil {
		return err
	}
	if !resp.OK() {
		return &modules.RemoteError{Module: "iyzico", Action: path, Status: resp.Status,
			Message: strings.TrimSpace(resp.Text())}
	}

	var probe struct {
		Status       string `json:"status"`
		ErrorCode    string `json:"errorCode"`
		ErrorMessage string `json:"errorMessage"`
	}
	_ = resp.JSON(&probe)
	if probe.Status == "failure" {
		return &modules.RemoteError{Module: "iyzico", Action: path,
			Code: probe.ErrorCode, Message: DefaultIfEmpty(probe.ErrorMessage, "işlem başarısız")}
	}
	if out == nil {
		return nil
	}
	return resp.JSON(out)
}

// buyer renders the payer block iyzico requires for every payment.
func iyzicoBuyer(req modules.PaymentRequest) map[string]any {
	return map[string]any{
		"id":                  strconv.FormatUint(uint64(req.ClientID), 10),
		"name":                DefaultIfEmpty(req.FirstName, "Musteri"),
		"surname":             DefaultIfEmpty(req.LastName, "Hesabi"),
		"gsmNumber":           DefaultIfEmpty(req.Phone, "+905000000000"),
		"email":               req.Email,
		"identityNumber":      DefaultIfEmpty(req.TaxID, "11111111111"),
		"registrationAddress": DefaultIfEmpty(req.Address, "Bilinmiyor"),
		"ip":                  DefaultIfEmpty(req.IPAddress, "127.0.0.1"),
		"city":                DefaultIfEmpty(req.City, "Istanbul"),
		"country":             DefaultIfEmpty(req.Country, "Turkey"),
		"zipCode":             req.PostCode,
	}
}

func iyzicoAddress(req modules.PaymentRequest) map[string]any {
	return map[string]any{
		"contactName": DefaultIfEmpty(FullName(req.FirstName, req.LastName), "Musteri"),
		"city":        DefaultIfEmpty(req.City, "Istanbul"),
		"country":     DefaultIfEmpty(req.Country, "Turkey"),
		"address":     DefaultIfEmpty(req.Address, "Bilinmiyor"),
		"zipCode":     req.PostCode,
	}
}

// basket renders the basket lines, forcing them to sum exactly to the invoice
// total because iyzico rejects any mismatch.
func iyzicoBasket(req modules.PaymentRequest) []map[string]any {
	if len(req.Items) == 0 {
		return []map[string]any{{
			"id":        InvoiceRef(req.InvoiceID),
			"name":      Truncate(DefaultIfEmpty(req.Description, "Fatura "+req.InvoiceNumber), 100),
			"category1": "Hosting",
			"itemType":  "VIRTUAL",
			"price":     Amount2(req.Amount),
		}}
	}

	items := make([]map[string]any, 0, len(req.Items))
	sum := decimal.Zero
	for idx, it := range req.Items {
		line := it.Amount.Mul(decimal.NewFromInt(int64(maxI(it.Quantity, 1))))
		sum = sum.Add(line)
		items = append(items, map[string]any{
			"id":        fmt.Sprintf("%s-%d", InvoiceRef(req.InvoiceID), idx+1),
			"name":      Truncate(it.Name, 100),
			"category1": DefaultIfEmpty(it.Category, "Hosting"),
			"itemType":  "VIRTUAL",
			"price":     Amount2(line),
		})
	}
	// Credit or rounding differences are reconciled on the last line.
	if diff := req.Amount.Sub(sum); !diff.IsZero() && len(items) > 0 {
		last := items[len(items)-1]
		current, _ := decimal.NewFromString(last["price"].(string))
		last["price"] = Amount2(current.Add(diff))
	}
	return items
}

// Checkout creates an iyzico Checkout Form and returns its hosted page.
func (i *Iyzico) Checkout(ctx context.Context, req modules.PaymentRequest) (modules.PaymentForm, error) {
	conversationID := InvoiceRef(req.InvoiceID) + "-" + strconv.FormatInt(time.Now().Unix(), 10)

	payload := map[string]any{
		"locale":              "tr",
		"conversationId":      conversationID,
		"price":               Amount2(req.Amount),
		"paidPrice":           Amount2(req.Amount),
		"currency":            strings.ToUpper(DefaultIfEmpty(req.Currency, "TRY")),
		"basketId":            InvoiceRef(req.InvoiceID),
		"paymentGroup":        "PRODUCT",
		"callbackUrl":         req.Config.NotifyURL,
		"enabledInstallments": iyzicoInstallments(req.Config),
		"buyer":               iyzicoBuyer(req),
		"shippingAddress":     iyzicoAddress(req),
		"billingAddress":      iyzicoAddress(req),
		"basketItems":         iyzicoBasket(req),
	}

	var out struct {
		Status              string `json:"status"`
		Token               string `json:"token"`
		CheckoutFormContent string `json:"checkoutFormContent"`
		PaymentPageURL      string `json:"paymentPageUrl"`
	}
	if err := i.call(ctx, req.Config, "/payment/iyzipos/checkoutform/initialize/auth/ecom", payload, &out); err != nil {
		return modules.PaymentForm{}, err
	}
	if out.PaymentPageURL != "" {
		return modules.PaymentForm{Method: "GET", URL: out.PaymentPageURL, ReferenceID: out.Token}, nil
	}
	// Older accounts only receive the embeddable script form.
	return modules.PaymentForm{Method: "POST", HTML: out.CheckoutFormContent, ReferenceID: out.Token}, nil
}

func iyzicoInstallments(cfg modules.GatewayConfig) []int {
	if !cfg.Params.Bool("installment") {
		return []int{1}
	}
	max := cfg.Params.Int("max_installment", 12)
	out := []int{1}
	for _, n := range []int{2, 3, 6, 9, 12} {
		if n <= max {
			out = append(out, n)
		}
	}
	return out
}

// Retrieve looks up the outcome of a checkout form by its token. The client
// area calls this when the payer returns from iyzico.
func (i *Iyzico) Retrieve(ctx context.Context, cfg modules.GatewayConfig, token string) (modules.CaptureResult, error) {
	var out struct {
		Status            string `json:"status"`
		PaymentStatus     string `json:"paymentStatus"`
		PaymentID         string `json:"paymentId"`
		BasketID          string `json:"basketId"`
		PaidPrice         string `json:"paidPrice"`
		Currency          string `json:"currency"`
		IyziCommissionFee string `json:"iyziCommissionFee"`
		ErrorMessage      string `json:"errorMessage"`
	}
	if err := i.call(ctx, cfg, "/payment/iyzipos/checkoutform/auth/ecom/detail",
		map[string]any{"locale": "tr", "token": token}, &out); err != nil {
		return modules.CaptureResult{}, err
	}

	amount, _ := decimal.NewFromString(out.PaidPrice)
	fee, _ := decimal.NewFromString(out.IyziCommissionFee)
	if out.PaymentStatus != "SUCCESS" {
		return modules.CaptureResult{
			Success: false, Declined: true, TransactionID: out.PaymentID,
			Message: DefaultIfEmpty(out.ErrorMessage, "Ödeme tamamlanmadı: "+out.PaymentStatus),
		}, nil
	}
	return modules.CaptureResult{
		Success: true, TransactionID: out.PaymentID, Amount: amount, Fee: fee,
		Message: "iyzico ödemesi alındı",
	}, nil
}

// Refund returns money for a captured payment.
func (i *Iyzico) Refund(ctx context.Context, cfg modules.GatewayConfig, transactionID string, amount decimal.Decimal, currency string) (modules.RefundResult, error) {
	var out struct {
		Status    string `json:"status"`
		PaymentID string `json:"paymentId"`
		Price     string `json:"price"`
	}
	// iyzico refunds are issued against the payment transaction id.
	if err := i.call(ctx, cfg, "/payment/refund", map[string]any{
		"locale":               "tr",
		"conversationId":       transactionID,
		"paymentTransactionId": transactionID,
		"price":                Amount2(amount),
		"currency":             strings.ToUpper(DefaultIfEmpty(currency, "TRY")),
		"ip":                   "127.0.0.1",
	}, &out); err != nil {
		return modules.RefundResult{}, err
	}
	refunded, _ := decimal.NewFromString(out.Price)
	return modules.RefundResult{
		Success: out.Status == "success", TransactionID: out.PaymentID,
		Amount: refunded, Message: "İade işlendi",
	}, nil
}

// HandleWebhook processes the callback iyzico posts after a checkout form.
func (i *Iyzico) HandleWebhook(ctx context.Context, cfg modules.GatewayConfig, r *http.Request) (modules.WebhookResult, error) {
	if err := r.ParseForm(); err != nil {
		return modules.WebhookResult{}, fmt.Errorf("iyzico: callback çözümlenemedi: %w", err)
	}
	token := r.FormValue("token")
	if token == "" {
		// Newer notification webhooks arrive as JSON instead of a form post.
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		var payload struct {
			Token         string `json:"token"`
			PaymentID     string `json:"paymentId"`
			Status        string `json:"status"`
			IyziEventType string `json:"iyziEventType"`
		}
		_ = json.Unmarshal(body, &payload)
		token = payload.Token
		if token == "" {
			return modules.WebhookResult{Event: modules.EventIgnored,
				Response: "OK", ResponseCode: http.StatusOK, Raw: string(body)}, nil
		}
	}

	// The callback carries no amount, so the authoritative result is fetched
	// back from iyzico rather than trusted from the request.
	result, err := i.Retrieve(ctx, cfg, token)
	if err != nil {
		return modules.WebhookResult{}, err
	}

	var detail struct {
		BasketID string `json:"basketId"`
	}
	_ = i.call(ctx, cfg, "/payment/iyzipos/checkoutform/auth/ecom/detail",
		map[string]any{"locale": "tr", "token": token}, &detail)

	res := modules.WebhookResult{
		InvoiceID:     ParseInvoiceRef(detail.BasketID),
		TransactionID: result.TransactionID,
		Amount:        result.Amount,
		Fee:           result.Fee,
		Currency:      strings.ToUpper(DefaultIfEmpty(cfg.Params.Str("currency"), "TRY")),
		Message:       result.Message,
		Response:      "OK",
		ResponseCode:  http.StatusOK,
	}
	if result.Success {
		res.Event = modules.EventPaymentSucceeded
	} else {
		res.Event = modules.EventPaymentFailed
	}
	return res, nil
}

func maxI(a, b int) int {
	if a > b {
		return a
	}
	return b
}
