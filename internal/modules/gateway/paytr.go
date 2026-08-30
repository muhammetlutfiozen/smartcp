package gateway

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/smartcp/smartcp/internal/modules"
)

func init() { modules.RegisterGateway(&PayTR{}) }

// PayTR drives the PayTR iFrame API, the most common Turkish card acquirer for
// hosting companies. It replaces the community WHMCS PayTR gateway module.
type PayTR struct{}

// Meta describes the module to the admin UI.
func (p *PayTR) Meta() modules.Meta {
	return modules.Meta{
		Name:            "paytr",
		DisplayName:     "PayTR",
		Kind:            modules.KindGateway,
		Version:         "1.0.0",
		Author:          "Smart CP",
		Description:     "PayTR iFrame API ile kart ödemesi, taksit seçenekleri ve otomatik bildirim doğrulaması.",
		WHMCSEquivalent: []string{"paytr", "paytr_iframe"},
		Capabilities: []string{
			modules.CapPayRedirect, modules.CapPayWebhook, modules.CapPayRefund, modules.CapPay3DS,
		},
		Fields: []modules.Field{
			{Name: "merchant_id", Label: "Mağaza No", Type: modules.FieldText, Required: true},
			{Name: "merchant_key", Label: "Mağaza Key", Type: modules.FieldPassword, Required: true, Sensitive: true},
			{Name: "merchant_salt", Label: "Mağaza Salt", Type: modules.FieldPassword, Required: true, Sensitive: true},
			{Name: "test_mode", Label: "Test Modu", Type: modules.FieldCheckbox},
			{Name: "no_installment", Label: "Taksidi Kapat", Type: modules.FieldCheckbox},
			{Name: "max_installment", Label: "Azami Taksit", Type: modules.FieldDropdown,
				Options: []string{"0", "2", "3", "6", "9", "12"}, Default: "0",
				Description: "0 seçilirse PayTR'deki tanımlı azami taksit uygulanır."},
			{Name: "timeout_limit", Label: "Ödeme Süresi (dakika)", Type: modules.FieldNumber, Default: "30"},
		},
	}
}

// Type reports that PayTR collects payment on a hosted iframe.
func (p *PayTR) Type() modules.GatewayType { return modules.GatewayRedirect }

// hmacB64 renders the base64 HMAC-SHA256 PayTR uses for every signature.
func hmacB64(key, message string) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(message))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// orderID renders a PayTR merchant_oid. PayTR only accepts alphanumerics and
// rejects a reused id, so a timestamp suffix is appended.
func paytrOrderID(invoiceID uint) string {
	return fmt.Sprintf("SCP%d%d", invoiceID, time.Now().Unix())
}

