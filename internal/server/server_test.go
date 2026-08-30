package server

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/smartcp/smartcp/internal/auth"
	"github.com/smartcp/smartcp/internal/config"
	"github.com/smartcp/smartcp/internal/database"
	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/services"
)

// testRig is the real router over a real SQLite database: these tests exercise
// routing, authentication and permission gating exactly as production does.
type testRig struct {
	t       *testing.T
	svc     *services.Container
	handler http.Handler
}

func newRig(t *testing.T) *testRig {
	t.Helper()

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := &config.Config{
		App: config.App{
			Name: "Smart CP Test", Env: "development", Timezone: "UTC",
			Currency: "TRY", EncKey: "test-encryption-key-for-unit-tests",
			CompanyName: "Test A.Ş.", URL: "http://localhost", ClientURL: "http://localhost",
		},
		Auth: config.Auth{
			JWTSecret: "test-secret-key-at-least-32-characters", BcryptCost: 10, Issuer: "test",
			AccessTTL: 30 * time.Minute, RefreshTTL: 24 * time.Hour,
		},
		Database: config.Database{Driver: "sqlite", Path: filepath.Join(t.TempDir(), "server.db")},
		Mail:     config.Mail{Driver: "log"},
		HTTP:     config.HTTP{RateLimit: 1000, WebRoot: t.TempDir()},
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
	if err := svc.Pricing.EnsureDefaults(context.Background()); err != nil {
		t.Fatalf("para birimleri kurulamadı: %v", err)
	}

	return &testRig{t: t, svc: svc, handler: Router(svc, cfg, nil)}
}

// admin inserts a staff account with the given permissions and returns a bearer
// token for it.
func (r *testRig) admin(username string, permissions ...string) (models.Admin, string) {
	r.t.Helper()

	role := models.AdminRole{Name: username + "-role", Permissions: permissions}
	if err := r.svc.DB.Create(&role).Error; err != nil {
		r.t.Fatalf("rol oluşturulamadı: %v", err)
	}
	admin := models.Admin{
		RoleID: role.ID, Username: username, Email: username + "@ornek.com",
		FirstName: username, Active: true,
	}
	if err := r.svc.DB.Create(&admin).Error; err != nil {
		r.t.Fatalf("yönetici oluşturulamadı: %v", err)
	}

	token, _, err := r.svc.Tokens.Issue(admin.ID, auth.ScopeAdmin, func(c *auth.Claims) {
		c.Email = admin.Email
		c.Name = admin.Username
		c.RoleID = role.ID
		c.Permissions = permissions
		c.TwoFactorOK = true
	})
	if err != nil {
		r.t.Fatalf("belirteç üretilemedi: %v", err)
	}
	return admin, token
}

// do issues a request and returns the status and decoded body.
func (r *testRig) do(method, path, token, body string) (int, map[string]any) {
	r.t.Helper()

	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}

	rec := httptest.NewRecorder()
	r.handler.ServeHTTP(rec, req)

	out := map[string]any{}
	if rec.Body.Len() > 0 {
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
	}
	return rec.Code, out
}

func TestHealthIsPublic(t *testing.T) {
	rig := newRig(t)
	code, body := rig.do(http.MethodGet, "/api/v1/health", "", "")
	if code != http.StatusOK {
		t.Fatalf("sağlık kontrolü = %d, 200 bekleniyordu", code)
	}
	if body["status"] != "ok" {
		t.Errorf("durum = %v", body["status"])
	}
}

func TestAdminRoutesRequireAuthentication(t *testing.T) {
	rig := newRig(t)
	for _, path := range []string{"/api/v1/admin/clients", "/api/v1/admin/settings"} {
		if code, _ := rig.do(http.MethodGet, path, "", ""); code != http.StatusUnauthorized {
			t.Errorf("%s belirteçsiz = %d, 401 bekleniyordu", path, code)
		}
	}
}

