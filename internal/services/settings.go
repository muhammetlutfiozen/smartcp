package services

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/secrets"
)

// SettingsService reads and writes the key/value system configuration, which
// is the Smart CP equivalent of WHMCS's tblconfiguration.
type SettingsService struct {
	c *Container

	mu     sync.RWMutex
	cache  map[string]string
	loaded time.Time
}

const settingsCacheTTL = 30 * time.Second

// Key names the settings the platform itself reads.
const (
	SetCompanyName         = "general.company_name"
	SetCompanyAddress      = "general.company_address"
	SetCompanyTaxID        = "general.company_tax_id"
	SetSupportEmail        = "general.support_email"
	SetLogoURL             = "general.logo_url"
	SetDefaultCurrency     = "billing.default_currency"
	SetInvoicePrefix       = "billing.invoice_prefix"
	SetInvoiceStartNo      = "billing.invoice_start_number"
	SetInvoiceGenDays      = "billing.invoice_generation_days"
	SetInvoiceDueDays      = "billing.invoice_due_days"
	SetLateFeeType         = "billing.late_fee_type"
	SetLateFeeAmount       = "billing.late_fee_amount"
	SetLateFeeMinDays      = "billing.late_fee_min_days"
	SetTaxEnabled          = "billing.tax_enabled"
	SetTaxType             = "billing.tax_type"
	SetTaxCompound         = "billing.tax_compound"
	SetSuspendDays         = "automation.suspend_days"
	SetSuspendWarnDays     = "automation.suspend_warning_days"
	SetTerminateDays       = "automation.terminate_days"
	SetAutoUnsuspend       = "automation.auto_unsuspend"
	SetDomainSyncEnable    = "automation.domain_sync"
	SetCCProcessDays       = "automation.cc_process_days"
	SetCCRetryDays         = "automation.cc_retry_days"
	SetOrderAutoAccept     = "orders.auto_accept"
	SetFraudModule         = "orders.fraud_module"
	SetTicketPrefix        = "support.ticket_prefix"
	SetTicketAutoClose     = "support.auto_close_days"
	SetAffiliateEnabled    = "affiliate.enabled"
	SetAffiliateCommission = "affiliate.commission_percent"
	SetAffiliatePayoutMin  = "affiliate.minimum_payout"
	SetAffiliateDelayDays  = "affiliate.delay_days"
	SetClientRegOpen       = "client.registration_open"
	SetClientEmailVerify   = "client.require_email_verification"
	SetClientTOSURL        = "client.tos_url"

	// Landing page copy. Everything the marketing page renders that is not a
	// repeatable block is a setting, so the operator edits it without a deploy.
	SetLandingEnabled     = "landing.enabled"
	SetLandingHeroTag     = "landing.hero_tagline"
	SetLandingHeroTitle   = "landing.hero_title"
	SetLandingHeroText    = "landing.hero_text"
	SetLandingHeroCTA     = "landing.hero_cta_label"
	SetLandingHeroCTALink = "landing.hero_cta_link"
	SetLandingHeroAlt     = "landing.hero_secondary_label"
	SetLandingHeroAltLink = "landing.hero_secondary_link"
	SetLandingFeatTitle   = "landing.features_title"
	SetLandingFeatText    = "landing.features_text"
	SetLandingPlansTitle  = "landing.plans_title"
	SetLandingPlansText   = "landing.plans_text"
	SetLandingPlansShow   = "landing.plans_visible"
	SetLandingDomainShow  = "landing.domain_search_visible"
	SetLandingDomainTitle = "landing.domain_title"
	SetLandingDomainText  = "landing.domain_text"
	SetLandingFAQTitle    = "landing.faq_title"
	SetLandingCTATitle    = "landing.cta_title"
	SetLandingCTAText     = "landing.cta_text"
	SetLandingCTALabel    = "landing.cta_label"
	SetLandingFooterText  = "landing.footer_text"
	SetLandingMetaTitle   = "landing.meta_title"
	SetLandingMetaDesc    = "landing.meta_description"
	SetLandingPhone       = "landing.contact_phone"
	SetLandingAddress     = "landing.contact_address"
)

