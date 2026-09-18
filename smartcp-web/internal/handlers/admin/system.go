package admin

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/smartcp/smartcp/internal/auth"
	"github.com/smartcp/smartcp/internal/database"
	"github.com/smartcp/smartcp/internal/handlers"
	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/modules"
	"github.com/smartcp/smartcp/internal/services"
)

// Settings returns the grouped system configuration.
func (h *Handler) Settings(w http.ResponseWriter, r *http.Request) {
	httpx.OK(w, h.svc.Settings.All(r.Context()))
}

// SaveSettings writes a batch of configuration values.
func (h *Handler) SaveSettings(w http.ResponseWriter, r *http.Request) {
	var req map[string]string
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	// A masked value means the operator did not retype the secret.
	clean := make(map[string]string, len(req))
	for key, value := range req {
		if strings.HasPrefix(value, "••") {
			continue
		}
		clean[key] = value
	}
	if err := h.svc.Settings.SetMany(r.Context(), clean); err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	h.svc.Activity.Recordf(r.Context(), "settings.save", "settings", 0,
		"%d ayar güncellendi", len(clean))
	httpx.OK(w, h.svc.Settings.All(r.Context()))
}

// Modules lists every compiled module of a kind with its configuration state.
func (h *Handler) Modules(w http.ResponseWriter, r *http.Request) {
	kind := modules.Kind(httpx.QueryStr(r, "kind"))
	if kind == "" {
		out := map[string]any{}
		for _, k := range []modules.Kind{modules.KindServer, modules.KindRegistrar,
			modules.KindGateway, modules.KindNotification, modules.KindFraud, modules.KindAddon} {
			list, err := h.svc.ModuleAdmin.Catalogue(r.Context(), k)
			if err != nil {
				httpx.Error(w, r, err)
				return
			}
			out[string(k)] = list
		}
		httpx.OK(w, out)
		return
	}

	list, err := h.svc.ModuleAdmin.Catalogue(r.Context(), kind)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, list)
}

