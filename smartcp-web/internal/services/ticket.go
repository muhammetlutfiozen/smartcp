package services

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/smartcp/smartcp/internal/auth"
	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/modules"
)

// TicketService runs the support desk.
type TicketService struct{ c *Container }

// OpenInput is a new support request.
type OpenInput struct {
	ClientID      *uint                 `json:"-"`
	DepartmentID  uint                  `json:"department_id" validate:"required"`
	Subject       string                `json:"subject" validate:"required,max=255"`
	Message       string                `json:"message" validate:"required,max=20000"`
	Priority      models.TicketPriority `json:"priority" validate:"omitempty,oneof=low medium high"`
	ServiceID     uint                  `json:"service_id"`
	DomainID      uint                  `json:"domain_id"`
	CC            string                `json:"cc" validate:"max=512"`
	Name          string                `json:"name" validate:"max=190"`
	Email         string                `json:"email" validate:"omitempty,email,max=190"`
	CustomFields  map[string]string     `json:"custom_fields"`
	IPAddress     string                `json:"-"`
	AttachmentIDs []uint                `json:"attachment_ids"`
}

// Open creates a ticket and notifies staff.
func (s *TicketService) Open(ctx context.Context, in OpenInput) (*models.Ticket, error) {
	var dept models.TicketDepartment
	if err := s.c.DB.WithContext(ctx).First(&dept, in.DepartmentID).Error; err != nil {
		return nil, httpx.NotFound("Destek departmanı bulunamadı")
	}
	if dept.ClientsOnly && in.ClientID == nil {
		return nil, httpx.Forbidden("Bu departmana sadece müşteriler talep açabilir")
	}
	if in.ClientID == nil && (in.Email == "" || in.Name == "") {
		return nil, httpx.BadRequest("Misafir talebi için ad ve e-posta zorunludur")
	}
	// The spam filter and the e-mail ban list guard the public ticket form,
	// which is the one door on the site that accepts text from anyone.
	if in.ClientID == nil && s.c.Lists.EmailBanned(ctx, in.Email) {
		return nil, httpx.Forbidden("Bu e-posta adresinden talep açılamaz")
	}
	if phrase, spam := s.c.Lists.LooksLikeSpam(ctx, in.Subject, in.Message); spam {
		return nil, httpx.BadRequest("Talep spam filtresine takıldı: " + phrase)
	}

	priority := in.Priority
	if priority == "" {
		priority = models.PriorityMedium
	}

	ticket := models.Ticket{
		DepartmentID: dept.ID,
		ClientID:     in.ClientID,
		ServiceID:    in.ServiceID,
		DomainID:     in.DomainID,
		Subject:      in.Subject,
		Message:      in.Message,
		Status:       models.TicketOpen,
		Priority:     priority,
		LastReply:    time.Now(),
		LastReplier:  "client",
		CC:           in.CC,
		Name:         in.Name,
		Email:        in.Email,
		IPAddress:    in.IPAddress,
	}
	if in.CustomFields != nil {
		fields := models.JSONMap{}
		for k, v := range in.CustomFields {
			fields[k] = v
		}
		ticket.CustomFields = fields
	}

	// Read the prefix before opening the transaction: with SQLite the pool has
	// a single connection, so a settings read from inside a transaction would
	// wait for a connection the transaction itself holds.
	prefix := s.c.Settings.GetOr(ctx, SetTicketPrefix, "TKT")

	err := s.c.Tx(ctx, func(tx *gorm.DB) error {
		number, err := NextSequence[models.Ticket](tx, "number", prefix+"-", 100001)
		if err != nil {
			return err
		}
		ticket.Number = number
		if err := tx.Create(&ticket).Error; err != nil {
			return err
		}
		if len(in.AttachmentIDs) > 0 {
			return tx.Model(&models.Attachment{}).Where("id IN ?", in.AttachmentIDs).
				Updates(map[string]any{"rel_type": "ticket", "rel_id": ticket.ID}).Error
		}
		return nil
	})
	if err != nil {
		return nil, httpx.FromDB(err)
	}

	clientID := uint(0)
	if in.ClientID != nil {
		clientID = *in.ClientID
	}
	s.c.Activity.Recordf(ctx, "ticket.open", "ticket", ticket.ID,
		"Destek talebi açıldı: %s", ticket.Number)

	if !dept.NoAutoResponder {
		go s.c.Mail.SendTemplate(context.WithoutCancel(ctx), "ticket_opened", clientID, map[string]any{
			"ticket_number":  ticket.Number,
			"ticket_subject": ticket.Subject,
			"ticket_message": ticket.Message,
			"ticket_link":    s.c.ClientLink("/tickets/" + strconv.FormatUint(uint64(ticket.ID), 10)),
			"department":     dept.Name,
			"to":             firstNonEmpty(in.Email, ""),
		})
	}
	s.c.Notify.Dispatch(ctx, EventTicketOpened, modules.Notification{
		Title:   "Yeni destek talebi: " + ticket.Subject,
		Message: truncateText(ticket.Message, 300),
		Level:   priorityLevel(priority),
		URL:     s.c.AdminLink("/tickets/" + strconv.FormatUint(uint64(ticket.ID), 10)),
		Attributes: map[string]string{
			"Departman": dept.Name, "Öncelik": string(priority), "Numara": ticket.Number,
		},
	})
	return &ticket, nil
}

