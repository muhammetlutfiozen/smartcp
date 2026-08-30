package addon

import (
	"context"
	"fmt"
	"html"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/smartcp/smartcp/internal/modules"
)

// reportCollection holds the log of generated reports.
const reportCollection = "reports"

// Report is one generated summary, kept so the operator can see what went out
// and when — a scheduled report that leaves no trace is impossible to audit.
type Report struct {
	ID          string    `json:"id"`
	Frequency   string    `json:"frequency"`
	From        time.Time `json:"from"`
	To          time.Time `json:"to"`
	Recipients  []string  `json:"recipients"`
	Delivered   bool      `json:"delivered"`
	Error       string    `json:"error,omitempty"`
	Summary     []Figure  `json:"summary"`
	GeneratedAt time.Time `json:"generated_at"`
}

// Figure is one labelled line of a report.
type Figure struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// ReportGenerator produces scheduled financial and operational reports.
type ReportGenerator struct{}

// Meta describes the module to the admin UI.
func (r *ReportGenerator) Meta() modules.Meta {
	return modules.Meta{
		Name: "report_generator", DisplayName: "Rapor Üretici", Kind: modules.KindAddon,
		Version: "1.0.0", Author: "Smart CP",
		Description:     "Gelir, abonelik ve destek raporlarını zamanlanmış olarak üretir ve e-posta ile gönderir.",
		WHMCSEquivalent: []string{"report_generator"},
		Fields: []modules.Field{
			{Name: "recipients", Label: "Alıcılar", Type: modules.FieldText, Required: true,
				Description: "Virgülle ayrılmış e-posta adresleri."},
			{Name: "frequency", Label: "Sıklık", Type: modules.FieldDropdown,
				Options: []string{"daily", "weekly", "monthly"}, Default: "weekly"},
			{Name: "include_financial", Label: "Finansal Raporları Ekle", Type: modules.FieldCheckbox, Default: "1"},
			{Name: "include_support", Label: "Destek Raporlarını Ekle", Type: modules.FieldCheckbox, Default: "1"},
		},
	}
}

// Activate prepares the addon for use.
func (r *ReportGenerator) Activate(ctx context.Context, cfg modules.AddonConfig) error { return nil }

// Deactivate keeps the report history.
func (r *ReportGenerator) Deactivate(ctx context.Context, cfg modules.AddonConfig) error { return nil }

// Pages lists the admin screens the addon contributes.
func (r *ReportGenerator) Pages() []modules.AddonPage {
	return []modules.AddonPage{
		{Slug: "scheduled-reports", Title: "Zamanlanmış Raporlar", Icon: "file-chart",
			Permission: "reports.view"},
	}
}

// Handle serves an addon action.
func (r *ReportGenerator) Handle(
	ctx context.Context, cfg modules.AddonConfig, action string, payload map[string]any,
) (any, error) {
	switch action {
	case "list":
		reports, err := loadAll[Report](ctx, cfg, reportCollection)
		if err != nil {
			return nil, err
		}
		sort.Slice(reports, func(i, j int) bool {
			return reports[i].GeneratedAt.After(reports[j].GeneratedAt)
		})
		if len(reports) > 50 {
			reports = reports[:50]
		}
		return reports, nil

	case "preview":
		// A preview builds the same figures without sending anything, so an
		// operator can see what recipients would get.
		report, _, err := r.build(ctx, cfg, false)
		if err != nil {
			return nil, err
		}
		return report, nil

	case "run":
		report, _, err := r.build(ctx, cfg, true)
		if err != nil {
			return nil, err
		}
		return report, nil

	case "delete":
		id := str(payload, "id")
		if cfg.Store == nil {
			return nil, errNoStore
		}
		if err := cfg.Store.Delete(ctx, reportCollection, id); err != nil {
			return nil, err
		}
		return map[string]any{"deleted": id}, nil

	default:
		return nil, fmt.Errorf("bilinmeyen işlem: %s", action)
	}
}

// RunCron produces the scheduled report, but only when one is actually due:
// the cron task runs daily and the operator may have asked for weekly or
// monthly delivery.
func (r *ReportGenerator) RunCron(ctx context.Context, cfg modules.AddonConfig) error {
	if !r.due(ctx, cfg) {
		return nil
	}
	_, _, err := r.build(ctx, cfg, true)
	return err
}

// due reports whether enough time has passed since the last delivery.
func (r *ReportGenerator) due(ctx context.Context, cfg modules.AddonConfig) bool {
	reports, err := loadAll[Report](ctx, cfg, reportCollection)
	if err != nil {
		return false
	}
	var last time.Time
	for _, report := range reports {
		if report.Delivered && report.GeneratedAt.After(last) {
			last = report.GeneratedAt
		}
	}
	if last.IsZero() {
		return true
	}
	return !now(cfg).Before(last.Add(r.period(cfg)))
}

// period is the reporting window for the configured frequency.
func (r *ReportGenerator) period(cfg modules.AddonConfig) time.Duration {
	switch cfg.Params.StrOr("frequency", "weekly") {
	case "daily":
		return 24 * time.Hour
	case "monthly":
		return 30 * 24 * time.Hour
	default:
		return 7 * 24 * time.Hour
	}
}

