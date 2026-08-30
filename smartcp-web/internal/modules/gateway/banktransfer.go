package gateway

import (
	"context"
	"strings"

	"github.com/smartcp/smartcp/internal/modules"
)

func init() {
	modules.RegisterGateway(&Offline{Name: "banktransfer", Display: "Havale / EFT",
		Desc:  "Müşteri fatura tutarını banka hesabınıza gönderir; ödeme yönetici tarafından onaylanır.",
		WHMCS: []string{"banktransfer"}})
	modules.RegisterGateway(&Offline{Name: "mailin", Display: "Kapıda / Elden Ödeme",
		Desc:  "Nakit veya çek ile elden yapılan ödemeler için.",
		WHMCS: []string{"mailin"}})
}

// Offline is the shared implementation of every gateway that does not talk to
// a remote system: bank transfer, cash and cheque. It renders instructions and
// leaves the invoice unpaid until staff record the payment.
type Offline struct {
	Name    string
	Display string
	Desc    string
	WHMCS   []string
}

// Meta describes the module to the admin UI.
func (o *Offline) Meta() modules.Meta {
	return modules.Meta{
		Name:            o.Name,
		DisplayName:     o.Display,
		Kind:            modules.KindGateway,
		Version:         "1.0.0",
		Author:          "Smart CP",
		Description:     o.Desc,
		WHMCSEquivalent: o.WHMCS,
		Capabilities:    []string{},
		Fields: []modules.Field{
			{Name: "instructions", Label: "Ödeme Talimatları", Type: modules.FieldTextarea, Required: true,
				Description: "Faturada ve ödeme sayfasında gösterilir. IBAN, hesap adı ve açıklama bilgisini yazın.",
				Default:     "Banka: \nHesap Adı: \nIBAN: \n\nAçıklama kısmına fatura numaranızı yazmayı unutmayın."},
			{Name: "bank_name", Label: "Banka Adı", Type: modules.FieldText},
			{Name: "account_holder", Label: "Hesap Sahibi", Type: modules.FieldText},
			{Name: "iban", Label: "IBAN", Type: modules.FieldText},
			{Name: "auto_mark_pending", Label: "Ödemeyi 'Beklemede' İşaretle", Type: modules.FieldCheckbox, Default: "1",
				Description: "Müşteri havale bildirimi yaptığında fatura ödeme bekliyor olarak işaretlenir."},
		},
	}
}

// Type reports that this gateway collects payment outside the platform.
func (o *Offline) Type() modules.GatewayType { return modules.GatewayOffline }

// Checkout renders the payment instructions rather than a redirect.
func (o *Offline) Checkout(ctx context.Context, req modules.PaymentRequest) (modules.PaymentForm, error) {
	instructions := req.Config.Params.Str("instructions")

	var b strings.Builder
	b.WriteString(`<div class="offline-instructions">`)
	if iban := req.Config.Params.Str("iban"); iban != "" {
		b.WriteString(`<dl>`)
		if bank := req.Config.Params.Str("bank_name"); bank != "" {
			b.WriteString(`<dt>Banka</dt><dd>` + escapeHTML(bank) + `</dd>`)
		}
		if holder := req.Config.Params.Str("account_holder"); holder != "" {
			b.WriteString(`<dt>Hesap Sahibi</dt><dd>` + escapeHTML(holder) + `</dd>`)
		}
		b.WriteString(`<dt>IBAN</dt><dd><code>` + escapeHTML(iban) + `</code></dd>`)
		b.WriteString(`<dt>Açıklama</dt><dd><code>` + escapeHTML(req.InvoiceNumber) + `</code></dd>`)
		b.WriteString(`</dl>`)
	}
	if instructions != "" {
		b.WriteString(`<p>` + strings.ReplaceAll(escapeHTML(instructions), "\n", "<br>") + `</p>`)
	}
	b.WriteString(`</div>`)

	return modules.PaymentForm{
		Method:      "NONE",
		HTML:        b.String(),
		ReferenceID: InvoiceRef(req.InvoiceID),
	}, nil
}

// escapeHTML renders text safe for embedding into the instructions block.
func escapeHTML(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")
	return r.Replace(s)
}