// ReplyInput is a message added to an existing ticket.
type ReplyInput struct {
	TicketID      uint                `json:"-"`
	Message       string              `json:"message" validate:"required,max=20000"`
	Internal      bool                `json:"internal"`
	CloseTicket   bool                `json:"close_ticket"`
	Status        models.TicketStatus `json:"status"`
	AttachmentIDs []uint              `json:"attachment_ids"`
	IPAddress     string              `json:"-"`
}

// Reply appends a message to a ticket and moves its status.
func (s *TicketService) Reply(ctx context.Context, in ReplyInput, fromStaff bool) (*models.TicketReply, error) {
	ticket, err := s.Get(ctx, in.TicketID)
	if err != nil {
		return nil, err
	}

	actor := CurrentActor(ctx)
	reply := models.TicketReply{
		TicketID:  ticket.ID,
		Message:   in.Message,
		Date:      time.Now(),
		Internal:  in.Internal && fromStaff,
		IPAddress: in.IPAddress,
	}
	if actor != nil {
		reply.Name = actor.Name
		reply.Email = actor.Email
		if fromStaff {
			id := actor.ID
			reply.AdminID = &id
		} else {
			reply.ClientID = ticket.ClientID
		}
	}

	nextStatus := models.TicketAnswered
	if !fromStaff {
		nextStatus = models.TicketCustomerReply
	}
	if in.Status != "" {
		nextStatus = in.Status
	}
	if in.CloseTicket {
		nextStatus = models.TicketClosed
	}

	err = s.c.Tx(ctx, func(tx *gorm.DB) error {
		if err := tx.Create(&reply).Error; err != nil {
			return err
		}
		updates := map[string]any{
			"last_reply": reply.Date,
			"status":     nextStatus,
		}
		if fromStaff {
			updates["last_replier"] = "staff"
		} else {
			updates["last_replier"] = "client"
		}
		if nextStatus == models.TicketClosed {
			updates["closed_at"] = reply.Date
		}
		if err := tx.Model(ticket).Updates(updates).Error; err != nil {
			return err
		}
		if len(in.AttachmentIDs) > 0 {
			return tx.Model(&models.Attachment{}).Where("id IN ?", in.AttachmentIDs).
				Updates(map[string]any{"rel_type": "ticket_reply", "rel_id": reply.ID}).Error
		}
		return nil
	})
	if err != nil {
		return nil, httpx.FromDB(err)
	}

	// An internal note is never mailed to the customer.
	if !reply.Internal {
		clientID := uint(0)
		if ticket.ClientID != nil {
			clientID = *ticket.ClientID
		}
		template := "ticket_client_reply"
		if fromStaff {
			template = "ticket_staff_reply"
		}
		go s.c.Mail.SendTemplate(context.WithoutCancel(ctx), template, clientID, map[string]any{
			"ticket_number":  ticket.Number,
			"ticket_subject": ticket.Subject,
			"ticket_message": in.Message,
			"ticket_link":    s.c.ClientLink("/tickets/" + strconv.FormatUint(uint64(ticket.ID), 10)),
			"to":             ticket.Email,
		})
		if !fromStaff {
			s.c.Notify.Dispatch(ctx, EventTicketReplied, modules.Notification{
				Title:   "Talebe yanıt geldi: " + ticket.Number,
				Message: truncateText(in.Message, 300),
				Level:   modules.LevelInfo,
				URL:     s.c.AdminLink("/tickets/" + strconv.FormatUint(uint64(ticket.ID), 10)),
			})
		} else if clientID > 0 {
			// The customer's bell is how they learn of an answer without
			// opening their mail.
			s.c.Notify.Client(ctx, clientID, "Talebinize yanıt verildi: "+ticket.Number,
				truncateText(in.Message, 200), "info",
				"/panel/tickets/"+strconv.FormatUint(uint64(ticket.ID), 10))
		}
	}

	s.c.Activity.Recordf(ctx, "ticket.reply", "ticket", ticket.ID,
		"Destek talebine yanıt eklendi: %s", ticket.Number)
	return &reply, nil
}

