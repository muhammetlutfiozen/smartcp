package services

import (
	"context"
	"time"

	"github.com/shopspring/decimal"

	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
)

// ReportService produces the admin dashboard figures and financial reports.
type ReportService struct{ c *Container }

// Dashboard is the admin home screen payload.
type Dashboard struct {
	Income          IncomeSummary    `json:"income"`
	Counts          EntityCounts     `json:"counts"`
	Revenue         []RevenuePoint   `json:"revenue_series"`
	RecentOrders    []models.Order   `json:"recent_orders"`
	RecentTickets   []models.Ticket  `json:"recent_tickets"`
	OverdueInvoices []models.Invoice `json:"overdue_invoices"`
	ExpiringDomains []models.Domain  `json:"expiring_domains"`
	ServerHealth    []models.Server  `json:"server_health"`
	Currency        string           `json:"currency"`
}

// IncomeSummary aggregates revenue over the standard reporting windows.
type IncomeSummary struct {
	Today       models.Money `json:"today"`
	Yesterday   models.Money `json:"yesterday"`
	ThisMonth   models.Money `json:"this_month"`
	LastMonth   models.Money `json:"last_month"`
	ThisYear    models.Money `json:"this_year"`
	Outstanding models.Money `json:"outstanding"`
	Overdue     models.Money `json:"overdue"`
	MRR         models.Money `json:"mrr"`
}

// EntityCounts is the headline record counts.
type EntityCounts struct {
	Clients           int64 `json:"clients"`
	ActiveClients     int64 `json:"active_clients"`
	Services          int64 `json:"services"`
	ActiveServices    int64 `json:"active_services"`
	SuspendedServices int64 `json:"suspended_services"`
	Domains           int64 `json:"domains"`
	PendingOrders     int64 `json:"pending_orders"`
	OpenTickets       int64 `json:"open_tickets"`
	UnpaidInvoices    int64 `json:"unpaid_invoices"`
	OverdueInvoices   int64 `json:"overdue_invoices"`
	ServersDown       int64 `json:"servers_down"`
}

// RevenuePoint is one day of collected revenue.
type RevenuePoint struct {
	Date   string       `json:"date"`
	Amount models.Money `json:"amount"`
	Count  int64        `json:"count"`
}

// Dashboard builds the admin home screen in one pass.
func (s *ReportService) Dashboard(ctx context.Context) (*Dashboard, error) {
	db := s.c.DB.WithContext(ctx)
	today := s.c.Today()
	currency := s.c.Pricing.Default(ctx)

	out := &Dashboard{Currency: currency.Code}

	// Income windows.
	out.Income.Today = s.sumTransactions(ctx, today, today.AddDate(0, 0, 1))
	out.Income.Yesterday = s.sumTransactions(ctx, today.AddDate(0, 0, -1), today)
	monthStart := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location())
	out.Income.ThisMonth = s.sumTransactions(ctx, monthStart, monthStart.AddDate(0, 1, 0))
	out.Income.LastMonth = s.sumTransactions(ctx, monthStart.AddDate(0, -1, 0), monthStart)
	yearStart := time.Date(today.Year(), 1, 1, 0, 0, 0, 0, today.Location())
	out.Income.ThisYear = s.sumTransactions(ctx, yearStart, yearStart.AddDate(1, 0, 0))

	var outstanding struct{ Total decimal.Decimal }
	db.Model(&models.Invoice{}).Select("COALESCE(SUM(total - amount_paid), 0) AS total").
		Where("status = ?", models.InvoiceUnpaid).Scan(&outstanding)
	out.Income.Outstanding = outstanding.Total

	var overdue struct{ Total decimal.Decimal }
	db.Model(&models.Invoice{}).Select("COALESCE(SUM(total - amount_paid), 0) AS total").
		Where("status = ? AND due_date < ?", models.InvoiceUnpaid, today).Scan(&overdue)
	out.Income.Overdue = overdue.Total
	out.Income.MRR = s.MRR(ctx)

	// Counts.
	db.Model(&models.Client{}).Count(&out.Counts.Clients)
	db.Model(&models.Client{}).Where("status = ?", models.ClientActive).Count(&out.Counts.ActiveClients)
	db.Model(&models.Service{}).Count(&out.Counts.Services)
	db.Model(&models.Service{}).Where("status = ?", models.SvcActive).Count(&out.Counts.ActiveServices)
	db.Model(&models.Service{}).Where("status = ?", models.SvcSuspended).Count(&out.Counts.SuspendedServices)
	db.Model(&models.Domain{}).Where("status = ?", models.DomainActive).Count(&out.Counts.Domains)
	db.Model(&models.Order{}).Where("status = ?", models.OrderPending).Count(&out.Counts.PendingOrders)
	db.Model(&models.Ticket{}).Where("status <> ?", models.TicketClosed).Count(&out.Counts.OpenTickets)
	db.Model(&models.Invoice{}).Where("status = ?", models.InvoiceUnpaid).Count(&out.Counts.UnpaidInvoices)
	db.Model(&models.Invoice{}).Where("status = ? AND due_date < ?", models.InvoiceUnpaid, today).
		Count(&out.Counts.OverdueInvoices)
	db.Model(&models.Server{}).Where("active = ? AND reachable = ?", true, false).
		Count(&out.Counts.ServersDown)

	series, err := s.RevenueSeries(ctx, today.AddDate(0, 0, -29), today.AddDate(0, 0, 1))
	if err == nil {
		out.Revenue = series
	}

	db.Preload("Client").Order("date desc").Limit(8).Find(&out.RecentOrders)
	db.Preload("Client").Preload("Department").
		Where("status <> ?", models.TicketClosed).
		Order("last_reply desc").Limit(8).Find(&out.RecentTickets)
	db.Preload("Client").Where("status = ? AND due_date < ?", models.InvoiceUnpaid, today).
		Order("due_date asc").Limit(8).Find(&out.OverdueInvoices)
	db.Preload("Client").Where("status = ? AND expiry_date <= ?",
		models.DomainActive, today.AddDate(0, 0, 30)).
		Order("expiry_date asc").Limit(8).Find(&out.ExpiringDomains)
	db.Where("active = ?", true).Order("reachable asc, name asc").Limit(10).Find(&out.ServerHealth)

	return out, nil
}

