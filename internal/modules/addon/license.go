package addon

import (
	"context"
	"fmt"
	"net"
	"sort"
	"strings"
	"time"

	"github.com/smartcp/smartcp/internal/modules"
)

// licenseCollection names the addon's record collection.
const licenseCollection = "licenses"

// License is one issued software licence key.
type License struct {
	Key          string    `json:"key"`
	ServiceID    uint      `json:"service_id"`
	ClientID     uint      `json:"client_id"`
	Product      string    `json:"product"`
	Domains      []string  `json:"domains"`
	IPs          []string  `json:"ips"`
	Status       string    `json:"status"` // active|suspended|expired|cancelled
	ValidUntil   time.Time `json:"valid_until"`
	LastCheck    time.Time `json:"last_check"`
	LastIP       string    `json:"last_ip"`
	CheckCount   int       `json:"check_count"`
	ReissueCount int       `json:"reissue_count"`
	MaxDomains   int       `json:"max_domains"`
	Notes        string    `json:"notes"`
	CreatedAt    time.Time `json:"created_at"`
}

// Expired reports whether the licence has run out at the given moment.
func (l License) Expired(at time.Time) bool {
	return !l.ValidUntil.IsZero() && at.After(l.ValidUntil)
}

// LicenseManager issues and validates software licence keys, the equivalent of
// the WHMCS Licensing Addon.
type LicenseManager struct{}

// Meta describes the module to the admin UI.
func (l *LicenseManager) Meta() modules.Meta {
	return modules.Meta{
		Name: "license_manager", DisplayName: "Lisans Yöneticisi", Kind: modules.KindAddon,
		Version: "1.0.0", Author: "Smart CP",
		Description:     "Yazılım ürünleriniz için lisans anahtarı üretir, doğrular ve domain/IP kilidi uygular.",
		WHMCSEquivalent: []string{"licensing"},
		Fields: []modules.Field{
			{Name: "key_prefix", Label: "Anahtar Öneki", Type: modules.FieldText, Default: "SCP"},
			{Name: "allow_local", Label: "Yerel Adreslere İzin Ver", Type: modules.FieldCheckbox, Default: "1",
				Description: "localhost ve özel IP aralıklarından gelen doğrulamalara izin verir."},
			{Name: "check_frequency", Label: "Doğrulama Sıklığı (saat)", Type: modules.FieldNumber, Default: "24"},
			{Name: "reissue_limit", Label: "Yeniden Yayın Limiti", Type: modules.FieldNumber, Default: "3"},
			{Name: "max_domains", Label: "Anahtar Başına Alan Adı", Type: modules.FieldNumber, Default: "1",
				Description: "0 girilirse alan adı sayısı sınırlanmaz."},
			{Name: "validity_months", Label: "Geçerlilik (ay)", Type: modules.FieldNumber, Default: "12"},
		},
	}
}

// Activate prepares the addon for use. The shared record store needs no
// schema, so there is nothing to build.
func (l *LicenseManager) Activate(ctx context.Context, cfg modules.AddonConfig) error { return nil }

// Deactivate keeps issued licences: disabling the module must not destroy the
// operator's customer data.
func (l *LicenseManager) Deactivate(ctx context.Context, cfg modules.AddonConfig) error { return nil }

// Pages lists the admin screens the addon contributes.
func (l *LicenseManager) Pages() []modules.AddonPage {
	return []modules.AddonPage{
		{Slug: "licenses", Title: "Lisanslar", Icon: "key", Permission: "services.view"},
	}
}

// Handle serves an addon action.
func (l *LicenseManager) Handle(
	ctx context.Context, cfg modules.AddonConfig, action string, payload map[string]any,
) (any, error) {
	switch action {
	case "list":
		return l.list(ctx, cfg, payload)
	case "get":
		return l.get(ctx, cfg, str(payload, "key"))
	case "issue":
		return l.issue(ctx, cfg, payload)
	case "update":
		return l.update(ctx, cfg, payload)
	case "validate":
		return l.validate(ctx, cfg, payload)
	case "suspend", "unsuspend", "cancel", "reissue":
		return l.transition(ctx, cfg, action, payload)
	case "delete":
		return l.delete(ctx, cfg, str(payload, "key"))
	default:
		return nil, fmt.Errorf("bilinmeyen işlem: %s", action)
	}
}

