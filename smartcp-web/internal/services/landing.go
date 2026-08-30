package services

import (
	"context"
	"strings"

	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
)

// LandingService assembles the public marketing page. Everything it returns is
// operator-editable: the copy lives in settings and the repeatable cards in the
// landing_blocks table, so the page changes without a deploy.
type LandingService struct{ c *Container }

// Landing is the payload the public page renders in one request.
type Landing struct {
	Enabled      bool                  `json:"enabled"`
	Company      LandingCompany        `json:"company"`
	Copy         map[string]string     `json:"copy"`
	Features     []models.LandingBlock `json:"features"`
	FAQ          []models.LandingBlock `json:"faq"`
	Testimonials []models.LandingBlock `json:"testimonials"`
	Stats        []models.LandingBlock `json:"stats"`
	Plans        []CatalogueGroup      `json:"plans"`
	Currency     models.Currency       `json:"currency"`
}

// LandingCompany is the operator's public identity, shown in the header,
// footer and contact block.
type LandingCompany struct {
	Name    string `json:"name"`
	Logo    string `json:"logo_url"`
	Email   string `json:"support_email"`
	Phone   string `json:"phone"`
	Address string `json:"address"`
}

// landingCopyKeys are the settings the page reads. Listing them explicitly
// keeps unrelated configuration (and any secret) out of a public response.
var landingCopyKeys = []string{
	SetLandingHeroTag, SetLandingHeroTitle, SetLandingHeroText,
	SetLandingHeroCTA, SetLandingHeroCTALink, SetLandingHeroAlt, SetLandingHeroAltLink,
	SetLandingFeatTitle, SetLandingFeatText,
	SetLandingPlansTitle, SetLandingPlansText, SetLandingPlansShow,
	SetLandingDomainShow, SetLandingDomainTitle, SetLandingDomainText,
	SetLandingFAQTitle,
	SetLandingCTATitle, SetLandingCTAText, SetLandingCTALabel,
	SetLandingFooterText, SetLandingMetaTitle, SetLandingMetaDesc,
}

// Page builds the landing payload for the given currency.
func (s *LandingService) Page(ctx context.Context, currencyCode string) (*Landing, error) {
	defaults := Defaults()
	copy := make(map[string]string, len(landingCopyKeys))
	for _, key := range landingCopyKeys {
		// The key is returned without its "landing." prefix so the front end
		// reads copy.hero_title rather than the fully qualified name.
		copy[strings.TrimPrefix(key, "landing.")] = s.c.Settings.GetOr(ctx, key, defaults[key])
	}

	var blocks []models.LandingBlock
	if err := s.c.DB.WithContext(ctx).Where("visible = ?", true).
		Order("sort_order asc, id asc").Find(&blocks).Error; err != nil {
		return nil, httpx.FromDB(err)
	}

	page := &Landing{
		Enabled: s.c.Settings.Bool(ctx, SetLandingEnabled, true),
		Company: LandingCompany{
			Name:    s.c.Settings.GetOr(ctx, SetCompanyName, s.c.Cfg.App.Name),
			Logo:    s.c.Settings.Get(ctx, SetLogoURL),
			Email:   s.c.Settings.Get(ctx, SetSupportEmail),
			Phone:   s.c.Settings.Get(ctx, SetLandingPhone),
			Address: s.c.Settings.GetOr(ctx, SetLandingAddress, s.c.Settings.Get(ctx, SetCompanyAddress)),
		},
		Copy:         copy,
		Features:     []models.LandingBlock{},
		FAQ:          []models.LandingBlock{},
		Testimonials: []models.LandingBlock{},
		Stats:        []models.LandingBlock{},
	}

	for _, block := range blocks {
		switch block.Kind {
		case "feature":
			page.Features = append(page.Features, block)
		case "faq":
			page.FAQ = append(page.FAQ, block)
		case "testimonial":
			page.Testimonials = append(page.Testimonials, block)
		case "stat":
			page.Stats = append(page.Stats, block)
		}
	}

	// Plans come from the live catalogue, so the marketing page can never show
	// a price the order form would not honour.
	if copy["plans_visible"] != "false" {
		groups, err := s.c.Products.Catalogue(ctx, currencyCode)
		if err != nil {
			return nil, err
		}
		page.Plans = groups
	}
	page.Currency = s.c.Pricing.CurrencyOrDefault(ctx, currencyCode)

	return page, nil
}

