package services

import (
	"context"
	"fmt"
	"net"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
)

// InsightService produces the reports and system views the admin area's
// Reports and Tools menus need beyond the dashboard: daily performance,
// income forecasting, annual income, customer growth, ticket feedback, invoice
// totals, database status and the WHOIS / DNS lookup tools.
type InsightService struct{ c *Container }

// DayPoint is one day of the performance report.
type DayPoint struct {
	Date     string       `json:"date"`
	Orders   int64        `json:"orders"`
	Revenue  models.Money `json:"revenue"`
	Tickets  int64        `json:"tickets"`
	Signups  int64        `json:"signups"`
	Invoices int64        `json:"invoices"`
}

// DailyPerformance reports orders, revenue, tickets and signups per day over
// the last n days, oldest first.
func (s *InsightService) DailyPerformance(ctx context.Context, days int) ([]DayPoint, error) {
	if days <= 0 || days > 366 {
		days = 30
	}
	db := s.c.DB.WithContext(ctx)
	today := s.c.Today()
	out := make([]DayPoint, 0, days)
	for i := days - 1; i >= 0; i-- {
		from := today.AddDate(0, 0, -i)
		to := from.AddDate(0, 0, 1)
		point := DayPoint{Date: from.Format("2006-01-02")}
		db.Model(&models.Order{}).Where("date >= ? AND date < ?", from, to).Count(&point.Orders)
		db.Model(&models.Ticket{}).Where("date >= ? AND date < ?", from, to).Count(&point.Tickets)
		db.Model(&models.Client{}).Where("created_at >= ? AND created_at < ?", from, to).Count(&point.Signups)
		db.Model(&models.Invoice{}).Where("invoice_date >= ? AND invoice_date < ?", from, to).Count(&point.Invoices)
		point.Revenue = s.c.Reports.sumTransactions(ctx, from, to)
		out = append(out, point)
	}
	return out, nil
}

// ForecastMonth is one month of projected recurring income.
type ForecastMonth struct {
	Month    string       `json:"month"`
	Services models.Money `json:"services"`
	Domains  models.Money `json:"domains"`
	Total    models.Money `json:"total"`
	Count    int          `json:"count"`
}

// IncomeForecast projects the next n months from what is due to renew: every
// active service and domain is placed in the month its next due date falls,
// then rolled forward by its billing cycle. Cancellations and failed
// renewals are not predicted, so this is a ceiling rather than a promise.
func (s *InsightService) IncomeForecast(ctx context.Context, months int) ([]ForecastMonth, error) {
	if months <= 0 || months > 24 {
		months = 12
	}
	start := time.Date(s.c.Today().Year(), s.c.Today().Month(), 1, 0, 0, 0, 0, s.c.Today().Location())
	end := start.AddDate(0, months, 0)

	buckets := make([]ForecastMonth, months)
	for i := range buckets {
		buckets[i].Month = start.AddDate(0, i, 0).Format("2006-01")
	}
	index := func(at time.Time) int {
		if at.Before(start) {
			at = start
		}
		return (at.Year()-start.Year())*12 + int(at.Month()-start.Month())
	}

	var services []models.Service
	s.c.DB.WithContext(ctx).
		Where("status = ? AND billing_cycle <> ? AND do_not_renew = ?", models.SvcActive, models.CycleOneTime, false).
		Find(&services)
	for _, svc := range services {
		if svc.NextDueDate == nil {
			continue
		}
		step := cycleMonths(svc.BillingCycle)
		if step == 0 {
			continue
		}
		for at := *svc.NextDueDate; at.Before(end); at = at.AddDate(0, step, 0) {
			i := index(at)
			if i < 0 || i >= months {
				continue
			}
			buckets[i].Services = buckets[i].Services.Add(svc.Recurring)
			buckets[i].Count++
		}
	}

	var domains []models.Domain
	s.c.DB.WithContext(ctx).Where("status = ? AND do_not_renew = ?", models.DomainActive, false).Find(&domains)
	for _, domain := range domains {
		if domain.NextDueDate == nil {
			continue
		}
		years := domain.RegistrationPeriod
		if years <= 0 {
			years = 1
		}
		for at := *domain.NextDueDate; at.Before(end); at = at.AddDate(years, 0, 0) {
			i := index(at)
			if i < 0 || i >= months {
				continue
			}
			buckets[i].Domains = buckets[i].Domains.Add(domain.Recurring)
			buckets[i].Count++
		}
	}
	for i := range buckets {
		buckets[i].Total = buckets[i].Services.Add(buckets[i].Domains)
	}
	return buckets, nil
}

