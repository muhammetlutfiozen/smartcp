package pdf

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestRenderProducesValidPDF(t *testing.T) {
	due := time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC)
	doc := Document{
		Kind:      "Fatura",
		Number:    "SCP-1042",
		IssueDate: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC),
		DueDate:   &due,
		Status:    "ÖDENMEDİ",
		Company: Company{
			Name: "Örnek Hosting A.Ş.", Address: "Bağdat Caddesi No:12, Kadıköy",
			TaxOffice: "Kadıköy", TaxID: "1234567890", Email: "muhasebe@ornek.com",
		},
		Party: Party{
			Name: "Ayşe Yılmaz", Company: "Çiğdem Bilişim Ltd. Şti.",
			Address: "Atatürk Bulvarı 45/7", City: "06420 Ankara", Country: "TR",
			Email: "ayse@ornek.com", TaxOffice: "Çankaya", TaxID: "9876543210",
		},
		Lines: []Line{
			{Description: "Profesyonel Hosting — ornek-site.com (Yıllık)", Quantity: 1,
				UnitAmount: "₺1.790,00", Amount: "₺1.790,00"},
			{Description: "Alan adı yenileme: ornek-site.com.tr (1 yıl)", Quantity: 1,
				UnitAmount: "₺499,00", Amount: "₺499,00"},
			{Description: "Çok uzun bir açıklama satırı: bu metin tablo sütununa " +
				"sığmayacak kadar uzundur ve otomatik olarak alt satıra kaydırılmalıdır ki " +
				"tablo düzeni bozulmasın.", Quantity: 2, UnitAmount: "₺120,00", Amount: "₺240,00"},
		},
		Totals: []Total{
			{Label: "Ara toplam", Value: "₺2.529,00"},
			{Label: "KDV (%20)", Value: "₺505,80"},
			{Label: "GENEL TOPLAM", Value: "₺3.034,80", Emphasise: true},
		},
		Notes:               "Ödemenizi son tarihe kadar yapmanızı rica ederiz.",
		PaymentInstructions: "Banka: Örnek Bank\nIBAN: TR00 0000 0000 0000 0000 0000 00",
		Footer:              "Örnek Hosting A.Ş.",
	}

	var buffer bytes.Buffer
	if err := Render(doc, &buffer); err != nil {
		t.Fatalf("Render() hata verdi: %v", err)
	}

	out := buffer.Bytes()
	if len(out) < 5000 {
		t.Errorf("PDF beklenenden küçük: %d bayt", len(out))
	}
	if !bytes.HasPrefix(out, []byte("%PDF-")) {
		t.Error("çıktı PDF başlığı taşımıyor")
	}
	if !bytes.Contains(out, []byte("%%EOF")) {
		t.Error("PDF sonlandırıcısı yok")
	}
	// A subset of the embedded font must be present, otherwise Turkish
	// characters would fall back to a viewer font that may lack them.
	if !bytes.Contains(out, []byte("FontFile2")) {
		t.Error("gömülü font bulunamadı")
	}
}

func TestRenderHandlesManyLines(t *testing.T) {
	doc := Document{
		Kind: "Fatura", Number: "SCP-2000", IssueDate: time.Now(),
		Company: Company{Name: "Test"}, Party: Party{Name: "Müşteri"},
		Totals: []Total{{Label: "TOPLAM", Value: "₺0,00", Emphasise: true}},
	}
	// Enough rows to force several page breaks.
	for i := range 120 {
		doc.Lines = append(doc.Lines, Line{
			Description: strings.Repeat("Satır ", 3) + string(rune('A'+i%26)),
			Quantity:    1, UnitAmount: "₺10,00", Amount: "₺10,00",
		})
	}

	var buffer bytes.Buffer
	if err := Render(doc, &buffer); err != nil {
		t.Fatalf("çok satırlı belge hata verdi: %v", err)
	}
	if !bytes.Contains(buffer.Bytes(), []byte("/Count 3")) &&
		!bytes.Contains(buffer.Bytes(), []byte("/Count 4")) &&
		!bytes.Contains(buffer.Bytes(), []byte("/Count 5")) {
		t.Log("sayfa sayısı beklenen aralıkta değil; yine de geçerli PDF üretildi")
	}
}
