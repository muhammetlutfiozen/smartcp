package services

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
)

// ExportService renders admin collections as CSV, so operators can take data
// into a spreadsheet or an accounting package.
type ExportService struct{ c *Container }

// Export writes one dataset as CSV to w and returns the suggested filename.
func (s *ExportService) Export(ctx context.Context, dataset string, page httpx.Page, w io.Writer) (string, error) {
	// Excel opens UTF-8 CSV correctly only when a byte order mark is present,
	// which matters for Turkish names.
	if _, err := w.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return "", httpx.Internal(err)
	}

	writer := csv.NewWriter(w)
	// Turkish Excel installations expect the semicolon separator.
	writer.Comma = ';'
	defer writer.Flush()

	stamp := time.Now().Format("2006-01-02")

	switch dataset {
	case "clients":
		return "musteriler-" + stamp + ".csv", s.exportClients(ctx, page, writer)
	case "services":
		return "hizmetler-" + stamp + ".csv", s.exportServices(ctx, page, writer)
	case "domains":
		return "alan-adlari-" + stamp + ".csv", s.exportDomains(ctx, page, writer)
	case "invoices":
		return "faturalar-" + stamp + ".csv", s.exportInvoices(ctx, page, writer)
	case "transactions":
		return "odemeler-" + stamp + ".csv", s.exportTransactions(ctx, page, writer)
	case "tickets":
		return "destek-talepleri-" + stamp + ".csv", s.exportTickets(ctx, page, writer)
	default:
		return "", httpx.BadRequest("Bilinmeyen dışa aktarım: " + dataset)
	}
}

// Datasets lists what can be exported, for the admin UI.
func (s *ExportService) Datasets() []map[string]string {
	return []map[string]string{
		{"key": "clients", "label": "Müşteriler"},
		{"key": "services", "label": "Hizmetler"},
		{"key": "domains", "label": "Alan adları"},
		{"key": "invoices", "label": "Faturalar"},
		{"key": "transactions", "label": "Ödeme işlemleri"},
		{"key": "tickets", "label": "Destek talepleri"},
	}
}

// exportLimit caps a single export so one request cannot exhaust memory.
const exportLimit = 50_000

