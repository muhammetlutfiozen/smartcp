package services

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/modules"
)

// DomainService drives the registrar modules and the TLD price book.
type DomainService struct{ c *Container }

// registrarFor resolves the module and credentials for a registrar name.
func (s *DomainService) registrarFor(ctx context.Context, name string) (modules.RegistrarModule, modules.RegistrarConfig, error) {
	if name == "" {
		return nil, modules.RegistrarConfig{}, httpx.BadRequest("Kayıt firması tanımlanmamış")
	}
	var row models.Registrar
	if err := s.c.DB.WithContext(ctx).Where("module = ?", name).First(&row).Error; err != nil {
		return nil, modules.RegistrarConfig{}, httpx.NotFound("Kayıt firması yapılandırılmamış: " + name)
	}
	if !row.Active {
		return nil, modules.RegistrarConfig{}, httpx.BadRequest("Bu kayıt firması devre dışı")
	}
	mod, err := s.c.Registry.Registrar(name)
	if err != nil {
		return nil, modules.RegistrarConfig{}, httpx.NotFound(err.Error())
	}
	return mod, modules.RegistrarConfig{
		ID:       row.ID,
		Name:     row.Name,
		TestMode: row.TestMode,
		Params:   modules.Params(s.c.Cipher.DecryptMap(row.Settings)),
	}, nil
}

// SearchResult is one row of a domain search.
type SearchResult struct {
	Domain    string       `json:"domain"`
	TLD       string       `json:"tld"`
	Available bool         `json:"available"`
	Premium   bool         `json:"premium"`
	Register  models.Money `json:"register_price"`
	Renew     models.Money `json:"renew_price"`
	Transfer  models.Money `json:"transfer_price"`
	Currency  string       `json:"currency"`
	Reason    string       `json:"reason,omitempty"`
	Suggested bool         `json:"suggested"`
}

// Search checks a domain across the configured extensions and attaches prices.
func (s *DomainService) Search(ctx context.Context, query, currencyCode string, extensions []string) ([]SearchResult, error) {
	sld, requested := splitQuery(query)
	if sld == "" {
		return nil, httpx.BadRequest("Aranacak alan adını girin")
	}
	currency := s.c.Pricing.CurrencyOrDefault(ctx, currencyCode)

	var tlds []models.TLD
	q := s.c.DB.WithContext(ctx).Where("allow_register = ?", true)
	switch {
	case len(extensions) > 0:
		q = q.Where("extension IN ?", normaliseExtensions(extensions))
	case requested != "":
		q = q.Where("extension = ?", requested)
	default:
		q = q.Order("sort_order asc").Limit(12)
	}
	if err := q.Preload("Prices").Find(&tlds).Error; err != nil {
		return nil, httpx.FromDB(err)
	}
	if len(tlds) == 0 {
		return nil, httpx.BadRequest("Aranan uzantı desteklenmiyor")
	}

	// Group by registrar so each module receives a single bulk lookup.
	byRegistrar := map[string][]models.TLD{}
	for _, tld := range tlds {
		byRegistrar[tld.Registrar] = append(byRegistrar[tld.Registrar], tld)
	}

	results := make([]SearchResult, 0, len(tlds))
	for registrarName, group := range byRegistrar {
		exts := make([]string, 0, len(group))
		for _, t := range group {
			exts = append(exts, t.Extension)
		}

		lookup := map[string]modules.Availability{}
		mod, cfg, err := s.registrarFor(ctx, registrarName)
		if err == nil {
			availability, aErr := mod.CheckAvailability(ctx, cfg, sld, exts)
			if aErr != nil {
				s.c.Log.Warn("uygunluk sorgusu başarısız",
					"registrar", registrarName, "error", aErr.Error())
			}
			for _, a := range availability {
				lookup[strings.ToLower(a.Domain)] = a
			}
		}

		for _, tld := range group {
			name := sld + tld.Extension
			row := SearchResult{
				Domain: name, TLD: tld.Extension, Currency: currency.Code,
				Register: decimal.Zero, Renew: decimal.Zero, Transfer: decimal.Zero,
				Suggested: requested != "" && requested != tld.Extension,
			}
			if a, ok := lookup[strings.ToLower(name)]; ok {
				row.Available, row.Premium, row.Reason = a.Available, a.Premium, a.Reason
			} else if err != nil {
				row.Reason = "Kayıt firması yapılandırılmamış"
			} else {
				row.Reason = "Sorgulanamadı"
			}
			if price := findTLDPrice(tld.Prices, currency.ID, 1); price != nil {
				row.Register, row.Renew, row.Transfer = price.Register, price.Renew, price.Transfer
			}
			results = append(results, row)
		}
	}

	// Exact matches first, then available ones, then alphabetically.
	sort.SliceStable(results, func(i, j int) bool {
		if results[i].Suggested != results[j].Suggested {
			return !results[i].Suggested
		}
		if results[i].Available != results[j].Available {
			return results[i].Available
		}
		return results[i].Domain < results[j].Domain
	})
	return results, nil
}

