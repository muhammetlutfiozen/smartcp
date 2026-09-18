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

func init() { modules.RegisterRegistrar(&NameSilo{}) }

// NameSilo drives the NameSilo API.
type NameSilo struct{ Base }

// Meta describes the module to the admin UI.
func (n *NameSilo) Meta() modules.Meta {
	return modules.Meta{
		Name:            "namesilo",
		DisplayName:     "NameSilo",
		Kind:            modules.KindRegistrar,
		Version:         "1.0.0",
		Author:          "Smart CP",
		Description:     "NameSilo üzerinden alan adı kaydı, DNS ve gizlilik yönetimi.",
		WHMCSEquivalent: []string{"namesilo"},
		Capabilities: []string{
			modules.CapAvailability, modules.CapRegister, modules.CapTransfer, modules.CapRenew,
			modules.CapNameservers, modules.CapEPP, modules.CapLock, modules.CapDNS,
			modules.CapIDProtect, modules.CapSync,
			modules.CapEmailForward, modules.CapChildNS,
		},
		Fields: []modules.Field{
			{Name: "api_key", Label: "API Anahtarı", Type: modules.FieldPassword, Required: true, Sensitive: true},
			{Name: "sandbox", Label: "Sandbox Modu", Type: modules.FieldCheckbox},
			{Name: "payment_id", Label: "Ödeme Profili ID", Type: modules.FieldText,
				Description: "NameSilo hesabındaki kayıtlı ödeme yöntemi kimliği."},
		},
	}
}

func (n *NameSilo) base(cfg modules.RegistrarConfig) string {
	if cfg.Params.Bool("sandbox") || cfg.TestMode {
		return "https://sandbox.namesilo.com/api/"
	}
	return "https://www.namesilo.com/api/"
}

// nsReply is the envelope of every NameSilo XML response.
type nsReply struct {
	XMLName xml.Name `xml:"namesilo"`
	Reply   struct {
		Code   string `xml:"code"`
		Detail string `xml:"detail"`
		Raw    []byte `xml:",innerxml"`
	} `xml:"reply"`
}

func (n *NameSilo) call(ctx context.Context, cfg modules.RegistrarConfig, operation string, params url.Values, out any) error {
	if err := cfg.Params.Require("api_key"); err != nil {
		return err
	}
	if params == nil {
		params = url.Values{}
	}
	params.Set("version", "1")
	params.Set("type", "xml")
	params.Set("key", cfg.Params.Str("api_key"))

	cl := modules.NewClient("namesilo", 60*time.Second)
	cl.Action = operation
	cl.Redact = []string{cfg.Params.Str("api_key")}

	resp, err := cl.Do(ctx, modules.Request{
		Method: "GET", URL: n.base(cfg) + operation, Query: params, Action: operation,
	})
	if err != nil {
		return err
	}
	if !resp.OK() {
		return &modules.RemoteError{Module: "namesilo", Action: operation,
			Status: resp.Status, Message: strings.TrimSpace(resp.Text())}
	}

	var env nsReply
	if err := resp.XML(&env); err != nil {
		return err
	}
	// 300 is success; 301 and 302 are success with a caveat.
	switch env.Reply.Code {
	case "300", "301", "302":
	default:
		return &modules.RemoteError{Module: "namesilo", Action: operation,
			Code: env.Reply.Code, Message: firstNonBlank(env.Reply.Detail, "işlem başarısız")}
	}
	if out == nil {
		return nil
	}
	wrapped := append(append([]byte("<reply>"), env.Reply.Raw...), []byte("</reply>")...)
	return xml.Unmarshal(wrapped, out)
}

// TestConnection verifies the API key.
func (n *NameSilo) TestConnection(ctx context.Context, cfg modules.RegistrarConfig) error {
	return n.call(ctx, cfg, "getAccountBalance", nil, nil)
}

// CheckAvailability performs a bulk availability lookup.
func (n *NameSilo) CheckAvailability(ctx context.Context, cfg modules.RegistrarConfig, sld string, tlds []string) ([]modules.Availability, error) {
	names := make([]string, 0, len(tlds))
	for _, t := range trimDots(tlds) {
		names = append(names, sld+"."+t)
	}

	var out struct {
		XMLName   xml.Name `xml:"reply"`
		Available struct {
			Domains []struct {
				Name    string `xml:",chardata"`
				Price   string `xml:"price,attr"`
				Premium string `xml:"premium,attr"`
			} `xml:"domain"`
		} `xml:"available"`
		Unavailable struct {
			Domains []string `xml:"domain"`
		} `xml:"unavailable"`
	}
	if err := n.call(ctx, cfg, "checkRegisterAvailability",
		url.Values{"domains": {strings.Join(names, ",")}}, &out); err != nil {
		return nil, err
	}

	results := make([]modules.Availability, 0, len(names))
	for _, d := range out.Available.Domains {
		name := strings.TrimSpace(d.Name)
		s, t := SplitDomain(name)
		results = append(results, modules.Availability{
			Domain: name, SLD: s, TLD: t, Available: true,
			Premium: d.Premium == "1", PremiumReg: d.Price,
		})
	}
	for _, name := range out.Unavailable.Domains {
		name = strings.TrimSpace(name)
		s, t := SplitDomain(name)
		results = append(results, modules.Availability{Domain: name, SLD: s, TLD: t})
	}
	return results, nil
}

