package services

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"github.com/smartcp/smartcp/internal/auth"
	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
)

// AffiliateService runs the referral programme.
type AffiliateService struct{ c *Container }

// Activate turns a client account into an affiliate.
func (s *AffiliateService) Activate(ctx context.Context, clientID uint) (*models.Affiliate, error) {
	if !s.c.Settings.Bool(ctx, SetAffiliateEnabled, true) {
		return nil, httpx.Forbidden("Ortaklık programı şu anda kapalı")
	}

	var existing models.Affiliate
	err := s.c.DB.WithContext(ctx).Where("client_id = ?", clientID).First(&existing).Error
	if err == nil {
		return &existing, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, httpx.Internal(err)
	}

	rate, _ := decimal.NewFromString(s.c.Settings.GetOr(ctx, SetAffiliateCommission, "10"))
	affiliate := models.Affiliate{
		ClientID:       clientID,
		Code:           strings.ToUpper(auth.RandomToken(8)),
		Date:           time.Now(),
		Active:         true,
		CommissionType: "percentage",
		CommissionRate: rate,
		Balance:        decimal.Zero,
		Withdrawn:      decimal.Zero,
	}
	if err := s.c.DB.WithContext(ctx).Create(&affiliate).Error; err != nil {
		return nil, httpx.Internal(err)
	}

	s.c.Activity.Recordf(ctx, "affiliate.activate", "affiliate", affiliate.ID,
		"Ortaklık hesabı açıldı: %s", affiliate.Code)
	return &affiliate, nil
}

// TrackClick records a referral link hit.
func (s *AffiliateService) TrackClick(ctx context.Context, code, ip, referrer, landing string) {
	var affiliate models.Affiliate
	if err := s.c.DB.WithContext(ctx).Where("code = ? AND active = ?", code, true).
		First(&affiliate).Error; err != nil {
		return
	}
	click := models.AffiliateClick{
		AffiliateID: affiliate.ID, IPAddress: ip,
		Referrer: referrer, LandingPage: landing, Date: time.Now(),
	}
	if err := s.c.DB.WithContext(ctx).Create(&click).Error; err == nil {
		s.c.DB.WithContext(ctx).Model(&affiliate).
			Update("visitors", gorm.Expr("visitors + 1"))
	}
}

// OnInvoicePaid credits the referring affiliate when a referred invoice settles.
func (s *AffiliateService) OnInvoicePaid(ctx context.Context, invoice *models.Invoice) {
	if !s.c.Settings.Bool(ctx, SetAffiliateEnabled, true) {
		return
	}

	var client models.Client
	if err := s.c.DB.WithContext(ctx).First(&client, invoice.ClientID).Error; err != nil {
		return
	}
	if client.AffiliateID == nil || *client.AffiliateID == 0 {
		return
	}

	var affiliate models.Affiliate
	if err := s.c.DB.WithContext(ctx).First(&affiliate, *client.AffiliateID).Error; err != nil || !affiliate.Active {
		return
	}
	// An affiliate never earns commission on their own purchases.
	if affiliate.ClientID == client.ID {
		return
	}

	var items []models.InvoiceItem
	if err := s.c.DB.WithContext(ctx).Where("invoice_id = ?", invoice.ID).Find(&items).Error; err != nil {
		return
	}

	commissionable := decimal.Zero
	for _, item := range items {
		if item.Type == "hosting" || item.Type == "addon" {
			commissionable = commissionable.Add(item.Amount)
		}
	}
	if !commissionable.IsPositive() {
		return
	}

	amount := commissionable.Mul(affiliate.CommissionRate).Div(decimal.NewFromInt(100)).Round(2)
	if affiliate.CommissionType == "fixed" {
		amount = affiliate.CommissionRate
	}
	if !amount.IsPositive() {
		return
	}

	delay := s.c.Settings.Int(ctx, SetAffiliateDelayDays, 60)
	commission := models.AffiliateCommission{
		AffiliateID: affiliate.ID,
		InvoiceID:   invoice.ID,
		Amount:      amount,
		Date:        time.Now(),
		// Commission clears only after the refund window has passed.
		ClearDate:   time.Now().AddDate(0, 0, delay),
		Status:      "pending",
		Description: "Fatura " + invoice.Number + " komisyonu",
	}
	if err := s.c.DB.WithContext(ctx).Create(&commission).Error; err != nil {
		s.c.Log.Warn("komisyon kaydedilemedi", "error", err)
		return
	}

	s.c.Activity.Recordf(ctx, "affiliate.commission", "affiliate", affiliate.ID,
		"Komisyon oluşturuldu: %s", amount.StringFixed(2))
}

// ClearCommissions moves matured commissions into the affiliate's balance.
func (s *AffiliateService) ClearCommissions(ctx context.Context) (int, error) {
	var pending []models.AffiliateCommission
	if err := s.c.DB.WithContext(ctx).
		Where("status = ? AND clear_date <= ?", "pending", time.Now()).
		Limit(500).Find(&pending).Error; err != nil {
		return 0, httpx.Internal(err)
	}

	cleared := 0
	for _, commission := range pending {
		err := s.c.Tx(ctx, func(tx *gorm.DB) error {
			if err := tx.Model(&models.AffiliateCommission{}).
				Where("id = ?", commission.ID).Update("status", "cleared").Error; err != nil {
				return err
			}
			return tx.Model(&models.Affiliate{}).Where("id = ?", commission.AffiliateID).
				Update("balance", gorm.Expr("balance + ?", commission.Amount)).Error
		})
		if err == nil {
			cleared++
		}
	}
	return cleared, nil
}

