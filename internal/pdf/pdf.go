// Package pdf renders invoices and quotes as printable PDF documents.
//
// The DejaVu Sans font is embedded because the standard PDF fonts have no
// glyphs for ğ, ı, ş, İ or ₺, which every Turkish invoice needs.
package pdf

import (
	_ "embed"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
)

//go:embed fonts/DejaVuSans.ttf
var fontRegular []byte

//go:embed fonts/DejaVuSans-Bold.ttf
var fontBold []byte

// Palette mirrors the application's brand colours so a printed document and
// the screen belong to the same system.
type rgb struct{ R, G, B int }

var (
	colorPrimary = rgb{37, 99, 235}   // #2563EB
	colorText    = rgb{30, 41, 59}    // #1E293B
	colorMuted   = rgb{100, 116, 139} // #64748B
	colorBorder  = rgb{226, 232, 240} // #E2E8F0
	colorZebra   = rgb{248, 250, 252} // #F8FAFC
	colorDanger  = rgb{220, 38, 38}   // #DC2626
	colorSuccess = rgb{22, 163, 74}   // #16A34A
)

const (
	fontFamily  = "DejaVu"
	marginLeft  = 15.0
	marginRight = 15.0
	pageWidth   = 210.0 // A4 portrait
	contentW    = pageWidth - marginLeft - marginRight
)

// Company is the issuer block printed at the top of every document.
type Company struct {
	Name      string
	Address   string
	TaxOffice string
	TaxID     string
	Email     string
	Phone     string
	Website   string
	LogoURL   string
}

// Party is the customer the document is addressed to.
type Party struct {
	Name      string
	Company   string
	Address   string
	City      string
	Country   string
	Email     string
	Phone     string
	TaxOffice string
	TaxID     string
}

// Line is one row of the items table.
type Line struct {
	Description string
	Quantity    int
	UnitAmount  string
	Amount      string
}

// Total is one row of the summary block.
type Total struct {
	Label     string
	Value     string
	Emphasise bool
}

// Document is everything a rendered invoice or quote needs.
type Document struct {
	Kind      string // "Fatura" or "Teklif"
	Number    string
	IssueDate time.Time
	DueDate   *time.Time
	Status    string
	StatusOK  bool
	Company   Company
	Party     Party
	Lines     []Line
	Totals    []Total
	Notes     string
	Footer    string
	// PaymentInstructions is printed when the document is still payable.
	PaymentInstructions string
}

// newDocument prepares a page with the embedded fonts registered.
func newDocument() *fpdf.Fpdf {
	doc := fpdf.New("P", "mm", "A4", "")
	doc.SetMargins(marginLeft, 15, marginRight)
	doc.SetAutoPageBreak(true, 20)

	doc.AddUTF8FontFromBytes(fontFamily, "", fontRegular)
	doc.AddUTF8FontFromBytes(fontFamily, "B", fontBold)
	doc.SetFont(fontFamily, "", 9)

	return doc
}

// Render writes the document to w.
func Render(doc Document, w io.Writer) error {
	pdf := newDocument()
	pdf.AddPage()

	// Repeat the header on every page a long item list spills onto.
	pdf.SetFooterFunc(func() {
		pdf.SetY(-15)
		pdf.SetFont(fontFamily, "", 7.5)
		setColor(pdf, colorMuted)
		footer := doc.Footer
		if footer == "" {
			footer = doc.Company.Name
		}
		pdf.CellFormat(contentW/2, 6, footer, "", 0, "L", false, 0, "")
		pdf.CellFormat(contentW/2, 6, fmt.Sprintf("Sayfa %d", pdf.PageNo()), "", 0, "R", false, 0, "")
	})

	drawHeader(pdf, doc)
	drawParties(pdf, doc)
	drawLines(pdf, doc)
	drawTotals(pdf, doc)
	drawNotes(pdf, doc)

	return pdf.Output(w)
}

func setColor(pdf *fpdf.Fpdf, c rgb) { pdf.SetTextColor(c.R, c.G, c.B) }
func setFill(pdf *fpdf.Fpdf, c rgb)  { pdf.SetFillColor(c.R, c.G, c.B) }
func setDraw(pdf *fpdf.Fpdf, c rgb)  { pdf.SetDrawColor(c.R, c.G, c.B) }