// Checkout requests an iframe token and returns the hosted payment page.
func (p *PayTR) Checkout(ctx context.Context, req modules.PaymentRequest) (modules.PaymentForm, error) {
	cfg := req.Config
	if err := cfg.Params.Require("merchant_id", "merchant_key", "merchant_salt"); err != nil {
		return modules.PaymentForm{}, err
	}

	merchantID := cfg.Params.Str("merchant_id")
	merchantKey := cfg.Params.Str("merchant_key")
	merchantSalt := cfg.Params.Str("merchant_salt")

	currency := strings.ToUpper(DefaultIfEmpty(req.Currency, "TL"))
	if currency == "TRY" {
		currency = "TL"
	}
	amountKurus := strconv.FormatInt(MinorUnits(req.Amount, "TRY"), 10)

	// The basket is a base64 encoded JSON array of [name, price, quantity].
	basket := make([][]any, 0, len(req.Items)+1)
	sum := decimal.Zero
	for _, it := range req.Items {
		qty := maxI(it.Quantity, 1)
		line := it.Amount.Mul(decimal.NewFromInt(int64(qty)))
		sum = sum.Add(line)
		basket = append(basket, []any{Truncate(it.Name, 100), Amount2(it.Amount), qty})
	}
	if len(basket) == 0 || !sum.Equal(req.Amount) {
		basket = [][]any{{
			Truncate(DefaultIfEmpty(req.Description, "Fatura "+req.InvoiceNumber), 100),
			Amount2(req.Amount), 1,
		}}
	}
	basketJSON, err := json.Marshal(basket)
	if err != nil {
		return modules.PaymentForm{}, fmt.Errorf("paytr: sepet kodlanamadı: %w", err)
	}
	basketB64 := base64.StdEncoding.EncodeToString(basketJSON)

	oid := paytrOrderID(req.InvoiceID)
	userIP := DefaultIfEmpty(req.IPAddress, "127.0.0.1")
	noInstallment := "0"
	if cfg.Params.Bool("no_installment") {
		noInstallment = "1"
	}
	maxInstallment := strconv.Itoa(cfg.Params.Int("max_installment", 0))
	testMode := "0"
	if cfg.Params.Bool("test_mode") || cfg.TestMode {
		testMode = "1"
	}

	// The token signature covers this exact field order; changing it breaks it.
	hashStr := merchantID + userIP + oid + req.Email + amountKurus +
		basketB64 + noInstallment + maxInstallment + currency + testMode
	paytrToken := hmacB64(merchantKey, hashStr+merchantSalt)

	form := url.Values{
		"merchant_id":       {merchantID},
		"user_ip":           {userIP},
		"merchant_oid":      {oid},
		"email":             {req.Email},
		"payment_amount":    {amountKurus},
		"paytr_token":       {paytrToken},
		"user_basket":       {basketB64},
		"debug_on":          {"0"},
		"no_installment":    {noInstallment},
		"max_installment":   {maxInstallment},
		"user_name":         {DefaultIfEmpty(FullName(req.FirstName, req.LastName), "Musteri")},
		"user_address":      {DefaultIfEmpty(req.Address, "Bilinmiyor")},
		"user_phone":        {DefaultIfEmpty(req.Phone, "05000000000")},
		"merchant_ok_url":   {cfg.ReturnURL},
		"merchant_fail_url": {cfg.CancelURL},
		"timeout_limit":     {strconv.Itoa(cfg.Params.Int("timeout_limit", 30))},
		"currency":          {currency},
		"test_mode":         {testMode},
		"lang":              {"tr"},
	}

	cl := modules.NewClient("paytr", 45*time.Second)
	cl.Action = "get-token"
	cl.Redact = []string{merchantKey, merchantSalt}

	var out struct {
		Status string `json:"status"`
		Token  string `json:"token"`
		Reason string `json:"reason"`
	}
	resp, err := cl.Do(ctx, modules.Request{
		Method: "POST", URL: "https://www.paytr.com/odeme/api/get-token",
		Form: form, Action: "get-token",
	})
	if err != nil {
		return modules.PaymentForm{}, err
	}
	if err := resp.JSON(&out); err != nil {
		return modules.PaymentForm{}, err
	}
	if out.Status != "success" {
		return modules.PaymentForm{}, &modules.RemoteError{Module: "paytr", Action: "get-token",
			Message: DefaultIfEmpty(out.Reason, "token alınamadı")}
	}

	return modules.PaymentForm{
		Method:      "GET",
		URL:         "https://www.paytr.com/odeme/guvenli/" + out.Token,
		ReferenceID: oid,
	}, nil
}