func TestPermissionGateRejectsMissingPermission(t *testing.T) {
	rig := newRig(t)
	_, token := rig.admin("destekci", "dashboard.view", "tickets.view")

	if code, _ := rig.do(http.MethodGet, "/api/v1/admin/tickets", token, ""); code != http.StatusOK {
		t.Errorf("izinli uç = %d, 200 bekleniyordu", code)
	}
	if code, _ := rig.do(http.MethodGet, "/api/v1/admin/clients", token, ""); code != http.StatusForbidden {
		t.Errorf("izinsiz uç = %d, 403 bekleniyordu", code)
	}
}

func TestSearchOnlyReturnsPermittedSections(t *testing.T) {
	rig := newRig(t)

	client := models.Client{
		FirstName: "Arama", LastName: "Testi", Email: "arama@ornek.com",
		ClientNumber: "M000900", Country: "TR", Status: models.ClientActive,
		Credit: decimal.Zero,
	}
	rig.svc.DB.Create(&client)
	rig.svc.DB.Create(&models.Invoice{
		ClientID: client.ID, Number: "SCP-9100", Status: models.InvoiceUnpaid,
		Total: decimal.NewFromInt(10), Currency: "TRY", CurrencyID: 1,
	})

	// A support operator may find the ticket queue but not billing or accounts.
	_, support := rig.admin("sadece-destek", "dashboard.view", "tickets.view")
	code, body := rig.do(http.MethodGet, "/api/v1/admin/search?q=arama", support, "")
	if code != http.StatusOK {
		t.Fatalf("arama = %d, 200 bekleniyordu", code)
	}
	data, _ := body["data"].(map[string]any)
	if _, leaked := data["clients"]; leaked {
		t.Error("izinsiz operatöre müşteri sonuçları sızdı")
	}
	if _, leaked := data["invoices"]; leaked {
		t.Error("izinsiz operatöre fatura sonuçları sızdı")
	}
	if _, ok := data["tickets"]; !ok {
		t.Error("izinli bölüm (talepler) dönmedi")
	}

	// A billing operator sees the sections their role covers.
	_, billing := rig.admin("muhasebe", "dashboard.view", "clients.view", "invoices.view")
	_, body = rig.do(http.MethodGet, "/api/v1/admin/search?q=arama", billing, "")
	data, _ = body["data"].(map[string]any)
	clients, _ := data["clients"].([]any)
	if len(clients) == 0 {
		t.Error("yetkili operatör müşteriyi bulamadı")
	}
}

func TestTodoCannotBeOverwrittenByAnotherOperator(t *testing.T) {
	rig := newRig(t)
	owner, ownerToken := rig.admin("sahip", "dashboard.view")
	_, otherToken := rig.admin("digeri", "dashboard.view")

	code, body := rig.do(http.MethodPost, "/api/v1/admin/todos", ownerToken,
		`{"title":"Sunucu bakımı","priority":"high"}`)
	if code != http.StatusOK {
		t.Fatalf("görev oluşturma = %d: %v", code, body)
	}
	data, _ := body["data"].(map[string]any)
	todoID := int(data["id"].(float64))
	if int(data["admin_id"].(float64)) != int(owner.ID) {
		t.Fatalf("görev sahibi = %v, %d bekleniyordu", data["admin_id"], owner.ID)
	}

	// Another operator must not be able to edit it, even by sending its id.
	code, _ = rig.do(http.MethodPost, "/api/v1/admin/todos", otherToken,
		`{"id":`+itoa(todoID)+`,"title":"Ele geçirildi","priority":"low"}`)
	if code != http.StatusForbidden {
		t.Errorf("başkasının görevini düzenleme = %d, 403 bekleniyordu", code)
	}

	// Nor delete it.
	code, _ = rig.do(http.MethodDelete, "/api/v1/admin/todos/"+itoa(todoID), otherToken, "")
	if code != http.StatusNotFound {
		t.Errorf("başkasının görevini silme = %d, 404 bekleniyordu", code)
	}

	// The owner still can.
	if code, _ = rig.do(http.MethodDelete, "/api/v1/admin/todos/"+itoa(todoID), ownerToken, ""); code != http.StatusNoContent {
		t.Errorf("sahibinin silmesi = %d, 204 bekleniyordu", code)
	}
}

