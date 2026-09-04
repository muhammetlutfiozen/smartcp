// Package whmcs migrates a live WHMCS installation into Smart CP. It reads the
// source database directly, so no WHMCS licence or API access is required.
package whmcs

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/services"
)

// Options configures a migration run.
type Options struct {
	// DSN is the MySQL connection string of the WHMCS database.
	DSN string
	// CCHash is the WHMCS cc_encryption_hash, needed to read stored secrets.
	CCHash string
	// DryRun reports what would be imported without writing anything.
	DryRun bool
	// Only limits the run to the named steps.
	Only []string
	// Skip excludes the named steps.
	Skip []string
	// BatchSize controls how many source rows are read at a time.
	BatchSize int
	// Progress receives human readable progress lines.
	Progress func(line string)
}

// Migrator imports a WHMCS database.
type Migrator struct {
	src  *sql.DB
	svc  *services.Container
	log  *slog.Logger
	opts Options

	mu sync.Mutex
	// maps translate a WHMCS primary key into the Smart CP one, per entity.
	maps map[string]map[uint]uint
	// dryID hands out placeholder identifiers during a rehearsal.
	dryID uint
	// absent caches legacy ids a rehearsal confirmed are gone from the source.
	absent map[string]map[uint]bool
	// counters records how many rows each step imported.
	counters map[string]int
	warnings []string
}

// Report summarises a migration run.
type Report struct {
	Counters map[string]int `json:"counters"`
	Warnings []string       `json:"warnings"`
	Duration string         `json:"duration"`
	DryRun   bool           `json:"dry_run"`
}

// step is one migration unit. Order matters: later steps depend on the id maps
// earlier ones populate.
type step struct {
	name  string
	title string
	run   func(ctx context.Context) error
}

// New opens the source database and prepares a migrator.
func New(svc *services.Container, opts Options) (*Migrator, error) {
	if strings.TrimSpace(opts.DSN) == "" {
		return nil, fmt.Errorf("whmcs: kaynak veritabanı bağlantı adresi (DSN) gerekli")
	}
	if opts.BatchSize <= 0 {
		opts.BatchSize = 500
	}

	dsn := opts.DSN
	// parseTime keeps WHMCS date columns readable as time.Time.
	if !strings.Contains(dsn, "parseTime") {
		sep := "?"
		if strings.Contains(dsn, "?") {
			sep = "&"
		}
		dsn += sep + "parseTime=true&charset=utf8mb4&loc=UTC"
	}

	src, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, fmt.Errorf("whmcs: kaynak veritabanına bağlanılamadı: %w", err)
	}
	src.SetMaxOpenConns(4)
	src.SetConnMaxLifetime(time.Hour)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := src.PingContext(ctx); err != nil {
		src.Close()
		return nil, fmt.Errorf("whmcs: kaynak veritabanı yanıt vermiyor: %w", err)
	}

	return &Migrator{
		src:      src,
		svc:      svc,
		log:      svc.Log.With(slog.String("component", "whmcs-migration")),
		opts:     opts,
		maps:     map[string]map[uint]uint{},
		absent:   map[string]map[uint]bool{},
		counters: map[string]int{},
	}, nil
}

// Close releases the source connection.
func (m *Migrator) Close() error { return m.src.Close() }

// steps returns the migration plan in dependency order.
func (m *Migrator) steps() []step {
	return []step{
		{"currencies", "Para birimleri", m.importCurrencies},
		{"tax", "Vergi kuralları", m.importTaxRules},
		{"settings", "Sistem ayarları", m.importSettings},
		{"admins", "Yöneticiler ve roller", m.importAdmins},
		{"client_groups", "Müşteri grupları", m.importClientGroups},
		{"clients", "Müşteriler", m.importClients},
		{"contacts", "İletişim kayıtları", m.importContacts},
		{"servers", "Sunucular", m.importServers},
		{"product_groups", "Ürün grupları", m.importProductGroups},
		{"products", "Ürünler", m.importProducts},
		{"config_options", "Yapılandırılabilir seçenekler", m.importConfigOptions},
		{"addons", "Ek hizmetler", m.importAddons},
		{"pricing", "Fiyatlandırma", m.importPricing},
		{"registrars", "Kayıt firmaları", m.importRegistrars},
		{"tlds", "Alan adı uzantıları", m.importTLDs},
		{"gateways", "Ödeme yöntemleri", m.importGateways},
		{"promotions", "Promosyon kodları", m.importPromotions},
		{"services", "Hizmetler", m.importServices},
		{"service_options", "Hizmet seçenekleri", m.importServiceOptions},
		{"service_addons", "Hizmet ek paketleri", m.importServiceAddons},
		{"domains", "Alan adları", m.importDomains},
		{"orders", "Siparişler", m.importOrders},
		{"invoices", "Faturalar", m.importInvoices},
		{"transactions", "Ödeme işlemleri", m.importTransactions},
		{"credits", "Bakiye hareketleri", m.importCredits},
		{"billable_items", "Faturalanabilir kalemler", m.importBillableItems},
		{"quotes", "Teklifler", m.importQuotes},
		{"ticket_departments", "Destek departmanları", m.importTicketDepartments},
		{"tickets", "Destek talepleri", m.importTickets},
		{"predefined_replies", "Hazır yanıtlar", m.importPredefinedReplies},
		{"knowledgebase", "Bilgi bankası", m.importKnowledgebase},
		{"downloads", "İndirmeler", m.importDownloads},
		{"announcements", "Duyurular", m.importAnnouncements},
		{"network_issues", "Ağ bildirimleri", m.importNetworkIssues},
		{"affiliates", "Ortaklık programı", m.importAffiliates},
		{"email_templates", "E-posta şablonları", m.importEmailTemplates},
		{"custom_fields", "Özel alanlar", m.importCustomFields},
		{"todos", "Görevler ve takvim", m.importTodos},
	}
}

