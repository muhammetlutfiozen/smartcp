package services

import (
	"context"
	"strings"
	"testing"

	"github.com/smartcp/smartcp/internal/models"
	// The bundled gateways register themselves on import; without this the
	// test binary has an empty module registry.
	_ "github.com/smartcp/smartcp/internal/modules/gateway"
)

// Stripe needs a secret key. A WHMCS migration that cannot decrypt one still
// has to land everything else it recovered, so the rule is: save what you have,
// refuse to switch it on.
func TestIncompleteModuleSavesAsDraftButWillNotActivate(t *testing.T) {
	svc := newTestContainer(t)
	ctx := context.Background()

	if err := svc.ModuleAdmin.Save(ctx, SaveInput{
		Module: "stripe", Kind: "gateway", Active: true,
		Settings: map[string]any{"publishable_key": "pk_test_123"},
	}); err == nil {
		t.Fatal("eksik alanla etkin kayıt kabul edilmemeliydi")
	} else if !strings.Contains(err.Error(), "Secret Key") {
		// The refusal has to name the field, not fail for some other reason.
		t.Fatalf("beklenen zorunlu alan hatası değil: %v", err)
	}

	// The same configuration is accepted as an inactive draft.
	if err := svc.ModuleAdmin.Save(ctx, SaveInput{
		Module: "stripe", Kind: "gateway", Active: false,
		Settings: map[string]any{"publishable_key": "pk_test_123"},
	}); err != nil {
		t.Fatalf("kapalı taslak kaydedilemedi: %v", err)
	}

	var row models.Gateway
	if err := svc.DB.Where("module = ?", "stripe").First(&row).Error; err != nil {
		t.Fatalf("taslak yazılmadı: %v", err)
	}
	if row.Active {
		t.Fatal("taslak etkin olmamalıydı")
	}

	// Switching it on is where the missing credential has to be caught.
	if err := svc.ModuleAdmin.Toggle(ctx, "gateway", "stripe", true); err == nil {
		t.Fatal("eksik alanla etkinleştirme kabul edilmemeliydi")
	} else if !strings.Contains(err.Error(), "Secret Key") {
		t.Fatalf("beklenen zorunlu alan hatası değil: %v", err)
	}

	// Once the secret is supplied, activation goes through.
	if err := svc.ModuleAdmin.Save(ctx, SaveInput{
		Module: "stripe", Kind: "gateway", Active: false,
		Settings: map[string]any{"secret_key": "sk_test_123"},
	}); err != nil {
		t.Fatalf("gizli anahtar kaydedilemedi: %v", err)
	}
	if err := svc.ModuleAdmin.Toggle(ctx, "gateway", "stripe", true); err != nil {
		t.Fatalf("tamamlanmış modül etkinleştirilemedi: %v", err)
	}

	svc.DB.Where("module = ?", "stripe").First(&row)
	if !row.Active {
		t.Fatal("modül etkin olmalıydı")
	}
	// The draft's first value survived the second save.
	settings := svc.Cipher.DecryptMap(row.Settings)
	if settings["publishable_key"] != "pk_test_123" {
		t.Fatalf("önceki ayar kaybolmuş: %#v", settings)
	}
}

// Turning a module off never asks for credentials: the operator is trying to
// stop it, which must always be possible.
func TestDeactivationNeverBlocks(t *testing.T) {
	svc := newTestContainer(t)
	ctx := context.Background()

	if err := svc.ModuleAdmin.Save(ctx, SaveInput{
		Module: "stripe", Kind: "gateway", Active: false,
		Settings: map[string]any{"publishable_key": "pk_test_123"},
	}); err != nil {
		t.Fatalf("taslak kaydedilemedi: %v", err)
	}
	if err := svc.ModuleAdmin.Toggle(ctx, "gateway", "stripe", false); err != nil {
		t.Fatalf("kapatma engellenmemeliydi: %v", err)
	}
}
