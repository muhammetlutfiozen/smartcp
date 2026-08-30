package services

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/smartcp/smartcp/internal/config"
	"github.com/smartcp/smartcp/internal/database"
	"github.com/smartcp/smartcp/internal/models"
)

// newTestContainer spins up a real SQLite backed service container, so the
// money paths are exercised against the same schema production uses.
func newTestContainer(t *testing.T) *Container {
	t.Helper()

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := &config.Config{
		App: config.App{
			Name: "Smart CP Test", Env: "development", Timezone: "UTC",
			Currency: "TRY", EncKey: "test-encryption-key-for-unit-tests",
			CompanyName: "Test A.Ş.", ClientURL: "http://localhost",
		},
		Auth:     config.Auth{JWTSecret: "test-secret-key-at-least-32-characters", BcryptCost: 10, Issuer: "test"},
		Database: config.Database{Driver: "sqlite", Path: filepath.Join(t.TempDir(), "test.db")},
		Mail:     config.Mail{Driver: "log"},
	}

	db, err := database.Open(cfg.Database, log)
	if err != nil {
		t.Fatalf("veritabanı açılamadı: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	if err := db.Migrate(log); err != nil {
		t.Fatalf("şema oluşturulamadı: %v", err)
	}

	svc, err := New(db, cfg, log)
	if err != nil {
		t.Fatalf("servisler kurulamadı: %v", err)
	}

	ctx := context.Background()
	if err := svc.Pricing.EnsureDefaults(ctx); err != nil {
		t.Fatalf("para birimleri kurulamadı: %v", err)
	}
	for key, value := range Defaults() {
		if err := svc.Settings.Set(ctx, key, value); err != nil {
			t.Fatalf("ayar yazılamadı: %v", err)
		}
	}
	return svc
}

func TestCalculateTaxExclusive(t *testing.T) {
	svc := newTestContainer(t)
	ctx := context.Background()

	// Türkiye's 20% VAT, charged on top of the line amounts.
	if err := svc.DB.Create(&models.TaxRule{
		Name: "KDV", Country: "TR", Rate: decimal.NewFromInt(20), Level: 1,
	}).Error; err != nil {
		t.Fatalf("vergi kuralı eklenemedi: %v", err)
	}

	client := &models.Client{Country: "TR"}
	tax, err := svc.Pricing.CalculateTax(ctx, client, decimal.NewFromInt(1000))
	if err != nil {
		t.Fatalf("CalculateTax() hata verdi: %v", err)
	}
	if !tax.Tax1.Equal(decimal.NewFromInt(200)) {
		t.Errorf("KDV = %v, beklenen 200", tax.Tax1)
	}
	if tax.Inclusive {
		t.Error("varsayılan vergi tipi dahil olarak hesaplandı")
	}
}

func TestCalculateTaxInclusive(t *testing.T) {
	svc := newTestContainer(t)
	ctx := context.Background()

	svc.DB.Create(&models.TaxRule{Name: "KDV", Country: "TR", Rate: decimal.NewFromInt(20), Level: 1})
	if err := svc.Settings.Set(ctx, SetTaxType, "inclusive"); err != nil {
		t.Fatalf("ayar yazılamadı: %v", err)
	}

	// A 1200 gross amount contains 200 of VAT at 20%.
	tax, err := svc.Pricing.CalculateTax(ctx, &models.Client{Country: "TR"}, decimal.NewFromInt(1200))
	if err != nil {
		t.Fatalf("CalculateTax() hata verdi: %v", err)
	}
	if !tax.Tax1.Equal(decimal.NewFromInt(200)) {
		t.Errorf("dahil KDV = %v, beklenen 200", tax.Tax1)
	}
}

func TestCalculateTaxRespectsExemption(t *testing.T) {
	svc := newTestContainer(t)
	ctx := context.Background()
	svc.DB.Create(&models.TaxRule{Name: "KDV", Country: "TR", Rate: decimal.NewFromInt(20), Level: 1})

	tax, err := svc.Pricing.CalculateTax(ctx, &models.Client{Country: "TR", TaxExempt: true}, decimal.NewFromInt(1000))
	if err != nil {
		t.Fatalf("CalculateTax() hata verdi: %v", err)
	}
	if !tax.Total.IsZero() {
		t.Errorf("muaf müşteriye vergi uygulandı: %v", tax.Total)
	}
}

func TestTaxRuleSpecificityWins(t *testing.T) {
	svc := newTestContainer(t)
	ctx := context.Background()

	// A global rule, a country rule and a state rule all match a TR/İstanbul
	// client; the most specific one must be chosen.
	svc.DB.Create(&models.TaxRule{Name: "Global", Rate: decimal.NewFromInt(5), Level: 1, Priority: 1})
	svc.DB.Create(&models.TaxRule{Name: "Ülke", Country: "TR", Rate: decimal.NewFromInt(20), Level: 1, Priority: 2})
	svc.DB.Create(&models.TaxRule{Name: "Şehir", Country: "TR", State: "İstanbul", Rate: decimal.NewFromInt(18), Level: 1, Priority: 3})

	level1, _, err := svc.Pricing.TaxRules(ctx, &models.Client{Country: "TR", State: "İstanbul"})
	if err != nil {
		t.Fatalf("TaxRules() hata verdi: %v", err)
	}
	if level1 == nil || level1.Name != "Şehir" {
		t.Errorf("seçilen kural = %v, beklenen Şehir", level1)
	}

	// A client elsewhere in Türkiye falls back to the country rule.
	level1, _, _ = svc.Pricing.TaxRules(ctx, &models.Client{Country: "TR", State: "Ankara"})
	if level1 == nil || level1.Name != "Ülke" {
		t.Errorf("seçilen kural = %v, beklenen Ülke", level1)
	}

	// A foreign client gets the global rule.
	level1, _, _ = svc.Pricing.TaxRules(ctx, &models.Client{Country: "DE"})
	if level1 == nil || level1.Name != "Global" {
		t.Errorf("seçilen kural = %v, beklenen Global", level1)
	}
}

func TestCurrencyConversion(t *testing.T) {
	svc := newTestContainer(t)
	ctx := context.Background()

	base := svc.Pricing.Default(ctx)
	usd, err := svc.Pricing.ByCode(ctx, "USD")
	if err != nil {
		t.Fatalf("USD bulunamadı: %v", err)
	}

	// Rates are stored relative to the base currency, so 1000 TRY at 0.031
	// is 31 USD.
	converted := svc.Pricing.Convert(ctx, decimal.NewFromInt(1000), base, usd)
	if !converted.Equal(decimal.NewFromInt(31)) {
		t.Errorf("dönüşüm = %v, beklenen 31", converted)
	}

	// Converting into the same currency must be a no-op.
	same := svc.Pricing.Convert(ctx, decimal.NewFromInt(1000), base, base)
	if !same.Equal(decimal.NewFromInt(1000)) {
		t.Errorf("aynı para biriminde dönüşüm değişti: %v", same)
	}
}

func TestFormatMoneyTurkishStyle(t *testing.T) {
	svc := newTestContainer(t)
	ctx := context.Background()

	try := svc.Pricing.Default(ctx)
	// Format 2 is the Turkish convention: 1.234,56
	if got := svc.Pricing.Format(decimal.NewFromFloat(1234.5), try); got != "₺1.234,50" {
		t.Errorf("Format() = %q, beklenen ₺1.234,50", got)
	}
	if got := svc.Pricing.Format(decimal.NewFromFloat(-99.9), try); got != "-₺99,90" {
		t.Errorf("negatif tutar = %q", got)
	}
}

func TestInvoiceCreationTotalsAndCredit(t *testing.T) {
	svc := newTestContainer(t)
	ctx := context.Background()

	svc.DB.Create(&models.TaxRule{Name: "KDV", Country: "TR", Rate: decimal.NewFromInt(20), Level: 1})

	currency := svc.Pricing.Default(ctx)
	client := models.Client{
		FirstName: "Ayşe", LastName: "Yılmaz", Email: "ayse@ornek.com",
		Country: "TR", Currency: currency.Code, CurrencyID: currency.ID,
		Status: models.ClientActive, Credit: decimal.NewFromInt(100),
	}
	if err := svc.DB.Create(&client).Error; err != nil {
		t.Fatalf("müşteri oluşturulamadı: %v", err)
	}

	invoice, err := svc.Invoices.Create(ctx, CreateInput{
		ClientID: client.ID,
		Items: []LineInput{
			{Type: "hosting", Description: "Hosting paketi", Quantity: 1, UnitAmount: decimal.NewFromInt(1000), Taxed: true},
			{Type: "item", Description: "Kurulum (vergisiz)", Quantity: 1, UnitAmount: decimal.NewFromInt(200)},
		},
		ApplyCredit: true,
	})
	if err != nil {
		t.Fatalf("fatura oluşturulamadı: %v", err)
	}

	// Only the taxed line attracts VAT: 1200 + 200 = 1400.
	if !invoice.Subtotal.Equal(decimal.NewFromInt(1200)) {
		t.Errorf("ara toplam = %v, beklenen 1200", invoice.Subtotal)
	}
	if !invoice.Tax.Equal(decimal.NewFromInt(200)) {
		t.Errorf("KDV = %v, beklenen 200", invoice.Tax)
	}
	if !invoice.Total.Equal(decimal.NewFromInt(1400)) {
		t.Errorf("genel toplam = %v, beklenen 1400", invoice.Total)
	}

	// The client's 100 credit is consumed automatically.
	if !invoice.CreditUsed.Equal(decimal.NewFromInt(100)) {
		t.Errorf("kullanılan kredi = %v, beklenen 100", invoice.CreditUsed)
	}
	var refreshed models.Client
	svc.DB.First(&refreshed, client.ID)
	if !refreshed.Credit.IsZero() {
		t.Errorf("kalan bakiye = %v, beklenen 0", refreshed.Credit)
	}
}

func TestAddPaymentSettlesInvoiceOnce(t *testing.T) {
	svc := newTestContainer(t)
	ctx := context.Background()

	currency := svc.Pricing.Default(ctx)
	client := models.Client{
		FirstName: "Mehmet", Email: "mehmet@ornek.com", Country: "TR",
		Currency: currency.Code, CurrencyID: currency.ID, Status: models.ClientActive,
		Credit: decimal.Zero,
	}
	svc.DB.Create(&client)

	invoice, err := svc.Invoices.Create(ctx, CreateInput{
		ClientID: client.ID,
		Items:    []LineInput{{Type: "item", Description: "Danışmanlık", Quantity: 1, UnitAmount: decimal.NewFromInt(500)}},
	})
	if err != nil {
		t.Fatalf("fatura oluşturulamadı: %v", err)
	}

	paid, err := svc.Invoices.AddPayment(ctx, invoice.ID, decimal.NewFromInt(500), "banktransfer", "REF-1", decimal.Zero)
	if err != nil {
		t.Fatalf("ödeme eklenemedi: %v", err)
	}
	if paid.Status != models.InvoicePaid {
		t.Errorf("durum = %s, beklenen paid", paid.Status)
	}

	// A duplicate gateway callback must not credit the invoice twice.
	if _, err := svc.Invoices.AddPayment(ctx, invoice.ID, decimal.NewFromInt(500), "banktransfer", "REF-1", decimal.Zero); err != nil {
		t.Fatalf("tekrar eden ödeme hata verdi: %v", err)
	}
	var final models.Invoice
	svc.DB.First(&final, invoice.ID)
	if !final.AmountPaid.Equal(decimal.NewFromInt(500)) {
		t.Errorf("ödenen tutar = %v, beklenen 500 (mükerrer ödeme işlendi)", final.AmountPaid)
	}

	var count int64
	svc.DB.Model(&models.Transaction{}).Where("invoice_id = ?", invoice.ID).Count(&count)
	if count != 1 {
		t.Errorf("işlem sayısı = %d, beklenen 1", count)
	}
}

func TestAddCreditRejectsOverdraft(t *testing.T) {
	svc := newTestContainer(t)
	ctx := context.Background()

	client := models.Client{Email: "test@ornek.com", Credit: decimal.NewFromInt(50), Status: models.ClientActive}
	svc.DB.Create(&client)

	if _, err := svc.Clients.AddCredit(ctx, client.ID, decimal.NewFromInt(-100), "Fazla düşüm"); err == nil {
		t.Error("bakiyeden fazla düşüm kabul edildi")
	}

	balance, err := svc.Clients.AddCredit(ctx, client.ID, decimal.NewFromInt(25), "Kampanya")
	if err != nil {
		t.Fatalf("kredi eklenemedi: %v", err)
	}
	if !balance.Equal(decimal.NewFromInt(75)) {
		t.Errorf("bakiye = %v, beklenen 75", balance)
	}
}

func TestSlugifyTurkishCharacters(t *testing.T) {
	cases := map[string]string{
		"Paylaşımlı Hosting":    "paylasimli-hosting",
		"ÇİĞDEM & Öz Ürünler":   "cigdem-oz-urunler",
		"  boşluklu   başlık  ": "bosluklu-baslik",
		"":                      "icerik",
	}
	for input, want := range cases {
		if got := Slugify(input); got != want {
			t.Errorf("Slugify(%q) = %q, beklenen %q", input, got, want)
		}
	}
}