// Refund returns money for a captured payment.
func (p *PayTR) Refund(ctx context.Context, cfg modules.GatewayConfig, transactionID string, amount decimal.Decimal, currency string) (modules.RefundResult, error) {
	if err := cfg.Params.Require("merchant_id", "merchant_key", "merchant_salt"); err != nil {
		return modules.RefundResult{}, err
	}
	merchantID := cfg.Params.Str("merchant_id")
	returnAmount := Amount2(amount)
	token := hmacB64(cfg.Params.Str("merchant_key"),
		merchantID+transactionID+returnAmount+cfg.Params.Str("merchant_salt"))

	cl := modules.NewClient("paytr", 45*time.Second)
	cl.Action = "refund"
	cl.Redact = []string{cfg.Params.Str("merchant_key"), cfg.Params.Str("merchant_salt")}

	var out struct {
		Status string `json:"status"`
		Err    string `json:"err_msg"`
		IsFull string `json:"is_full"`
	}
	resp, err := cl.Do(ctx, modules.Request{
		Method: "POST", URL: "https://www.paytr.com/odeme/iade",
		Form: url.Values{
			"merchant_id":   {merchantID},
			"merchant_oid":  {transactionID},
			"return_amount": {returnAmount},
			"paytr_token":   {token},
		},
		Action: "refund",
	})
	if err != nil {
		return modules.RefundResult{}, err
	}
	if err := resp.JSON(&out); err != nil {
		return modules.RefundResult{}, err
	}
	if out.Status != "success" {
		return modules.RefundResult{Success: false, Message: DefaultIfEmpty(out.Err, "iade başarısız")},
			&modules.RemoteError{Module: "paytr", Action: "refund", Message: out.Err}
	}
	return modules.RefundResult{Success: true, TransactionID: transactionID,
		Amount: amount, Message: "İade işlendi"}, nil
}

// HandleWebhook verifies and normalises the PayTR payment notification.
// PayTR retries until the endpoint answers with the literal string "OK".
func (p *PayTR) HandleWebhook(ctx context.Context, cfg modules.GatewayConfig, r *http.Request) (modules.WebhookResult, error) {
	if err := r.ParseForm(); err != nil {
		return modules.WebhookResult{}, fmt.Errorf("paytr: bildirim çözümlenemedi: %w", err)
	}
	if err := cfg.Params.Require("merchant_key", "merchant_salt"); err != nil {
		return modules.WebhookResult{}, err
	}

	oid := r.FormValue("merchant_oid")
	status := r.FormValue("status")
	totalAmount := r.FormValue("total_amount")
	suppliedHash := r.FormValue("hash")

	expected := hmacB64(cfg.Params.Str("merchant_key"),
		oid+cfg.Params.Str("merchant_salt")+status+totalAmount)
	if !hmac.Equal([]byte(expected), []byte(suppliedHash)) {
		return modules.WebhookResult{}, fmt.Errorf("paytr: bildirim imzası doğrulanamadı")
	}

	units, _ := strconv.ParseInt(totalAmount, 10, 64)
	res := modules.WebhookResult{
		InvoiceID:     paytrInvoiceID(oid),
		TransactionID: oid,
		Amount:        FromMinorUnits(units, "TRY"),
		Currency:      "TRY",
		// PayTR requires this exact body, otherwise it keeps retrying.
		Response:     "OK",
		ResponseCode: http.StatusOK,
		Raw:          r.Form.Encode(),
	}
	if status == "success" {
		res.Event = modules.EventPaymentSucceeded
		res.Message = "PayTR ödemesi onaylandı"
		if fee := r.FormValue("payment_amount"); fee != "" {
			if paid, err := strconv.ParseInt(fee, 10, 64); err == nil && paid > 0 {
				res.Fee = FromMinorUnits(units-paid, "TRY")
			}
		}
	} else {
		res.Event = modules.EventPaymentFailed
		res.Message = "PayTR ödemesi başarısız: " + r.FormValue("failed_reason_msg")
	}
	return res, nil
}

// paytrInvoiceID extracts the invoice id from a PayTR order id, which carries a
// numeric timestamp suffix directly appended to the id with no separator.
func paytrInvoiceID(oid string) uint {
	trimmed := strings.TrimPrefix(oid, "SCP")
	// The suffix is a 10 digit unix timestamp; whatever precedes it is the id.
	if len(trimmed) > 10 {
		if n, err := strconv.ParseUint(trimmed[:len(trimmed)-10], 10, 64); err == nil {
			return uint(n)
		}
	}
	n, err := strconv.ParseUint(trimmed, 10, 64)
	if err != nil {
		return 0
	}
	return uint(n)
}