// sumTransactions totals incoming payments in a date window.
func (s *ReportService) sumTransactions(ctx context.Context, from, to time.Time) models.Money {
	var row struct{ Total decimal.Decimal }
	s.c.DB.WithContext(ctx).Model(&models.Transaction{}).
		Select("COALESCE(SUM(amount), 0) AS total").
		Where("date >= ? AND date < ?", from, to).Scan(&row)
	return row.Total
}

// RevenueSeries returns daily collected revenue between two dates.
func (s *ReportService) RevenueSeries(ctx context.Context, from, to time.Time) ([]RevenuePoint, error) {
	type row struct {
		Day   string
		Total decimal.Decimal
		Count int64
	}
	var rows []row

	// date() is understood by SQLite and MySQL; PostgreSQL needs a cast.
	expr := "DATE(date) AS day"
	if s.c.DB.Driver == "postgres" {
		expr = "CAST(date AS DATE) AS day"
	}

	err := s.c.DB.WithContext(ctx).Model(&models.Transaction{}).
		Select(expr+", COALESCE(SUM(amount), 0) AS total, COUNT(*) AS count").
		Where("date >= ? AND date < ?", from, to).
		Group("day").Order("day asc").Scan(&rows).Error
	if err != nil {
		return nil, httpx.Internal(err)
	}

	// Fill gaps so the chart has one point per day.
	byDay := map[string]row{}
	for _, r := range rows {
		key := r.Day
		if len(key) > 10 {
			key = key[:10]
		}
		byDay[key] = r
	}
	var out []RevenuePoint
	for d := from; d.Before(to); d = d.AddDate(0, 0, 1) {
		key := d.Format("2006-01-02")
		if r, ok := byDay[key]; ok {
			out = append(out, RevenuePoint{Date: key, Amount: r.Total, Count: r.Count})
			continue
		}
		out = append(out, RevenuePoint{Date: key, Amount: decimal.Zero})
	}
	return out, nil
}

// MRR estimates monthly recurring revenue from active recurring services.
func (s *ReportService) MRR(ctx context.Context) models.Money {
	type row struct {
		BillingCycle models.BillingCycle
		Total        decimal.Decimal
	}
	var rows []row
	s.c.DB.WithContext(ctx).Model(&models.Service{}).
		Select("billing_cycle, COALESCE(SUM(recurring), 0) AS total").
		Where("status = ?", models.SvcActive).
		Group("billing_cycle").Scan(&rows)

	mrr := decimal.Zero
	for _, r := range rows {
		months := r.BillingCycle.Months()
		if months <= 0 {
			continue
		}
		mrr = mrr.Add(r.Total.Div(decimal.NewFromInt(int64(months))))
	}
	return mrr.Round(2)
}

// IncomeByProduct reports revenue grouped by product.
type ProductRevenue struct {
	ProductID   uint         `json:"product_id"`
	ProductName string       `json:"product_name"`
	Services    int64        `json:"services"`
	Recurring   models.Money `json:"recurring_total"`
	MRR         models.Money `json:"mrr"`
}

