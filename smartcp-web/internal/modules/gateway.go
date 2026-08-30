package modules

import (
	"context"
	"net/http"
	"time"

	"github.com/shopspring/decimal"
)

// Gateway capability identifiers advertised in Meta.Capabilities.
const (
	CapPayRedirect  = "redirect"
	CapPayTokenise  = "tokenise"
	CapPayCapture   = "capture"
	CapPayRefund    = "refund"
	CapPayWebhook   = "webhook"
	CapPay3DS       = "3d_secure"
	CapPayRecurring = "recurring"
)

// GatewayType classifies how a gateway collects payment.
type GatewayType string

// Gateway types.
const (
	GatewayRedirect GatewayType = "redirect" // off-site checkout
	GatewayCard     GatewayType = "cc"       // on-site card capture / tokenised
	GatewayOffline  GatewayType = "offline"  // bank transfer, cash, cheque
)

// GatewayConfig carries a gateway module's decrypted settings.
type GatewayConfig struct {
	ID       uint
	Module   string
	Name     string
	TestMode bool
	Params   Params
	// URLs the module should send the payer back to.
	ReturnURL string
	CancelURL string
	NotifyURL string
}

// PaymentRequest describes the amount to collect for one invoice.
type PaymentRequest struct {
	Config GatewayConfig

	InvoiceID     uint
	InvoiceNumber string
	ClientID      uint
	Amount        decimal.Decimal
	Currency      string
	Description   string
	DueDate       time.Time

	// Payer identity, required by most gateways for fraud checks and receipts.
	FirstName string
	LastName  string
	Email     string
	Phone     string
	Address   string
	City      string
	State     string
	PostCode  string
	Country   string
	IPAddress string
	Company   string
	TaxID     string

	// Items lets gateways that require a basket (iyzico, PayTR) render one.
	Items []PaymentItem

	// Token identifies a stored payment instrument for automatic capture.
	Token string
	// Card is only populated for on-site capture and is never persisted.
	Card *Card
}

// PaymentItem is one line of the basket sent to the gateway.
type PaymentItem struct {
	Name     string          `json:"name"`
	Quantity int             `json:"quantity"`
	Amount   decimal.Decimal `json:"amount"`
	Category string          `json:"category,omitempty"`
}

// Card holds card details for a single on-site capture. Smart CP never writes
// these fields to the database.
type Card struct {
	Holder   string
	Number   string
	ExpMonth int
	ExpYear  int
	CVV      string
}

// PaymentForm is what a redirect gateway returns: either a URL to send the
// browser to, or an auto-submitting HTML form.
type PaymentForm struct {
	Method      string            `json:"method"` // GET|POST
	URL         string            `json:"url,omitempty"`
	Fields      map[string]string `json:"fields,omitempty"`
	HTML        string            `json:"html,omitempty"`
	ReferenceID string            `json:"reference_id,omitempty"`
}

// CaptureResult is the outcome of an on-site or automatic capture.
type CaptureResult struct {
	Success       bool            `json:"success"`
	TransactionID string          `json:"transaction_id"`
	Amount        decimal.Decimal `json:"amount"`
	Fee           decimal.Decimal `json:"fee"`
	Message       string          `json:"message"`
	Declined      bool            `json:"declined"`
	// RedirectURL is set when the gateway requires a 3-D Secure step.
	RedirectURL string `json:"redirect_url,omitempty"`
	HTML        string `json:"html,omitempty"`
	Raw         string `json:"-"`
}

// RefundResult is the outcome of a refund request.
type RefundResult struct {
	Success       bool            `json:"success"`
	TransactionID string          `json:"transaction_id"`
	Amount        decimal.Decimal `json:"amount"`
	Fee           decimal.Decimal `json:"fee"`
	Message       string          `json:"message"`
	Raw           string          `json:"-"`
}

// TokenResult is the outcome of storing a payment instrument.
type TokenResult struct {
	Token       string `json:"token"`
	CardType    string `json:"card_type"`
	LastFour    string `json:"last_four"`
	ExpiryMonth int    `json:"expiry_month"`
	ExpiryYear  int    `json:"expiry_year"`
	Message     string `json:"message"`
}

// WebhookEventType classifies an inbound gateway callback.
type WebhookEventType string

// Webhook event types the billing layer reacts to.
const (
	EventPaymentSucceeded WebhookEventType = "payment.succeeded"
	EventPaymentFailed    WebhookEventType = "payment.failed"
	EventPaymentPending   WebhookEventType = "payment.pending"
	EventRefunded         WebhookEventType = "refund.succeeded"
	EventChargeback       WebhookEventType = "chargeback"
	EventIgnored          WebhookEventType = "ignored"
)

// WebhookResult is the normalised form of a gateway callback.
type WebhookResult struct {
	Event         WebhookEventType `json:"event"`
	InvoiceID     uint             `json:"invoice_id"`
	TransactionID string           `json:"transaction_id"`
	Amount        decimal.Decimal  `json:"amount"`
	Fee           decimal.Decimal  `json:"fee"`
	Currency      string           `json:"currency"`
	Message       string           `json:"message"`
	// Response is written back to the gateway verbatim; PayTR and iyzico
	// require an exact acknowledgement string.
	Response     string `json:"-"`
	ResponseCode int    `json:"-"`
	Raw          string `json:"-"`
}

// GatewayModule collects payments for invoices.
type GatewayModule interface {
	Meta() Meta
	Type() GatewayType
	// Checkout renders the payment step for an invoice.
	Checkout(ctx context.Context, req PaymentRequest) (PaymentForm, error)
}

// Capturer is implemented by gateways that can charge a stored token or card
// server side, which powers automatic recurring billing.
type Capturer interface {
	Capture(ctx context.Context, req PaymentRequest) (CaptureResult, error)
}

// Tokeniser is implemented by gateways that can vault a card.
type Tokeniser interface {
	Tokenise(ctx context.Context, req PaymentRequest) (TokenResult, error)
	DeleteToken(ctx context.Context, cfg GatewayConfig, token string) error
}

// Refunder is implemented by gateways supporting programmatic refunds.
type Refunder interface {
	Refund(ctx context.Context, cfg GatewayConfig, transactionID string, amount decimal.Decimal, currency string) (RefundResult, error)
}

// WebhookHandler is implemented by gateways that call back asynchronously.
type WebhookHandler interface {
	// HandleWebhook validates and normalises an inbound callback. The module
	// is responsible for verifying the request's authenticity.
	HandleWebhook(ctx context.Context, cfg GatewayConfig, r *http.Request) (WebhookResult, error)
}
