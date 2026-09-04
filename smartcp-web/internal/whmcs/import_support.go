package whmcs

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/services"
)

func (m *Migrator) importTicketDepartments(ctx context.Context) error {
	rows, err := m.fetch(ctx, "SELECT * FROM tblticketdepartments ORDER BY id")
	if err != nil {
		return err
	}
	for _, r := range rows {
		if id, done := m.alreadyImported(ctx, "ticket_departments", r.ID()); done {
			m.remember("department", r.ID(), id)
			continue
		}
		password := ""
		if m.opts.CCHash != "" {
			password = decryptWHMCS(r.Str("password"), m.opts.CCHash)
		}
		encPassword, _ := m.svc.Cipher.Encrypt(password)

		dept := models.TicketDepartment{
			Name: r.StrOr("name", "Departman"), Description: r.Str("description"),
			Email: r.Str("email"), Hidden: r.Bool("hidden"),
			ClientsOnly: r.Bool("clientsonly"), PipeReplies: r.Bool("piperepliesonly"),
			NoAutoResponder: r.Bool("noautoresponder"), SortOrder: r.Int("order"),
			FeedbackRequest: r.Bool("feedback_request"),
			IMAPHost:        r.Str("host"), IMAPPort: r.Int("port"),
			IMAPUser: r.Str("login"), IMAPPassEnc: encPassword,
			LegacyID: r.ID(),
		}
		if err := m.insert(ctx, "department", r.ID(), &dept, func() uint { return dept.ID }); err != nil {
			continue
		}
		m.count("ticket_departments", 1)
	}
	return nil
}

func (m *Migrator) importTickets(ctx context.Context) error {
	err := m.fetchPaged(ctx, "tbltickets", "id", func(batch []row) error {
		for _, r := range batch {
			if id, done := m.alreadyImported(ctx, "tickets", r.ID()); done {
				m.remember("ticket", r.ID(), id)
				continue
			}

			var clientID *uint
			if mapped := m.lookup(ctx, "client", r.Uint("userid")); mapped > 0 {
				clientID = &mapped
			}
			var assignee *uint
			if mapped := m.lookup(ctx, "admin", r.Uint("admin")); mapped > 0 {
				assignee = &mapped
			}

			number := r.First("tid", "ticketnum")
			if number == "" {
				number = "TKT-" + strconv.FormatUint(uint64(r.ID()), 10)
			}
			var clash int64
			m.svc.DB.WithContext(ctx).Model(&models.Ticket{}).
				Where("number = ?", number).Count(&clash)
			if clash > 0 {
				number = fmt.Sprintf("%s-%d", number, r.ID())
			}

			ticket := models.Ticket{
				Number:       number,
				DepartmentID: m.lookup(ctx, "department", r.Uint("did")),
				ClientID:     clientID, AssignedTo: assignee,
				ServiceID: m.lookup(ctx, "service", r.Uint("service")),
				Name:      r.Str("name"), Email: r.Str("email"), CC: r.Str("cc"),
				Subject: r.StrOr("title", "(konu yok)"), Message: r.Str("message"),
				Status:      mapTicketStatus(r.Str("status")),
				Priority:    mapPriority(r.Str("urgency")),
				LastReply:   r.TimeOr("lastreply", r.TimeOr("date", m.svc.Now())),
				LastReplier: "client",
				IPAddress:   r.Str("ip"),
				LegacyID:    r.ID(),
			}
			if err := m.insert(ctx, "ticket", r.ID(), &ticket, func() uint { return ticket.ID }); err != nil {
				continue
			}
			m.count("tickets", 1)
		}
		return nil
	})
	if err != nil {
		return err
	}

	// Replies dwarf tickets in volume, so they stream separately.
	if err := m.fetchPaged(ctx, "tblticketreplies", "id", func(batch []row) error {
		for _, r := range batch {
			ticketID := m.lookup(ctx, "ticket", r.Uint("tid"))
			if ticketID == 0 || m.opts.DryRun {
				continue
			}
			var count int64
			m.svc.DB.WithContext(ctx).Model(&models.TicketReply{}).
				Where("legacy_id = ?", r.ID()).Count(&count)
			if count > 0 {
				continue
			}

			reply := models.TicketReply{
				TicketID: ticketID,
				Name:     r.Str("name"), Email: r.Str("email"),
				Message:  r.Str("message"),
				Date:     r.TimeOr("date", m.svc.Now()),
				Rating:   r.Int("rating"),
				LegacyID: r.ID(),
			}
			if adminID := m.lookup(ctx, "admin", r.Uint("admin")); adminID > 0 {
				reply.AdminID = &adminID
			} else if clientID := m.lookup(ctx, "client", r.Uint("userid")); clientID > 0 {
				reply.ClientID = &clientID
			}
			if err := m.svc.DB.WithContext(ctx).Create(&reply).Error; err != nil {
				continue
			}
			m.count("ticket_replies", 1)
		}
		return nil
	}); err != nil {
		return err
	}

	if !m.tableExists(ctx, "tblticketnotes") {
		return nil
	}
	return m.fetchPaged(ctx, "tblticketnotes", "id", func(batch []row) error {
		for _, r := range batch {
			ticketID := m.lookup(ctx, "ticket", r.Uint("ticketid"))
			if ticketID == 0 || m.opts.DryRun {
				continue
			}
			var count int64
			m.svc.DB.WithContext(ctx).Model(&models.TicketNote{}).
				Where("legacy_id = ?", r.ID()).Count(&count)
			if count > 0 {
				continue
			}
			note := models.TicketNote{
				TicketID: ticketID, AdminID: m.lookup(ctx, "admin", r.Uint("adminid")),
				Message: r.Str("message"), Date: r.TimeOr("date", m.svc.Now()),
				LegacyID: r.ID(),
			}
			if err := m.svc.DB.WithContext(ctx).Create(&note).Error; err != nil {
				continue
			}
			m.count("ticket_notes", 1)
		}
		return nil
	})
}

