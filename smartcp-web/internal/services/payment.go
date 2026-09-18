package services

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/modules"
)

// PaymentService bridges invoices and the payment gateway modules.
type PaymentService struct{ c *Container }

// gatewayConfig loads and decrypts a gateway's settings.
func (s *PaymentService) gatewayConfig(ctx context.Context, name string, invoiceID uint) (modules.GatewayModule, modules.GatewayConfig, error) {
	var row models.Gateway
	if err := s.c.DB.WithContext(ctx).Where("module = ?", name).First(&row).Error; err != nil {
		return nil, modules.GatewayConfig{}, httpx.NotFound("Ödeme yöntemi bulunamadı: " + name)
	}
	if !row.Active {
		return nil, modules.GatewayConfig{}, httpx.BadRequest("Bu ödeme yöntemi devre dışı")
	}

	mod, err := s.c.Registry.Gateway(name)
	if err != nil {
		return nil, modules.GatewayConfig{}, httpx.NotFound(err.Error())
	}

	base := strings.TrimRight(s.c.Cfg.App.ClientURL, "/")
	ref := strconv.FormatUint(uint64(invoiceID), 10)
	cfg := modules.GatewayConfig{
		ID:        row.ID,
		Module:    row.Module,
		Name:      row.DisplayName,
		TestMode:  row.TestMode,
		Params:    modules.Params(s.c.Cipher.DecryptMap(row.Settings)),
		ReturnURL: base + "/panel/payment/return?invoice=" + ref + "&gateway=" + name,
		CancelURL: base + "/panel/invoices/" + ref + "?status=cancelled",
		NotifyURL: strings.TrimRight(s.c.Cfg.App.URL, "/") + "/api/v1/webhooks/gateway/" + name,
	}
	return mod, cfg, nil
}

// Gateways lists the payment methods offered to clients.
func (s *PaymentService) Gateways(ctx context.Context, activeOnly bool) ([]models.Gateway, error) {
	q := s.c.DB.WithContext(ctx).Model(&models.Gateway{})
	if activeOnly {
		q = q.Where("active = ?", true)
	}
	var out []models.Gateway
	if err := q.Order("sort_order asc, name asc").Find(&out).Error; err != nil {
		return nil, httpx.FromDB(err)
	}
	return out, nil
}

// StartCheckout hands the client the payment step for an invoice.
func (s *PaymentService) StartCheckout(ctx context.Context, invoiceID uint, gatewayName, clientIP string) (*modules.PaymentForm, error) {
	invoice, err := s.c.Invoices.Get(ctx, invoiceID)
	if err != nil {
		return nil, err
	}
	if invoice.Status == models.InvoicePaid {
		return nil, httpx.BadRequest("Bu fatura zaten ödenmiş")
	}
	if invoice.Status == models.InvoiceCancelled {
		return nil, httpx.BadRequest("İptal edilmiş fatura ödenemez")
	}
	if !invoice.Balance().IsPositive() {
		return nil, httpx.BadRequest("Faturada ödenecek tutar kalmadı")
	}

	client, err := s.c.Clients.Get(ctx, invoice.ClientID)
	if err != nil {
		return nil, err
	}
	if gatewayName == "" {
		gatewayName = invoice.PaymentMethod
	}
	mod, cfg, err := s.gatewayConfig(ctx, gatewayName, invoice.ID)
	if err != nil {
		return nil, err
	}

	req := modules.PaymentRequest{
		Config:        cfg,
		InvoiceID:     invoice.ID,
		InvoiceNumber: invoice.Number,
		ClientID:      client.ID,
		Amount:        invoice.Balance(),
		Currency:      invoice.Currency,
		Description:   "Fatura " + invoice.Number,
		DueDate:       invoice.DueDate,
		FirstName:     client.FirstName,
		LastName:      client.LastName,
		Email:         client.Email,
		Phone:         client.PhoneNumber,
		Address:       strings.TrimSpace(client.Address1 + " " + client.Address2),
		City:          client.City,
		State:         client.State,
		PostCode:      client.PostCode,
		Country:       client.Country,
		Company:       client.CompanyName,
		TaxID:         client.TaxID,
		IPAddress:     clientIP,
		Items:         s.basket(invoice),
	}

	form, err := mod.Checkout(ctx, req)
	if err != nil {
		return nil, httpx.BadRequest("Ödeme başlatılamadı: " + err.Error())
	}

	s.c.DB.WithContext(ctx).Model(invoice).Updates(map[string]any{
		"payment_method":   gatewayName,
		"payment_attempts": invoice.PaymentAttempts + 1,
	})
	return &form, nil
}

