package registrar

import (
	"context"
	"encoding/xml"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/smartcp/smartcp/internal/modules"
)

func init() { modules.RegisterRegistrar(&Enom{}) }

// Enom drives the Enom reseller interface. It replaces the WHMCS "enom"
// registrar module.
type Enom struct{ Base }

// Meta describes the module to the admin UI.
func (e *Enom) Meta() modules.Meta {
	return modules.Meta{
		Name:            "enom",
		DisplayName:     "Enom",
		Kind:            modules.KindRegistrar,
		Version:         "1.0.0",
		Author:          "Smart CP",
		Description:     "Enom bayi hesabı üzerinden alan adı kayıt, transfer ve DNS yönetimi.",
		WHMCSEquivalent: []string{"enom", "enomssl"},
		Capabilities: []string{
			modules.CapAvailability, modules.CapRegister, modules.CapTransfer, modules.CapRenew,
			modules.CapNameservers, modules.CapContacts, modules.CapEPP, modules.CapLock,
			modules.CapDNS, modules.CapIDProtect, modules.CapSync, modules.CapChildNS,
		},
		Fields: []modules.Field{
			{Name: "uid", Label: "Enom Hesap Kimliği", Type: modules.FieldText, Required: true},
			{Name: "password", Label: "Enom Şifresi / API Token", Type: modules.FieldPassword, Required: true, Sensitive: true},
			{Name: "sandbox", Label: "Test (resellertest) Ortamı", Type: modules.FieldCheckbox},
		},
	}
}

func (e *Enom) endpoint(cfg modules.RegistrarConfig) string {
	if cfg.Params.Bool("sandbox") || cfg.TestMode {
		return "https://resellertest.enom.com/interface.asp"
	}
	return "https://reseller.enom.com/interface.asp"
}

// enomResponse is the shared envelope of every Enom XML reply.
type enomResponse struct {
	XMLName  xml.Name `xml:"interface-response"`
	ErrCount int      `xml:"ErrCount"`
	Errors   []string `xml:"errors>Err1"`
	RRPText  string   `xml:"RRPText"`
	Raw      []byte   `xml:",innerxml"`
}

func (e *Enom) call(ctx context.Context, cfg modules.RegistrarConfig, command string, params url.Values, out any) error {
	if err := cfg.Params.Require("uid", "password"); err != nil {
		return err
	}
	q := url.Values{}
	for k, vals := range params {
		for _, v := range vals {
			q.Add(k, v)
		}
	}
	q.Set("uid", cfg.Params.Str("uid"))
	q.Set("pw", cfg.Params.Str("password"))
	q.Set("command", command)
	q.Set("responsetype", "xml")

	cl := modules.NewClient("enom", 60*time.Second)
	cl.Action = command
	cl.Redact = []string{cfg.Params.Str("password")}

	resp, err := cl.Do(ctx, modules.Request{
		Method: "POST", URL: e.endpoint(cfg), Form: q, Action: command,
	})
	if err != nil {
		return err
	}
	if !resp.OK() {
		return &modules.RemoteError{Module: "enom", Action: command,
			Status: resp.Status, Message: strings.TrimSpace(resp.Text())}
	}

	var env enomResponse
	if err := resp.XML(&env); err != nil {
		return err
	}
	if env.ErrCount > 0 {
		msg := strings.TrimSpace(env.RRPText)
		if len(env.Errors) > 0 {
			msg = strings.TrimSpace(env.Errors[0])
		}
		if msg == "" {
			msg = "bilinmeyen hata"
		}
		return &modules.RemoteError{Module: "enom", Action: command, Message: msg}
	}
	if out == nil {
		return nil
	}
	return resp.XML(out)
}

// TestConnection verifies the reseller credentials.
func (e *Enom) TestConnection(ctx context.Context, cfg modules.RegistrarConfig) error {
	return e.call(ctx, cfg, "CheckLogin", nil, nil)
}