func mapTicketStatus(s string) models.TicketStatus {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "answered":
		return models.TicketAnswered
	case "customer-reply", "customer reply":
		return models.TicketCustomerReply
	case "on hold":
		return models.TicketOnHold
	case "in progress":
		return models.TicketInProgress
	case "closed":
		return models.TicketClosed
	default:
		return models.TicketOpen
	}
}

func mapPriority(s string) models.TicketPriority {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "high":
		return models.PriorityHigh
	case "low":
		return models.PriorityLow
	default:
		return models.PriorityMedium
	}
}

func (m *Migrator) importPredefinedReplies(ctx context.Context) error {
	if !m.tableExists(ctx, "tblticketpredefinedreplies") {
		return nil
	}
	categories := map[uint]uint{}
	if m.tableExists(ctx, "tblticketpredefinedcats") {
		rows, err := m.fetch(ctx, "SELECT * FROM tblticketpredefinedcats ORDER BY id")
		if err == nil {
			for _, r := range rows {
				category := models.PredefinedReplyCategory{
					Name: r.StrOr("name", "Kategori"), LegacyID: r.ID(),
				}
				var existing models.PredefinedReplyCategory
				if err := m.svc.DB.WithContext(ctx).
					Where("legacy_id = ?", r.ID()).First(&existing).Error; err == nil {
					categories[r.ID()] = existing.ID
					continue
				}
				if !m.opts.DryRun {
					if err := m.svc.DB.WithContext(ctx).Create(&category).Error; err == nil {
						categories[r.ID()] = category.ID
					}
				}
			}
		}
	}

	rows, err := m.fetch(ctx, "SELECT * FROM tblticketpredefinedreplies ORDER BY id")
	if err != nil {
		return err
	}
	for _, r := range rows {
		var count int64
		m.svc.DB.WithContext(ctx).Model(&models.PredefinedReply{}).
			Where("legacy_id = ?", r.ID()).Count(&count)
		if count > 0 || m.opts.DryRun {
			continue
		}
		reply := models.PredefinedReply{
			CategoryID: categories[r.Uint("catid")],
			Name:       r.StrOr("name", "Hazır Yanıt"), Reply: r.Str("reply"),
			SortOrder: r.Int("order"), LegacyID: r.ID(),
		}
		if err := m.svc.DB.WithContext(ctx).Create(&reply).Error; err != nil {
			continue
		}
		m.count("predefined_replies", 1)
	}
	return nil
}

