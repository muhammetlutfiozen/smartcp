package admin

import (
	"archive/zip"
	"bytes"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/smartcp/smartcp/internal/auth"
	"github.com/smartcp/smartcp/internal/config"
	"github.com/smartcp/smartcp/internal/database"
	"github.com/smartcp/smartcp/internal/handlers"
	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/services"
)

// startedAt is when this process came up, for the system information screen.
var startedAt = time.Now()

// ----------------------------------------------------------------- users

// Users lists the login accounts. A user is the person who signs in; a client
// is the billing account they own or were invited to, so one user may reach
// several clients and a client may have several users.
func (h *Handler) Users(w http.ResponseWriter, r *http.Request) {
	listRecords[models.User](h, w, r, crudOptions{
		Entity: "user", Searchable: []string{"email", "first_name", "last_name"},
		Sortable: []string{"id", "email", "last_login_at", "created_at"},
	})
}

// UserPassword sets a new password for a login account, for when a customer
// is locked out and support resets it over the phone.
func (h *Handler) UserPassword(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		Password string `json:"password" validate:"required,min=8,max=128"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	hash, err := auth.HashPassword(req.Password, h.cfg.Auth.BcryptCost)
	if err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	if err := h.svc.DB.WithContext(r.Context()).Model(&models.User{}).Where("id = ?", id).
		Update("password_hash", hash).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	// Any session the old password opened should not outlive it.
	h.svc.DB.WithContext(r.Context()).Where("user_id = ?", id).Delete(&models.RefreshToken{})
	h.svc.Activity.Recordf(r.Context(), "user.password", "user", id, "Kullanıcı parolası sıfırlandı")
	httpx.Message(w, "Parola güncellendi")
}

// UserUpdate changes the flags staff manage on a login account: verification
// and two-factor. Everything else belongs to the user.
func (h *Handler) UserUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		EmailVerified  *bool `json:"email_verified"`
		ResetTwoFactor bool  `json:"reset_two_factor"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	updates := map[string]any{}
	if req.EmailVerified != nil {
		updates["email_verified"] = *req.EmailVerified
	}
	if req.ResetTwoFactor {
		updates["two_factor"] = false
		updates["two_factor_secret"] = ""
		updates["recovery_codes"] = models.StringList{}
	}
	if len(updates) == 0 {
		httpx.Message(w, "Değişiklik yok")
		return
	}
	if err := h.svc.DB.WithContext(r.Context()).Model(&models.User{}).Where("id = ?", id).
		Updates(updates).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	h.svc.Activity.Recordf(r.Context(), "user.update", "user", id, "Kullanıcı hesabı güncellendi")
	httpx.Message(w, "Kullanıcı güncellendi")
}

// -------------------------------------------------------- service addons

// ServiceAddons lists every addon sold on a service, across all clients.
func (h *Handler) ServiceAddons(w http.ResponseWriter, r *http.Request) {
	listRecords[models.ServiceAddon](h, w, r, crudOptions{
		Entity: "service_addon", Sortable: []string{"id", "next_due_date", "status"},
		Preload: []string{"Addon", "Service", "Service.Client"},
	})
}

// ----------------------------------------------------------------- orders