func splitQuery(q string) (sld, tld string) {
	q = strings.ToLower(strings.TrimSpace(q))
	q = strings.TrimPrefix(q, "http://")
	q = strings.TrimPrefix(q, "https://")
	q = strings.TrimPrefix(q, "www.")
	q = strings.Trim(q, "/ ")
	if i := strings.Index(q, "."); i > 0 {
		return q[:i], q[i:]
	}
	return q, ""
}

func normaliseExtensions(in []string) []string {
	out := make([]string, 0, len(in))
	for _, e := range in {
		e = strings.ToLower(strings.TrimSpace(e))
		if e == "" {
			continue
		}
		if !strings.HasPrefix(e, ".") {
			e = "." + e
		}
		out = append(out, e)
	}
	return out
}

func findTLDPrice(prices []models.TLDPrice, currencyID uint, years int) *models.TLDPrice {
	for i := range prices {
		if prices[i].CurrencyID == currencyID && prices[i].Years == years {
			return &prices[i]
		}
	}
	for i := range prices {
		if prices[i].Years == years {
			return &prices[i]
		}
	}
	return nil
}

// Price resolves the register, renew and transfer price of an extension.
func (s *DomainService) Price(ctx context.Context, extension string, years int, currency models.Currency) (*models.TLDPrice, *models.TLD, error) {
	if !strings.HasPrefix(extension, ".") {
		extension = "." + extension
	}
	var tld models.TLD
	if err := s.c.DB.WithContext(ctx).Preload("Prices").
		Where("extension = ?", strings.ToLower(extension)).First(&tld).Error; err != nil {
		return nil, nil, httpx.BadRequest("Bu uzantı desteklenmiyor: " + extension)
	}
	if years < 1 {
		years = 1
	}
	price := findTLDPrice(tld.Prices, currency.ID, years)
	if price == nil {
		return nil, &tld, httpx.BadRequest("Bu uzantı için fiyat tanımlanmamış: " + extension)
	}
	return price, &tld, nil
}

// contactsFor builds the registrar contact set from a client account.
func (s *DomainService) contactsFor(client *models.Client) modules.ContactSet {
	c := modules.DomainContact{
		FirstName: client.FirstName,
		LastName:  client.LastName,
		Company:   client.CompanyName,
		Email:     client.Email,
		Address1:  client.Address1,
		Address2:  client.Address2,
		City:      client.City,
		State:     client.State,
		PostCode:  client.PostCode,
		Country:   client.Country,
		Phone:     client.PhoneNumber,
	}
	return modules.ContactSet{Registrant: c, Admin: c, Tech: c, Billing: c}
}

// requestFor builds the module payload for a stored domain.
func (s *DomainService) requestFor(ctx context.Context, domain *models.Domain) (modules.RegistrarModule, modules.DomainRequest, error) {
	mod, cfg, err := s.registrarFor(ctx, domain.Registrar)
	if err != nil {
		return nil, modules.DomainRequest{}, err
	}
	var client models.Client
	if err := s.c.DB.WithContext(ctx).First(&client, domain.ClientID).Error; err != nil {
		return nil, modules.DomainRequest{}, httpx.NotFound("Alan adına ait müşteri bulunamadı")
	}

	req := modules.DomainRequest{
		Config:           cfg,
		DomainID:         domain.ID,
		Domain:           domain.Name,
		SLD:              domain.SLD,
		TLD:              domain.TLD,
		Years:            domain.RegistrationPeriod,
		Nameservers:      domain.Nameservers,
		Contacts:         s.contactsFor(&client),
		EPPCode:          s.c.Cipher.MustDecrypt(domain.EPPCodeEnc),
		IDProtection:     domain.IDProtection,
		DNSManagement:    domain.DNSManagement,
		EmailForwarding:  domain.EmailForwarding,
		AdditionalFields: flattenJSON(domain.CustomFields),
	}
	return mod, req, nil
}

