package models

import "time"

// Setting is a key/value configuration entry (WHMCS tblconfiguration).
type Setting struct {
	Base
	Group     string `gorm:"size:64;index:idx_setting_key,unique" json:"group"`
	Key       string `gorm:"size:120;index:idx_setting_key,unique" json:"key"`
	Value     string `gorm:"type:text" json:"value"`
	Type      string `gorm:"size:24;default:string" json:"type"` // string|int|bool|json|encrypted
	Encrypted bool   `json:"encrypted"`
}

// TableName pins the table name.
func (Setting) TableName() string { return "settings" }

// LandingBlock is one repeatable item on the public marketing page: a feature
// card, an FAQ entry, a testimonial or a headline figure. Single-value copy
// lives in settings; anything the operator adds and reorders lives here.
type LandingBlock struct {
	Base
	Kind      string `gorm:"size:32;index" json:"kind"` // feature|faq|testimonial|stat
	Title     string `gorm:"size:255" json:"title"`
	Body      string `gorm:"type:text" json:"body"`
	Icon      string `gorm:"size:64" json:"icon"`  // lucide icon name
	Meta      string `gorm:"size:255" json:"meta"` // author, role, figure suffix…
	Link      string `gorm:"size:512" json:"link"`
	SortOrder int    `json:"sort_order"`
	Visible   bool   `gorm:"default:true" json:"visible"`
}

// TableName pins the table name.
func (LandingBlock) TableName() string { return "landing_blocks" }

