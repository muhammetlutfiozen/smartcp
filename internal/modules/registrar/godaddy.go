package registrar

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/smartcp/smartcp/internal/modules"
)

func init() { modules.RegisterRegistrar(&GoDaddy{}) }

// GoDaddy drives the GoDaddy reseller REST API v1.
type GoDaddy struct{ Base }

// Meta describes the module to the admin UI.
func (g *GoDaddy) Meta() modules.Meta {
	return modules.Meta{
		Name:            "godaddy",
		DisplayName:     "GoDaddy",
		Kind:            modules.KindRegistrar,
		Version:         "1.0.0",
		Author:          "Smart CP",
		Description:     "GoDaddy API üzerinden alan adı kaydı, yenileme, DNS ve kilit yönetimi.",
		WHMCSEquivalent: []string{"godaddy"},
		Capabilities: []string{
			modules.CapAvailability, modules.CapRegister, modules.CapTransfer, modules.CapRenew,
			modules.CapNameservers, modules.CapContacts, modules.CapLock, modules.CapDNS,
			modules.CapIDProtect, modules.CapSync,
		},
		Fields: []modules.Field{
			{Name: "api_key", Label: "API Key", Type: modules.FieldText, Required: true},
			{Name: "api_secret", Label: "API Secret", Type: modules.FieldPassword, Required: true, Sensitive: true},
			{Name: "shopper_id", Label: "Shopper ID", Type: modules.FieldText,
				Description: "Bayi hesaplarında alt müşteri kimliği (opsiyonel)."},
			{Name: "sandbox", Label: "OTE (Test) Ortamı", Type: modules.FieldCheckbox},
		},
	}
}

func (g *GoDaddy) base(cfg modules.RegistrarConfig) string {
	if cfg.Params.Bool("sandbox") || cfg.TestMode {
		return "https://api.ote-godaddy.com"
	}
	return "https://api.godaddy.com"
}

func (g *GoDaddy) call(ctx context.Context, cfg modules.RegistrarConfig, method, path string, query url.Values, body any, out any) error {
	if err := cfg.Params.Require("api_key", "api_secret"); err != nil {
		return err
	}
	headers := map[string]string{
		"Authorization": "sso-key " + cfg.Params.Str("api_key") + ":" + cfg.Params.Str("api_secret"),
		"Content-Type":  "application/json",
	}
	if shopper := cfg.Params.Str("shopper_id"); shopper != "" {
		headers["X-Shopper-Id"] = shopper
	}

	cl := modules.NewClient("godaddy", 60*time.Second)
	cl.Action = path
	cl.Redact = []string{cfg.Params.Str("api_secret")}

	resp, err := cl.Do(ctx, modules.Request{
		Method: method, URL: g.base(cfg) + path, Query: query,
		Headers: headers, JSON: body, Action: path,
	})
	if err != nil {
		return err
	}
	if !resp.OK() {
		var apiErr struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}
		_ = resp.JSON(&apiErr)
		return &modules.RemoteError{Module: "godaddy", Action: path, Status: resp.Status,
			Code: apiErr.Code, Message: firstNonBlank(apiErr.Message, strings.TrimSpace(resp.Text()))}
	}
	if out == nil || len(resp.Body) == 0 {
		return nil
	}
	return resp.JSON(out)
}

// gdContact renders a Smart CP contact into GoDaddy's nested shape.
func gdContact(c modules.DomainContact) map[string]any {
	return map[string]any{
		"nameFirst":    c.FirstName,
		"nameLast":     c.LastName,
		"organization": c.Company,
		"email":        c.Email,
		"phone":        SplitPhone(c.Phone, c.Country),
		"addressMailing": map[string]any{
			"address1":   c.Address1,
			"address2":   c.Address2,
			"city":       c.City,
			"state":      firstNonBlank(c.State, c.City),
			"postalCode": c.PostCode,
			"country":    c.Country,
		},
	}
}

// TestConnection verifies the API credentials.
func (g *GoDaddy) TestConnection(ctx context.Context, cfg modules.RegistrarConfig) error {
	var out []map[string]any
	return g.call(ctx, cfg, "GET", "/v1/domains", url.Values{"limit": {"1"}}, nil, &out)
}