func drawHeader(pdf *fpdf.Fpdf, doc Document) {
	// Brand bar.
	setFill(pdf, colorPrimary)
	pdf.Rect(0, 0, pageWidth, 4, "F")
	pdf.SetY(14)

	// Issuer on the left.
	setColor(pdf, colorText)
	pdf.SetFont(fontFamily, "B", 15)
	pdf.CellFormat(contentW*0.55, 8, doc.Company.Name, "", 0, "L", false, 0, "")

	// Document title on the right.
	setColor(pdf, colorPrimary)
	pdf.SetFont(fontFamily, "B", 20)
	pdf.CellFormat(contentW*0.45, 8, strings.ToUpper(doc.Kind), "", 1, "R", false, 0, "")

	// Issuer detail lines.
	pdf.SetFont(fontFamily, "", 8)
	setColor(pdf, colorMuted)
	startY := pdf.GetY()

	issuer := []string{}
	if doc.Company.Address != "" {
		issuer = append(issuer, doc.Company.Address)
	}
	if doc.Company.TaxID != "" {
		label := "Vergi No: " + doc.Company.TaxID
		if doc.Company.TaxOffice != "" {
			label = doc.Company.TaxOffice + " V.D. — " + doc.Company.TaxID
		}
		issuer = append(issuer, label)
	}
	if doc.Company.Email != "" {
		issuer = append(issuer, doc.Company.Email)
	}
	if doc.Company.Phone != "" {
		issuer = append(issuer, doc.Company.Phone)
	}

	for _, line := range issuer {
		pdf.SetX(marginLeft)
		pdf.MultiCell(contentW*0.55, 4, line, "", "L", false)
	}
	issuerEnd := pdf.GetY()

	// Document metadata, right aligned against the title.
	pdf.SetY(startY)
	meta := [][2]string{
		{doc.Kind + " No", doc.Number},
		{"Tarih", doc.IssueDate.Format("02.01.2006")},
	}
	if doc.DueDate != nil {
		meta = append(meta, [2]string{"Son Ödeme", doc.DueDate.Format("02.01.2006")})
	}
	for _, row := range meta {
		pdf.SetX(marginLeft + contentW*0.55)
		setColor(pdf, colorMuted)
		pdf.CellFormat(contentW*0.22, 4.5, row[0], "", 0, "R", false, 0, "")
		setColor(pdf, colorText)
		pdf.SetFont(fontFamily, "B", 8)
		pdf.CellFormat(contentW*0.23, 4.5, row[1], "", 1, "R", false, 0, "")
		pdf.SetFont(fontFamily, "", 8)
	}

	// Status chip.
	if doc.Status != "" {
		pdf.SetX(marginLeft + contentW*0.55)
		chip := colorDanger
		if doc.StatusOK {
			chip = colorSuccess
		}
		setFill(pdf, chip)
		pdf.SetTextColor(255, 255, 255)
		pdf.SetFont(fontFamily, "B", 8)
		width := pdf.GetStringWidth(doc.Status) + 8
		pdf.SetX(marginLeft + contentW - width)
		pdf.CellFormat(width, 6, doc.Status, "", 1, "C", true, 0, "")
	}

	if end := pdf.GetY(); end < issuerEnd {
		pdf.SetY(issuerEnd)
	}
	pdf.Ln(4)
}

func drawParties(pdf *fpdf.Fpdf, doc Document) {
	pdf.SetFont(fontFamily, "B", 8)
	setColor(pdf, colorMuted)
	pdf.CellFormat(contentW, 5, "FATURA EDİLEN", "", 1, "L", false, 0, "")

	pdf.SetFont(fontFamily, "B", 10)
	setColor(pdf, colorText)
	name := doc.Party.Company
	if name == "" {
		name = doc.Party.Name
	}
	pdf.CellFormat(contentW, 5.5, name, "", 1, "L", false, 0, "")

	pdf.SetFont(fontFamily, "", 8.5)
	setColor(pdf, colorMuted)

	details := []string{}
	if doc.Party.Company != "" && doc.Party.Name != "" && doc.Party.Company != doc.Party.Name {
		details = append(details, doc.Party.Name)
	}
	if doc.Party.Address != "" {
		details = append(details, doc.Party.Address)
	}
	if location := strings.TrimSpace(doc.Party.City + " " + doc.Party.Country); location != "" {
		details = append(details, location)
	}
	if doc.Party.TaxID != "" {
		label := "Vergi No: " + doc.Party.TaxID
		if doc.Party.TaxOffice != "" {
			label = doc.Party.TaxOffice + " V.D. — " + doc.Party.TaxID
		}
		details = append(details, label)
	}
	if doc.Party.Email != "" {
		details = append(details, doc.Party.Email)
	}
	for _, line := range details {
		pdf.MultiCell(contentW*0.6, 4.2, line, "", "L", false)
	}
	pdf.Ln(4)
}

// itemColumns holds the items table proportions; they sum to 1.
var itemColumns = []float64{0.52, 0.10, 0.19, 0.19}

