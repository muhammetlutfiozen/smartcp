// Package services holds the Smart CP business logic: everything that sits
// between the HTTP handlers and the datastore.
package services

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"gorm.io/gorm"

	"github.com/smartcp/smartcp/internal/auth"
	"github.com/smartcp/smartcp/internal/config"
	"github.com/smartcp/smartcp/internal/database"
	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/modules"
	"github.com/smartcp/smartcp/internal/secrets"
)

// Container wires every service together and is the single dependency the
// HTTP layer receives.
type Container struct {
	DB       *database.DB
	Cfg      *config.Config
	Log      *slog.Logger
	Cipher   *secrets.Cipher
	Tokens   *auth.TokenIssuer
	Registry *modules.Registry

	Settings     *SettingsService
	Activity     *ActivityService
	Auth         *AuthService
	Clients      *ClientService
	Products     *ProductService
	Pricing      *PricingService
	Invoices     *InvoiceService
	Payments     *PaymentService
	Orders       *OrderService
	Provisioning *ProvisioningService
	Domains      *DomainService
	Tickets      *TicketService
	Affiliates   *AffiliateService
	Mail         *MailService
	Notify       *NotifyService
	ModuleAdmin  *ModuleService
	Reports      *ReportService
	Support      *SupportService
	Storage      *StorageService
	Upgrades     *UpgradeService
	CustomFields *CustomFieldService
	Marketing    *MarketingService
	Exports      *ExportService
	Bundles      *BundleService
	Addons       *AddonService
	MailPipe     *MailPipeService
}

// New builds the service container and its shared dependencies.
func New(db *database.DB, cfg *config.Config, log *slog.Logger) (*Container, error) {
	cipher, err := secrets.New(cfg.App.EncKey)
	if err != nil {
		return nil, fmt.Errorf("services: cipher: %w", err)
	}

	c := &Container{
		DB:       db,
		Cfg:      cfg,
		Log:      log,
		Cipher:   cipher,
		Tokens:   auth.NewTokenIssuer(cfg.Auth),
		Registry: modules.Default,
	}

	c.Settings = &SettingsService{c: c}
	c.Activity = &ActivityService{c: c}
	c.Mail = &MailService{c: c}
	c.Notify = &NotifyService{c: c}
	c.Auth = &AuthService{c: c}
	c.Clients = &ClientService{c: c}
	c.Pricing = &PricingService{c: c}
	c.Products = &ProductService{c: c}
	c.Invoices = &InvoiceService{c: c}
	c.Payments = &PaymentService{c: c}
	c.Provisioning = &ProvisioningService{c: c}
	c.Domains = &DomainService{c: c}
	c.Orders = &OrderService{c: c}
	c.Tickets = &TicketService{c: c}
	c.Affiliates = &AffiliateService{c: c}
	c.ModuleAdmin = &ModuleService{c: c}
	c.Reports = &ReportService{c: c}
	c.Support = &SupportService{c: c}
	c.Storage = &StorageService{c: c}
	c.Upgrades = &UpgradeService{c: c}
	c.CustomFields = &CustomFieldService{c: c}
	c.Marketing = &MarketingService{c: c}
	c.Exports = &ExportService{c: c}
	c.Bundles = &BundleService{c: c}
	c.Addons = &AddonService{c: c}
	c.MailPipe = &MailPipeService{c: c}

	// Warm the settings cache up front. SQLite runs on a single connection, so
	// a cold settings read that lands inside a transaction would deadlock:
	// priming here means that first read always happens outside one.
	c.Settings.Warm(context.Background())

	// Every remote module call is persisted so support staff can debug
	// provisioning and payment failures without server access.
	modules.SetLogHook(func(entry modules.LogEntry) {
		go c.recordModuleLog(entry)
	})

	return c, nil
}

func (c *Container) recordModuleLog(entry modules.LogEntry) {
	log := models.ModuleLog{
		Date:       time.Now(),
		Module:     entry.Module,
		Action:     entry.Action,
		Request:    entry.Request,
		Response:   entry.Response,
		Success:    entry.Success,
		DurationMS: entry.DurationMS,
	}
	if err := c.DB.Create(&log).Error; err != nil {
		c.Log.Warn("module log yazılamadı", slog.String("error", err.Error()))
	}
}

// Tx runs fn inside a database transaction, rolling back on error.
func (c *Container) Tx(ctx context.Context, fn func(tx *gorm.DB) error) error {
	return c.DB.WithContext(ctx).Transaction(fn)
}

// Now returns the current time in the configured application timezone.
func (c *Container) Now() time.Time {
	loc, err := time.LoadLocation(c.Cfg.App.Timezone)
	if err != nil {
		return time.Now()
	}
	return time.Now().In(loc)
}

// Today returns midnight of the current day, which is the granularity billing
// dates use.
func (c *Container) Today() time.Time {
	n := c.Now()
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, n.Location())
}