// CheckAvailability performs a bulk availability lookup.
func (e *Enom) CheckAvailability(ctx context.Context, cfg modules.RegistrarConfig, sld string, tlds []string) ([]modules.Availability, error) {
	params := url.Values{"SLD": {sld}, "TLDList": {strings.Join(trimDots(tlds), ",")}}

	var out struct {
		XMLName xml.Name `xml:"interface-response"`
		Domains []struct {
			SLD     string `xml:"sld"`
			TLD     string `xml:"tld"`
			RRPCode string `xml:"rrpcode"`
			RRPText string `xml:"rrptext"`
		} `xml:"DomainInfo>domainname"`
		// Enom also returns flat numbered nodes for multi-TLD checks.
		Domain []struct {
			Name string `xml:",chardata"`
		} `xml:"Domain"`
	}
	if err := e.call(ctx, cfg, "Check", params, &out); err != nil {
		return nil, err
	}

	results := make([]modules.Availability, 0, len(out.Domains))
	for _, d := range out.Domains {
		results = append(results, modules.Availability{
			Domain:    d.SLD + "." + d.TLD,
			SLD:       d.SLD,
			TLD:       "." + d.TLD,
			Available: d.RRPCode == "210", // 210 = domain available
			Reason:    d.RRPText,
		})
	}
	return results, nil
}

func trimDots(tlds []string) []string {
	out := make([]string, 0, len(tlds))
	for _, t := range tlds {
		out = append(out, strings.TrimPrefix(t, "."))
	}
	return out
}

// enomContact renders one contact into Enom's flat parameter names.
func enomContact(role string, c modules.DomainContact, params url.Values) {
	params.Set(role+"FirstName", c.FirstName)
	params.Set(role+"LastName", c.LastName)
	params.Set(role+"OrganizationName", c.Company)
	params.Set(role+"Address1", c.Address1)
	params.Set(role+"Address2", c.Address2)
	params.Set(role+"City", c.City)
	params.Set(role+"StateProvince", c.State)
	params.Set(role+"PostalCode", c.PostCode)
	params.Set(role+"Country", c.Country)
	params.Set(role+"EmailAddress", c.Email)
	params.Set(role+"Phone", SplitPhone(c.Phone, c.Country))
}

func enomAllContacts(set modules.ContactSet, params url.Values) {
	enomContact("Registrant", set.Registrant, params)
	enomContact("AuxBilling", set.Billing, params)
	enomContact("Tech", set.Tech, params)
	enomContact("Admin", set.Admin, params)
}

// Register registers a new domain.
func (e *Enom) Register(ctx context.Context, req modules.DomainRequest) (modules.DomainResult, error) {
	sld, tld := Parts(req)
	params := url.Values{
		"SLD":       {sld},
		"TLD":       {tld},
		"NumYears":  {strconv.Itoa(maxInt(req.Years, 1))},
		"UseDNS":    {"default"},
		"EndUserIP": {req.AdditionalFields["client_ip"]},
	}
	enomAllContacts(req.Contacts, params)
	if ns := CompactNameservers(req.Nameservers); len(ns) > 0 {
		params.Del("UseDNS")
		for i, n := range ns {
			params.Set("NS"+strconv.Itoa(i+1), n)
		}
	}
	if req.IDProtection {
		params.Set("IDProtect", "on")
	}
	for k, v := range req.AdditionalFields {
		if k != "client_ip" {
			params.Set(k, v)
		}
	}

	var out struct {
		XMLName xml.Name `xml:"interface-response"`
		OrderID string   `xml:"OrderID"`
		Status  string   `xml:"RRPCode"`
	}
	if err := e.call(ctx, req.Config, "Purchase", params, &out); err != nil {
		return modules.DomainResult{}, err
	}
	return modules.DomainResult{Success: true, OrderID: out.OrderID,
		Message: "Alan adı Enom üzerinde kaydedildi"}, nil
}