// Register registers a new domain.
func (n *NameSilo) Register(ctx context.Context, req modules.DomainRequest) (modules.DomainResult, error) {
	c := req.Contacts.Registrant
	params := url.Values{
		"domain":     {FullDomain(req)},
		"years":      {strconv.Itoa(maxInt(req.Years, 1))},
		"private":    {boolDigit(req.IDProtection)},
		"auto_renew": {"1"},
		"fn":         {c.FirstName}, "ln": {c.LastName}, "ad": {c.Address1},
		"cy": {c.City}, "st": {c.State}, "zp": {c.PostCode},
		"ct": {c.Country}, "em": {c.Email}, "ph": {c.Phone},
	}
	if c.Company != "" {
		params.Set("cp", c.Company)
	}
	if pid := req.Config.Params.Str("payment_id"); pid != "" {
		params.Set("payment_id", pid)
	}
	for idx, ns := range CompactNameservers(req.Nameservers) {
		params.Set("ns"+strconv.Itoa(idx+1), ns)
	}

	if err := n.call(ctx, req.Config, "registerDomain", params, nil); err != nil {
		return modules.DomainResult{}, err
	}
	return modules.DomainResult{Success: true, Message: "Alan adı kaydedildi"}, nil
}

// Transfer submits an inbound transfer request.
func (n *NameSilo) Transfer(ctx context.Context, req modules.DomainRequest) (modules.DomainResult, error) {
	params := url.Values{
		"domain":     {FullDomain(req)},
		"auth":       {req.EPPCode},
		"private":    {boolDigit(req.IDProtection)},
		"auto_renew": {"1"},
	}
	if pid := req.Config.Params.Str("payment_id"); pid != "" {
		params.Set("payment_id", pid)
	}
	if err := n.call(ctx, req.Config, "transferDomain", params, nil); err != nil {
		return modules.DomainResult{}, err
	}
	return modules.DomainResult{Success: true, Pending: true, Message: "Transfer başlatıldı"}, nil
}

// Renew extends a domain's registration.
func (n *NameSilo) Renew(ctx context.Context, req modules.DomainRequest) (modules.DomainResult, error) {
	params := url.Values{
		"domain": {FullDomain(req)},
		"years":  {strconv.Itoa(maxInt(req.Years, 1))},
	}
	if pid := req.Config.Params.Str("payment_id"); pid != "" {
		params.Set("payment_id", pid)
	}
	if err := n.call(ctx, req.Config, "renewDomain", params, nil); err != nil {
		return modules.DomainResult{}, err
	}
	return modules.DomainResult{Success: true, Message: "Alan adı yenilendi"}, nil
}

// nsDomainInfo is the subset of getDomainInfo Smart CP consumes.
type nsDomainInfo struct {
	XMLName xml.Name `xml:"reply"`
	Created string   `xml:"created"`
	Expires string   `xml:"expires"`
	Status  string   `xml:"status"`
	Locked  string   `xml:"locked"`
	Private string   `xml:"private"`
	NS      struct {
		Hosts []string `xml:"nameserver"`
	} `xml:"nameservers"`
}

func (n *NameSilo) domainInfo(ctx context.Context, req modules.DomainRequest) (nsDomainInfo, error) {
	var out nsDomainInfo
	err := n.call(ctx, req.Config, "getDomainInfo", url.Values{"domain": {FullDomain(req)}}, &out)
	return out, err
}

// GetNameservers reads the delegated nameservers.
func (n *NameSilo) GetNameservers(ctx context.Context, req modules.DomainRequest) ([]string, error) {
	info, err := n.domainInfo(ctx, req)
	if err != nil {
		return nil, err
	}
	return CompactNameservers(info.NS.Hosts), nil
}

// SaveNameservers delegates the domain to a new set of nameservers.
func (n *NameSilo) SaveNameservers(ctx context.Context, req modules.DomainRequest) error {
	params := url.Values{"domain": {FullDomain(req)}}
	for idx, ns := range CompactNameservers(req.Nameservers) {
		params.Set("ns"+strconv.Itoa(idx+1), ns)
	}
	return n.call(ctx, req.Config, "changeNameServers", params, nil)
}

