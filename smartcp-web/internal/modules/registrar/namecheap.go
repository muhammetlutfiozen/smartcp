package registrar

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/smartcp/smartcp/internal/modules"
)

func init() { modules.RegisterRegistrar(&Namecheap{}) }

// Namecheap drives the Namecheap reseller API. It replaces the WHMCS
// "namecheap" registrar module.
type Namecheap struct{ Base }

// Meta describes the module to the admin UI.
func (n *Namecheap) Meta() modules.Meta {
	return modules.Meta{
		Name:            "namecheap",
		DisplayName:     "Namecheap",
		Kind:            modules.KindRegistrar,
		Version:         "1.0.0",
		Author:          "Smart CP",
		Description:     "Namecheap üzerinden alan adı kaydı, transferi, yenileme ve DNS yönetimi.",
		WHMCSEquivalent: []string{"namecheap"},
		Capabilities: []string{
			modules.CapAvailability, modules.CapRegister, modules.CapTransfer, modules.CapRenew,
			modules.CapNameservers, modules.CapContacts, modules.CapEPP, modules.CapLock,
			modules.CapDNS, modules.CapIDProtect, modules.CapSync, modules.CapEmailForward,
			modules.CapChildNS,
		},
		Fields: []modules.Field{
			{Name: "api_user", Label: "API Kullanıcı Adı", Type: modules.FieldText, Required: true},
			{Name: "api_key", Label: "API Anahtarı", Type: modules.FieldPassword, Required: true, Sensitive: true},
			{Name: "username", Label: "Namecheap Kullanıcı Adı", Type: modules.FieldText, Required: true},
			{Name: "client_ip", Label: "Beyaz Listedeki IP", Type: modules.FieldText, Required: true,
				Description: "Namecheap panelinde API erişimi için yetkilendirilmiş sunucu IP adresi."},
			{Name: "sandbox", Label: "Sandbox Modu", Type: modules.FieldCheckbox},
		},
	}
}

func (n *Namecheap) endpoint(cfg modules.RegistrarConfig) string {
	if cfg.Params.Bool("sandbox") || cfg.TestMode {
		return "https://api.sandbox.namecheap.com/xml.response"
	}
	return "https://api.namecheap.com/xml.response"
}

// ncResponse is the envelope every Namecheap API reply shares.
type ncResponse struct {
	XMLName xml.Name `xml:"ApiResponse"`
	Status  string   `xml:"Status,attr"`
	Errors  []struct {
		Number string `xml:"Number,attr"`
		Text   string `xml:",chardata"`
	} `xml:"Errors>Error"`
	CommandResponse struct {
		Raw []byte `xml:",innerxml"`
	} `xml:"CommandResponse"`
}

func (n *Namecheap) call(ctx context.Context, cfg modules.RegistrarConfig, command string, params url.Values, out any) error {
	if err := cfg.Params.Require("api_user", "api_key", "username", "client_ip"); err != nil {
		return err
	}
	q := url.Values{}
	for k, vals := range params {
		for _, v := range vals {
			q.Add(k, v)
		}
	}
	q.Set("ApiUser", cfg.Params.Str("api_user"))
	q.Set("ApiKey", cfg.Params.Str("api_key"))
	q.Set("UserName", cfg.Params.Str("username"))
	q.Set("ClientIp", cfg.Params.Str("client_ip"))
	q.Set("Command", command)

	cl := modules.NewClient("namecheap", 60*time.Second)
	cl.Action = command
	cl.Redact = []string{cfg.Params.Str("api_key")}

	resp, err := cl.Do(ctx, modules.Request{
		Method: "POST",
		URL:    n.endpoint(cfg),
		Form:   q,
		Action: command,
	})
	if err != nil {
		return err
	}
	if !resp.OK() {
		return &modules.RemoteError{Module: "namecheap", Action: command,
			Status: resp.Status, Message: strings.TrimSpace(resp.Text())}
	}

	var env ncResponse
	if err := resp.XML(&env); err != nil {
		return err
	}
	if !strings.EqualFold(env.Status, "OK") {
		msg := "bilinmeyen hata"
		code := ""
		if len(env.Errors) > 0 {
			msg = strings.TrimSpace(env.Errors[0].Text)
			code = env.Errors[0].Number
		}
		return &modules.RemoteError{Module: "namecheap", Action: command, Code: code, Message: msg}
	}
	if out == nil {
		return nil
	}
	// The command payload is re-wrapped so encoding/xml can unmarshal it.
	wrapped := append(append([]byte("<CommandResponse>"), env.CommandResponse.Raw...), []byte("</CommandResponse>")...)
	if err := xml.Unmarshal(wrapped, out); err != nil {
		return fmt.Errorf("namecheap: yanıt çözümlenemedi: %w", err)
	}
	return nil
}