func (m *Migrator) importKnowledgebase(ctx context.Context) error {
	if !m.tableExists(ctx, "tblknowledgebase") {
		return nil
	}

	if m.tableExists(ctx, "tblknowledgebasecats") {
		rows, err := m.fetch(ctx, "SELECT * FROM tblknowledgebasecats ORDER BY id")
		if err == nil {
			for _, r := range rows {
				if id, done := m.alreadyImported(ctx, "kb_categories", r.ID()); done {
					m.remember("kb_category", r.ID(), id)
					continue
				}
				name := r.StrOr("name", "Kategori")
				category := models.KBCategory{
					Name: name, Slug: uniqueSlug(services.Slugify(name), r.ID()),
					Description: r.Str("description"), Hidden: r.Bool("hidden"),
					LegacyID: r.ID(),
				}
				if err := m.insert(ctx, "kb_category", r.ID(), &category,
					func() uint { return category.ID }); err != nil {
					continue
				}
				m.count("knowledgebase", 1)
			}
		}
	}

	articles, err := m.fetch(ctx, "SELECT * FROM tblknowledgebase ORDER BY id")
	if err != nil {
		return err
	}
	for _, r := range articles {
		if id, done := m.alreadyImported(ctx, "kb_articles", r.ID()); done {
			m.remember("kb_article", r.ID(), id)
			continue
		}
		title := r.StrOr("title", "Makale")

		// Category membership lives in a link table.
		var categoryIDs []string
		if m.tableExists(ctx, "tblknowledgebaselinks") {
			links, lErr := m.fetch(ctx,
				"SELECT categoryid FROM tblknowledgebaselinks WHERE articleid = ?", r.ID())
			if lErr == nil {
				for _, link := range links {
					if mapped := m.lookup(ctx, "kb_category", link.Uint("categoryid")); mapped > 0 {
						categoryIDs = append(categoryIDs, strconv.FormatUint(uint64(mapped), 10))
					}
				}
			}
		}

		article := models.KBArticle{
			Title: title, Slug: uniqueSlug(services.Slugify(title), r.ID()),
			Text: r.Str("text"), Categories: models.StringList(categoryIDs),
			Views: r.Int("views"), Useful: r.Int("useful"), NotUseful: r.Int("notuseful"),
			Private: r.Bool("private"), Published: !r.Bool("private"),
			SortOrder: r.Int("article_order"), LegacyID: r.ID(),
		}
		if err := m.insert(ctx, "kb_article", r.ID(), &article, func() uint { return article.ID }); err != nil {
			continue
		}
		m.count("knowledgebase", 1)
	}
	return nil
}

func (m *Migrator) importDownloads(ctx context.Context) error {
	if !m.tableExists(ctx, "tbldownloads") {
		return nil
	}

	if m.tableExists(ctx, "tbldownloadcats") {
		rows, err := m.fetch(ctx, "SELECT * FROM tbldownloadcats ORDER BY id")
		if err == nil {
			for _, r := range rows {
				if id, done := m.alreadyImported(ctx, "download_categories", r.ID()); done {
					m.remember("download_cat", r.ID(), id)
					continue
				}
				name := r.StrOr("name", "Kategori")
				category := models.DownloadCategory{
					Name: name, Slug: uniqueSlug(services.Slugify(name), r.ID()),
					Description: r.Str("description"), Hidden: r.Bool("hidden"),
					LegacyID: r.ID(),
				}
				if err := m.insert(ctx, "download_cat", r.ID(), &category,
					func() uint { return category.ID }); err != nil {
					continue
				}
				m.count("downloads", 1)
			}
		}
	}

	rows, err := m.fetch(ctx, "SELECT * FROM tbldownloads ORDER BY id")
	if err != nil {
		return err
	}
	for _, r := range rows {
		var count int64
		m.svc.DB.WithContext(ctx).Model(&models.Download{}).
			Where("legacy_id = ?", r.ID()).Count(&count)
		if count > 0 || m.opts.DryRun {
			continue
		}
		download := models.Download{
			CategoryID: m.lookup(ctx, "download_cat", r.Uint("cid")),
			Title:      r.StrOr("title", "Dosya"), Description: r.Str("description"),
			Type: r.StrOr("type", "file"), Location: r.Str("location"),
			Hidden: r.Bool("hidden"), ClientsOnly: r.Bool("clientsonly"),
			Downloads: r.Int("downloads"), LegacyID: r.ID(),
		}
		if err := m.svc.DB.WithContext(ctx).Create(&download).Error; err != nil {
			continue
		}
		m.count("downloads", 1)
	}
	return nil
}

