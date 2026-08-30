package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
)

// PricingService resolves currencies, converts amounts and calculates tax.
type PricingService struct {
	c *Container

	mu         sync.RWMutex
	currencies []models.Currency
	loadedAt   time.Time
}

const currencyCacheTTL = time.Minute

func (s *PricingService) all(ctx context.Context) []models.Currency {
	s.mu.RLock()
	if s.currencies != nil && time.Since(s.loadedAt) < currencyCacheTTL {
		defer s.mu.RUnlock()
		return s.currencies
	}
	s.mu.RUnlock()

	var list []models.Currency
	if err := s.c.DB.WithContext(ctx).Order("is_default desc, code asc").Find(&list).Error; err != nil {
		s.c.Log.Warn("para birimleri okunamadı", "error", err)
		return nil
	}

	s.mu.Lock()
	s.currencies, s.loadedAt = list, time.Now()
	s.mu.Unlock()
	return list
}

// Invalidate drops the currency cache.
func (s *PricingService) Invalidate() {
	s.mu.Lock()
	s.currencies = nil
	s.mu.Unlock()
}

// Currencies returns every configured currency.
func (s *PricingService) Currencies(ctx context.Context) []models.Currency { return s.all(ctx) }

// Default returns the platform's base currency, creating one on a bare install.
func (s *PricingService) Default(ctx context.Context) models.Currency {
	for _, cur := range s.all(ctx) {
		if cur.IsDefault {
			return cur
		}
	}
	if list := s.all(ctx); len(list) > 0 {
		return list[0]
	}
	return models.Currency{Code: s.c.Cfg.App.Currency, Prefix: "₺", Rate: decimal.NewFromInt(1),
		IsDefault: true, Format: 2}
}

// ByCode looks up a currency by its ISO code.
func (s *PricingService) ByCode(ctx context.Context, code string) (models.Currency, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	for _, cur := range s.all(ctx) {
		if cur.Code == code {
			return cur, nil
		}
	}
	return models.Currency{}, httpx.NotFound("Para birimi bulunamadı: " + code)
}

// ByID looks up a currency by its primary key, falling back to the default.
func (s *PricingService) ByID(ctx context.Context, id uint) models.Currency {
	for _, cur := range s.all(ctx) {
		if cur.ID == id {
			return cur
		}
	}
	return s.Default(ctx)
}

// Convert moves an amount between two currencies through the base currency.
func (s *PricingService) Convert(ctx context.Context, amount models.Money, from, to models.Currency) models.Money {
	if from.ID == to.ID || from.Code == to.Code {
		return amount
	}
	if from.Rate.IsZero() {
		return amount
	}
	// Rates are stored relative to the default currency.
	base := amount.Div(from.Rate)
	return base.Mul(to.Rate).Round(2)
}

// Format renders an amount using the currency's display rules.
func (s *PricingService) Format(amount models.Money, cur models.Currency) string {
	value := amount.Round(2)
	negative := value.IsNegative()
	if negative {
		value = value.Neg()
	}

	whole := value.Truncate(0).String()
	frac := value.Sub(value.Truncate(0)).Mul(decimal.NewFromInt(100)).Round(0).String()
	if len(frac) < 2 {
		frac = "0" + frac
	}

	var thousandSep, decimalSep string
	switch cur.Format {
	case 2:
		thousandSep, decimalSep = ".", ","
	case 3:
		thousandSep, decimalSep = " ", ","
	case 4:
		thousandSep, decimalSep = "", "."
	default:
		thousandSep, decimalSep = ",", "."
	}

	formatted := groupDigits(whole, thousandSep) + decimalSep + frac
	out := cur.Prefix + formatted + cur.Suffix
	if negative {
		return "-" + out
	}
	return out
}

func groupDigits(s, sep string) string {
	if sep == "" || len(s) <= 3 {
		return s
	}
	var parts []string
	for len(s) > 3 {
		parts = append([]string{s[len(s)-3:]}, parts...)
		s = s[:len(s)-3]
	}
	parts = append([]string{s}, parts...)
	return strings.Join(parts, sep)
}

// TaxBreakdown is the calculated tax for a set of invoice lines.
type TaxBreakdown struct {
	Rate1     models.Money `json:"rate1"`
	Rate2     models.Money `json:"rate2"`
	Tax1      models.Money `json:"tax1"`
	Tax2      models.Money `json:"tax2"`
	Name1     string       `json:"name1"`
	Name2     string       `json:"name2"`
	Total     models.Money `json:"total"`
	Inclusive bool         `json:"inclusive"`
}

// TaxRules returns the level 1 and level 2 rules that apply to a client.
// The most specific match wins: country plus state, then country, then global.
func (s *PricingService) TaxRules(ctx context.Context, client *models.Client) (level1, level2 *models.TaxRule, err error) {
	if !s.c.Settings.Bool(ctx, SetTaxEnabled, true) {
		return nil, nil, nil
	}
	if client != nil && client.TaxExempt {
		return nil, nil, nil
	}

	var rules []models.TaxRule
	if err := s.c.DB.WithContext(ctx).Order("priority asc, id asc").Find(&rules).Error; err != nil {
		return nil, nil, httpx.Internal(err)
	}

	country, state := "", ""
	if client != nil {
		country, state = strings.ToUpper(client.Country), client.State
	}

	pick := func(level int) *models.TaxRule {
		var global, byCountry, byState *models.TaxRule
		for i := range rules {
			r := &rules[i]
			if r.Level != level {
				continue
			}
			switch {
			case r.Country == "" && r.State == "":
				if global == nil {
					global = r
				}
			case r.Country != "" && strings.EqualFold(r.Country, country) && r.State == "":
				if byCountry == nil {
					byCountry = r
				}
			case r.Country != "" && strings.EqualFold(r.Country, country) &&
				r.State != "" && strings.EqualFold(r.State, state):
				if byState == nil {
					byState = r
				}
			}
		}
		if byState != nil {
			return byState
		}
		if byCountry != nil {
			return byCountry
		}
		return global
	}

	return pick(1), pick(2), nil
}

