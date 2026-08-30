package models

import "time"

// OrderStatus enumerates order states.
type OrderStatus string

// Order states (WHMCS tblorders.status).
const (
	OrderPending   OrderStatus = "pending"
	OrderActive    OrderStatus = "active"
	OrderFraud     OrderStatus = "fraud"
	OrderCancelled OrderStatus = "cancelled"
)

// Order is a checkout submission grouping the items a client bought (WHMCS tblorders).
type Order struct {
	SoftBase
	ClientID      uint        `gorm:"index;not null" json:"client_id"`
	ContactID     uint        `json:"contact_id"`
	Number        string      `gorm:"size:40;uniqueIndex" json:"number"`
	InvoiceID     uint        `gorm:"index" json:"invoice_id"`
	Status        OrderStatus `gorm:"size:24;index;default:pending" json:"status"`
	Date          time.Time   `gorm:"index" json:"date"`
	PaymentMethod string      `gorm:"size:64" json:"payment_method"`
	Amount        Money       `gorm:"type:decimal(20,6);default:0" json:"amount"`
	Currency      string      `gorm:"size:3" json:"currency"`
	CurrencyID    uint        `json:"currency_id"`
	PromoID       *uint       `json:"promo_id"`
	PromoCode     string      `gorm:"size:64" json:"promo_code"`
	Discount      Money       `gorm:"type:decimal(20,6);default:0" json:"discount"`
	IPAddress     string      `gorm:"size:45" json:"ip_address"`
	Notes         string      `gorm:"type:text" json:"notes"`
	AdminNotes    string      `gorm:"type:text" json:"admin_notes"`
	// Fraud screening result, populated by the configured fraud module.
	FraudModule string  `gorm:"size:64" json:"fraud_module"`
	FraudScore  float64 `json:"fraud_score"`
	FraudData   JSONMap `gorm:"type:text" json:"fraud_data"`
	AffiliateID *uint   `json:"affiliate_id"`
	OrderData   JSONMap `gorm:"type:text" json:"order_data"`
	LegacyID    uint    `gorm:"index" json:"legacy_id,omitempty"`

	Client *Client     `gorm:"foreignKey:ClientID" json:"client,omitempty"`
	Items  []OrderItem `gorm:"foreignKey:OrderID" json:"items,omitempty"`
}

// TableName pins the table name.
func (Order) TableName() string { return "orders" }

// OrderItemType enumerates what an order line provisions.
type OrderItemType string

// Order line kinds.
const (
	ItemProduct     OrderItemType = "product"
	ItemAddon       OrderItemType = "addon"
	ItemDomainReg   OrderItemType = "domain_register"
	ItemDomainXfer  OrderItemType = "domain_transfer"
	ItemDomainRenew OrderItemType = "domain_renew"
	ItemUpgrade     OrderItemType = "upgrade"
	ItemManual      OrderItemType = "manual"
)

// OrderItem is a single purchased line inside an order.
type OrderItem struct {
	Base
	OrderID       uint          `gorm:"index;not null" json:"order_id"`
	ClientID      uint          `gorm:"index" json:"client_id"`
	Type          OrderItemType `gorm:"size:32" json:"type"`
	ProductID     uint          `json:"product_id"`
	AddonID       uint          `json:"addon_id"`
	ServiceID     uint          `gorm:"index" json:"service_id"` // filled after provisioning
	DomainID      uint          `gorm:"index" json:"domain_id"`
	Domain        string        `gorm:"size:255" json:"domain"`
	Description   string        `gorm:"size:255" json:"description"`
	BillingCycle  BillingCycle  `gorm:"size:24" json:"billing_cycle"`
	Quantity      int           `gorm:"default:1" json:"quantity"`
	Years         int           `gorm:"default:1" json:"years"`
	Setup         Money         `gorm:"type:decimal(20,6);default:0" json:"setup_fee"`
	Recurring     Money         `gorm:"type:decimal(20,6);default:0" json:"recurring_amount"`
	Amount        Money         `gorm:"type:decimal(20,6);default:0" json:"amount"`
	Status        string        `gorm:"size:24;default:pending" json:"status"`
	ConfigOptions JSONMap       `gorm:"type:text" json:"config_options"`
	CustomFields  JSONMap       `gorm:"type:text" json:"custom_fields"`
	DomainOptions JSONMap       `gorm:"type:text" json:"domain_options"` // idprotect, dns, email forwarding
	Nameservers   StringList    `gorm:"type:text" json:"nameservers"`
	EPPCode       string        `gorm:"size:255" json:"-"`
	LegacyID      uint          `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (OrderItem) TableName() string { return "order_items" }

// Cart is a persisted shopping basket for a session or a logged-in client.
type Cart struct {
	Base
	Token     string    `gorm:"size:64;uniqueIndex" json:"token"`
	ClientID  *uint     `gorm:"index" json:"client_id"`
	Currency  string    `gorm:"size:3" json:"currency"`
	PromoCode string    `gorm:"size:64" json:"promo_code"`
	Items     JSONMap   `gorm:"type:text" json:"items"`
	ExpiresAt time.Time `gorm:"index" json:"expires_at"`
}

// TableName pins the table name.
func (Cart) TableName() string { return "carts" }

// OrderStatusDef is a customisable order status used in the admin pipeline.
type OrderStatusDef struct {
	Base
	Title         string `gorm:"size:120;uniqueIndex" json:"title"`
	Colour        string `gorm:"size:16" json:"colour"`
	ShowPending   bool   `json:"show_pending"`
	ShowActive    bool   `json:"show_active"`
	ShowCancelled bool   `json:"show_cancelled"`
	SortOrder     int    `json:"sort_order"`
	LegacyID      uint   `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (OrderStatusDef) TableName() string { return "order_statuses" }