func drawLines(pdf *fpdf.Fpdf, doc Document) {
	headers := []string{"Açıklama", "Adet", "Birim Fiyat", "Tutar"}
	aligns := []string{"L", "C", "R", "R"}

	setFill(pdf, colorPrimary)
	pdf.SetTextColor(255, 255, 255)
	pdf.SetFont(fontFamily, "B", 8.5)
	for i, header := range headers {
		pdf.CellFormat(contentW*itemColumns[i], 7, header, "", 0, aligns[i], true, 0, "")
	}
	pdf.Ln(-1)

	pdf.SetFont(fontFamily, "", 8.5)
	setDraw(pdf, colorBorder)

	for index, line := range doc.Lines {
		// A long description wraps, so the row height is measured first and
		// every cell in the row is drawn to that height.
		descWidth := contentW * itemColumns[0]
		wrapped := pdf.SplitLines([]byte(line.Description), descWidth-4)
		height := float64(len(wrapped)) * 4.4
		if height < 7 {
			height = 7
		}

		// Start a new page when the row would cross the bottom margin.
		if pdf.GetY()+height > 260 {
			pdf.AddPage()
			setFill(pdf, colorPrimary)
			pdf.SetTextColor(255, 255, 255)
			pdf.SetFont(fontFamily, "B", 8.5)
			for i, header := range headers {
				pdf.CellFormat(contentW*itemColumns[i], 7, header, "", 0, aligns[i], true, 0, "")
			}
			pdf.Ln(-1)
			pdf.SetFont(fontFamily, "", 8.5)
		}

		zebra := index%2 == 1
		if zebra {
			setFill(pdf, colorZebra)
		}
		setColor(pdf, colorText)

		x, y := pdf.GetX(), pdf.GetY()
		if zebra {
			pdf.Rect(x, y, contentW, height, "F")
		}

		// Description, wrapped.
		pdf.SetXY(x+2, y+1.4)
		pdf.MultiCell(descWidth-4, 4.4, line.Description, "", "L", false)

		// The remaining columns sit on the row's first baseline.
		pdf.SetXY(x+descWidth, y)
		pdf.CellFormat(contentW*itemColumns[1], height, fmt.Sprint(line.Quantity), "", 0, "C", false, 0, "")
		pdf.CellFormat(contentW*itemColumns[2], height, line.UnitAmount, "", 0, "R", false, 0, "")
		pdf.CellFormat(contentW*itemColumns[3], height, line.Amount, "", 0, "R", false, 0, "")

		pdf.SetXY(marginLeft, y+height)
		pdf.Line(marginLeft, pdf.GetY(), marginLeft+contentW, pdf.GetY())
	}
	pdf.Ln(3)
}

func drawTotals(pdf *fpdf.Fpdf, doc Document) {
	labelWidth := contentW * 0.62
	valueWidth := contentW * 0.38

	for _, total := range doc.Totals {
		pdf.SetX(marginLeft)
		if total.Emphasise {
			pdf.SetFont(fontFamily, "B", 11)
			setColor(pdf, colorText)
			// A rule separates the grand total from the breakdown above it.
			setDraw(pdf, colorBorder)
			pdf.Line(marginLeft+labelWidth, pdf.GetY(), marginLeft+contentW, pdf.GetY())
			pdf.Ln(1)
			pdf.SetX(marginLeft)
		} else {
			pdf.SetFont(fontFamily, "", 9)
			setColor(pdf, colorMuted)
		}

		pdf.CellFormat(labelWidth, 6, total.Label, "", 0, "R", false, 0, "")
		if total.Emphasise {
			setColor(pdf, colorPrimary)
		} else {
			setColor(pdf, colorText)
		}
		pdf.CellFormat(valueWidth, 6, total.Value, "", 1, "R", false, 0, "")
	}
	pdf.Ln(4)
}

func drawNotes(pdf *fpdf.Fpdf, doc Document) {
	if doc.PaymentInstructions != "" {
		pdf.SetFont(fontFamily, "B", 8.5)
		setColor(pdf, colorText)
		pdf.CellFormat(contentW, 5, "Ödeme Bilgileri", "", 1, "L", false, 0, "")

		setFill(pdf, colorZebra)
		setDraw(pdf, colorBorder)
		pdf.SetFont(fontFamily, "", 8.5)
		setColor(pdf, colorMuted)

		x, y := pdf.GetX(), pdf.GetY()
		lines := pdf.SplitLines([]byte(doc.PaymentInstructions), contentW-8)
		height := float64(len(lines))*4.4 + 5
		pdf.Rect(x, y, contentW, height, "FD")
		pdf.SetXY(x+4, y+2.5)
		pdf.MultiCell(contentW-8, 4.4, doc.PaymentInstructions, "", "L", false)
		pdf.SetY(y + height + 4)
	}

	if doc.Notes != "" {
		pdf.SetFont(fontFamily, "B", 8.5)
		setColor(pdf, colorText)
		pdf.CellFormat(contentW, 5, "Notlar", "", 1, "L", false, 0, "")
		pdf.SetFont(fontFamily, "", 8.5)
		setColor(pdf, colorMuted)
		pdf.MultiCell(contentW, 4.4, doc.Notes, "", "L", false)
	}
}