// cycleMonths converts a billing cycle to its length in months.
func cycleMonths(cycle models.BillingCycle) int {
	switch cycle {
	case models.CycleMonthly:
		return 1
	case models.CycleQuarterly:
		return 3
	case models.CycleSemiAnnually:
		return 6
	case models.CycleAnnually:
		return 12
	case models.CycleBiennially:
		return 24
	case models.CycleTriennially:
		return 36
	}
	return 0
}

// MonthPoint is one month of a yearly report.
type MonthPoint struct {
	Month    string       `json:"month"`
	Income   models.Money `json:"income"`
	Refunds  models.Money `json:"refunds"`
	Net      models.Money `json:"net"`
	Invoices int64        `json:"invoices"`
	Clients  int64        `json:"clients"`
}

// AnnualIncome breaks a year into months of collected income and refunds.
func (s *InsightService) AnnualIncome(ctx context.Context, year int) ([]MonthPoint, error) {
	if year == 0 {
		year = s.c.Today().Year()
	}
	db := s.c.DB.WithContext(ctx)
	loc := s.c.Today().Location()
	out := make([]MonthPoint, 0, 12)
	for month := time.January; month <= time.December; month++ {
		from := time.Date(year, month, 1, 0, 0, 0, 0, loc)
		to := from.AddDate(0, 1, 0)
		point := MonthPoint{Month: from.Format("2006-01")}
		var income, refunds struct{ Total decimal.Decimal }
		db.Model(&models.Transaction{}).Select("COALESCE(SUM(amount), 0) AS total").
			Where("date >= ? AND date < ? AND amount > 0", from, to).Scan(&income)
		db.Model(&models.Transaction{}).Select("COALESCE(SUM(amount), 0) AS total").
			Where("date >= ? AND date < ? AND amount < 0", from, to).Scan(&refunds)
		point.Income, point.Refunds = income.Total, refunds.Total.Abs()
		point.Net = point.Income.Sub(point.Refunds)
		db.Model(&models.Invoice{}).Where("status = ? AND date_paid >= ? AND date_paid < ?",
			models.InvoicePaid, from, to).Count(&point.Invoices)
		db.Model(&models.Client{}).Where("created_at >= ? AND created_at < ?", from, to).Count(&point.Clients)
		out = append(out, point)
	}
	return out, nil
}

// NewCustomers lists the clients who signed up in a window, with what they
// have bought since, so the operator can see where growth comes from.
func (s *InsightService) NewCustomers(ctx context.Context, from, to time.Time) ([]map[string]any, error) {
	var clients []models.Client
	if err := s.c.DB.WithContext(ctx).
		Where("created_at >= ? AND created_at < ?", from, to).
		Order("created_at desc").Limit(500).Find(&clients).Error; err != nil {
		return nil, httpx.FromDB(err)
	}
	out := make([]map[string]any, 0, len(clients))
	for _, client := range clients {
		var services, orders int64
		var paid struct{ Total decimal.Decimal }
		s.c.DB.WithContext(ctx).Model(&models.Service{}).Where("client_id = ?", client.ID).Count(&services)
		s.c.DB.WithContext(ctx).Model(&models.Order{}).Where("client_id = ?", client.ID).Count(&orders)
		s.c.DB.WithContext(ctx).Model(&models.Transaction{}).Select("COALESCE(SUM(amount), 0) AS total").
			Where("client_id = ?", client.ID).Scan(&paid)
		out = append(out, map[string]any{
			"id": client.ID, "name": client.DisplayName(), "email": client.Email,
			"country": client.Country, "created_at": client.CreatedAt, "status": client.Status,
			"services": services, "orders": orders, "paid": paid.Total, "currency": client.Currency,
		})
	}
	return out, nil
}

// FeedbackSummary is the ticket rating report.
type FeedbackSummary struct {
	Average  float64                 `json:"average"`
	Count    int64                   `json:"count"`
	ByRating map[int]int64           `json:"by_rating"`
	ByStaff  []map[string]any        `json:"by_staff"`
	Recent   []models.TicketFeedback `json:"recent"`
}

