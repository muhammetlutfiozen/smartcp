package modules

import "context"

// NotificationLevel classifies the urgency of an outbound notification.
type NotificationLevel string

// Notification levels.
const (
	LevelInfo    NotificationLevel = "info"
	LevelSuccess NotificationLevel = "success"
	LevelWarning NotificationLevel = "warning"
	LevelError   NotificationLevel = "error"
)

// NotificationConfig carries a notification provider's decrypted settings.
type NotificationConfig struct {
	Provider string
	Params   Params
}

// Notification is a message to deliver to an external channel.
type Notification struct {
	Title      string            `json:"title"`
	Message    string            `json:"message"`
	Level      NotificationLevel `json:"level"`
	URL        string            `json:"url,omitempty"`
	Recipients []string          `json:"recipients,omitempty"`
	Attributes map[string]string `json:"attributes,omitempty"`
}

// NotificationModule delivers events to an external channel.
type NotificationModule interface {
	Meta() Meta
	Send(ctx context.Context, cfg NotificationConfig, n Notification) error
	Test(ctx context.Context, cfg NotificationConfig) error
}

// FraudConfig carries a fraud module's decrypted settings.
type FraudConfig struct {
	Module string
	Params Params
}

// FraudRequest is the order data submitted for screening.
type FraudRequest struct {
	Config    FraudConfig
	OrderID   uint
	ClientID  uint
	Email     string
	FirstName string
	LastName  string
	Company   string
	Address1  string
	Address2  string
	City      string
	State     string
	PostCode  string
	Country   string
	Phone     string
	IPAddress string
	Amount    string
	Currency  string
	Domain    string
	CardLast4 string
	CardBIN   string
}

// FraudDecision is the screening outcome.
type FraudDecision string

// Fraud decisions.
const (
	FraudAccept FraudDecision = "accept"
	FraudReview FraudDecision = "review"
	FraudReject FraudDecision = "reject"
)

// FraudResult is a fraud module's verdict on an order.
type FraudResult struct {
	Decision FraudDecision  `json:"decision"`
	Score    float64        `json:"score"`
	Reason   string         `json:"reason"`
	Details  map[string]any `json:"details,omitempty"`
}

// FraudModule screens orders for fraud risk.
type FraudModule interface {
	Meta() Meta
	Screen(ctx context.Context, req FraudRequest) (FraudResult, error)
}

// AddonConfig carries an addon module's decrypted settings together with the
// host services it is allowed to use.
type AddonConfig struct {
	Module string
	Params Params
	// Store persists the addon's own records. It is never nil when the addon
	// is invoked through the host; guard anyway in unit tests.
	Store AddonStore
	// Host exposes mail delivery and platform metrics.
	Host AddonHost
}

// AddonPage is a UI surface an addon contributes to the admin area.
type AddonPage struct {
	Slug  string `json:"slug"`
	Title string `json:"title"`
	Icon  string `json:"icon"`
	// Permission gates the page; empty means every admin may open it.
	Permission string `json:"permission,omitempty"`
}

// AddonModule extends the admin area with new features.
type AddonModule interface {
	Meta() Meta
	// Activate runs first-time setup, typically creating tables.
	Activate(ctx context.Context, cfg AddonConfig) error
	// Deactivate reverses Activate.
	Deactivate(ctx context.Context, cfg AddonConfig) error
	// Pages lists the admin screens the addon contributes.
	Pages() []AddonPage
	// Handle serves an addon action, returning JSON-serialisable data.
	Handle(ctx context.Context, cfg AddonConfig, action string, payload map[string]any) (any, error)
}

// CronAware is implemented by addon modules that need periodic work.
type CronAware interface {
	RunCron(ctx context.Context, cfg AddonConfig) error
}