// SeedBlocks installs a usable set of cards on a fresh install. It is
// idempotent: an operator who deletes a card does not get it back.
func (s *LandingService) SeedBlocks(ctx context.Context) error {
	var count int64
	if err := s.c.DB.WithContext(ctx).Model(&models.LandingBlock{}).
		Count(&count).Error; err != nil {
		return httpx.FromDB(err)
	}
	if count > 0 {
		return nil
	}

	blocks := []models.LandingBlock{
		{Kind: "feature", Icon: "Zap", SortOrder: 1, Visible: true,
			Title: "NVMe SSD hız",
			Body:  "Tüm sunucularımızda NVMe diskler ve LiteSpeed kullanıyoruz; siteniz ziyaretçiye ilk saniyede açılır."},
		{Kind: "feature", Icon: "ShieldCheck", SortOrder: 2, Visible: true,
			Title: "Ücretsiz SSL ve güvenlik",
			Body:  "Let's Encrypt sertifikaları otomatik kurulur ve yenilenir. Güvenlik duvarı ve kötü amaçlı yazılım taraması dahildir."},
		{Kind: "feature", Icon: "DatabaseBackup", SortOrder: 3, Visible: true,
			Title: "Günlük yedekleme",
			Body:  "Her gün otomatik yedek alınır, son 7 güne tek tıkla geri dönebilirsiniz."},
		{Kind: "feature", Icon: "Headset", SortOrder: 4, Visible: true,
			Title: "7/24 Türkçe destek",
			Body:  "Destek taleplerinize ortalama 15 dakika içinde, gerçek mühendislerden yanıt alırsınız."},
		{Kind: "feature", Icon: "Globe", SortOrder: 5, Visible: true,
			Title: "Alan adı yönetimi",
			Body:  "Alan adı kaydı, transferi, DNS ve yönlendirme ayarları aynı panelden yönetilir."},
		{Kind: "feature", Icon: "Gauge", SortOrder: 6, Visible: true,
			Title: "%99,9 çalışma süresi",
			Body:  "Yedekli ağ ve donanım altyapısıyla kesintisiz hizmet taahhüdü veriyoruz."},

		{Kind: "stat", SortOrder: 1, Visible: true, Title: "%99,9", Body: "Çalışma süresi"},
		{Kind: "stat", SortOrder: 2, Visible: true, Title: "15 dk", Body: "Ortalama yanıt süresi"},
		{Kind: "stat", SortOrder: 3, Visible: true, Title: "7/24", Body: "Teknik destek"},
		{Kind: "stat", SortOrder: 4, Visible: true, Title: "30 gün", Body: "Koşulsuz iade"},

		{Kind: "faq", SortOrder: 1, Visible: true,
			Title: "Siteme ne kadar sürede geçebilirim?",
			Body:  "Ödeme onaylandıktan sonra hesabınız dakikalar içinde kurulur. Mevcut sitenizin taşınmasını ücretsiz olarak biz yaparız."},
		{Kind: "faq", SortOrder: 2, Visible: true,
			Title: "Paketimi sonradan yükseltebilir miyim?",
			Body:  "Evet. Panelden tek tıkla yükseltirsiniz; kalan sürenizin ücreti yeni pakete mahsup edilir."},
		{Kind: "faq", SortOrder: 3, Visible: true,
			Title: "Alan adım başka firmada, taşıyabilir miyim?",
			Body:  "Taşıyabilirsiniz. Transfer işlemini panelden başlatırsınız, adımlarda size yardımcı oluruz."},
		{Kind: "faq", SortOrder: 4, Visible: true,
			Title: "İade koşullarınız nedir?",
			Body:  "İlk 30 gün içinde memnun kalmazsanız, sorusuz şekilde ücret iadesi yapıyoruz."},

		{Kind: "testimonial", SortOrder: 1, Visible: true,
			Title: "Taşıma işlemini bizim yerimize yaptılar, tek bir dakika bile kesinti yaşamadık.",
			Meta:  "Elif Kaya · Kurucu, Atölye Studio"},
		{Kind: "testimonial", SortOrder: 2, Visible: true,
			Title: "E-ticaret sitemiz kampanya günlerinde bile yavaşlamadı. Destek ekibi gerçekten hızlı.",
			Meta:  "Mert Demir · Genel Müdür, Moda Sepeti"},
		{Kind: "testimonial", SortOrder: 3, Visible: true,
			Title: "Panel sade ve anlaşılır; faturalarımızı ve alan adlarımızı tek yerden takip ediyoruz.",
			Meta:  "Ayşe Yıldırım · Bilgi İşlem, Vega Yapı"},
	}

	return s.c.DB.WithContext(ctx).Create(&blocks).Error
}