// Register submits a new registration to the registrar.
func (s *DomainService) Register(ctx context.Context, domainID uint) error {
	domain, err := s.Get(ctx, domainID)
	if err != nil {
		return err
	}
	if domain.Status == models.DomainActive {
		return httpx.BadRequest("Bu alan adı zaten aktif")
	}

	mod, req, err := s.requestFor(ctx, domain)
	if err != nil {
		return err
	}
	if len(req.Nameservers) == 0 {
		req.Nameservers = s.defaultNameservers(ctx)
	}

	result, err := mod.Register(ctx, req)
	if err != nil {
		return httpx.BadRequest("Alan adı kaydedilemedi: " + err.Error())
	}

	now := time.Now()
	expiry := now.AddDate(maxYears(domain.RegistrationPeriod), 0, 0)
	if result.ExpiryDate != nil {
		expiry = *result.ExpiryDate
	}
	updates := map[string]any{
		"status": models.DomainActive, "reg_date": now,
		"expiry_date": expiry, "next_due_date": expiry,
	}
	if len(req.Nameservers) > 0 {
		updates["nameservers"] = models.StringList(req.Nameservers)
	}
	if err := s.c.DB.WithContext(ctx).Model(domain).Updates(updates).Error; err != nil {
		return httpx.FromDB(err)
	}

	s.c.Activity.Recordf(ctx, "domain.register", "domain", domain.ID,
		"Alan adı kaydedildi: %s", domain.Name)
	go s.c.Mail.SendTemplate(context.WithoutCancel(ctx), "domain_registered", domain.ClientID, map[string]any{
		"domain_name": domain.Name,
		"expiry_date": expiry.Format("02.01.2006"),
		"nameservers": strings.Join(req.Nameservers, ", "),
	})
	return nil
}

// Transfer submits an inbound transfer to the registrar.
func (s *DomainService) Transfer(ctx context.Context, domainID uint) error {
	domain, err := s.Get(ctx, domainID)
	if err != nil {
		return err
	}
	mod, req, err := s.requestFor(ctx, domain)
	if err != nil {
		return err
	}
	if req.EPPCode == "" {
		return httpx.BadRequest("Transfer için EPP/Auth kodu gerekli")
	}

	result, err := mod.Transfer(ctx, req)
	if err != nil {
		return httpx.BadRequest("Transfer başlatılamadı: " + err.Error())
	}

	if err := s.c.DB.WithContext(ctx).Model(domain).Updates(map[string]any{
		"status": models.DomainPendingXfer, "notes": result.Message,
	}).Error; err != nil {
		return httpx.FromDB(err)
	}
	s.c.Activity.Recordf(ctx, "domain.transfer", "domain", domain.ID,
		"Transfer başlatıldı: %s", domain.Name)
	return nil
}

// Renew extends a domain at the registrar and moves its local dates forward.
func (s *DomainService) Renew(ctx context.Context, domainID uint, years int) error {
	domain, err := s.Get(ctx, domainID)
	if err != nil {
		return err
	}
	mod, req, err := s.requestFor(ctx, domain)
	if err != nil {
		return err
	}
	req.Years = maxYears(years)

	result, err := mod.Renew(ctx, req)
	if err != nil {
		return httpx.BadRequest("Alan adı yenilenemedi: " + err.Error())
	}

	base := s.c.Today()
	if domain.ExpiryDate != nil && domain.ExpiryDate.After(base) {
		base = *domain.ExpiryDate
	}
	expiry := base.AddDate(req.Years, 0, 0)
	if result.ExpiryDate != nil {
		expiry = *result.ExpiryDate
	}

	if err := s.c.DB.WithContext(ctx).Model(domain).Updates(map[string]any{
		"status": models.DomainActive, "expiry_date": expiry, "next_due_date": expiry,
	}).Error; err != nil {
		return httpx.FromDB(err)
	}
	s.c.Activity.Recordf(ctx, "domain.renew", "domain", domain.ID,
		"Alan adı yenilendi: %s (%s)", domain.Name, expiry.Format("02.01.2006"))
	go s.c.Mail.SendTemplate(context.WithoutCancel(ctx), "domain_renewed", domain.ClientID, map[string]any{
		"domain_name": domain.Name, "expiry_date": expiry.Format("02.01.2006"),
	})
	return nil
}

