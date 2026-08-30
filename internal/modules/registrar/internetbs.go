package registrar

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/smartcp/smartcp/internal/modules"
)

func init() { modules.RegisterRegistrar(&InternetBS{}) }

// InternetBS drives the Internet.bs reseller API.
type InternetBS struct{ Base }

// Meta describes the module to the admin UI.
func (i *InternetBS) Meta() modules.Meta {
	return modules.Meta{
		Name:            "internetbs",
		DisplayName:     "Internet.bs",
		Kind:            modules.KindRegistrar,
		Version:         "1.0.0",
		Author:          "Smart CP",
		Description:     "Internet.bs üzerinden alan adı kaydı, transferi ve yönetimi.",
		WHMCSEquivalent: []string{"internetbs"},
		Capabilities: []string{
			modules.CapAvailability, modules.CapRegister, modules.CapTransfer, modules.CapRenew,
			modules.CapNameservers, modules.CapContacts, modules.CapEPP, modules.CapLock,
			modules.CapIDProtect, modules.CapSync,
		},
		Fields: []modules.Field{
			{Name: "api_key", Label: "API Anahtarı", Type: modules.FieldText, Required: true},
			{Name: "password", Label: "API Şifresi", Type: modules.FieldPassword, Required: true, Sensitive: true},
			{Name: "sandbox", Label: "Test Ortamı", Type: modules.FieldCheckbox},
		},
	}
}

func (i *InternetBS) base(cfg modules.RegistrarConfig) string {
	if cfg.Params.Bool("sandbox") || cfg.TestMode {
		return "https://testapi.internet.bs"
	}
	return "https://api.internet.bs"
}

func (i *InternetBS) call(ctx context.Context, cfg modules.RegistrarConfig, path string, params url.Values, out any) error {
	if err := cfg.Params.Require("api_key", "password"); err != nil {
		return err
	}
	if params == nil {
		params = url.Values{}
	}
	params.Set("ApiKey", cfg.Params.Str("api_key"))
	params.Set("Password", cfg.Params.Str("password"))
	params.Set("ResponseFormat", "JSON")

	cl := modules.NewClient("internetbs", 60*time.Second)
	cl.Action = path
	cl.Redact = []string{cfg.Params.Str("password"), cfg.Params.Str("api_key")}

	resp, err := cl.Do(ctx, modules.Request{
		Method: "POST", URL: i.base(cfg) + path, Form: params, Action: path,
	})
	if err != nil {
		return err
	}

	var probe struct {
		Status  string `json:"status"`
		Message string `json:"message"`
		Code    any    `json:"code"`
	}
	_ = resp.JSON(&probe)
	if strings.EqualFold(probe.Status, "FAILURE") {
		return &modules.RemoteError{Module: "internetbs", Action: path,
			Message: firstNonBlank(probe.Message, "işlem başarısız")}
	}
	if !resp.OK() {
		return &modules.RemoteError{Module: "internetbs", Action: path,
			Status: resp.Status, Message: strings.TrimSpace(resp.Text())}
	}
	if out == nil {
		return nil
	}
	return resp.JSON(out)
}

// ibsContact renders a contact into Internet.bs's prefixed parameter names.
func ibsContact(prefix string, c modules.DomainContact, params url.Values) {
	set := func(field, value string) {
		if value != "" {
			params.Set(prefix+"_"+field, value)
		}
	}
	set("firstname", c.FirstName)
	set("lastname", c.LastName)
	set("organization", c.Company)
	set("email", c.Email)
	set("phonenumber", SplitPhone(c.Phone, c.Country))
	set("street", c.Address1)
	set("street2", c.Address2)
	set("city", c.City)
	set("countrycode", c.Country)
	set("postalcode", c.PostCode)
	if c.State != "" {
		set("state", c.State)
	}
}

// TestConnection verifies the API credentials.
func (i *InternetBS) TestConnection(ctx context.Context, cfg modules.RegistrarConfig) error {
	return i.call(ctx, cfg, "/Account/Balance/Get", nil, nil)
}

// CheckAvailability performs an availability lookup for each extension.
func (i *InternetBS) CheckAvailability(ctx context.Context, cfg modules.RegistrarConfig, sld string, tlds []string) ([]modules.Availability, error) {
	results := make([]modules.Availability, 0, len(tlds))
	for _, tld := range trimDots(tlds) {
		domain := sld + "." + tld
		var out struct {
			Status string `json:"status"`
			Domain string `json:"domain"`
		}
		if err := i.call(ctx, cfg, "/Domain/Check", url.Values{"Domain": {domain}}, &out); err != nil {
			results = append(results, modules.Availability{
				Domain: domain, SLD: sld, TLD: "." + tld, Reason: err.Error(),
			})
			continue
		}
		results = append(results, modules.Availability{
			Domain: domain, SLD: sld, TLD: "." + tld,
			Available: strings.EqualFold(out.Status, "AVAILABLE"),
		})
	}
	return results, nil
}