// Plan returns the steps a run with the current options would execute.
func (m *Migrator) Plan() []string {
	var out []string
	for _, s := range m.steps() {
		if m.enabled(s.name) {
			out = append(out, s.name)
		}
	}
	return out
}

func (m *Migrator) enabled(name string) bool {
	if len(m.opts.Only) > 0 {
		for _, only := range m.opts.Only {
			if strings.EqualFold(strings.TrimSpace(only), name) {
				return true
			}
		}
		return false
	}
	for _, skip := range m.opts.Skip {
		if strings.EqualFold(strings.TrimSpace(skip), name) {
			return false
		}
	}
	return true
}

// Run executes the migration and returns a report.
func (m *Migrator) Run(ctx context.Context) (*Report, error) {
	started := time.Now()

	run := models.MigrationRun{
		Source: "whmcs", StartedAt: started, Status: "running", DryRun: m.opts.DryRun,
	}
	if err := m.svc.DB.WithContext(ctx).Create(&run).Error; err != nil {
		m.log.Warn("aktarım kaydı oluşturulamadı", slog.String("error", err.Error()))
	}

	for _, s := range m.steps() {
		if !m.enabled(s.name) {
			continue
		}
		select {
		case <-ctx.Done():
			return m.finish(ctx, &run, started, ctx.Err())
		default:
		}

		m.progress(fmt.Sprintf("→ %s aktarılıyor…", s.title))
		if err := s.run(ctx); err != nil {
			// A missing table means that WHMCS release did not have the
			// feature; that is not a failure of the migration as a whole.
			if isMissingTable(err) {
				m.warn(fmt.Sprintf("%s: kaynak tablo bulunamadı, atlandı", s.title))
				continue
			}
			return m.finish(ctx, &run, started, fmt.Errorf("%s: %w", s.title, err))
		}
		m.progress(fmt.Sprintf("   %s: %d kayıt", s.title, m.counters[s.name]))
	}

	return m.finish(ctx, &run, started, nil)
}

func (m *Migrator) finish(ctx context.Context, run *models.MigrationRun, started time.Time, cause error) (*Report, error) {
	finished := time.Now()
	report := &Report{
		Counters: m.snapshotCounters(),
		Warnings: m.snapshotWarnings(),
		Duration: finished.Sub(started).Round(time.Second).String(),
		DryRun:   m.opts.DryRun,
	}

	if run.ID > 0 {
		run.FinishedAt = &finished
		run.Status = "completed"
		if cause != nil {
			run.Status = "failed"
			run.Error = cause.Error()
		}
		counters := models.JSONMap{}
		for key, value := range report.Counters {
			counters[key] = value
		}
		run.Counters = counters
		run.Warnings = strings.Join(report.Warnings, "\n")
		m.svc.DB.WithContext(ctx).Save(run)
	}
	return report, cause
}

func (m *Migrator) snapshotCounters() map[string]int {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]int, len(m.counters))
	for key, value := range m.counters {
		out[key] = value
	}
	return out
}

func (m *Migrator) snapshotWarnings() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := append([]string{}, m.warnings...)
	sort.Strings(out)
	return out
}

// count records that a step imported n more rows.
func (m *Migrator) count(step string, n int) {
	m.mu.Lock()
	m.counters[step] += n
	m.mu.Unlock()
}

// warn records a non-fatal problem.
func (m *Migrator) warn(message string) {
	m.mu.Lock()
	// Cap the list so a systematic issue cannot exhaust memory.
	if len(m.warnings) < 500 {
		m.warnings = append(m.warnings, message)
	}
	m.mu.Unlock()
	m.log.Warn(message)
}

