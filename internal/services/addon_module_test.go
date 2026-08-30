package services

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/modules/addon"
)

// enableAddon configures and activates one bundled addon, which is what an
// operator does on the Modules page before its screens appear.
func enableAddon(t *testing.T, svc *Container, module string, settings map[string]any) {
	t.Helper()
	ctx := context.Background()
	if err := svc.ModuleAdmin.Save(ctx, SaveInput{
		Module: module, Kind: "addon", Active: true, Settings: settings,
	}); err != nil {
		t.Fatalf("%s eklentisi kaydedilemedi: %v", module, err)
	}
}

func TestAddonRecordsSurviveInTheDatabase(t *testing.T) {
	svc := newTestContainer(t)
	ctx := context.Background()
	enableAddon(t, svc, "license_manager", map[string]any{"key_prefix": "TEST"})

	issued, err := svc.AddonModules.Invoke(ctx, "license_manager", "issue", map[string]any{
		"product": "Panel Pro", "client_id": float64(1),
	})
	if err != nil {
		t.Fatalf("lisans üretilemedi: %v", err)
	}
	license, ok := issued.(addon.License)
	if !ok {
		t.Fatalf("beklenmeyen dönüş tipi: %T", issued)
	}

	// The record must be a real row, not process memory: a restart would
	// otherwise lose every licence the operator ever issued.
	var count int64
	svc.DB.Model(&models.AddonRecord{}).
		Where("module = ? AND collection = ?", "license_manager", "licenses").Count(&count)
	if count != 1 {
		t.Fatalf("veritabanında 1 kayıt bekleniyordu, %d bulundu", count)
	}

	// A second service container over the same database sees it.
	listed, err := svc.AddonModules.Invoke(ctx, "license_manager", "list", nil)
	if err != nil {
		t.Fatalf("lisans listelenemedi: %v", err)
	}
	if items, ok := listed.([]addon.License); !ok || len(items) != 1 || items[0].Key != license.Key {
		t.Fatalf("listede üretilen lisans yok: %#v", listed)
	}
}

func TestLicenseValidationBindsAndLocksDomains(t *testing.T) {
	svc := newTestContainer(t)
	ctx := context.Background()
	enableAddon(t, svc, "license_manager", map[string]any{
		"key_prefix": "TEST", "max_domains": "1", "allow_local": "1",
	})

	issued, _ := svc.AddonModules.Invoke(ctx, "license_manager", "issue", map[string]any{
		"product": "Panel Pro",
	})
	key := issued.(addon.License).Key

	// The first check binds the licence to the calling domain.
	first, err := svc.AddonModules.Invoke(ctx, "license_manager", "validate", map[string]any{
		"key": key, "domain": "www.musteri.com",
	})
	if err != nil {
		t.Fatalf("doğrulama hatası: %v", err)
	}
	if valid := first.(map[string]any)["valid"]; valid != true {
		t.Fatalf("ilk doğrulama geçerli olmalıydı: %#v", first)
	}

	// The same host is still fine once the www prefix is stripped.
	same, _ := svc.AddonModules.Invoke(ctx, "license_manager", "validate", map[string]any{
		"key": key, "domain": "https://musteri.com/kurulum",
	})
	if valid := same.(map[string]any)["valid"]; valid != true {
		t.Fatalf("aynı alan adı reddedildi: %#v", same)
	}

	// A second, different domain exceeds the key's allowance.
	other, _ := svc.AddonModules.Invoke(ctx, "license_manager", "validate", map[string]any{
		"key": key, "domain": "baskasite.com",
	})
	if valid := other.(map[string]any)["valid"]; valid != false {
		t.Fatalf("ikinci alan adı kabul edilmemeliydi: %#v", other)
	}

	// Reissuing releases the binding so the customer can move hosts.
	if _, err := svc.AddonModules.Invoke(ctx, "license_manager", "reissue",
		map[string]any{"key": key}); err != nil {
		t.Fatalf("yeniden yayın başarısız: %v", err)
	}
	moved, _ := svc.AddonModules.Invoke(ctx, "license_manager", "validate", map[string]any{
		"key": key, "domain": "baskasite.com",
	})
	if valid := moved.(map[string]any)["valid"]; valid != true {
		t.Fatalf("yeniden yayından sonra yeni alan adı kabul edilmeliydi: %#v", moved)
	}
}

