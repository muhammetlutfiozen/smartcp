package models

import "time"

// ServiceStatus enumerates the lifecycle states of a provisioned service.
type ServiceStatus string

// Service lifecycle states (WHMCS tblhosting.domainstatus).
const (
	SvcPending    ServiceStatus = "pending"
	SvcActive     ServiceStatus = "active"
	SvcSuspended  ServiceStatus = "suspended"
	SvcTerminated ServiceStatus = "terminated"
	SvcCancelled  ServiceStatus = "cancelled"
	SvcFraud      ServiceStatus = "fraud"
	SvcCompleted  ServiceStatus = "completed"
)

// Service is a provisioned product instance owned by a client (WHMCS tblhosting).
type Service struct {
	SoftBase
	ClientID  uint          `gorm:"index;not null" json:"client_id"`
	OrderID   uint          `gorm:"index" json:"order_id"`
	ProductID uint          `gorm:"index" json:"product_id"`
	ServerID  *uint         `gorm:"index" json:"server_id"`
	Domain    string        `gorm:"size:255;index" json:"domain"`
	Status    ServiceStatus `gorm:"size:24;index;default:pending" json:"status"`

	// Provisioning credentials. The password is stored encrypted at rest.
	Username    string `gorm:"size:120" json:"username"`
	PasswordEnc string `gorm:"size:512" json:"-"`
	DedicatedIP string `gorm:"size:45" json:"dedicated_ip"`
	AssignedIPs string `gorm:"type:text" json:"assigned_ips"`
	NS1         string `gorm:"size:255" json:"ns1"`
	NS2         string `gorm:"size:255" json:"ns2"`
	RemoteID    string `gorm:"size:190;index" json:"remote_id"` // id in the remote panel
	Notes       string `gorm:"type:text" json:"notes"`

	// Billing
	BillingCycle         BillingCycle `gorm:"size:24;default:monthly" json:"billing_cycle"`
	FirstPayment         Money        `gorm:"type:decimal(20,6);default:0" json:"first_payment"`
	Recurring            Money        `gorm:"type:decimal(20,6);default:0" json:"recurring_amount"`
	Currency             string       `gorm:"size:3" json:"currency"`
	CurrencyID           uint         `json:"currency_id"`
	PaymentMethod        string       `gorm:"size:64" json:"payment_method"`
	PromoID              *uint        `json:"promo_id"`
	SuspendReason        string       `gorm:"size:255" json:"suspend_reason"`
	OverrideSuspendUntil *time.Time   `json:"override_suspend_until"`
	OverrideAutoSuspend  bool         `json:"override_auto_suspend"`
	DoNotRenew           bool         `json:"do_not_renew"`

	// Dates
	RegDate         *time.Time `json:"reg_date"`
	NextDueDate     *time.Time `gorm:"index" json:"next_due_date"`
	NextInvoiceDate *time.Time `gorm:"index" json:"next_invoice_date"`
	TerminationDate *time.Time `json:"termination_date"`
	SuspendedAt     *time.Time `json:"suspended_at"`
	CompletedAt     *time.Time `json:"completed_at"`

	// Usage, refreshed by the usage cron task.
	DiskUsage    int64      `json:"disk_usage_mb"`
	DiskLimit    int64      `json:"disk_limit_mb"`
	BWUsage      int64      `json:"bw_usage_mb"`
	BWLimit      int64      `json:"bw_limit_mb"`
	LastUpdateAt *time.Time `json:"last_usage_update"`
	CustomFields JSONMap    `gorm:"type:text" json:"custom_fields"`
	LegacyID     uint       `gorm:"index" json:"legacy_id,omitempty"`

	Client  *Client               `gorm:"foreignKey:ClientID" json:"client,omitempty"`
	Product *Product              `gorm:"foreignKey:ProductID" json:"product,omitempty"`
	Server  *Server               `gorm:"foreignKey:ServerID" json:"server,omitempty"`
	Options []ServiceConfigOption `gorm:"foreignKey:ServiceID" json:"config_options,omitempty"`
	Addons  []ServiceAddon        `gorm:"foreignKey:ServiceID" json:"addons,omitempty"`
}

// TableName pins the table name.
func (Service) TableName() string { return "services" }

// Billable reports whether renewal invoices should be generated.
func (s Service) Billable() bool {
	return (s.Status == SvcActive || s.Status == SvcSuspended) &&
		s.BillingCycle.Recurring() && !s.DoNotRenew
}

// ServiceConfigOption records a chosen configurable option on a service.
type ServiceConfigOption struct {
	Base
	ServiceID uint   `gorm:"index;not null" json:"service_id"`
	OptionID  uint   `gorm:"index" json:"option_id"`
	ValueID   uint   `json:"value_id"`
	Quantity  int    `gorm:"default:1" json:"quantity"`
	TextValue string `gorm:"size:255" json:"text_value"`
	LegacyID  uint   `gorm:"index" json:"legacy_id,omitempty"`

	Option *ConfigOption      `gorm:"foreignKey:OptionID" json:"option,omitempty"`
	Value  *ConfigOptionValue `gorm:"foreignKey:ValueID" json:"value,omitempty"`
}