// build assembles the report and, when send is true, delivers and records it.
func (r *ReportGenerator) build(
	ctx context.Context, cfg modules.AddonConfig, send bool,
) (Report, string, error) {
	if cfg.Host == nil {
		return Report{}, "", fmt.Errorf("rapor verisi bu bağlamda kullanılamıyor")
	}

	to := now(cfg)
	from := to.Add(-r.period(cfg))
	metrics, err := cfg.Host.Metrics(ctx, from, to)
	if err != nil {
		return Report{}, "", err
	}

	report := Report{
		ID:          generateKey("RPT"),
		Frequency:   cfg.Params.StrOr("frequency", "weekly"),
		From:        from,
		To:          to,
		Recipients:  recipients(cfg),
		Summary:     r.figures(cfg, metrics),
		GeneratedAt: to,
	}
	body := r.render(cfg, report)

	if send {
		if len(report.Recipients) == 0 {
			return report, body, fmt.Errorf("alıcı adresi tanımlı değil")
		}
		subject := fmt.Sprintf("Smart CP %s raporu — %s",
			frequencyLabel(report.Frequency), to.Format("02.01.2006"))
		if err := cfg.Host.SendMail(ctx, report.Recipients, subject, body); err != nil {
			report.Error = err.Error()
		} else {
			report.Delivered = true
		}
		if storeErr := save(ctx, cfg, reportCollection, report.ID, report); storeErr != nil {
			return report, body, storeErr
		}
		if report.Error != "" {
			return report, body, fmt.Errorf("rapor gönderilemedi: %s", report.Error)
		}
	}
	return report, body, nil
}

func (r *ReportGenerator) figures(cfg modules.AddonConfig, m modules.Metrics) []Figure {
	money := func(value decimal.Decimal) string {
		if cfg.Host == nil {
			return value.StringFixed(2)
		}
		return cfg.Host.Money(value)
	}

	out := []Figure{}
	if cfg.Params.Bool("include_financial") {
		out = append(out,
			Figure{"Tahsil edilen", money(m.Revenue)},
			Figure{"İadeler", money(m.Refunds)},
			Figure{"Açık bakiye", money(m.Outstanding)},
			Figure{"Aylık yinelenen gelir", money(m.MRR)},
			Figure{"Ödenen fatura", fmt.Sprint(m.PaidInvoices)},
			Figure{"Ödenmemiş fatura", fmt.Sprint(m.UnpaidInvoices)},
		)
	}
	out = append(out,
		Figure{"Yeni müşteri", fmt.Sprint(m.NewClients)},
		Figure{"Yeni sipariş", fmt.Sprint(m.NewOrders)},
		Figure{"Yeni hizmet", fmt.Sprint(m.Signups)},
		Figure{"Aktif hizmet", fmt.Sprint(m.ActiveServices)},
	)
	if cfg.Params.Bool("include_support") {
		out = append(out,
			Figure{"Açık destek talebi", fmt.Sprint(m.OpenTickets)},
			Figure{"Kapatılan talep", fmt.Sprint(m.ClosedTickets)},
		)
	}
	return out
}

// render builds the e-mail body. It is plain table markup on purpose: mail
// clients treat anything cleverer unpredictably.
func (r *ReportGenerator) render(cfg modules.AddonConfig, report Report) string {
	var b strings.Builder
	b.WriteString(`<div style="font-family:system-ui,-apple-system,Segoe UI,sans-serif;color:#0f172a">`)
	fmt.Fprintf(&b, `<h2 style="margin:0 0 4px">Smart CP %s raporu</h2>`,
		html.EscapeString(frequencyLabel(report.Frequency)))
	fmt.Fprintf(&b, `<p style="margin:0 0 16px;color:#64748b">%s – %s</p>`,
		report.From.Format("02.01.2006"), report.To.Format("02.01.2006"))
	b.WriteString(`<table cellpadding="8" cellspacing="0" border="0" ` +
		`style="border-collapse:collapse;width:100%;max-width:520px">`)
	for i, figure := range report.Summary {
		background := "#ffffff"
		if i%2 == 1 {
			background = "#f8fafc"
		}
		fmt.Fprintf(&b,
			`<tr style="background:%s"><td style="border:1px solid #e2e8f0">%s</td>`+
				`<td style="border:1px solid #e2e8f0;text-align:right;font-weight:600">%s</td></tr>`,
			background, html.EscapeString(figure.Label), html.EscapeString(figure.Value))
	}
	b.WriteString(`</table>`)
	b.WriteString(`<p style="margin-top:16px;color:#94a3b8;font-size:12px">` +
		`Bu rapor Smart CP Rapor Üretici eklentisi tarafından otomatik olarak hazırlandı.</p>`)
	b.WriteString(`</div>`)
	return b.String()
}

func recipients(cfg modules.AddonConfig) []string {
	out := []string{}
	for _, address := range strings.FieldsFunc(cfg.Params.Str("recipients"), func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == ' '
	}) {
		if trimmed := strings.TrimSpace(address); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func frequencyLabel(frequency string) string {
	switch frequency {
	case "daily":
		return "günlük"
	case "monthly":
		return "aylık"
	default:
		return "haftalık"
	}
}