// Nameservers reads the delegated nameservers from the registrar.
func (s *DomainService) Nameservers(ctx context.Context, domainID uint) ([]string, error) {
	domain, err := s.Get(ctx, domainID)
	if err != nil {
		return nil, err
	}
	mod, req, err := s.requestFor(ctx, domain)
	if err != nil {
		return nil, err
	}
	ns, err := mod.GetNameservers(ctx, req)
	if err != nil {
		// Fall back to the stored copy so the UI still renders something useful.
		if len(domain.Nameservers) > 0 {
			return domain.Nameservers, nil
		}
		return nil, httpx.BadRequest("İsim sunucuları alınamadı: " + err.Error())
	}
	s.c.DB.WithContext(ctx).Model(domain).Update("nameservers", models.StringList(ns))
	return ns, nil
}

// SaveNameservers delegates a domain to a new nameserver set.
func (s *DomainService) SaveNameservers(ctx context.Context, domainID uint, nameservers []string) error {
	domain, err := s.Get(ctx, domainID)
	if err != nil {
		return err
	}
	clean := make([]string, 0, len(nameservers))
	for _, ns := range nameservers {
		if ns = strings.TrimSpace(strings.ToLower(ns)); ns != "" {
			clean = append(clean, ns)
		}
	}
	if len(clean) < 2 {
		return httpx.BadRequest("En az iki isim sunucusu girmelisiniz")
	}

	mod, req, err := s.requestFor(ctx, domain)
	if err != nil {
		return err
	}
	req.Nameservers = clean
	if err := mod.SaveNameservers(ctx, req); err != nil {
		return httpx.BadRequest("İsim sunucuları kaydedilemedi: " + err.Error())
	}
	if err := s.c.DB.WithContext(ctx).Model(domain).
		Update("nameservers", models.StringList(clean)).Error; err != nil {
		return httpx.FromDB(err)
	}
	s.c.Activity.Recordf(ctx, "domain.nameservers", "domain", domain.ID,
		"İsim sunucuları güncellendi: %s", strings.Join(clean, ", "))
	return nil
}

// EPPCode retrieves the transfer authorisation code.
func (s *DomainService) EPPCode(ctx context.Context, domainID uint) (string, error) {
	domain, err := s.Get(ctx, domainID)
	if err != nil {
		return "", err
	}
	mod, req, err := s.requestFor(ctx, domain)
	if err != nil {
		return "", err
	}
	code, err := mod.GetEPPCode(ctx, req)
	if err != nil {
		return "", httpx.BadRequest("EPP kodu alınamadı: " + err.Error())
	}
	if enc, encErr := s.c.Cipher.Encrypt(code); encErr == nil {
		s.c.DB.WithContext(ctx).Model(domain).Update("epp_code_enc", enc)
	}
	s.c.Activity.Recordf(ctx, "domain.epp", "domain", domain.ID, "EPP kodu görüntülendi")
	return code, nil
}

// SetLock toggles the registrar transfer lock.
func (s *DomainService) SetLock(ctx context.Context, domainID uint, locked bool) error {
	domain, err := s.Get(ctx, domainID)
	if err != nil {
		return err
	}
	mod, req, err := s.requestFor(ctx, domain)
	if err != nil {
		return err
	}
	if err := mod.SetLock(ctx, req, locked); err != nil {
		return httpx.BadRequest("Kilit durumu değiştirilemedi: " + err.Error())
	}
	if err := s.c.DB.WithContext(ctx).Model(domain).Update("registrar_lock", locked).Error; err != nil {
		return httpx.FromDB(err)
	}
	s.c.Activity.Recordf(ctx, "domain.lock", "domain", domain.ID, "Kayıt kilidi: %v", locked)
	return nil
}