// SaveModule writes a module's configuration.
func (h *Handler) SaveModule(w http.ResponseWriter, r *http.Request) {
	var req services.SaveInput
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.ModuleAdmin.Save(r.Context(), req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Message(w, "Modül yapılandırması kaydedildi")
}

// TestModule verifies a configured module's credentials.
func (h *Handler) TestModule(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind   string `json:"kind" validate:"required"`
		Module string `json:"module" validate:"required"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	message, err := h.svc.ModuleAdmin.Test(r.Context(), req.Kind, req.Module)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Message(w, message)
}

// ToggleModule enables or disables a configured module.
func (h *Handler) ToggleModule(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind   string `json:"kind" validate:"required"`
		Module string `json:"module" validate:"required"`
		Active bool   `json:"active"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.ModuleAdmin.Toggle(r.Context(), req.Kind, req.Module, req.Active); err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.Message(w, "Modül durumu güncellendi")
}

// WHMCSMapping reports which Smart CP module replaces each WHMCS module.
func (h *Handler) WHMCSMapping(w http.ResponseWriter, r *http.Request) {
	httpx.OK(w, h.svc.ModuleAdmin.WHMCSMapping())
}

// Staff lists the admin accounts.
func (h *Handler) Staff(w http.ResponseWriter, r *http.Request) {
	listRecords[models.Admin](h, w, r, crudOptions{
		Entity: "admin", Searchable: []string{"username", "email", "first_name", "last_name"},
		Sortable: []string{"id", "username", "last_login_at"}, Preload: []string{"Role"},
	})
}

// SaveStaff creates or updates an admin account.
func (h *Handler) SaveStaff(w http.ResponseWriter, r *http.Request) {
	var req struct {
		models.Admin
		Password string `json:"password"`
		// ResetTwoFactor clears a colleague's authenticator so they can enrol
		// again after losing their phone.
		ResetTwoFactor bool `json:"reset_two_factor"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	admin := req.Admin
	if admin.Username == "" || admin.Email == "" {
		httpx.Error(w, r, httpx.BadRequest("Kullanıcı adı ve e-posta zorunludur"))
		return
	}

	if admin.ID > 0 {
		var existing models.Admin
		if err := h.svc.DB.WithContext(r.Context()).First(&existing, admin.ID).Error; err == nil {
			admin.PasswordHash = existing.PasswordHash
			admin.TwoFactorSecret = existing.TwoFactorSecret
			admin.TwoFactor = existing.TwoFactor
			if req.ResetTwoFactor {
				admin.TwoFactor, admin.TwoFactorSecret = false, ""
				admin.RecoveryCodes = models.StringList{}
				h.svc.Activity.Recordf(r.Context(), "staff.two_factor_reset", "admin", admin.ID,
					"%s için iki aşamalı doğrulama sıfırlandı", admin.Email)
			}
		}
	} else if req.Password == "" {
		httpx.Error(w, r, httpx.BadRequest("Yeni yönetici için şifre zorunludur"))
		return
	}

	if req.Password != "" {
		hash, err := auth.HashPassword(req.Password, h.cfg.Auth.BcryptCost)
		if err != nil {
			httpx.Error(w, r, httpx.Unprocessable("Şifre politikaya uymuyor",
				map[string]string{"password": err.Error()}))
			return
		}
		admin.PasswordHash = hash
	}

	if err := h.svc.DB.WithContext(r.Context()).Save(&admin).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	h.svc.Activity.Recordf(r.Context(), "admin.save", "admin", admin.ID,
		"Yönetici kaydedildi: %s", admin.Username)
	httpx.OK(w, admin)
}

// DeleteStaff removes an admin account, refusing to delete the last one.
func (h *Handler) DeleteStaff(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if id == handlers.Actor(r).ID {
		httpx.Error(w, r, httpx.BadRequest("Kendi hesabınızı silemezsiniz"))
		return
	}
	var remaining int64
	h.svc.DB.WithContext(r.Context()).Model(&models.Admin{}).
		Where("active = ? AND id <> ?", true, id).Count(&remaining)
	if remaining == 0 {
		httpx.Error(w, r, httpx.BadRequest("Son aktif yönetici hesabı silinemez"))
		return
	}
	if err := h.svc.DB.WithContext(r.Context()).Delete(&models.Admin{}, id).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.NoContent(w)
}

// Roles lists the permission sets.
func (h *Handler) Roles(w http.ResponseWriter, r *http.Request) {
	var roles []models.AdminRole
	if err := h.svc.DB.WithContext(r.Context()).Order("name asc").Find(&roles).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.OK(w, map[string]any{
		"roles":       roles,
		"permissions": auth.Permissions(),
	})
}

// SaveRole creates or updates a permission set.
func (h *Handler) SaveRole(w http.ResponseWriter, r *http.Request) {
	var role models.AdminRole
	if err := httpx.Decode(r, &role); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if role.Name == "" {
		httpx.Error(w, r, httpx.BadRequest("Rol adı zorunludur"))
		return
	}
	role.Permissions = auth.FilterValid(role.Permissions)

	if err := h.svc.DB.WithContext(r.Context()).Save(&role).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	h.svc.Activity.Recordf(r.Context(), "role.save", "role", role.ID,
		"Rol kaydedildi: %s", role.Name)
	httpx.OK(w, role)
}

// DeleteRole removes a permission set that no admin uses.
func (h *Handler) DeleteRole(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var inUse int64
	h.svc.DB.WithContext(r.Context()).Model(&models.Admin{}).
		Where("role_id = ?", id).Count(&inUse)
	if inUse > 0 {
		httpx.Error(w, r, httpx.Conflict("Bu role atanmış yöneticiler var"))
		return
	}
	if err := h.svc.DB.WithContext(r.Context()).Delete(&models.AdminRole{}, id).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.NoContent(w)
}

// EmailTemplates lists the outbound message templates.
func (h *Handler) EmailTemplates(w http.ResponseWriter, r *http.Request) {
	listRecords[models.EmailTemplate](h, w, r, crudOptions{
		Entity: "email_template", Searchable: []string{"name", "subject"},
		Sortable: []string{"type", "name", "id"},
	})
}

// SaveEmailTemplate creates or updates a message template.
func (h *Handler) SaveEmailTemplate(w http.ResponseWriter, r *http.Request) {
	var tpl models.EmailTemplate
	if err := httpx.Decode(r, &tpl); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if tpl.Slug == "" {
		tpl.Slug = slugify(tpl.Name)
	}
	if err := h.svc.DB.WithContext(r.Context()).Save(&tpl).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.OK(w, tpl)
}

// DeleteEmailTemplate removes a custom message template.
func (h *Handler) DeleteEmailTemplate(w http.ResponseWriter, r *http.Request) {
	deleteRecord[models.EmailTemplate](h, w, r, crudOptions{Entity: "email_template"})
}

// PreviewEmailTemplate renders a template with sample data.
func (h *Handler) PreviewEmailTemplate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Subject string         `json:"subject" validate:"required"`
		Body    string         `json:"body" validate:"required"`
		Vars    map[string]any `json:"vars"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	vars := req.Vars
	if vars == nil {
		vars = map[string]any{
			"client_name": "Ayşe Yılmaz", "company_name": "Smart CP Hosting",
			"invoice_number": "SCP-1042", "invoice_total": "₺1.250,00",
			"service_domain": "ornek.com.tr", "ticket_number": "TKT-100231",
		}
	}

	subject, err := h.svc.Mail.Render(req.Subject, vars)
	if err != nil {
		httpx.Error(w, r, httpx.BadRequest(err.Error()))
		return
	}
	body, err := h.svc.Mail.Render(req.Body, vars)
	if err != nil {
		httpx.Error(w, r, httpx.BadRequest(err.Error()))
		return
	}
	httpx.OK(w, map[string]string{"subject": subject, "body": body})
}

// TestSMTP sends a probe message to verify mail settings.
func (h *Handler) TestSMTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		To string `json:"to" validate:"required,email"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.Mail.TestConnection(r.Context(), req.To); err != nil {
		httpx.Error(w, r, httpx.BadRequest("E-posta gönderilemedi: "+err.Error()))
		return
	}
	httpx.Message(w, "Test e-postası gönderildi")
}

// NotificationRules lists the event routing rules.
func (h *Handler) NotificationRules(w http.ResponseWriter, r *http.Request) {
	var rules []models.NotificationRule
	if err := h.svc.DB.WithContext(r.Context()).Order("name asc").Find(&rules).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.OK(w, map[string]any{"rules": rules, "events": services.EventCatalog()})
}

// SaveNotificationRule creates or updates an event routing rule.
func (h *Handler) SaveNotificationRule(w http.ResponseWriter, r *http.Request) {
	var rule models.NotificationRule
	if err := httpx.Decode(r, &rule); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if rule.Settings != nil {
		encrypted, err := h.svc.Cipher.EncryptMap(rule.Settings, sensitiveKey)
		if err != nil {
			httpx.Error(w, r, httpx.FromDB(err))
			return
		}
		rule.Settings = models.JSONMap(encrypted)
	}
	db := h.svc.DB.WithContext(r.Context())
	var err error
	if rule.ID == 0 {
		// A rule saved as inactive must stay inactive; the column defaults to
		// true and a plain create would drop the false.
		err = database.CreateWithFlags(db, &rule)
	} else {
		err = db.Save(&rule).Error
	}
	if err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.OK(w, rule)
}

// DeleteNotificationRule removes an event routing rule.
func (h *Handler) DeleteNotificationRule(w http.ResponseWriter, r *http.Request) {
	deleteRecord[models.NotificationRule](h, w, r, crudOptions{Entity: "notification_rule"})
}

// CustomFields lists the admin defined extra fields.
func (h *Handler) CustomFields(w http.ResponseWriter, r *http.Request) {
	listRecords[models.CustomField](h, w, r, crudOptions{
		Entity: "custom_field", Searchable: []string{"field_name"},
		Sortable: []string{"sort_order", "id"},
	})
}

// SaveCustomField creates or updates an extra field.
func (h *Handler) SaveCustomField(w http.ResponseWriter, r *http.Request) {
	saveRecord[models.CustomField](h, w, r, crudOptions{Entity: "custom_field"})
}

// DeleteCustomField removes an extra field.
func (h *Handler) DeleteCustomField(w http.ResponseWriter, r *http.Request) {
	deleteRecord[models.CustomField](h, w, r, crudOptions{Entity: "custom_field"})
}

// APICredentials lists the machine tokens.
func (h *Handler) APICredentials(w http.ResponseWriter, r *http.Request) {
	listRecords[models.APICredential](h, w, r, crudOptions{
		Entity: "api_credential", Searchable: []string{"name", "identifier"},
		Sortable: []string{"id", "last_used_at"},
	})
}

// CreateAPICredential issues a machine token. The secret is shown once.
func (h *Handler) CreateAPICredential(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string     `json:"name" validate:"required,max=120"`
		Permissions []string   `json:"permissions"`
		AllowedIPs  []string   `json:"allowed_ips"`
		ExpiresAt   *time.Time `json:"expires_at"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}

	secret := auth.RandomToken(48)
	credential := models.APICredential{
		AdminID:     handlers.Actor(r).ID,
		Name:        req.Name,
		Identifier:  auth.RandomToken(24),
		SecretHash:  auth.HashToken(secret),
		Permissions: auth.FilterValid(req.Permissions),
		AllowedIPs:  req.AllowedIPs,
		ExpiresAt:   req.ExpiresAt,
	}
	if err := h.svc.DB.WithContext(r.Context()).Create(&credential).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	h.svc.Activity.Recordf(r.Context(), "api_credential.create", "api_credential", credential.ID,
		"API kimlik bilgisi oluşturuldu: %s", credential.Name)

	httpx.Created(w, map[string]any{
		"credential": credential,
		"secret":     secret,
		"warning":    "Bu gizli anahtar bir daha gösterilmeyecek. Güvenli bir yere kaydedin.",
	})
}