// TestConnection verifies the API credentials.
func (n *Namecheap) TestConnection(ctx context.Context, cfg modules.RegistrarConfig) error {
	var out struct {
		Domains []struct {
			Name string `xml:"Name,attr"`
		} `xml:"DomainGetListResult>Domain"`
	}
	return n.call(ctx, cfg, "namecheap.domains.getList", url.Values{"PageSize": {"10"}}, &out)
}

// CheckAvailability performs a bulk availability lookup.
func (n *Namecheap) CheckAvailability(ctx context.Context, cfg modules.RegistrarConfig, sld string, tlds []string) ([]modules.Availability, error) {
	names := make([]string, 0, len(tlds))
	for _, tld := range tlds {
		names = append(names, sld+"."+strings.TrimPrefix(tld, "."))
	}

	var out struct {
		Results []struct {
			Domain            string `xml:"Domain,attr"`
			Available         string `xml:"Available,attr"`
			IsPremiumName     string `xml:"IsPremiumName,attr"`
			PremiumRegPrice   string `xml:"PremiumRegistrationPrice,attr"`
			PremiumRenewPrice string `xml:"PremiumRenewalPrice,attr"`
			ErrorNo           string `xml:"ErrorNo,attr"`
		} `xml:"DomainCheckResult"`
	}
	if err := n.call(ctx, cfg, "namecheap.domains.check",
		url.Values{"DomainList": {strings.Join(names, ",")}}, &out); err != nil {
		return nil, err
	}

	results := make([]modules.Availability, 0, len(out.Results))
	for _, r := range out.Results {
		s, t := SplitDomain(r.Domain)
		results = append(results, modules.Availability{
			Domain:       r.Domain,
			SLD:          s,
			TLD:          t,
			Available:    strings.EqualFold(r.Available, "true"),
			Premium:      strings.EqualFold(r.IsPremiumName, "true"),
			PremiumReg:   r.PremiumRegPrice,
			PremiumRenew: r.PremiumRenewPrice,
		})
	}
	return results, nil
}

// contactFields renders one contact into the flat parameter names Namecheap uses.
func contactFields(prefix string, c modules.DomainContact, params url.Values) {
	params.Set(prefix+"FirstName", c.FirstName)
	params.Set(prefix+"LastName", c.LastName)
	params.Set(prefix+"Address1", c.Address1)
	if c.Address2 != "" {
		params.Set(prefix+"Address2", c.Address2)
	}
	params.Set(prefix+"City", c.City)
	params.Set(prefix+"StateProvince", c.State)
	params.Set(prefix+"PostalCode", c.PostCode)
	params.Set(prefix+"Country", c.Country)
	params.Set(prefix+"Phone", SplitPhone(c.Phone, c.Country))
	params.Set(prefix+"EmailAddress", c.Email)
	if c.Company != "" {
		params.Set(prefix+"OrganizationName", c.Company)
	}
}

func allContactFields(set modules.ContactSet, params url.Values) {
	contactFields("Registrant", set.Registrant, params)
	contactFields("Tech", set.Tech, params)
	contactFields("Admin", set.Admin, params)
	contactFields("AuxBilling", set.Billing, params)
}