// Transfer submits an inbound transfer order.
func (e *Enom) Transfer(ctx context.Context, req modules.DomainRequest) (modules.DomainResult, error) {
	sld, tld := Parts(req)
	params := url.Values{
		"SLD1":        {sld},
		"TLD1":        {tld},
		"AuthInfo1":   {req.EPPCode},
		"DomainCount": {"1"},
		"OrderType":   {"Autoverification"},
		"UseContacts": {"0"},
	}
	enomAllContacts(req.Contacts, params)
	if req.IDProtection {
		params.Set("IDProtect1", "on")
	}

	var out struct {
		XMLName xml.Name `xml:"interface-response"`
		OrderID string   `xml:"transferorder>transferorderid"`
	}
	if err := e.call(ctx, req.Config, "TP_CreateOrder", params, &out); err != nil {
		return modules.DomainResult{}, err
	}
	return modules.DomainResult{Success: true, Pending: true, OrderID: out.OrderID,
		Message: "Transfer siparişi oluşturuldu"}, nil
}

// Renew extends a domain's registration.
func (e *Enom) Renew(ctx context.Context, req modules.DomainRequest) (modules.DomainResult, error) {
	sld, tld := Parts(req)
	var out struct {
		XMLName xml.Name `xml:"interface-response"`
		OrderID string   `xml:"OrderID"`
	}
	if err := e.call(ctx, req.Config, "Extend", url.Values{
		"SLD": {sld}, "TLD": {tld}, "NumYears": {strconv.Itoa(maxInt(req.Years, 1))},
	}, &out); err != nil {
		return modules.DomainResult{}, err
	}
	return modules.DomainResult{Success: true, OrderID: out.OrderID, Message: "Alan adı yenilendi"}, nil
}

// GetNameservers reads the delegated nameservers.
func (e *Enom) GetNameservers(ctx context.Context, req modules.DomainRequest) ([]string, error) {
	sld, tld := Parts(req)
	var out struct {
		XMLName xml.Name `xml:"interface-response"`
		NS      []string `xml:"dns"`
	}
	if err := e.call(ctx, req.Config, "GetDNS", url.Values{"SLD": {sld}, "TLD": {tld}}, &out); err != nil {
		return nil, err
	}
	return CompactNameservers(out.NS), nil
}

// SaveNameservers delegates the domain to a new set of nameservers.
func (e *Enom) SaveNameservers(ctx context.Context, req modules.DomainRequest) error {
	sld, tld := Parts(req)
	params := url.Values{"SLD": {sld}, "TLD": {tld}}
	ns := CompactNameservers(req.Nameservers)
	for i, n := range ns {
		params.Set("NS"+strconv.Itoa(i+1), n)
	}
	return e.call(ctx, req.Config, "ModifyNS", params, nil)
}

// GetContacts reads the registrar contact roles.
func (e *Enom) GetContacts(ctx context.Context, req modules.DomainRequest) (modules.ContactSet, error) {
	sld, tld := Parts(req)
	var out struct {
		XMLName    xml.Name `xml:"interface-response"`
		Registrant enomC    `xml:"GetContacts>Registrant"`
		Tech       enomC    `xml:"GetContacts>Tech"`
		Admin      enomC    `xml:"GetContacts>Admin"`
		AuxBilling enomC    `xml:"GetContacts>AuxBilling"`
	}
	if err := e.call(ctx, req.Config, "GetContacts", url.Values{"SLD": {sld}, "TLD": {tld}}, &out); err != nil {
		return modules.ContactSet{}, err
	}
	return modules.ContactSet{
		Registrant: out.Registrant.toContact("Registrant"),
		Tech:       out.Tech.toContact("Tech"),
		Admin:      out.Admin.toContact("Admin"),
		Billing:    out.AuxBilling.toContact("AuxBilling"),
	}, nil
}

// enomC captures Enom's role-prefixed contact element names.
type enomC struct {
	Fields []struct {
		XMLName xml.Name
		Value   string `xml:",chardata"`
	} `xml:",any"`
}