func (s *PaymentService) basket(invoice *models.Invoice) []modules.PaymentItem {
	items := make([]modules.PaymentItem, 0, len(invoice.Items))
	for _, item := range invoice.Items {
		qty := item.Quantity
		if qty < 1 {
			qty = 1
		}
		items = append(items, modules.PaymentItem{
			Name:     item.Description,
			Quantity: qty,
			Amount:   item.UnitAmount,
			Category: item.Type,
		})
	}
	return items
}

// HandleWebhook validates an inbound gateway callback and applies its effect.
// The returned body and status must be written to the gateway verbatim.
func (s *PaymentService) HandleWebhook(ctx context.Context, gatewayName string, r *http.Request) (body string, status int, err error) {
	mod, cfg, err := s.gatewayConfig(ctx, gatewayName, 0)
	if err != nil {
		return "", http.StatusNotFound, err
	}
	handler, ok := mod.(modules.WebhookHandler)
	if !ok {
		return "", http.StatusNotImplemented, httpx.BadRequest("Bu ödeme yöntemi bildirim desteklemiyor")
	}

	// The raw body is kept for the gateway log before the module consumes it:
	// when a payment goes missing, what actually arrived is the first thing an
	// operator needs to see.
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 256<<10))
	r.Body = io.NopCloser(bytes.NewReader(raw))
	entry := models.GatewayLog{
		Gateway: gatewayName, Payload: string(raw), ReceivedAt: time.Now(),
		IPAddress: httpx.ClientIP(r, s.c.Cfg.HTTP.TrustedProxies),
	}

	result, err := handler.HandleWebhook(ctx, cfg, r)
	if err != nil {
		s.c.Log.Warn("ödeme bildirimi reddedildi", "gateway", gatewayName, "error", err.Error())
		entry.Status, entry.Message = "failed", err.Error()
		s.c.DB.WithContext(ctx).Create(&entry)
		return "", http.StatusBadRequest, err
	}
	entry.Event, entry.InvoiceID, entry.Reference = string(result.Event), result.InvoiceID, result.TransactionID
	entry.Amount, entry.Message = result.Amount.String(), result.Message
	entry.Status = "success"
	if result.Event == modules.EventIgnored {
		entry.Status = "ignored"
	}
	s.c.DB.WithContext(ctx).Create(&entry)

	respBody, respCode := result.Response, result.ResponseCode
	if respCode == 0 {
		respCode = http.StatusOK
	}

	switch result.Event {
	case modules.EventPaymentSucceeded:
		if result.InvoiceID == 0 {
			s.c.Log.Warn("ödeme bildiriminde fatura eşleşmedi",
				"gateway", gatewayName, "transaction", result.TransactionID)
			return respBody, respCode, nil
		}
		if _, err := s.c.Invoices.AddPayment(ctx, result.InvoiceID, result.Amount,
			gatewayName, result.TransactionID, result.Fee); err != nil {
			s.c.Log.Error("ödeme faturaya işlenemedi",
				"invoice_id", result.InvoiceID, "error", err.Error())
			return respBody, respCode, nil
		}

	case modules.EventPaymentFailed:
		s.c.Notify.Dispatch(ctx, EventPaymentFailed, modules.Notification{
			Title:   "Ödeme başarısız",
			Message: fmt.Sprintf("%s üzerinden %d numaralı fatura ödemesi başarısız: %s", gatewayName, result.InvoiceID, result.Message),
			Level:   modules.LevelWarning,
		})

	case modules.EventRefunded:
		s.c.Activity.Recordf(ctx, "payment.refunded", "invoice", result.InvoiceID,
			"%s üzerinden iade bildirimi alındı: %s", gatewayName, result.TransactionID)

	case modules.EventChargeback:
		// A dispute is a case to work, not just an alert: it gets a record
		// staff can resolve, with the money and the customer attached.
		dispute := models.Dispute{
			Gateway: gatewayName, InvoiceID: result.InvoiceID, TransactionID: result.TransactionID,
			Amount: result.Amount, Currency: result.Currency, Reason: result.Message,
			Status: "open", OpenedAt: time.Now(),
		}
		var invoice models.Invoice
		if result.InvoiceID > 0 && s.c.DB.WithContext(ctx).First(&invoice, result.InvoiceID).Error == nil {
			dispute.ClientID = invoice.ClientID
			if dispute.Currency == "" {
				dispute.Currency = invoice.Currency
			}
		}
		s.c.DB.WithContext(ctx).Create(&dispute)
		s.c.Notify.Dispatch(ctx, EventPaymentFailed, modules.Notification{
			Title:   "Ters ibraz (chargeback) bildirimi",
			Message: fmt.Sprintf("%d numaralı fatura için itiraz açıldı.", result.InvoiceID),
			Level:   modules.LevelError,
			URL:     s.c.AdminLink("/disputes"),
		})
	}
	return respBody, respCode, nil
}