func (m *Migrator) progress(line string) {
	if m.opts.Progress != nil {
		m.opts.Progress(line)
	}
	m.log.Info(line)
}

// remember stores a legacy-to-new id mapping.
func (m *Migrator) remember(entity string, legacyID, newID uint) {
	if legacyID == 0 || newID == 0 {
		return
	}
	m.mu.Lock()
	if m.maps[entity] == nil {
		m.maps[entity] = map[uint]uint{}
	}
	m.maps[entity][legacyID] = newID
	m.mu.Unlock()
}

// lookup resolves a legacy id, falling back to the database when the map is
// cold (for example when a step is re-run on its own).
func (m *Migrator) lookup(ctx context.Context, entity string, legacyID uint) uint {
	if legacyID == 0 {
		return 0
	}
	m.mu.Lock()
	if mapping, ok := m.maps[entity]; ok {
		if newID, found := mapping[legacyID]; found {
			m.mu.Unlock()
			return newID
		}
	}
	m.mu.Unlock()

	table, ok := legacyTables[entity]
	if !ok {
		return 0
	}
	var id uint
	row := m.svc.DB.WithContext(ctx).Table(table).
		Select("id").Where("legacy_id = ?", legacyID).Limit(1).Row()
	if err := row.Scan(&id); err != nil {
		if m.opts.DryRun && m.sourceHas(ctx, entity, legacyID) {
			// A rehearsal writes nothing, so the parent a real import would
			// have created is not there to be found. Stand in for it — and
			// keep the same placeholder for the same legacy row, so the
			// relationships stay consistent across steps. Without this every
			// child row is skipped and the run reports a small fraction of
			// the real volume, which is the one number a dry run is for.
			placeholder := m.nextDryID()
			m.remember(entity, legacyID, placeholder)
			return placeholder
		}
		return 0
	}
	m.remember(entity, legacyID, id)
	return id
}

// legacyTables maps an entity name onto the Smart CP table holding legacy_id.
var legacyTables = map[string]string{
	"client":        "clients",
	"user":          "users",
	"admin":         "admins",
	"admin_role":    "admin_roles",
	"client_group":  "client_groups",
	"contact":       "contacts",
	"server":        "servers",
	"product_group": "product_groups",
	"product":       "products",
	"addon":         "addons",
	"config_group":  "config_option_groups",
	"config_option": "config_options",
	"config_value":  "config_option_values",
	"currency":      "currencies",
	"tld":           "tlds",
	"service":       "services",
	"domain":        "domains",
	"order":         "orders",
	"invoice":       "invoices",
	"ticket":        "tickets",
	"department":    "ticket_departments",
	"promotion":     "promotions",
	"affiliate":     "affiliates",
	"kb_category":   "kb_categories",
	"kb_article":    "kb_articles",
	"download_cat":  "download_categories",
	"quote":         "quotes",
}

// sourceTables names the WHMCS table each entity is read from. A rehearsal
// consults it to tell two cases apart: a parent a real import would create
// (stand in for it) and one that is simply not in the source, whose children
// the real import skips. WHMCS databases accumulate the second kind — invoice
// lines whose invoice was deleted, services pointing at a removed client.
var sourceTables = map[string]string{
	"client":        "tblclients",
	"user":          "tblclients",
	"admin":         "tbladmins",
	"client_group":  "tblclientgroups",
	"contact":       "tblcontacts",
	"server":        "tblservers",
	"product_group": "tblproductgroups",
	"product":       "tblproducts",
	"addon":         "tbladdons",
	"config_group":  "tblproductconfiggroups",
	"config_option": "tblproductconfigoptions",
	"config_value":  "tblproductconfigoptionssub",
	"currency":      "tblcurrencies",
	"tld":           "tbldomainpricing",
	"service":       "tblhosting",
	"domain":        "tbldomains",
	"order":         "tblorders",
	"invoice":       "tblinvoices",
	"ticket":        "tbltickets",
	"department":    "tblticketdepartments",
	"promotion":     "tblpromotions",
	"affiliate":     "tblaffiliates",
	"kb_category":   "tblknowledgebasecats",
	"kb_article":    "tblknowledgebase",
	"quote":         "tblquotes",
}

// sourceHas reports whether the source still holds a row. Misses are cached:
// an orphaned parent is usually referenced by many children.
func (m *Migrator) sourceHas(ctx context.Context, entity string, legacyID uint) bool {
	table, ok := sourceTables[entity]
	if !ok {
		// An entity nobody mapped is assumed present, so an oversight here
		// under-reports nothing.
		return true
	}

	m.mu.Lock()
	if seen, ok := m.absent[entity][legacyID]; ok {
		m.mu.Unlock()
		return !seen
	}
	m.mu.Unlock()

	var found uint
	err := m.src.QueryRowContext(ctx,
		"SELECT 1 FROM `"+table+"` WHERE id = ? LIMIT 1", legacyID).Scan(&found)
	missing := err != nil

	m.mu.Lock()
	if m.absent[entity] == nil {
		m.absent[entity] = map[uint]bool{}
	}
	m.absent[entity][legacyID] = missing
	m.mu.Unlock()

	return !missing
}