// Get loads a ticket with its visible replies.
func (s *TicketService) Get(ctx context.Context, id uint) (*models.Ticket, error) {
	var ticket models.Ticket
	err := s.c.DB.WithContext(ctx).
		Preload("Department").Preload("Client").Preload("Assignee").
		Preload("Replies", func(db *gorm.DB) *gorm.DB { return db.Order("date asc") }).
		First(&ticket, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, httpx.NotFound("Destek talebi bulunamadı")
	}
	if err != nil {
		return nil, httpx.FromDB(err)
	}
	s.loadAttachments(ctx, &ticket)
	return &ticket, nil
}

// loadAttachments fills the transient attachment lists on a ticket and its
// replies. They live in one table keyed by (rel_type, rel_id), so a single
// query per kind is enough regardless of how long the thread is.
func (s *TicketService) loadAttachments(ctx context.Context, ticket *models.Ticket) {
	replyIDs := make([]uint, 0, len(ticket.Replies))
	for _, reply := range ticket.Replies {
		replyIDs = append(replyIDs, reply.ID)
	}

	var files []models.Attachment
	query := s.c.DB.WithContext(ctx).
		Where("(rel_type = ? AND rel_id = ?)", "ticket", ticket.ID)
	if len(replyIDs) > 0 {
		query = query.Or("rel_type = ? AND rel_id IN ?", "ticket_reply", replyIDs)
	}
	if err := query.Order("id asc").Find(&files).Error; err != nil {
		return
	}

	byReply := map[uint][]models.Attachment{}
	for _, file := range files {
		if file.RelType == "ticket" {
			ticket.Attachments = append(ticket.Attachments, file)
			continue
		}
		byReply[file.RelID] = append(byReply[file.RelID], file)
	}
	for i := range ticket.Replies {
		ticket.Replies[i].Attachments = byReply[ticket.Replies[i].ID]
	}
}

// GetForClient loads a ticket, hiding internal notes from the customer.
func (s *TicketService) GetForClient(ctx context.Context, id, clientID uint) (*models.Ticket, error) {
	ticket, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if ticket.ClientID == nil || *ticket.ClientID != clientID {
		return nil, httpx.NotFound("Destek talebi bulunamadı")
	}
	visible := ticket.Replies[:0]
	for _, r := range ticket.Replies {
		if !r.Internal {
			visible = append(visible, r)
		}
	}
	ticket.Replies = visible
	return ticket, nil
}