func TestTodoOwnerCannotBeForgedOnCreate(t *testing.T) {
	rig := newRig(t)
	victim, _ := rig.admin("kurban", "dashboard.view")
	_, attackerToken := rig.admin("saldirgan", "dashboard.view")

	_, body := rig.do(http.MethodPost, "/api/v1/admin/todos", attackerToken,
		`{"title":"Sahte görev","admin_id":`+itoa(int(victim.ID))+`}`)
	data, _ := body["data"].(map[string]any)
	if int(data["admin_id"].(float64)) == int(victim.ID) {
		t.Error("gövdeden gelen admin_id kabul edildi")
	}
}

func TestDuplicateNameReturnsConflictNotServerError(t *testing.T) {
	rig := newRig(t)
	_, token := rig.admin("yonetici", "staff.manage", "staff.view")

	body := `{"name":"Tekrarlı Rol","permissions":["dashboard.view"]}`
	if code, _ := rig.do(http.MethodPost, "/api/v1/admin/roles", token, body); code != http.StatusOK {
		t.Fatalf("ilk rol kaydı = %d, 200 bekleniyordu", code)
	}

	code, out := rig.do(http.MethodPost, "/api/v1/admin/roles", token, body)
	if code != http.StatusConflict {
		t.Fatalf("yinelenen ad = %d, 409 bekleniyordu", code)
	}
	apiErr, _ := out["error"].(map[string]any)
	if apiErr["code"] != "conflict" {
		t.Errorf("hata kodu = %v, conflict bekleniyordu", apiErr["code"])
	}
}

func TestClientRoutesRejectAdminToken(t *testing.T) {
	rig := newRig(t)
	_, token := rig.admin("personel", "*")

	// Scope separation: a staff token must not open the customer API.
	if code, _ := rig.do(http.MethodGet, "/api/v1/client/dashboard", token, ""); code == http.StatusOK {
		t.Error("yönetici belirteci müşteri API'sine erişebildi")
	}
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	digits := ""
	for v > 0 {
		digits = string(rune('0'+v%10)) + digits
		v /= 10
	}
	return digits
}

func TestAPICredentialAuthenticatesAdminAPI(t *testing.T) {
	rig := newRig(t)
	owner, ownerToken := rig.admin("anahtar-sahibi", "staff.manage", "clients.view")

	// Mint a credential the way the settings screen does.
	code, body := rig.do(http.MethodPost, "/api/v1/admin/api-credentials", ownerToken,
		`{"name":"Mobil uygulama","permissions":["clients.view"]}`)
	if code != http.StatusCreated && code != http.StatusOK {
		t.Fatalf("anahtar oluşturma = %d: %v", code, body)
	}
	data, _ := body["data"].(map[string]any)
	credential, _ := data["credential"].(map[string]any)
	identifier, _ := credential["identifier"].(string)
	secret, _ := data["secret"].(string)
	if identifier == "" || secret == "" {
		t.Fatalf("anahtar eksik döndü: %v", data)
	}
	_ = owner

	// The credential must open the admin API on its own, with no session.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/clients", nil)
	req.Header.Set("X-API-Identifier", identifier)
	req.Header.Set("X-API-Secret", secret)
	rec := httptest.NewRecorder()
	rig.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("API anahtarıyla erişim = %d, 200 bekleniyordu: %s", rec.Code, rec.Body.String())
	}

	// And it must respect the permissions it was granted.
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/settings", nil)
	req.Header.Set("X-API-Identifier", identifier)
	req.Header.Set("X-API-Secret", secret)
	rec = httptest.NewRecorder()
	rig.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("izinsiz uç = %d, 403 bekleniyordu", rec.Code)
	}

	// A wrong secret opens nothing.
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/clients", nil)
	req.Header.Set("X-API-Identifier", identifier)
	req.Header.Set("X-API-Secret", "yanlis")
	rec = httptest.NewRecorder()
	rig.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("hatalı gizli anahtar = %d, 401 bekleniyordu", rec.Code)
	}
}