// Contacts reads the WHOIS contacts from the registrar.
func (s *DomainService) Contacts(ctx context.Context, domainID uint) (*modules.ContactSet, error) {
	domain, err := s.Get(ctx, domainID)
	if err != nil {
		return nil, err
	}
	mod, req, err := s.requestFor(ctx, domain)
	if err != nil {
		return nil, err
	}
	set, err := mod.GetContacts(ctx, req)
	if err != nil {
		return nil, httpx.BadRequest("İletişim bilgileri alınamadı: " + err.Error())
	}
	return &set, nil
}

// SaveContacts writes the WHOIS contacts at the registrar.
func (s *DomainService) SaveContacts(ctx context.Context, domainID uint, set modules.ContactSet) error {
	domain, err := s.Get(ctx, domainID)
	if err != nil {
		return err
	}
	mod, req, err := s.requestFor(ctx, domain)
	if err != nil {
		return err
	}
	req.Contacts = set
	if err := mod.SaveContacts(ctx, req); err != nil {
		return httpx.BadRequest("İletişim bilgileri kaydedilemedi: " + err.Error())
	}
	s.c.Activity.Recordf(ctx, "domain.contacts", "domain", domain.ID, "WHOIS bilgileri güncellendi")
	return nil
}

// DNSRecords reads the DNS zone from the registrar.
func (s *DomainService) DNSRecords(ctx context.Context, domainID uint) ([]modules.DNSEntry, error) {
	domain, err := s.Get(ctx, domainID)
	if err != nil {
		return nil, err
	}
	mod, req, err := s.requestFor(ctx, domain)
	if err != nil {
		return nil, err
	}
	manager, ok := mod.(modules.DNSManager)
	if !ok {
		return nil, httpx.BadRequest("Bu kayıt firması DNS yönetimini desteklemiyor")
	}
	records, err := manager.GetDNS(ctx, req)
	if err != nil {
		return nil, httpx.BadRequest("DNS kayıtları alınamadı: " + err.Error())
	}
	return records, nil
}

// SaveDNSRecords writes the DNS zone at the registrar.
func (s *DomainService) SaveDNSRecords(ctx context.Context, domainID uint, records []modules.DNSEntry) error {
	domain, err := s.Get(ctx, domainID)
	if err != nil {
		return err
	}
	mod, req, err := s.requestFor(ctx, domain)
	if err != nil {
		return err
	}
	manager, ok := mod.(modules.DNSManager)
	if !ok {
		return httpx.BadRequest("Bu kayıt firması DNS yönetimini desteklemiyor")
	}
	if err := manager.SaveDNS(ctx, req, records); err != nil {
		return httpx.BadRequest("DNS kayıtları kaydedilemedi: " + err.Error())
	}
	s.c.Activity.Recordf(ctx, "domain.dns", "domain", domain.ID, "DNS kayıtları güncellendi")
	return nil
}

// EmailForwards reads the mailbox forwards configured at the registrar.
func (s *DomainService) EmailForwards(ctx context.Context, domainID uint) ([]modules.MailForward, error) {
	domain, err := s.Get(ctx, domainID)
	if err != nil {
		return nil, err
	}
	mod, req, err := s.requestFor(ctx, domain)
	if err != nil {
		return nil, err
	}
	forwarder, ok := mod.(modules.MailForwarder)
	if !ok {
		return nil, httpx.BadRequest("Bu kayıt firması e-posta yönlendirmeyi desteklemiyor")
	}
	forwards, err := forwarder.GetEmailForwarding(ctx, req)
	if err != nil {
		return nil, httpx.BadRequest("Yönlendirmeler alınamadı: " + err.Error())
	}
	if forwards == nil {
		forwards = []modules.MailForward{}
	}
	return forwards, nil
}