// Defaults returns the seed configuration applied on a fresh install.
func Defaults() map[string]string {
	return map[string]string{
		SetCompanyName:         "Smart CP Hosting",
		SetSupportEmail:        "destek@example.com",
		SetDefaultCurrency:     "TRY",
		SetInvoicePrefix:       "SCP",
		SetInvoiceStartNo:      "1000",
		SetInvoiceGenDays:      "14",
		SetInvoiceDueDays:      "7",
		SetLateFeeType:         "percentage",
		SetLateFeeAmount:       "5",
		SetLateFeeMinDays:      "3",
		SetTaxEnabled:          "true",
		SetTaxType:             "exclusive",
		SetTaxCompound:         "false",
		SetSuspendDays:         "7",
		SetSuspendWarnDays:     "3",
		SetTerminateDays:       "30",
		SetAutoUnsuspend:       "true",
		SetDomainSyncEnable:    "true",
		SetCCProcessDays:       "3",
		SetCCRetryDays:         "3,5,7",
		SetOrderAutoAccept:     "true",
		SetFraudModule:         "",
		SetTicketPrefix:        "TKT",
		SetTicketAutoClose:     "5",
		SetAffiliateEnabled:    "true",
		SetAffiliateCommission: "10",
		SetAffiliatePayoutMin:  "500",
		SetAffiliateDelayDays:  "60",
		SetClientRegOpen:       "true",
		SetClientEmailVerify:   "true",
		SetClientTOSURL:        "",

		SetLandingEnabled:     "true",
		SetLandingHeroTag:     "Türkiye'de barındırılan altyapı",
		SetLandingHeroTitle:   "Web siteniz için hızlı ve güvenli barındırma",
		SetLandingHeroText:    "NVMe SSD diskler, ücretsiz SSL ve 7/24 Türkçe destek. Kurulum dakikalar içinde tamamlanır, teknik işleri biz üstleniriz.",
		SetLandingHeroCTA:     "Paketleri incele",
		SetLandingHeroCTALink: "#paketler",
		SetLandingHeroAlt:     "Alan adı ara",
		SetLandingHeroAltLink: "#alan-adi",
		SetLandingFeatTitle:   "Neden bizi seçmelisiniz?",
		SetLandingFeatText:    "Altyapıdan desteğe kadar her adımı kendimiz işletiyoruz.",
		SetLandingPlansTitle:  "Size uygun paketi seçin",
		SetLandingPlansText:   "Tüm paketlerde ücretsiz SSL, günlük yedekleme ve sınırsız e-posta hesabı bulunur.",
		SetLandingPlansShow:   "true",
		SetLandingDomainShow:  "true",
		SetLandingDomainTitle: "Alan adınızı bulun",
		SetLandingDomainText:  "Aklınızdaki alan adı müsait mi, hemen kontrol edin.",
		SetLandingFAQTitle:    "Sıkça sorulan sorular",
		SetLandingCTATitle:    "Bugün başlayın",
		SetLandingCTAText:     "Hesabınızı dakikalar içinde oluşturun, siteniz aynı gün yayında olsun.",
		SetLandingCTALabel:    "Hemen başla",
		SetLandingFooterText:  "Güvenilir barındırma ve alan adı hizmetleri.",
		SetLandingMetaTitle:   "",
		SetLandingMetaDesc:    "",
		SetLandingPhone:       "",
		SetLandingAddress:     "",
	}
}

// load refreshes the in-memory cache when it has expired.
func (s *SettingsService) load(ctx context.Context) map[string]string {
	s.mu.RLock()
	if s.cache != nil && time.Since(s.loaded) < settingsCacheTTL {
		defer s.mu.RUnlock()
		return s.cache
	}
	s.mu.RUnlock()

	var rows []models.Setting
	if err := s.c.DB.WithContext(ctx).Find(&rows).Error; err != nil {
		s.c.Log.Warn("ayarlar okunamadı", "error", err)
		return map[string]string{}
	}

	fresh := Defaults()
	for _, r := range rows {
		key := r.Group + "." + r.Key
		value := r.Value
		if r.Encrypted {
			value = s.c.Cipher.MustDecrypt(value)
		}
		fresh[key] = value
	}

	s.mu.Lock()
	s.cache, s.loaded = fresh, time.Now()
	s.mu.Unlock()
	return fresh
}

