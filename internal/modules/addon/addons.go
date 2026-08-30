// Package addon implements Smart CP addon modules, the counterparts of the
// WHMCS addon modules that extend the admin area with extra features.
package addon

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/smartcp/smartcp/internal/modules"
)

func init() {
	modules.RegisterAddon(&LicenseManager{})
	modules.RegisterAddon(&ProjectManagement{})
	modules.RegisterAddon(&ReportGenerator{})
}

// store is the in-memory backing used by the bundled addons. Real deployments
// swap this for the database handle the addon receives through its config.
type store struct {
	licenses map[string]License
	projects map[string]Project
}

var mem = &store{licenses: map[string]License{}, projects: map[string]Project{}}

// License is one issued software licence key.
type License struct {
	Key        string    `json:"key"`
	ServiceID  uint      `json:"service_id"`
	ClientID   uint      `json:"client_id"`
	Product    string    `json:"product"`
	Domains    []string  `json:"domains"`
	IPs        []string  `json:"ips"`
	Status     string    `json:"status"` // active|suspended|expired|reissue
	ValidUntil time.Time `json:"valid_until"`
	LastCheck  time.Time `json:"last_check"`
	CheckCount int       `json:"check_count"`
}

// LicenseManager issues and validates software licence keys, the equivalent of
// the WHMCS Licensing Addon.
type LicenseManager struct{}

// Meta describes the module to the admin UI.
func (l *LicenseManager) Meta() modules.Meta {
	return modules.Meta{
		Name: "license_manager", DisplayName: "Lisans Yöneticisi", Kind: modules.KindAddon,
		Version: "1.0.0", Author: "Smart CP",
		Description:     "Yazılım ürünleriniz için lisans anahtarı üretir, doğrular ve domain/IP kilidi uygular.",
		WHMCSEquivalent: []string{"licensing"},
		Fields: []modules.Field{
			{Name: "key_prefix", Label: "Anahtar Öneki", Type: modules.FieldText, Default: "SCP"},
			{Name: "allow_local", Label: "Yerel Adreslere İzin Ver", Type: modules.FieldCheckbox, Default: "1",
				Description: "localhost ve özel IP aralıklarından gelen doğrulamalara izin verir."},
			{Name: "check_frequency", Label: "Doğrulama Sıklığı (saat)", Type: modules.FieldNumber, Default: "24"},
			{Name: "reissue_limit", Label: "Yeniden Yayın Limiti", Type: modules.FieldNumber, Default: "3"},
		},
	}
}

// Activate prepares the addon for use.
func (l *LicenseManager) Activate(ctx context.Context, cfg modules.AddonConfig) error { return nil }

// Deactivate tears the addon down.
func (l *LicenseManager) Deactivate(ctx context.Context, cfg modules.AddonConfig) error { return nil }

// Pages lists the admin screens the addon contributes.
func (l *LicenseManager) Pages() []modules.AddonPage {
	return []modules.AddonPage{
		{Slug: "licenses", Title: "Lisanslar", Icon: "key", Permission: "services.view"},
	}
}