// CheckAvailability performs a bulk availability lookup.
func (g *GoDaddy) CheckAvailability(ctx context.Context, cfg modules.RegistrarConfig, sld string, tlds []string) ([]modules.Availability, error) {
	names := make([]string, 0, len(tlds))
	for _, t := range trimDots(tlds) {
		names = append(names, sld+"."+t)
	}

	var out struct {
		Domains []struct {
			Domain     string `json:"domain"`
			Available  bool   `json:"available"`
			Price      int64  `json:"price"`
			Currency   string `json:"currency"`
			Definitive bool   `json:"definitive"`
		} `json:"domains"`
		Errors []struct {
			Domain  string `json:"domain"`
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := g.call(ctx, cfg, "POST", "/v1/domains/available",
		url.Values{"checkType": {"FAST"}}, names, &out); err != nil {
		return nil, err
	}

	results := make([]modules.Availability, 0, len(out.Domains))
	for _, d := range out.Domains {
		s, t := SplitDomain(d.Domain)
		results = append(results, modules.Availability{
			Domain: d.Domain, SLD: s, TLD: t, Available: d.Available,
		})
	}
	for _, e := range out.Errors {
		s, t := SplitDomain(e.Domain)
		results = append(results, modules.Availability{
			Domain: e.Domain, SLD: s, TLD: t, Available: false, Reason: e.Message,
		})
	}
	return results, nil
}

// Register registers a new domain.
func (g *GoDaddy) Register(ctx context.Context, req modules.DomainRequest) (modules.DomainResult, error) {
	body := map[string]any{
		"domain":            FullDomain(req),
		"period":            maxInt(req.Years, 1),
		"privacy":           req.IDProtection,
		"renewAuto":         true,
		"contactRegistrant": gdContact(req.Contacts.Registrant),
		"contactAdmin":      gdContact(req.Contacts.Admin),
		"contactTech":       gdContact(req.Contacts.Tech),
		"contactBilling":    gdContact(req.Contacts.Billing),
		"consent": map[string]any{
			// GoDaddy requires an explicit record of registrant agreement.
			"agreementKeys": []string{"DNRA"},
			"agreedBy":      firstNonBlank(req.AdditionalFields["client_ip"], "127.0.0.1"),
			"agreedAt":      time.Now().UTC().Format(time.RFC3339),
		},
	}
	if ns := CompactNameservers(req.Nameservers); len(ns) > 0 {
		body["nameServers"] = ns
	}

	var out struct {
		OrderID  int64  `json:"orderId"`
		Currency string `json:"currency"`
		Total    int64  `json:"total"`
	}
	if err := g.call(ctx, req.Config, "POST", "/v1/domains/purchase", nil, body, &out); err != nil {
		return modules.DomainResult{}, err
	}
	return modules.DomainResult{Success: true, OrderID: strconv.FormatInt(out.OrderID, 10),
		Message: "Alan adı GoDaddy üzerinde kaydedildi"}, nil
}

// Transfer submits an inbound transfer request.
func (g *GoDaddy) Transfer(ctx context.Context, req modules.DomainRequest) (modules.DomainResult, error) {
	body := map[string]any{
		"authCode":          req.EPPCode,
		"period":            maxInt(req.Years, 1),
		"privacy":           req.IDProtection,
		"renewAuto":         true,
		"contactRegistrant": gdContact(req.Contacts.Registrant),
		"contactAdmin":      gdContact(req.Contacts.Admin),
		"contactTech":       gdContact(req.Contacts.Tech),
		"contactBilling":    gdContact(req.Contacts.Billing),
		"consent": map[string]any{
			"agreementKeys": []string{"DNRA"},
			"agreedBy":      firstNonBlank(req.AdditionalFields["client_ip"], "127.0.0.1"),
			"agreedAt":      time.Now().UTC().Format(time.RFC3339),
		},
	}
	var out struct {
		OrderID int64 `json:"orderId"`
	}
	if err := g.call(ctx, req.Config, "POST",
		"/v1/domains/"+FullDomain(req)+"/transfer", nil, body, &out); err != nil {
		return modules.DomainResult{}, err
	}
	return modules.DomainResult{Success: true, Pending: true,
		OrderID: strconv.FormatInt(out.OrderID, 10), Message: "Transfer talebi oluşturuldu"}, nil
}

// Renew extends a domain's registration.
func (g *GoDaddy) Renew(ctx context.Context, req modules.DomainRequest) (modules.DomainResult, error) {
	var out struct {
		OrderID int64 `json:"orderId"`
	}
	if err := g.call(ctx, req.Config, "POST", "/v1/domains/"+FullDomain(req)+"/renew",
		nil, map[string]any{"period": maxInt(req.Years, 1)}, &out); err != nil {
		return modules.DomainResult{}, err
	}
	return modules.DomainResult{Success: true, OrderID: strconv.FormatInt(out.OrderID, 10),
		Message: "Alan adı yenilendi"}, nil
}

// gdDomain is the subset of the domain detail response Smart CP consumes.
type gdDomain struct {
	Domain            string       `json:"domain"`
	Status            string       `json:"status"`
	Expires           string       `json:"expires"`
	Locked            bool         `json:"locked"`
	Privacy           bool         `json:"privacy"`
	NameServers       []string     `json:"nameServers"`
	RenewAuto         bool         `json:"renewAuto"`
	TransferProtected bool         `json:"transferProtected"`
	ContactRegistrant gdContactOut `json:"contactRegistrant"`
	ContactAdmin      gdContactOut `json:"contactAdmin"`
	ContactTech       gdContactOut `json:"contactTech"`
	ContactBilling    gdContactOut `json:"contactBilling"`
}

type gdContactOut struct {
	NameFirst      string `json:"nameFirst"`
	NameLast       string `json:"nameLast"`
	Organization   string `json:"organization"`
	Email          string `json:"email"`
	Phone          string `json:"phone"`
	AddressMailing struct {
		Address1   string `json:"address1"`
		Address2   string `json:"address2"`
		City       string `json:"city"`
		State      string `json:"state"`
		PostalCode string `json:"postalCode"`
		Country    string `json:"country"`
	} `json:"addressMailing"`
}

func (c gdContactOut) toContact() modules.DomainContact {
	return modules.DomainContact{
		FirstName: c.NameFirst, LastName: c.NameLast, Company: c.Organization,
		Email: c.Email, Phone: c.Phone,
		Address1: c.AddressMailing.Address1, Address2: c.AddressMailing.Address2,
		City: c.AddressMailing.City, State: c.AddressMailing.State,
		PostCode: c.AddressMailing.PostalCode, Country: c.AddressMailing.Country,
	}
}

func (g *GoDaddy) get(ctx context.Context, req modules.DomainRequest) (gdDomain, error) {
	var out gdDomain
	err := g.call(ctx, req.Config, "GET", "/v1/domains/"+FullDomain(req), nil, nil, &out)
	return out, err
}

// GetNameservers reads the delegated nameservers.
func (g *GoDaddy) GetNameservers(ctx context.Context, req modules.DomainRequest) ([]string, error) {
	d, err := g.get(ctx, req)
	if err != nil {
		return nil, err
	}
	return CompactNameservers(d.NameServers), nil
}

// SaveNameservers delegates the domain to a new set of nameservers.
func (g *GoDaddy) SaveNameservers(ctx context.Context, req modules.DomainRequest) error {
	return g.call(ctx, req.Config, "PATCH", "/v1/domains/"+FullDomain(req), nil,
		map[string]any{"nameServers": CompactNameservers(req.Nameservers)}, nil)
}

// GetContacts reads the four registrar contact roles.
func (g *GoDaddy) GetContacts(ctx context.Context, req modules.DomainRequest) (modules.ContactSet, error) {
	d, err := g.get(ctx, req)
	if err != nil {
		return modules.ContactSet{}, err
	}
	return modules.ContactSet{
		Registrant: d.ContactRegistrant.toContact(),
		Admin:      d.ContactAdmin.toContact(),
		Tech:       d.ContactTech.toContact(),
		Billing:    d.ContactBilling.toContact(),
	}, nil
}

// SaveContacts writes the four registrar contact roles.
func (g *GoDaddy) SaveContacts(ctx context.Context, req modules.DomainRequest) error {
	return g.call(ctx, req.Config, "PATCH", "/v1/domains/"+FullDomain(req)+"/contacts", nil,
		map[string]any{
			"contactRegistrant": gdContact(req.Contacts.Registrant),
			"contactAdmin":      gdContact(req.Contacts.Admin),
			"contactTech":       gdContact(req.Contacts.Tech),
			"contactBilling":    gdContact(req.Contacts.Billing),
		}, nil)
}

// GetLock reports the registrar lock state.
func (g *GoDaddy) GetLock(ctx context.Context, req modules.DomainRequest) (bool, error) {
	d, err := g.get(ctx, req)
	if err != nil {
		return false, err
	}
	return d.Locked, nil
}

// SetLock toggles the registrar lock.
func (g *GoDaddy) SetLock(ctx context.Context, req modules.DomainRequest, locked bool) error {
	return g.call(ctx, req.Config, "PATCH", "/v1/domains/"+FullDomain(req), nil,
		map[string]any{"locked": locked}, nil)
}

// Sync reads the registrar's authoritative expiry date and status.
func (g *GoDaddy) Sync(ctx context.Context, req modules.DomainRequest) (modules.SyncResult, error) {
	d, err := g.get(ctx, req)
	if err != nil {
		return modules.SyncResult{Error: err.Error()}, err
	}
	res := modules.SyncResult{Active: strings.EqualFold(d.Status, "ACTIVE")}
	if t, parseErr := time.Parse(time.RFC3339, d.Expires); parseErr == nil {
		res.ExpiryDate = &t
		res.Expired = t.Before(time.Now())
	}
	switch strings.ToUpper(d.Status) {
	case "EXPIRED":
		res.Expired, res.Active = true, false
	case "TRANSFERRED_OUT", "TRANSFERRED":
		res.TransferredAway = true
	}
	return res, nil
}

// TransferSync polls the progress of an inbound transfer.
func (g *GoDaddy) TransferSync(ctx context.Context, req modules.DomainRequest) (modules.TransferStatus, error) {
	d, err := g.get(ctx, req)
	if err != nil {
		// A pending transfer is not yet visible under the reseller account.
		if re, ok := err.(*modules.RemoteError); ok && re.Status == 404 {
			return modules.TransferStatus{Reason: "Transfer sürüyor"}, nil
		}
		return modules.TransferStatus{}, err
	}
	status := strings.ToUpper(d.Status)
	out := modules.TransferStatus{
		Completed: status == "ACTIVE",
		Failed:    strings.Contains(status, "CANCEL") || strings.Contains(status, "FAILED"),
		Reason:    d.Status,
	}
	if t, parseErr := time.Parse(time.RFC3339, d.Expires); parseErr == nil {
		out.ExpiryDate = &t
	}
	return out, nil
}

// GetDNS reads the domain's DNS records.
func (g *GoDaddy) GetDNS(ctx context.Context, req modules.DomainRequest) ([]modules.DNSEntry, error) {
	var out []struct {
		Type     string `json:"type"`
		Name     string `json:"name"`
		Data     string `json:"data"`
		TTL      int    `json:"ttl"`
		Priority int    `json:"priority"`
	}
	if err := g.call(ctx, req.Config, "GET",
		"/v1/domains/"+FullDomain(req)+"/records", nil, nil, &out); err != nil {
		return nil, err
	}
	entries := make([]modules.DNSEntry, 0, len(out))
	for _, r := range out {
		entries = append(entries, modules.DNSEntry{
			Host: r.Name, Type: r.Type, Address: r.Data, TTL: r.TTL, Priority: r.Priority,
		})
	}
	return entries, nil
}

// SaveDNS replaces the domain's DNS records.
func (g *GoDaddy) SaveDNS(ctx context.Context, req modules.DomainRequest, records []modules.DNSEntry) error {
	body := make([]map[string]any, 0, len(records))
	for _, r := range records {
		rec := map[string]any{
			"type": strings.ToUpper(r.Type),
			"name": defaultHost(r.Host),
			"data": r.Address,
			"ttl":  maxInt(r.TTL, 600),
		}
		if strings.EqualFold(r.Type, "MX") || strings.EqualFold(r.Type, "SRV") {
			rec["priority"] = r.Priority
		}
		body = append(body, rec)
	}
	return g.call(ctx, req.Config, "PUT",
		"/v1/domains/"+FullDomain(req)+"/records", nil, body, nil)
}

// SetIDProtect toggles WHOIS privacy. GoDaddy sells privacy as a separate
// product, so disabling it requires the purchase to be cancelled in their panel.
func (g *GoDaddy) SetIDProtect(ctx context.Context, req modules.DomainRequest, enabled bool) error {
	if !enabled {
		return fmt.Errorf("%w: GoDaddy gizlilik korumasının kapatılması panel üzerinden yapılmalıdır", modules.ErrNotSupported)
	}
	return g.call(ctx, req.Config, "POST", "/v1/domains/"+FullDomain(req)+"/privacy/purchase", nil,
		map[string]any{
			"consent": map[string]any{
				"agreementKeys": []string{"DNPA"},
				"agreedBy":      firstNonBlank(req.AdditionalFields["client_ip"], "127.0.0.1"),
				"agreedAt":      time.Now().UTC().Format(time.RFC3339),
			},
		}, nil)
}