// Register registers a new domain.
func (n *Namecheap) Register(ctx context.Context, req modules.DomainRequest) (modules.DomainResult, error) {
	params := url.Values{
		"DomainName": {FullDomain(req)},
		"Years":      {strconv.Itoa(maxInt(req.Years, 1))},
	}
	allContactFields(req.Contacts, params)
	if ns := CompactNameservers(req.Nameservers); len(ns) > 0 {
		params.Set("Nameservers", strings.Join(ns, ","))
	}
	if req.IDProtection {
		params.Set("AddFreeWhoisguard", "yes")
		params.Set("WGEnabled", "yes")
	}
	for k, v := range req.AdditionalFields {
		params.Set(k, v)
	}

	var out struct {
		Result struct {
			Domain     string `xml:"Domain,attr"`
			Registered string `xml:"Registered,attr"`
			OrderID    string `xml:"OrderID,attr"`
		} `xml:"DomainCreateResult"`
	}
	if err := n.call(ctx, req.Config, "namecheap.domains.create", params, &out); err != nil {
		return modules.DomainResult{}, err
	}
	return modules.DomainResult{
		Success: strings.EqualFold(out.Result.Registered, "true"),
		OrderID: out.Result.OrderID,
		Message: "Alan adı kaydedildi: " + out.Result.Domain,
	}, nil
}

// Transfer submits an inbound transfer request.
func (n *Namecheap) Transfer(ctx context.Context, req modules.DomainRequest) (modules.DomainResult, error) {
	params := url.Values{
		"DomainName": {FullDomain(req)},
		"Years":      {strconv.Itoa(maxInt(req.Years, 1))},
		"EPPCode":    {req.EPPCode},
	}
	if req.IDProtection {
		params.Set("AddFreeWhoisguard", "yes")
		params.Set("WGEnabled", "yes")
	}

	var out struct {
		Result struct {
			TransferID string `xml:"TransferID,attr"`
			Transfer   string `xml:"Transfer,attr"`
			StatusID   string `xml:"StatusID,attr"`
			Status     string `xml:"Status,attr"`
		} `xml:"DomainTransferCreateResult"`
	}
	if err := n.call(ctx, req.Config, "namecheap.domains.transfer.create", params, &out); err != nil {
		return modules.DomainResult{}, err
	}
	return modules.DomainResult{
		Success: strings.EqualFold(out.Result.Transfer, "true"),
		Pending: true,
		OrderID: out.Result.TransferID,
		Message: "Transfer talebi oluşturuldu: " + out.Result.Status,
	}, nil
}

// Renew extends a domain's registration.
func (n *Namecheap) Renew(ctx context.Context, req modules.DomainRequest) (modules.DomainResult, error) {
	var out struct {
		Result struct {
			DomainName string `xml:"DomainName,attr"`
			Renew      string `xml:"Renew,attr"`
			OrderID    string `xml:"OrderID,attr"`
		} `xml:"DomainRenewResult"`
	}
	if err := n.call(ctx, req.Config, "namecheap.domains.renew", url.Values{
		"DomainName": {FullDomain(req)},
		"Years":      {strconv.Itoa(maxInt(req.Years, 1))},
	}, &out); err != nil {
		return modules.DomainResult{}, err
	}
	return modules.DomainResult{
		Success: strings.EqualFold(out.Result.Renew, "true"),
		OrderID: out.Result.OrderID,
		Message: "Alan adı yenilendi",
	}, nil
}

// GetNameservers reads the delegated nameservers.
func (n *Namecheap) GetNameservers(ctx context.Context, req modules.DomainRequest) ([]string, error) {
	sld, tld := Parts(req)
	var out struct {
		Result struct {
			IsUsingOurDNS string   `xml:"IsUsingOurDNS,attr"`
			Nameservers   []string `xml:"Nameserver"`
		} `xml:"DomainDNSGetListResult"`
	}
	if err := n.call(ctx, req.Config, "namecheap.domains.dns.getList",
		url.Values{"SLD": {sld}, "TLD": {tld}}, &out); err != nil {
		return nil, err
	}
	return CompactNameservers(out.Result.Nameservers), nil
}

// SaveNameservers delegates the domain to a new set of nameservers.
func (n *Namecheap) SaveNameservers(ctx context.Context, req modules.DomainRequest) error {
	sld, tld := Parts(req)
	ns := CompactNameservers(req.Nameservers)
	if len(ns) < 2 {
		return fmt.Errorf("namecheap: en az iki isim sunucusu gerekli")
	}
	return n.call(ctx, req.Config, "namecheap.domains.dns.setCustom", url.Values{
		"SLD": {sld}, "TLD": {tld}, "Nameservers": {strings.Join(ns, ",")},
	}, nil)
}

