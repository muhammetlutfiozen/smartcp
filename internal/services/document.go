package services

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/pdf"
)

// InvoicePDF renders an invoice as a printable document.
func (s *InvoiceService) InvoicePDF(ctx context.Context, invoiceID uint) ([]byte, string, error) {
	invoice, err := s.Get(ctx, invoiceID)
	if err != nil {
		return nil, "", err
	}
	client, err := s.c.Clients.Get(ctx, invoice.ClientID)
	if err != nil {
		return nil, "", err
	}
	currency := s.c.Pricing.ByID(ctx, invoice.CurrencyID)

	doc := pdf.Document{
		Kind:      "Fatura",
		Number:    invoice.Number,
		IssueDate: invoice.InvoiceDate,
		DueDate:   &invoice.DueDate,
		Company:   s.companyBlock(ctx),
		Party:     partyFromClient(client),
	}

	switch invoice.Status {
	case models.InvoicePaid:
		doc.Status, doc.StatusOK = "ÖDENDİ", true
	case models.InvoiceCancelled:
		doc.Status = "İPTAL"
	case models.InvoiceRefunded:
		doc.Status = "İADE EDİLDİ"
	default:
		if invoice.Overdue(s.c.Today()) {
			doc.Status = "GECİKMİŞ"
		} else {
			doc.Status = "ÖDENMEDİ"
		}
	}

	for _, item := range invoice.Items {
		quantity := item.Quantity
		if quantity < 1 {
			quantity = 1
		}
		doc.Lines = append(doc.Lines, pdf.Line{
			Description: item.Description,
			Quantity:    quantity,
			UnitAmount:  s.c.Pricing.Format(item.UnitAmount, currency),
			Amount:      s.c.Pricing.Format(item.Amount, currency),
		})
	}

	doc.Totals = append(doc.Totals, pdf.Total{
		Label: "Ara toplam", Value: s.c.Pricing.Format(invoice.Subtotal, currency),
	})
	if invoice.Tax.IsPositive() {
		doc.Totals = append(doc.Totals, pdf.Total{
			Label: fmt.Sprintf("KDV (%%%s)", invoice.TaxRate.StringFixed(0)),
			Value: s.c.Pricing.Format(invoice.Tax, currency),
		})
	}
	if invoice.Tax2.IsPositive() {
		doc.Totals = append(doc.Totals, pdf.Total{
			Label: fmt.Sprintf("Vergi 2 (%%%s)", invoice.TaxRate2.StringFixed(0)),
			Value: s.c.Pricing.Format(invoice.Tax2, currency),
		})
	}
	if invoice.CreditUsed.IsPositive() {
		doc.Totals = append(doc.Totals, pdf.Total{
			Label: "Kullanılan bakiye",
			Value: "− " + s.c.Pricing.Format(invoice.CreditUsed, currency),
		})
	}
	doc.Totals = append(doc.Totals, pdf.Total{
		Label: "GENEL TOPLAM", Value: s.c.Pricing.Format(invoice.Total, currency), Emphasise: true,
	})
	if invoice.AmountPaid.IsPositive() && invoice.Status != models.InvoicePaid {
		doc.Totals = append(doc.Totals,
			pdf.Total{Label: "Ödenen", Value: s.c.Pricing.Format(invoice.AmountPaid, currency)},
			pdf.Total{Label: "Kalan", Value: s.c.Pricing.Format(invoice.Balance(), currency)},
		)
	}

	doc.Notes = invoice.Notes
	if invoice.Status == models.InvoiceUnpaid {
		doc.PaymentInstructions = s.paymentInstructions(ctx, invoice)
	}
	doc.Footer = s.c.Settings.GetOr(ctx, SetCompanyName, s.c.Cfg.App.CompanyName)

	var buffer bytes.Buffer
	if err := pdf.Render(doc, &buffer); err != nil {
		return nil, "", httpx.Internal(fmt.Errorf("PDF oluşturulamadı: %w", err))
	}
	return buffer.Bytes(), "fatura-" + invoice.Number + ".pdf", nil
}

// paymentInstructions renders the offline gateway text and the online link.
func (s *InvoiceService) paymentInstructions(ctx context.Context, invoice *models.Invoice) string {
	var parts []string

	var gateways []models.Gateway
	s.c.DB.WithContext(ctx).
		Where("active = ? AND type = ?", true, "offline").
		Order("sort_order asc").Find(&gateways)

	for _, gateway := range gateways {
		settings := s.c.Cipher.DecryptMap(gateway.Settings)
		if text, ok := settings["instructions"].(string); ok && strings.TrimSpace(text) != "" {
			parts = append(parts, strings.TrimSpace(text))
		}
	}

	parts = append(parts, fmt.Sprintf(
		"Online ödeme: %s/faturalar/%d\nAçıklama alanına %s numarasını yazınız.",
		strings.TrimRight(s.c.Cfg.App.ClientURL, "/"), invoice.ID, invoice.Number))

	return strings.Join(parts, "\n\n")
}

