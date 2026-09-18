package services

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/modules"
	// The bundled providers register themselves on import.
	_ "github.com/smartcp/smartcp/internal/modules/notification"
)

// webhookSink stands in for the operator's endpoint and records what arrived.
type webhookSink struct {
	mu     sync.Mutex
	bodies []map[string]any
}

func (w *webhookSink) handler(rw http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	w.mu.Lock()
	w.bodies = append(w.bodies, body)
	w.mu.Unlock()
	rw.WriteHeader(http.StatusOK)
}

func (w *webhookSink) count() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.bodies)
}

func newAdmin(t *testing.T, svc *Container, email string) models.Admin {
	t.Helper()
	admin := models.Admin{
		Username: strings.SplitN(email, "@", 2)[0], Email: email,
		FirstName: "Test", LastName: "Yönetici", PasswordHash: "!", Active: true,
	}
	if err := svc.DB.Create(&admin).Error; err != nil {
		t.Fatalf("yönetici oluşturulamadı: %v", err)
	}
	return admin
}

func sample() modules.Notification {
	return modules.Notification{
		Title: "Yeni sipariş: SIP-000042", Message: "Deniz Kaya — 1.200,00 TRY",
		Level: modules.LevelSuccess, URL: "http://localhost/admin/siparisler/42",
		Attributes: map[string]string{"Müşteri": "Deniz Kaya"},
	}
}

// The rules editor never asks for a webhook URL: credentials live on the
// module. A rule with no settings of its own has to send with them.
func TestRuleSendsWithTheModuleSettings(t *testing.T) {
	svc := newTestContainer(t)
	ctx := context.Background()
	newAdmin(t, svc, "yonetim@ornek.com")

	sink := &webhookSink{}
	server := httptest.NewServer(http.HandlerFunc(sink.handler))
	defer server.Close()

	if err := svc.ModuleAdmin.Save(ctx, SaveInput{
		Module: "webhook", Kind: "notification", Active: true,
		Settings: map[string]any{"url": server.URL},
	}); err != nil {
		t.Fatalf("modül kaydedilemedi: %v", err)
	}
	svc.DB.Create(&models.NotificationRule{
		Name: "Siparişler webhook'a", EventType: EventOrderPlaced, Provider: "webhook", Active: true,
	})

	svc.Notify.Dispatch(ctx, EventOrderPlaced, sample())
	if sink.count() != 1 {
		t.Fatalf("webhook 1 kez çağrılmalıydı, %d kez çağrıldı", sink.count())
	}
}

// Switching the module off must silence its rules, not make them fail noisily
// or, worse, keep sending.
func TestInactiveModuleSilencesItsRules(t *testing.T) {
	svc := newTestContainer(t)
	ctx := context.Background()
	newAdmin(t, svc, "yonetim@ornek.com")

	sink := &webhookSink{}
	server := httptest.NewServer(http.HandlerFunc(sink.handler))
	defer server.Close()

	svc.ModuleAdmin.Save(ctx, SaveInput{
		Module: "webhook", Kind: "notification", Active: true,
		Settings: map[string]any{"url": server.URL},
	})
	svc.ModuleAdmin.Toggle(ctx, "notification", "webhook", false)
	svc.DB.Create(&models.NotificationRule{
		Name: "kapalı", EventType: EventOrderPlaced, Provider: "webhook", Active: true,
	})

	svc.Notify.Dispatch(ctx, EventOrderPlaced, sample())
	if sink.count() != 0 {
		t.Fatalf("kapalı modül üzerinden gönderim yapıldı: %d", sink.count())
	}
}