// GetContacts reads the four registrar contact roles.
func (n *Namecheap) GetContacts(ctx context.Context, req modules.DomainRequest) (modules.ContactSet, error) {
	var out struct {
		Result struct {
			Registrant ncContact `xml:"Registrant"`
			Tech       ncContact `xml:"Tech"`
			Admin      ncContact `xml:"Admin"`
			AuxBilling ncContact `xml:"AuxBilling"`
		} `xml:"DomainContactsResult"`
	}
	if err := n.call(ctx, req.Config, "namecheap.domains.getContacts",
		url.Values{"DomainName": {FullDomain(req)}}, &out); err != nil {
		return modules.ContactSet{}, err
	}
	return modules.ContactSet{
		Registrant: out.Result.Registrant.toContact(),
		Tech:       out.Result.Tech.toContact(),
		Admin:      out.Result.Admin.toContact(),
		Billing:    out.Result.AuxBilling.toContact(),
	}, nil
}

type ncContact struct {
	FirstName        string `xml:"FirstName"`
	LastName         string `xml:"LastName"`
	OrganizationName string `xml:"OrganizationName"`
	Address1         string `xml:"Address1"`
	Address2         string `xml:"Address2"`
	City             string `xml:"City"`
	StateProvince    string `xml:"StateProvince"`
	PostalCode       string `xml:"PostalCode"`
	Country          string `xml:"Country"`
	Phone            string `xml:"Phone"`
	EmailAddress     string `xml:"EmailAddress"`
}

func (c ncContact) toContact() modules.DomainContact {
	return modules.DomainContact{
		FirstName: c.FirstName, LastName: c.LastName, Company: c.OrganizationName,
		Address1: c.Address1, Address2: c.Address2, City: c.City, State: c.StateProvince,
		PostCode: c.PostalCode, Country: c.Country, Phone: c.Phone, Email: c.EmailAddress,
	}
}

// SaveContacts writes the four registrar contact roles.
func (n *Namecheap) SaveContacts(ctx context.Context, req modules.DomainRequest) error {
	params := url.Values{"DomainName": {FullDomain(req)}}
	allContactFields(req.Contacts, params)
	return n.call(ctx, req.Config, "namecheap.domains.setContacts", params, nil)
}

// GetEPPCode retrieves the domain's authorisation code.
func (n *Namecheap) GetEPPCode(ctx context.Context, req modules.DomainRequest) (string, error) {
	var out struct {
		Result struct {
			DomainEPPCode string `xml:"DomainEPPCode"`
		} `xml:"DomainGetInfoResult>DomainDetails"`
	}
	if err := n.call(ctx, req.Config, "namecheap.domains.getInfo",
		url.Values{"DomainName": {FullDomain(req)}}, &out); err != nil {
		return "", err
	}
	if out.Result.DomainEPPCode == "" {
		return "", modules.Remote("namecheap", "getInfo", "EPP kodu alınamadı")
	}
	return out.Result.DomainEPPCode, nil
}

// GetLock reports the registrar lock state.
func (n *Namecheap) GetLock(ctx context.Context, req modules.DomainRequest) (bool, error) {
	var out struct {
		Result struct {
			LockStatus string `xml:"LockStatus,attr"`
		} `xml:"DomainGetRegistrarLockResult"`
	}
	if err := n.call(ctx, req.Config, "namecheap.domains.getRegistrarLock",
		url.Values{"DomainName": {FullDomain(req)}}, &out); err != nil {
		return false, err
	}
	return strings.EqualFold(out.Result.LockStatus, "true"), nil
}

// SetLock toggles the registrar lock.
func (n *Namecheap) SetLock(ctx context.Context, req modules.DomainRequest, locked bool) error {
	state := "UNLOCK"
	if locked {
		state = "LOCK"
	}
	return n.call(ctx, req.Config, "namecheap.domains.setRegistrarLock", url.Values{
		"DomainName": {FullDomain(req)}, "LockAction": {state},
	}, nil)
}

