// Package admin serves the staff administration API.
package admin

import (
	"net/http"

	"github.com/smartcp/smartcp/internal/config"
	"github.com/smartcp/smartcp/internal/handlers"
	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/services"
)

// Handler serves the admin area endpoints.
type Handler struct {
	svc *services.Container
	cfg *config.Config
}

// New builds the admin handler.
func New(svc *services.Container, cfg *config.Config) *Handler {
	return &Handler{svc: svc, cfg: cfg}
}

// Dashboard returns the admin home screen figures.
func (h *Handler) Dashboard(w http.ResponseWriter, r *http.Request) {
	data, err := h.svc.Reports.Dashboard(r.Context())
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, data)
}

// ActivityLog returns the audit trail.
func (h *Handler) ActivityLog(w http.ResponseWriter, r *http.Request) {
	page := httpx.ParsePage(r)
	q := h.svc.DB.WithContext(r.Context()).Model(&models.ActivityLog{})

	if page.Search != "" {
		term := httpx.LikeTerm(page.Search)
		q = q.Where("description LIKE ? OR actor LIKE ? OR action LIKE ?", term, term, term)
	}
	if entity := page.Filter("entity"); entity != "" {
		q = q.Where("entity = ?", entity)
	}
	if entityID := page.Filter("entity_id"); entityID != "" {
		q = q.Where("entity_id = ?", entityID)
	}
	if clientID := page.Filter("client_id"); clientID != "" {
		q = q.Where("client_id = ?", clientID)
	}
	if adminID := page.Filter("admin_id"); adminID != "" {
		q = q.Where("admin_id = ?", adminID)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	var out []models.ActivityLog
	if err := q.Order("date desc").Limit(page.Limit()).Offset(page.Offset()).
		Find(&out).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.List(w, out, httpx.NewMeta(page, total))
}

// LoginLog returns client and staff sign-in attempts (WHMCS Client Activity
// and Admin Log).
func (h *Handler) LoginLog(w http.ResponseWriter, r *http.Request) {
	page := httpx.ParsePage(r)
	q := h.svc.DB.WithContext(r.Context()).Model(&models.LoginAttempt{})

	if page.Search != "" {
		term := httpx.LikeTerm(page.Search)
		q = q.Where("identity LIKE ? OR ip_address LIKE ?", term, term)
	}
	if scope := page.Filter("scope"); scope != "" {
		q = q.Where("scope = ?", scope)
	}
	switch page.Filter("success") {
	case "true":
		q = q.Where("success = ?", true)
	case "false":
		q = q.Where("success = ?", false)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	var out []models.LoginAttempt
	if err := q.Order("date desc").Limit(page.Limit()).Offset(page.Offset()).
		Find(&out).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.List(w, out, httpx.NewMeta(page, total))
}

// ModuleLog returns the remote module call log, which is where provisioning
// and payment failures are diagnosed.
func (h *Handler) ModuleLog(w http.ResponseWriter, r *http.Request) {
	page := httpx.ParsePage(r)
	q := h.svc.DB.WithContext(r.Context()).Model(&models.ModuleLog{})

	if module := page.Filter("module"); module != "" {
		q = q.Where("module = ?", module)
	}
	if page.Filter("failed") == "true" {
		q = q.Where("success = ?", false)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	var out []models.ModuleLog
	if err := q.Order("date desc").Limit(page.Limit()).Offset(page.Offset()).
		Find(&out).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.List(w, out, httpx.NewMeta(page, total))
}

// EmailLog returns the outbound e-mail history.
func (h *Handler) EmailLog(w http.ResponseWriter, r *http.Request) {
	page := httpx.ParsePage(r)
	q := h.svc.DB.WithContext(r.Context()).Model(&models.EmailLog{})

	if page.Search != "" {
		term := httpx.LikeTerm(page.Search)
		q = q.Where("subject LIKE ? OR \"to\" LIKE ?", term, term)
	}
	if clientID := page.Filter("client_id"); clientID != "" {
		q = q.Where("client_id = ?", clientID)
	}
	if status := page.Filter("status"); status != "" {
		q = q.Where("status = ?", status)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	var out []models.EmailLog
	if err := q.Order("date desc").Limit(page.Limit()).Offset(page.Offset()).
		Find(&out).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.List(w, out, httpx.NewMeta(page, total))
}

// Notifications returns the signed-in admin's unread in-app messages.
func (h *Handler) Notifications(w http.ResponseWriter, r *http.Request) {
	actor := handlers.Actor(r)
	out, err := h.svc.Notify.Unread(r.Context(), actor.ID, 50)
	if err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.OK(w, out)
}

// MarkNotificationsRead clears the admin's notification badge.
func (h *Handler) MarkNotificationsRead(w http.ResponseWriter, r *http.Request) {
	actor := handlers.Actor(r)
	if err := h.svc.Notify.MarkRead(r.Context(), actor.ID, handlers.IDList(r, "ids")); err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.NoContent(w)
}

// Search runs a global lookup across the entities staff search most.
func (h *Handler) Search(w http.ResponseWriter, r *http.Request) {
	query := httpx.QueryStr(r, "q")
	if len(query) < 2 {
		httpx.OK(w, map[string]any{})
		return
	}
	term := httpx.LikeTerm(query)
	db := h.svc.DB.WithContext(r.Context())

	// Global search reaches across every record type, so each section is gated
	// by the same permission the corresponding list screen requires. A support
	// operator must not be able to read invoice numbers through the search box.
	actor := handlers.Actor(r)
	out := map[string]any{}

	if actor.Can("clients.view") {
		var clients []models.Client
		db.Where("email LIKE ? OR first_name LIKE ? OR last_name LIKE ? OR company_name LIKE ? OR client_number LIKE ?",
			term, term, term, term, term).Limit(8).Find(&clients)
		out["clients"] = clients
	}
	if actor.Can("services.view") {
		var services []models.Service
		db.Preload("Product").Where("domain LIKE ? OR username LIKE ?", term, term).
			Limit(8).Find(&services)
		out["services"] = services
	}
	if actor.Can("domains.view") {
		var domains []models.Domain
		db.Where("domain LIKE ?", term).Limit(8).Find(&domains)
		out["domains"] = domains
	}
	if actor.Can("invoices.view") {
		var invoices []models.Invoice
		db.Where("number LIKE ?", term).Limit(8).Find(&invoices)
		out["invoices"] = invoices
	}
	if actor.Can("tickets.view") {
		var tickets []models.Ticket
		db.Where("number LIKE ? OR subject LIKE ?", term, term).Limit(8).Find(&tickets)
		out["tickets"] = tickets
	}

	httpx.OK(w, out)
}