// TableName pins the table name.
func (ServiceConfigOption) TableName() string { return "service_config_options" }

// ServiceAddon is a purchased addon attached to a service (WHMCS tblhostingaddons).
type ServiceAddon struct {
	SoftBase
	ClientID        uint          `gorm:"index" json:"client_id"`
	ServiceID       uint          `gorm:"index" json:"service_id"`
	AddonID         uint          `gorm:"index" json:"addon_id"`
	OrderID         uint          `json:"order_id"`
	Name            string        `gorm:"size:190" json:"name"`
	Status          ServiceStatus `gorm:"size:24;default:pending" json:"status"`
	Setup           Money         `gorm:"type:decimal(20,6);default:0" json:"setup_fee"`
	Recurring       Money         `gorm:"type:decimal(20,6);default:0" json:"recurring_amount"`
	BillingCycle    BillingCycle  `gorm:"size:24;default:monthly" json:"billing_cycle"`
	RegDate         *time.Time    `json:"reg_date"`
	NextDueDate     *time.Time    `gorm:"index" json:"next_due_date"`
	NextInvoiceDate *time.Time    `json:"next_invoice_date"`
	TerminationDate *time.Time    `json:"termination_date"`
	Notes           string        `gorm:"type:text" json:"notes"`
	LegacyID        uint          `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (ServiceAddon) TableName() string { return "service_addons" }

// ServerGroup load balances provisioning across servers (WHMCS tblservergroups).
type ServerGroup struct {
	Base
	Name     string `gorm:"size:160;uniqueIndex" json:"name"`
	FillType string `gorm:"size:24;default:least_full" json:"fill_type"` // least_full|next_until_full|random
	LegacyID uint   `gorm:"index" json:"legacy_id,omitempty"`

	Servers []Server `gorm:"many2many:server_group_members" json:"servers,omitempty"`
}

// TableName pins the table name.
func (ServerGroup) TableName() string { return "server_groups" }

// Server is a provisioning target managed by a server module (WHMCS tblservers).
type Server struct {
	SoftBase
	Name        string  `gorm:"size:160" json:"name"`
	Hostname    string  `gorm:"size:255" json:"hostname"`
	IPAddress   string  `gorm:"size:45" json:"ip_address"`
	AssignedIPs string  `gorm:"type:text" json:"assigned_ips"`
	MonthlyCost Money   `gorm:"type:decimal(20,6);default:0" json:"monthly_cost"`
	Datacenter  string  `gorm:"size:120" json:"datacenter"`
	NOC         string  `gorm:"size:255" json:"noc_url"`
	StatusURL   string  `gorm:"size:255" json:"status_url"`
	Module      string  `gorm:"size:64;index" json:"module"`
	Username    string  `gorm:"size:120" json:"username"`
	PasswordEnc string  `gorm:"size:512" json:"-"`
	AccessHash  string  `gorm:"type:text" json:"-"` // API token / key, encrypted
	Port        int     `json:"port"`
	Secure      bool    `gorm:"default:true" json:"secure"`
	Active      bool    `gorm:"default:true" json:"active"`
	Disabled    bool    `json:"disabled"`
	MaxAccounts int     `json:"max_accounts"`
	NS1Prefix   string  `gorm:"size:64" json:"ns1_prefix"`
	NS2Prefix   string  `gorm:"size:64" json:"ns2_prefix"`
	NS1         string  `gorm:"size:255" json:"ns1"`
	NS2         string  `gorm:"size:255" json:"ns2"`
	NS3         string  `gorm:"size:255" json:"ns3"`
	NS4         string  `gorm:"size:255" json:"ns4"`
	Settings    JSONMap `gorm:"type:text" json:"settings"`
	// Health, refreshed by the server status cron task.
	LastCheckAt    *time.Time `json:"last_check_at"`
	Reachable      bool       `json:"reachable"`
	StatusMsg      string     `gorm:"size:255" json:"status_message"`
	LoadAvg        string     `gorm:"size:64" json:"load_average"`
	DiskUsedPct    int        `json:"disk_used_pct"`
	ActiveAccounts int        `json:"active_accounts"`
	LegacyID       uint       `gorm:"index" json:"legacy_id,omitempty"`

	Groups []ServerGroup `gorm:"many2many:server_group_members" json:"groups,omitempty"`
}

// TableName pins the table name.
func (Server) TableName() string { return "servers" }

// Full reports whether the server has reached its account cap.
func (s Server) Full() bool { return s.MaxAccounts > 0 && s.ActiveAccounts >= s.MaxAccounts }

// CancellationRequest records a client's request to cancel a service.
type CancellationRequest struct {
	Base
	ClientID  uint       `gorm:"index" json:"client_id"`
	ServiceID uint       `gorm:"index" json:"service_id"`
	Reason    string     `gorm:"type:text" json:"reason"`
	Type      string     `gorm:"size:24;default:end_of_billing" json:"type"` // immediate|end_of_billing
	Status    string     `gorm:"size:24;default:pending" json:"status"`      // pending|completed|cancelled
	HandledAt *time.Time `json:"handled_at"`
	LegacyID  uint       `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (CancellationRequest) TableName() string { return "cancellation_requests" }