// Sync reads the registrar's authoritative expiry date and status.
func (n *Namecheap) Sync(ctx context.Context, req modules.DomainRequest) (modules.SyncResult, error) {
	var out struct {
		Result struct {
			Status  string `xml:"Status,attr"`
			Details struct {
				ExpiredDate string `xml:"ExpiredDate"`
			} `xml:"DomainDetails"`
		} `xml:"DomainGetInfoResult"`
	}
	if err := n.call(ctx, req.Config, "namecheap.domains.getInfo",
		url.Values{"DomainName": {FullDomain(req)}}, &out); err != nil {
		return modules.SyncResult{Error: err.Error()}, err
	}

	res := modules.SyncResult{Active: strings.EqualFold(out.Result.Status, "Ok")}
	if d, err := time.Parse("01/02/2006", out.Result.Details.ExpiredDate); err == nil {
		res.ExpiryDate = &d
		res.Expired = d.Before(time.Now())
	}
	if strings.EqualFold(out.Result.Status, "Expired") {
		res.Expired = true
		res.Active = false
	}
	return res, nil
}

// TransferSync polls the progress of an inbound transfer.
func (n *Namecheap) TransferSync(ctx context.Context, req modules.DomainRequest) (modules.TransferStatus, error) {
	var out struct {
		Result struct {
			Status     string `xml:"Status,attr"`
			StatusID   string `xml:"StatusID,attr"`
			StatusDesc string `xml:"StatusDescription,attr"`
		} `xml:"DomainTransferGetStatusResult"`
	}
	if err := n.call(ctx, req.Config, "namecheap.domains.transfer.getStatus",
		url.Values{"TransferID": {req.AdditionalFields["transfer_id"]}}, &out); err != nil {
		return modules.TransferStatus{}, err
	}

	status := strings.ToLower(out.Result.Status)
	return modules.TransferStatus{
		Completed: strings.Contains(status, "success") || strings.Contains(status, "completed"),
		Failed:    strings.Contains(status, "fail") || strings.Contains(status, "cancel"),
		Reason:    out.Result.StatusDesc,
	}, nil
}

// GetDNS reads the domain's host records.
func (n *Namecheap) GetDNS(ctx context.Context, req modules.DomainRequest) ([]modules.DNSEntry, error) {
	sld, tld := Parts(req)
	var out struct {
		Result struct {
			Hosts []struct {
				HostID  string `xml:"HostId,attr"`
				Name    string `xml:"Name,attr"`
				Type    string `xml:"Type,attr"`
				Address string `xml:"Address,attr"`
				MXPref  string `xml:"MXPref,attr"`
				TTL     string `xml:"TTL,attr"`
			} `xml:"host"`
		} `xml:"DomainDNSGetHostsResult"`
	}
	if err := n.call(ctx, req.Config, "namecheap.domains.dns.getHosts",
		url.Values{"SLD": {sld}, "TLD": {tld}}, &out); err != nil {
		return nil, err
	}

	entries := make([]modules.DNSEntry, 0, len(out.Result.Hosts))
	for _, h := range out.Result.Hosts {
		pri, _ := strconv.Atoi(h.MXPref)
		ttl, _ := strconv.Atoi(h.TTL)
		entries = append(entries, modules.DNSEntry{
			ID: h.HostID, Host: h.Name, Type: h.Type,
			Address: h.Address, Priority: pri, TTL: ttl,
		})
	}
	return entries, nil
}

// SaveDNS replaces the domain's host records.
func (n *Namecheap) SaveDNS(ctx context.Context, req modules.DomainRequest, records []modules.DNSEntry) error {
	sld, tld := Parts(req)
	params := url.Values{"SLD": {sld}, "TLD": {tld}}
	for i, r := range records {
		idx := strconv.Itoa(i + 1)
		params.Set("HostName"+idx, defaultHost(r.Host))
		params.Set("RecordType"+idx, strings.ToUpper(r.Type))
		params.Set("Address"+idx, r.Address)
		if r.TTL > 0 {
			params.Set("TTL"+idx, strconv.Itoa(r.TTL))
		}
		if strings.EqualFold(r.Type, "MX") {
			params.Set("MXPref"+idx, strconv.Itoa(r.Priority))
			params.Set("EmailType", "MX")
		}
	}
	return n.call(ctx, req.Config, "namecheap.domains.dns.setHosts", params, nil)
}