// "E-posta" is the editor's default channel and there is no email module: it
// has to be the host's own channel, and with no recipients it must reach the
// staff rather than vanish.
func TestEmailChannelReachesStaffByDefault(t *testing.T) {
	svc := newTestContainer(t)
	ctx := context.Background()
	newAdmin(t, svc, "birinci@ornek.com")
	newAdmin(t, svc, "ikinci@ornek.com")

	svc.DB.Create(&models.NotificationRule{
		Name: "Siparişler e-postayla", EventType: EventOrderPlaced, Provider: "email", Active: true,
	})
	svc.Notify.Dispatch(ctx, EventOrderPlaced, sample())

	var logged models.EmailLog
	if err := svc.DB.Order("id desc").First(&logged).Error; err != nil {
		t.Fatalf("e-posta günlüğe yazılmadı: %v", err)
	}
	if !strings.Contains(logged.To, "birinci@ornek.com") || !strings.Contains(logged.To, "ikinci@ornek.com") {
		t.Fatalf("alıcılar personel olmalıydı: %s", logged.To)
	}
	if !strings.Contains(logged.Subject, "SIP-000042") {
		t.Fatalf("konu olayı taşımıyor: %s", logged.Subject)
	}
	if !strings.Contains(logged.Body, "Deniz Kaya") {
		t.Fatal("gövde bildirim özniteliklerini içermiyor")
	}
}

func TestEmailChannelHonoursRuleRecipients(t *testing.T) {
	svc := newTestContainer(t)
	ctx := context.Background()
	newAdmin(t, svc, "yonetim@ornek.com")

	svc.DB.Create(&models.NotificationRule{
		Name: "muhasebeye", EventType: EventInvoicePaid, Provider: "email", Active: true,
		Recipients: models.StringList{"muhasebe@ornek.com"},
	})
	svc.Notify.Dispatch(ctx, EventInvoicePaid, sample())

	var logged models.EmailLog
	svc.DB.Order("id desc").First(&logged)
	if logged.To != "muhasebe@ornek.com" {
		t.Fatalf("kuraldaki alıcı kullanılmalıydı: %q", logged.To)
	}
}

// Every event lands in the staff bell; the nightly bulk ones do not, one row
// per overdue invoice would bury everything else there.
func TestDispatchFeedsTheStaffBell(t *testing.T) {
	svc := newTestContainer(t)
	ctx := context.Background()
	admin := newAdmin(t, svc, "yonetim@ornek.com")

	svc.Notify.Dispatch(ctx, EventOrderPlaced, sample())
	unread, err := svc.Notify.Unread(ctx, admin.ID, 10)
	if err != nil || len(unread) != 1 {
		t.Fatalf("personel çanında 1 bildirim bekleniyordu: %d (%v)", len(unread), err)
	}
	if unread[0].Title != "Yeni sipariş: SIP-000042" || unread[0].Link == "" {
		t.Fatalf("bildirim içeriği eksik: %+v", unread[0])
	}

	svc.Notify.Dispatch(ctx, EventInvoiceOverdue, sample())
	unread, _ = svc.Notify.Unread(ctx, admin.ID, 10)
	if len(unread) != 1 {
		t.Fatalf("toplu olay çana tek tek düşmemeli: %d", len(unread))
	}
}

// A staff reply must reach the customer's bell; the customer's own reply must
// not (they wrote it).
func TestStaffReplyNotifiesTheClientInApp(t *testing.T) {
	fixture := newOrderFixture(t)
	svc := fixture.svc
	ctx := context.Background()

	department := models.TicketDepartment{Name: "Destek", Email: "destek@ornek.com"}
	svc.DB.Create(&department)

	clientID := fixture.client.ID
	ticket, err := svc.Tickets.Open(ctx, OpenInput{
		ClientID: &clientID, DepartmentID: department.ID,
		Subject: "Site açılmıyor", Message: "Yardım", Priority: models.PriorityMedium,
	})
	if err != nil {
		t.Fatalf("talep açılamadı: %v", err)
	}

	if _, err := svc.Tickets.Reply(ctx, ReplyInput{
		TicketID: ticket.ID, Message: "Bakıyoruz, birazdan döneceğiz.",
	}, true); err != nil {
		t.Fatalf("personel yanıtı eklenemedi: %v", err)
	}

	var mine []models.Notification
	svc.DB.Where("client_id = ?", fixture.client.ID).Find(&mine)
	if len(mine) != 1 {
		t.Fatalf("müşteri çanında 1 bildirim bekleniyordu, %d bulundu", len(mine))
	}
	if !strings.Contains(mine[0].Title, ticket.Number) {
		t.Fatalf("bildirim talep numarasını taşımıyor: %s", mine[0].Title)
	}
}