// RevokeAPICredential disables a machine token.
func (h *Handler) RevokeAPICredential(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.DB.WithContext(r.Context()).Model(&models.APICredential{}).
		Where("id = ?", id).Update("revoked", true).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.Message(w, "API kimlik bilgisi iptal edildi")
}

// Reports serves the financial and operational report set.
func (h *Handler) Reports(w http.ResponseWriter, r *http.Request) {
	report := httpx.QueryStr(r, "report")
	ctx := r.Context()

	from := h.svc.Today().AddDate(0, -1, 0)
	to := h.svc.Today().AddDate(0, 0, 1)
	if v := httpx.QueryStr(r, "from"); v != "" {
		if parsed, err := time.Parse("2006-01-02", v); err == nil {
			from = parsed
		}
	}
	if v := httpx.QueryStr(r, "to"); v != "" {
		if parsed, err := time.Parse("2006-01-02", v); err == nil {
			to = parsed.AddDate(0, 0, 1)
		}
	}

	switch report {
	case "income_by_product":
		data, err := h.svc.Reports.IncomeByProduct(ctx)
		respond(w, r, data, err)
	case "income_by_gateway":
		data, err := h.svc.Reports.IncomeByGateway(ctx, from, to)
		respond(w, r, data, err)
	case "revenue_series":
		data, err := h.svc.Reports.RevenueSeries(ctx, from, to)
		respond(w, r, data, err)
	case "client_growth":
		data, err := h.svc.Reports.ClientGrowth(ctx, 12)
		respond(w, r, data, err)
	case "churn":
		data, err := h.svc.Reports.Churn(ctx, from, to)
		respond(w, r, data, err)
	default:
		httpx.OK(w, map[string]any{
			"available": []string{
				"income_by_product", "income_by_gateway", "revenue_series",
				"client_growth", "churn",
			},
		})
	}
}