func (l *LicenseManager) list(
	ctx context.Context, cfg modules.AddonConfig, payload map[string]any,
) (any, error) {
	licenses, err := loadAll[License](ctx, cfg, licenseCollection)
	if err != nil {
		return nil, err
	}

	search := strings.ToLower(str(payload, "search"))
	status := str(payload, "status")
	clientID := toUint(payload["client_id"])

	at := now(cfg)
	out := make([]License, 0, len(licenses))
	for _, lic := range licenses {
		// Expiry is reported as it stands now, without needing a nightly job.
		if lic.Status == "active" && lic.Expired(at) {
			lic.Status = "expired"
		}
		if status != "" && lic.Status != status {
			continue
		}
		if clientID > 0 && lic.ClientID != clientID {
			continue
		}
		if search != "" && !licenseMatches(lic, search) {
			continue
		}
		out = append(out, lic)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func licenseMatches(lic License, search string) bool {
	if strings.Contains(strings.ToLower(lic.Key), search) ||
		strings.Contains(strings.ToLower(lic.Product), search) {
		return true
	}
	for _, domain := range lic.Domains {
		if strings.Contains(domain, search) {
			return true
		}
	}
	return false
}

func (l *LicenseManager) get(ctx context.Context, cfg modules.AddonConfig, key string) (any, error) {
	lic, ok, err := l.find(ctx, cfg, key)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("lisans bulunamadı: %s", key)
	}
	return lic, nil
}

func (l *LicenseManager) issue(
	ctx context.Context, cfg modules.AddonConfig, payload map[string]any,
) (any, error) {
	product := str(payload, "product")
	if product == "" {
		return nil, fmt.Errorf("ürün adı zorunludur")
	}

	at := now(cfg)
	validUntil, ok := date(payload, "valid_until")
	if !ok {
		months := cfg.Params.Int("validity_months", 12)
		if months <= 0 {
			months = 12
		}
		validUntil = at.AddDate(0, months, 0)
	}

	lic := License{
		Key:        generateKey(cfg.Params.StrOr("key_prefix", "SCP")),
		ServiceID:  toUint(payload["service_id"]),
		ClientID:   toUint(payload["client_id"]),
		Product:    product,
		Domains:    list(payload, "domains"),
		IPs:        list(payload, "ips"),
		Status:     "active",
		ValidUntil: validUntil,
		MaxDomains: int(num(payload, "max_domains")),
		Notes:      str(payload, "notes"),
		CreatedAt:  at,
	}
	if lic.MaxDomains == 0 {
		lic.MaxDomains = cfg.Params.Int("max_domains", 1)
	}

	if err := save(ctx, cfg, licenseCollection, lic.Key, lic); err != nil {
		return nil, err
	}
	return lic, nil
}

func (l *LicenseManager) update(
	ctx context.Context, cfg modules.AddonConfig, payload map[string]any,
) (any, error) {
	lic, ok, err := l.find(ctx, cfg, str(payload, "key"))
	if err != nil || !ok {
		return nil, orNotFound(err, str(payload, "key"))
	}

	if product := str(payload, "product"); product != "" {
		lic.Product = product
	}
	if _, has := payload["domains"]; has {
		lic.Domains = list(payload, "domains")
	}
	if _, has := payload["ips"]; has {
		lic.IPs = list(payload, "ips")
	}
	if _, has := payload["notes"]; has {
		lic.Notes = str(payload, "notes")
	}
	if _, has := payload["max_domains"]; has {
		lic.MaxDomains = int(num(payload, "max_domains"))
	}
	if until, ok := date(payload, "valid_until"); ok {
		lic.ValidUntil = until
		// Extending a lapsed licence brings it back into service.
		if lic.Status == "expired" && !lic.Expired(now(cfg)) {
			lic.Status = "active"
		}
	}

	if err := save(ctx, cfg, licenseCollection, lic.Key, lic); err != nil {
		return nil, err
	}
	return lic, nil
}

// validate is the check the licensed software itself calls. It answers with a
// reason rather than an error so the caller can show something useful.
func (l *LicenseManager) validate(
	ctx context.Context, cfg modules.AddonConfig, payload map[string]any,
) (any, error) {
	key := str(payload, "key")
	domain := strings.ToLower(strings.TrimPrefix(strings.TrimPrefix(
		str(payload, "domain"), "https://"), "http://"))
	domain = strings.TrimSuffix(strings.SplitN(domain, "/", 2)[0], ".")
	if host, _, err := net.SplitHostPort(domain); err == nil {
		domain = host
	}
	if strings.HasPrefix(domain, "www.") {
		domain = strings.TrimPrefix(domain, "www.")
	}
	ip := str(payload, "ip")

	lic, ok, err := l.find(ctx, cfg, key)
	if err != nil {
		return nil, err
	}
	if !ok {
		return invalid("Lisans anahtarı bulunamadı"), nil
	}

	at := now(cfg)
	switch {
	case lic.Status == "suspended":
		return invalid("Lisans askıya alınmış"), nil
	case lic.Status == "cancelled":
		return invalid("Lisans iptal edilmiş"), nil
	case lic.Expired(at):
		if lic.Status != "expired" {
			lic.Status = "expired"
			_ = save(ctx, cfg, licenseCollection, lic.Key, lic)
		}
		return invalid("Lisans süresi dolmuş"), nil
	}

	if !cfg.Params.Bool("allow_local") && isLocal(domain, ip) {
		return invalid("Yerel adreslerden doğrulamaya izin verilmiyor"), nil
	}

	// The first check binds the licence to the calling domain; later checks
	// must come from a bound one, up to the key's domain allowance.
	if domain != "" && !contains(lic.Domains, domain) {
		limit := lic.MaxDomains
		if limit == 0 {
			limit = cfg.Params.Int("max_domains", 1)
		}
		if limit > 0 && len(lic.Domains) >= limit {
			return invalid("Lisans bu alan adı için geçerli değil"), nil
		}
		lic.Domains = append(lic.Domains, domain)
	}
	if len(lic.IPs) > 0 && ip != "" && !contains(lic.IPs, ip) {
		return invalid("Lisans bu IP adresi için geçerli değil"), nil
	}

	lic.LastCheck = at
	lic.LastIP = ip
	lic.CheckCount++
	if err := save(ctx, cfg, licenseCollection, lic.Key, lic); err != nil {
		return nil, err
	}

	frequency := cfg.Params.Int("check_frequency", 24)
	if frequency <= 0 {
		frequency = 24
	}
	return map[string]any{
		"valid":       true,
		"status":      lic.Status,
		"product":     lic.Product,
		"valid_until": lic.ValidUntil,
		"domains":     lic.Domains,
		"next_check":  at.Add(time.Duration(frequency) * time.Hour),
	}, nil
}

func (l *LicenseManager) transition(
	ctx context.Context, cfg modules.AddonConfig, action string, payload map[string]any,
) (any, error) {
	key := str(payload, "key")
	lic, ok, err := l.find(ctx, cfg, key)
	if err != nil || !ok {
		return nil, orNotFound(err, key)
	}

	switch action {
	case "suspend":
		lic.Status = "suspended"
	case "unsuspend":
		if lic.Expired(now(cfg)) {
			return nil, fmt.Errorf("süresi dolmuş lisans yeniden açılamaz, önce geçerlilik tarihini uzatın")
		}
		lic.Status = "active"
	case "cancel":
		lic.Status = "cancelled"
	case "reissue":
		limit := cfg.Params.Int("reissue_limit", 3)
		if limit > 0 && lic.ReissueCount >= limit {
			return nil, fmt.Errorf("yeniden yayın limiti aşıldı (%d)", limit)
		}
		// Reissuing releases the bound domains so the customer can move hosts.
		lic.Domains, lic.IPs = nil, nil
		lic.ReissueCount++
		lic.Status = "active"
	}

	if err := save(ctx, cfg, licenseCollection, lic.Key, lic); err != nil {
		return nil, err
	}
	return lic, nil
}

func (l *LicenseManager) delete(ctx context.Context, cfg modules.AddonConfig, key string) (any, error) {
	if _, ok, err := l.find(ctx, cfg, key); err != nil || !ok {
		return nil, orNotFound(err, key)
	}
	if cfg.Store == nil {
		return nil, errNoStore
	}
	if err := cfg.Store.Delete(ctx, licenseCollection, key); err != nil {
		return nil, err
	}
	return map[string]any{"deleted": key}, nil
}

func (l *LicenseManager) find(
	ctx context.Context, cfg modules.AddonConfig, key string,
) (License, bool, error) {
	if key == "" {
		return License{}, false, nil
	}
	var lic License
	ok, err := load(ctx, cfg, licenseCollection, key, &lic)
	return lic, ok, err
}

func invalid(reason string) map[string]any {
	return map[string]any{"valid": false, "reason": reason}
}

func orNotFound(err error, key string) error {
	if err != nil {
		return err
	}
	return fmt.Errorf("lisans bulunamadı: %s", key)
}

// isLocal reports whether a validation came from a development machine.
func isLocal(domain, ip string) bool {
	switch domain {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	if strings.HasSuffix(domain, ".local") || strings.HasSuffix(domain, ".test") ||
		strings.HasSuffix(domain, ".localhost") {
		return true
	}
	if parsed := net.ParseIP(ip); parsed != nil {
		return parsed.IsLoopback() || parsed.IsPrivate() || parsed.IsLinkLocalUnicast()
	}
	return false
}
