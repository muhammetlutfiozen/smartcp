package models

import "time"

// ClientStatus enumerates account states.
type ClientStatus string

// Client account states.
const (
	ClientActive   ClientStatus = "active"
	ClientInactive ClientStatus = "inactive"
	ClientClosed   ClientStatus = "closed"
)

// Client is a billable customer account (WHMCS tblclients).
type Client struct {
	SoftBase
	UserID             uint         `gorm:"index" json:"user_id"` // owning login
	ClientNumber       string       `gorm:"size:32;uniqueIndex" json:"client_number"`
	FirstName          string       `gorm:"size:120" json:"first_name"`
	LastName           string       `gorm:"size:120" json:"last_name"`
	CompanyName        string       `gorm:"size:180" json:"company_name"`
	Email              string       `gorm:"size:190;index" json:"email"`
	Address1           string       `gorm:"size:190" json:"address1"`
	Address2           string       `gorm:"size:190" json:"address2"`
	City               string       `gorm:"size:120" json:"city"`
	State              string       `gorm:"size:120" json:"state"`
	PostCode           string       `gorm:"size:32" json:"postcode"`
	Country            string       `gorm:"size:2;index" json:"country"`
	PhoneNumber        string       `gorm:"size:40" json:"phone_number"`
	TaxID              string       `gorm:"size:64" json:"tax_id"`      // VKN / TCKN / VAT
	TaxOffice          string       `gorm:"size:120" json:"tax_office"` // vergi dairesi
	IsCompany          bool         `json:"is_company"`
	EInvoiceUser       bool         `json:"einvoice_user"` // e-Fatura mükellefi
	Currency           string       `gorm:"size:3;default:TRY" json:"currency"`
	CurrencyID         uint         `json:"currency_id"`
	Credit             Money        `gorm:"type:decimal(20,6);default:0" json:"credit"`
	Status             ClientStatus `gorm:"size:16;index;default:active" json:"status"`
	GroupID            *uint        `gorm:"index" json:"group_id"`
	Notes              string       `gorm:"type:text" json:"notes"`
	Language           string       `gorm:"size:8;default:tr" json:"language"`
	LateFeeExempt      bool         `json:"late_fee_exempt"`
	OverrideDueNotices bool         `json:"override_due_notices"`
	SeparateInvoices   bool         `json:"separate_invoices"`
	DisableAutoCC      bool         `json:"disable_auto_cc"`
	TaxExempt          bool         `json:"tax_exempt"`
	MarketingOptIn     bool         `json:"marketing_opt_in"`
	DefaultGatewayID   *uint        `json:"default_gateway_id"`
	AffiliateID        *uint        `gorm:"index" json:"affiliate_id"`
	CustomFields       JSONMap      `gorm:"type:text" json:"custom_fields"`
	LastLoginAt        *time.Time   `json:"last_login_at"`
	IPAddress          string       `gorm:"size:45" json:"ip_address"`
	// LegacyID keeps the WHMCS primary key so migrations stay idempotent.
	LegacyID uint `gorm:"index" json:"legacy_id,omitempty"`

	User     *User        `gorm:"foreignKey:UserID" json:"user,omitempty"`
	Group    *ClientGroup `gorm:"foreignKey:GroupID" json:"group,omitempty"`
	Contacts []Contact    `gorm:"foreignKey:ClientID" json:"contacts,omitempty"`
}

// TableName pins the table name.
func (Client) TableName() string { return "clients" }

// FullName renders the display name for the account.
func (c Client) FullName() string {
	n := c.FirstName + " " + c.LastName
	if n == " " {
		return c.CompanyName
	}
	return n
}

// DisplayName prefers the company name for corporate accounts.
func (c Client) DisplayName() string {
	if c.IsCompany && c.CompanyName != "" {
		return c.CompanyName
	}
	return c.FullName()
}