// GetEPPCode retrieves the domain's authorisation code.
func (n *NameSilo) GetEPPCode(ctx context.Context, req modules.DomainRequest) (string, error) {
	var out struct {
		XMLName xml.Name `xml:"reply"`
		Auth    string   `xml:"auth"`
	}
	if err := n.call(ctx, req.Config, "retrieveAuthCode",
		url.Values{"domain": {FullDomain(req)}}, &out); err != nil {
		return "", err
	}
	if out.Auth == "" {
		return "", modules.Remote("namesilo", "retrieveAuthCode",
			"EPP kodu kayıt sahibinin e-postasına gönderildi")
	}
	return out.Auth, nil
}

// GetLock reports the registrar lock state.
func (n *NameSilo) GetLock(ctx context.Context, req modules.DomainRequest) (bool, error) {
	info, err := n.domainInfo(ctx, req)
	if err != nil {
		return false, err
	}
	return strings.EqualFold(info.Locked, "Yes"), nil
}

// SetLock toggles the registrar lock.
func (n *NameSilo) SetLock(ctx context.Context, req modules.DomainRequest, locked bool) error {
	op := "domainUnlock"
	if locked {
		op = "domainLock"
	}
	return n.call(ctx, req.Config, op, url.Values{"domain": {FullDomain(req)}}, nil)
}

// Sync reads the registrar's authoritative expiry date and status.
func (n *NameSilo) Sync(ctx context.Context, req modules.DomainRequest) (modules.SyncResult, error) {
	info, err := n.domainInfo(ctx, req)
	if err != nil {
		return modules.SyncResult{Error: err.Error()}, err
	}
	res := modules.SyncResult{Active: strings.EqualFold(info.Status, "Active")}
	if t, parseErr := time.Parse("2006-01-02", info.Expires); parseErr == nil {
		res.ExpiryDate = &t
		res.Expired = t.Before(time.Now())
	}
	return res, nil
}

// TransferSync polls the progress of an inbound transfer.
func (n *NameSilo) TransferSync(ctx context.Context, req modules.DomainRequest) (modules.TransferStatus, error) {
	var out struct {
		XMLName xml.Name `xml:"reply"`
		Status  string   `xml:"status"`
		Message string   `xml:"message"`
	}
	if err := n.call(ctx, req.Config, "checkTransferStatus",
		url.Values{"domain": {FullDomain(req)}}, &out); err != nil {
		return modules.TransferStatus{}, err
	}
	s := strings.ToLower(out.Status)
	return modules.TransferStatus{
		Completed: strings.Contains(s, "complete") || strings.Contains(s, "success"),
		Failed:    strings.Contains(s, "fail") || strings.Contains(s, "cancel") || strings.Contains(s, "reject"),
		Reason:    firstNonBlank(out.Message, out.Status),
	}, nil
}

// GetDNS reads the domain's DNS records.
func (n *NameSilo) GetDNS(ctx context.Context, req modules.DomainRequest) ([]modules.DNSEntry, error) {
	var out struct {
		XMLName xml.Name `xml:"reply"`
		Records []struct {
			RecordID string `xml:"record_id"`
			Type     string `xml:"type"`
			Host     string `xml:"host"`
			Value    string `xml:"value"`
			TTL      string `xml:"ttl"`
			Distance string `xml:"distance"`
		} `xml:"resource_record"`
	}
	if err := n.call(ctx, req.Config, "dnsListRecords",
		url.Values{"domain": {FullDomain(req)}}, &out); err != nil {
		return nil, err
	}
	entries := make([]modules.DNSEntry, 0, len(out.Records))
	for _, r := range out.Records {
		ttl, _ := strconv.Atoi(r.TTL)
		pri, _ := strconv.Atoi(r.Distance)
		entries = append(entries, modules.DNSEntry{
			ID: r.RecordID, Host: r.Host, Type: r.Type,
			Address: r.Value, TTL: ttl, Priority: pri,
		})
	}
	return entries, nil
}

// SaveDNS replaces the domain's DNS records. NameSilo has no bulk write, so
// existing records are removed and the new set is added one by one.
func (n *NameSilo) SaveDNS(ctx context.Context, req modules.DomainRequest, records []modules.DNSEntry) error {
	existing, err := n.GetDNS(ctx, req)
	if err != nil {
		return err
	}
	for _, r := range existing {
		if r.ID == "" {
			continue
		}
		_ = n.call(ctx, req.Config, "dnsDeleteRecord",
			url.Values{"domain": {FullDomain(req)}, "rrid": {r.ID}}, nil)
	}
	for _, r := range records {
		params := url.Values{
			"domain":  {FullDomain(req)},
			"rrtype":  {strings.ToUpper(r.Type)},
			"rrhost":  {strings.TrimPrefix(r.Host, "@")},
			"rrvalue": {r.Address},
			"rrttl":   {strconv.Itoa(maxInt(r.TTL, 3600))},
		}
		if strings.EqualFold(r.Type, "MX") {
			params.Set("rrdistance", strconv.Itoa(r.Priority))
		}
		if err := n.call(ctx, req.Config, "dnsAddRecord", params, nil); err != nil {
			return err
		}
	}
	return nil
}