// CaptureStored charges a client's stored payment method for an invoice.
// This is what the automated recurring billing task calls.
func (s *PaymentService) CaptureStored(ctx context.Context, invoiceID uint) (*modules.CaptureResult, error) {
	invoice, err := s.c.Invoices.Get(ctx, invoiceID)
	if err != nil {
		return nil, err
	}
	if invoice.Status != models.InvoiceUnpaid {
		return nil, httpx.BadRequest("Sadece ödenmemiş faturalar için tahsilat yapılabilir")
	}

	client, err := s.c.Clients.Get(ctx, invoice.ClientID)
	if err != nil {
		return nil, err
	}
	if client.DisableAutoCC {
		return nil, httpx.BadRequest("Bu müşteride otomatik tahsilat kapalı")
	}

	var method models.PayMethod
	err = s.c.DB.WithContext(ctx).
		Where("client_id = ? AND valid = ?", client.ID, true).
		Order("is_default desc, id desc").First(&method).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, httpx.BadRequest("Müşterinin kayıtlı ödeme yöntemi yok")
	}
	if err != nil {
		return nil, httpx.FromDB(err)
	}
	if method.Expired(time.Now()) {
		return nil, httpx.BadRequest("Kayıtlı kartın süresi dolmuş")
	}

	mod, cfg, err := s.gatewayConfig(ctx, method.Gateway, invoice.ID)
	if err != nil {
		return nil, err
	}
	capturer, ok := mod.(modules.Capturer)
	if !ok {
		return nil, httpx.BadRequest("Bu ödeme yöntemi otomatik tahsilatı desteklemiyor")
	}

	result, err := capturer.Capture(ctx, modules.PaymentRequest{
		Config:        cfg,
		InvoiceID:     invoice.ID,
		InvoiceNumber: invoice.Number,
		ClientID:      client.ID,
		Amount:        invoice.Balance(),
		Currency:      invoice.Currency,
		Description:   "Fatura " + invoice.Number,
		Token:         s.c.Cipher.MustDecrypt(method.GatewayToken),
		Email:         client.Email,
		FirstName:     client.FirstName,
		LastName:      client.LastName,
	})

	now := time.Now()
	s.c.DB.WithContext(ctx).Model(invoice).Updates(map[string]any{
		"last_capture_attempt": now,
		"payment_attempts":     invoice.PaymentAttempts + 1,
	})

	if err != nil {
		return nil, httpx.BadRequest("Tahsilat başarısız: " + err.Error())
	}
	if !result.Success {
		if result.Declined {
			go s.c.Mail.SendTemplate(context.WithoutCancel(ctx), "credit_card_payment_failed", client.ID,
				map[string]any{"invoice_number": invoice.Number, "reason": result.Message})
		}
		return &result, nil
	}

	if _, err := s.c.Invoices.AddPayment(ctx, invoice.ID, result.Amount,
		method.Gateway, result.TransactionID, result.Fee); err != nil {
		return nil, err
	}
	return &result, nil
}

