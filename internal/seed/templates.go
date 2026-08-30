package seed

import (
	"context"

	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/services"
)

// layout wraps a message body in the shared responsive e-mail shell.
// The palette matches the admin interface so mail and app feel like one system.
func layout(title, body string) string {
	return `<!doctype html>
<html lang="tr"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>` + title + `</title></head>
<body style="margin:0;padding:0;background:#F8FAFC;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;color:#1E293B;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background:#F8FAFC;padding:32px 16px;">
<tr><td align="center">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:600px;background:#FFFFFF;border:1px solid #E2E8F0;border-radius:14px;overflow:hidden;">
<tr><td style="background:#2563EB;padding:22px 28px;">
<span style="color:#FFFFFF;font-size:18px;font-weight:600;letter-spacing:-0.01em;">{{.company_name}}</span>
</td></tr>
<tr><td style="padding:32px 28px;font-size:15px;line-height:1.65;">
<h1 style="margin:0 0 18px;font-size:20px;font-weight:600;letter-spacing:-0.02em;color:#1E293B;">` + title + `</h1>
` + body + `
</td></tr>
<tr><td style="padding:20px 28px;background:#F8FAFC;border-top:1px solid #E2E8F0;font-size:12px;color:#475569;">
{{.company_name}} &middot; <a href="mailto:{{.support_email}}" style="color:#2563EB;text-decoration:none;">{{.support_email}}</a><br>
Bu e-posta {{.date}} tarihinde gönderildi.
</td></tr>
</table>
</td></tr></table>
</body></html>`
}

// button renders the call-to-action used across the templates.
func button(label, url string) string {
	return `<p style="margin:26px 0;"><a href="` + url + `" style="display:inline-block;background:#EA580C;color:#FFFFFF;text-decoration:none;padding:12px 22px;border-radius:9px;font-weight:600;font-size:15px;">` + label + `</a></p>`
}