// RequestWithdrawal creates a payout request against a cleared balance.
func (s *AffiliateService) RequestWithdrawal(ctx context.Context, affiliateID uint, amount models.Money, method string, details map[string]any) (*models.AffiliateWithdrawal, error) {
	var affiliate models.Affiliate
	if err := s.c.DB.WithContext(ctx).First(&affiliate, affiliateID).Error; err != nil {
		return nil, httpx.NotFound("Ortaklık hesabı bulunamadı")
	}

	minimum, _ := decimal.NewFromString(s.c.Settings.GetOr(ctx, SetAffiliatePayoutMin, "0"))
	if amount.LessThan(minimum) {
		return nil, httpx.BadRequest("Minimum ödeme tutarı: " + minimum.StringFixed(2))
	}
	if amount.GreaterThan(affiliate.Balance) {
		return nil, httpx.BadRequest("Talep edilen tutar bakiyenizden büyük")
	}

	withdrawal := models.AffiliateWithdrawal{
		AffiliateID: affiliate.ID,
		Amount:      amount,
		Method:      method,
		Details:     models.JSONMap(details),
		Status:      "requested",
		Date:        time.Now(),
	}
	err := s.c.Tx(ctx, func(tx *gorm.DB) error {
		if err := tx.Create(&withdrawal).Error; err != nil {
			return err
		}
		// The balance is held immediately so it cannot be requested twice.
		return tx.Model(&affiliate).Update("balance", affiliate.Balance.Sub(amount)).Error
	})
	if err != nil {
		return nil, httpx.Internal(err)
	}

	s.c.Activity.Recordf(ctx, "affiliate.withdrawal", "affiliate", affiliate.ID,
		"Ödeme talebi: %s", amount.StringFixed(2))
	return &withdrawal, nil
}

// ProcessWithdrawal approves, pays or rejects a payout request.
func (s *AffiliateService) ProcessWithdrawal(ctx context.Context, withdrawalID uint, status, notes string) error {
	var withdrawal models.AffiliateWithdrawal
	if err := s.c.DB.WithContext(ctx).First(&withdrawal, withdrawalID).Error; err != nil {
		return httpx.NotFound("Ödeme talebi bulunamadı")
	}

	return s.c.Tx(ctx, func(tx *gorm.DB) error {
		updates := map[string]any{"status": status, "admin_notes": notes}
		switch status {
		case "paid":
			now := time.Now()
			updates["paid_at"] = now
			if err := tx.Model(&models.Affiliate{}).Where("id = ?", withdrawal.AffiliateID).
				Update("withdrawn", gorm.Expr("withdrawn + ?", withdrawal.Amount)).Error; err != nil {
				return err
			}
			if err := tx.Model(&models.AffiliateCommission{}).
				Where("affiliate_id = ? AND status = ?", withdrawal.AffiliateID, "cleared").
				Update("status", "paid").Error; err != nil {
				return err
			}
		case "rejected":
			// A rejected payout returns the held balance.
			if err := tx.Model(&models.Affiliate{}).Where("id = ?", withdrawal.AffiliateID).
				Update("balance", gorm.Expr("balance + ?", withdrawal.Amount)).Error; err != nil {
				return err
			}
		}
		return tx.Model(&withdrawal).Updates(updates).Error
	})
}

// Stats is an affiliate's dashboard summary.
type Stats struct {
	Affiliate    *models.Affiliate `json:"affiliate"`
	Visitors     int               `json:"visitors"`
	Signups      int64             `json:"signups"`
	Conversions  int64             `json:"conversions"`
	PendingTotal models.Money      `json:"pending_total"`
	ClearedTotal models.Money      `json:"cleared_total"`
	PaidTotal    models.Money      `json:"paid_total"`
	ReferralURL  string            `json:"referral_url"`
}

// Stats builds the affiliate dashboard figures.
func (s *AffiliateService) Stats(ctx context.Context, clientID uint) (*Stats, error) {
	var affiliate models.Affiliate
	if err := s.c.DB.WithContext(ctx).Where("client_id = ?", clientID).First(&affiliate).Error; err != nil {
		return nil, httpx.NotFound("Ortaklık hesabınız bulunmuyor")
	}

	out := &Stats{
		Affiliate:    &affiliate,
		Visitors:     affiliate.Visitors,
		ReferralURL:  s.c.Cfg.App.ClientURL + "/?ref=" + affiliate.Code,
		PendingTotal: decimal.Zero, ClearedTotal: decimal.Zero, PaidTotal: decimal.Zero,
	}
	db := s.c.DB.WithContext(ctx)
	db.Model(&models.Client{}).Where("affiliate_id = ?", affiliate.ID).Count(&out.Signups)
	db.Model(&models.AffiliateCommission{}).Where("affiliate_id = ?", affiliate.ID).Count(&out.Conversions)

	for status, target := range map[string]*models.Money{
		"pending": &out.PendingTotal, "cleared": &out.ClearedTotal, "paid": &out.PaidTotal,
	} {
		var row struct{ Total decimal.Decimal }
		db.Model(&models.AffiliateCommission{}).
			Select("COALESCE(SUM(amount), 0) AS total").
			Where("affiliate_id = ? AND status = ?", affiliate.ID, status).Scan(&row)
		*target = row.Total
	}
	return out, nil
}