// List returns a filtered page of tickets.
func (s *TicketService) List(ctx context.Context, page httpx.Page, clientID uint) ([]models.Ticket, int64, error) {
	q := s.c.DB.WithContext(ctx).Model(&models.Ticket{})
	if clientID > 0 {
		q = q.Where("client_id = ?", clientID)
	}
	if page.Search != "" {
		term := httpx.LikeTerm(page.Search)
		q = q.Where("subject LIKE ? OR number LIKE ? OR message LIKE ?", term, term, term)
	}
	if status := page.Filter("status"); status != "" {
		if status == "active" {
			// Everything staff still owe a reply or a decision on.
			q = q.Where("status <> ?", models.TicketClosed)
		} else {
			q = q.Where("status = ?", status)
		}
	}
	if dept := page.Filter("department_id"); dept != "" {
		q = q.Where("department_id = ?", dept)
	}
	if priority := page.Filter("priority"); priority != "" {
		q = q.Where("priority = ?", priority)
	}
	if assigned := page.Filter("assigned_to"); assigned != "" {
		switch assigned {
		case "unassigned":
			q = q.Where("assigned_to IS NULL")
		case "me":
			// The signed-in staff member's own queue.
			if actor := auth.FromContext(ctx); actor != nil && actor.Scope == auth.ScopeAdmin {
				q = q.Where("assigned_to = ?", actor.ID)
			}
		default:
			q = q.Where("assigned_to = ?", assigned)
		}
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, httpx.FromDB(err)
	}
	var out []models.Ticket
	err := q.Preload("Department").Preload("Client").Preload("Assignee").
		Order(page.OrderBy("last_reply", "id", "priority", "status")).
		Limit(page.Limit()).Offset(page.Offset()).Find(&out).Error
	if err != nil {
		return nil, 0, httpx.FromDB(err)
	}
	return out, total, nil
}

// Assign hands a ticket to a staff member.
func (s *TicketService) Assign(ctx context.Context, ticketID uint, adminID *uint) error {
	if err := s.c.DB.WithContext(ctx).Model(&models.Ticket{}).
		Where("id = ?", ticketID).Update("assigned_to", adminID).Error; err != nil {
		return httpx.FromDB(err)
	}
	s.c.Activity.Recordf(ctx, "ticket.assign", "ticket", ticketID, "Destek talebi atandı")
	return nil
}

// UpdateStatus changes a ticket's workflow state.
func (s *TicketService) UpdateStatus(ctx context.Context, ticketID uint, status models.TicketStatus) error {
	updates := map[string]any{"status": status}
	if status == models.TicketClosed {
		updates["closed_at"] = time.Now()
	}
	if err := s.c.DB.WithContext(ctx).Model(&models.Ticket{}).
		Where("id = ?", ticketID).Updates(updates).Error; err != nil {
		return httpx.FromDB(err)
	}
	return nil
}

// Rate records the customer's satisfaction rating.
func (s *TicketService) Rate(ctx context.Context, ticketID, clientID uint, rating int, feedback string) error {
	if rating < 1 || rating > 5 {
		return httpx.BadRequest("Puan 1 ile 5 arasında olmalıdır")
	}
	res := s.c.DB.WithContext(ctx).Model(&models.Ticket{}).
		Where("id = ? AND client_id = ?", ticketID, clientID).
		Updates(map[string]any{"rating": rating, "feedback": feedback})
	if res.Error != nil {
		return httpx.Internal(res.Error)
	}
	if res.RowsAffected == 0 {
		return httpx.NotFound("Destek talebi bulunamadı")
	}

	// The feedback report attributes the rating to the staff member who did
	// most of the answering, so a poor score lands with the right person.
	type count struct {
		AdminID uint
		N       int64
	}
	var top count
	s.c.DB.WithContext(ctx).Model(&models.TicketReply{}).
		Select("admin_id, COUNT(*) AS n").
		Where("ticket_id = ? AND admin_id IS NOT NULL AND admin_id > 0", ticketID).
		Group("admin_id").Order("n desc").Limit(1).Scan(&top)
	entry := models.TicketFeedback{
		TicketID: ticketID, ClientID: clientID, AdminID: top.AdminID,
		Rating: rating, Comment: feedback, Date: time.Now(),
	}
	var existing models.TicketFeedback
	if err := s.c.DB.WithContext(ctx).Where("ticket_id = ?", ticketID).First(&existing).Error; err == nil {
		entry.ID = existing.ID
		entry.CreatedAt = existing.CreatedAt
	}
	if err := s.c.DB.WithContext(ctx).Save(&entry).Error; err != nil {
		s.c.Log.Warn("talep değerlendirmesi kaydedilemedi", "ticket_id", ticketID, "error", err)
	}
	return nil
}