// TicketFeedback aggregates customer ratings overall and per staff member.
func (s *InsightService) TicketFeedback(ctx context.Context) (*FeedbackSummary, error) {
	db := s.c.DB.WithContext(ctx)
	out := &FeedbackSummary{ByRating: map[int]int64{}, ByStaff: []map[string]any{}}

	var rows []models.TicketFeedback
	if err := db.Preload("Ticket").Order("date desc").Find(&rows).Error; err != nil {
		return nil, httpx.FromDB(err)
	}
	if len(rows) == 0 {
		return out, nil
	}

	total := 0
	perStaff := map[uint][]int{}
	for _, row := range rows {
		total += row.Rating
		out.ByRating[row.Rating]++
		perStaff[row.AdminID] = append(perStaff[row.AdminID], row.Rating)
	}
	out.Count = int64(len(rows))
	out.Average = float64(total) / float64(len(rows))
	if len(rows) > 20 {
		out.Recent = rows[:20]
	} else {
		out.Recent = rows
	}

	for adminID, ratings := range perStaff {
		sum := 0
		for _, r := range ratings {
			sum += r
		}
		name := "—"
		var admin models.Admin
		if adminID > 0 && db.First(&admin, adminID).Error == nil {
			name = strings.TrimSpace(admin.FirstName + " " + admin.LastName)
		}
		out.ByStaff = append(out.ByStaff, map[string]any{
			"admin_id": adminID, "name": name, "count": len(ratings),
			"average": float64(sum) / float64(len(ratings)),
		})
	}
	sort.Slice(out.ByStaff, func(i, j int) bool {
		return out.ByStaff[i]["average"].(float64) > out.ByStaff[j]["average"].(float64)
	})
	return out, nil
}

// InvoiceTotals is the "Toplamlar" screen: how much is out, paid and lost,
// broken down the way an accountant asks for it.
type InvoiceTotals struct {
	ByStatus   []map[string]any `json:"by_status"`
	ByCurrency []map[string]any `json:"by_currency"`
	ByMonth    []map[string]any `json:"by_month"`
	Year       int              `json:"year"`
}

// InvoiceTotalsFor sums invoices by status and currency, plus a monthly
// breakdown of the given year.
func (s *InsightService) InvoiceTotalsFor(ctx context.Context, year int) (*InvoiceTotals, error) {
	if year == 0 {
		year = s.c.Today().Year()
	}
	db := s.c.DB.WithContext(ctx)
	out := &InvoiceTotals{Year: year}

	type statusRow struct {
		Status string
		Count  int64
		Total  decimal.Decimal
		Paid   decimal.Decimal
	}
	var byStatus []statusRow
	db.Model(&models.Invoice{}).
		Select("status, COUNT(*) AS count, COALESCE(SUM(total),0) AS total, COALESCE(SUM(amount_paid),0) AS paid").
		Group("status").Order("status").Scan(&byStatus)
	for _, row := range byStatus {
		out.ByStatus = append(out.ByStatus, map[string]any{
			"status": row.Status, "count": row.Count, "total": row.Total, "paid": row.Paid,
			"outstanding": row.Total.Sub(row.Paid),
		})
	}

	type currencyRow struct {
		Currency string
		Count    int64
		Total    decimal.Decimal
		Paid     decimal.Decimal
	}
	var byCurrency []currencyRow
	db.Model(&models.Invoice{}).
		Select("currency, COUNT(*) AS count, COALESCE(SUM(total),0) AS total, COALESCE(SUM(amount_paid),0) AS paid").
		Group("currency").Order("currency").Scan(&byCurrency)
	for _, row := range byCurrency {
		out.ByCurrency = append(out.ByCurrency, map[string]any{
			"currency": row.Currency, "count": row.Count, "total": row.Total, "paid": row.Paid,
		})
	}

	loc := s.c.Today().Location()
	for month := time.January; month <= time.December; month++ {
		from := time.Date(year, month, 1, 0, 0, 0, 0, loc)
		to := from.AddDate(0, 1, 0)
		var issued, paid struct {
			Count int64
			Total decimal.Decimal
		}
		db.Model(&models.Invoice{}).Select("COUNT(*) AS count, COALESCE(SUM(total),0) AS total").
			Where("invoice_date >= ? AND invoice_date < ? AND status <> ?", from, to, models.InvoiceDraft).Scan(&issued)
		db.Model(&models.Invoice{}).Select("COUNT(*) AS count, COALESCE(SUM(total),0) AS total").
			Where("status = ? AND date_paid >= ? AND date_paid < ?", models.InvoicePaid, from, to).Scan(&paid)
		out.ByMonth = append(out.ByMonth, map[string]any{
			"month": from.Format("2006-01"), "issued_count": issued.Count, "issued_total": issued.Total,
			"paid_count": paid.Count, "paid_total": paid.Total,
		})
	}
	if out.ByStatus == nil {
		out.ByStatus = []map[string]any{}
	}
	if out.ByCurrency == nil {
		out.ByCurrency = []map[string]any{}
	}
	return out, nil
}