// Refund returns money for a settled invoice, either through the gateway or as
// account credit.
func (s *PaymentService) Refund(ctx context.Context, transactionID uint, amount models.Money, reason string, toCredit bool) (*models.Refund, error) {
	var txn models.Transaction
	if err := s.c.DB.WithContext(ctx).First(&txn, transactionID).Error; err != nil {
		return nil, httpx.NotFound("İşlem bulunamadı")
	}
	if txn.Refunded {
		return nil, httpx.BadRequest("Bu işlem zaten iade edilmiş")
	}
	if amount.IsZero() || amount.GreaterThan(txn.Amount) {
		amount = txn.Amount
	}

	refund := models.Refund{
		TransactionID: txn.ID,
		InvoiceID:     txn.InvoiceID,
		ClientID:      txn.ClientID,
		AdminID:       actorAdminID(ctx),
		Amount:        amount,
		Reason:        reason,
		Date:          time.Now(),
		Type:          "credit",
	}

	if toCredit {
		if _, err := s.c.Clients.AddCredit(ctx, txn.ClientID, amount,
			"İade: "+reason); err != nil {
			return nil, err
		}
	} else {
		mod, cfg, err := s.gatewayConfig(ctx, txn.Gateway, txn.InvoiceID)
		if err != nil {
			return nil, err
		}
		refunder, ok := mod.(modules.Refunder)
		if !ok {
			return nil, httpx.BadRequest("Bu ödeme yöntemi programatik iade desteklemiyor. Krediye iade seçeneğini kullanın.")
		}
		result, err := refunder.Refund(ctx, cfg, txn.TransactionID, amount, txn.Currency)
		if err != nil {
			return nil, httpx.BadRequest("İade başarısız: " + err.Error())
		}
		if !result.Success {
			return nil, httpx.BadRequest("İade reddedildi: " + result.Message)
		}
		refund.Type = "gateway"
		refund.RemoteID = result.TransactionID
	}

	err := s.c.Tx(ctx, func(tx *gorm.DB) error {
		if err := tx.Create(&refund).Error; err != nil {
			return err
		}
		if err := tx.Model(&txn).Update("refunded", true).Error; err != nil {
			return err
		}
		if txn.InvoiceID > 0 {
			now := time.Now()
			return tx.Model(&models.Invoice{}).Where("id = ?", txn.InvoiceID).
				Updates(map[string]any{"status": models.InvoiceRefunded, "date_refunded": now}).Error
		}
		return nil
	})
	if err != nil {
		return nil, httpx.FromDB(err)
	}

	s.c.Activity.Recordf(ctx, "payment.refund", "transaction", txn.ID,
		"İade yapıldı: %s (%s)", amount.StringFixed(2), refund.Type)
	return &refund, nil
}

// AddManualPayment records a payment received outside the platform.
func (s *PaymentService) AddManualPayment(ctx context.Context, invoiceID uint, amount models.Money,
	gateway, transID string, fees models.Money) (*models.Invoice, error) {
	if gateway == "" {
		gateway = "banktransfer"
	}
	return s.c.Invoices.AddPayment(ctx, invoiceID, amount, gateway, transID, fees)
}

