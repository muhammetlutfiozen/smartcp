package addon

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/smartcp/smartcp/internal/modules"
)

// projectCollection names the addon's record collection.
const projectCollection = "projects"

// projectStatuses are the states a project moves through.
var projectStatuses = []string{"open", "in_progress", "blocked", "completed", "cancelled"}

// Project is one tracked piece of work.
type Project struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	ClientID    uint       `json:"client_id"`
	AdminID     uint       `json:"admin_id"`
	Status      string     `json:"status"`
	DueDate     *time.Time `json:"due_date,omitempty"`
	Notes       string     `json:"notes"`
	HourlyRate  float64    `json:"hourly_rate"`
	Tasks       []Task     `json:"tasks"`
	InvoiceID   uint       `json:"invoice_id,omitempty"`
	InvoiceNo   string     `json:"invoice_number,omitempty"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

// Task is one item inside a project.
type Task struct {
	ID         string     `json:"id"`
	Title      string     `json:"title"`
	Done       bool       `json:"done"`
	AssignedTo uint       `json:"assigned_to"`
	Hours      float64    `json:"hours"`
	Billable   bool       `json:"billable"`
	DueDate    *time.Time `json:"due_date,omitempty"`
	Notes      string     `json:"notes"`
	CreatedAt  time.Time  `json:"created_at"`
}

// Totals are the roll-up figures shown on a project card.
type Totals struct {
	Tasks         int     `json:"tasks"`
	DoneTasks     int     `json:"done_tasks"`
	Hours         float64 `json:"hours"`
	BillableHours float64 `json:"billable_hours"`
	BillableValue float64 `json:"billable_value"`
}

// ProjectView is a project with its computed totals, which is what the admin
// screen renders.
type ProjectView struct {
	Project
	Totals Totals `json:"totals"`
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
			{Name: "hourly_rate", Label: "Saatlik Ücret", Type: modules.FieldNumber, Default: "0",
				Description: "Projede ayrı bir ücret girilmezse bu kullanılır."},
			{Name: "auto_invoice", Label: "Tamamlanınca Faturalandır", Type: modules.FieldCheckbox,
				Description: "Proje tamamlandığında faturalanabilir saatler için fatura oluşturur."},
			{Name: "client_visible", Label: "Müşteriye Göster", Type: modules.FieldCheckbox, Default: "1"},
		},
	}
}

// Activate prepares the addon for use.
func (p *ProjectManagement) Activate(ctx context.Context, cfg modules.AddonConfig) error { return nil }

// Deactivate keeps recorded projects and time.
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
func (p *ProjectManagement) Handle(
	ctx context.Context, cfg modules.AddonConfig, action string, payload map[string]any,
) (any, error) {
	switch action {
	case "list":
		return p.list(ctx, cfg, payload)
	case "get":
		project, err := p.mustFind(ctx, cfg, str(payload, "id"))
		if err != nil {
			return nil, err
		}
		return p.view(cfg, project), nil
	case "create":
		return p.create(ctx, cfg, payload)
	case "update":
		return p.update(ctx, cfg, payload)
	case "delete":
		return p.delete(ctx, cfg, str(payload, "id"))
	case "add_task", "update_task", "toggle_task", "delete_task":
		return p.task(ctx, cfg, action, payload)
	case "invoice":
		return p.invoice(ctx, cfg, str(payload, "id"))
	default:
		return nil, fmt.Errorf("bilinmeyen işlem: %s", action)
	}
}

func (p *ProjectManagement) list(
	ctx context.Context, cfg modules.AddonConfig, payload map[string]any,
) (any, error) {
	projects, err := loadAll[Project](ctx, cfg, projectCollection)
	if err != nil {
		return nil, err
	}

	status := str(payload, "status")
	clientID := toUint(payload["client_id"])
	search := strings.ToLower(str(payload, "search"))

	out := make([]ProjectView, 0, len(projects))
	for _, project := range projects {
		if status != "" && project.Status != status {
			continue
		}
		if clientID > 0 && project.ClientID != clientID {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(project.Title), search) {
			continue
		}
		out = append(out, p.view(cfg, project))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (p *ProjectManagement) create(
	ctx context.Context, cfg modules.AddonConfig, payload map[string]any,
) (any, error) {
	title := str(payload, "title")
	if title == "" {
		return nil, fmt.Errorf("proje başlığı zorunludur")
	}

	project := Project{
		ID:         generateKey("PRJ"),
		Title:      title,
		ClientID:   toUint(payload["client_id"]),
		AdminID:    toUint(payload["admin_id"]),
		Status:     "open",
		Notes:      str(payload, "notes"),
		HourlyRate: num(payload, "hourly_rate"),
		Tasks:      []Task{},
		CreatedAt:  now(cfg),
	}
	if due, ok := date(payload, "due_date"); ok {
		project.DueDate = &due
	}

	if err := save(ctx, cfg, projectCollection, project.ID, project); err != nil {
		return nil, err
	}
	return p.view(cfg, project), nil
}

func (p *ProjectManagement) update(
	ctx context.Context, cfg modules.AddonConfig, payload map[string]any,
) (any, error) {
	project, err := p.mustFind(ctx, cfg, str(payload, "id"))
	if err != nil {
		return nil, err
	}

	if title := str(payload, "title"); title != "" {
		project.Title = title
	}
	if _, has := payload["notes"]; has {
		project.Notes = str(payload, "notes")
	}
	if _, has := payload["hourly_rate"]; has {
		project.HourlyRate = num(payload, "hourly_rate")
	}
	if _, has := payload["client_id"]; has {
		project.ClientID = toUint(payload["client_id"])
	}
	if _, has := payload["admin_id"]; has {
		project.AdminID = toUint(payload["admin_id"])
	}
	if due, ok := date(payload, "due_date"); ok {
		project.DueDate = &due
	}

	if status := str(payload, "status"); status != "" {
		if !contains(projectStatuses, status) {
			return nil, fmt.Errorf("geçersiz durum: %s", status)
		}
		wasCompleted := project.Status == "completed"
		project.Status = status
		if status == "completed" && !wasCompleted {
			at := now(cfg)
			project.CompletedAt = &at
			if err := save(ctx, cfg, projectCollection, project.ID, project); err != nil {
				return nil, err
			}
			// Completing a project is the trigger for billing it, when the
			// operator asked for that.
			if cfg.Params.Bool("auto_invoice") && project.InvoiceID == 0 {
				if _, err := p.invoice(ctx, cfg, project.ID); err != nil {
					return nil, err
				}
				return p.get(ctx, cfg, project.ID)
			}
		}
	}

	if err := save(ctx, cfg, projectCollection, project.ID, project); err != nil {
		return nil, err
	}
	return p.view(cfg, project), nil
}

func (p *ProjectManagement) delete(ctx context.Context, cfg modules.AddonConfig, id string) (any, error) {
	if _, err := p.mustFind(ctx, cfg, id); err != nil {
		return nil, err
	}
	if cfg.Store == nil {
		return nil, errNoStore
	}
	if err := cfg.Store.Delete(ctx, projectCollection, id); err != nil {
		return nil, err
	}
	return map[string]any{"deleted": id}, nil
}

func (p *ProjectManagement) task(
	ctx context.Context, cfg modules.AddonConfig, action string, payload map[string]any,
) (any, error) {
	project, err := p.mustFind(ctx, cfg, str(payload, "project_id"))
	if err != nil {
		return nil, err
	}

	switch action {
	case "add_task":
		title := str(payload, "title")
		if title == "" {
			return nil, fmt.Errorf("görev başlığı zorunludur")
		}
		task := Task{
			ID:         generateKey("TSK"),
			Title:      title,
			AssignedTo: toUint(payload["assigned_to"]),
			Hours:      num(payload, "hours"),
			Billable:   boolean(payload, "billable"),
			Notes:      str(payload, "notes"),
			CreatedAt:  now(cfg),
		}
		if due, ok := date(payload, "due_date"); ok {
			task.DueDate = &due
		}
		project.Tasks = append(project.Tasks, task)

	default:
		taskID := str(payload, "task_id")
		index := -1
		for i, task := range project.Tasks {
			if task.ID == taskID {
				index = i
				break
			}
		}
		if index < 0 {
			return nil, fmt.Errorf("görev bulunamadı: %s", taskID)
		}

		switch action {
		case "toggle_task":
			project.Tasks[index].Done = !project.Tasks[index].Done
		case "delete_task":
			project.Tasks = append(project.Tasks[:index], project.Tasks[index+1:]...)
		case "update_task":
			task := &project.Tasks[index]
			if title := str(payload, "title"); title != "" {
				task.Title = title
			}
			if _, has := payload["hours"]; has {
				task.Hours = num(payload, "hours")
			}
			if _, has := payload["billable"]; has {
				task.Billable = boolean(payload, "billable")
			}
			if _, has := payload["done"]; has {
				task.Done = boolean(payload, "done")
			}
			if _, has := payload["assigned_to"]; has {
				task.AssignedTo = toUint(payload["assigned_to"])
			}
			if _, has := payload["notes"]; has {
				task.Notes = str(payload, "notes")
			}
			if due, ok := date(payload, "due_date"); ok {
				task.DueDate = &due
			}
		}
	}

	if err := save(ctx, cfg, projectCollection, project.ID, project); err != nil {
		return nil, err
	}
	return p.view(cfg, project), nil
}

// invoice bills the project's billable hours through the host.
func (p *ProjectManagement) invoice(
	ctx context.Context, cfg modules.AddonConfig, id string,
) (any, error) {
	project, err := p.mustFind(ctx, cfg, id)
	if err != nil {
		return nil, err
	}
	if cfg.Host == nil {
		return nil, fmt.Errorf("fatura oluşturma bu bağlamda kullanılamıyor")
	}
	if project.InvoiceID != 0 {
		return nil, fmt.Errorf("bu proje zaten faturalandı: %s", project.InvoiceNo)
	}
	if project.ClientID == 0 {
		return nil, fmt.Errorf("faturalandırmak için projeye müşteri atayın")
	}

	rate := p.rate(cfg, project)
	if rate <= 0 {
		return nil, fmt.Errorf("saatlik ücret tanımlı değil")
	}

	lines := make([]modules.InvoiceLine, 0, len(project.Tasks))
	for _, task := range project.Tasks {
		if !task.Billable || task.Hours <= 0 {
			continue
		}
		lines = append(lines, modules.InvoiceLine{
			Description: fmt.Sprintf("%s — %s (%.2f saat)", project.Title, task.Title, task.Hours),
			Quantity:    1,
			Amount:      decimal.NewFromFloat(task.Hours * rate).Round(2),
		})
	}
	if len(lines) == 0 {
		return nil, fmt.Errorf("faturalanabilir saat bulunamadı")
	}

	invoiceID, number, err := cfg.Host.Invoice(ctx, project.ClientID, lines,
		"Proje: "+project.Title)
	if err != nil {
		return nil, err
	}

	project.InvoiceID, project.InvoiceNo = invoiceID, number
	if err := save(ctx, cfg, projectCollection, project.ID, project); err != nil {
		return nil, err
	}
	return p.view(cfg, project), nil
}

func (p *ProjectManagement) get(ctx context.Context, cfg modules.AddonConfig, id string) (any, error) {
	project, err := p.mustFind(ctx, cfg, id)
	if err != nil {
		return nil, err
	}
	return p.view(cfg, project), nil
}

func (p *ProjectManagement) mustFind(
	ctx context.Context, cfg modules.AddonConfig, id string,
) (Project, error) {
	if id == "" {
		return Project{}, fmt.Errorf("proje kimliği zorunludur")
	}
	var project Project
	ok, err := load(ctx, cfg, projectCollection, id, &project)
	if err != nil {
		return Project{}, err
	}
	if !ok {
		return Project{}, fmt.Errorf("proje bulunamadı: %s", id)
	}
	return project, nil
}

// rate resolves the project's hourly rate, falling back to the module default.
func (p *ProjectManagement) rate(cfg modules.AddonConfig, project Project) float64 {
	if project.HourlyRate > 0 {
		return project.HourlyRate
	}
	var fallback float64
	fmt.Sscanf(cfg.Params.StrOr("hourly_rate", "0"), "%g", &fallback)
	return fallback
}

func (p *ProjectManagement) view(cfg modules.AddonConfig, project Project) ProjectView {
	totals := Totals{Tasks: len(project.Tasks)}
	for _, task := range project.Tasks {
		if task.Done {
			totals.DoneTasks++
		}
		totals.Hours += task.Hours
		if task.Billable {
			totals.BillableHours += task.Hours
		}
	}
	totals.BillableValue = totals.BillableHours * p.rate(cfg, project)
	if project.Tasks == nil {
		project.Tasks = []Task{}
	}
	return ProjectView{Project: project, Totals: totals}
}