func (m *Migrator) importAnnouncements(ctx context.Context) error {
	if !m.tableExists(ctx, "tblannouncements") {
		return nil
	}
	rows, err := m.fetch(ctx, "SELECT * FROM tblannouncements ORDER BY id")
	if err != nil {
		return err
	}
	for _, r := range rows {
		var count int64
		m.svc.DB.WithContext(ctx).Model(&models.Announcement{}).
			Where("legacy_id = ?", r.ID()).Count(&count)
		if count > 0 || m.opts.DryRun {
			continue
		}
		title := r.StrOr("title", "Duyuru")
		announcement := models.Announcement{
			Title: title, Slug: uniqueSlug(services.Slugify(title), r.ID()),
			Body:      r.First("announcement", "text"),
			Date:      r.TimeOr("date", m.svc.Now()),
			Published: r.Bool("published"), LegacyID: r.ID(),
		}
		if err := m.svc.DB.WithContext(ctx).Create(&announcement).Error; err != nil {
			continue
		}
		m.count("announcements", 1)
	}
	return nil
}

func (m *Migrator) importNetworkIssues(ctx context.Context) error {
	if !m.tableExists(ctx, "tblnetworkissues") {
		return nil
	}
	rows, err := m.fetch(ctx, "SELECT * FROM tblnetworkissues ORDER BY id")
	if err != nil {
		return err
	}
	for _, r := range rows {
		var count int64
		m.svc.DB.WithContext(ctx).Model(&models.NetworkIssue{}).
			Where("legacy_id = ?", r.ID()).Count(&count)
		if count > 0 || m.opts.DryRun {
			continue
		}
		issue := models.NetworkIssue{
			Title:       r.StrOr("title", "Bildirim"),
			Type:        strings.ToLower(r.StrOr("type", "outage")),
			Priority:    strings.ToLower(r.StrOr("priority", "medium")),
			Status:      strings.ToLower(r.StrOr("status", "reported")),
			StartDate:   r.TimeOr("startdate", m.svc.Now()),
			EndDate:     r.Time("enddate"),
			Description: r.Str("description"), LastUpdate: r.Str("lastupdate"),
			Public: true, LegacyID: r.ID(),
		}
		if err := m.svc.DB.WithContext(ctx).Create(&issue).Error; err != nil {
			continue
		}
		m.count("network_issues", 1)
	}
	return nil
}

func (m *Migrator) importAffiliates(ctx context.Context) error {
	if !m.tableExists(ctx, "tblaffiliates") {
		return nil
	}
	rows, err := m.fetch(ctx, "SELECT * FROM tblaffiliates ORDER BY id")
	if err != nil {
		return err
	}
	for _, r := range rows {
		if id, done := m.alreadyImported(ctx, "affiliates", r.ID()); done {
			m.remember("affiliate", r.ID(), id)
			continue
		}
		clientID := m.lookup(ctx, "client", r.Uint("clientid"))
		if clientID == 0 {
			continue
		}
		affiliate := models.Affiliate{
			ClientID: clientID,
			Code:     fmt.Sprintf("AFF%06d", r.ID()),
			Date:     r.TimeOr("date", m.svc.Now()),
			Visitors: r.Int("visitors"),
			Balance:  r.Money("balance"), Withdrawn: r.Money("withdrawn"),
			Active: true, CommissionType: "percentage",
			CommissionRate: m.defaultCommission(ctx),
			LegacyID:       r.ID(),
		}
		if err := m.insert(ctx, "affiliate", r.ID(), &affiliate, func() uint { return affiliate.ID }); err != nil {
			continue
		}
		m.count("affiliates", 1)

		// Attribute referred clients back to this affiliate.
		if !m.opts.DryRun && m.tableExists(ctx, "tblaffiliatesaccounts") {
			links, lErr := m.fetch(ctx,
				"SELECT * FROM tblaffiliatesaccounts WHERE affiliateid = ?", r.ID())
			if lErr == nil {
				for _, link := range links {
					serviceID := m.lookup(ctx, "service", link.Uint("relid"))
					if serviceID == 0 {
						continue
					}
					var service models.Service
					if err := m.svc.DB.WithContext(ctx).First(&service, serviceID).Error; err != nil {
						continue
					}
					m.svc.DB.WithContext(ctx).Model(&models.Client{}).
						Where("id = ?", service.ClientID).
						Update("affiliate_id", affiliate.ID)
					m.svc.DB.WithContext(ctx).Create(&models.AffiliateReferral{
						AffiliateID: affiliate.ID, ClientID: service.ClientID,
						ServiceID: serviceID, Status: "cleared",
					})
				}
			}
		}
	}

	if m.tableExists(ctx, "tblaffiliatespending") {
		pending, pErr := m.fetch(ctx, "SELECT * FROM tblaffiliatespending ORDER BY id")
		if pErr == nil {
			for _, r := range pending {
				affiliateID := m.lookup(ctx, "affiliate", r.Uint("affiliateid"))
				if affiliateID == 0 || m.opts.DryRun {
					continue
				}
				status := "pending"
				if r.Bool("cleared") {
					status = "cleared"
				}
				commission := models.AffiliateCommission{
					AffiliateID: affiliateID,
					ServiceID:   m.lookup(ctx, "service", r.Uint("relid")),
					Amount:      r.Money("amount"),
					Date:        r.TimeOr("date", m.svc.Now()),
					ClearDate:   r.TimeOr("clearingdate", m.svc.Now()),
					Status:      status, Description: "WHMCS'den aktarıldı",
					LegacyID: r.ID(),
				}
				var count int64
				m.svc.DB.WithContext(ctx).Model(&models.AffiliateCommission{}).
					Where("legacy_id = ?", r.ID()).Count(&count)
				if count > 0 {
					continue
				}
				if err := m.svc.DB.WithContext(ctx).Create(&commission).Error; err != nil {
					continue
				}
				m.count("affiliates", 1)
			}
		}
	}
	return nil
}