// SaveEmailForwards replaces the forwards at the registrar.
func (s *DomainService) SaveEmailForwards(ctx context.Context, domainID uint, forwards []modules.MailForward) error {
	domain, err := s.Get(ctx, domainID)
	if err != nil {
		return err
	}
	mod, req, err := s.requestFor(ctx, domain)
	if err != nil {
		return err
	}
	forwarder, ok := mod.(modules.MailForwarder)
	if !ok {
		return httpx.BadRequest("Bu kayıt firması e-posta yönlendirmeyi desteklemiyor")
	}
	clean := make([]modules.MailForward, 0, len(forwards))
	for _, forward := range forwards {
		prefix := strings.ToLower(strings.TrimSpace(forward.Prefix))
		target := strings.TrimSpace(forward.ForwardTo)
		if prefix == "" || !strings.Contains(target, "@") {
			return httpx.BadRequest("Her yönlendirme için bir ön ek ve hedef e-posta adresi gerekir")
		}
		clean = append(clean, modules.MailForward{Prefix: prefix, ForwardTo: target})
	}
	if err := forwarder.SaveEmailForwarding(ctx, req, clean); err != nil {
		return httpx.BadRequest("Yönlendirmeler kaydedilemedi: " + err.Error())
	}
	s.c.Activity.Recordf(ctx, "domain.email_forwarding", "domain", domain.ID,
		"E-posta yönlendirmeleri güncellendi (%d kayıt)", len(clean))
	return nil
}

// ChildNameserverAction registers, updates or deletes a glue record — a
// nameserver under the domain itself (ns1.musteri.com) that the customer runs.
func (s *DomainService) ChildNameserverAction(
	ctx context.Context, domainID uint, action, host, ip, newIP string,
) error {
	domain, err := s.Get(ctx, domainID)
	if err != nil {
		return err
	}
	mod, req, err := s.requestFor(ctx, domain)
	if err != nil {
		return err
	}
	manager, ok := mod.(modules.ChildNameserverManager)
	if !ok {
		return httpx.BadRequest("Bu kayıt firması alt nameserver kayıtlarını desteklemiyor")
	}

	// The host is given as the label only or as the full name; the registrar
	// wants the full name, under this domain.
	host = strings.ToLower(strings.TrimSpace(host))
	host = strings.TrimSuffix(host, ".")
	if host == "" {
		return httpx.BadRequest("Nameserver adı gerekli")
	}
	if !strings.HasSuffix(host, "."+domain.Name) {
		host = host + "." + domain.Name
	}
	if action != "delete" && net.ParseIP(strings.TrimSpace(ip)) == nil {
		return httpx.BadRequest("Geçerli bir IP adresi gerekli")
	}

	switch action {
	case "register":
		err = manager.RegisterNameserver(ctx, req, host, strings.TrimSpace(ip))
	case "modify":
		if net.ParseIP(strings.TrimSpace(newIP)) == nil {
			return httpx.BadRequest("Yeni IP adresi geçerli değil")
		}
		err = manager.ModifyNameserver(ctx, req, host, strings.TrimSpace(ip), strings.TrimSpace(newIP))
	case "delete":
		err = manager.DeleteNameserver(ctx, req, host)
	default:
		return httpx.BadRequest("Bilinmeyen işlem: " + action)
	}
	if err != nil {
		return httpx.BadRequest("Nameserver işlemi başarısız: " + err.Error())
	}
	s.c.Activity.Recordf(ctx, "domain.child_ns", "domain", domain.ID,
		"Alt nameserver %s: %s", action, host)
	return nil
}

// SetIDProtect toggles WHOIS privacy.
func (s *DomainService) SetIDProtect(ctx context.Context, domainID uint, enabled bool) error {
	domain, err := s.Get(ctx, domainID)
	if err != nil {
		return err
	}
	mod, req, err := s.requestFor(ctx, domain)
	if err != nil {
		return err
	}
	protector, ok := mod.(modules.IDProtector)
	if !ok {
		return httpx.BadRequest("Bu kayıt firması gizlilik korumasını desteklemiyor")
	}
	if err := protector.SetIDProtect(ctx, req, enabled); err != nil {
		return httpx.BadRequest("Gizlilik koruması değiştirilemedi: " + err.Error())
	}
	if err := s.c.DB.WithContext(ctx).Model(domain).Update("id_protection", enabled).Error; err != nil {
		return httpx.FromDB(err)
	}
	return nil
}

