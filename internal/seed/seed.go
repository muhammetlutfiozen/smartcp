// Package seed installs the baseline data a fresh Smart CP install needs:
// roles, currencies, e-mail templates, support departments and settings.
package seed

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"github.com/smartcp/smartcp/internal/auth"
	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/services"
)

// Run installs every missing baseline record. It is idempotent, so it can be
// re-run after an upgrade to pick up newly added templates.
func Run(ctx context.Context, svc *services.Container) error {
	steps := []struct {
		name string
		fn   func(context.Context, *services.Container) (int, error)
	}{
		{"roller", seedRoles},
		{"para birimleri", seedCurrencies},
		{"vergi kuralları", seedTaxRules},
		{"ayarlar", seedSettings},
		{"e-posta şablonları", seedEmailTemplates},
		{"destek departmanları", seedDepartments},
		{"sipariş durumları", seedOrderStatuses},
		{"alan adı uzantıları", seedTLDs},
		{"tanıtım sayfası", seedLanding},
	}

	for _, step := range steps {
		created, err := step.fn(ctx, svc)
		if err != nil {
			return fmt.Errorf("seed %s: %w", step.name, err)
		}
		if created > 0 {
			svc.Log.Info("başlangıç verisi eklendi",
				slog.String("step", step.name), slog.Int("count", created))
		}
	}
	return nil
}

func seedRoles(ctx context.Context, svc *services.Container) (int, error) {
	roles := []models.AdminRole{
		{Name: "Süper Yönetici", Description: "Tüm yetkilere sahiptir", IsSuper: true,
			Permissions: models.StringList{"*"}},
		{Name: "Destek Ekibi", Description: "Destek talepleri ve müşteri bilgileri",
			Permissions: models.StringList{
				"dashboard.view", "clients.view", "services.view", "domains.view",
				"invoices.view", "tickets.view", "tickets.reply", "tickets.manage",
				"support.content", "orders.view",
			}},
		{Name: "Muhasebe", Description: "Faturalar, ödemeler ve raporlar",
			Permissions: models.StringList{
				"dashboard.view", "clients.view", "invoices.view", "invoices.create",
				"invoices.edit", "invoices.capture", "invoices.refund", "quotes.view",
				"quotes.manage", "reports.view", "reports.financial", "orders.view", "orders.manage",
			}},
		{Name: "Sistem Yöneticisi", Description: "Sunucular, modüller ve sağlama",
			Permissions: models.StringList{
				"dashboard.view", "clients.view", "services.view", "services.edit",
				"services.provision", "servers.view", "servers.manage", "modules.view",
				"modules.manage", "logs.view", "automation.run", "domains.view", "domains.register",
			}},
		{Name: "Gözlemci", Description: "Sadece görüntüleme yetkisi",
			Permissions: models.StringList(auth.ReadOnlyPermissions())},
	}

	created := 0
	for _, role := range roles {
		var count int64
		svc.DB.WithContext(ctx).Model(&models.AdminRole{}).
			Where("name = ?", role.Name).Count(&count)
		if count > 0 {
			continue
		}
		if err := svc.DB.WithContext(ctx).Create(&role).Error; err != nil {
			return created, err
		}
		created++
	}
	return created, nil
}

func seedCurrencies(ctx context.Context, svc *services.Container) (int, error) {
	if err := svc.Pricing.EnsureDefaults(ctx); err != nil {
		return 0, err
	}
	return 0, nil
}

func seedTaxRules(ctx context.Context, svc *services.Container) (int, error) {
	var count int64
	svc.DB.WithContext(ctx).Model(&models.TaxRule{}).Count(&count)
	if count > 0 {
		return 0, nil
	}
	// Türkiye's standard VAT rate for hosting services.
	rule := models.TaxRule{
		Name: "KDV", Country: "TR", Rate: decimal.NewFromInt(20), Level: 1, Priority: 1,
	}
	if err := svc.DB.WithContext(ctx).Create(&rule).Error; err != nil {
		return 0, err
	}
	return 1, nil
}

func seedSettings(ctx context.Context, svc *services.Container) (int, error) {
	created := 0
	for key, value := range services.Defaults() {
		group, name, found := cut(key, ".")
		if !found {
			group, name = "general", key
		}
		var count int64
		svc.DB.WithContext(ctx).Model(&models.Setting{}).
			Where(map[string]any{"group": group, "key": name}).Count(&count)
		if count > 0 {
			continue
		}
		if err := svc.Settings.Set(ctx, key, value); err != nil {
			return created, err
		}
		created++
	}
	return created, nil
}