// Merge folds one ticket's replies into another.
func (s *TicketService) Merge(ctx context.Context, sourceID, targetID uint) error {
	if sourceID == targetID {
		return httpx.BadRequest("Bir talep kendisiyle birleştirilemez")
	}
	source, err := s.Get(ctx, sourceID)
	if err != nil {
		return err
	}
	if _, err := s.Get(ctx, targetID); err != nil {
		return err
	}

	return s.c.Tx(ctx, func(tx *gorm.DB) error {
		// The original message becomes the first migrated reply.
		opening := models.TicketReply{
			TicketID: targetID, ClientID: source.ClientID,
			Name: source.Name, Email: source.Email,
			Message: "[Birleştirildi: " + source.Number + "]\n\n" + source.Message,
			Date:    source.CreatedAt,
		}
		if err := tx.Create(&opening).Error; err != nil {
			return err
		}
		if err := tx.Model(&models.TicketReply{}).Where("ticket_id = ?", sourceID).
			Update("ticket_id", targetID).Error; err != nil {
			return err
		}
		return tx.Model(&models.Ticket{}).Where("id = ?", sourceID).
			Updates(map[string]any{
				"status": models.TicketClosed, "merged_into": targetID,
				"closed_at": time.Now(),
			}).Error
	})
}

// AutoClose closes inactive answered tickets after the configured window.
func (s *TicketService) AutoClose(ctx context.Context) (int64, error) {
	days := s.c.Settings.Int(ctx, SetTicketAutoClose, 5)
	if days <= 0 {
		return 0, nil
	}
	cutoff := time.Now().AddDate(0, 0, -days)

	res := s.c.DB.WithContext(ctx).Model(&models.Ticket{}).
		Where("status = ? AND last_reply < ?", models.TicketAnswered, cutoff).
		Updates(map[string]any{"status": models.TicketClosed, "closed_at": time.Now()})
	if res.Error != nil {
		return 0, httpx.Internal(res.Error)
	}
	return res.RowsAffected, nil
}

// Escalate applies the configured escalation rules to stale tickets.
func (s *TicketService) Escalate(ctx context.Context) (int, error) {
	var rules []models.TicketEscalationRule
	if err := s.c.DB.WithContext(ctx).Where("active = ?", true).Find(&rules).Error; err != nil {
		return 0, httpx.FromDB(err)
	}

	escalated := 0
	for _, rule := range rules {
		if rule.IntervalMins <= 0 {
			continue
		}
		cutoff := time.Now().Add(-time.Duration(rule.IntervalMins) * time.Minute)

		q := s.c.DB.WithContext(ctx).Model(&models.Ticket{}).Where("last_reply < ?", cutoff)
		if len(rule.Departments) > 0 {
			q = q.Where("department_id IN ?", []string(rule.Departments))
		}
		if len(rule.Statuses) > 0 {
			q = q.Where("status IN ?", []string(rule.Statuses))
		} else {
			q = q.Where("status <> ?", models.TicketClosed)
		}
		if len(rule.Priorities) > 0 {
			q = q.Where("priority IN ?", []string(rule.Priorities))
		}

		var tickets []models.Ticket
		if err := q.Limit(100).Find(&tickets).Error; err != nil {
			continue
		}
		for _, ticket := range tickets {
			updates := map[string]any{
				"escalated_at":     time.Now(),
				"escalation_level": ticket.EscalationLevel + 1,
			}
			if rule.NewDepartment > 0 {
				updates["department_id"] = rule.NewDepartment
			}
			if rule.NewStatus != "" {
				updates["status"] = rule.NewStatus
			}
			if rule.NewPriority != "" {
				updates["priority"] = rule.NewPriority
			}
			if rule.AssignTo > 0 {
				updates["assigned_to"] = rule.AssignTo
			}
			if err := s.c.DB.WithContext(ctx).Model(&models.Ticket{}).
				Where("id = ?", ticket.ID).Updates(updates).Error; err != nil {
				continue
			}
			escalated++

			s.c.Notify.Dispatch(ctx, EventTicketReplied, modules.Notification{
				Title:   "Talep yükseltildi: " + ticket.Number,
				Message: rule.Name,
				Level:   modules.LevelWarning,
				URL:     s.c.AdminLink("/tickets/" + strconv.FormatUint(uint64(ticket.ID), 10)),
			})
		}
	}
	return escalated, nil
}

func priorityLevel(p models.TicketPriority) modules.NotificationLevel {
	switch p {
	case models.PriorityHigh:
		return modules.LevelError
	case models.PriorityLow:
		return modules.LevelInfo
	default:
		return modules.LevelWarning
	}
}

func truncateText(s string, n int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