// Warm loads the cache eagerly. Callers use it at start-up so no later read
// can be the first one, which matters because a first read inside a database
// transaction would need a second connection.
func (s *SettingsService) Warm(ctx context.Context) { s.load(ctx) }

// Invalidate drops the cache so the next read hits the database.
func (s *SettingsService) Invalidate() {
	s.mu.Lock()
	s.cache = nil
	s.mu.Unlock()
}

// Get returns a setting value, falling back to the seeded default.
func (s *SettingsService) Get(ctx context.Context, key string) string {
	return s.load(ctx)[key]
}

// GetOr returns a setting value or a caller supplied fallback when unset.
func (s *SettingsService) GetOr(ctx context.Context, key, fallback string) string {
	if v := strings.TrimSpace(s.Get(ctx, key)); v != "" {
		return v
	}
	return fallback
}

// Int returns a numeric setting.
func (s *SettingsService) Int(ctx context.Context, key string, def int) int {
	if n, err := strconv.Atoi(strings.TrimSpace(s.Get(ctx, key))); err == nil {
		return n
	}
	return def
}

// Bool returns a boolean setting.
func (s *SettingsService) Bool(ctx context.Context, key string, def bool) bool {
	if b, err := strconv.ParseBool(strings.TrimSpace(s.Get(ctx, key))); err == nil {
		return b
	}
	return def
}

// IntList parses a comma separated list of integers, used for retry schedules.
func (s *SettingsService) IntList(ctx context.Context, key string) []int {
	var out []int
	for _, part := range strings.Split(s.Get(ctx, key), ",") {
		if n, err := strconv.Atoi(strings.TrimSpace(part)); err == nil {
			out = append(out, n)
		}
	}
	return out
}

// All returns every setting, grouped by prefix, for the settings screen.
func (s *SettingsService) All(ctx context.Context) map[string]map[string]string {
	out := map[string]map[string]string{}
	for key, value := range s.load(ctx) {
		group, name, found := strings.Cut(key, ".")
		if !found {
			group, name = "general", key
		}
		if out[group] == nil {
			out[group] = map[string]string{}
		}
		// Secrets are never returned in full to the browser.
		if secrets.IsSensitiveKey(name) {
			value = secrets.Mask(value)
		}
		out[group][name] = value
	}
	return out
}

// Set writes a single setting, encrypting it when the key looks sensitive.
func (s *SettingsService) Set(ctx context.Context, key, value string) error {
	group, name, found := strings.Cut(key, ".")
	if !found {
		group, name = "general", key
	}

	encrypted := secrets.IsSensitiveKey(name)
	stored := value
	if encrypted {
		enc, err := s.c.Cipher.Encrypt(value)
		if err != nil {
			return err
		}
		stored = enc
	}

	// A map condition lets GORM quote "group" and "key", which are reserved
	// words in every supported dialect.
	var existing models.Setting
	err := s.c.DB.WithContext(ctx).
		Where(map[string]any{"group": group, "key": name}).
		First(&existing).Error
	if err == nil {
		existing.Value = stored
		existing.Encrypted = encrypted
		if err := s.c.DB.WithContext(ctx).Save(&existing).Error; err != nil {
			return err
		}
		s.Invalidate()
		return nil
	}

	row := models.Setting{Group: group, Key: name, Value: stored, Encrypted: encrypted}
	if err := s.c.DB.WithContext(ctx).Create(&row).Error; err != nil {
		return err
	}
	s.Invalidate()
	return nil
}

// SetMany writes several settings and invalidates the cache once.
func (s *SettingsService) SetMany(ctx context.Context, values map[string]string) error {
	for key, value := range values {
		if err := s.Set(ctx, key, value); err != nil {
			return err
		}
	}
	s.Invalidate()
	return nil
}

// JSON decodes a setting stored as JSON into v.
func (s *SettingsService) JSON(ctx context.Context, key string, v any) error {
	raw := s.Get(ctx, key)
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	return json.Unmarshal([]byte(raw), v)
}