// Handle serves an addon action.
func (l *LicenseManager) Handle(ctx context.Context, cfg modules.AddonConfig, action string, payload map[string]any) (any, error) {
	switch action {
	case "list":
		out := make([]License, 0, len(mem.licenses))
		for _, lic := range mem.licenses {
			out = append(out, lic)
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
		return out, nil

	case "issue":
		key := generateKey(cfg.Params.StrOr("key_prefix", "SCP"))
		lic := License{
			Key:        key,
			ServiceID:  toUint(payload["service_id"]),
			ClientID:   toUint(payload["client_id"]),
			Product:    fmt.Sprint(payload["product"]),
			Status:     "active",
			ValidUntil: time.Now().AddDate(1, 0, 0),
		}
		mem.licenses[key] = lic
		return lic, nil

	case "validate":
		key := strings.TrimSpace(fmt.Sprint(payload["key"]))
		domain := strings.ToLower(strings.TrimSpace(fmt.Sprint(payload["domain"])))
		lic, ok := mem.licenses[key]
		if !ok {
			return map[string]any{"valid": false, "reason": "Lisans anahtarı bulunamadı"}, nil
		}
		if lic.Status != "active" {
			return map[string]any{"valid": false, "reason": "Lisans " + lic.Status}, nil
		}
		if time.Now().After(lic.ValidUntil) {
			return map[string]any{"valid": false, "reason": "Lisans süresi dolmuş"}, nil
		}
		// The first validation binds the licence to the calling domain.
		if len(lic.Domains) == 0 && domain != "" {
			lic.Domains = []string{domain}
		} else if domain != "" && !contains(lic.Domains, domain) {
			return map[string]any{"valid": false, "reason": "Lisans bu alan adı için geçerli değil"}, nil
		}
		lic.LastCheck = time.Now()
		lic.CheckCount++
		mem.licenses[key] = lic
		return map[string]any{
			"valid":       true,
			"valid_until": lic.ValidUntil,
			"product":     lic.Product,
			"next_check":  time.Now().Add(time.Duration(cfg.Params.Int("check_frequency", 24)) * time.Hour),
		}, nil

	case "suspend", "unsuspend", "reissue":
		key := strings.TrimSpace(fmt.Sprint(payload["key"]))
		lic, ok := mem.licenses[key]
		if !ok {
			return nil, fmt.Errorf("lisans bulunamadı: %s", key)
		}
		switch action {
		case "suspend":
			lic.Status = "suspended"
		case "unsuspend":
			lic.Status = "active"
		case "reissue":
			lic.Domains, lic.IPs = nil, nil
		}
		mem.licenses[key] = lic
		return lic, nil

	default:
		return nil, fmt.Errorf("bilinmeyen işlem: %s", action)
	}
}

// Project is one tracked piece of work.
type Project struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	ClientID  uint      `json:"client_id"`
	AdminID   uint      `json:"admin_id"`
	Status    string    `json:"status"` // open|in_progress|blocked|completed|cancelled
	DueDate   time.Time `json:"due_date"`
	Tasks     []Task    `json:"tasks"`
	CreatedAt time.Time `json:"created_at"`
}

// Task is one item inside a project.
type Task struct {
	ID         string    `json:"id"`
	Title      string    `json:"title"`
	Done       bool      `json:"done"`
	AssignedTo uint      `json:"assigned_to"`
	Hours      float64   `json:"hours"`
	Billable   bool      `json:"billable"`
	DueDate    time.Time `json:"due_date"`
}

// ProjectManagement tracks client projects and billable time, the equivalent
// of the WHMCS Project Management addon.
type ProjectManagement struct{}

// Meta describes the module to the admin UI.
func (p *ProjectManagement) Meta() modules.Meta {
	return modules.Meta{
		Name: "project_management", DisplayName: "Proje Yönetimi", Kind: modules.KindAddon,
		Version: "1.0.0", Author: "Smart CP",
		Description:     "Müşteri projelerini, görevleri ve faturalanabilir çalışma sürelerini takip eder.",
		WHMCSEquivalent: []string{"project_management"},
		Fields: []modules.Field{
			{Name: "hourly_rate", Label: "Saatlik Ücret", Type: modules.FieldNumber, Default: "0"},
			{Name: "auto_invoice", Label: "Tamamlanınca Faturalandır", Type: modules.FieldCheckbox},
			{Name: "client_visible", Label: "Müşteriye Göster", Type: modules.FieldCheckbox, Default: "1"},
		},
	}
}

// Activate prepares the addon for use.
func (p *ProjectManagement) Activate(ctx context.Context, cfg modules.AddonConfig) error { return nil }

// Deactivate tears the addon down.
func (p *ProjectManagement) Deactivate(ctx context.Context, cfg modules.AddonConfig) error {
	return nil
}

// Pages lists the admin screens the addon contributes.
func (p *ProjectManagement) Pages() []modules.AddonPage {
	return []modules.AddonPage{
		{Slug: "projects", Title: "Projeler", Icon: "kanban", Permission: "clients.view"},
	}
}