// ClientGroup groups accounts for discounts and defaults (WHMCS tblclientgroups).
type ClientGroup struct {
	Base
	Name              string `gorm:"size:120;uniqueIndex" json:"name"`
	Colour            string `gorm:"size:16;default:#2563EB" json:"colour"`
	DiscountPercent   Money  `gorm:"type:decimal(8,4);default:0" json:"discount_percent"`
	SuspendedDiscount bool   `json:"suspended_discount"`
	SeparateInvoices  bool   `json:"separate_invoices"`
	LegacyID          uint   `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (ClientGroup) TableName() string { return "client_groups" }

// ContactPermissions controls what a sub-account may access.
type ContactPermissions struct {
	ManageProducts   bool `json:"manage_products"`
	ManageDomains    bool `json:"manage_domains"`
	ManageContacts   bool `json:"manage_contacts"`
	ViewInvoices     bool `json:"view_invoices"`
	PayInvoices      bool `json:"pay_invoices"`
	ViewEmails       bool `json:"view_emails"`
	OpenTickets      bool `json:"open_tickets"`
	PlaceOrders      bool `json:"place_orders"`
	ManageAffiliate  bool `json:"manage_affiliate"`
	ManageCreditCard bool `json:"manage_credit_card"`
}

// Contact is an additional contact or sub-account (WHMCS tblcontacts).
type Contact struct {
	SoftBase
	ClientID    uint    `gorm:"index;not null" json:"client_id"`
	UserID      *uint   `gorm:"index" json:"user_id"` // set when the contact is a sub-account
	FirstName   string  `gorm:"size:120" json:"first_name"`
	LastName    string  `gorm:"size:120" json:"last_name"`
	CompanyName string  `gorm:"size:180" json:"company_name"`
	Email       string  `gorm:"size:190;index" json:"email"`
	Address1    string  `gorm:"size:190" json:"address1"`
	Address2    string  `gorm:"size:190" json:"address2"`
	City        string  `gorm:"size:120" json:"city"`
	State       string  `gorm:"size:120" json:"state"`
	PostCode    string  `gorm:"size:32" json:"postcode"`
	Country     string  `gorm:"size:2" json:"country"`
	PhoneNumber string  `gorm:"size:40" json:"phone_number"`
	Type        string  `gorm:"size:24;default:general" json:"type"` // general|billing|technical|admin
	Permissions JSONMap `gorm:"type:text" json:"permissions"`
	// Notification opt-ins.
	EmailGeneral   bool `json:"email_general"`
	EmailInvoice   bool `json:"email_invoice"`
	EmailSupport   bool `json:"email_support"`
	EmailProduct   bool `json:"email_product"`
	EmailDomain    bool `json:"email_domain"`
	EmailAffiliate bool `json:"email_affiliate"`
	LegacyID       uint `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (Contact) TableName() string { return "contacts" }

// FullName renders the contact display name.
func (c Contact) FullName() string { return c.FirstName + " " + c.LastName }

// User is a login identity. One user can own or be linked to many clients,
// which is how Smart CP models WHMCS 8 style multi-account access.
type User struct {
	SoftBase
	Email           string     `gorm:"size:190;uniqueIndex;not null" json:"email"`
	FirstName       string     `gorm:"size:120" json:"first_name"`
	LastName        string     `gorm:"size:120" json:"last_name"`
	PasswordHash    string     `gorm:"size:255" json:"-"`
	Language        string     `gorm:"size:8;default:tr" json:"language"`
	TwoFactor       bool       `json:"two_factor_enabled"`
	TwoFactorSecret string     `gorm:"size:255" json:"-"`
	RecoveryCodes   StringList `gorm:"type:text" json:"-"`
	EmailVerified   bool       `json:"email_verified"`
	VerifyToken     string     `gorm:"size:64;index" json:"-"`
	ResetToken      string     `gorm:"size:64;index" json:"-"`
	// A security question guards the password reset when the user set one.
	SecurityQuestionID uint       `json:"security_question_id"`
	SecurityAnswerHash string     `gorm:"size:255" json:"-"`
	ResetExpires       *time.Time `json:"-"`
	FailedLogins       int        `json:"-"`
	LockedUntil        *time.Time `json:"-"`
	LastLoginAt        *time.Time `json:"last_login_at"`
	LastLoginIP        string     `gorm:"size:45" json:"last_login_ip"`
	PasswordChangedAt  *time.Time `json:"password_changed_at"`
	LegacyID           uint       `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (User) TableName() string { return "users" }

// FullName renders the login display name.
func (u User) FullName() string { return u.FirstName + " " + u.LastName }

// Locked reports whether the account is currently locked out.
func (u User) Locked() bool { return u.LockedUntil != nil && u.LockedUntil.After(time.Now()) }

// ClientNote is an internal, staff-only note on an account.
type ClientNote struct {
	Base
	ClientID uint   `gorm:"index;not null" json:"client_id"`
	AdminID  uint   `json:"admin_id"`
	Note     string `gorm:"type:text" json:"note"`
	Sticky   bool   `json:"sticky"`
	LegacyID uint   `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (ClientNote) TableName() string { return "client_notes" }
