package auth

import "sort"

// Permission is a single capability an admin role can grant.
type Permission struct {
	Key      string `json:"key"`
	Group    string `json:"group"`
	Label    string `json:"label"`
	Critical bool   `json:"critical"`
}

// permissions is the authoritative catalogue rendered in the role editor.
var permissions = []Permission{
	{"dashboard.view", "Genel", "Kontrol panelini görüntüle", false},
	{"clients.view", "Müşteriler", "Müşterileri görüntüle", false},
	{"clients.create", "Müşteriler", "Müşteri oluştur", false},
	{"clients.edit", "Müşteriler", "Müşteri düzenle", false},
	{"clients.delete", "Müşteriler", "Müşteri sil", true},
	{"clients.login_as", "Müşteriler", "Müşteri hesabına giriş yap", true},
	{"clients.manage_credit", "Müşteriler", "Bakiye/kredi yönet", true},
	{"services.view", "Hizmetler", "Hizmetleri görüntüle", false},
	{"services.create", "Hizmetler", "Hizmet oluştur", false},
	{"services.edit", "Hizmetler", "Hizmet düzenle", false},
	{"services.delete", "Hizmetler", "Hizmet sil", true},
	{"services.provision", "Hizmetler", "Sunucu modülü komutları çalıştır", true},
	{"domains.view", "Alan Adları", "Alan adlarını görüntüle", false},
	{"domains.edit", "Alan Adları", "Alan adı düzenle", false},
	{"domains.register", "Alan Adları", "Kayıt/transfer/yenileme işlemleri", true},
	{"orders.view", "Siparişler", "Siparişleri görüntüle", false},
	{"orders.manage", "Siparişler", "Sipariş onayla/iptal et", false},
	{"orders.delete", "Siparişler", "Sipariş sil", true},
	{"invoices.view", "Faturalar", "Faturaları görüntüle", false},
	{"invoices.create", "Faturalar", "Fatura oluştur", false},
	{"invoices.edit", "Faturalar", "Fatura düzenle", false},
	{"invoices.delete", "Faturalar", "Fatura sil", true},
	{"invoices.capture", "Faturalar", "Ödeme çek / manuel ödeme ekle", true},
	{"invoices.refund", "Faturalar", "İade işlemi yap", true},
	{"quotes.view", "Teklifler", "Teklifleri görüntüle", false},
	{"quotes.manage", "Teklifler", "Teklif oluştur ve düzenle", false},
	{"tickets.view", "Destek", "Destek taleplerini görüntüle", false},
	{"tickets.reply", "Destek", "Destek talebi yanıtla", false},
	{"tickets.manage", "Destek", "Talep durumu/atama yönet", false},
	{"tickets.delete", "Destek", "Destek talebi sil", true},
	{"products.view", "Ürünler", "Ürünleri görüntüle", false},
	{"products.manage", "Ürünler", "Ürün ve grup yönet", false},
	{"promotions.manage", "Ürünler", "Promosyon kodu yönet", false},
	{"servers.view", "Sunucular", "Sunucuları görüntüle", false},
	{"servers.manage", "Sunucular", "Sunucu ekle/düzenle", true},
	{"modules.view", "Modüller", "Modülleri görüntüle", false},
	{"modules.manage", "Modüller", "Modül yapılandır ve etkinleştir", true},
	{"affiliates.view", "Ortaklık", "Ortaklık hesaplarını görüntüle", false},
	{"affiliates.manage", "Ortaklık", "Komisyon ve ödeme yönet", true},
	{"support.content", "İçerik", "Bilgi bankası, duyuru, indirme yönet", false},
	{"reports.view", "Raporlar", "Raporları görüntüle", false},
	{"reports.financial", "Raporlar", "Finansal raporlara eriş", true},
	{"settings.view", "Ayarlar", "Ayarları görüntüle", false},
	{"settings.manage", "Ayarlar", "Sistem ayarlarını değiştir", true},
	{"staff.view", "Yönetim", "Yöneticileri görüntüle", false},
	{"staff.manage", "Yönetim", "Yönetici ve rol yönet", true},
	{"logs.view", "Yönetim", "Sistem günlüklerini görüntüle", false},
	{"automation.run", "Yönetim", "Otomasyon görevlerini tetikle", true},
	{"migration.run", "Yönetim", "WHMCS aktarımı çalıştır", true},
	{"tools.export", "Araçlar", "Verileri CSV olarak dışa aktar", false},
	{"tools.mass_mail", "Araçlar", "Toplu e-posta gönder", true},
}

// Permissions returns the full catalogue, sorted by group then label.
func Permissions() []Permission {
	out := append([]Permission{}, permissions...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Group != out[j].Group {
			return out[i].Group < out[j].Group
		}
		return out[i].Label < out[j].Label
	})
	return out
}

// PermissionKeys returns every permission key.
func PermissionKeys() []string {
	out := make([]string, 0, len(permissions))
	for _, p := range permissions {
		out = append(out, p.Key)
	}
	return out
}

// ValidPermission reports whether a key exists in the catalogue.
func ValidPermission(key string) bool {
	if key == "*" {
		return true
	}
	for _, p := range permissions {
		if p.Key == key {
			return true
		}
	}
	return false
}

// FilterValid drops unknown keys from a submitted permission list.
func FilterValid(keys []string) []string {
	out := make([]string, 0, len(keys))
	seen := map[string]bool{}
	for _, k := range keys {
		if ValidPermission(k) && !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	return out
}

// ReadOnlyPermissions returns every non-destructive permission, used to seed
// the built-in "Gözlemci" role.
func ReadOnlyPermissions() []string {
	out := []string{}
	for _, p := range permissions {
		if !p.Critical {
			out = append(out, p.Key)
		}
	}
	return out
}