// Handle serves an addon action.
func (p *ProjectManagement) Handle(ctx context.Context, cfg modules.AddonConfig, action string, payload map[string]any) (any, error) {
	switch action {
	case "list":
		out := make([]Project, 0, len(mem.projects))
		for _, pr := range mem.projects {
			out = append(out, pr)
		}
		sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
		return out, nil

	case "create":
		id := generateKey("PRJ")
		pr := Project{
			ID:        id,
			Title:     fmt.Sprint(payload["title"]),
			ClientID:  toUint(payload["client_id"]),
			AdminID:   toUint(payload["admin_id"]),
			Status:    "open",
			CreatedAt: time.Now(),
		}
		mem.projects[id] = pr
		return pr, nil

	case "add_task":
		id := fmt.Sprint(payload["project_id"])
		pr, ok := mem.projects[id]
		if !ok {
			return nil, fmt.Errorf("proje bulunamadı: %s", id)
		}
		pr.Tasks = append(pr.Tasks, Task{
			ID:       generateKey("TSK"),
			Title:    fmt.Sprint(payload["title"]),
			Billable: payload["billable"] == true,
		})
		mem.projects[id] = pr
		return pr, nil

	default:
		return nil, fmt.Errorf("bilinmeyen işlem: %s", action)
	}
}

// ReportGenerator produces scheduled financial and operational reports.
type ReportGenerator struct{}

// Meta describes the module to the admin UI.
func (r *ReportGenerator) Meta() modules.Meta {
	return modules.Meta{
		Name: "report_generator", DisplayName: "Rapor Üretici", Kind: modules.KindAddon,
		Version: "1.0.0", Author: "Smart CP",
		Description:     "Gelir, abonelik ve destek raporlarını zamanlanmış olarak üretir ve e-posta ile gönderir.",
		WHMCSEquivalent: []string{"report_generator"},
		Fields: []modules.Field{
			{Name: "recipients", Label: "Alıcılar", Type: modules.FieldText,
				Description: "Virgülle ayrılmış e-posta adresleri."},
			{Name: "frequency", Label: "Sıklık", Type: modules.FieldDropdown,
				Options: []string{"daily", "weekly", "monthly"}, Default: "weekly"},
			{Name: "include_financial", Label: "Finansal Raporları Ekle", Type: modules.FieldCheckbox, Default: "1"},
		},
	}
}

// Activate prepares the addon for use.
func (r *ReportGenerator) Activate(ctx context.Context, cfg modules.AddonConfig) error { return nil }

// Deactivate tears the addon down.
func (r *ReportGenerator) Deactivate(ctx context.Context, cfg modules.AddonConfig) error { return nil }

// Pages lists the admin screens the addon contributes.
func (r *ReportGenerator) Pages() []modules.AddonPage {
	return []modules.AddonPage{
		{Slug: "scheduled-reports", Title: "Zamanlanmış Raporlar", Icon: "file-chart", Permission: "reports.view"},
	}
}

// Handle serves an addon action.
func (r *ReportGenerator) Handle(ctx context.Context, cfg modules.AddonConfig, action string, payload map[string]any) (any, error) {
	if action != "run" {
		return nil, fmt.Errorf("bilinmeyen işlem: %s", action)
	}
	return map[string]any{
		"generated_at": time.Now(),
		"frequency":    cfg.Params.StrOr("frequency", "weekly"),
		"recipients":   strings.Split(cfg.Params.Str("recipients"), ","),
	}, nil
}

// RunCron produces the scheduled report on the automation schedule.
func (r *ReportGenerator) RunCron(ctx context.Context, cfg modules.AddonConfig) error {
	_, err := r.Handle(ctx, cfg, "run", nil)
	return err
}

func contains(list []string, v string) bool {
	for _, item := range list {
		if strings.EqualFold(item, v) {
			return true
		}
	}
	return false
}

func toUint(v any) uint {
	switch t := v.(type) {
	case float64:
		return uint(t)
	case int:
		return uint(t)
	case uint:
		return t
	}
	return 0
}