func (m *Migrator) defaultCommission(ctx context.Context) models.Money {
	raw := m.svc.Settings.GetOr(ctx, services.SetAffiliateCommission, "10")
	value, err := models.ParseMoney(raw)
	if err != nil {
		return models.NewMoney(10)
	}
	return value
}

func (m *Migrator) importEmailTemplates(ctx context.Context) error {
	if !m.tableExists(ctx, "tblemailtemplates") {
		return nil
	}
	rows, err := m.fetch(ctx, "SELECT * FROM tblemailtemplates ORDER BY id")
	if err != nil {
		return err
	}
	for _, r := range rows {
		// Only customised templates are worth importing; the stock ones are
		// already installed in Turkish by the seeder.
		if !r.Bool("custom") {
			continue
		}
		name := r.StrOr("name", "Şablon")
		slug := services.Slugify(name)

		var existing models.EmailTemplate
		if err := m.svc.DB.WithContext(ctx).Where("slug = ?", slug).First(&existing).Error; err == nil {
			slug = uniqueSlug(slug, r.ID())
		}
		if m.opts.DryRun {
			m.count("email_templates", 1)
			continue
		}

		tpl := models.EmailTemplate{
			Type: r.StrOr("type", "general"), Name: name, Slug: slug,
			Subject: r.Str("subject"),
			// WHMCS {$var} placeholders are rewritten when the template renders.
			Body:     r.First("message", "body"),
			FromName: r.Str("fromname"), FromEmail: r.Str("fromemail"),
			CopyTo: r.Str("copyto"), BlindCopyTo: r.Str("blindcopyto"),
			Disabled: r.Bool("disabled"), Custom: true,
			PlainText: r.Bool("plaintext"),
			Language:  r.StrOr("language", "tr"), LegacyID: r.ID(),
		}
		if err := m.svc.DB.WithContext(ctx).Create(&tpl).Error; err != nil {
			continue
		}
		m.count("email_templates", 1)
	}
	return nil
}