// SyncOne refreshes one domain's expiry and status from the registrar.
func (s *DomainService) SyncOne(ctx context.Context, domainID uint) error {
	domain, err := s.Get(ctx, domainID)
	if err != nil {
		return err
	}
	mod, req, err := s.requestFor(ctx, domain)
	if err != nil {
		return err
	}

	now := time.Now()
	result, err := mod.Sync(ctx, req)
	if err != nil {
		s.c.DB.WithContext(ctx).Model(domain).Updates(map[string]any{
			"last_sync_at": now, "sync_error": err.Error(),
		})
		return httpx.BadRequest("Senkronizasyon başarısız: " + err.Error())
	}

	updates := map[string]any{"last_sync_at": now, "sync_error": ""}
	if result.ExpiryDate != nil {
		updates["expiry_date"] = *result.ExpiryDate
		if domain.SyncNextDue {
			updates["next_due_date"] = *result.ExpiryDate
		}
	}
	switch {
	case result.TransferredAway:
		updates["status"] = models.DomainTransferred
	case result.Expired:
		updates["status"] = models.DomainExpired
	case result.Active:
		updates["status"] = models.DomainActive
	}
	return s.c.DB.WithContext(ctx).Model(domain).Updates(updates).Error
}

// SyncAll refreshes every active domain, which the daily cron task runs.
func (s *DomainService) SyncAll(ctx context.Context, limit int) (int, error) {
	var domains []models.Domain
	err := s.c.DB.WithContext(ctx).
		Where("status IN ? AND registrar <> ''",
			[]models.DomainStatus{models.DomainActive, models.DomainExpired, models.DomainGrace}).
		Order("last_sync_at asc nulls first").
		Limit(limit).Find(&domains).Error
	if err != nil {
		// "nulls first" is not portable; retry with a plain ordering.
		if err2 := s.c.DB.WithContext(ctx).
			Where("status IN ? AND registrar <> ''",
				[]models.DomainStatus{models.DomainActive, models.DomainExpired, models.DomainGrace}).
			Order("last_sync_at asc").Limit(limit).Find(&domains).Error; err2 != nil {
			return 0, httpx.Internal(err2)
		}
	}

	synced := 0
	for _, d := range domains {
		if err := s.SyncOne(ctx, d.ID); err != nil {
			s.c.Log.Warn("alan adı senkronize edilemedi", "domain", d.Name, "error", err.Error())
			continue
		}
		synced++
	}
	return synced, nil
}

// TransferSync polls pending inbound transfers and completes them.
func (s *DomainService) TransferSync(ctx context.Context) (int, error) {
	var domains []models.Domain
	if err := s.c.DB.WithContext(ctx).
		Where("status = ?", models.DomainPendingXfer).Limit(100).Find(&domains).Error; err != nil {
		return 0, httpx.FromDB(err)
	}

	completed := 0
	for _, d := range domains {
		domain := d
		mod, req, err := s.requestFor(ctx, &domain)
		if err != nil {
			continue
		}
		status, err := mod.TransferSync(ctx, req)
		if err != nil {
			continue
		}
		switch {
		case status.Completed:
			now := time.Now()
			expiry := now.AddDate(maxYears(domain.RegistrationPeriod), 0, 0)
			if status.ExpiryDate != nil {
				expiry = *status.ExpiryDate
			}
			s.c.DB.WithContext(ctx).Model(&domain).Updates(map[string]any{
				"status": models.DomainActive, "reg_date": now,
				"expiry_date": expiry, "next_due_date": expiry, "notes": "",
			})
			go s.c.Mail.SendTemplate(context.WithoutCancel(ctx), "domain_transfer_completed",
				domain.ClientID, map[string]any{"domain_name": domain.Name})
			completed++
		case status.Failed:
			s.c.DB.WithContext(ctx).Model(&domain).Updates(map[string]any{
				"status": models.DomainCancelled, "notes": status.Reason,
			})
			go s.c.Mail.SendTemplate(context.WithoutCancel(ctx), "domain_transfer_failed",
				domain.ClientID, map[string]any{"domain_name": domain.Name, "reason": status.Reason})
		}
	}
	return completed, nil
}