// dryRunIDBase keeps rehearsal identifiers clear of anything a real import
// would produce, so a stray one is obvious in debug output.
const dryRunIDBase = 1 << 24

// nextDryID hands out a placeholder identifier for a rehearsal. Nothing is
// written with it; it exists only to populate the legacy→new maps.
func (m *Migrator) nextDryID() uint {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.dryID == 0 {
		m.dryID = dryRunIDBase
	}
	m.dryID++
	return m.dryID
}

// insert writes a record unless this is a dry run, and records the mapping.
func (m *Migrator) insert(ctx context.Context, entity string, legacyID uint, record any, idOf func() uint) error {
	if m.opts.DryRun {
		// A rehearsal still has to hand out identifiers. Every later step
		// resolves its parent through lookup(); with no mapping it skips the
		// row, and the run reports a fraction of the real volume — which is
		// the one number a dry run exists to produce.
		m.remember(entity, legacyID, m.nextDryID())
		return nil
	}
	if err := m.svc.DB.WithContext(ctx).Create(record).Error; err != nil {
		return err
	}
	m.remember(entity, legacyID, idOf())
	return nil
}

// alreadyImported reports whether a legacy row was imported before, which makes
// the whole migration safe to re-run.
func (m *Migrator) alreadyImported(ctx context.Context, table string, legacyID uint) (uint, bool) {
	if legacyID == 0 {
		return 0, false
	}
	var id uint
	row := m.svc.DB.WithContext(ctx).Table(table).
		Select("id").Where("legacy_id = ?", legacyID).Limit(1).Row()
	if err := row.Scan(&id); err != nil || id == 0 {
		return 0, false
	}
	return id, true
}

// query runs a source query, tolerating columns a given WHMCS version lacks.
func (m *Migrator) query(ctx context.Context, sqlText string, args ...any) (*sql.Rows, error) {
	rows, err := m.src.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// tableExists reports whether the source database has a table.
func (m *Migrator) tableExists(ctx context.Context, table string) bool {
	var name string
	err := m.src.QueryRowContext(ctx,
		"SELECT table_name FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name = ? LIMIT 1",
		table).Scan(&name)
	return err == nil
}

// isMissingTable reports whether an error is MySQL's "table doesn't exist".
func isMissingTable(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "doesn't exist") ||
		strings.Contains(msg, "unknown table") ||
		strings.Contains(msg, "error 1146")
}

// parseUint converts a nullable numeric column.
func parseUint(v sql.NullString) uint {
	if !v.Valid {
		return 0
	}
	n, err := strconv.ParseUint(strings.TrimSpace(v.String), 10, 64)
	if err != nil {
		return 0
	}
	return uint(n)
}

// Inspect counts the rows in every source table the migration reads, so an
// operator can see the scale of the job before committing to it.
func (m *Migrator) Inspect(ctx context.Context) (map[string]int, error) {
	tables := []string{
		"tblclients", "tblcontacts", "tbladmins", "tbladminroles", "tblclientgroups",
		"tblproductgroups", "tblproducts", "tblpricing", "tbladdons",
		"tblproductconfiggroups", "tblproductconfigoptions", "tblproductconfigoptionssub",
		"tblservers", "tblservergroups", "tblhosting", "tblhostingconfigoptions",
		"tblhostingaddons", "tbldomains", "tbldomainpricing", "tblregistrars",
		"tblorders", "tblinvoices", "tblinvoiceitems", "tblaccounts", "tblcredit",
		"tblbillableitems", "tblquotes", "tblquoteitems", "tblpaymentgateways",
		"tblpromotions", "tblcurrencies", "tbltax", "tblconfiguration",
		"tblticketdepartments", "tbltickets", "tblticketreplies", "tblticketnotes",
		"tblticketpredefinedreplies", "tblknowledgebase", "tblknowledgebasecats",
		"tbldownloads", "tblannouncements", "tblnetworkissues",
		"tblaffiliates", "tblaffiliatespending", "tblemailtemplates",
		"tblcustomfields", "tblcustomfieldsvalues", "tbltodolist", "tblcalendar",
	}

	out := map[string]int{}
	for _, table := range tables {
		if !m.tableExists(ctx, table) {
			continue
		}
		var count int
		if err := m.src.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table).Scan(&count); err != nil {
			continue
		}
		out[table] = count
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("whmcs: kaynak veritabanında WHMCS tabloları bulunamadı")
	}
	return out, nil
}