// TableStat is one table of the database status screen.
type TableStat struct {
	Name string `json:"name"`
	Rows int64  `json:"rows"`
}

// DatabaseStatus counts rows per table. Sizes are only known for SQLite,
// where the file is the database; the other drivers report rows alone.
func (s *InsightService) DatabaseStatus(ctx context.Context) (map[string]any, error) {
	tables, err := s.c.DB.Migrator().GetTables()
	if err != nil {
		return nil, httpx.FromDB(err)
	}
	sort.Strings(tables)
	stats := make([]TableStat, 0, len(tables))
	var totalRows int64
	for _, table := range tables {
		var count int64
		s.c.DB.WithContext(ctx).Table(table).Count(&count)
		stats = append(stats, TableStat{Name: table, Rows: count})
		totalRows += count
	}
	out := map[string]any{
		"driver": s.c.Cfg.Database.Driver, "tables": stats, "table_count": len(tables), "rows": totalRows,
	}
	if s.c.Cfg.Database.Driver == "sqlite" {
		if size, err := fileSize(s.c.Cfg.Database.Path); err == nil {
			out["size_bytes"] = size
			out["path"] = s.c.Cfg.Database.Path
		}
	}
	return out, nil
}

// Cleanup prunes logs and expired records the way the weekly task does, on
// demand, and reports what went.
func (s *InsightService) Cleanup(ctx context.Context) (map[string]int64, error) {
	out := map[string]int64{}
	db := s.c.DB.WithContext(ctx)
	deleted, err := s.c.Activity.Prune(ctx, 180*24*time.Hour)
	if err != nil {
		return nil, httpx.FromDB(err)
	}
	out["activity_log"] = deleted

	cutoff := time.Now().AddDate(0, 0, -7)
	if res := db.Where("expires_at < ? OR revoked_at < ?", cutoff, cutoff).Delete(&models.RefreshToken{}); res.Error == nil {
		out["sessions"] = res.RowsAffected
	}
	if res := db.Where("expires_at < ?", time.Now()).Delete(&models.Cart{}); res.Error == nil {
		out["carts"] = res.RowsAffected
	}
	if res := db.Where("completed = ? AND updated_at < ?", true, time.Now().AddDate(0, -1, 0)).Delete(&models.ModuleQueue{}); res.Error == nil {
		out["module_queue"] = res.RowsAffected
	}
	if res := db.Where("date < ?", time.Now().AddDate(0, -3, 0)).Delete(&models.EmailLog{}); res.Error == nil {
		out["email_log"] = res.RowsAffected
	}
	if res := db.Where("received_at < ?", time.Now().AddDate(0, -3, 0)).Delete(&models.GatewayLog{}); res.Error == nil {
		out["gateway_log"] = res.RowsAffected
	}
	if res := db.Where("date < ?", time.Now().AddDate(0, -1, 0)).Delete(&models.LoginAttempt{}); res.Error == nil {
		out["login_attempts"] = res.RowsAffected
	}
	if res := db.Where("read_at IS NOT NULL AND read_at < ?", time.Now().AddDate(0, -1, 0)).Delete(&models.Notification{}); res.Error == nil {
		out["notifications"] = res.RowsAffected
	}
	s.c.Activity.Recordf(ctx, "system.cleanup", "system", 0, "Sistem temizliği elle çalıştırıldı")
	return out, nil
}