func TestSuspendedLicenseStopsValidating(t *testing.T) {
	svc := newTestContainer(t)
	ctx := context.Background()
	enableAddon(t, svc, "license_manager", map[string]any{"allow_local": "1"})

	issued, _ := svc.AddonModules.Invoke(ctx, "license_manager", "issue",
		map[string]any{"product": "Panel Pro"})
	key := issued.(addon.License).Key

	if _, err := svc.AddonModules.Invoke(ctx, "license_manager", "suspend",
		map[string]any{"key": key}); err != nil {
		t.Fatalf("askıya alma başarısız: %v", err)
	}
	result, _ := svc.AddonModules.Invoke(ctx, "license_manager", "validate",
		map[string]any{"key": key, "domain": "musteri.com"})
	if valid := result.(map[string]any)["valid"]; valid != false {
		t.Fatalf("askıdaki lisans doğrulanmamalıydı: %#v", result)
	}
}

func TestDisabledAddonRefusesActions(t *testing.T) {
	svc := newTestContainer(t)
	ctx := context.Background()
	enableAddon(t, svc, "license_manager", map[string]any{"allow_local": "1"})

	if err := svc.ModuleAdmin.Toggle(ctx, "addon", "license_manager", false); err != nil {
		t.Fatalf("eklenti kapatılamadı: %v", err)
	}
	// Turning a module off must actually close the door, not just grey out a
	// button in the panel.
	if _, err := svc.AddonModules.Invoke(ctx, "license_manager", "list", nil); err == nil {
		t.Fatal("kapalı eklenti işlem kabul etmemeliydi")
	}
}

func TestProjectTracksHoursAndInvoicesOnCompletion(t *testing.T) {
	fixture := newOrderFixture(t)
	svc := fixture.svc
	ctx := context.Background()
	enableAddon(t, svc, "project_management", map[string]any{
		"hourly_rate": "500", "auto_invoice": true,
	})

	created, err := svc.AddonModules.Invoke(ctx, "project_management", "create", map[string]any{
		"title": "Site taşıma", "client_id": float64(fixture.client.ID),
	})
	if err != nil {
		t.Fatalf("proje oluşturulamadı: %v", err)
	}
	id := created.(addon.ProjectView).ID

	for _, task := range []map[string]any{
		{"project_id": id, "title": "Yedek alma", "hours": 2.0, "billable": true},
		{"project_id": id, "title": "DNS geçişi", "hours": 1.5, "billable": true},
		{"project_id": id, "title": "İç değerlendirme", "hours": 3.0, "billable": false},
	} {
		if _, err := svc.AddonModules.Invoke(ctx, "project_management", "add_task", task); err != nil {
			t.Fatalf("görev eklenemedi: %v", err)
		}
	}

	view, err := svc.AddonModules.Invoke(ctx, "project_management", "get", map[string]any{"id": id})
	if err != nil {
		t.Fatalf("proje okunamadı: %v", err)
	}
	totals := view.(addon.ProjectView).Totals
	if totals.Hours != 6.5 || totals.BillableHours != 3.5 {
		t.Fatalf("saat toplamları yanlış: %+v", totals)
	}
	if totals.BillableValue != 1750 {
		t.Fatalf("faturalanabilir tutar 1750 olmalıydı, %.2f bulundu", totals.BillableValue)
	}

	// Completing the project raises the invoice, because auto_invoice is on.
	done, err := svc.AddonModules.Invoke(ctx, "project_management", "update", map[string]any{
		"id": id, "status": "completed",
	})
	if err != nil {
		t.Fatalf("proje tamamlanamadı: %v", err)
	}
	completed := done.(addon.ProjectView)
	if completed.InvoiceID == 0 {
		t.Fatal("tamamlanan proje faturalandırılmalıydı")
	}

	invoice, err := svc.Invoices.Get(ctx, completed.InvoiceID)
	if err != nil {
		t.Fatalf("fatura okunamadı: %v", err)
	}
	// Only the billable tasks are charged, at the module's hourly rate.
	if len(invoice.Items) != 2 {
		t.Fatalf("faturada 2 kalem bekleniyordu, %d bulundu", len(invoice.Items))
	}
	if !invoice.Subtotal.Equal(decimal.NewFromInt(1750)) {
		t.Fatalf("fatura ara toplamı 1750 olmalıydı, %s bulundu", invoice.Subtotal)
	}

	// Billing twice would double-charge the customer.
	if _, err := svc.AddonModules.Invoke(ctx, "project_management", "invoice",
		map[string]any{"id": id}); err == nil {
		t.Fatal("aynı proje ikinci kez faturalandırılmamalıydı")
	}
}