func (m *Migrator) importCustomFields(ctx context.Context) error {
	if !m.tableExists(ctx, "tblcustomfields") {
		return nil
	}
	fields, err := m.fetch(ctx, "SELECT * FROM tblcustomfields ORDER BY id")
	if err != nil {
		return err
	}
	fieldIDs := map[uint]uint{}
	for _, r := range fields {
		var existing models.CustomField
		if err := m.svc.DB.WithContext(ctx).
			Where("legacy_id = ?", r.ID()).First(&existing).Error; err == nil {
			fieldIDs[r.ID()] = existing.ID
			continue
		}
		relID := r.Uint("relid")
		if strings.EqualFold(r.Str("type"), "product") {
			relID = m.lookup(ctx, "product", relID)
		}
		field := models.CustomField{
			Type: strings.ToLower(r.StrOr("type", "client")), RelID: relID,
			FieldName:   r.StrOr("fieldname", "Alan"),
			FieldType:   strings.ToLower(r.StrOr("fieldtype", "text")),
			Description: r.Str("description"),
			Options:     models.StringList(r.List("fieldoptions")),
			Regexpr:     r.Str("regexpr"), AdminOnly: r.Bool("adminonly"),
			Required: r.Bool("required"), ShowOrder: r.Bool("showorder"),
			ShowInvoice: r.Bool("showinvoice"), SortOrder: r.Int("sortorder"),
			LegacyID: r.ID(),
		}
		if m.opts.DryRun {
			m.count("custom_fields", 1)
			continue
		}
		if err := m.svc.DB.WithContext(ctx).Create(&field).Error; err != nil {
			continue
		}
		fieldIDs[r.ID()] = field.ID
		m.count("custom_fields", 1)
	}

	if !m.tableExists(ctx, "tblcustomfieldsvalues") || m.opts.DryRun {
		return nil
	}
	return m.fetchPaged(ctx, "tblcustomfieldsvalues", "id", func(batch []row) error {
		for _, r := range batch {
			fieldID, ok := fieldIDs[r.Uint("fieldid")]
			if !ok {
				continue
			}
			value := models.CustomFieldValue{
				FieldID: fieldID, RelID: r.Uint("relid"), Value: r.Str("value"),
			}
			var count int64
			m.svc.DB.WithContext(ctx).Model(&models.CustomFieldValue{}).
				Where("field_id = ? AND rel_id = ?", value.FieldID, value.RelID).Count(&count)
			if count > 0 {
				continue
			}
			if err := m.svc.DB.WithContext(ctx).Create(&value).Error; err != nil {
				continue
			}
			m.count("custom_fields", 1)
		}
		return nil
	})
}

func (m *Migrator) importTodos(ctx context.Context) error {
	if m.tableExists(ctx, "tbltodolist") {
		rows, err := m.fetch(ctx, "SELECT * FROM tbltodolist ORDER BY id")
		if err == nil {
			for _, r := range rows {
				var count int64
				m.svc.DB.WithContext(ctx).Model(&models.Todo{}).
					Where("legacy_id = ?", r.ID()).Count(&count)
				if count > 0 {
					continue
				}
				if m.opts.DryRun {
					m.count("todos", 1)
					continue
				}
				todo := models.Todo{
					AdminID: m.lookup(ctx, "admin", r.Uint("adminid")),
					Title:   r.StrOr("title", "Görev"), Notes: r.Str("note"),
					Status:  mapTodoStatus(r.Str("status")),
					DueDate: r.Time("duedate"), Date: r.TimeOr("date", m.svc.Now()),
					LegacyID: r.ID(),
				}
				if err := m.svc.DB.WithContext(ctx).Create(&todo).Error; err != nil {
					continue
				}
				m.count("todos", 1)
			}
		}
	}

	if !m.tableExists(ctx, "tblcalendar") {
		return nil
	}
	rows, err := m.fetch(ctx, "SELECT * FROM tblcalendar ORDER BY id")
	if err != nil {
		return err
	}
	for _, r := range rows {
		var count int64
		m.svc.DB.WithContext(ctx).Model(&models.CalendarEvent{}).
			Where("legacy_id = ?", r.ID()).Count(&count)
		if count > 0 || m.opts.DryRun {
			continue
		}
		event := models.CalendarEvent{
			AdminID:     m.lookup(ctx, "admin", r.Uint("adminid")),
			Title:       r.StrOr("title", "Etkinlik"),
			Description: r.First("desc", "description"),
			Start:       r.TimeOr("start", m.svc.Now()),
			End:         r.TimeOr("end", m.svc.Now()),
			AllDay:      r.Bool("allday"), LegacyID: r.ID(),
		}
		if err := m.svc.DB.WithContext(ctx).Create(&event).Error; err != nil {
			continue
		}
		m.count("todos", 1)
	}
	return nil
}

func mapTodoStatus(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "in progress":
		return "in_progress"
	case "completed", "done":
		return "completed"
	case "postponed":
		return "postponed"
	default:
		return "new"
	}
}