// SetIDProtect toggles WhoisGuard privacy protection.
func (n *Namecheap) SetIDProtect(ctx context.Context, req modules.DomainRequest, enabled bool) error {
	var info struct {
		Result struct {
			Whoisguard struct {
				ID string `xml:"ID"`
			} `xml:"Whoisguard"`
		} `xml:"DomainGetInfoResult"`
	}
	if err := n.call(ctx, req.Config, "namecheap.domains.getInfo",
		url.Values{"DomainName": {FullDomain(req)}}, &info); err != nil {
		return err
	}
	id := info.Result.Whoisguard.ID
	if id == "" {
		return modules.Remote("namecheap", "idprotect", "WhoisGuard aboneliği bulunamadı")
	}
	command := "namecheap.whoisguard.disable"
	params := url.Values{"WhoisguardID": {id}}
	if enabled {
		command = "namecheap.whoisguard.enable"
		params.Set("ForwardedToEmail", req.Contacts.Registrant.Email)
	}
	return n.call(ctx, req.Config, command, params, nil)
}

// GetEmailForwarding reads the domain's mail forwards.
func (n *Namecheap) GetEmailForwarding(ctx context.Context, req modules.DomainRequest) ([]modules.MailForward, error) {
	var out struct {
		Result struct {
			Forwards []struct {
				MailBox string `xml:"mailbox,attr"`
				Value   string `xml:",chardata"`
			} `xml:"Forward"`
		} `xml:"DomainDNSGetEmailForwardingResult"`
	}
	if err := n.call(ctx, req.Config, "namecheap.domains.dns.getEmailForwarding",
		url.Values{"DomainName": {FullDomain(req)}}, &out); err != nil {
		return nil, err
	}
	out2 := make([]modules.MailForward, 0, len(out.Result.Forwards))
	for _, f := range out.Result.Forwards {
		out2 = append(out2, modules.MailForward{Prefix: f.MailBox, ForwardTo: strings.TrimSpace(f.Value)})
	}
	return out2, nil
}

// SaveEmailForwarding replaces the domain's mail forwards.
func (n *Namecheap) SaveEmailForwarding(ctx context.Context, req modules.DomainRequest, forwards []modules.MailForward) error {
	params := url.Values{"DomainName": {FullDomain(req)}}
	for i, f := range forwards {
		idx := strconv.Itoa(i + 1)
		params.Set("MailBox"+idx, f.Prefix)
		params.Set("ForwardTo"+idx, f.ForwardTo)
	}
	return n.call(ctx, req.Config, "namecheap.domains.dns.setEmailForwarding", params, nil)
}

// RegisterNameserver creates a glue record (ns1.example.com → IP).
func (n *Namecheap) RegisterNameserver(ctx context.Context, req modules.DomainRequest, host, ip string) error {
	sld, tld := Parts(req)
	return n.call(ctx, req.Config, "namecheap.domains.ns.create",
		url.Values{"SLD": {sld}, "TLD": {tld}, "Nameserver": {host}, "IP": {ip}}, nil)
}

// ModifyNameserver changes the address of a glue record.
func (n *Namecheap) ModifyNameserver(ctx context.Context, req modules.DomainRequest, host, oldIP, newIP string) error {
	sld, tld := Parts(req)
	return n.call(ctx, req.Config, "namecheap.domains.ns.update",
		url.Values{"SLD": {sld}, "TLD": {tld}, "Nameserver": {host}, "OldIP": {oldIP}, "IP": {newIP}}, nil)
}

// DeleteNameserver removes a glue record.
func (n *Namecheap) DeleteNameserver(ctx context.Context, req modules.DomainRequest, host string) error {
	sld, tld := Parts(req)
	return n.call(ctx, req.Config, "namecheap.domains.ns.delete",
		url.Values{"SLD": {sld}, "TLD": {tld}, "Nameserver": {host}}, nil)
}

func defaultHost(h string) string {
	if strings.TrimSpace(h) == "" {
		return "@"
	}
	return h
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