// ImportPricing pulls a registrar's cost price list into the TLD price book.
func (s *DomainService) ImportPricing(ctx context.Context, registrarName string, markupPercent decimal.Decimal) (int, error) {
	mod, cfg, err := s.registrarFor(ctx, registrarName)
	if err != nil {
		return 0, err
	}
	importer, ok := mod.(modules.PricingImporter)
	if !ok {
		return 0, httpx.BadRequest("Bu kayıt firması fiyat listesi aktarımını desteklemiyor")
	}

	prices, err := importer.ImportTLDPricing(ctx, cfg)
	if err != nil {
		return 0, httpx.BadRequest("Fiyat listesi alınamadı: " + err.Error())
	}
	currency := s.c.Pricing.Default(ctx)
	multiplier := decimal.NewFromInt(1).Add(markupPercent.Div(decimal.NewFromInt(100)))

	imported := 0
	for _, p := range prices {
		ext := strings.ToLower(p.Extension)
		if !strings.HasPrefix(ext, ".") {
			ext = "." + ext
		}

		var tld models.TLD
		err := s.c.DB.WithContext(ctx).Where("extension = ?", ext).First(&tld).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			tld = models.TLD{Extension: ext, Registrar: registrarName,
				AllowRegister: true, AllowTransfer: true, AllowRenew: true}
			if err := s.c.DB.WithContext(ctx).Create(&tld).Error; err != nil {
				continue
			}
		} else if err != nil {
			continue
		}

		cost := decimal.NewFromFloat(p.Register)
		row := models.TLDPrice{
			TLDID: tld.ID, CurrencyID: currency.ID, Years: 1,
			Cost:       cost,
			Register:   cost.Mul(multiplier).Round(2),
			Renew:      decimal.NewFromFloat(p.Renew).Mul(multiplier).Round(2),
			Transfer:   decimal.NewFromFloat(p.Transfer).Mul(multiplier).Round(2),
			Redemption: decimal.NewFromFloat(p.Redemption).Mul(multiplier).Round(2),
		}

		var existing models.TLDPrice
		err = s.c.DB.WithContext(ctx).
			Where("tld_id = ? AND currency_id = ? AND years = ?", tld.ID, currency.ID, 1).
			First(&existing).Error
		if err == nil {
			row.ID = existing.ID
			s.c.DB.WithContext(ctx).Save(&row)
		} else {
			s.c.DB.WithContext(ctx).Create(&row)
		}
		imported++
	}

	s.c.Activity.Recordf(ctx, "domain.import_pricing", "registrar", 0,
		"%s fiyat listesi aktarıldı: %d uzantı", registrarName, imported)
	return imported, nil
}

// Get loads a domain.
func (s *DomainService) Get(ctx context.Context, id uint) (*models.Domain, error) {
	var d models.Domain
	err := s.c.DB.WithContext(ctx).Preload("Client").First(&d, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, httpx.NotFound("Alan adı bulunamadı")
	}
	if err != nil {
		return nil, httpx.FromDB(err)
	}
	return &d, nil
}

// List returns a filtered page of domains.
func (s *DomainService) List(ctx context.Context, page httpx.Page, clientID uint) ([]models.Domain, int64, error) {
	q := s.c.DB.WithContext(ctx).Model(&models.Domain{})
	if clientID > 0 {
		q = q.Where("client_id = ?", clientID)
	}
	if page.Search != "" {
		q = q.Where("domain LIKE ?", httpx.LikeTerm(page.Search))
	}
	if status := page.Filter("status"); status != "" {
		q = q.Where("status = ?", status)
	}
	if registrar := page.Filter("registrar"); registrar != "" {
		q = q.Where("registrar = ?", registrar)
	}
	if expiring := page.Filter("expiring_days"); expiring != "" {
		if days := parseIntDefault(expiring, 30); days > 0 {
			q = q.Where("expiry_date <= ?", s.c.Today().AddDate(0, 0, days))
		}
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, httpx.FromDB(err)
	}
	var out []models.Domain
	err := q.Preload("Client").
		Order(page.OrderBy("id", "domain", "expiry_date", "next_due_date", "status")).
		Limit(page.Limit()).Offset(page.Offset()).Find(&out).Error
	if err != nil {
		return nil, 0, httpx.FromDB(err)
	}
	return out, total, nil
}

func (s *DomainService) defaultNameservers(ctx context.Context) []string {
	ns := []string{}
	for i := 1; i <= 4; i++ {
		if v := s.c.Settings.Get(ctx, fmt.Sprintf("domains.ns%d", i)); v != "" {
			ns = append(ns, v)
		}
	}
	return ns
}

func maxYears(y int) int {
	if y < 1 {
		return 1
	}
	if y > 10 {
		return 10
	}
	return y
}

func parseIntDefault(s string, def int) int {
	var n int
	if _, err := fmt.Sscanf(strings.TrimSpace(s), "%d", &n); err != nil {
		return def
	}
	return n
}