// seedEmailTemplates installs the transactional message set. Existing
// templates are left untouched so operator edits survive an upgrade.
func seedEmailTemplates(ctx context.Context, svc *services.Container) (int, error) {
	templates := []models.EmailTemplate{
		{
			Type: "general", Name: "Hoş Geldiniz", Slug: "client_welcome",
			Subject: "{{.company_name}} hesabınız hazır",
			Body: layout("Aramıza hoş geldiniz", `
<p>Merhaba {{.client_name}},</p>
<p>Hesabınız başarıyla oluşturuldu. Müşteri panelinden hizmetlerinizi yönetebilir, fatura ve destek işlemlerinizi takip edebilirsiniz.</p>`+
				button("Panele Giriş Yap", "{{.login_url}}")+`
<p style="color:#475569;font-size:14px;">Sorularınız için bize her zaman <a href="mailto:{{.support_email}}" style="color:#2563EB;">{{.support_email}}</a> adresinden ulaşabilirsiniz.</p>`),
		},
		{
			Type: "general", Name: "E-posta Doğrulama", Slug: "client_email_verify",
			Subject: "E-posta adresinizi doğrulayın",
			Body: layout("E-posta adresinizi doğrulayın", `
<p>Merhaba {{.client_name}},</p>
<p>Hesabınızı kullanmaya başlamak için e-posta adresinizi doğrulamanız gerekiyor.</p>`+
				button("E-postamı Doğrula", "{{.verify_url}}")+`
<p style="color:#475569;font-size:14px;">Bu isteği siz yapmadıysanız bu e-postayı yok sayabilirsiniz.</p>`),
		},
		{
			Type: "general", Name: "Şifre Sıfırlama", Slug: "password_reset",
			Subject: "Şifre sıfırlama talebi",
			Body: layout("Şifrenizi sıfırlayın", `
<p>Merhaba {{.client_name}},</p>
<p>Hesabınız için bir şifre sıfırlama talebi aldık. Aşağıdaki bağlantı <strong>{{.expires_at}}</strong> tarihine kadar geçerlidir.</p>`+
				button("Yeni Şifre Belirle", "{{.reset_url}}")+`
<p style="color:#475569;font-size:14px;">Bu talebi siz yapmadıysanız hiçbir işlem yapmanıza gerek yok; şifreniz değişmeyecek.</p>`),
		},
		{
			Type: "invoice", Name: "Yeni Fatura", Slug: "invoice_created",
			Subject: "{{.invoice_number}} numaralı faturanız oluşturuldu",
			Body: layout("Yeni faturanız hazır", `
<p>Merhaba {{.client_name}},</p>
<p><strong>{{.invoice_number}}</strong> numaralı faturanız oluşturuldu.</p>
<table role="presentation" cellpadding="0" cellspacing="0" style="width:100%;margin:20px 0;border:1px solid #E2E8F0;border-radius:10px;">
<tr><td style="padding:12px 16px;border-bottom:1px solid #E2E8F0;color:#475569;">Ara toplam</td><td align="right" style="padding:12px 16px;border-bottom:1px solid #E2E8F0;">{{.invoice_subtotal}}</td></tr>
<tr><td style="padding:12px 16px;border-bottom:1px solid #E2E8F0;color:#475569;">Vergi</td><td align="right" style="padding:12px 16px;border-bottom:1px solid #E2E8F0;">{{.invoice_tax}}</td></tr>
<tr><td style="padding:12px 16px;font-weight:600;">Genel toplam</td><td align="right" style="padding:12px 16px;font-weight:600;font-size:17px;">{{.invoice_total}}</td></tr>
</table>
<p>Son ödeme tarihi: <strong>{{.invoice_due_date}}</strong></p>`+
				button("Faturayı Öde", "{{.invoice_link}}")),
		},
		{
			Type: "invoice", Name: "Ödeme Onayı", Slug: "invoice_payment_confirmation",
			Subject: "{{.invoice_number}} numaralı fatura ödemeniz alındı",
			Body: layout("Ödemeniz alındı", `
<p>Merhaba {{.client_name}},</p>
<p><strong>{{.invoice_number}}</strong> numaralı fatura için <strong>{{.invoice_total}}</strong> tutarındaki ödemeniz alınmıştır. Teşekkür ederiz.</p>`+
				button("Faturayı Görüntüle", "{{.invoice_link}}")),
		},
		{
			Type: "invoice", Name: "Ödeme Hatırlatması", Slug: "invoice_due_reminder",
			Subject: "{{.invoice_number}} numaralı faturanızın son ödeme tarihi yaklaşıyor",
			Body: layout("Ödeme hatırlatması", `
<p>Merhaba {{.client_name}},</p>
<p><strong>{{.invoice_number}}</strong> numaralı, <strong>{{.invoice_balance}}</strong> tutarındaki faturanızın son ödeme tarihi <strong>{{.invoice_due}}</strong>.</p>
<p>Hizmetlerinizin kesintisiz devam etmesi için ödemenizi zamanında yapmanızı rica ederiz.</p>`+
				button("Şimdi Öde", "{{.invoice_link}}")),
		},
		{
			Type: "invoice", Name: "Gecikmiş Fatura (1. Uyarı)", Slug: "invoice_overdue_first",
			Subject: "{{.invoice_number}} numaralı faturanızın ödemesi gecikti",
			Body: layout("Ödemeniz gecikti", `
<p>Merhaba {{.client_name}},</p>
<p><strong>{{.invoice_number}}</strong> numaralı faturanızın son ödeme tarihi <strong>{{.invoice_due}}</strong> olarak geçmiştir. Kalan tutar: <strong>{{.invoice_balance}}</strong>.</p>
<p>Hizmetlerinizin askıya alınmaması için ödemenizi en kısa sürede tamamlamanızı rica ederiz.</p>`+
				button("Faturayı Öde", "{{.invoice_link}}")),
		},
		{
			Type: "invoice", Name: "Gecikmiş Fatura (Son Uyarı)", Slug: "invoice_overdue_final",
			Subject: "Son uyarı: {{.invoice_number}} numaralı fatura",
			Body: layout("Son ödeme uyarısı", `
<p>Merhaba {{.client_name}},</p>
<p><strong>{{.invoice_number}}</strong> numaralı faturanız uzun süredir ödenmemiş durumda. Kalan tutar: <strong>{{.invoice_balance}}</strong>.</p>
<p style="padding:14px 16px;background:#FEF2F2;border-left:3px solid #DC2626;border-radius:8px;">Ödeme yapılmaması durumunda hizmetleriniz askıya alınacak ve ardından sonlandırılacaktır.</p>`+
				button("Hemen Öde", "{{.invoice_link}}")),
		},
		{
			Type: "invoice", Name: "Otomatik Tahsilat Başarısız", Slug: "credit_card_payment_failed",
			Subject: "Otomatik ödeme alınamadı: {{.invoice_number}}",
			Body: layout("Otomatik ödeme alınamadı", `
<p>Merhaba {{.client_name}},</p>
<p><strong>{{.invoice_number}}</strong> numaralı fatura için kayıtlı kartınızdan yapılan tahsilat denemesi başarısız oldu.</p>
<p style="color:#475569;">Bankanızın bildirdiği sebep: {{.reason}}</p>
<p>Lütfen kart bilgilerinizi güncelleyin veya faturanızı manuel olarak ödeyin.</p>`),
		},
		{
			Type: "product", Name: "Hizmet Kurulumu Tamamlandı", Slug: "service_welcome",
			Subject: "{{.product_name}} hizmetiniz aktif",
			Body: layout("Hizmetiniz kullanıma hazır", `
<p>Merhaba {{.client_name}},</p>
<p><strong>{{.product_name}}</strong> hizmetiniz kuruldu ve kullanıma hazır.</p>
<table role="presentation" cellpadding="0" cellspacing="0" style="width:100%;margin:20px 0;border:1px solid #E2E8F0;border-radius:10px;font-size:14px;">
<tr><td style="padding:11px 16px;border-bottom:1px solid #E2E8F0;color:#475569;width:40%;">Alan adı</td><td style="padding:11px 16px;border-bottom:1px solid #E2E8F0;font-family:monospace;">{{.service_domain}}</td></tr>
<tr><td style="padding:11px 16px;border-bottom:1px solid #E2E8F0;color:#475569;">Kullanıcı adı</td><td style="padding:11px 16px;border-bottom:1px solid #E2E8F0;font-family:monospace;">{{.service_username}}</td></tr>
<tr><td style="padding:11px 16px;border-bottom:1px solid #E2E8F0;color:#475569;">Şifre</td><td style="padding:11px 16px;border-bottom:1px solid #E2E8F0;font-family:monospace;">{{.service_password}}</td></tr>
<tr><td style="padding:11px 16px;border-bottom:1px solid #E2E8F0;color:#475569;">Sunucu IP</td><td style="padding:11px 16px;border-bottom:1px solid #E2E8F0;font-family:monospace;">{{.service_ip}}</td></tr>
<tr><td style="padding:11px 16px;color:#475569;">İsim sunucuları</td><td style="padding:11px 16px;font-family:monospace;">{{.ns1}}<br>{{.ns2}}</td></tr>
</table>
<p style="padding:12px 16px;background:#FFF7ED;border-left:3px solid #EA580C;border-radius:8px;font-size:14px;">Güvenliğiniz için ilk girişinizde şifrenizi değiştirmenizi öneririz.</p>`+
				button("Hizmeti Yönet", "{{.panel_url}}")),
		},
		{
			Type: "product", Name: "Hizmet Askıya Alındı", Slug: "service_suspended",
			Subject: "{{.service_domain}} hizmetiniz askıya alındı",
			Body: layout("Hizmetiniz askıya alındı", `
<p>Merhaba {{.client_name}},</p>
<p><strong>{{.service_domain}}</strong> hizmetiniz askıya alınmıştır.</p>
<p style="color:#475569;">Sebep: {{.suspend_reason}}</p>
<p>Hizmetinizi yeniden aktif hale getirmek için bekleyen ödemenizi tamamlamanız yeterlidir.</p>`),
		},
		{
			Type: "product", Name: "Hizmet Yeniden Aktif", Slug: "service_unsuspended",
			Subject: "{{.service_domain}} hizmetiniz yeniden aktif",
			Body: layout("Hizmetiniz yeniden aktif", `
<p>Merhaba {{.client_name}},</p>
<p><strong>{{.service_domain}}</strong> hizmetiniz yeniden aktif hale getirildi. İlginiz için teşekkür ederiz.</p>`),
		},
		{
			Type: "product", Name: "Hizmet Sonlandırıldı", Slug: "service_terminated",
			Subject: "{{.service_domain}} hizmetiniz sonlandırıldı",
			Body: layout("Hizmetiniz sonlandırıldı", `
<p>Merhaba {{.client_name}},</p>
<p><strong>{{.service_domain}}</strong> hizmetiniz sonlandırılmıştır. Hizmete ait tüm veriler sunucudan kaldırılmıştır.</p>
<p style="color:#475569;font-size:14px;">Tekrar birlikte çalışmak isterseniz bize her zaman ulaşabilirsiniz.</p>`),
		},
		{
			Type: "domain", Name: "Alan Adı Kaydedildi", Slug: "domain_registered",
			Subject: "{{.domain_name}} alan adınız kaydedildi",
			Body: layout("Alan adınız kaydedildi", `
<p>Merhaba {{.client_name}},</p>
<p><strong>{{.domain_name}}</strong> alan adı adınıza başarıyla kaydedildi.</p>
<p>Bitiş tarihi: <strong>{{.expiry_date}}</strong><br>İsim sunucuları: {{.nameservers}}</p>`),
		},
		{
			Type: "domain", Name: "Alan Adı Yenilendi", Slug: "domain_renewed",
			Subject: "{{.domain_name}} alan adınız yenilendi",
			Body: layout("Alan adınız yenilendi", `
<p>Merhaba {{.client_name}},</p>
<p><strong>{{.domain_name}}</strong> alan adınız yenilendi. Yeni bitiş tarihi: <strong>{{.expiry_date}}</strong>.</p>`),
		},
		{
			Type: "domain", Name: "Alan Adı Süresi Doluyor", Slug: "domain_expiry_notice",
			Subject: "{{.domain_name}} alan adınızın süresi {{.days_left}} gün içinde doluyor",
			Body: layout("Alan adınızın süresi doluyor", `
<p>Merhaba {{.client_name}},</p>
<p><strong>{{.domain_name}}</strong> alan adınızın süresi <strong>{{.expiry_date}}</strong> tarihinde doluyor.</p>
<p>Yenileme ücreti: <strong>{{.renewal_cost}}</strong></p>
<p style="padding:12px 16px;background:#FFF7ED;border-left:3px solid #EA580C;border-radius:8px;font-size:14px;">Alan adınızı kaybetmemek için süresi dolmadan yenilemenizi öneririz.</p>`),
		},
		{
			Type: "domain", Name: "Transfer Tamamlandı", Slug: "domain_transfer_completed",
			Subject: "{{.domain_name}} transferi tamamlandı",
			Body: layout("Alan adı transferiniz tamamlandı", `
<p>Merhaba {{.client_name}},</p>
<p><strong>{{.domain_name}}</strong> alan adının transferi başarıyla tamamlandı. Artık müşteri panelinizden yönetebilirsiniz.</p>`),
		},
		{
			Type: "domain", Name: "Transfer Başarısız", Slug: "domain_transfer_failed",
			Subject: "{{.domain_name}} transferi tamamlanamadı",
			Body: layout("Alan adı transferi tamamlanamadı", `
<p>Merhaba {{.client_name}},</p>
<p><strong>{{.domain_name}}</strong> alan adının transferi tamamlanamadı.</p>
<p style="color:#475569;">Sebep: {{.reason}}</p>
<p>Destek ekibimiz size yardımcı olmaktan memnuniyet duyar.</p>`),
		},
		{
			Type: "support", Name: "Destek Talebi Alındı", Slug: "ticket_opened",
			Subject: "[{{.ticket_number}}] {{.ticket_subject}}",
			Body: layout("Destek talebiniz alındı", `
<p>Merhaba {{.client_name}},</p>
<p><strong>{{.ticket_number}}</strong> numaralı destek talebiniz <strong>{{.department}}</strong> departmanına iletildi.</p>
<div style="margin:18px 0;padding:16px;background:#F8FAFC;border-left:3px solid #2563EB;border-radius:8px;font-size:14px;">{{.ticket_message}}</div>`+
				button("Talebi Görüntüle", "{{.ticket_link}}")),
		},
		{
			Type: "support", Name: "Destek Yanıtı", Slug: "ticket_staff_reply",
			Subject: "[{{.ticket_number}}] {{.ticket_subject}} — yanıtlandı",
			Body: layout("Destek talebinize yanıt verildi", `
<p>Merhaba {{.client_name}},</p>
<p><strong>{{.ticket_number}}</strong> numaralı talebinize yanıt verildi:</p>
<div style="margin:18px 0;padding:16px;background:#F8FAFC;border-left:3px solid #22C55E;border-radius:8px;font-size:14px;">{{.ticket_message}}</div>`+
				button("Yanıtla", "{{.ticket_link}}")),
		},
		{
			Type: "support", Name: "Müşteri Yanıtı Bildirimi", Slug: "ticket_client_reply",
			Subject: "[{{.ticket_number}}] Yeni müşteri yanıtı",
			Body: layout("Destek talebine yeni yanıt", `
<p><strong>{{.ticket_number}}</strong> numaralı talebe yeni bir müşteri yanıtı eklendi:</p>
<div style="margin:18px 0;padding:16px;background:#F8FAFC;border-left:3px solid #EA580C;border-radius:8px;font-size:14px;">{{.ticket_message}}</div>`+
				button("Talebi Aç", "{{.ticket_link}}")),
		},
		{
			Type: "general", Name: "Sipariş Onayı", Slug: "order_confirmation",
			Subject: "Siparişiniz alındı: {{.order_number}}",
			Body: layout("Siparişiniz alındı", `
<p>Merhaba {{.client_name}},</p>
<p><strong>{{.order_number}}</strong> numaralı siparişiniz alındı. Toplam tutar: <strong>{{.order_total}}</strong>.</p>
<p>Ödemeniz tamamlandığında hizmetleriniz otomatik olarak kurulacaktır.</p>`+
				button("Faturayı Öde", "{{.invoice_link}}")),
		},
	}

	created := 0
	for _, tpl := range templates {
		var count int64
		svc.DB.WithContext(ctx).Model(&models.EmailTemplate{}).
			Where("slug = ?", tpl.Slug).Count(&count)
		if count > 0 {
			continue
		}
		tpl.Language = "tr"
		if err := svc.DB.WithContext(ctx).Create(&tpl).Error; err != nil {
			return created, err
		}
		created++
	}
	return created, nil
}