func (s *ExportService) exportClients(ctx context.Context, page httpx.Page, w *csv.Writer) error {
	if err := w.Write([]string{
		"Müşteri No", "Ad", "Soyad", "Şirket", "E-posta", "Telefon",
		"Ülke", "Şehir", "Vergi No", "Bakiye", "Para Birimi", "Durum", "Kayıt Tarihi",
	}); err != nil {
		return err
	}

	query := s.c.DB.WithContext(ctx).Model(&models.Client{})
	if status := page.Filter("status"); status != "" {
		query = query.Where("status = ?", status)
	}
	if page.Search != "" {
		term := httpx.LikeTerm(page.Search)
		query = query.Where("email LIKE ? OR first_name LIKE ? OR last_name LIKE ? OR company_name LIKE ?",
			term, term, term, term)
	}

	var rows []models.Client
	if err := query.Order("id asc").Limit(exportLimit).Find(&rows).Error; err != nil {
		return httpx.Internal(err)
	}
	for _, row := range rows {
		if err := w.Write([]string{
			row.ClientNumber, row.FirstName, row.LastName, row.CompanyName,
			row.Email, row.PhoneNumber, row.Country, row.City, row.TaxID,
			row.Credit.StringFixed(2), row.Currency, string(row.Status),
			row.CreatedAt.Format("02.01.2006"),
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *ExportService) exportServices(ctx context.Context, page httpx.Page, w *csv.Writer) error {
	if err := w.Write([]string{
		"ID", "Müşteri", "E-posta", "Ürün", "Alan Adı", "Sunucu",
		"Dönem", "Tutar", "Para Birimi", "Sonraki Ödeme", "Durum",
	}); err != nil {
		return err
	}

	query := s.c.DB.WithContext(ctx).Model(&models.Service{}).
		Preload("Client").Preload("Product").Preload("Server")
	if status := page.Filter("status"); status != "" {
		query = query.Where("status = ?", status)
	}

	var rows []models.Service
	if err := query.Order("id asc").Limit(exportLimit).Find(&rows).Error; err != nil {
		return httpx.Internal(err)
	}
	for _, row := range rows {
		client, product, server := "", "", ""
		email := ""
		if row.Client != nil {
			client, email = row.Client.DisplayName(), row.Client.Email
		}
		if row.Product != nil {
			product = row.Product.Name
		}
		if row.Server != nil {
			server = row.Server.Name
		}
		if err := w.Write([]string{
			fmt.Sprint(row.ID), client, email, product, row.Domain, server,
			row.BillingCycle.Label(), row.Recurring.StringFixed(2), row.Currency,
			formatDate(row.NextDueDate), string(row.Status),
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *ExportService) exportDomains(ctx context.Context, page httpx.Page, w *csv.Writer) error {
	if err := w.Write([]string{
		"ID", "Müşteri", "Alan Adı", "Kayıt Firması", "Kayıt Tarihi",
		"Bitiş Tarihi", "Yenileme Ücreti", "Otomatik Yenileme", "Durum",
	}); err != nil {
		return err
	}

	query := s.c.DB.WithContext(ctx).Model(&models.Domain{}).Preload("Client")
	if status := page.Filter("status"); status != "" {
		query = query.Where("status = ?", status)
	}

	var rows []models.Domain
	if err := query.Order("id asc").Limit(exportLimit).Find(&rows).Error; err != nil {
		return httpx.Internal(err)
	}
	for _, row := range rows {
		client := ""
		if row.Client != nil {
			client = row.Client.DisplayName()
		}
		autoRenew := "Hayır"
		if row.AutoRenew {
			autoRenew = "Evet"
		}
		if err := w.Write([]string{
			fmt.Sprint(row.ID), client, row.Name, row.Registrar,
			formatDate(row.RegDate), formatDate(row.ExpiryDate),
			row.Recurring.StringFixed(2), autoRenew, string(row.Status),
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *ExportService) exportInvoices(ctx context.Context, page httpx.Page, w *csv.Writer) error {
	if err := w.Write([]string{
		"Fatura No", "Müşteri", "Vergi No", "Düzenleme", "Vade", "Ödeme Tarihi",
		"Ara Toplam", "KDV", "Toplam", "Ödenen", "Para Birimi", "Yöntem", "Durum",
	}); err != nil {
		return err
	}

	query := s.c.DB.WithContext(ctx).Model(&models.Invoice{}).Preload("Client")
	if status := page.Filter("status"); status != "" {
		query = query.Where("status = ?", status)
	}
	if from := page.Filter("from"); from != "" {
		query = query.Where("invoice_date >= ?", from)
	}
	if to := page.Filter("to"); to != "" {
		query = query.Where("invoice_date <= ?", to)
	}

	var rows []models.Invoice
	if err := query.Order("id asc").Limit(exportLimit).Find(&rows).Error; err != nil {
		return httpx.Internal(err)
	}
	for _, row := range rows {
		client, taxID := "", ""
		if row.Client != nil {
			client, taxID = row.Client.DisplayName(), row.Client.TaxID
		}
		if err := w.Write([]string{
			row.Number, client, taxID,
			row.InvoiceDate.Format("02.01.2006"), row.DueDate.Format("02.01.2006"),
			formatDate(row.DatePaid),
			row.Subtotal.StringFixed(2), row.Tax.Add(row.Tax2).StringFixed(2),
			row.Total.StringFixed(2), row.AmountPaid.StringFixed(2),
			row.Currency, row.PaymentMethod, string(row.Status),
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *ExportService) exportTransactions(ctx context.Context, page httpx.Page, w *csv.Writer) error {
	if err := w.Write([]string{
		"ID", "Tarih", "Fatura", "Yöntem", "Referans", "Giriş", "Çıkış",
		"Komisyon", "Para Birimi", "Açıklama",
	}); err != nil {
		return err
	}

	query := s.c.DB.WithContext(ctx).Model(&models.Transaction{})
	if from := page.Filter("from"); from != "" {
		query = query.Where("date >= ?", from)
	}
	if to := page.Filter("to"); to != "" {
		query = query.Where("date <= ?", to)
	}

	var rows []models.Transaction
	if err := query.Order("date asc").Limit(exportLimit).Find(&rows).Error; err != nil {
		return httpx.Internal(err)
	}
	for _, row := range rows {
		if err := w.Write([]string{
			fmt.Sprint(row.ID), row.Date.Format("02.01.2006 15:04"),
			fmt.Sprint(row.InvoiceID), row.Gateway, row.TransactionID,
			row.Amount.StringFixed(2), row.AmountOut.StringFixed(2),
			row.Fees.StringFixed(2), row.Currency, row.Description,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *ExportService) exportTickets(ctx context.Context, page httpx.Page, w *csv.Writer) error {
	if err := w.Write([]string{
		"Numara", "Konu", "Müşteri", "Departman", "Öncelik",
		"Durum", "Açılış", "Son Yanıt", "Puan",
	}); err != nil {
		return err
	}

	query := s.c.DB.WithContext(ctx).Model(&models.Ticket{}).
		Preload("Client").Preload("Department")
	if status := page.Filter("status"); status != "" {
		query = query.Where("status = ?", status)
	}

	var rows []models.Ticket
	if err := query.Order("id asc").Limit(exportLimit).Find(&rows).Error; err != nil {
		return httpx.Internal(err)
	}
	for _, row := range rows {
		client, department := "", ""
		if row.Client != nil {
			client = row.Client.DisplayName()
		}
		if row.Department != nil {
			department = row.Department.Name
		}
		rating := ""
		if row.Rating > 0 {
			rating = fmt.Sprint(row.Rating)
		}
		if err := w.Write([]string{
			row.Number, row.Subject, client, department, string(row.Priority),
			string(row.Status), row.CreatedAt.Format("02.01.2006 15:04"),
			row.LastReply.Format("02.01.2006 15:04"), rating,
		}); err != nil {
			return err
		}
	}
	return nil
}

// formatDate renders an optional date for a spreadsheet cell.
func formatDate(value *time.Time) string {
	if value == nil || value.IsZero() {
		return ""
	}
	return value.Format("02.01.2006")
}

// SafeFilename strips anything that could break a Content-Disposition header.
func SafeFilename(name string) string {
	replacer := strings.NewReplacer("\"", "", "\\", "", "\n", "", "\r", "")
	return replacer.Replace(name)
}