// StoreCard vaults a card against a client for recurring billing.
func (s *PaymentService) StoreCard(ctx context.Context, clientID uint, gatewayName string, card modules.Card, makeDefault bool) (*models.PayMethod, error) {
	client, err := s.c.Clients.Get(ctx, clientID)
	if err != nil {
		return nil, err
	}
	mod, cfg, err := s.gatewayConfig(ctx, gatewayName, 0)
	if err != nil {
		return nil, err
	}
	tokeniser, ok := mod.(modules.Tokeniser)
	if !ok {
		return nil, httpx.BadRequest("Bu ödeme yöntemi kart saklamayı desteklemiyor")
	}

	result, err := tokeniser.Tokenise(ctx, modules.PaymentRequest{
		Config:    cfg,
		ClientID:  client.ID,
		Email:     client.Email,
		FirstName: client.FirstName,
		LastName:  client.LastName,
		Card:      &card,
	})
	if err != nil {
		return nil, httpx.BadRequest("Kart kaydedilemedi: " + err.Error())
	}

	encrypted, err := s.c.Cipher.Encrypt(result.Token)
	if err != nil {
		return nil, httpx.FromDB(err)
	}

	method := models.PayMethod{
		ClientID:     client.ID,
		Gateway:      gatewayName,
		Type:         "CreditCard",
		Description:  strings.TrimSpace(result.CardType + " •••• " + result.LastFour),
		GatewayToken: encrypted,
		CardType:     result.CardType,
		LastFour:     result.LastFour,
		ExpiryMonth:  result.ExpiryMonth,
		ExpiryYear:   result.ExpiryYear,
		IsDefault:    makeDefault,
		Valid:        true,
	}
	err = s.c.Tx(ctx, func(tx *gorm.DB) error {
		if makeDefault {
			if err := tx.Model(&models.PayMethod{}).Where("client_id = ?", client.ID).
				Update("is_default", false).Error; err != nil {
				return err
			}
		}
		return tx.Create(&method).Error
	})
	if err != nil {
		return nil, httpx.FromDB(err)
	}

	s.c.Activity.Recordf(ctx, "paymethod.create", "client", client.ID,
		"Kart kaydedildi: %s", method.Description)
	return &method, nil
}

// DeleteCard removes a stored payment method both locally and at the gateway.
func (s *PaymentService) DeleteCard(ctx context.Context, clientID, methodID uint) error {
	var method models.PayMethod
	if err := s.c.DB.WithContext(ctx).
		Where("id = ? AND client_id = ?", methodID, clientID).First(&method).Error; err != nil {
		return httpx.NotFound("Kayıtlı ödeme yöntemi bulunamadı")
	}

	if mod, cfg, err := s.gatewayConfig(ctx, method.Gateway, 0); err == nil {
		if tokeniser, ok := mod.(modules.Tokeniser); ok {
			if err := tokeniser.DeleteToken(ctx, cfg, s.c.Cipher.MustDecrypt(method.GatewayToken)); err != nil {
				// The local record is still removed; an orphaned gateway token
				// is harmless and re-adding a card would otherwise be blocked.
				s.c.Log.Warn("gateway token silinemedi", "gateway", method.Gateway, "error", err)
			}
		}
	}

	if err := s.c.DB.WithContext(ctx).Delete(&method).Error; err != nil {
		return httpx.FromDB(err)
	}
	s.c.Activity.Recordf(ctx, "paymethod.delete", "client", clientID, "Kayıtlı kart silindi")
	return nil
}

// PayWithCredit settles an invoice entirely from the client's balance.
func (s *PaymentService) PayWithCredit(ctx context.Context, invoiceID uint) (models.Money, error) {
	applied, err := s.c.Invoices.ApplyCredit(ctx, invoiceID)
	if err != nil {
		return decimal.Zero, err
	}
	if !applied.IsPositive() {
		return decimal.Zero, httpx.BadRequest("Kullanılabilir bakiyeniz bulunmuyor")
	}
	return applied, nil
}
