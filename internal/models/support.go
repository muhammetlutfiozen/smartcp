package models

import "time"

// TicketStatus enumerates the workflow states of a support ticket.
type TicketStatus string

// Built-in ticket statuses (WHMCS tbltickets.status).
const (
	TicketOpen          TicketStatus = "open"
	TicketAnswered      TicketStatus = "answered"
	TicketCustomerReply TicketStatus = "customer_reply"
	TicketOnHold        TicketStatus = "on_hold"
	TicketInProgress    TicketStatus = "in_progress"
	TicketClosed        TicketStatus = "closed"
)

// TicketPriority enumerates ticket urgency.
type TicketPriority string

// Ticket priorities.
const (
	PriorityLow    TicketPriority = "low"
	PriorityMedium TicketPriority = "medium"
	PriorityHigh   TicketPriority = "high"
)

// TicketDepartment routes tickets to a staff group (WHMCS tblticketdepartments).
type TicketDepartment struct {
	Base
	Name            string `gorm:"size:160" json:"name"`
	Description     string `gorm:"type:text" json:"description"`
	Email           string `gorm:"size:190" json:"email"`
	Hidden          bool   `json:"hidden"`
	ClientsOnly     bool   `json:"clients_only"`
	PipeReplies     bool   `json:"pipe_replies"`
	NoAutoResponder bool   `json:"no_auto_responder"`
	SortOrder       int    `json:"sort_order"`
	FeedbackRequest bool   `json:"feedback_request"`
	// IMAP polling settings for e-mail piping.
	IMAPHost    string `gorm:"size:190" json:"imap_host"`
	IMAPPort    int    `json:"imap_port"`
	IMAPUser    string `gorm:"size:190" json:"imap_user"`
	IMAPPassEnc string `gorm:"size:512" json:"-"`
	IMAPSSL     bool   `json:"imap_ssl"`
	AutoClose   int    `json:"auto_close_days"`
	LegacyID    uint   `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (TicketDepartment) TableName() string { return "ticket_departments" }

// Ticket is a support conversation (WHMCS tbltickets).
type Ticket struct {
	SoftBase
	Number          string         `gorm:"size:24;uniqueIndex" json:"number"`
	DepartmentID    uint           `gorm:"index" json:"department_id"`
	ClientID        *uint          `gorm:"index" json:"client_id"`
	ContactID       uint           `json:"contact_id"`
	ServiceID       uint           `json:"service_id"`
	DomainID        uint           `json:"domain_id"`
	AssignedTo      *uint          `gorm:"index" json:"assigned_to"`
	Name            string         `gorm:"size:190" json:"name"` // for guest tickets
	Email           string         `gorm:"size:190" json:"email"`
	CC              string         `gorm:"size:512" json:"cc"`
	Subject         string         `gorm:"size:255" json:"subject"`
	Message         string         `gorm:"type:text" json:"message"`
	Status          TicketStatus   `gorm:"size:32;index;default:open" json:"status"`
	Priority        TicketPriority `gorm:"size:16;default:medium" json:"priority"`
	Flag            uint           `json:"flag"` // admin id the ticket is flagged for
	LastReply       time.Time      `gorm:"index" json:"last_reply"`
	LastReplier     string         `gorm:"size:24" json:"last_replier"` // client|staff
	ClosedAt        *time.Time     `json:"closed_at"`
	Rating          int            `json:"rating"`
	Feedback        string         `gorm:"type:text" json:"feedback"`
	Merged          uint           `json:"merged_into"`
	EscalatedAt     *time.Time     `json:"escalated_at"`
	EscalationLevel int            `json:"escalation_level"`
	IPAddress       string         `gorm:"size:45" json:"ip_address"`
	CustomFields    JSONMap        `gorm:"type:text" json:"custom_fields"`
	LegacyID        uint           `gorm:"index" json:"legacy_id,omitempty"`

	Department *TicketDepartment `gorm:"foreignKey:DepartmentID" json:"department,omitempty"`
	Client     *Client           `gorm:"foreignKey:ClientID" json:"client,omitempty"`
	Assignee   *Admin            `gorm:"foreignKey:AssignedTo" json:"assignee,omitempty"`
	Replies    []TicketReply     `gorm:"foreignKey:TicketID" json:"replies,omitempty"`

	// Attachments is filled on read; files live in their own table keyed by
	// (rel_type, rel_id).
	Attachments []Attachment `gorm:"-" json:"attachments,omitempty"`
}

// TableName pins the table name.
func (Ticket) TableName() string { return "tickets" }

// Open reports whether the ticket still needs attention.
func (t Ticket) Open() bool { return t.Status != TicketClosed }

// TicketReply is a message in a ticket thread (WHMCS tblticketreplies).
type TicketReply struct {
	Base
	TicketID  uint      `gorm:"index;not null" json:"ticket_id"`
	ClientID  *uint     `json:"client_id"`
	ContactID uint      `json:"contact_id"`
	AdminID   *uint     `json:"admin_id"`
	Name      string    `gorm:"size:190" json:"name"`
	Email     string    `gorm:"size:190" json:"email"`
	Message   string    `gorm:"type:text" json:"message"`
	Date      time.Time `gorm:"index" json:"date"`
	Rating    int       `json:"rating"`
	IPAddress string    `gorm:"size:45" json:"ip_address"`
	// Internal replies are never shown to the client.
	Internal bool `json:"internal"`
	LegacyID uint `gorm:"index" json:"legacy_id,omitempty"`

	Attachments []Attachment `gorm:"-" json:"attachments,omitempty"`
}

// TableName pins the table name.
func (TicketReply) TableName() string { return "ticket_replies" }

// TicketNote is a staff-only note attached to a ticket (WHMCS tblticketnotes).
type TicketNote struct {
	Base
	TicketID uint      `gorm:"index" json:"ticket_id"`
	AdminID  uint      `json:"admin_id"`
	Message  string    `gorm:"type:text" json:"message"`
	Date     time.Time `json:"date"`
	LegacyID uint      `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (TicketNote) TableName() string { return "ticket_notes" }

// PredefinedReplyCategory groups canned replies.
type PredefinedReplyCategory struct {
	Base
	Name     string `gorm:"size:160" json:"name"`
	ParentID uint   `json:"parent_id"`
	LegacyID uint   `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (PredefinedReplyCategory) TableName() string { return "predefined_reply_categories" }

// PredefinedReply is a canned staff response (WHMCS tblticketpredefinedreplies).
type PredefinedReply struct {
	Base
	CategoryID uint   `gorm:"index" json:"category_id"`
	Name       string `gorm:"size:190" json:"name"`
	Reply      string `gorm:"type:text" json:"reply"`
	SortOrder  int    `json:"sort_order"`
	LegacyID   uint   `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (PredefinedReply) TableName() string { return "predefined_replies" }

// TicketEscalationRule automatically escalates stale tickets.
type TicketEscalationRule struct {
	Base
	Name          string     `gorm:"size:160" json:"name"`
	Departments   StringList `gorm:"type:text" json:"departments"`
	Statuses      StringList `gorm:"type:text" json:"statuses"`
	Priorities    StringList `gorm:"type:text" json:"priorities"`
	IntervalMins  int        `json:"interval_minutes"`
	NewDepartment uint       `json:"new_department_id"`
	NewStatus     string     `gorm:"size:32" json:"new_status"`
	NewPriority   string     `gorm:"size:16" json:"new_priority"`
	AssignTo      uint       `json:"assign_to_admin_id"`
	NotifyAdmins  StringList `gorm:"type:text" json:"notify_admins"`
	ReplyID       uint       `json:"predefined_reply_id"`
	Active        bool       `gorm:"default:true" json:"active"`
	LegacyID      uint       `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (TicketEscalationRule) TableName() string { return "ticket_escalation_rules" }

// KBCategory groups knowledgebase articles (WHMCS tblknowledgebasecats).
type KBCategory struct {
	Base
	ParentID    uint   `json:"parent_id"`
	Name        string `gorm:"size:190" json:"name"`
	Slug        string `gorm:"size:190;uniqueIndex" json:"slug"`
	Description string `gorm:"type:text" json:"description"`
	Hidden      bool   `json:"hidden"`
	SortOrder   int    `json:"sort_order"`
	LegacyID    uint   `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (KBCategory) TableName() string { return "kb_categories" }

// KBArticle is a knowledgebase entry (WHMCS tblknowledgebase).
type KBArticle struct {
	Base
	Title      string     `gorm:"size:255" json:"title"`
	Slug       string     `gorm:"size:255;uniqueIndex" json:"slug"`
	Text       string     `gorm:"type:text" json:"text"`
	Categories StringList `gorm:"column:category_ids;type:text" json:"category_ids"`
	Views      int        `json:"views"`
	Useful     int        `json:"useful"`
	NotUseful  int        `json:"not_useful"`
	Private    bool       `json:"private"`
	Published  bool       `gorm:"default:true" json:"published"`
	Tags       StringList `gorm:"type:text" json:"tags"`
	SortOrder  int        `gorm:"column:sort_order" json:"sort_order"`
	LegacyID   uint       `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (KBArticle) TableName() string { return "kb_articles" }

// DownloadCategory groups client downloads (WHMCS tbldownloadcats).
type DownloadCategory struct {
	Base
	ParentID    uint   `json:"parent_id"`
	Name        string `gorm:"size:190" json:"name"`
	Slug        string `gorm:"size:190;uniqueIndex" json:"slug"`
	Description string `gorm:"type:text" json:"description"`
	Hidden      bool   `json:"hidden"`
	LegacyID    uint   `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (DownloadCategory) TableName() string { return "download_categories" }

// Download is a downloadable file offered to clients (WHMCS tbldownloads).
type Download struct {
	Base
	CategoryID  uint       `gorm:"index" json:"category_id"`
	Title       string     `gorm:"size:255" json:"title"`
	Description string     `gorm:"type:text" json:"description"`
	Type        string     `gorm:"size:16;default:file" json:"type"` // file|link
	Location    string     `gorm:"size:512" json:"location"`
	Size        int64      `json:"size"`
	Hidden      bool       `json:"hidden"`
	ClientsOnly bool       `json:"clients_only"`
	ProductIDs  StringList `gorm:"type:text" json:"product_ids"`
	Downloads   int        `json:"download_count"`
	LegacyID    uint       `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (Download) TableName() string { return "downloads" }

// Announcement is a published news item (WHMCS tblannouncements).
type Announcement struct {
	Base
	Title     string    `gorm:"size:255" json:"title"`
	Slug      string    `gorm:"size:255;uniqueIndex" json:"slug"`
	Body      string    `gorm:"type:text" json:"body"`
	Date      time.Time `gorm:"index" json:"date"`
	Published bool      `gorm:"default:true" json:"published"`
	LegacyID  uint      `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (Announcement) TableName() string { return "announcements" }

// NetworkIssue is a scheduled or ongoing incident (WHMCS tblnetworkissues).
type NetworkIssue struct {
	Base
	Title           string     `gorm:"size:255" json:"title"`
	Type            string     `gorm:"size:24;default:outage" json:"type"` // outage|scheduled|degraded
	Priority        string     `gorm:"size:16;default:medium" json:"priority"`
	Status          string     `gorm:"size:24;default:reported" json:"status"` // reported|investigating|in_progress|resolved
	StartDate       time.Time  `json:"start_date"`
	EndDate         *time.Time `json:"end_date"`
	AffectedServers StringList `gorm:"type:text" json:"affected_servers"`
	Description     string     `gorm:"type:text" json:"description"`
	LastUpdate      string     `gorm:"type:text" json:"last_update"`
	Public          bool       `gorm:"default:true" json:"public"`
	LegacyID        uint       `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (NetworkIssue) TableName() string { return "network_issues" }