func seedDepartments(ctx context.Context, svc *services.Container) (int, error) {
	var count int64
	svc.DB.WithContext(ctx).Model(&models.TicketDepartment{}).Count(&count)
	if count > 0 {
		return 0, nil
	}

	departments := []models.TicketDepartment{
		{Name: "Teknik Destek", Description: "Sunucu, hosting ve yazılım sorunları",
			Email: "destek@example.com", SortOrder: 1, FeedbackRequest: true},
		{Name: "Satış", Description: "Ürün ve fiyat soruları", Email: "satis@example.com", SortOrder: 2},
		{Name: "Muhasebe", Description: "Fatura ve ödeme işlemleri",
			Email: "muhasebe@example.com", SortOrder: 3, ClientsOnly: true},
		{Name: "Alan Adı İşlemleri", Description: "Kayıt, transfer ve DNS",
			Email: "domain@example.com", SortOrder: 4, ClientsOnly: true},
	}
	if err := svc.DB.WithContext(ctx).Create(&departments).Error; err != nil {
		return 0, err
	}
	return len(departments), nil
}

func seedOrderStatuses(ctx context.Context, svc *services.Container) (int, error) {
	var count int64
	svc.DB.WithContext(ctx).Model(&models.OrderStatusDef{}).Count(&count)
	if count > 0 {
		return 0, nil
	}
	statuses := []models.OrderStatusDef{
		{Title: "Beklemede", Colour: "#EA580C", ShowPending: true, SortOrder: 1},
		{Title: "Ödeme Bekleniyor", Colour: "#F59E0B", ShowPending: true, SortOrder: 2},
		{Title: "Aktif", Colour: "#22C55E", ShowActive: true, SortOrder: 3},
		{Title: "İptal Edildi", Colour: "#DC2626", ShowCancelled: true, SortOrder: 4},
		{Title: "Dolandırıcılık", Colour: "#7F1D1D", ShowCancelled: true, SortOrder: 5},
	}
	if err := svc.DB.WithContext(ctx).Create(&statuses).Error; err != nil {
		return 0, err
	}
	return len(statuses), nil
}

func seedTLDs(ctx context.Context, svc *services.Container) (int, error) {
	var count int64
	svc.DB.WithContext(ctx).Model(&models.TLD{}).Count(&count)
	if count > 0 {
		return 0, nil
	}

	// The extensions a Turkish hosting company sells most, with no registrar
	// bound yet: the operator picks one once a registrar module is configured.
	list := []struct {
		ext   string
		group string
		order int
	}{
		{".com", "popular", 1}, {".net", "popular", 2}, {".org", "popular", 3},
		{".com.tr", "tr", 4}, {".net.tr", "tr", 5}, {".org.tr", "tr", 6},
		{".web.tr", "tr", 7}, {".info", "generic", 8}, {".biz", "generic", 9},
		{".co", "generic", 10}, {".dev", "tech", 11}, {".io", "tech", 12},
		{".xyz", "generic", 13}, {".online", "generic", 14}, {".site", "generic", 15},
		{".store", "generic", 16}, {".shop", "generic", 17}, {".tech", "tech", 18},
	}

	currency := svc.Pricing.Default(ctx)
	created := 0
	for _, item := range list {
		tld := models.TLD{
			Extension: item.ext, Group: item.group, SortOrder: item.order,
			AllowRegister: true, AllowTransfer: true, AllowRenew: true,
			DNSManagement: true, EmailForwarding: true, IDProtection: true,
			GracePeriod: 30, RedemptionPeriod: 30,
		}
		if err := svc.DB.WithContext(ctx).Create(&tld).Error; err != nil {
			return created, err
		}
		// A placeholder price keeps the storefront renderable before the
		// operator imports a real registrar price list.
		price := models.TLDPrice{
			TLDID: tld.ID, CurrencyID: currency.ID, Years: 1,
			Register: decimal.NewFromInt(499), Renew: decimal.NewFromInt(549),
			Transfer: decimal.NewFromInt(499), Redemption: decimal.NewFromInt(2500),
			Cost: decimal.NewFromInt(350),
		}
		if err := svc.DB.WithContext(ctx).Create(&price).Error; err != nil {
			return created, err
		}
		created++
	}
	return created, nil
}

// CreateAdmin adds the first staff account, or reports that one exists.
func CreateAdmin(ctx context.Context, svc *services.Container, username, email, password, firstName, lastName string) (*models.Admin, error) {
	var role models.AdminRole
	if err := svc.DB.WithContext(ctx).Where("is_super = ?", true).First(&role).Error; err != nil {
		return nil, fmt.Errorf("süper yönetici rolü bulunamadı, önce seed çalıştırın: %w", err)
	}

	var existing models.Admin
	err := svc.DB.WithContext(ctx).
		Where("username = ? OR email = ?", username, email).First(&existing).Error
	if err == nil {
		return &existing, fmt.Errorf("bu kullanıcı adı veya e-posta zaten kayıtlı")
	}

	hash, err := auth.HashPassword(password, svc.Cfg.Auth.BcryptCost)
	if err != nil {
		return nil, err
	}

	admin := models.Admin{
		RoleID: role.ID, Username: username, Email: email,
		FirstName: firstName, LastName: lastName, PasswordHash: hash,
		Active: true, Language: "tr", Timezone: svc.Cfg.App.Timezone,
		TicketNotifications: true,
	}
	if err := svc.DB.WithContext(ctx).Create(&admin).Error; err != nil {
		return nil, err
	}
	return &admin, nil
}

