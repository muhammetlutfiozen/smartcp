package admin

import (
	"net/http"
	"strconv"

	"github.com/smartcp/smartcp/internal/auth"
	"github.com/smartcp/smartcp/internal/handlers"
	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/services"
)

// Clients lists customer accounts.
func (h *Handler) Clients(w http.ResponseWriter, r *http.Request) {
	page := httpx.ParsePage(r)
	clients, total, err := h.svc.Clients.List(r.Context(), page)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.List(w, clients, httpx.NewMeta(page, total))
}

// Client returns one account with everything staff need on the profile screen.
func (h *Handler) Client(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	client, err := h.svc.Clients.Get(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	summary, err := h.svc.Clients.Summary(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}

	db := h.svc.DB.WithContext(r.Context())
	var svcList []models.Service
	db.Preload("Product").Where("client_id = ?", id).Order("id desc").Limit(50).Find(&svcList)

	var domains []models.Domain
	db.Where("client_id = ?", id).Order("id desc").Limit(50).Find(&domains)

	var invoices []models.Invoice
	db.Where("client_id = ?", id).Order("invoice_date desc").Limit(20).Find(&invoices)

	var tickets []models.Ticket
	db.Preload("Department").Where("client_id = ?", id).Order("last_reply desc").Limit(20).Find(&tickets)

	var notes []models.ClientNote
	db.Where("client_id = ?", id).Order("sticky desc, created_at desc").Find(&notes)

	var contacts []models.Contact
	db.Where("client_id = ?", id).Find(&contacts)

	httpx.OK(w, map[string]any{
		"client": client, "summary": summary, "services": svcList,
		"domains": domains, "invoices": invoices, "tickets": tickets,
		"notes": notes, "contacts": contacts,
	})
}

// CreateClient opens an account on a customer's behalf.
func (h *Handler) CreateClient(w http.ResponseWriter, r *http.Request) {
	var req services.RegisterInput
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	req.IPAddress = httpx.ClientIP(r, h.cfg.HTTP.TrustedProxies)

	client, err := h.svc.Clients.Register(r.Context(), req)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Created(w, client)
}

// UpdateClient edits an account.
func (h *Handler) UpdateClient(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var updates map[string]any
	if err := httpx.Decode(r, &updates); err != nil {
		httpx.Error(w, r, err)
		return
	}
	client, err := h.svc.Clients.Update(r.Context(), id, updates)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, client)
}

// DeleteClient soft deletes an account.
func (h *Handler) DeleteClient(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}

	// An account with live services must be closed rather than deleted, so
	// running provisioning is never orphaned.
	var active int64
	h.svc.DB.WithContext(r.Context()).Model(&models.Service{}).
		Where("client_id = ? AND status IN ?", id,
			[]models.ServiceStatus{models.SvcActive, models.SvcSuspended}).Count(&active)
	if active > 0 && httpx.QueryStr(r, "force") != "true" {
		httpx.Error(w, r, httpx.Conflict(
			"Bu müşterinin aktif hizmetleri var. Önce hizmetleri sonlandırın veya force=true kullanın."))
		return
	}

	if err := h.svc.DB.WithContext(r.Context()).Delete(&models.Client{}, id).Error; err != nil {
		httpx.Error(w, r, httpx.Internal(err))
		return
	}
	h.svc.Activity.Recordf(r.Context(), "client.delete", "client", id, "Müşteri silindi")
	httpx.NoContent(w)
}

// AddCredit moves a client's account balance.
func (h *Handler) AddCredit(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		Amount      models.Money `json:"amount" validate:"required"`
		Description string       `json:"description" validate:"required,max=255"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	balance, err := h.svc.Clients.AddCredit(r.Context(), id, req.Amount, req.Description)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, map[string]any{"balance": balance})
}

// AddNote attaches a staff-only note to an account.
func (h *Handler) AddNote(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		Note   string `json:"note" validate:"required,max=5000"`
		Sticky bool   `json:"sticky"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}

	note := models.ClientNote{
		ClientID: id, AdminID: handlers.Actor(r).ID,
		Note: req.Note, Sticky: req.Sticky,
	}
	if err := h.svc.DB.WithContext(r.Context()).Create(&note).Error; err != nil {
		httpx.Error(w, r, httpx.Internal(err))
		return
	}
	httpx.Created(w, note)
}