// Whois asks the registry for a domain's record. IANA names the authoritative
// server for the extension; the record itself comes from that server, and a
// referral in it (common for .com/.net) is followed once.
func (s *InsightService) Whois(ctx context.Context, domain string) (string, error) {
	domain = strings.ToLower(strings.TrimSpace(domain))
	domain = strings.TrimPrefix(domain, "www.")
	if domain == "" || !strings.Contains(domain, ".") || strings.ContainsAny(domain, " /\\") {
		return "", httpx.BadRequest("Geçerli bir alan adı girin")
	}
	tld := domain[strings.LastIndex(domain, ".")+1:]

	iana, err := whoisQuery(ctx, "whois.iana.org", tld)
	if err != nil {
		return "", httpx.BadRequest("IANA sorgusu başarısız: " + err.Error())
	}
	server := whoisField(iana, "whois:")
	if server == "" {
		return "", httpx.BadRequest("Bu uzantı için WHOIS sunucusu bulunamadı: ." + tld)
	}
	record, err := whoisQuery(ctx, server, domain)
	if err != nil {
		return "", httpx.BadRequest("WHOIS sorgusu başarısız: " + err.Error())
	}
	// Thin registries (.com, .net) point at the registrar's server.
	if referral := whoisField(record, "Registrar WHOIS Server:"); referral != "" && referral != server {
		if detailed, err := whoisQuery(ctx, referral, domain); err == nil && strings.TrimSpace(detailed) != "" {
			record = record + "\n\n--- " + referral + " ---\n\n" + detailed
		}
	}
	return record, nil
}

func whoisQuery(ctx context.Context, server, query string) (string, error) {
	dialer := net.Dialer{Timeout: 8 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(server, "43"))
	if err != nil {
		return "", err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(12 * time.Second))
	if _, err := fmt.Fprintf(conn, "%s\r\n", query); err != nil {
		return "", err
	}
	var b strings.Builder
	buf := make([]byte, 4096)
	for {
		n, err := conn.Read(buf)
		b.Write(buf[:n])
		if err != nil {
			break
		}
		if b.Len() > 256<<10 {
			break
		}
	}
	return b.String(), nil
}

// whoisField pulls one "key: value" line out of a WHOIS record.
func whoisField(record, key string) string {
	for _, line := range strings.Split(record, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(strings.ToLower(trimmed), strings.ToLower(key)) {
			return strings.TrimSpace(trimmed[len(key):])
		}
	}
	return ""
}

// DNSLookup resolves the records a support agent checks first when a customer
// says "my site is down": addresses, mail, nameservers and TXT.
func (s *InsightService) DNSLookup(ctx context.Context, host string) (map[string]any, error) {
	host = strings.ToLower(strings.TrimSpace(host))
	host = strings.TrimPrefix(strings.TrimPrefix(host, "https://"), "http://")
	host = strings.SplitN(host, "/", 2)[0]
	if host == "" || strings.ContainsAny(host, " \\") {
		return nil, httpx.BadRequest("Geçerli bir alan adı girin")
	}
	resolver := net.Resolver{}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	out := map[string]any{"host": host}
	if addrs, err := resolver.LookupHost(ctx, host); err == nil {
		out["a"] = addrs
	} else {
		out["a"] = []string{}
		out["a_error"] = err.Error()
	}
	mx := []string{}
	if records, err := resolver.LookupMX(ctx, host); err == nil {
		for _, r := range records {
			mx = append(mx, fmt.Sprintf("%d %s", r.Pref, strings.TrimSuffix(r.Host, ".")))
		}
	}
	out["mx"] = mx
	ns := []string{}
	if records, err := resolver.LookupNS(ctx, host); err == nil {
		for _, r := range records {
			ns = append(ns, strings.TrimSuffix(r.Host, "."))
		}
	}
	out["ns"] = ns
	txt := []string{}
	if records, err := resolver.LookupTXT(ctx, host); err == nil {
		txt = records
	}
	out["txt"] = txt
	if cname, err := resolver.LookupCNAME(ctx, host); err == nil && strings.TrimSuffix(cname, ".") != host {
		out["cname"] = strings.TrimSuffix(cname, ".")
	}
	return out, nil
}

func fileSize(path string) (int64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}