// QuotePDF renders a quote as a printable proposal.
func (s *InvoiceService) QuotePDF(ctx context.Context, quoteID uint) ([]byte, string, error) {
	var quote models.Quote
	if err := s.c.DB.WithContext(ctx).Preload("Items").First(&quote, quoteID).Error; err != nil {
		return nil, "", httpx.NotFound("Teklif bulunamadı")
	}
	currency := s.c.Pricing.ByID(ctx, quote.CurrencyID)

	party := pdf.Party{
		Name:    strings.TrimSpace(quote.FirstName + " " + quote.LastName),
		Company: quote.CompanyName,
		Email:   quote.Email,
		Phone:   quote.Phone,
	}
	// A quote raised against an existing account uses that account's details.
	if quote.ClientID > 0 {
		if client, err := s.c.Clients.Get(ctx, quote.ClientID); err == nil {
			party = partyFromClient(client)
		}
	}

	doc := pdf.Document{
		Kind:      "Teklif",
		Number:    quote.Number,
		IssueDate: quote.DateCreated,
		Company:   s.companyBlock(ctx),
		Party:     party,
		Notes:     quote.CustomerNotes,
		Footer:    s.c.Settings.GetOr(ctx, SetCompanyName, s.c.Cfg.App.CompanyName),
	}
	if !quote.ValidUntil.IsZero() {
		validUntil := quote.ValidUntil
		doc.DueDate = &validUntil
	}
	switch quote.Stage {
	case models.QuoteAccepted:
		doc.Status, doc.StatusOK = "KABUL EDİLDİ", true
	case models.QuoteLost, models.QuoteDead:
		doc.Status = "GEÇERSİZ"
	case models.QuoteDelivered:
		doc.Status, doc.StatusOK = "GÖNDERİLDİ", true
	}

	for _, item := range quote.Items {
		quantity := item.Quantity
		if quantity < 1 {
			quantity = 1
		}
		doc.Lines = append(doc.Lines, pdf.Line{
			Description: item.Description,
			Quantity:    quantity,
			UnitAmount:  s.c.Pricing.Format(item.UnitPrice, currency),
			Amount:      s.c.Pricing.Format(item.UnitPrice.Mul(models.NewMoney(float64(quantity))), currency),
		})
	}

	doc.Totals = []pdf.Total{
		{Label: "Ara toplam", Value: s.c.Pricing.Format(quote.Subtotal, currency)},
	}
	if quote.Tax.IsPositive() {
		doc.Totals = append(doc.Totals, pdf.Total{
			Label: "KDV", Value: s.c.Pricing.Format(quote.Tax, currency),
		})
	}
	doc.Totals = append(doc.Totals, pdf.Total{
		Label: "GENEL TOPLAM", Value: s.c.Pricing.Format(quote.Total, currency), Emphasise: true,
	})

	if quote.Proposal != "" {
		doc.PaymentInstructions = quote.Proposal
	}

	var buffer bytes.Buffer
	if err := pdf.Render(doc, &buffer); err != nil {
		return nil, "", httpx.Internal(fmt.Errorf("PDF oluşturulamadı: %w", err))
	}
	return buffer.Bytes(), "teklif-" + quote.Number + ".pdf", nil
}

// companyBlock reads the issuer details from settings.
func (s *InvoiceService) companyBlock(ctx context.Context) pdf.Company {
	return pdf.Company{
		Name:      s.c.Settings.GetOr(ctx, SetCompanyName, s.c.Cfg.App.CompanyName),
		Address:   s.c.Settings.Get(ctx, SetCompanyAddress),
		TaxID:     s.c.Settings.Get(ctx, SetCompanyTaxID),
		TaxOffice: s.c.Settings.Get(ctx, "general.company_tax_office"),
		Email:     s.c.Settings.GetOr(ctx, SetSupportEmail, s.c.Cfg.App.SupportMail),
		Phone:     s.c.Settings.Get(ctx, "general.company_phone"),
		Website:   s.c.Cfg.App.ClientURL,
	}
}

func partyFromClient(client *models.Client) pdf.Party {
	return pdf.Party{
		Name:      client.FullName(),
		Company:   client.CompanyName,
		Address:   strings.TrimSpace(client.Address1 + " " + client.Address2),
		City:      strings.TrimSpace(client.PostCode + " " + client.City),
		Country:   client.Country,
		Email:     client.Email,
		Phone:     client.PhoneNumber,
		TaxOffice: client.TaxOffice,
		TaxID:     client.TaxID,
	}
}
