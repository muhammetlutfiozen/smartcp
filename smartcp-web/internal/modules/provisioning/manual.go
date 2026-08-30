package provisioning

import (
	"context"

	"github.com/smartcp/smartcp/internal/modules"
)

func init() { modules.RegisterServer(&Manual{}) }

// Manual is the no-op provisioning module used by products that staff set up
// by hand: dedicated servers, licences, consultancy and colocation. Every
// lifecycle call succeeds and simply records the state change, which keeps the
// billing engine and the client area working unchanged.
type Manual struct{}

// Meta describes the module to the admin UI.
func (m *Manual) Meta() modules.Meta {
	return modules.Meta{
		Name:            "manual",
		DisplayName:     "Manuel Kurulum",
		Kind:            modules.KindServer,
		Version:         "1.0.0",
		Author:          "Smart CP",
		Description:     "Otomatik sağlama yapılmayan ürünler için. Tüm işlemler yönetici tarafından elle yapılır, faturalama ve müşteri paneli normal çalışır.",
		WHMCSEquivalent: []string{"", "none", "autorelease"},
		Capabilities: []string{
			modules.CapCreate, modules.CapSuspend, modules.CapUnsuspend,
			modules.CapTerminate, modules.CapChangePackage, modules.CapChangePassword,
		},
		Fields: []modules.Field{
			{Name: "notify_admins", Label: "Yöneticilere Bildir", Type: modules.FieldCheckbox, Default: "1",
				Description: "Her yaşam döngüsü olayında yöneticilere görev bildirimi gönderilir."},
			{Name: "setup_notes", Label: "Kurulum Notları", Type: modules.FieldTextarea,
				Description: "Yöneticiye gösterilecek kurulum talimatları."},
		},
	}
}

// TestConnection always succeeds; there is no remote system to reach.
func (m *Manual) TestConnection(ctx context.Context, cfg modules.ServerConfig) (modules.ServerStatus, error) {
	return modules.ServerStatus{Reachable: true, Message: "Manuel modül: uzak bağlantı gerekmez"}, nil
}

// Create marks the service as awaiting manual setup.
func (m *Manual) Create(ctx context.Context, req modules.AccountRequest) (modules.AccountResult, error) {
	return modules.AccountResult{
		RemoteID: req.Domain,
		Username: req.Username,
		Password: req.Password,
		Message:  "Hizmet manuel kurulum için kaydedildi",
	}, nil
}

// Suspend records the suspension without contacting a remote system.
func (m *Manual) Suspend(ctx context.Context, req modules.AccountRequest) error { return nil }

// Unsuspend records the reactivation.
func (m *Manual) Unsuspend(ctx context.Context, req modules.AccountRequest) error { return nil }

// Terminate records the termination.
func (m *Manual) Terminate(ctx context.Context, req modules.AccountRequest) error { return nil }

// ChangePackage records the package change.
func (m *Manual) ChangePackage(ctx context.Context, req modules.AccountRequest) error { return nil }

// ChangePassword records the password change.
func (m *Manual) ChangePassword(ctx context.Context, req modules.AccountRequest) error { return nil }