// Register registers a new domain.
func (i *InternetBS) Register(ctx context.Context, req modules.DomainRequest) (modules.DomainResult, error) {
	params := url.Values{
		"Domain": {FullDomain(req)},
		"Period": {strconv.Itoa(maxInt(req.Years, 1)) + "Y"},
	}
	for _, role := range []struct {
		prefix  string
		contact modules.DomainContact
	}{
		{"Registrant", req.Contacts.Registrant},
		{"Admin", req.Contacts.Admin},
		{"Technical", req.Contacts.Tech},
		{"Billing", req.Contacts.Billing},
	} {
		ibsContact(role.prefix, role.contact, params)
	}
	if ns := CompactNameservers(req.Nameservers); len(ns) > 0 {
		params.Set("Ns_list", strings.Join(ns, ","))
	}
	if req.IDProtection {
		params.Set("PrivateWhois", "FULL")
	}
	for k, v := range req.AdditionalFields {
		params.Set(k, v)
	}

	var out struct {
		Status string `json:"status"`
		Domain string `json:"domain"`
	}
	if err := i.call(ctx, req.Config, "/Domain/Create", params, &out); err != nil {
		return modules.DomainResult{}, err
	}
	return modules.DomainResult{Success: true, Message: "Alan adı kaydedildi: " + out.Domain}, nil
}

// Transfer submits an inbound transfer request.
func (i *InternetBS) Transfer(ctx context.Context, req modules.DomainRequest) (modules.DomainResult, error) {
	params := url.Values{
		"Domain":           {FullDomain(req)},
		"transferAuthInfo": {req.EPPCode},
	}
	ibsContact("Registrant", req.Contacts.Registrant, params)
	ibsContact("Admin", req.Contacts.Admin, params)
	ibsContact("Technical", req.Contacts.Tech, params)
	ibsContact("Billing", req.Contacts.Billing, params)

	if err := i.call(ctx, req.Config, "/Domain/Transfer/Initiate", params, nil); err != nil {
		return modules.DomainResult{}, err
	}
	return modules.DomainResult{Success: true, Pending: true, Message: "Transfer başlatıldı"}, nil
}

// Renew extends a domain's registration.
func (i *InternetBS) Renew(ctx context.Context, req modules.DomainRequest) (modules.DomainResult, error) {
	if err := i.call(ctx, req.Config, "/Domain/Renew", url.Values{
		"Domain": {FullDomain(req)},
		"Period": {strconv.Itoa(maxInt(req.Years, 1)) + "Y"},
	}, nil); err != nil {
		return modules.DomainResult{}, err
	}
	return modules.DomainResult{Success: true, Message: "Alan adı yenilendi"}, nil
}

// ibsInfo is the subset of /Domain/Info Smart CP consumes.
type ibsInfo struct {
	Status         string   `json:"status"`
	DomainStatus   string   `json:"domainstatus"`
	Expirationdate string   `json:"expirationdate"`
	Nameserver     []string `json:"nameserver"`
	RegistrarLock  string   `json:"registrarlock"`
	PrivateWhois   string   `json:"privatewhois"`
	Registrant     ibsC     `json:"registrant_contact"`
	Admin          ibsC     `json:"admin_contact"`
	Technical      ibsC     `json:"technical_contact"`
	Billing        ibsC     `json:"billing_contact"`
}

type ibsC struct {
	FirstName    string `json:"firstname"`
	LastName     string `json:"lastname"`
	Organization string `json:"organization"`
	Email        string `json:"email"`
	PhoneNumber  string `json:"phonenumber"`
	Street       string `json:"street"`
	Street2      string `json:"street2"`
	City         string `json:"city"`
	State        string `json:"state"`
	PostalCode   string `json:"postalcode"`
	CountryCode  string `json:"countrycode"`
}

func (c ibsC) toContact() modules.DomainContact {
	return modules.DomainContact{
		FirstName: c.FirstName, LastName: c.LastName, Company: c.Organization,
		Email: c.Email, Phone: c.PhoneNumber, Address1: c.Street, Address2: c.Street2,
		City: c.City, State: c.State, PostCode: c.PostalCode, Country: c.CountryCode,
	}
}

func (i *InternetBS) info(ctx context.Context, req modules.DomainRequest) (ibsInfo, error) {
	var out ibsInfo
	err := i.call(ctx, req.Config, "/Domain/Info", url.Values{"Domain": {FullDomain(req)}}, &out)
	return out, err
}

// GetNameservers reads the delegated nameservers.
func (i *InternetBS) GetNameservers(ctx context.Context, req modules.DomainRequest) ([]string, error) {
	info, err := i.info(ctx, req)
	if err != nil {
		return nil, err
	}
	return CompactNameservers(info.Nameserver), nil
}