// SetIDProtect toggles WHOIS privacy protection.
func (n *NameSilo) SetIDProtect(ctx context.Context, req modules.DomainRequest, enabled bool) error {
	op := "removePrivacy"
	if enabled {
		op = "addPrivacy"
	}
	return n.call(ctx, req.Config, op, url.Values{"domain": {FullDomain(req)}}, nil)
}

// nsLabel reduces ns1.example.com to ns1: NameSilo wants the host label only.
func nsLabel(host string, req modules.DomainRequest) string {
	return strings.TrimSuffix(strings.TrimSuffix(strings.ToLower(host), "."+FullDomain(req)), ".")
}

// RegisterNameserver creates a glue record.
func (n *NameSilo) RegisterNameserver(ctx context.Context, req modules.DomainRequest, host, ip string) error {
	return n.call(ctx, req.Config, "addRegisteredNameServer", url.Values{
		"domain": {FullDomain(req)}, "new_host": {nsLabel(host, req)}, "ip1": {ip},
	}, nil)
}

// ModifyNameserver changes the address of a glue record.
func (n *NameSilo) ModifyNameserver(ctx context.Context, req modules.DomainRequest, host, oldIP, newIP string) error {
	label := nsLabel(host, req)
	return n.call(ctx, req.Config, "modifyRegisteredNameServer", url.Values{
		"domain": {FullDomain(req)}, "current_host": {label}, "new_host": {label}, "ip1": {newIP},
	}, nil)
}

// DeleteNameserver removes a glue record.
func (n *NameSilo) DeleteNameserver(ctx context.Context, req modules.DomainRequest, host string) error {
	return n.call(ctx, req.Config, "deleteRegisteredNameServer", url.Values{
		"domain": {FullDomain(req)}, "current_host": {nsLabel(host, req)},
	}, nil)
}

// GetEmailForwarding lists the mailbox forwards NameSilo holds for the domain.
func (n *NameSilo) GetEmailForwarding(ctx context.Context, req modules.DomainRequest) ([]modules.MailForward, error) {
	var out struct {
		Reply struct {
			Addresses []struct {
				Email      string   `xml:"email"`
				ForwardsTo []string `xml:"forwards_to"`
			} `xml:"addresses"`
		} `xml:"reply"`
	}
	if err := n.call(ctx, req.Config, "listEmailForwards",
		url.Values{"domain": {FullDomain(req)}}, &out); err != nil {
		return nil, err
	}
	domain := FullDomain(req)
	forwards := make([]modules.MailForward, 0, len(out.Reply.Addresses))
	for _, address := range out.Reply.Addresses {
		prefix := strings.TrimSuffix(strings.ToLower(address.Email), "@"+domain)
		for _, target := range address.ForwardsTo {
			if target = strings.TrimSpace(target); target != "" {
				forwards = append(forwards, modules.MailForward{Prefix: prefix, ForwardTo: target})
			}
		}
	}
	return forwards, nil
}

// SaveEmailForwarding replaces the forwards: NameSilo has no bulk call, so the
// current set is removed and the new one added.
func (n *NameSilo) SaveEmailForwarding(ctx context.Context, req modules.DomainRequest, forwards []modules.MailForward) error {
	current, err := n.GetEmailForwarding(ctx, req)
	if err != nil {
		return err
	}
	domain := FullDomain(req)
	seen := map[string]bool{}
	for _, existing := range current {
		if seen[existing.Prefix] {
			continue
		}
		seen[existing.Prefix] = true
		if err := n.call(ctx, req.Config, "deleteEmailForward",
			url.Values{"domain": {domain}, "email": {existing.Prefix}}, nil); err != nil {
			return err
		}
	}
	// NameSilo allows several targets per address; group them so one call
	// carries them all.
	targets := map[string][]string{}
	order := []string{}
	for _, forward := range forwards {
		if _, ok := targets[forward.Prefix]; !ok {
			order = append(order, forward.Prefix)
		}
		targets[forward.Prefix] = append(targets[forward.Prefix], forward.ForwardTo)
	}
	for _, prefix := range order {
		params := url.Values{"domain": {domain}, "email": {prefix}}
		for i, target := range targets[prefix] {
			params.Set("forward"+strconv.Itoa(i+1), target)
		}
		if err := n.call(ctx, req.Config, "addEmailForward", params, nil); err != nil {
			return err
		}
	}
	return nil
}

func boolDigit(b bool) string {
	if b {
		return "1"
	}
	return "0"
}