// Demo installs a small sample catalogue so a fresh install is explorable.
func Demo(ctx context.Context, svc *services.Container) error {
	var count int64
	svc.DB.WithContext(ctx).Model(&models.Product{}).Count(&count)
	if count > 0 {
		return nil
	}
	currency := svc.Pricing.Default(ctx)

	return svc.Tx(ctx, func(tx *gorm.DB) error {
		group := models.ProductGroup{
			Name: "Paylaşımlı Hosting", Slug: "paylasimli-hosting",
			Headline: "Hızlı ve güvenli web hosting",
			Tagline:  "NVMe SSD, LiteSpeed ve ücretsiz SSL ile", SortOrder: 1,
		}
		if err := tx.Create(&group).Error; err != nil {
			return err
		}

		plans := []struct {
			name     string
			desc     string
			features []string
			monthly  int64
			annually int64
			disk     int64
			bw       int64
		}{
			{"Başlangıç", "Kişisel siteler ve bloglar için", []string{
				"10 GB NVMe SSD", "100 GB Trafik", "5 E-posta Hesabı",
				"Ücretsiz SSL", "Günlük Yedekleme"}, 79, 790, 10240, 102400},
			{"Profesyonel", "Küçük işletmeler ve e-ticaret için", []string{
				"50 GB NVMe SSD", "Sınırsız Trafik", "50 E-posta Hesabı",
				"Ücretsiz SSL", "Günlük Yedekleme", "Ücretsiz Alan Adı"}, 179, 1790, 51200, 0},
			{"Kurumsal", "Yüksek trafikli projeler için", []string{
				"150 GB NVMe SSD", "Sınırsız Trafik", "Sınırsız E-posta",
				"Ücretsiz SSL", "Saatlik Yedekleme", "Ücretsiz Alan Adı",
				"Öncelikli Destek"}, 349, 3490, 153600, 0},
		}

		for i, plan := range plans {
			product := models.Product{
				GroupID: group.ID, Type: models.ProductHostingAccount,
				Name: plan.name, Slug: services.Slugify(plan.name),
				ShortDesc: plan.desc, Features: models.StringList(plan.features),
				SortOrder: i + 1, ModuleName: "manual", AutoSetup: "payment",
				PayType: "recurring", TaxProduct: true, ShowDomainOptions: true,
				DiskLimit: plan.disk, BWLimit: plan.bw,
				Featured: i == 1,
			}
			if i > 0 {
				product.FreeDomain = "free"
				product.FreeDomainTLDs = models.StringList{".com", ".com.tr", ".net"}
			}
			if err := tx.Create(&product).Error; err != nil {
				return err
			}

			price := models.ProductPrice{
				RelType: "product", ProductID: product.ID, CurrencyID: currency.ID,
				Monthly:      decimal.NewFromInt(plan.monthly),
				Quarterly:    decimal.NewFromInt(plan.monthly * 3).Mul(decimal.NewFromFloat(0.95)).Round(2),
				SemiAnnually: decimal.NewFromInt(plan.monthly * 6).Mul(decimal.NewFromFloat(0.92)).Round(2),
				Annually:     decimal.NewFromInt(plan.annually),
				Biennially:   decimal.NewFromInt(plan.annually * 2).Mul(decimal.NewFromFloat(0.9)).Round(2),
				Triennially:  decimal.NewFromInt(-1),
				Setup:        decimal.Zero,
			}
			if err := tx.Create(&price).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func cut(s, sep string) (before, after string, found bool) {
	for i := 0; i+len(sep) <= len(s); i++ {
		if s[i:i+len(sep)] == sep {
			return s[:i], s[i+len(sep):], true
		}
	}
	return s, "", false
}

// seedLanding installs the default marketing cards. The service keeps it
// idempotent, so an operator's deletions are never undone.
func seedLanding(ctx context.Context, svc *services.Container) (int, error) {
	var before int64
	svc.DB.WithContext(ctx).Model(&models.LandingBlock{}).Count(&before)
	if err := svc.Landing.SeedBlocks(ctx); err != nil {
		return 0, err
	}
	var after int64
	svc.DB.WithContext(ctx).Model(&models.LandingBlock{}).Count(&after)
	return int(after - before), nil
}