// SaveNameservers delegates the domain to a new set of nameservers.
func (i *InternetBS) SaveNameservers(ctx context.Context, req modules.DomainRequest) error {
	return i.call(ctx, req.Config, "/Domain/Update", url.Values{
		"Domain":  {FullDomain(req)},
		"Ns_list": {strings.Join(CompactNameservers(req.Nameservers), ",")},
	}, nil)
}

// GetContacts reads the four registrar contact roles.
func (i *InternetBS) GetContacts(ctx context.Context, req modules.DomainRequest) (modules.ContactSet, error) {
	info, err := i.info(ctx, req)
	if err != nil {
		return modules.ContactSet{}, err
	}
	return modules.ContactSet{
		Registrant: info.Registrant.toContact(),
		Admin:      info.Admin.toContact(),
		Tech:       info.Technical.toContact(),
		Billing:    info.Billing.toContact(),
	}, nil
}

// SaveContacts writes the four registrar contact roles.
func (i *InternetBS) SaveContacts(ctx context.Context, req modules.DomainRequest) error {
	params := url.Values{"Domain": {FullDomain(req)}}
	ibsContact("Registrant", req.Contacts.Registrant, params)
	ibsContact("Admin", req.Contacts.Admin, params)
	ibsContact("Technical", req.Contacts.Tech, params)
	ibsContact("Billing", req.Contacts.Billing, params)
	return i.call(ctx, req.Config, "/Domain/Update", params, nil)
}

// GetEPPCode retrieves the domain's authorisation code.
func (i *InternetBS) GetEPPCode(ctx context.Context, req modules.DomainRequest) (string, error) {
	var out struct {
		TransferAuthInfo string `json:"transferauthinfo"`
	}
	if err := i.call(ctx, req.Config, "/Domain/Info",
		url.Values{"Domain": {FullDomain(req)}}, &out); err != nil {
		return "", err
	}
	if out.TransferAuthInfo == "" {
		return "", modules.Remote("internetbs", "Domain/Info", "EPP kodu alınamadı")
	}
	return out.TransferAuthInfo, nil
}

// GetLock reports the registrar lock state.
func (i *InternetBS) GetLock(ctx context.Context, req modules.DomainRequest) (bool, error) {
	var out struct {
		RegistrarLockStatus string `json:"registrarlockstatus"`
	}
	if err := i.call(ctx, req.Config, "/Domain/RegistrarLock/Status",
		url.Values{"Domain": {FullDomain(req)}}, &out); err != nil {
		return false, err
	}
	return strings.EqualFold(out.RegistrarLockStatus, "LOCKED"), nil
}

// SetLock toggles the registrar lock.
func (i *InternetBS) SetLock(ctx context.Context, req modules.DomainRequest, locked bool) error {
	path := "/Domain/RegistrarLock/Disable"
	if locked {
		path = "/Domain/RegistrarLock/Enable"
	}
	return i.call(ctx, req.Config, path, url.Values{"Domain": {FullDomain(req)}}, nil)
}

// Sync reads the registrar's authoritative expiry date and status.
func (i *InternetBS) Sync(ctx context.Context, req modules.DomainRequest) (modules.SyncResult, error) {
	info, err := i.info(ctx, req)
	if err != nil {
		return modules.SyncResult{Error: err.Error()}, err
	}
	res := modules.SyncResult{Active: !strings.Contains(strings.ToUpper(info.DomainStatus), "EXPIRED")}
	if t, parseErr := time.Parse("2006/01/02", info.Expirationdate); parseErr == nil {
		res.ExpiryDate = &t
		res.Expired = t.Before(time.Now())
	}
	return res, nil
}

// TransferSync polls the progress of an inbound transfer.
func (i *InternetBS) TransferSync(ctx context.Context, req modules.DomainRequest) (modules.TransferStatus, error) {
	var out struct {
		TransferStatus string `json:"transferstatus"`
	}
	if err := i.call(ctx, req.Config, "/Domain/Transfer/History",
		url.Values{"Domain": {FullDomain(req)}}, &out); err != nil {
		return modules.TransferStatus{}, err
	}
	s := strings.ToUpper(out.TransferStatus)
	return modules.TransferStatus{
		Completed: strings.Contains(s, "COMPLET") || strings.Contains(s, "SUCCESS"),
		Failed:    strings.Contains(s, "CANCEL") || strings.Contains(s, "REJECT") || strings.Contains(s, "FAIL"),
		Reason:    out.TransferStatus,
	}, nil
}

// SetIDProtect toggles WHOIS privacy protection.
func (i *InternetBS) SetIDProtect(ctx context.Context, req modules.DomainRequest, enabled bool) error {
	value := "DISABLE"
	if enabled {
		value = "FULL"
	}
	return i.call(ctx, req.Config, "/Domain/Update", url.Values{
		"Domain": {FullDomain(req)}, "PrivateWhois": {value},
	}, nil)
}