func (c enomC) toContact(role string) modules.DomainContact {
	get := func(suffix string) string {
		for _, f := range c.Fields {
			if strings.EqualFold(f.XMLName.Local, role+suffix) || strings.EqualFold(f.XMLName.Local, suffix) {
				return strings.TrimSpace(f.Value)
			}
		}
		return ""
	}
	return modules.DomainContact{
		FirstName: get("FirstName"), LastName: get("LastName"), Company: get("OrganizationName"),
		Address1: get("Address1"), Address2: get("Address2"), City: get("City"),
		State: get("StateProvince"), PostCode: get("PostalCode"), Country: get("Country"),
		Phone: get("Phone"), Email: get("EmailAddress"),
	}
}

// SaveContacts writes the registrar contact roles.
func (e *Enom) SaveContacts(ctx context.Context, req modules.DomainRequest) error {
	sld, tld := Parts(req)
	params := url.Values{"SLD": {sld}, "TLD": {tld}}
	enomAllContacts(req.Contacts, params)
	return e.call(ctx, req.Config, "Contacts", params, nil)
}

// GetEPPCode retrieves the domain's authorisation code.
func (e *Enom) GetEPPCode(ctx context.Context, req modules.DomainRequest) (string, error) {
	sld, tld := Parts(req)
	var out struct {
		XMLName  xml.Name `xml:"interface-response"`
		AuthInfo string   `xml:"authinfo"`
	}
	if err := e.call(ctx, req.Config, "SynchAuthInfo", url.Values{
		"SLD": {sld}, "TLD": {tld}, "EmailEPP": {"False"}, "RunSynchAutoInfo": {"True"},
	}, &out); err != nil {
		return "", err
	}
	if out.AuthInfo == "" {
		// Some TLDs only allow the code to be mailed to the registrant.
		return "", modules.Remote("enom", "SynchAuthInfo",
			"EPP kodu API üzerinden alınamadı, kayıt sahibinin e-postasına gönderildi")
	}
	return out.AuthInfo, nil
}

// GetLock reports the registrar lock state.
func (e *Enom) GetLock(ctx context.Context, req modules.DomainRequest) (bool, error) {
	sld, tld := Parts(req)
	var out struct {
		XMLName xml.Name `xml:"interface-response"`
		Status  string   `xml:"reg-lock"`
	}
	if err := e.call(ctx, req.Config, "GetRegLock", url.Values{"SLD": {sld}, "TLD": {tld}}, &out); err != nil {
		return false, err
	}
	return out.Status == "1", nil
}

// SetLock toggles the registrar lock.
func (e *Enom) SetLock(ctx context.Context, req modules.DomainRequest, locked bool) error {
	sld, tld := Parts(req)
	state := "0"
	if locked {
		state = "1"
	}
	return e.call(ctx, req.Config, "SetRegLock",
		url.Values{"SLD": {sld}, "TLD": {tld}, "UnlockRegistrar": {invert(state)}}, nil)
}

// RegisterNameserver creates a glue record.
func (e *Enom) RegisterNameserver(ctx context.Context, req modules.DomainRequest, host, ip string) error {
	return e.call(ctx, req.Config, "RegisterNameServer",
		url.Values{"Add": {"true"}, "NSName": {host}, "IP": {ip}}, nil)
}

// ModifyNameserver changes the address of a glue record.
func (e *Enom) ModifyNameserver(ctx context.Context, req modules.DomainRequest, host, oldIP, newIP string) error {
	return e.call(ctx, req.Config, "UpdateNameServer",
		url.Values{"NS": {host}, "OldIP": {oldIP}, "NewIP": {newIP}}, nil)
}

// DeleteNameserver removes a glue record.
func (e *Enom) DeleteNameserver(ctx context.Context, req modules.DomainRequest, host string) error {
	return e.call(ctx, req.Config, "DeleteNameServer", url.Values{"NS": {host}}, nil)
}

func invert(s string) string {
	if s == "1" {
		return "0"
	}
	return "1"
}

