package tasks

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
	"github.com/smartcp/smartcp/internal/services"
)

// newTestScheduler wires a scheduler over a real SQLite database, so the
// automation jobs run against the schema production uses.
func newTestScheduler(t *testing.T) *Scheduler {
	t.Helper()

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := &config.Config{
		App: config.App{
			Name: "Smart CP Test", Env: "development", Timezone: "UTC",
			Currency: "TRY", EncKey: "test-encryption-key-for-unit-tests",
			CompanyName: "Test A.Ş.", ClientURL: "http://localhost",
		},
		Auth:     config.Auth{JWTSecret: "test-secret-key-at-least-32-characters", BcryptCost: 10, Issuer: "test"},
		Database: config.Database{Driver: "sqlite", Path: filepath.Join(t.TempDir(), "tasks.db")},
		Mail:     config.Mail{Driver: "log"},
		Cron:     config.Cron{Timezone: "UTC"},
	}

	db, err := database.Open(cfg.Database, log)
	if err != nil {
		t.Fatalf("veritabanı açılamadı: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	if err := db.Migrate(log); err != nil {
		t.Fatalf("şema oluşturulamadı: %v", err)
	}

	svc, err := services.New(db, cfg, log)
	if err != nil {
		t.Fatalf("servisler kurulamadı: %v", err)
	}
	ctx := context.Background()
	if err := svc.Pricing.EnsureDefaults(ctx); err != nil {
		t.Fatalf("para birimleri kurulamadı: %v", err)
	}
	for key, value := range services.Defaults() {
		if err := svc.Settings.Set(ctx, key, value); err != nil {
			t.Fatalf("ayar yazılamadı: %v", err)
		}
	}
	return New(svc)
}

// activeService inserts a billable hosting service whose renewal falls due in
// `dueInDays` days.
func activeService(t *testing.T, s *Scheduler, clientID uint, dueInDays int) models.Service {
	t.Helper()
	due := s.svc.Today().AddDate(0, 0, dueInDays)
	service := models.Service{
		ClientID: clientID, ProductID: 1, Domain: "ornek.com",
		Status: models.SvcActive, BillingCycle: models.CycleMonthly,
		Recurring: decimal.NewFromInt(100), NextDueDate: &due, NextInvoiceDate: &due,
		Currency: "TRY", CurrencyID: 1,
	}
	if err := s.svc.DB.Create(&service).Error; err != nil {
		t.Fatalf("hizmet oluşturulamadı: %v", err)
	}
	return service
}

func testClient(t *testing.T, s *Scheduler) models.Client {
	t.Helper()
	client := models.Client{
		FirstName: "Test", LastName: "Müşteri", Email: "cron@ornek.com",
		Country: "TR", Currency: "TRY", CurrencyID: 1,
		Status: models.ClientActive, Credit: decimal.Zero,
	}
	if err := s.svc.DB.Create(&client).Error; err != nil {
		t.Fatalf("müşteri oluşturulamadı: %v", err)
	}
	return client
}

func TestGenerateInvoicesRaisesRenewalWithinLeadTime(t *testing.T) {
	s := newTestScheduler(t)
	ctx := context.Background()
	client := testClient(t, s)
	activeService(t, s, client.ID, 3) // due inside the 14 day lead time

	result, err := s.generateInvoices(ctx)
	if err != nil {
		t.Fatalf("fatura üretimi başarısız: %v", err)
	}
	if result.Processed != 1 {
		t.Errorf("işlenen = %d, beklenen 1", result.Processed)
	}

	var invoices []models.Invoice
	s.svc.DB.Where("client_id = ?", client.ID).Find(&invoices)
	if len(invoices) != 1 {
		t.Fatalf("fatura sayısı = %d, beklenen 1", len(invoices))
	}
	if !invoices[0].Total.Equal(decimal.NewFromInt(100)) {
		t.Errorf("fatura tutarı = %v, beklenen 100", invoices[0].Total)
	}
}

func TestGenerateInvoicesSkipsServicesBeyondLeadTime(t *testing.T) {
	s := newTestScheduler(t)
	ctx := context.Background()
	client := testClient(t, s)
	activeService(t, s, client.ID, 60) // well outside the lead time

	if _, err := s.generateInvoices(ctx); err != nil {
		t.Fatalf("fatura üretimi başarısız: %v", err)
	}

	var count int64
	s.svc.DB.Model(&models.Invoice{}).Where("client_id = ?", client.ID).Count(&count)
	if count != 0 {
		t.Errorf("erken fatura üretildi: %d", count)
	}
}

func TestGenerateInvoicesIsIdempotent(t *testing.T) {
	s := newTestScheduler(t)
	ctx := context.Background()
	client := testClient(t, s)
	activeService(t, s, client.ID, 3)

	// Running the task twice in one day must not double-bill the customer.
	if _, err := s.generateInvoices(ctx); err != nil {
		t.Fatalf("ilk çalıştırma başarısız: %v", err)
	}
	if _, err := s.generateInvoices(ctx); err != nil {
		t.Fatalf("ikinci çalıştırma başarısız: %v", err)
	}

	var count int64
	s.svc.DB.Model(&models.Invoice{}).Where("client_id = ?", client.ID).Count(&count)
	if count != 1 {
		t.Errorf("fatura sayısı = %d, beklenen 1 (mükerrer faturalama)", count)
	}
}

func TestGenerateInvoicesSkipsDoNotRenew(t *testing.T) {
	s := newTestScheduler(t)
	ctx := context.Background()
	client := testClient(t, s)
	service := activeService(t, s, client.ID, 3)
	s.svc.DB.Model(&service).Update("do_not_renew", true)

	if _, err := s.generateInvoices(ctx); err != nil {
		t.Fatalf("fatura üretimi başarısız: %v", err)
	}

	var count int64
	s.svc.DB.Model(&models.Invoice{}).Where("client_id = ?", client.ID).Count(&count)
	if count != 0 {
		t.Errorf("yenilenmeyecek hizmet faturalandı: %d", count)
	}
}

func TestApplyLateFeesChargesOverdueInvoiceOnce(t *testing.T) {
	s := newTestScheduler(t)
	ctx := context.Background()
	client := testClient(t, s)

	if err := s.svc.Settings.Set(ctx, services.SetLateFeeType, "percentage"); err != nil {
		t.Fatalf("ayar yazılamadı: %v", err)
	}
	if err := s.svc.Settings.Set(ctx, services.SetLateFeeAmount, "10"); err != nil {
		t.Fatalf("ayar yazılamadı: %v", err)
	}
	if err := s.svc.Settings.Set(ctx, services.SetLateFeeMinDays, "1"); err != nil {
		t.Fatalf("ayar yazılamadı: %v", err)
	}

	due := s.svc.Today().AddDate(0, 0, -10)
	invoice := models.Invoice{
		ClientID: client.ID, Number: "SCP-9000", Status: models.InvoiceUnpaid,
		InvoiceDate: due, DueDate: due,
		Subtotal: decimal.NewFromInt(100), Total: decimal.NewFromInt(100),
		Currency: "TRY", CurrencyID: 1,
	}
	if err := s.svc.DB.Create(&invoice).Error; err != nil {
		t.Fatalf("fatura oluşturulamadı: %v", err)
	}

	if _, err := s.applyLateFees(ctx); err != nil {
		t.Fatalf("gecikme bedeli uygulanamadı: %v", err)
	}
	if _, err := s.applyLateFees(ctx); err != nil {
		t.Fatalf("ikinci çalıştırma başarısız: %v", err)
	}

	var items []models.InvoiceItem
	s.svc.DB.Where("invoice_id = ? AND type = ?", invoice.ID, "late_fee").Find(&items)
	if len(items) != 1 {
		t.Fatalf("gecikme bedeli kalemi = %d, beklenen 1", len(items))
	}
	if !items[0].Amount.Equal(decimal.NewFromInt(10)) {
		t.Errorf("gecikme bedeli = %v, beklenen 10", items[0].Amount)
	}
}

func TestTaskCatalogueIsComplete(t *testing.T) {
	s := newTestScheduler(t)

	tasks := s.Tasks()
	if len(tasks) < 15 {
		t.Errorf("kayıtlı görev sayısı = %d, en az 15 bekleniyordu", len(tasks))
	}

	// Every task must be runnable by name, which is what the cron key endpoint
	// and the CLI both rely on.
	for _, task := range tasks {
		if task.Name == "" || task.Run == nil {
			t.Errorf("eksik görev tanımı: %+v", task.Name)
		}
	}
}
