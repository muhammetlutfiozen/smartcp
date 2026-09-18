package services

import (
	"context"
	"strings"
	"testing"

	"github.com/smartcp/smartcp/internal/database"
	"github.com/smartcp/smartcp/internal/models"
	// The bundled provisioning modules register themselves on import.
	_ "github.com/smartcp/smartcp/internal/modules/provisioning"
)

// A module with no session API must not pretend to log the operator in: the
// panel address is returned, flagged as not single sign-on, so the button can
// say so.
func TestServerPanelLinkFallsBackToTheAddress(t *testing.T) {
	svc := newTestContainer(t)
	ctx := context.Background()

	server := models.Server{
		Name: "Elle kurulum", Module: "manual",
		Hostname: "panel.ornek.com", Port: 2087, Secure: true, Active: true,
	}
	if err := svc.DB.Create(&server).Error; err != nil {
		t.Fatalf("sunucu eklenemedi: %v", err)
	}

	link, err := svc.Provisioning.ServerPanelLink(ctx, server.ID)
	if err != nil {
		t.Fatalf("bağlantı alınamadı: %v", err)
	}
	if link.SingleSignOn {
		t.Fatal("manual modülü tek tıkla giriş sunmuyor, öyle işaretlenmemeli")
	}
	if link.URL != "https://panel.ornek.com:2087" {
		t.Fatalf("panel adresi yanlış: %s", link.URL)
	}

	// Every session into a server is worth a record of who opened it.
	var logged int64
	svc.DB.Model(&models.ActivityLog{}).Where("action = ?", "server.login").Count(&logged)
	if logged != 1 {
		t.Fatalf("1 işlem günlüğü bekleniyordu, %d bulundu", logged)
	}
}

// A server with no port set must not produce a literal :0 in the address.
func TestPanelAddressOmitsAnUnsetPort(t *testing.T) {
	svc := newTestContainer(t)
	ctx := context.Background()

	// Created the way the admin screen creates one: a cleared checkbox has to
	// survive the insert.
	server := models.Server{Name: "Varsayılan", Module: "manual", Hostname: "sunucu.ornek.com"}
	if err := database.CreateWithFlags(svc.DB.DB, &server); err != nil {
		t.Fatalf("sunucu eklenemedi: %v", err)
	}
	if server.Secure {
		t.Fatal("SSL kapalı kaydedilen sunucu güvenli olarak yazılmış")
	}

	link, err := svc.Provisioning.ServerPanelLink(ctx, server.ID)
	if err != nil {
		t.Fatalf("bağlantı alınamadı: %v", err)
	}
	if strings.Contains(link.URL, ":0") {
		t.Fatalf("port belirtilmemişken adrese :0 eklenmiş: %s", link.URL)
	}
	if link.URL != "http://sunucu.ornek.com" {
		t.Fatalf("beklenen adres değil: %s", link.URL)
	}
}

func TestServerPanelLinkRejectsAnUnknownServer(t *testing.T) {
	svc := newTestContainer(t)
	if _, err := svc.Provisioning.ServerPanelLink(context.Background(), 4242); err == nil {
		t.Fatal("olmayan sunucu için bağlantı üretilmemeliydi")
	}
}

// The modules that do issue a session advertise it, so the panel can show the
// button only where it means something.
func TestSessionCapableModulesAdvertiseAdminSSO(t *testing.T) {
	svc := newTestContainer(t)
	for _, name := range []string{"cpanel", "plesk", "directadmin"} {
		mod, err := svc.Registry.Server(name)
		if err != nil {
			t.Fatalf("%s modülü kayıtlı değil: %v", name, err)
		}
		if !mod.Meta().Supports("admin_sso") {
			t.Errorf("%s admin_sso yeteneğini bildirmiyor", name)
		}
	}
	// manual has no remote API at all.
	mod, _ := svc.Registry.Server("manual")
	if mod.Meta().Supports("admin_sso") {
		t.Error("manual modülü admin_sso bildirmemeli")
	}
}

// A connection test that succeeds has to be visible on the server card: the
// result is what the card, the dashboard's "servers down" count and the
// outage alert all read.
func TestServerTestPersistsTheResult(t *testing.T) {
	svc := newTestContainer(t)
	ctx := context.Background()

	server := models.Server{Name: "Elle", Module: "manual", Hostname: "panel.ornek.com", Active: true}
	if err := database.CreateWithFlags(svc.DB.DB, &server); err != nil {
		t.Fatalf("sunucu eklenemedi: %v", err)
	}

	status, err := svc.Provisioning.TestServer(ctx, server.ID)
	if err != nil {
		t.Fatalf("test başarısız: %v", err)
	}
	if !status.Reachable {
		t.Fatalf("manual modülü her zaman erişilebilir olmalı: %+v", status)
	}

	var stored models.Server
	svc.DB.First(&stored, server.ID)
	if !stored.Reachable {
		t.Fatal("başarılı test kayda yansımadı: sunucu hâlâ erişilemez görünüyor")
	}
	if stored.LastCheckAt == nil {
		t.Fatal("son kontrol zamanı yazılmadı")
	}
	if stored.StatusMsg != status.Message {
		t.Fatalf("durum mesajı yazılmadı: %q", stored.StatusMsg)
	}
}
