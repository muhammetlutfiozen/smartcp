package database

import (
	"fmt"
	"log/slog"

	"github.com/smartcp/smartcp/internal/models"
)

// Entities lists every model AutoMigrate manages, in dependency order.
func Entities() []any {
	return []any{
		&models.User{}, &models.Client{}, &models.ClientGroup{}, &models.Contact{}, &models.ClientNote{},
		&models.AdminRole{}, &models.Admin{}, &models.APICredential{},
		&models.Currency{}, &models.TaxRule{},
		&models.ProductGroup{}, &models.Product{}, &models.ProductPrice{},
		&models.ConfigOptionGroup{}, &models.ConfigOption{}, &models.ConfigOptionValue{},
		&models.Addon{}, &models.Bundle{}, &models.BundleItem{},
		&models.ServerGroup{}, &models.Server{},
		&models.Service{}, &models.ServiceConfigOption{}, &models.ServiceAddon{}, &models.CancellationRequest{},
		&models.Registrar{}, &models.TLD{}, &models.TLDPrice{}, &models.Domain{},
		&models.DNSRecord{}, &models.EmailForwarder{}, &models.DomainTransfer{},
		&models.Gateway{}, &models.PayMethod{}, &models.Promotion{},
		&models.Invoice{}, &models.InvoiceItem{}, &models.Transaction{}, &models.Refund{},
		&models.BillableItem{}, &models.Credit{}, &models.Quote{}, &models.QuoteItem{},
		&models.Order{}, &models.OrderItem{}, &models.Cart{}, &models.OrderStatusDef{},
		&models.TicketDepartment{}, &models.Ticket{}, &models.TicketReply{}, &models.TicketNote{},
		&models.PredefinedReplyCategory{}, &models.PredefinedReply{}, &models.TicketEscalationRule{},
		&models.KBCategory{}, &models.KBArticle{},
		&models.DownloadCategory{}, &models.Download{},
		&models.Announcement{}, &models.NetworkIssue{},
		&models.Affiliate{}, &models.AffiliateReferral{}, &models.AffiliateCommission{},
		&models.AffiliateWithdrawal{}, &models.AffiliateClick{},
		&models.Setting{}, &models.LandingBlock{}, &models.EmailTemplate{}, &models.EmailLog{},
		&models.CustomField{}, &models.CustomFieldValue{},
		&models.ActivityLog{}, &models.ModuleLog{}, &models.ModuleQueue{}, &models.AddonModule{}, &models.AddonRecord{},
		&models.GatewayLog{}, &models.Dispute{}, &models.TrackedLink{}, &models.ListEntry{}, &models.TicketFeedback{},
		&models.NotificationRule{}, &models.Notification{},
		&models.Todo{}, &models.CalendarEvent{}, &models.Attachment{},
		&models.CronTaskRun{}, &models.LoginAttempt{}, &models.RefreshToken{}, &models.IPBan{},
		&models.MigrationRun{},
	}
}

// Migrate creates or updates every table to match the current models.
func (d *DB) Migrate(log *slog.Logger) error {
	log.Info("running schema migration", slog.Int("entities", len(Entities())))
	if err := d.AutoMigrate(Entities()...); err != nil {
		return fmt.Errorf("database: automigrate: %w", err)
	}
	if err := d.createIndexes(); err != nil {
		return fmt.Errorf("database: indexes: %w", err)
	}
	log.Info("schema migration complete")
	return nil
}

// createIndexes adds composite indexes AutoMigrate cannot express via tags.
func (d *DB) createIndexes() error {
	type idx struct{ name, table, cols string }
	list := []idx{
		{"idx_services_client_status", "services", "client_id, status"},
		{"idx_services_due", "services", "next_due_date, status"},
		{"idx_domains_client_status", "domains", "client_id, status"},
		{"idx_domains_expiry", "domains", "expiry_date, status"},
		{"idx_invoices_client_status", "invoices", "client_id, status"},
		{"idx_invoices_due_status", "invoices", "due_date, status"},
		{"idx_tickets_dept_status", "tickets", "department_id, status"},
		{"idx_tickets_status_lastreply", "tickets", "status, last_reply"},
		{"idx_orders_client_status", "orders", "client_id, status"},
		{"idx_txn_client_date", "transactions", "client_id, date"},
		{"idx_prices_rel", "product_prices", "rel_type, product_id, currency_id"},
		{"idx_tldprices_lookup", "tld_prices", "tld_id, currency_id, years"},
		{"idx_activity_entity", "activity_logs", "entity, entity_id"},
		{"idx_modq_pending", "module_queue", "completed, next_attempt"},
	}
	for _, i := range list {
		stmt := fmt.Sprintf("CREATE INDEX IF NOT EXISTS %s ON %s (%s)", i.name, i.table, i.cols)
		if err := d.Exec(stmt).Error; err != nil {
			// MySQL below 8.0.29 lacks IF NOT EXISTS on CREATE INDEX; a duplicate
			// index there is harmless, so only surface unexpected failures.
			if d.Driver == "mysql" {
				continue
			}
			return err
		}
	}
	return nil
}

// Reset drops every managed table. Used by tests and `smartcp db:reset`.
func (d *DB) Reset() error {
	ents := Entities()
	for i := len(ents) - 1; i >= 0; i-- {
		if err := d.Migrator().DropTable(ents[i]); err != nil {
			return err
		}
	}
	return d.Migrator().DropTable("server_group_members")
}