// CreateOrder places an order on a customer's behalf, the counterpart of
// "Yeni Sipariş Ekle". It runs the same pricing and invoicing path the store
// does, so staff cannot produce an order the customer could not have.
func (h *Handler) CreateOrder(w http.ResponseWriter, r *http.Request) {
	var req struct {
		services.PlaceInput
		ClientID uint `json:"client_id" validate:"required"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	in := req.PlaceInput
	in.ClientID = req.ClientID
	in.IPAddress = httpx.ClientIP(r, h.cfg.HTTP.TrustedProxies)
	result, err := h.svc.Orders.Place(r.Context(), in)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	h.svc.Activity.Recordf(r.Context(), "order.create", "order", result.Order.ID,
		"Müşteri adına sipariş oluşturuldu: %s", result.Order.Number)
	httpx.Created(w, result)
}

// ---------------------------------------------------------------- reports

// InvoiceTotals is the accountant's summary of invoices.
func (h *Handler) InvoiceTotals(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Insights.InvoiceTotalsFor(r.Context(), httpx.QueryInt(r, "year", 0))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, out)
}

// DailyPerformance is the per-day activity report.
func (h *Handler) DailyPerformance(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Insights.DailyPerformance(r.Context(), httpx.QueryInt(r, "days", 30))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, out)
}

// IncomeForecast projects recurring income by month.
func (h *Handler) IncomeForecast(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Insights.IncomeForecast(r.Context(), httpx.QueryInt(r, "months", 12))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, out)
}

// AnnualIncome is the month-by-month income of one year.
func (h *Handler) AnnualIncome(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Insights.AnnualIncome(r.Context(), httpx.QueryInt(r, "year", 0))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, out)
}

// NewCustomers lists sign-ups in a window with what they bought.
func (h *Handler) NewCustomers(w http.ResponseWriter, r *http.Request) {
	from, to := reportWindow(r, h.svc.Today())
	out, err := h.svc.Insights.NewCustomers(r.Context(), from, to)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, out)
}

// TicketFeedbackReport aggregates customer ratings.
func (h *Handler) TicketFeedbackReport(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Insights.TicketFeedback(r.Context())
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, out)
}

// InvoiceExport zips the PDFs of every invoice issued in a window, which is
// what an accountant asks for at the end of the month.
func (h *Handler) InvoiceExport(w http.ResponseWriter, r *http.Request) {
	from, to := reportWindow(r, h.svc.Today())
	q := h.svc.DB.WithContext(r.Context()).
		Where("invoice_date >= ? AND invoice_date < ? AND status <> ?", from, to, models.InvoiceDraft)
	if status := httpx.QueryStr(r, "status"); status != "" {
		q = q.Where("status = ?", status)
	}
	var invoices []models.Invoice
	if err := q.Order("invoice_date asc").Limit(1000).Find(&invoices).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	if len(invoices) == 0 {
		httpx.Error(w, r, httpx.NotFound("Bu aralıkta fatura yok"))
		return
	}

	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	for _, invoice := range invoices {
		document, filename, err := h.svc.Invoices.InvoicePDF(r.Context(), invoice.ID)
		if err != nil {
			continue
		}
		entry, err := archive.Create(filename)
		if err != nil {
			continue
		}
		_, _ = entry.Write(document)
	}
	if err := archive.Close(); err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	name := fmt.Sprintf("faturalar-%s-%s.zip", from.Format("20060102"), to.AddDate(0, 0, -1).Format("20060102"))
	h.svc.Activity.Recordf(r.Context(), "invoice.export", "invoice", 0,
		"%d fatura PDF olarak dışa aktarıldı", len(invoices))
	handlers.ServeAttachment(w, name, "application/zip", int64(buffer.Len()), &buffer, false)
}

// reportWindow reads from/to dates, defaulting to the current month.
func reportWindow(r *http.Request, today time.Time) (time.Time, time.Time) {
	from := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location())
	to := from.AddDate(0, 1, 0)
	if raw := httpx.QueryStr(r, "from"); raw != "" {
		if parsed, err := time.ParseInLocation("2006-01-02", raw, today.Location()); err == nil {
			from = parsed
		}
	}
	if raw := httpx.QueryStr(r, "to"); raw != "" {
		if parsed, err := time.ParseInLocation("2006-01-02", raw, today.Location()); err == nil {
			// The "to" date is inclusive in the UI.
			to = parsed.AddDate(0, 0, 1)
		}
	}
	return from, to
}

// --------------------------------------------------------------- disputes

// Disputes lists chargebacks and their state.
func (h *Handler) Disputes(w http.ResponseWriter, r *http.Request) {
	listRecords[models.Dispute](h, w, r, crudOptions{
		Entity: "dispute", Searchable: []string{"transaction_id", "reason"},
		Sortable: []string{"opened_at", "status", "amount"}, Preload: []string{"Invoice", "Client"},
	})
}

// UpdateDispute records the outcome of a case.
func (h *Handler) UpdateDispute(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		Status string `json:"status" validate:"required,oneof=open won lost withdrawn"`
		Notes  string `json:"notes" validate:"max=5000"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	updates := map[string]any{"status": req.Status, "notes": req.Notes}
	if req.Status != "open" {
		updates["resolved_at"] = time.Now()
	} else {
		updates["resolved_at"] = nil
	}
	if err := h.svc.DB.WithContext(r.Context()).Model(&models.Dispute{}).Where("id = ?", id).
		Updates(updates).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	h.svc.Activity.Recordf(r.Context(), "dispute.update", "dispute", id, "Anlaşmazlık durumu: %s", req.Status)
	httpx.Message(w, "Anlaşmazlık güncellendi")
}

// GatewayLogs lists the callbacks payment gateways sent.
func (h *Handler) GatewayLogs(w http.ResponseWriter, r *http.Request) {
	listRecords[models.GatewayLog](h, w, r, crudOptions{
		Entity: "gateway_log", Searchable: []string{"reference", "message", "gateway"},
		Sortable: []string{"received_at", "gateway", "status"},
	})
}

// ---------------------------------------------------------- tracked links

// TrackedLinks lists the redirect links and their click counts.
func (h *Handler) TrackedLinks(w http.ResponseWriter, r *http.Request) {
	listRecords[models.TrackedLink](h, w, r, crudOptions{
		Entity: "tracked_link", Searchable: []string{"name", "slug", "target_url"},
		Sortable: []string{"id", "clicks", "name", "last_click"},
	})
}

// SaveTrackedLink creates or updates a redirect link.
func (h *Handler) SaveTrackedLink(w http.ResponseWriter, r *http.Request) {
	var link models.TrackedLink
	if err := httpx.Decode(r, &link); err != nil {
		httpx.Error(w, r, err)
		return
	}
	link.Slug = services.Slugify(strings.TrimSpace(link.Slug))
	if link.Slug == "" {
		link.Slug = services.Slugify(link.Name)
	}
	if link.Slug == "" || !strings.HasPrefix(strings.ToLower(link.TargetURL), "http") {
		httpx.Error(w, r, httpx.BadRequest("Kısa ad ve http(s) ile başlayan hedef adres gerekli"))
		return
	}
	db := h.svc.DB.WithContext(r.Context())
	var err error
	if link.ID == 0 {
		err = database.CreateWithFlags(db, &link)
	} else {
		// Clicks are counted by the redirect, never rewritten from a form.
		err = db.Model(&link).Select("Name", "Slug", "TargetURL", "Active").Updates(&link).Error
	}
	if err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.OK(w, link)
}

// DeleteTrackedLink removes a redirect link.
func (h *Handler) DeleteTrackedLink(w http.ResponseWriter, r *http.Request) {
	deleteRecord[models.TrackedLink](h, w, r, crudOptions{Entity: "tracked_link"})
}

// ------------------------------------------------------------ list entries

// listKinds names the simple lists the settings screens manage.
var listKinds = map[string]bool{
	"banned_email": true, "security_question": true, "spam_filter": true,
}

// ListEntries lists one kind of simple list.
func (h *Handler) ListEntries(w http.ResponseWriter, r *http.Request) {
	kind := handlers.Param(r, "kind")
	if !listKinds[kind] {
		httpx.Error(w, r, httpx.NotFound("Bilinmeyen liste: "+kind))
		return
	}
	var rows []models.ListEntry
	if err := h.svc.DB.WithContext(r.Context()).Where("kind = ?", kind).
		Order("sort_order asc, id asc").Find(&rows).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.OK(w, rows)
}

// SaveListEntry creates or updates a list row.
func (h *Handler) SaveListEntry(w http.ResponseWriter, r *http.Request) {
	kind := handlers.Param(r, "kind")
	if !listKinds[kind] {
		httpx.Error(w, r, httpx.NotFound("Bilinmeyen liste: "+kind))
		return
	}
	var entry models.ListEntry
	if err := httpx.Decode(r, &entry); err != nil {
		httpx.Error(w, r, err)
		return
	}
	entry.Kind = kind
	entry.Value = strings.TrimSpace(entry.Value)
	if entry.Value == "" {
		httpx.Error(w, r, httpx.BadRequest("Değer boş olamaz"))
		return
	}
	db := h.svc.DB.WithContext(r.Context())
	var err error
	if entry.ID == 0 {
		err = database.CreateWithFlags(db, &entry)
	} else {
		err = db.Save(&entry).Error
	}
	if err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.OK(w, entry)
}

// DeleteListEntry removes a list row.
func (h *Handler) DeleteListEntry(w http.ResponseWriter, r *http.Request) {
	deleteRecord[models.ListEntry](h, w, r, crudOptions{Entity: "list_entry"})
}

// IPBans lists blocked addresses.
func (h *Handler) IPBans(w http.ResponseWriter, r *http.Request) {
	listRecords[models.IPBan](h, w, r, crudOptions{
		Entity: "ip_ban", Searchable: []string{"ip_address", "reason"}, Sortable: []string{"id", "expires_at"},
	})
}

// SaveIPBan blocks an address, optionally until a date.
func (h *Handler) SaveIPBan(w http.ResponseWriter, r *http.Request) {
	var ban models.IPBan
	if err := httpx.Decode(r, &ban); err != nil {
		httpx.Error(w, r, err)
		return
	}
	ban.IPAddress = strings.TrimSpace(ban.IPAddress)
	if ban.IPAddress == "" {
		httpx.Error(w, r, httpx.BadRequest("IP adresi gerekli"))
		return
	}
	ban.AdminID = auth.FromRequest(r).ID
	if err := h.svc.DB.WithContext(r.Context()).Save(&ban).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	h.svc.Activity.Recordf(r.Context(), "ip.ban", "ip_ban", ban.ID, "IP yasaklandı: %s", ban.IPAddress)
	httpx.OK(w, ban)
}

// DeleteIPBan lifts a block.
func (h *Handler) DeleteIPBan(w http.ResponseWriter, r *http.Request) {
	deleteRecord[models.IPBan](h, w, r, crudOptions{Entity: "ip_ban"})
}

// OrderStatuses lists the order status definitions.
func (h *Handler) OrderStatuses(w http.ResponseWriter, r *http.Request) {
	listRecords[models.OrderStatusDef](h, w, r, crudOptions{
		Entity: "order_status", Sortable: []string{"sort_order", "title"},
	})
}

// SaveOrderStatus creates or updates a status definition.
func (h *Handler) SaveOrderStatus(w http.ResponseWriter, r *http.Request) {
	saveRecord[models.OrderStatusDef](h, w, r, crudOptions{Entity: "order_status"})
}

// DeleteOrderStatus removes a status definition.
func (h *Handler) DeleteOrderStatus(w http.ResponseWriter, r *http.Request) {
	deleteRecord[models.OrderStatusDef](h, w, r, crudOptions{Entity: "order_status"})
}

// Bundles lists product bundles with their items.
func (h *Handler) Bundles(w http.ResponseWriter, r *http.Request) {
	listRecords[models.Bundle](h, w, r, crudOptions{
		Entity: "bundle", Searchable: []string{"name"}, Sortable: []string{"id", "name"},
		Preload: []string{"Items"},
	})
}

// SaveBundle creates or updates a bundle and replaces its items.
func (h *Handler) SaveBundle(w http.ResponseWriter, r *http.Request) {
	var bundle models.Bundle
	if err := httpx.Decode(r, &bundle); err != nil {
		httpx.Error(w, r, err)
		return
	}
	items := bundle.Items
	bundle.Items = nil
	err := h.svc.Tx(r.Context(), func(tx *gorm.DB) error {
		if bundle.ID == 0 {
			if err := database.CreateWithFlags(tx, &bundle); err != nil {
				return err
			}
		} else if err := tx.Omit("Items").Save(&bundle).Error; err != nil {
			return err
		}
		if err := tx.Where("bundle_id = ?", bundle.ID).Delete(&models.BundleItem{}).Error; err != nil {
			return err
		}
		for i := range items {
			items[i].ID = 0
			items[i].BundleID = bundle.ID
			if err := tx.Create(&items[i]).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	bundle.Items = items
	h.svc.Activity.Recordf(r.Context(), "bundle.save", "bundle", bundle.ID, "Paket kaydedildi: %s", bundle.Name)
	httpx.OK(w, bundle)
}

// DeleteBundle removes a bundle and its items.
func (h *Handler) DeleteBundle(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	h.svc.DB.WithContext(r.Context()).Where("bundle_id = ?", id).Delete(&models.BundleItem{})
	deleteRecord[models.Bundle](h, w, r, crudOptions{Entity: "bundle"})
}

// ------------------------------------------------------------------ tools

// Whois runs a registry lookup.
func (h *Handler) Whois(w http.ResponseWriter, r *http.Request) {
	record, err := h.svc.Insights.Whois(r.Context(), httpx.QueryStr(r, "domain"))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, map[string]string{"record": record})
}

// DNSLookup resolves a host's records.
func (h *Handler) DNSLookup(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Insights.DNSLookup(r.Context(), httpx.QueryStr(r, "host"))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, out)
}

// DatabaseStatus reports tables, row counts and size.
func (h *Handler) DatabaseStatus(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Insights.DatabaseStatus(r.Context())
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, out)
}

// Cleanup prunes old logs and expired records now.
func (h *Handler) Cleanup(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Insights.Cleanup(r.Context())
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, out)
}