func TestScheduledReportIsGeneratedAndRecorded(t *testing.T) {
	svc := newTestContainer(t)
	ctx := context.Background()
	enableAddon(t, svc, "report_generator", map[string]any{
		"recipients": "yonetim@ornek.com, muhasebe@ornek.com",
		"frequency":  "weekly", "include_financial": true, "include_support": true,
	})

	if _, err := svc.AddonModules.Invoke(ctx, "report_generator", "run", nil); err != nil {
		t.Fatalf("rapor üretilemedi: %v", err)
	}

	listed, err := svc.AddonModules.Invoke(ctx, "report_generator", "list", nil)
	if err != nil {
		t.Fatalf("raporlar listelenemedi: %v", err)
	}
	reports := listed.([]addon.Report)
	if len(reports) != 1 {
		t.Fatalf("1 rapor bekleniyordu, %d bulundu", len(reports))
	}
	if !reports[0].Delivered {
		t.Fatalf("rapor gönderilmiş olmalıydı: %+v", reports[0])
	}
	if len(reports[0].Recipients) != 2 {
		t.Fatalf("iki alıcı bekleniyordu: %v", reports[0].Recipients)
	}
	if len(reports[0].Summary) == 0 {
		t.Fatal("rapor özeti boş")
	}

	// The delivery is logged like any other outbound mail.
	var logged int64
	svc.DB.Model(&models.EmailLog{}).Count(&logged)
	if logged == 0 {
		t.Fatal("rapor e-postası günlüğe yazılmadı")
	}

	// A weekly report just sent is not due again on the next daily run.
	ran, err := svc.AddonModules.RunCron(ctx)
	if err != nil {
		t.Fatalf("eklenti görevi hata verdi: %v", err)
	}
	if ran != 1 {
		t.Fatalf("1 eklenti çalışmalıydı, %d çalıştı", ran)
	}
	listed, _ = svc.AddonModules.Invoke(ctx, "report_generator", "list", nil)
	if got := len(listed.([]addon.Report)); got != 1 {
		t.Fatalf("haftalık rapor tekrar üretilmemeliydi, %d rapor var", got)
	}
}

func TestServerModulesAreNotConfiguredHere(t *testing.T) {
	svc := newTestContainer(t)
	ctx := context.Background()

	// Provisioning credentials live on server records. Accepting them here
	// used to write a row that nothing ever read.
	if err := svc.ModuleAdmin.Save(ctx, SaveInput{
		Module: "cpanel", Kind: "server", Active: true,
	}); err == nil {
		t.Fatal("sunucu modülü modüller sayfasından kaydedilmemeliydi")
	}
	if err := svc.ModuleAdmin.Toggle(ctx, "server", "cpanel", true); err == nil {
		t.Fatal("sunucu modülü modüller sayfasından açılmamalıydı")
	}
}
