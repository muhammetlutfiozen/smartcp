package models

import "time"

// DomainStatus enumerates domain lifecycle states.
type DomainStatus string

// Domain lifecycle states (WHMCS tbldomains.status).
const (
	DomainPending     DomainStatus = "pending"
	DomainPendingXfer DomainStatus = "pending_transfer"
	DomainActive      DomainStatus = "active"
	DomainExpired     DomainStatus = "expired"
	DomainCancelled   DomainStatus = "cancelled"
	DomainFraud       DomainStatus = "fraud"
	DomainTransferred DomainStatus = "transferred_away"
	DomainGrace       DomainStatus = "grace"
	DomainRedemption  DomainStatus = "redemption"
)

// Domain is a registered or transferred domain name (WHMCS tbldomains).
type Domain struct {
	SoftBase
	ClientID           uint         `gorm:"index;not null" json:"client_id"`
	OrderID            uint         `gorm:"index" json:"order_id"`
	Name               string       `gorm:"size:255;index" json:"domain"`
	TLD                string       `gorm:"size:64;index" json:"tld"`
	SLD                string       `gorm:"size:190" json:"sld"`
	Type               string       `gorm:"size:16;default:register" json:"type"` // register|transfer
	Status             DomainStatus `gorm:"size:24;index;default:pending" json:"status"`
	Registrar          string       `gorm:"size:64;index" json:"registrar"`
	RegistrarID        *uint        `json:"registrar_id"`
	RegistrationPeriod int          `gorm:"default:1" json:"registration_period"`
	BillingCycle       BillingCycle `gorm:"size:24;default:annually" json:"billing_cycle"`

	FirstPayment  Money  `gorm:"type:decimal(20,6);default:0" json:"first_payment"`
	Recurring     Money  `gorm:"type:decimal(20,6);default:0" json:"recurring_amount"`
	Currency      string `gorm:"size:3" json:"currency"`
	CurrencyID    uint   `json:"currency_id"`
	PaymentMethod string `gorm:"size:64" json:"payment_method"`
	PromoID       *uint  `json:"promo_id"`

	RegDate         *time.Time `json:"reg_date"`
	ExpiryDate      *time.Time `gorm:"index" json:"expiry_date"`
	NextDueDate     *time.Time `gorm:"index" json:"next_due_date"`
	NextInvoiceDate *time.Time `json:"next_invoice_date"`

	// Registrar side flags.
	AutoRenew       bool       `gorm:"default:true" json:"auto_renew"`
	IDProtection    bool       `json:"id_protection"`
	DNSManagement   bool       `json:"dns_management"`
	EmailForwarding bool       `json:"email_forwarding"`
	RegistrarLock   bool       `gorm:"default:true" json:"registrar_lock"`
	EPPCodeEnc      string     `gorm:"size:512" json:"-"`
	Nameservers     StringList `gorm:"type:text" json:"nameservers"`
	Notes           string     `gorm:"type:text" json:"notes"`
	DoNotRenew      bool       `json:"do_not_renew"`
	IsPremium       bool       `json:"is_premium"`
	PremiumCost     Money      `gorm:"type:decimal(20,6);default:0" json:"premium_cost"`
	SyncNextDue     bool       `gorm:"default:true" json:"sync_next_due"`
	LastSyncAt      *time.Time `json:"last_sync_at"`
	SyncError       string     `gorm:"size:255" json:"sync_error"`
	CustomFields    JSONMap    `gorm:"type:text" json:"custom_fields"`
	LegacyID        uint       `gorm:"index" json:"legacy_id,omitempty"`

	Client *Client `gorm:"foreignKey:ClientID" json:"client,omitempty"`
}

// TableName pins the table name.
func (Domain) TableName() string { return "domains" }