// Sync reads the registrar's authoritative expiry date and status.
func (e *Enom) Sync(ctx context.Context, req modules.DomainRequest) (modules.SyncResult, error) {
	sld, tld := Parts(req)
	var out struct {
		XMLName xml.Name `xml:"interface-response"`
		Status  string   `xml:"GetDomainInfo>status>registrationstatus"`
		Expiry  string   `xml:"GetDomainInfo>status>expiration"`
	}
	if err := e.call(ctx, req.Config, "GetDomainInfo", url.Values{"SLD": {sld}, "TLD": {tld}}, &out); err != nil {
		return modules.SyncResult{Error: err.Error()}, err
	}

	res := modules.SyncResult{Active: strings.EqualFold(out.Status, "Registered")}
	for _, layout := range []string{"1/2/2006 3:04:05 PM", "01/02/2006", "2006-01-02"} {
		if d, err := time.Parse(layout, strings.TrimSpace(out.Expiry)); err == nil {
			res.ExpiryDate = &d
			res.Expired = d.Before(time.Now())
			break
		}
	}
	if strings.EqualFold(out.Status, "Expired") {
		res.Expired, res.Active = true, false
	}
	return res, nil
}

// TransferSync polls the progress of an inbound transfer.
func (e *Enom) TransferSync(ctx context.Context, req modules.DomainRequest) (modules.TransferStatus, error) {
	var out struct {
		XMLName    xml.Name `xml:"interface-response"`
		StatusID   string   `xml:"transferorderdetail>statusid"`
		StatusDesc string   `xml:"transferorderdetail>statusdesc"`
	}
	if err := e.call(ctx, req.Config, "TP_GetOrderDetail", url.Values{
		"TransferOrderDetailID": {req.AdditionalFields["transfer_id"]},
	}, &out); err != nil {
		return modules.TransferStatus{}, err
	}
	desc := strings.ToLower(out.StatusDesc)
	return modules.TransferStatus{
		Completed: out.StatusID == "13" || strings.Contains(desc, "complete"),
		Failed:    strings.Contains(desc, "cancel") || strings.Contains(desc, "reject") || strings.Contains(desc, "fail"),
		Reason:    out.StatusDesc,
	}, nil
}

// GetDNS reads the domain's host records.
func (e *Enom) GetDNS(ctx context.Context, req modules.DomainRequest) ([]modules.DNSEntry, error) {
	sld, tld := Parts(req)
	var out struct {
		XMLName xml.Name `xml:"interface-response"`
		Hosts   []struct {
			Name    string `xml:"HostName"`
			Type    string `xml:"RecordType"`
			Address string `xml:"Address"`
			Pref    string `xml:"MXPref"`
		} `xml:"host"`
	}
	if err := e.call(ctx, req.Config, "GetHosts", url.Values{"SLD": {sld}, "TLD": {tld}}, &out); err != nil {
		return nil, err
	}
	entries := make([]modules.DNSEntry, 0, len(out.Hosts))
	for _, h := range out.Hosts {
		pri, _ := strconv.Atoi(h.Pref)
		entries = append(entries, modules.DNSEntry{
			Host: h.Name, Type: h.Type, Address: h.Address, Priority: pri,
		})
	}
	return entries, nil
}

// SaveDNS replaces the domain's host records.
func (e *Enom) SaveDNS(ctx context.Context, req modules.DomainRequest, records []modules.DNSEntry) error {
	sld, tld := Parts(req)
	params := url.Values{"SLD": {sld}, "TLD": {tld}}
	for i, r := range records {
		idx := strconv.Itoa(i + 1)
		params.Set("HostName"+idx, defaultHost(r.Host))
		params.Set("RecordType"+idx, strings.ToUpper(r.Type))
		params.Set("Address"+idx, r.Address)
		if strings.EqualFold(r.Type, "MX") {
			params.Set("MXPref"+idx, strconv.Itoa(r.Priority))
		}
	}
	return e.call(ctx, req.Config, "SetHosts", params, nil)
}

// SetIDProtect toggles WHOIS privacy.
func (e *Enom) SetIDProtect(ctx context.Context, req modules.DomainRequest, enabled bool) error {
	sld, tld := Parts(req)
	state := "0"
	if enabled {
		state = "1"
	}
	return e.call(ctx, req.Config, "SetRenew", url.Values{
		"SLD": {sld}, "TLD": {tld}, "IDProtect": {state}, "Service": {"IDProtect"},
	}, nil)
}