// SystemInfo is the environment the panel runs in — what a support engineer
// asks for first.
func (h *Handler) SystemInfo(w http.ResponseWriter, r *http.Request) {
	var lastRun models.CronTaskRun
	h.svc.DB.WithContext(r.Context()).Order("started_at desc").First(&lastRun)
	hostname, _ := os.Hostname()
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)

	httpx.OK(w, map[string]any{
		"version":       h.cfg.App.Version,
		"environment":   h.cfg.App.Env,
		"go_version":    runtime.Version(),
		"os":            runtime.GOOS + "/" + runtime.GOARCH,
		"hostname":      hostname,
		"started_at":    startedAt,
		"uptime_sec":    int(time.Since(startedAt).Seconds()),
		"database":      h.cfg.Database.Driver,
		"mail_driver":   h.cfg.Mail.Driver,
		"timezone":      h.cfg.App.Timezone,
		"goroutines":    runtime.NumGoroutine(),
		"memory_mb":     memory.Alloc / 1024 / 1024,
		"modules":       h.svc.Registry.Count(),
		"last_cron_run": lastRun.StartedAt,
		"last_cron":     lastRun.Task,
		"app_url":       h.cfg.App.URL,
		"client_url":    h.cfg.App.ClientURL,
	})
}

// DatabaseBackup streams a copy of the database. SQLite is copied with
// VACUUM INTO, which is safe while the server runs; MySQL and PostgreSQL use
// their own dump tools when they are installed alongside the panel.
func (h *Handler) DatabaseBackup(w http.ResponseWriter, r *http.Request) {
	stamp := time.Now().Format("20060102-150405")
	ctx := r.Context()

	switch h.cfg.Database.Driver {
	case "sqlite":
		target, err := os.CreateTemp("", "smartcp-backup-*.db")
		if err != nil {
			httpx.Error(w, r, httpx.FromDB(err))
			return
		}
		target.Close()
		defer os.Remove(target.Name())
		if err := h.svc.DB.WithContext(ctx).Exec("VACUUM INTO ?", target.Name()).Error; err != nil {
			httpx.Error(w, r, httpx.BadRequest("Yedek alınamadı: "+err.Error()))
			return
		}
		file, err := os.Open(target.Name())
		if err != nil {
			httpx.Error(w, r, httpx.FromDB(err))
			return
		}
		defer file.Close()
		info, _ := file.Stat()
		h.svc.Activity.Recordf(ctx, "system.backup", "system", 0, "Veritabanı yedeği indirildi")
		handlers.ServeAttachment(w, "smartcp-"+stamp+".db", "application/octet-stream", info.Size(), file, false)

	case "mysql", "postgres":
		tool, args := dumpCommand(h.cfg.Database)
		if _, err := exec.LookPath(tool); err != nil {
			httpx.Error(w, r, httpx.BadRequest(tool+" bu sunucuda kurulu değil; yedeği veritabanı sunucusundan alın"))
			return
		}
		cmd := exec.CommandContext(ctx, tool, args...)
		// Both tools read the password from the environment, which keeps it out
		// of the process list.
		passwordVar := "MYSQL_PWD"
		if h.cfg.Database.Driver == "postgres" {
			passwordVar = "PGPASSWORD"
		}
		cmd.Env = append(os.Environ(), passwordVar+"="+h.cfg.Database.Password)
		var out, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &stderr
		if err := cmd.Run(); err != nil {
			httpx.Error(w, r, httpx.BadRequest("Yedek alınamadı: "+strings.TrimSpace(stderr.String())))
			return
		}
		h.svc.Activity.Recordf(ctx, "system.backup", "system", 0, "Veritabanı yedeği indirildi")
		handlers.ServeAttachment(w, "smartcp-"+stamp+".sql", "application/sql", int64(out.Len()), &out, false)

	default:
		httpx.Error(w, r, httpx.BadRequest("Bu sürücü için yedekleme desteklenmiyor"))
	}
}

// dumpCommand builds the dump invocation for a networked database. The
// password is never part of argv (where every local user could read it); the
// caller passes it through PGPASSWORD / MYSQL_PWD.
func dumpCommand(cfg config.Database) (string, []string) {
	port := cfg.Port
	if cfg.Driver == "postgres" {
		if port == 0 {
			port = 5432
		}
		return "pg_dump", []string{
			"--no-owner", "--no-privileges", "-h", cfg.Host, "-p", fmt.Sprint(port),
			"-U", cfg.User, cfg.Name,
		}
	}
	if port == 0 {
		port = 3306
	}
	return "mysqldump", []string{
		"--single-transaction", "--routines", "--triggers",
		"-h", cfg.Host, "-P", fmt.Sprint(port), "-u", cfg.User, cfg.Name,
	}
}