// IncomeByProduct summarises recurring revenue per product.
func (s *ReportService) IncomeByProduct(ctx context.Context) ([]ProductRevenue, error) {
	type row struct {
		ProductID    uint
		ProductName  string
		BillingCycle models.BillingCycle
		Services     int64
		Total        decimal.Decimal
	}
	var rows []row
	err := s.c.DB.WithContext(ctx).Model(&models.Service{}).
		Select("services.product_id, products.name AS product_name, services.billing_cycle, "+
			"COUNT(*) AS services, COALESCE(SUM(services.recurring), 0) AS total").
		Joins("LEFT JOIN products ON products.id = services.product_id").
		Where("services.status = ?", models.SvcActive).
		Group("services.product_id, products.name, services.billing_cycle").
		Scan(&rows).Error
	if err != nil {
		return nil, httpx.Internal(err)
	}

	byProduct := map[uint]*ProductRevenue{}
	for _, r := range rows {
		entry, ok := byProduct[r.ProductID]
		if !ok {
			entry = &ProductRevenue{
				ProductID: r.ProductID, ProductName: r.ProductName,
				Recurring: decimal.Zero, MRR: decimal.Zero,
			}
			byProduct[r.ProductID] = entry
		}
		entry.Services += r.Services
		entry.Recurring = entry.Recurring.Add(r.Total)
		if months := r.BillingCycle.Months(); months > 0 {
			entry.MRR = entry.MRR.Add(r.Total.Div(decimal.NewFromInt(int64(months))))
		}
	}

	out := make([]ProductRevenue, 0, len(byProduct))
	for _, entry := range byProduct {
		entry.MRR = entry.MRR.Round(2)
		out = append(out, *entry)
	}
	return out, nil
}

// GatewayRevenue reports collected revenue per payment gateway.
type GatewayRevenue struct {
	Gateway string       `json:"gateway"`
	Count   int64        `json:"count"`
	Total   models.Money `json:"total"`
	Fees    models.Money `json:"fees"`
}

// IncomeByGateway summarises revenue per payment method in a date window.
func (s *ReportService) IncomeByGateway(ctx context.Context, from, to time.Time) ([]GatewayRevenue, error) {
	var out []GatewayRevenue
	err := s.c.DB.WithContext(ctx).Model(&models.Transaction{}).
		Select("gateway, COUNT(*) AS count, COALESCE(SUM(amount), 0) AS total, COALESCE(SUM(fees), 0) AS fees").
		Where("date >= ? AND date < ?", from, to).
		Group("gateway").Order("total desc").Scan(&out).Error
	if err != nil {
		return nil, httpx.Internal(err)
	}
	return out, nil
}

// ClientGrowth reports new client signups per month.
type GrowthPoint struct {
	Month string `json:"month"`
	Count int64  `json:"count"`
}

// ClientGrowth returns signups per month for the last n months.
func (s *ReportService) ClientGrowth(ctx context.Context, months int) ([]GrowthPoint, error) {
	if months < 1 {
		months = 12
	}
	from := s.c.Today().AddDate(0, -months, 0)

	expr := "strftime('%Y-%m', created_at) AS month"
	switch s.c.DB.Driver {
	case "mysql":
		expr = "DATE_FORMAT(created_at, '%Y-%m') AS month"
	case "postgres":
		expr = "TO_CHAR(created_at, 'YYYY-MM') AS month"
	}

	var out []GrowthPoint
	err := s.c.DB.WithContext(ctx).Model(&models.Client{}).
		Select(expr+", COUNT(*) AS count").
		Where("created_at >= ?", from).
		Group("month").Order("month asc").Scan(&out).Error
	if err != nil {
		return nil, httpx.Internal(err)
	}
	return out, nil
}

// ChurnReport counts services lost against services gained in a window.
type ChurnReport struct {
	New         int64   `json:"new"`
	Cancelled   int64   `json:"cancelled"`
	Terminated  int64   `json:"terminated"`
	ChurnRate   float64 `json:"churn_rate"`
	ActiveStart int64   `json:"active_at_start"`
}

// Churn reports service churn between two dates.
func (s *ReportService) Churn(ctx context.Context, from, to time.Time) (*ChurnReport, error) {
	db := s.c.DB.WithContext(ctx)
	out := &ChurnReport{}

	db.Model(&models.Service{}).Where("created_at >= ? AND created_at < ?", from, to).Count(&out.New)
	db.Model(&models.Service{}).Where("status = ? AND updated_at >= ? AND updated_at < ?",
		models.SvcCancelled, from, to).Count(&out.Cancelled)
	db.Model(&models.Service{}).Where("status = ? AND termination_date >= ? AND termination_date < ?",
		models.SvcTerminated, from, to).Count(&out.Terminated)
	db.Model(&models.Service{}).Where("created_at < ?", from).Count(&out.ActiveStart)

	lost := out.Cancelled + out.Terminated
	if out.ActiveStart > 0 {
		out.ChurnRate = float64(lost) / float64(out.ActiveStart) * 100
	}
	return out, nil
}
