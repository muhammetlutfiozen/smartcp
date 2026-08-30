package models

import "time"

// Currency is a supported billing currency (WHMCS tblcurrencies).
type Currency struct {
	Base
	Code       string `gorm:"size:3;uniqueIndex" json:"code"`
	Prefix     string `gorm:"size:8" json:"prefix"`
	Suffix     string `gorm:"size:8" json:"suffix"`
	Format     int    `gorm:"default:1" json:"format"` // 1: 1,234.56  2: 1.234,56  3: 1 234,56
	Rate       Money  `gorm:"type:decimal(20,8);default:1" json:"rate"`
	IsDefault  bool   `json:"is_default"`
	AutoUpdate bool   `gorm:"default:true" json:"auto_update"`
	LegacyID   uint   `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (Currency) TableName() string { return "currencies" }

// TaxRule is a VAT/KDV rule applied by country and state (WHMCS tbltax).
type TaxRule struct {
	Base
	Name     string `gorm:"size:120" json:"name"`
	Country  string `gorm:"size:2;index" json:"country"` // empty matches any country
	State    string `gorm:"size:120" json:"state"`
	Rate     Money  `gorm:"type:decimal(8,4);default:0" json:"rate"`
	Level    int    `gorm:"default:1" json:"level"` // 1 or 2 (compound)
	Priority int    `json:"priority"`
	LegacyID uint   `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (TaxRule) TableName() string { return "tax_rules" }

// InvoiceStatus enumerates invoice states.
type InvoiceStatus string

// Invoice states (WHMCS tblinvoices.status).
const (
	InvoiceDraft          InvoiceStatus = "draft"
	InvoiceUnpaid         InvoiceStatus = "unpaid"
	InvoicePaid           InvoiceStatus = "paid"
	InvoiceCancelled      InvoiceStatus = "cancelled"
	InvoiceRefunded       InvoiceStatus = "refunded"
	InvoiceCollections    InvoiceStatus = "collections"
	InvoicePaymentPending InvoiceStatus = "payment_pending"
)

// Invoice is a billing document issued to a client (WHMCS tblinvoices).
type Invoice struct {
	SoftBase
	ClientID      uint          `gorm:"index;not null" json:"client_id"`
	Number        string        `gorm:"size:40;uniqueIndex" json:"number"`
	Status        InvoiceStatus `gorm:"size:24;index;default:unpaid" json:"status"`
	InvoiceDate   time.Time     `gorm:"index" json:"invoice_date"`
	DueDate       time.Time     `gorm:"index" json:"due_date"`
	DatePaid      *time.Time    `json:"date_paid"`
	DateCancelled *time.Time    `json:"date_cancelled"`
	DateRefunded  *time.Time    `json:"date_refunded"`

	Subtotal   Money `gorm:"type:decimal(20,6);default:0" json:"subtotal"`
	CreditUsed Money `gorm:"type:decimal(20,6);default:0" json:"credit"`
	Tax        Money `gorm:"type:decimal(20,6);default:0" json:"tax"`
	Tax2       Money `gorm:"type:decimal(20,6);default:0" json:"tax2"`
	TaxRate    Money `gorm:"type:decimal(8,4);default:0" json:"tax_rate"`
	TaxRate2   Money `gorm:"type:decimal(8,4);default:0" json:"tax_rate2"`
	Total      Money `gorm:"type:decimal(20,6);default:0" json:"total"`
	AmountPaid Money `gorm:"type:decimal(20,6);default:0" json:"amount_paid"`

	Currency           string     `gorm:"size:3" json:"currency"`
	CurrencyID         uint       `json:"currency_id"`
	PaymentMethod      string     `gorm:"size:64" json:"payment_method"`
	Notes              string     `gorm:"type:text" json:"notes"`
	AdminNotes         string     `gorm:"type:text" json:"admin_notes"`
	PaymentAttempts    int        `json:"payment_attempts"`
	LastCaptureAttempt *time.Time `json:"last_capture_attempt"`
	FirstReminderAt    *time.Time `json:"first_reminder_at"`
	SecondReminderAt   *time.Time `json:"second_reminder_at"`
	ThirdReminderAt    *time.Time `json:"third_reminder_at"`
	TaxExempt          bool       `json:"tax_exempt"`
	// EInvoiceUUID holds the GİB e-Arşiv / e-Fatura identifier once issued.
	EInvoiceUUID  string `gorm:"size:64" json:"einvoice_uuid"`
	EInvoiceState string `gorm:"size:32" json:"einvoice_state"`
	LegacyID      uint   `gorm:"index" json:"legacy_id,omitempty"`

	Client       *Client       `gorm:"foreignKey:ClientID" json:"client,omitempty"`
	Items        []InvoiceItem `gorm:"foreignKey:InvoiceID" json:"items,omitempty"`
	Transactions []Transaction `gorm:"foreignKey:InvoiceID" json:"transactions,omitempty"`
}

// TableName pins the table name.
func (Invoice) TableName() string { return "invoices" }

// Balance is the outstanding amount on the invoice.
func (i Invoice) Balance() Money { return i.Total.Sub(i.AmountPaid) }

// Overdue reports whether an unpaid invoice has passed its due date.
func (i Invoice) Overdue(now time.Time) bool {
	return i.Status == InvoiceUnpaid && i.DueDate.Before(now)
}

// InvoiceItem is a single line on an invoice (WHMCS tblinvoiceitems).
type InvoiceItem struct {
	Base
	InvoiceID   uint       `gorm:"index;not null" json:"invoice_id"`
	ClientID    uint       `gorm:"index" json:"client_id"`
	Type        string     `gorm:"size:32" json:"type"` // hosting|domain|domainrenew|domaintransfer|addon|upgrade|item|promo|late_fee
	RelID       uint       `gorm:"index" json:"rel_id"`
	Description string     `gorm:"type:text" json:"description"`
	Quantity    int        `gorm:"default:1" json:"quantity"`
	UnitAmount  Money      `gorm:"type:decimal(20,6);default:0" json:"unit_amount"`
	Amount      Money      `gorm:"type:decimal(20,6);default:0" json:"amount"`
	Taxed       bool       `json:"taxed"`
	Discount    Money      `gorm:"type:decimal(20,6);default:0" json:"discount"`
	PeriodStart *time.Time `json:"period_start"`
	PeriodEnd   *time.Time `json:"period_end"`
	SortOrder   int        `json:"sort_order"`
	LegacyID    uint       `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (InvoiceItem) TableName() string { return "invoice_items" }

// Transaction is a payment, credit or fee movement (WHMCS tblaccounts).
type Transaction struct {
	Base
	ClientID      uint      `gorm:"index" json:"client_id"`
	InvoiceID     uint      `gorm:"index" json:"invoice_id"`
	Gateway       string    `gorm:"size:64;index" json:"gateway"`
	TransactionID string    `gorm:"size:190;index" json:"transaction_id"`
	Date          time.Time `gorm:"index" json:"date"`
	Description   string    `gorm:"type:text" json:"description"`
	Amount        Money     `gorm:"type:decimal(20,6);default:0" json:"amount_in"`
	AmountOut     Money     `gorm:"type:decimal(20,6);default:0" json:"amount_out"`
	Fees          Money     `gorm:"type:decimal(20,6);default:0" json:"fees"`
	Rate          Money     `gorm:"type:decimal(20,8);default:1" json:"rate"`
	Currency      string    `gorm:"size:3" json:"currency"`
	CurrencyID    uint      `json:"currency_id"`
	Refunded      bool      `json:"refunded"`
	ThreeDSecure  bool      `gorm:"column:three_d_secure" json:"three_d_secure"`
	RawResponse   string    `gorm:"type:text" json:"-"`
	LegacyID      uint      `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (Transaction) TableName() string { return "transactions" }

// Refund records money returned to a client.
type Refund struct {
	Base
	TransactionID uint      `gorm:"index" json:"transaction_id"`
	InvoiceID     uint      `gorm:"index" json:"invoice_id"`
	ClientID      uint      `gorm:"index" json:"client_id"`
	AdminID       uint      `json:"admin_id"`
	Amount        Money     `gorm:"type:decimal(20,6);default:0" json:"amount"`
	Type          string    `gorm:"size:24" json:"type"` // gateway|credit|manual
	Reason        string    `gorm:"type:text" json:"reason"`
	RemoteID      string    `gorm:"size:190" json:"remote_id"`
	Date          time.Time `json:"date"`
	LegacyID      uint      `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (Refund) TableName() string { return "refunds" }

// BillableItem is an ad-hoc charge queued onto the next invoice (WHMCS tblbillableitems).
type BillableItem struct {
	Base
	ClientID      uint      `gorm:"index" json:"client_id"`
	Description   string    `gorm:"type:text" json:"description"`
	Amount        Money     `gorm:"type:decimal(20,6);default:0" json:"amount"`
	Quantity      int       `gorm:"default:1" json:"quantity"`
	UnitAmount    Money     `gorm:"type:decimal(20,6);default:0" json:"unit_amount"`
	Hours         Money     `gorm:"type:decimal(10,2);default:0" json:"hours"`
	Recur         int       `json:"recur"`
	RecurCycle    string    `gorm:"size:24" json:"recur_cycle"` // days|weeks|months|years
	RecurFor      int       `json:"recur_for"`
	InvoiceCount  int       `json:"invoice_count"`
	DueDate       time.Time `gorm:"index" json:"due_date"`
	InvoiceID     uint      `gorm:"index" json:"invoice_id"`
	InvoiceAction string    `gorm:"size:24;default:next_invoice" json:"invoice_action"` // next_invoice|next_cron|due_date|recur
	Taxed         bool      `json:"taxed"`
	Currency      string    `gorm:"size:3" json:"currency"`
	LegacyID      uint      `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (BillableItem) TableName() string { return "billable_items" }

// Credit is a movement on a client's account balance (WHMCS tblcredit).
type Credit struct {
	Base
	ClientID    uint      `gorm:"index" json:"client_id"`
	InvoiceID   uint      `gorm:"index" json:"invoice_id"`
	Date        time.Time `json:"date"`
	Description string    `gorm:"type:text" json:"description"`
	Amount      Money     `gorm:"type:decimal(20,6);default:0" json:"amount"`
	AdminID     uint      `json:"admin_id"`
	LegacyID    uint      `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (Credit) TableName() string { return "credits" }

// Gateway is a configured payment module instance (WHMCS tblpaymentgateways).
type Gateway struct {
	Base
	Module       string  `gorm:"size:64;uniqueIndex" json:"module"`
	Name         string  `gorm:"size:160" json:"name"`
	DisplayName  string  `gorm:"size:160" json:"display_name"`
	Type         string  `gorm:"size:24;default:redirect" json:"type"` // cc|redirect|invoice|bank
	Settings     JSONMap `gorm:"type:text" json:"-"`                   // encrypted credentials
	Active       bool    `gorm:"default:true" json:"active"`
	TestMode     bool    `json:"test_mode"`
	SortOrder    int     `json:"sort_order"`
	ConvertTo    string  `gorm:"size:3" json:"convert_to"`
	FeeType      string  `gorm:"size:16;default:none" json:"fee_type"` // none|percentage|fixed
	FeeAmount    Money   `gorm:"type:decimal(20,6);default:0" json:"fee_amount"`
	Instructions string  `gorm:"type:text" json:"instructions"`
	LegacyID     uint    `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (Gateway) TableName() string { return "gateways" }

// PayMethod is a stored, tokenised payment instrument (WHMCS tblpaymethods).
type PayMethod struct {
	SoftBase
	ClientID    uint   `gorm:"index" json:"client_id"`
	ContactID   uint   `json:"contact_id"`
	Gateway     string `gorm:"size:64" json:"gateway"`
	Type        string `gorm:"size:24" json:"type"` // CreditCard|BankAccount
	Description string `gorm:"size:190" json:"description"`
	// Only the gateway token and safe display data are stored; PAN never is.
	GatewayToken string `gorm:"size:255" json:"-"`
	CardType     string `gorm:"size:32" json:"card_type"`
	LastFour     string `gorm:"size:4" json:"last_four"`
	ExpiryMonth  int    `json:"expiry_month"`
	ExpiryYear   int    `json:"expiry_year"`
	BankName     string `gorm:"size:120" json:"bank_name"`
	IBANLast4    string `gorm:"size:4" json:"iban_last_four"`
	IsDefault    bool   `json:"is_default"`
	Valid        bool   `gorm:"default:true" json:"valid"`
	LegacyID     uint   `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (PayMethod) TableName() string { return "pay_methods" }

// Expired reports whether a stored card has passed its expiry.
func (p PayMethod) Expired(now time.Time) bool {
	if p.Type != "CreditCard" || p.ExpiryYear == 0 {
		return false
	}
	end := time.Date(p.ExpiryYear, time.Month(p.ExpiryMonth)+1, 1, 0, 0, 0, 0, time.UTC)
	return !now.Before(end)
}

// Promotion is a discount code (WHMCS tblpromotions).
type Promotion struct {
	Base
	Code           string     `gorm:"size:64;uniqueIndex" json:"code"`
	Type           string     `gorm:"size:24;default:percentage" json:"type"` // percentage|fixed|price_override|free_setup
	Recurring      bool       `json:"recurring"`
	Value          Money      `gorm:"type:decimal(20,6);default:0" json:"value"`
	Cycles         StringList `gorm:"type:text" json:"cycles"`
	AppliesTo      StringList `gorm:"type:text" json:"applies_to"` // product ids
	RequiresPromo  string     `gorm:"size:64" json:"requires_promo"`
	StartDate      *time.Time `json:"start_date"`
	ExpirationDate *time.Time `json:"expiration_date"`
	MaxUses        int        `json:"max_uses"`
	Uses           int        `json:"uses"`
	LifetimePromo  bool       `json:"lifetime_promo"`
	AppliesOnce    bool       `json:"applies_once"`
	NewSignups     bool       `gorm:"default:true" json:"new_signups"`
	ExistingClient bool       `json:"existing_clients"`
	OncePerClient  bool       `json:"once_per_client"`
	RecurFor       int        `json:"recur_for"`
	UpgradeConfig  JSONMap    `gorm:"type:text" json:"upgrade_config"`
	Notes          string     `gorm:"type:text" json:"notes"`
	MinTerm        int        `json:"min_term_months"`
	LegacyID       uint       `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (Promotion) TableName() string { return "promotions" }

// Valid reports whether the promotion can currently be redeemed.
func (p Promotion) Valid(now time.Time) bool {
	if p.StartDate != nil && now.Before(*p.StartDate) {
		return false
	}
	if p.ExpirationDate != nil && now.After(*p.ExpirationDate) {
		return false
	}
	if p.MaxUses > 0 && p.Uses >= p.MaxUses {
		return false
	}
	return true
}

// QuoteStatus enumerates quote states.
type QuoteStatus string

// Quote states (WHMCS tblquotes.stage).
const (
	QuoteDraft     QuoteStatus = "draft"
	QuoteDelivered QuoteStatus = "delivered"
	QuoteOnHold    QuoteStatus = "on_hold"
	QuoteAccepted  QuoteStatus = "accepted"
	QuoteLost      QuoteStatus = "lost"
	QuoteDead      QuoteStatus = "dead"
)

// Quote is a proposal that can be converted into an invoice (WHMCS tblquotes).
type Quote struct {
	Base
	ClientID      uint        `gorm:"index" json:"client_id"`
	Number        string      `gorm:"size:40;uniqueIndex" json:"number"`
	Subject       string      `gorm:"size:255" json:"subject"`
	Stage         QuoteStatus `gorm:"size:24;default:draft" json:"stage"`
	ValidUntil    time.Time   `json:"valid_until"`
	DateCreated   time.Time   `json:"date_created"`
	DateSent      *time.Time  `json:"date_sent"`
	DateAccepted  *time.Time  `json:"date_accepted"`
	Subtotal      Money       `gorm:"type:decimal(20,6);default:0" json:"subtotal"`
	Tax           Money       `gorm:"type:decimal(20,6);default:0" json:"tax"`
	Tax2          Money       `gorm:"type:decimal(20,6);default:0" json:"tax2"`
	Total         Money       `gorm:"type:decimal(20,6);default:0" json:"total"`
	Currency      string      `gorm:"size:3" json:"currency"`
	CurrencyID    uint        `json:"currency_id"`
	Proposal      string      `gorm:"type:text" json:"proposal"`
	CustomerNotes string      `gorm:"type:text" json:"customer_notes"`
	AdminNotes    string      `gorm:"type:text" json:"admin_notes"`
	AdminID       uint        `json:"admin_id"`
	InvoiceID     uint        `json:"invoice_id"`
	// Lead fields let a quote exist before a client account does.
	FirstName   string `gorm:"size:120" json:"first_name"`
	LastName    string `gorm:"size:120" json:"last_name"`
	CompanyName string `gorm:"size:180" json:"company_name"`
	Email       string `gorm:"size:190" json:"email"`
	Phone       string `gorm:"size:40" json:"phone"`
	LegacyID    uint   `gorm:"index" json:"legacy_id,omitempty"`

	Items []QuoteItem `gorm:"foreignKey:QuoteID" json:"items,omitempty"`
}

// TableName pins the table name.
func (Quote) TableName() string { return "quotes" }

// QuoteItem is a single proposal line (WHMCS tblquoteitems).
type QuoteItem struct {
	Base
	QuoteID     uint   `gorm:"index" json:"quote_id"`
	Description string `gorm:"type:text" json:"description"`
	Quantity    int    `gorm:"default:1" json:"quantity"`
	UnitPrice   Money  `gorm:"type:decimal(20,6);default:0" json:"unit_price"`
	Discount    Money  `gorm:"type:decimal(8,4);default:0" json:"discount"`
	Taxable     bool   `json:"taxable"`
	SortOrder   int    `json:"sort_order"`
	LegacyID    uint   `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (QuoteItem) TableName() string { return "quote_items" }
