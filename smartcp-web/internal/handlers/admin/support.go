package admin

import (
	"net/http"

	"github.com/smartcp/smartcp/internal/handlers"
	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/services"
)

// Tickets lists support requests.
func (h *Handler) Tickets(w http.ResponseWriter, r *http.Request) {
	page := httpx.ParsePage(r)
	tickets, total, err := h.svc.Tickets.List(r.Context(), page, httpx.QueryUint(r, "client_id"))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.List(w, tickets, httpx.NewMeta(page, total))
}

// Ticket returns one ticket with every reply, including internal notes.
func (h *Handler) Ticket(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	ticket, err := h.svc.Tickets.Get(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var notes []models.TicketNote
	h.svc.DB.WithContext(r.Context()).Where("ticket_id = ?", id).
		Order("date desc").Find(&notes)

	httpx.OK(w, map[string]any{"ticket": ticket, "notes": notes})
}

// OpenTicket opens a ticket on a customer's behalf — after a phone call, or
// to record an issue staff noticed first. The customer is notified like any
// other ticket; staff are not, since they wrote it.
func (h *Handler) OpenTicket(w http.ResponseWriter, r *http.Request) {
	var req struct {
		services.OpenInput
		ClientID uint `json:"client_id" validate:"required"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	in := req.OpenInput
	in.ClientID = &req.ClientID
	in.IPAddress = httpx.ClientIP(r, h.cfg.HTTP.TrustedProxies)

	ticket, err := h.svc.Tickets.Open(r.Context(), in)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	h.svc.Activity.Recordf(r.Context(), "ticket.open", "ticket", ticket.ID,
		"Müşteri adına talep açıldı: %s", ticket.Number)
	httpx.Created(w, ticket)
}

// ReplyTicket appends a staff message to a ticket.
func (h *Handler) ReplyTicket(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req services.ReplyInput
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	req.TicketID = id
	req.IPAddress = httpx.ClientIP(r, h.cfg.HTTP.TrustedProxies)

	reply, err := h.svc.Tickets.Reply(r.Context(), req, true)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Created(w, reply)
}

// UpdateTicket changes a ticket's status, priority, department or assignee.
func (h *Handler) UpdateTicket(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		Status       models.TicketStatus   `json:"status"`
		Priority     models.TicketPriority `json:"priority"`
		DepartmentID uint                  `json:"department_id"`
		AssignedTo   *uint                 `json:"assigned_to"`
		Subject      string                `json:"subject" validate:"max=255"`
		CC           string                `json:"cc" validate:"max=512"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}

	updates := map[string]any{}
	if req.Status != "" {
		updates["status"] = req.Status
	}
	if req.Priority != "" {
		updates["priority"] = req.Priority
	}
	if req.DepartmentID > 0 {
		updates["department_id"] = req.DepartmentID
	}
	if req.Subject != "" {
		updates["subject"] = req.Subject
	}
	if req.CC != "" {
		updates["cc"] = req.CC
	}
	updates["assigned_to"] = req.AssignedTo

	if err := h.svc.DB.WithContext(r.Context()).Model(&models.Ticket{}).
		Where("id = ?", id).Updates(updates).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	h.svc.Activity.Recordf(r.Context(), "ticket.update", "ticket", id, "Destek talebi güncellendi")
	httpx.Message(w, "Destek talebi güncellendi")
}

// AddTicketNote attaches a staff-only note to a ticket.
func (h *Handler) AddTicketNote(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		Message string `json:"message" validate:"required,max=10000"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	note := models.TicketNote{
		TicketID: id, AdminID: handlers.Actor(r).ID,
		Message: req.Message, Date: h.svc.Now(),
	}
	if err := h.svc.DB.WithContext(r.Context()).Create(&note).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.Created(w, note)
}

// MergeTickets folds one ticket into another.
func (h *Handler) MergeTickets(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		TargetID uint `json:"target_id" validate:"required"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.Tickets.Merge(r.Context(), id, req.TargetID); err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.Message(w, "Destek talepleri birleştirildi")
}

// DeleteTicket removes a ticket.
func (h *Handler) DeleteTicket(w http.ResponseWriter, r *http.Request) {
	deleteRecord[models.Ticket](h, w, r, crudOptions{Entity: "ticket"})
}

// TicketDepartments lists the support departments.
func (h *Handler) TicketDepartments(w http.ResponseWriter, r *http.Request) {
	var departments []models.TicketDepartment
	if err := h.svc.DB.WithContext(r.Context()).
		Order("sort_order asc, name asc").Find(&departments).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.OK(w, departments)
}

// SaveTicketDepartment creates or updates a support department.
func (h *Handler) SaveTicketDepartment(w http.ResponseWriter, r *http.Request) {
	var req struct {
		models.TicketDepartment
		IMAPPassword string `json:"imap_password"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	dept := req.TicketDepartment

	// The mailbox password is kept encrypted and preserved when left blank.
	if dept.ID > 0 && req.IMAPPassword == "" {
		var existing models.TicketDepartment
		if err := h.svc.DB.WithContext(r.Context()).First(&existing, dept.ID).Error; err == nil {
			dept.IMAPPassEnc = existing.IMAPPassEnc
		}
	}
	if req.IMAPPassword != "" {
		enc, err := h.svc.Cipher.Encrypt(req.IMAPPassword)
		if err != nil {
			httpx.Error(w, r, httpx.FromDB(err))
			return
		}
		dept.IMAPPassEnc = enc
	}

	if err := h.svc.DB.WithContext(r.Context()).Save(&dept).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.OK(w, dept)
}

// DeleteTicketDepartment removes a support department.
func (h *Handler) DeleteTicketDepartment(w http.ResponseWriter, r *http.Request) {
	deleteRecord[models.TicketDepartment](h, w, r, crudOptions{Entity: "ticket_department"})
}

// PredefinedReplies lists the canned staff responses.
func (h *Handler) PredefinedReplies(w http.ResponseWriter, r *http.Request) {
	listRecords[models.PredefinedReply](h, w, r, crudOptions{
		Entity: "predefined_reply", Searchable: []string{"name", "reply"},
		Sortable: []string{"sort_order", "name", "id"},
	})
}

// SavePredefinedReply creates or updates a canned response.
func (h *Handler) SavePredefinedReply(w http.ResponseWriter, r *http.Request) {
	saveRecord[models.PredefinedReply](h, w, r, crudOptions{Entity: "predefined_reply"})
}

// DeletePredefinedReply removes a canned response.
func (h *Handler) DeletePredefinedReply(w http.ResponseWriter, r *http.Request) {
	deleteRecord[models.PredefinedReply](h, w, r, crudOptions{Entity: "predefined_reply"})
}

// EscalationRules lists the ticket escalation rules.
func (h *Handler) EscalationRules(w http.ResponseWriter, r *http.Request) {
	listRecords[models.TicketEscalationRule](h, w, r, crudOptions{
		Entity: "escalation_rule", Searchable: []string{"name"}, Sortable: []string{"id", "name"},
	})
}

// SaveEscalationRule creates or updates an escalation rule.
func (h *Handler) SaveEscalationRule(w http.ResponseWriter, r *http.Request) {
	saveRecord[models.TicketEscalationRule](h, w, r, crudOptions{Entity: "escalation_rule"})
}

// DeleteEscalationRule removes an escalation rule.
func (h *Handler) DeleteEscalationRule(w http.ResponseWriter, r *http.Request) {
	deleteRecord[models.TicketEscalationRule](h, w, r, crudOptions{Entity: "escalation_rule"})
}

// KBArticles lists the knowledgebase.
func (h *Handler) KBArticles(w http.ResponseWriter, r *http.Request) {
	listRecords[models.KBArticle](h, w, r, crudOptions{
		Entity: "kb_article", Searchable: []string{"title", "text"},
		Sortable: []string{"sort_order", "title", "views", "id"},
	})
}

// SaveKBArticle creates or updates a knowledgebase article.
func (h *Handler) SaveKBArticle(w http.ResponseWriter, r *http.Request) {
	var article models.KBArticle
	if err := httpx.Decode(r, &article); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if article.Slug == "" {
		article.Slug = slugify(article.Title)
	}
	if err := h.svc.DB.WithContext(r.Context()).Save(&article).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.OK(w, article)
}

// DeleteKBArticle removes an article.
func (h *Handler) DeleteKBArticle(w http.ResponseWriter, r *http.Request) {
	deleteRecord[models.KBArticle](h, w, r, crudOptions{Entity: "kb_article"})
}

// KBCategories lists the knowledgebase categories.
func (h *Handler) KBCategories(w http.ResponseWriter, r *http.Request) {
	var categories []models.KBCategory
	if err := h.svc.DB.WithContext(r.Context()).
		Order("sort_order asc, name asc").Find(&categories).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.OK(w, categories)
}

// SaveKBCategory creates or updates a knowledgebase category.
func (h *Handler) SaveKBCategory(w http.ResponseWriter, r *http.Request) {
	var category models.KBCategory
	if err := httpx.Decode(r, &category); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if category.Slug == "" {
		category.Slug = slugify(category.Name)
	}
	if err := h.svc.DB.WithContext(r.Context()).Save(&category).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.OK(w, category)
}

// DeleteKBCategory removes a knowledgebase category.
func (h *Handler) DeleteKBCategory(w http.ResponseWriter, r *http.Request) {
	deleteRecord[models.KBCategory](h, w, r, crudOptions{Entity: "kb_category"})
}

// Announcements lists the news items.
func (h *Handler) Announcements(w http.ResponseWriter, r *http.Request) {
	listRecords[models.Announcement](h, w, r, crudOptions{
		Entity: "announcement", Searchable: []string{"title", "body"},
		Sortable: []string{"date", "id"},
	})
}

// SaveAnnouncement creates or updates a news item.
func (h *Handler) SaveAnnouncement(w http.ResponseWriter, r *http.Request) {
	var announcement models.Announcement
	if err := httpx.Decode(r, &announcement); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if announcement.Slug == "" {
		announcement.Slug = slugify(announcement.Title)
	}
	if announcement.Date.IsZero() {
		announcement.Date = h.svc.Now()
	}
	if err := h.svc.DB.WithContext(r.Context()).Save(&announcement).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.OK(w, announcement)
}

// DeleteAnnouncement removes a news item.
func (h *Handler) DeleteAnnouncement(w http.ResponseWriter, r *http.Request) {
	deleteRecord[models.Announcement](h, w, r, crudOptions{Entity: "announcement"})
}

// NetworkIssues lists incidents.
func (h *Handler) NetworkIssues(w http.ResponseWriter, r *http.Request) {
	listRecords[models.NetworkIssue](h, w, r, crudOptions{
		Entity: "network_issue", Searchable: []string{"title", "description"},
		Sortable: []string{"start_date", "id"},
	})
}

// SaveNetworkIssue creates or updates an incident.
func (h *Handler) SaveNetworkIssue(w http.ResponseWriter, r *http.Request) {
	saveRecord[models.NetworkIssue](h, w, r, crudOptions{Entity: "network_issue"})
}

// DeleteNetworkIssue removes an incident.
func (h *Handler) DeleteNetworkIssue(w http.ResponseWriter, r *http.Request) {
	deleteRecord[models.NetworkIssue](h, w, r, crudOptions{Entity: "network_issue"})
}

// Downloads lists the client download files.
func (h *Handler) Downloads(w http.ResponseWriter, r *http.Request) {
	listRecords[models.Download](h, w, r, crudOptions{
		Entity: "download", Searchable: []string{"title", "description"},
		Sortable: []string{"title", "id"},
	})
}

// SaveDownload creates or updates a download entry.
func (h *Handler) SaveDownload(w http.ResponseWriter, r *http.Request) {
	saveRecord[models.Download](h, w, r, crudOptions{Entity: "download"})
}

// DeleteDownload removes a download entry.
func (h *Handler) DeleteDownload(w http.ResponseWriter, r *http.Request) {
	deleteRecord[models.Download](h, w, r, crudOptions{Entity: "download"})
}

// Todos lists the signed-in admin's task list.
func (h *Handler) Todos(w http.ResponseWriter, r *http.Request) {
	actor := handlers.Actor(r)
	var todos []models.Todo
	if err := h.svc.DB.WithContext(r.Context()).
		Where("admin_id = ? OR admin_id = 0", actor.ID).
		Order("status asc, due_date asc").Find(&todos).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.OK(w, todos)
}

// SaveTodo creates or updates a staff task. A task belongs to the operator who
// created it: the owner is always taken from the session, never from the body,
// and an existing task can only be edited by its owner.
func (h *Handler) SaveTodo(w http.ResponseWriter, r *http.Request) {
	var todo models.Todo
	if err := httpx.Decode(r, &todo); err != nil {
		httpx.Error(w, r, err)
		return
	}
	actor := handlers.Actor(r)

	if todo.ID > 0 {
		var existing models.Todo
		if err := h.svc.DB.WithContext(r.Context()).First(&existing, todo.ID).Error; err != nil {
			httpx.Error(w, r, httpx.NotFound("Görev bulunamadı"))
			return
		}
		if existing.AdminID != 0 && existing.AdminID != actor.ID {
			httpx.Error(w, r, httpx.Forbidden("Bu görev başka bir personele ait"))
			return
		}
	}

	todo.AdminID = actor.ID
	if todo.Date.IsZero() {
		todo.Date = h.svc.Now()
	}
	if err := h.svc.DB.WithContext(r.Context()).Save(&todo).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.OK(w, todo)
}

// DeleteTodo removes one of the signed-in operator's own tasks.
func (h *Handler) DeleteTodo(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	actor := handlers.Actor(r)

	result := h.svc.DB.WithContext(r.Context()).
		Where("id = ? AND (admin_id = ? OR admin_id = 0)", id, actor.ID).
		Delete(&models.Todo{})
	if result.Error != nil {
		httpx.Error(w, r, httpx.FromDB(result.Error))
		return
	}
	if result.RowsAffected == 0 {
		httpx.Error(w, r, httpx.NotFound("Görev bulunamadı"))
		return
	}
	httpx.NoContent(w)
}

// CalendarEvents lists the staff calendar.
func (h *Handler) CalendarEvents(w http.ResponseWriter, r *http.Request) {
	listRecords[models.CalendarEvent](h, w, r, crudOptions{
		Entity: "calendar_event", Sortable: []string{"start", "id"},
	})
}

// SaveCalendarEvent creates or updates a calendar entry. The calendar is shared
// across the team, so any operator may edit an entry; the creator is recorded
// for the audit trail.
func (h *Handler) SaveCalendarEvent(w http.ResponseWriter, r *http.Request) {
	var event models.CalendarEvent
	if err := httpx.Decode(r, &event); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if event.AdminID == 0 {
		event.AdminID = handlers.Actor(r).ID
	}
	if err := h.svc.DB.WithContext(r.Context()).Save(&event).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	h.svc.Activity.Recordf(r.Context(), "calendar_event.save", "calendar_event", event.ID,
		"Takvim kaydı güncellendi: %s", event.Title)
	httpx.OK(w, event)
}

// DeleteCalendarEvent removes a calendar entry.
func (h *Handler) DeleteCalendarEvent(w http.ResponseWriter, r *http.Request) {
	deleteRecord[models.CalendarEvent](h, w, r, crudOptions{Entity: "calendar_event"})
}