// TLD is a supported top level domain with its registrar mapping (WHMCS tbldomainpricing).
type TLD struct {
	Base
	Extension        string `gorm:"size:64;uniqueIndex" json:"extension"` // stored with the leading dot
	Registrar        string `gorm:"size:64;index" json:"registrar"`
	RegistrarID      *uint  `json:"registrar_id"`
	SortOrder        int    `json:"sort_order"`
	AllowRegister    bool   `gorm:"default:true" json:"allow_register"`
	AllowTransfer    bool   `gorm:"default:true" json:"allow_transfer"`
	AllowRenew       bool   `gorm:"default:true" json:"allow_renew"`
	GracePeriod      int    `json:"grace_period_days"`
	GraceFee         Money  `gorm:"type:decimal(20,6);default:0" json:"grace_fee"`
	RedemptionPeriod int    `json:"redemption_period_days"`
	RedemptionFee    Money  `gorm:"type:decimal(20,6);default:0" json:"redemption_fee"`
	IDProtection     bool   `json:"id_protection"`
	DNSManagement    bool   `json:"dns_management"`
	EmailForwarding  bool   `json:"email_forwarding"`
	EPPRequired      bool   `json:"epp_required"`
	AutoRegister     string `gorm:"size:64" json:"auto_register"`
	Group            string `gorm:"size:64" json:"group"` // popular, tr, generic...
	LegacyID         uint   `gorm:"index" json:"legacy_id,omitempty"`

	Prices []TLDPrice `gorm:"foreignKey:TLDID" json:"prices,omitempty"`
}

// TableName pins the table name.
func (TLD) TableName() string { return "tlds" }

// TLDPrice holds per-currency, per-year domain pricing (WHMCS tblpricing rel domainregister).
type TLDPrice struct {
	Base
	TLDID      uint  `gorm:"index" json:"tld_id"`
	CurrencyID uint  `gorm:"index" json:"currency_id"`
	Years      int   `gorm:"index;default:1" json:"years"`
	Register   Money `gorm:"type:decimal(20,6);default:-1" json:"register"`
	Transfer   Money `gorm:"type:decimal(20,6);default:-1" json:"transfer"`
	Renew      Money `gorm:"type:decimal(20,6);default:-1" json:"renew"`
	Redemption Money `gorm:"type:decimal(20,6);default:-1" json:"redemption"`
	Cost       Money `gorm:"type:decimal(20,6);default:0" json:"cost"` // wholesale, for margin reports
	LegacyID   uint  `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (TLDPrice) TableName() string { return "tld_prices" }

// Registrar is a configured domain registrar module instance (WHMCS tblregistrars).
type Registrar struct {
	Base
	Module   string  `gorm:"size:64;index" json:"module"`
	Name     string  `gorm:"size:160" json:"name"`
	Settings JSONMap `gorm:"type:text" json:"-"` // encrypted credentials
	Active   bool    `gorm:"default:true" json:"active"`
	TestMode bool    `json:"test_mode"`
	LegacyID uint    `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (Registrar) TableName() string { return "registrars" }

// DNSRecord is a DNS entry managed through a registrar's DNS API.
type DNSRecord struct {
	Base
	DomainID uint   `gorm:"index" json:"domain_id"`
	Host     string `gorm:"size:255" json:"host"`
	Type     string `gorm:"size:16" json:"type"` // A|AAAA|CNAME|MX|TXT|SRV|NS
	Address  string `gorm:"size:512" json:"address"`
	Priority int    `json:"priority"`
	TTL      int    `gorm:"default:3600" json:"ttl"`
	RemoteID string `gorm:"size:190" json:"remote_id"`
}

// TableName pins the table name.
func (DNSRecord) TableName() string { return "dns_records" }

// EmailForwarder is a domain level mail forward managed at the registrar.
type EmailForwarder struct {
	Base
	DomainID  uint   `gorm:"index" json:"domain_id"`
	Prefix    string `gorm:"size:120" json:"prefix"`
	ForwardTo string `gorm:"size:190" json:"forward_to"`
}

// TableName pins the table name.
func (EmailForwarder) TableName() string { return "email_forwarders" }

// DomainTransfer tracks an inbound transfer's registrar side progress.
type DomainTransfer struct {
	Base
	DomainID    uint       `gorm:"index" json:"domain_id"`
	EPPCodeEnc  string     `gorm:"size:512" json:"-"`
	Status      string     `gorm:"size:32;default:pending" json:"status"`
	Message     string     `gorm:"size:512" json:"message"`
	StartedAt   *time.Time `json:"started_at"`
	CompletedAt *time.Time `json:"completed_at"`
}

// TableName pins the table name.
func (DomainTransfer) TableName() string { return "domain_transfers" }