func respond(w http.ResponseWriter, r *http.Request, data any, err error) {
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, data)
}

// AddonPages lists the admin screens the active addon modules contribute, so
// the panel can build its navigation from what is actually enabled.
func (h *Handler) AddonPages(w http.ResponseWriter, r *http.Request) {
	actor := auth.FromRequest(r)
	pages := h.svc.AddonModules.Pages(r.Context())

	// A staff member is only shown the screens they could open.
	visible := make([]services.AddonPageView, 0, len(pages))
	for _, page := range pages {
		if page.Permission == "" || actor.Can(page.Permission) {
			visible = append(visible, page)
		}
	}
	httpx.OK(w, visible)
}

// AddonAction runs one action of an addon module. The addon's own page
// permission is applied here: an addon that contributes a screen gated behind
// "reports.view" must not be reachable by someone without it.
func (h *Handler) AddonAction(w http.ResponseWriter, r *http.Request) {
	module := chi.URLParam(r, "module")
	action := chi.URLParam(r, "action")

	// Pages only exist for addons that are registered and active; a missing or
	// disabled one is reported as such by Invoke rather than as a permission
	// problem, which would send an operator looking in the wrong place.
	pages := h.svc.AddonModules.Pages(r.Context())
	actor := auth.FromRequest(r)
	var found, allowed bool
	for _, page := range pages {
		if page.Module != module {
			continue
		}
		found = true
		if page.Permission == "" || actor.Can(page.Permission) {
			allowed = true
			break
		}
	}
	if found && !allowed {
		httpx.Error(w, r, httpx.Forbidden("Bu eklenti için yetkiniz yok"))
		return
	}

	payload := map[string]any{}
	if r.ContentLength > 0 {
		if err := httpx.Decode(r, &payload); err != nil {
			httpx.Error(w, r, err)
			return
		}
	}

	result, err := h.svc.AddonModules.Invoke(r.Context(), module, action, payload)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	h.svc.Activity.Recordf(r.Context(), "addon.action", "addon", 0,
		"%s eklentisinde %s işlemi çalıştırıldı", module, action)
	httpx.OK(w, result)
}