// EmailTemplate is a customisable outbound message (WHMCS tblemailtemplates).
type EmailTemplate struct {
	Base
	Type        string     `gorm:"size:32;index" json:"type"` // general|product|domain|support|invoice|affiliate|admin
	Name        string     `gorm:"size:190;index" json:"name"`
	Slug        string     `gorm:"size:190;uniqueIndex" json:"slug"`
	Subject     string     `gorm:"size:255" json:"subject"`
	Body        string     `gorm:"type:text" json:"body"`
	Language    string     `gorm:"size:8;default:tr" json:"language"`
	FromName    string     `gorm:"size:120" json:"from_name"`
	FromEmail   string     `gorm:"size:190" json:"from_email"`
	CopyTo      string     `gorm:"size:255" json:"copy_to"`
	BlindCopyTo string     `gorm:"size:255" json:"blind_copy_to"`
	Disabled    bool       `json:"disabled"`
	Custom      bool       `json:"custom"`
	PlainText   bool       `json:"plain_text"`
	Attachments StringList `gorm:"type:text" json:"attachments"`
	LegacyID    uint       `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (EmailTemplate) TableName() string { return "email_templates" }

// EmailLog records every message the platform sent (WHMCS tblemails).
type EmailLog struct {
	Base
	ClientID uint      `gorm:"index" json:"client_id"`
	Subject  string    `gorm:"size:255" json:"subject"`
	Body     string    `gorm:"type:text" json:"body"`
	To       string    `gorm:"size:512" json:"to"`
	CC       string    `gorm:"size:512" json:"cc"`
	BCC      string    `gorm:"size:512" json:"bcc"`
	Date     time.Time `gorm:"index" json:"date"`
	Status   string    `gorm:"size:24;default:sent" json:"status"` // sent|failed|queued
	Error    string    `gorm:"size:512" json:"error"`
	Template string    `gorm:"size:190" json:"template"`
	LegacyID uint      `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (EmailLog) TableName() string { return "email_logs" }

// CustomField is an admin defined extra field (WHMCS tblcustomfields).
type CustomField struct {
	Base
	Type        string     `gorm:"size:24;index" json:"type"` // client|product|domain|support|order
	RelID       uint       `gorm:"index" json:"rel_id"`       // product id / department id, 0 = all
	FieldName   string     `gorm:"size:190" json:"field_name"`
	FieldType   string     `gorm:"size:24;default:text" json:"field_type"` // text|password|dropdown|tickbox|textarea|link|date
	Description string     `gorm:"size:255" json:"description"`
	Options     StringList `gorm:"type:text" json:"options"`
	Regexpr     string     `gorm:"size:255" json:"validation_regex"`
	AdminOnly   bool       `json:"admin_only"`
	Required    bool       `json:"required"`
	ShowOrder   bool       `json:"show_on_order"`
	ShowInvoice bool       `json:"show_on_invoice"`
	SortOrder   int        `json:"sort_order"`
	LegacyID    uint       `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (CustomField) TableName() string { return "custom_fields" }

// CustomFieldValue stores one custom field's value for one record.
type CustomFieldValue struct {
	Base
	FieldID uint   `gorm:"index:idx_cfv,unique" json:"field_id"`
	RelID   uint   `gorm:"index:idx_cfv,unique" json:"rel_id"`
	Value   string `gorm:"type:text" json:"value"`
}

// TableName pins the table name.
func (CustomFieldValue) TableName() string { return "custom_field_values" }

// ActivityLog is the system audit trail (WHMCS tblactivitylog).
type ActivityLog struct {
	Base
	Date        time.Time `gorm:"index" json:"date"`
	Description string    `gorm:"type:text" json:"description"`
	ClientID    uint      `gorm:"index" json:"client_id"`
	AdminID     uint      `gorm:"index" json:"admin_id"`
	Actor       string    `gorm:"size:120" json:"actor"`
	Action      string    `gorm:"size:64;index" json:"action"`
	Entity      string    `gorm:"size:64;index" json:"entity"`
	EntityID    uint      `gorm:"index" json:"entity_id"`
	IPAddress   string    `gorm:"size:45" json:"ip_address"`
	UserAgent   string    `gorm:"size:512" json:"user_agent"`
	Changes     JSONMap   `gorm:"type:text" json:"changes"`
	LegacyID    uint      `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (ActivityLog) TableName() string { return "activity_logs" }

// ModuleLog captures every remote module call for debugging (WHMCS tblmodulelog).
type ModuleLog struct {
	Base
	Date       time.Time `gorm:"index" json:"date"`
	Module     string    `gorm:"size:64;index" json:"module"`
	Action     string    `gorm:"size:64" json:"action"`
	Request    string    `gorm:"type:text" json:"request"`
	Response   string    `gorm:"type:text" json:"response"`
	Success    bool      `json:"success"`
	DurationMS int64     `json:"duration_ms"`
	RelType    string    `gorm:"size:32" json:"rel_type"`
	RelID      uint      `gorm:"index" json:"rel_id"`
}

// TableName pins the table name.
func (ModuleLog) TableName() string { return "module_logs" }

// ModuleQueue holds provisioning calls that failed and await retry
// (WHMCS tblmodulequeue).
type ModuleQueue struct {
	Base
	ServiceID   uint       `gorm:"index" json:"service_id"`
	ServiceType string     `gorm:"size:24" json:"service_type"` // service|addon|domain
	Module      string     `gorm:"size:64" json:"module"`
	Action      string     `gorm:"size:64" json:"action"`
	Payload     JSONMap    `gorm:"type:text" json:"payload"`
	LastAttempt *time.Time `json:"last_attempt"`
	NextAttempt *time.Time `gorm:"index" json:"next_attempt"`
	Attempts    int        `json:"attempts"`
	LastError   string     `gorm:"type:text" json:"last_error"`
	Completed   bool       `gorm:"index" json:"completed"`
}

// TableName pins the table name.
func (ModuleQueue) TableName() string { return "module_queue" }

// AddonModule is an installed addon module and its activation state
// (WHMCS tblmodulesettings for addons).
type AddonModule struct {
	Base
	Module      string     `gorm:"size:64;uniqueIndex" json:"module"`
	Name        string     `gorm:"size:160" json:"name"`
	Version     string     `gorm:"size:32" json:"version"`
	Active      bool       `json:"active"`
	Settings    JSONMap    `gorm:"type:text" json:"settings"`
	AccessRoles StringList `gorm:"type:text" json:"access_roles"`
}

// TableName pins the table name.
func (AddonModule) TableName() string { return "addon_modules" }

// NotificationRule sends events to external channels (WHMCS notification rules).
type NotificationRule struct {
	Base
	Name       string     `gorm:"size:190" json:"name"`
	EventType  string     `gorm:"size:64;index" json:"event_type"`
	Conditions JSONMap    `gorm:"type:text" json:"conditions"`
	Provider   string     `gorm:"size:64" json:"provider"` // email|slack|telegram|discord|sms|webhook
	Settings   JSONMap    `gorm:"type:text" json:"settings"`
	Recipients StringList `gorm:"type:text" json:"recipients"`
	Active     bool       `gorm:"default:true" json:"active"`
}

// TableName pins the table name.
func (NotificationRule) TableName() string { return "notification_rules" }

// Notification is an in-app message for a staff member or client.
type Notification struct {
	Base
	AdminID  uint       `gorm:"index" json:"admin_id"`
	ClientID uint       `gorm:"index" json:"client_id"`
	Title    string     `gorm:"size:255" json:"title"`
	Message  string     `gorm:"type:text" json:"message"`
	Level    string     `gorm:"size:16;default:info" json:"level"` // info|success|warning|error
	Link     string     `gorm:"size:512" json:"link"`
	ReadAt   *time.Time `json:"read_at"`
}

// TableName pins the table name.
func (Notification) TableName() string { return "notifications" }

// Todo is a staff task (WHMCS tbltodolist).
type Todo struct {
	Base
	AdminID  uint       `gorm:"index" json:"admin_id"`
	Title    string     `gorm:"size:255" json:"title"`
	Notes    string     `gorm:"type:text" json:"notes"`
	Status   string     `gorm:"size:24;default:new" json:"status"` // new|in_progress|completed|postponed
	Priority string     `gorm:"size:16;default:medium" json:"priority"`
	DueDate  *time.Time `json:"due_date"`
	Date     time.Time  `json:"date"`
	LegacyID uint       `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (Todo) TableName() string { return "todos" }

// CalendarEvent is an entry on the staff calendar (WHMCS tblcalendar).
type CalendarEvent struct {
	Base
	AdminID     uint      `gorm:"index" json:"admin_id"`
	Title       string    `gorm:"size:255" json:"title"`
	Description string    `gorm:"type:text" json:"description"`
	Start       time.Time `gorm:"index" json:"start"`
	End         time.Time `json:"end"`
	AllDay      bool      `json:"all_day"`
	Colour      string    `gorm:"size:16" json:"colour"`
	LegacyID    uint      `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (CalendarEvent) TableName() string { return "calendar_events" }

// Attachment is an uploaded file linked to a record.
type Attachment struct {
	Base
	RelType    string `gorm:"size:32;index" json:"rel_type"` // ticket_reply|ticket|client|invoice
	RelID      uint   `gorm:"index" json:"rel_id"`
	Filename   string `gorm:"size:255" json:"filename"`
	StoredName string `gorm:"size:255" json:"stored_name"`
	MimeType   string `gorm:"size:120" json:"mime_type"`
	Size       int64  `json:"size"`
	UploadedBy string `gorm:"size:64" json:"uploaded_by"`
	Checksum   string `gorm:"size:64" json:"checksum"`
}

// TableName pins the table name.
func (Attachment) TableName() string { return "attachments" }

// CronTaskRun records the outcome of one automation task execution.
type CronTaskRun struct {
	Base
	Task       string     `gorm:"size:120;index" json:"task"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
	Success    bool       `json:"success"`
	Output     string     `gorm:"type:text" json:"output"`
	Error      string     `gorm:"type:text" json:"error"`
	DurationMS int64      `json:"duration_ms"`
	Processed  int        `json:"processed"`
}

// TableName pins the table name.
func (CronTaskRun) TableName() string { return "cron_task_runs" }

// LoginAttempt records authentication attempts for lockout and audit.
type LoginAttempt struct {
	Base
	Identity  string    `gorm:"size:190;index" json:"identity"`
	Scope     string    `gorm:"size:16;index" json:"scope"` // client|admin
	IPAddress string    `gorm:"size:45;index" json:"ip_address"`
	Success   bool      `json:"success"`
	Reason    string    `gorm:"size:120" json:"reason"`
	UserAgent string    `gorm:"size:512" json:"user_agent"`
	Date      time.Time `gorm:"index" json:"date"`
}

// TableName pins the table name.
func (LoginAttempt) TableName() string { return "login_attempts" }

// RefreshToken is a persisted, revocable refresh credential.
type RefreshToken struct {
	Base
	TokenHash string     `gorm:"size:64;uniqueIndex" json:"-"`
	Scope     string     `gorm:"size:16;index" json:"scope"` // client|admin
	SubjectID uint       `gorm:"index" json:"subject_id"`
	ExpiresAt time.Time  `gorm:"index" json:"expires_at"`
	RevokedAt *time.Time `json:"revoked_at"`
	IPAddress string     `gorm:"size:45" json:"ip_address"`
	UserAgent string     `gorm:"size:512" json:"user_agent"`
}

// TableName pins the table name.
func (RefreshToken) TableName() string { return "refresh_tokens" }

// Active reports whether the refresh token may still be exchanged.
func (t RefreshToken) Active() bool {
	return t.RevokedAt == nil && t.ExpiresAt.After(time.Now())
}

// IPBan blocks an address from the client area and order form.
type IPBan struct {
	Base
	IPAddress string     `gorm:"size:45;uniqueIndex" json:"ip_address"`
	Reason    string     `gorm:"size:255" json:"reason"`
	ExpiresAt *time.Time `json:"expires_at"`
	AdminID   uint       `json:"admin_id"`
	LegacyID  uint       `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (IPBan) TableName() string { return "ip_bans" }

// MigrationRun records a WHMCS import execution and its counters.
type MigrationRun struct {
	Base
	Source     string     `gorm:"size:64" json:"source"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
	Status     string     `gorm:"size:24;default:running" json:"status"`
	DryRun     bool       `json:"dry_run"`
	Counters   JSONMap    `gorm:"type:text" json:"counters"`
	Warnings   string     `gorm:"type:text" json:"warnings"`
	Error      string     `gorm:"type:text" json:"error"`
}

// TableName pins the table name.
func (MigrationRun) TableName() string { return "migration_runs" }

// AddonRecord is one document belonging to an addon module. Addons persist
// their data here instead of creating their own tables, so installing or
// removing one never changes the schema.
type AddonRecord struct {
	Base
	Module     string  `gorm:"size:64;index:idx_addon_record,unique" json:"module"`
	Collection string  `gorm:"size:64;index:idx_addon_record,unique" json:"collection"`
	Key        string  `gorm:"size:190;index:idx_addon_record,unique" json:"key"`
	Data       JSONMap `gorm:"type:text" json:"data"`
}

// TableName pins the table name.
func (AddonRecord) TableName() string { return "addon_records" }

// GatewayLog records every callback a payment gateway sends, successful or
// not (WHMCS tblgatewaylog). When a payment goes missing, this is where the
// operator looks first.
type GatewayLog struct {
	Base
	Gateway    string    `gorm:"size:64;index" json:"gateway"`
	Event      string    `gorm:"size:64" json:"event"`
	InvoiceID  uint      `gorm:"index" json:"invoice_id"`
	Reference  string    `gorm:"size:190" json:"reference"`
	Amount     string    `gorm:"size:32" json:"amount"`
	Status     string    `gorm:"size:32;index" json:"status"` // success|failed|ignored
	Message    string    `gorm:"size:512" json:"message"`
	Payload    string    `gorm:"type:text" json:"payload"`
	IPAddress  string    `gorm:"size:45" json:"ip_address"`
	ReceivedAt time.Time `gorm:"index" json:"received_at"`
}

// TableName pins the table name.
func (GatewayLog) TableName() string { return "gateway_logs" }

// Dispute is a chargeback or payment dispute raised at the gateway. It is
// opened by the webhook and closed by staff once the case is resolved.
type Dispute struct {
	Base
	Gateway       string     `gorm:"size:64" json:"gateway"`
	InvoiceID     uint       `gorm:"index" json:"invoice_id"`
	ClientID      uint       `gorm:"index" json:"client_id"`
	TransactionID string     `gorm:"size:190" json:"transaction_id"`
	Amount        Money      `gorm:"type:decimal(20,6);default:0" json:"amount"`
	Currency      string     `gorm:"size:3" json:"currency"`
	Reason        string     `gorm:"size:255" json:"reason"`
	Status        string     `gorm:"size:24;index;default:open" json:"status"` // open|won|lost|withdrawn
	Notes         string     `gorm:"type:text" json:"notes"`
	OpenedAt      time.Time  `json:"opened_at"`
	ResolvedAt    *time.Time `json:"resolved_at"`
	Invoice       *Invoice   `gorm:"foreignKey:InvoiceID" json:"invoice,omitempty"`
	Client        *Client    `gorm:"foreignKey:ClientID" json:"client,omitempty"`
}

// TableName pins the table name.
func (Dispute) TableName() string { return "disputes" }

// TrackedLink is a short redirect whose clicks are counted (WHMCS Link
// Tracking), for measuring campaigns and partner links.
type TrackedLink struct {
	Base
	Name      string     `gorm:"size:190" json:"name"`
	Slug      string     `gorm:"size:64;uniqueIndex" json:"slug"`
	TargetURL string     `gorm:"size:1024" json:"target_url"`
	Clicks    int        `json:"clicks"`
	LastClick *time.Time `json:"last_click"`
	Active    bool       `gorm:"default:true" json:"active"`
}

// TableName pins the table name.
func (TrackedLink) TableName() string { return "tracked_links" }

// ListEntry is one row of a simple administrative list: banned e-mail
// domains, security questions, ticket spam filters. One table serves them
// all; Kind tells them apart.
type ListEntry struct {
	Base
	Kind      string `gorm:"size:32;index" json:"kind"`
	Value     string `gorm:"size:255" json:"value"`
	Label     string `gorm:"size:255" json:"label"`
	Notes     string `gorm:"size:512" json:"notes"`
	Active    bool   `gorm:"default:true" json:"active"`
	SortOrder int    `json:"sort_order"`
}

// TableName pins the table name.
func (ListEntry) TableName() string { return "list_entries" }

// TicketFeedback is the rating a customer gives a closed ticket.
type TicketFeedback struct {
	Base
	TicketID uint      `gorm:"uniqueIndex" json:"ticket_id"`
	ClientID uint      `gorm:"index" json:"client_id"`
	AdminID  uint      `gorm:"index" json:"admin_id"` // who answered most
	Rating   int       `json:"rating"`                // 1..5
	Comment  string    `gorm:"type:text" json:"comment"`
	Date     time.Time `json:"date"`
	Ticket   *Ticket   `gorm:"foreignKey:TicketID" json:"ticket,omitempty"`
}

// TableName pins the table name.
func (TicketFeedback) TableName() string { return "ticket_feedback" }
