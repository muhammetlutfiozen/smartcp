package modules

import (
	"context"
	"time"

	"github.com/shopspring/decimal"
)

// AddonRecord is one row an addon module keeps. Addons store their data as
// JSON documents rather than their own tables: a bundled addon then needs no
// migration of its own, and uninstalling one leaves nothing behind.
type AddonRecord struct {
	Key       string         `json:"key"`
	Data      map[string]any `json:"data"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
}

// AddonStore is the persistence the host hands to an addon module. Records are
// namespaced by the addon and by a collection name the addon chooses, so two
// addons can use the same collection name without colliding.
type AddonStore interface {
	Put(ctx context.Context, collection, key string, data map[string]any) error
	Get(ctx context.Context, collection, key string) (AddonRecord, bool, error)
	List(ctx context.Context, collection string) ([]AddonRecord, error)
	Delete(ctx context.Context, collection, key string) error
}

// Metrics is a snapshot of the platform over a period, which reporting addons
// summarise. The host fills it; addons never touch the database directly.
type Metrics struct {
	From           time.Time       `json:"from"`
	To             time.Time       `json:"to"`
	Currency       string          `json:"currency"`
	Revenue        decimal.Decimal `json:"revenue"`
	Refunds        decimal.Decimal `json:"refunds"`
	Outstanding    decimal.Decimal `json:"outstanding"`
	MRR            decimal.Decimal `json:"mrr"`
	NewClients     int64           `json:"new_clients"`
	NewOrders      int64           `json:"new_orders"`
	PaidInvoices   int64           `json:"paid_invoices"`
	UnpaidInvoices int64           `json:"unpaid_invoices"`
	OpenTickets    int64           `json:"open_tickets"`
	ClosedTickets  int64           `json:"closed_tickets"`
	ActiveServices int64           `json:"active_services"`
	Signups        int64           `json:"signups"`
}

// InvoiceLine is one charge an addon raises through the host.
type InvoiceLine struct {
	Description string          `json:"description"`
	Quantity    int             `json:"quantity"`
	Amount      decimal.Decimal `json:"amount"`
}

// AddonHost exposes the few host capabilities bundled addons need. Keeping it
// this narrow is deliberate: an addon can be reasoned about, and tested, from
// its inputs alone.
type AddonHost interface {
	// SendMail delivers an HTML message and records it in the e-mail log.
	SendMail(ctx context.Context, to []string, subject, htmlBody string) error
	// Metrics summarises the platform between two dates.
	Metrics(ctx context.Context, from, to time.Time) (Metrics, error)
	// Money formats an amount in the platform's default currency.
	Money(amount decimal.Decimal) string
	// Now is the host clock, which tests replace.
	Now() time.Time
	// Invoice raises an invoice for a client and returns its id and number.
	Invoice(ctx context.Context, clientID uint, lines []InvoiceLine, notes string) (uint, string, error)
}