// DeleteNote removes a staff note.
func (h *Handler) DeleteNote(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "noteID")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.DB.WithContext(r.Context()).Delete(&models.ClientNote{}, id).Error; err != nil {
		httpx.Error(w, r, httpx.Internal(err))
		return
	}
	httpx.NoContent(w)
}

// LoginAs issues a client area session for a customer, so staff can reproduce
// what the customer sees. The impersonation is always audited.
func (h *Handler) LoginAs(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	client, err := h.svc.Clients.Get(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if client.UserID == 0 {
		httpx.Error(w, r, httpx.BadRequest("Bu müşterinin giriş hesabı yok"))
		return
	}

	var user models.User
	if err := h.svc.DB.WithContext(r.Context()).First(&user, client.UserID).Error; err != nil {
		httpx.Error(w, r, httpx.NotFound("Kullanıcı bulunamadı"))
		return
	}

	actor := handlers.Actor(r)
	token, expires, err := h.svc.Tokens.Issue(user.ID, auth.ScopeClient, func(c *auth.Claims) {
		c.Email = user.Email
		c.Name = user.FullName()
		c.ClientID = client.ID
		c.TwoFactorOK = true
	})
	if err != nil {
		httpx.Error(w, r, httpx.Internal(err))
		return
	}

	h.svc.Activity.Recordf(r.Context(), "client.login_as", "client", client.ID,
		"%s müşteri hesabına giriş yaptı", actor.Name)

	httpx.OK(w, map[string]any{
		"access_token": token,
		"expires_at":   expires,
		"token_type":   "Bearer",
		"client_url":   h.cfg.App.ClientURL + "/panel?token=" + token,
	})
}

// ResetClientPassword sets a new password for a customer login.
func (h *Handler) ResetClientPassword(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		Password string `json:"password" validate:"required,min=8,max=128"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}

	client, err := h.svc.Clients.Get(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.Clients.ChangePassword(r.Context(), client.UserID, "", req.Password); err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Message(w, "Müşteri şifresi güncellendi")
}

// ClientGroups lists the account groups.
func (h *Handler) ClientGroups(w http.ResponseWriter, r *http.Request) {
	var groups []models.ClientGroup
	if err := h.svc.DB.WithContext(r.Context()).Order("name asc").Find(&groups).Error; err != nil {
		httpx.Error(w, r, httpx.Internal(err))
		return
	}
	httpx.OK(w, groups)
}

// SaveClientGroup creates or updates an account group.
func (h *Handler) SaveClientGroup(w http.ResponseWriter, r *http.Request) {
	var group models.ClientGroup
	if err := httpx.Decode(r, &group); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if group.Name == "" {
		httpx.Error(w, r, httpx.BadRequest("Grup adı zorunludur"))
		return
	}
	if err := h.svc.DB.WithContext(r.Context()).Save(&group).Error; err != nil {
		httpx.Error(w, r, httpx.Internal(err))
		return
	}
	httpx.OK(w, group)
}

// DeleteClientGroup removes a discount group. Members are moved out of the
// group rather than deleted, so an accidental removal never loses accounts.
func (h *Handler) DeleteClientGroup(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}

	if err := h.svc.DB.WithContext(r.Context()).Model(&models.Client{}).
		Where("group_id = ?", id).Update("group_id", nil).Error; err != nil {
		httpx.Error(w, r, httpx.Internal(err))
		return
	}
	if err := h.svc.DB.WithContext(r.Context()).
		Delete(&models.ClientGroup{}, id).Error; err != nil {
		httpx.Error(w, r, httpx.Internal(err))
		return
	}

	h.svc.Activity.Recordf(r.Context(), "client_group.delete", "client_group", id,
		"Müşteri grubu silindi")
	httpx.NoContent(w)
}

// Impersonation returns the client area URL for a service, used by the
// "view as customer" shortcut on service screens.
func (h *Handler) ServiceClientURL(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, map[string]string{
		"url": h.cfg.App.ClientURL + "/hizmetler/" + strconv.FormatUint(uint64(id), 10),
	})
}
