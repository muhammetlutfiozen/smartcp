package modules

import (
	"context"
	"time"
)

// Registrar capability identifiers advertised in Meta.Capabilities.
const (
	CapRegister     = "register"
	CapTransfer     = "transfer"
	CapRenew        = "renew"
	CapNameservers  = "nameservers"
	CapContacts     = "contacts"
	CapEPP          = "epp"
	CapLock         = "registrar_lock"
	CapDNS          = "dns"
	CapIDProtect    = "id_protect"
	CapEmailForward = "email_forwarding"
	CapAvailability = "availability"
	CapSync         = "sync"
	CapTLDPricing   = "tld_pricing"
	CapChildNS      = "child_nameservers"
)

// RegistrarConfig carries a registrar module's decrypted credentials.
type RegistrarConfig struct {
	ID       uint
	Name     string
	TestMode bool
	Params   Params
}

// DomainContact is one of the four registrar contact roles.
type DomainContact struct {
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Company   string `json:"company,omitempty"`
	Email     string `json:"email"`
	Address1  string `json:"address1"`
	Address2  string `json:"address2,omitempty"`
	City      string `json:"city"`
	State     string `json:"state"`
	PostCode  string `json:"postcode"`
	Country   string `json:"country"`
	Phone     string `json:"phone"`
	Fax       string `json:"fax,omitempty"`
}

// ContactSet groups the registrant, admin, technical and billing contacts.
type ContactSet struct {
	Registrant DomainContact `json:"registrant"`
	Admin      DomainContact `json:"admin"`
	Tech       DomainContact `json:"tech"`
	Billing    DomainContact `json:"billing"`
}

// DomainRequest is the payload for registrar operations.
type DomainRequest struct {
	Config RegistrarConfig

	DomainID uint
	Domain   string // full name, e.g. ornek.com.tr
	SLD      string
	TLD      string // with leading dot
	Years    int

	Nameservers     []string
	Contacts        ContactSet
	EPPCode         string
	IDProtection    bool
	DNSManagement   bool
	EmailForwarding bool
	Premium         bool
	PremiumCost     string
	// AdditionalFields carries TLD specific data (for example .tr belge no,
	// .eu registrant nationality, .us nexus category).
	AdditionalFields map[string]string
}

// DomainResult is what a registrar operation reports back.
type DomainResult struct {
	Success     bool       `json:"success"`
	Message     string     `json:"message,omitempty"`
	OrderID     string     `json:"order_id,omitempty"`
	ExpiryDate  *time.Time `json:"expiry_date,omitempty"`
	Nameservers []string   `json:"nameservers,omitempty"`
	Pending     bool       `json:"pending,omitempty"`
}

// Availability is one lookup result from a domain search.
type Availability struct {
	Domain       string `json:"domain"`
	SLD          string `json:"sld"`
	TLD          string `json:"tld"`
	Available    bool   `json:"available"`
	Premium      bool   `json:"premium"`
	PremiumReg   string `json:"premium_register,omitempty"`
	PremiumRenew string `json:"premium_renew,omitempty"`
	Reason       string `json:"reason,omitempty"`
}

// SyncResult reports the registrar's authoritative view of a domain.
type SyncResult struct {
	Active          bool       `json:"active"`
	Expired         bool       `json:"expired"`
	TransferredAway bool       `json:"transferred_away"`
	ExpiryDate      *time.Time `json:"expiry_date,omitempty"`
	Error           string     `json:"error,omitempty"`
}

// TransferStatus reports progress of an inbound transfer.
type TransferStatus struct {
	Completed  bool       `json:"completed"`
	Failed     bool       `json:"failed"`
	Reason     string     `json:"reason,omitempty"`
	ExpiryDate *time.Time `json:"expiry_date,omitempty"`
}

// DNSEntry is a DNS record managed through the registrar's DNS service.
type DNSEntry struct {
	ID       string `json:"id,omitempty"`
	Host     string `json:"host"`
	Type     string `json:"type"`
	Address  string `json:"address"`
	Priority int    `json:"priority,omitempty"`
	TTL      int    `json:"ttl,omitempty"`
}

// MailForward is a domain level e-mail forward.
type MailForward struct {
	Prefix    string `json:"prefix"`
	ForwardTo string `json:"forward_to"`
}

// TLDPricing is one extension's wholesale pricing at the registrar.
type TLDPricing struct {
	Extension        string  `json:"extension"`
	Register         float64 `json:"register"`
	Transfer         float64 `json:"transfer"`
	Renew            float64 `json:"renew"`
	Redemption       float64 `json:"redemption,omitempty"`
	Currency         string  `json:"currency"`
	Years            int     `json:"years"`
	GracePeriod      int     `json:"grace_period,omitempty"`
	RedemptionPeriod int     `json:"redemption_period,omitempty"`
}

// RegistrarModule manages domain names at a registrar.
type RegistrarModule interface {
	Meta() Meta

	TestConnection(ctx context.Context, cfg RegistrarConfig) error
	CheckAvailability(ctx context.Context, cfg RegistrarConfig, sld string, tlds []string) ([]Availability, error)

	Register(ctx context.Context, req DomainRequest) (DomainResult, error)
	Transfer(ctx context.Context, req DomainRequest) (DomainResult, error)
	Renew(ctx context.Context, req DomainRequest) (DomainResult, error)

	GetNameservers(ctx context.Context, req DomainRequest) ([]string, error)
	SaveNameservers(ctx context.Context, req DomainRequest) error

	GetContacts(ctx context.Context, req DomainRequest) (ContactSet, error)
	SaveContacts(ctx context.Context, req DomainRequest) error

	GetEPPCode(ctx context.Context, req DomainRequest) (string, error)
	GetLock(ctx context.Context, req DomainRequest) (bool, error)
	SetLock(ctx context.Context, req DomainRequest, locked bool) error

	Sync(ctx context.Context, req DomainRequest) (SyncResult, error)
	TransferSync(ctx context.Context, req DomainRequest) (TransferStatus, error)
}

// DNSManager is implemented by registrars exposing a DNS API.
type DNSManager interface {
	GetDNS(ctx context.Context, req DomainRequest) ([]DNSEntry, error)
	SaveDNS(ctx context.Context, req DomainRequest, records []DNSEntry) error
}

// IDProtector is implemented by registrars supporting WHOIS privacy toggling.
type IDProtector interface {
	SetIDProtect(ctx context.Context, req DomainRequest, enabled bool) error
}

// MailForwarder is implemented by registrars offering e-mail forwarding.
type MailForwarder interface {
	GetEmailForwarding(ctx context.Context, req DomainRequest) ([]MailForward, error)
	SaveEmailForwarding(ctx context.Context, req DomainRequest, forwards []MailForward) error
}

// PricingImporter is implemented by registrars that can publish their TLD
// price list, so the admin can import cost prices in one click.
type PricingImporter interface {
	ImportTLDPricing(ctx context.Context, cfg RegistrarConfig) ([]TLDPricing, error)
}

// ChildNameserverManager is implemented by registrars supporting glue records.
type ChildNameserverManager interface {
	RegisterNameserver(ctx context.Context, req DomainRequest, host, ip string) error
	ModifyNameserver(ctx context.Context, req DomainRequest, host, oldIP, newIP string) error
	DeleteNameserver(ctx context.Context, req DomainRequest, host string) error
}