// CalculateTax computes the tax for a taxable subtotal.
func (s *PricingService) CalculateTax(ctx context.Context, client *models.Client, taxableAmount models.Money) (TaxBreakdown, error) {
	out := TaxBreakdown{
		Rate1: decimal.Zero, Rate2: decimal.Zero,
		Tax1: decimal.Zero, Tax2: decimal.Zero, Total: decimal.Zero,
		Inclusive: s.c.Settings.Get(ctx, SetTaxType) == "inclusive",
	}
	if taxableAmount.IsZero() {
		return out, nil
	}

	l1, l2, err := s.TaxRules(ctx, client)
	if err != nil {
		return out, err
	}
	if l1 == nil && l2 == nil {
		return out, nil
	}

	hundred := decimal.NewFromInt(100)

	if l1 != nil {
		out.Rate1, out.Name1 = l1.Rate, l1.Name
		if out.Inclusive {
			// The line amounts already contain the tax; extract it.
			out.Tax1 = taxableAmount.Sub(taxableAmount.Div(decimal.NewFromInt(1).Add(l1.Rate.Div(hundred)))).Round(2)
		} else {
			out.Tax1 = taxableAmount.Mul(l1.Rate).Div(hundred).Round(2)
		}
	}

	if l2 != nil {
		out.Rate2, out.Name2 = l2.Rate, l2.Name
		base := taxableAmount
		// A compound level 2 tax is charged on the amount plus level 1 tax.
		if s.c.Settings.Bool(ctx, SetTaxCompound, false) {
			base = base.Add(out.Tax1)
		}
		if out.Inclusive {
			out.Tax2 = base.Sub(base.Div(decimal.NewFromInt(1).Add(l2.Rate.Div(hundred)))).Round(2)
		} else {
			out.Tax2 = base.Mul(l2.Rate).Div(hundred).Round(2)
		}
	}

	out.Total = out.Tax1.Add(out.Tax2)
	return out, nil
}

// UpdateRates refreshes exchange rates from the European Central Bank feed,
// which is free and requires no API key.
func (s *PricingService) UpdateRates(ctx context.Context) (int, error) {
	base := s.Default(ctx)
	rates, err := fetchECBRates(ctx)
	if err != nil {
		return 0, err
	}
	// ECB quotes against EUR; re-base onto the platform's default currency.
	baseRate, ok := rates[base.Code]
	if !ok {
		if base.Code == "EUR" {
			baseRate = decimal.NewFromInt(1)
		} else {
			return 0, fmt.Errorf("kur listesinde varsayılan para birimi yok: %s", base.Code)
		}
	}

	updated := 0
	for _, cur := range s.all(ctx) {
		if cur.IsDefault || !cur.AutoUpdate {
			continue
		}
		quote, found := rates[cur.Code]
		if !found {
			continue
		}
		newRate := quote.Div(baseRate).Round(8)
		if err := s.c.DB.WithContext(ctx).Model(&models.Currency{}).
			Where("id = ?", cur.ID).Update("rate", newRate).Error; err != nil {
			return updated, httpx.Internal(err)
		}
		updated++
	}
	s.Invalidate()
	return updated, nil
}

// EnsureDefaults seeds the base currency on a fresh install.
func (s *PricingService) EnsureDefaults(ctx context.Context) error {
	var count int64
	if err := s.c.DB.WithContext(ctx).Model(&models.Currency{}).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	seed := []models.Currency{
		{Code: "TRY", Prefix: "₺", Rate: decimal.NewFromInt(1), IsDefault: true, Format: 2, AutoUpdate: false},
		{Code: "USD", Prefix: "$", Rate: decimal.NewFromFloat(0.031), Format: 1, AutoUpdate: true},
		{Code: "EUR", Prefix: "€", Rate: decimal.NewFromFloat(0.028), Format: 2, AutoUpdate: true},
	}
	if err := s.c.DB.WithContext(ctx).Create(&seed).Error; err != nil {
		return err
	}
	s.Invalidate()
	return nil
}

// CurrencyOrDefault resolves a currency by code, falling back to the default.
func (s *PricingService) CurrencyOrDefault(ctx context.Context, code string) models.Currency {
	if code == "" {
		return s.Default(ctx)
	}
	cur, err := s.ByCode(ctx, code)
	if err != nil {
		return s.Default(ctx)
	}
	return cur
}

// ClientCurrency resolves the currency a client is billed in.
func (s *PricingService) ClientCurrency(ctx context.Context, client *models.Client) models.Currency {
	if client == nil {
		return s.Default(ctx)
	}
	if client.CurrencyID > 0 {
		return s.ByID(ctx, client.CurrencyID)
	}
	return s.CurrencyOrDefault(ctx, client.Currency)
}

// ErrNoRule reports that no tax rule matched, which callers treat as zero tax.
var ErrNoRule = errors.New("uygun vergi kuralı bulunamadı")

// IsNotFound reports whether an error is a missing row.
func IsNotFound(err error) bool { return errors.Is(err, gorm.ErrRecordNotFound) }
