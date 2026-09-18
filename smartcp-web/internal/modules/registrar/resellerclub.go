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

func init() { modules.RegisterRegistrar(&ResellerClub{}) }

// ResellerClub drives the ResellerClub / LogicBoxes HTTP API, which also
// powers Net4, ZNet and other LogicBoxes resellers.
type ResellerClub struct{ Base }

// Meta describes the module to the admin UI.
func (r *ResellerClub) Meta() modules.Meta {
	return modules.Meta{
		Name:            "resellerclub",
		DisplayName:     "ResellerClub (LogicBoxes)",
		Kind:            modules.KindRegistrar,
		Version:         "1.0.0",
		Author:          "Smart CP",
		Description:     "ResellerClub ve LogicBoxes tabanlı bayilikler üzerinden alan adı yönetimi.",
		WHMCSEquivalent: []string{"resellerclub", "logicboxes", "netearthone", "resellercamp"},
		Capabilities: []string{
			modules.CapAvailability, modules.CapRegister, modules.CapTransfer, modules.CapRenew,
			modules.CapNameservers, modules.CapContacts, modules.CapEPP, modules.CapLock,
			modules.CapIDProtect, modules.CapSync, modules.CapTLDPricing, modules.CapChildNS,
		},
		Fields: []modules.Field{
			{Name: "auth_userid", Label: "Reseller ID", Type: modules.FieldText, Required: true},
			{Name: "api_key", Label: "API Anahtarı", Type: modules.FieldPassword, Required: true, Sensitive: true},
			{Name: "customer_id", Label: "Varsayılan Müşteri ID", Type: modules.FieldText,
				Description: "Alan adlarının atanacağı LogicBoxes müşteri kimliği."},
			{Name: "endpoint", Label: "API Adresi", Type: modules.FieldText,
				Default: "https://httpapi.com", Description: "Farklı bir LogicBoxes bayiliği için değiştirin."},
			{Name: "sandbox", Label: "Test Ortamı", Type: modules.FieldCheckbox},
		},
	}
}

func (r *ResellerClub) base(cfg modules.RegistrarConfig) string {
	if cfg.Params.Bool("sandbox") || cfg.TestMode {
		return "https://test.httpapi.com"
	}
	return strings.TrimRight(cfg.Params.StrOr("endpoint", "https://httpapi.com"), "/")
}

func (r *ResellerClub) call(ctx context.Context, cfg modules.RegistrarConfig, method, path string, params url.Values, out any) error {
	if err := cfg.Params.Require("auth_userid", "api_key"); err != nil {
		return err
	}
	if params == nil {
		params = url.Values{}
	}
	params.Set("auth-userid", cfg.Params.Str("auth_userid"))
	params.Set("api-key", cfg.Params.Str("api_key"))

	cl := modules.NewClient("resellerclub", 60*time.Second)
	cl.Action = path
	cl.Redact = []string{cfg.Params.Str("api_key")}

	req := modules.Request{Method: method, URL: r.base(cfg) + path, Action: path}
	if method == "GET" {
		req.Query = params
	} else {
		req.Form = params
	}

	resp, err := cl.Do(ctx, req)
	if err != nil {
		return err
	}

	// LogicBoxes signals failures with a JSON object carrying status=ERROR,
	// often still under HTTP 200.
	var probe struct {
		Status  string `json:"status"`
		Message string `json:"message"`
	}
	_ = resp.JSON(&probe)
	if strings.EqualFold(probe.Status, "ERROR") || strings.EqualFold(probe.Status, "Failed") {
		return &modules.RemoteError{Module: "resellerclub", Action: path,
			Message: firstNonBlank(probe.Message, "işlem başarısız")}
	}
	if !resp.OK() {
		return &modules.RemoteError{Module: "resellerclub", Action: path,
			Status: resp.Status, Message: strings.TrimSpace(resp.Text())}
	}
	if out == nil {
		return nil
	}
	return resp.JSON(out)
}

// TestConnection verifies the reseller credentials.
func (r *ResellerClub) TestConnection(ctx context.Context, cfg modules.RegistrarConfig) error {
	var out map[string]any
	return r.call(ctx, cfg, "GET", "/api/domains/available.json",
		url.Values{"domain-name": {"smartcp-baglanti-testi"}, "tlds": {"com"}}, &out)
}

// CheckAvailability performs a bulk availability lookup.
func (r *ResellerClub) CheckAvailability(ctx context.Context, cfg modules.RegistrarConfig, sld string, tlds []string) ([]modules.Availability, error) {
	params := url.Values{"domain-name": {sld}}
	for _, t := range trimDots(tlds) {
		params.Add("tlds", t)
	}

	var out map[string]struct {
		Status   string `json:"status"`
		ClassKey string `json:"classkey"`
	}
	if err := r.call(ctx, cfg, "GET", "/api/domains/available.json", params, &out); err != nil {
		return nil, err
	}

	results := make([]modules.Availability, 0, len(out))
	for domain, v := range out {
		s, t := SplitDomain(domain)
		results = append(results, modules.Availability{
			Domain:    domain,
			SLD:       s,
			TLD:       t,
			Available: strings.EqualFold(v.Status, "available"),
			Premium:   strings.Contains(strings.ToLower(v.ClassKey), "premium"),
			Reason:    v.Status,
		})
	}
	return results, nil
}

// orderID resolves a domain name to its LogicBoxes order id.
func (r *ResellerClub) orderID(ctx context.Context, cfg modules.RegistrarConfig, domain string) (string, error) {
	var raw any
	if err := r.call(ctx, cfg, "GET", "/api/domains/orderid.json",
		url.Values{"domain-name": {domain}}, &raw); err != nil {
		return "", err
	}
	switch v := raw.(type) {
	case float64:
		return strconv.FormatInt(int64(v), 10), nil
	case string:
		return v, nil
	}
	return "", modules.Remote("resellerclub", "orderid", "sipariş kimliği bulunamadı: "+domain)
}

// contactIDs creates or reuses the four LogicBoxes contact records a domain
// needs. LogicBoxes models contacts as first class objects, unlike the flat
// contact parameters most registrars use.
func (r *ResellerClub) contactIDs(ctx context.Context, req modules.DomainRequest) (string, error) {
	cfg := req.Config
	customerID := cfg.Params.Str("customer_id")
	if customerID == "" {
		return "", fmt.Errorf("%w: LogicBoxes müşteri kimliği (customer_id) tanımlı değil", modules.ErrNotConfigured)
	}
	c := req.Contacts.Registrant

	params := url.Values{
		"name":           {strings.TrimSpace(c.FirstName + " " + c.LastName)},
		"company":        {firstNonBlank(c.Company, "N/A")},
		"email":          {c.Email},
		"address-line-1": {c.Address1},
		"city":           {c.City},
		"country":        {c.Country},
		"zipcode":        {c.PostCode},
		"phone-cc":       {phoneCC(c.Phone, c.Country)},
		"phone":          {phoneNumber(c.Phone, c.Country)},
		"customer-id":    {customerID},
		"type":           {"Contact"},
	}
	if c.State != "" {
		params.Set("state", c.State)
	}
	if c.Address2 != "" {
		params.Set("address-line-2", c.Address2)
	}

	var raw any
	if err := r.call(ctx, cfg, "POST", "/api/contacts/add.json", params, &raw); err != nil {
		return "", err
	}
	switch v := raw.(type) {
	case float64:
		return strconv.FormatInt(int64(v), 10), nil
	case string:
		return v, nil
	}
	return "", modules.Remote("resellerclub", "contacts/add", "iletişim kaydı oluşturulamadı")
}

// Register registers a new domain.
func (r *ResellerClub) Register(ctx context.Context, req modules.DomainRequest) (modules.DomainResult, error) {
	contactID, err := r.contactIDs(ctx, req)
	if err != nil {
		return modules.DomainResult{}, err
	}

	params := url.Values{
		"domain-name":        {FullDomain(req)},
		"years":              {strconv.Itoa(maxInt(req.Years, 1))},
		"customer-id":        {req.Config.Params.Str("customer_id")},
		"reg-contact-id":     {contactID},
		"admin-contact-id":   {contactID},
		"tech-contact-id":    {contactID},
		"billing-contact-id": {contactID},
		"invoice-option":     {"NoInvoice"},
		"protect-privacy":    {strconv.FormatBool(req.IDProtection)},
	}
	for _, ns := range PadNameservers(CompactNameservers(req.Nameservers), 2) {
		if ns != "" {
			params.Add("ns", ns)
		}
	}

	var out struct {
		EntityID     any    `json:"entityid"`
		Status       string `json:"status"`
		ActionStatus string `json:"actionstatus"`
		Description  string `json:"description"`
	}
	if err := r.call(ctx, req.Config, "POST", "/api/domains/register.json", params, &out); err != nil {
		return modules.DomainResult{}, err
	}
	return modules.DomainResult{
		Success: !strings.EqualFold(out.ActionStatus, "Failed"),
		OrderID: fmt.Sprint(out.EntityID),
		Message: firstNonBlank(out.Description, "Alan adı kaydedildi"),
	}, nil
}

// Transfer submits an inbound transfer request.
func (r *ResellerClub) Transfer(ctx context.Context, req modules.DomainRequest) (modules.DomainResult, error) {
	contactID, err := r.contactIDs(ctx, req)
	if err != nil {
		return modules.DomainResult{}, err
	}

	params := url.Values{
		"domain-name":        {FullDomain(req)},
		"auth-code":          {req.EPPCode},
		"customer-id":        {req.Config.Params.Str("customer_id")},
		"reg-contact-id":     {contactID},
		"admin-contact-id":   {contactID},
		"tech-contact-id":    {contactID},
		"billing-contact-id": {contactID},
		"invoice-option":     {"NoInvoice"},
		"protect-privacy":    {strconv.FormatBool(req.IDProtection)},
	}
	for _, ns := range CompactNameservers(req.Nameservers) {
		params.Add("ns", ns)
	}

	var out struct {
		EntityID     any    `json:"entityid"`
		ActionStatus string `json:"actionstatus"`
		Description  string `json:"description"`
	}
	if err := r.call(ctx, req.Config, "POST", "/api/domains/transfer.json", params, &out); err != nil {
		return modules.DomainResult{}, err
	}
	return modules.DomainResult{
		Success: true, Pending: true,
		OrderID: fmt.Sprint(out.EntityID),
		Message: firstNonBlank(out.Description, "Transfer talebi oluşturuldu"),
	}, nil
}

// Renew extends a domain's registration.
func (r *ResellerClub) Renew(ctx context.Context, req modules.DomainRequest) (modules.DomainResult, error) {
	orderID, err := r.orderID(ctx, req.Config, FullDomain(req))
	if err != nil {
		return modules.DomainResult{}, err
	}
	details, err := r.details(ctx, req.Config, orderID)
	if err != nil {
		return modules.DomainResult{}, err
	}

	var out struct {
		ActionStatus string `json:"actionstatus"`
		Description  string `json:"description"`
	}
	if err := r.call(ctx, req.Config, "POST", "/api/domains/renew.json", url.Values{
		"order-id":       {orderID},
		"years":          {strconv.Itoa(maxInt(req.Years, 1))},
		"exp-date":       {details.EndTime},
		"invoice-option": {"NoInvoice"},
	}, &out); err != nil {
		return modules.DomainResult{}, err
	}
	return modules.DomainResult{Success: true, OrderID: orderID,
		Message: firstNonBlank(out.Description, "Alan adı yenilendi")}, nil
}

// rcDetails is the subset of the order details response Smart CP consumes.
type rcDetails struct {
	OrderID       any      `json:"orderid"`
	DomainName    string   `json:"domainname"`
	CurrentStatus string   `json:"currentstatus"`
	OrderStatus   []string `json:"orderstatus"`
	EndTime       string   `json:"endtime"`
	NS1           string   `json:"ns1"`
	NS2           string   `json:"ns2"`
	NS3           string   `json:"ns3"`
	NS4           string   `json:"ns4"`
	Privacy       any      `json:"isprivacyprotected"`
	DomSecret     string   `json:"domsecret"`
}

func (r *ResellerClub) details(ctx context.Context, cfg modules.RegistrarConfig, orderID string) (rcDetails, error) {
	var out rcDetails
	err := r.call(ctx, cfg, "GET", "/api/domains/details.json",
		url.Values{"order-id": {orderID}, "options": {"All"}}, &out)
	return out, err
}

// GetNameservers reads the delegated nameservers.
func (r *ResellerClub) GetNameservers(ctx context.Context, req modules.DomainRequest) ([]string, error) {
	orderID, err := r.orderID(ctx, req.Config, FullDomain(req))
	if err != nil {
		return nil, err
	}
	d, err := r.details(ctx, req.Config, orderID)
	if err != nil {
		return nil, err
	}
	return CompactNameservers([]string{d.NS1, d.NS2, d.NS3, d.NS4}), nil
}

// SaveNameservers delegates the domain to a new set of nameservers.
func (r *ResellerClub) SaveNameservers(ctx context.Context, req modules.DomainRequest) error {
	orderID, err := r.orderID(ctx, req.Config, FullDomain(req))
	if err != nil {
		return err
	}
	params := url.Values{"order-id": {orderID}}
	for _, ns := range CompactNameservers(req.Nameservers) {
		params.Add("ns", ns)
	}
	return r.call(ctx, req.Config, "POST", "/api/domains/modify-ns.json", params, nil)
}

// GetContacts reads the registrant contact.
func (r *ResellerClub) GetContacts(ctx context.Context, req modules.DomainRequest) (modules.ContactSet, error) {
	orderID, err := r.orderID(ctx, req.Config, FullDomain(req))
	if err != nil {
		return modules.ContactSet{}, err
	}
	var out struct {
		Registrant struct {
			Name    string `json:"name"`
			Company string `json:"company"`
			Email   string `json:"emailaddr"`
			Addr1   string `json:"address1"`
			Addr2   string `json:"address2"`
			City    string `json:"city"`
			State   string `json:"state"`
			Zip     string `json:"zip"`
			Country string `json:"country"`
			Tel     string `json:"telno"`
			TelCC   string `json:"telnocc"`
		} `json:"registrantcontact"`
	}
	if err := r.call(ctx, req.Config, "GET", "/api/domains/details.json",
		url.Values{"order-id": {orderID}, "options": {"ContactIds", "RegistrantContactDetails"}}, &out); err != nil {
		return modules.ContactSet{}, err
	}

	first, last, _ := strings.Cut(out.Registrant.Name, " ")
	c := modules.DomainContact{
		FirstName: first, LastName: last, Company: out.Registrant.Company,
		Email: out.Registrant.Email, Address1: out.Registrant.Addr1, Address2: out.Registrant.Addr2,
		City: out.Registrant.City, State: out.Registrant.State, PostCode: out.Registrant.Zip,
		Country: out.Registrant.Country, Phone: "+" + out.Registrant.TelCC + "." + out.Registrant.Tel,
	}
	return modules.ContactSet{Registrant: c, Admin: c, Tech: c, Billing: c}, nil
}

// SaveContacts replaces the domain's contact records.
func (r *ResellerClub) SaveContacts(ctx context.Context, req modules.DomainRequest) error {
	orderID, err := r.orderID(ctx, req.Config, FullDomain(req))
	if err != nil {
		return err
	}
	contactID, err := r.contactIDs(ctx, req)
	if err != nil {
		return err
	}
	return r.call(ctx, req.Config, "POST", "/api/domains/modify-contact.json", url.Values{
		"order-id":           {orderID},
		"reg-contact-id":     {contactID},
		"admin-contact-id":   {contactID},
		"tech-contact-id":    {contactID},
		"billing-contact-id": {contactID},
	}, nil)
}

// GetEPPCode retrieves the domain's authorisation code.
func (r *ResellerClub) GetEPPCode(ctx context.Context, req modules.DomainRequest) (string, error) {
	orderID, err := r.orderID(ctx, req.Config, FullDomain(req))
	if err != nil {
		return "", err
	}
	d, err := r.details(ctx, req.Config, orderID)
	if err != nil {
		return "", err
	}
	if d.DomSecret == "" {
		return "", modules.Remote("resellerclub", "details", "EPP kodu alınamadı")
	}
	return d.DomSecret, nil
}

// GetLock reports the registrar lock state.
func (r *ResellerClub) GetLock(ctx context.Context, req modules.DomainRequest) (bool, error) {
	orderID, err := r.orderID(ctx, req.Config, FullDomain(req))
	if err != nil {
		return false, err
	}
	d, err := r.details(ctx, req.Config, orderID)
	if err != nil {
		return false, err
	}
	for _, s := range d.OrderStatus {
		if strings.EqualFold(s, "resellerlock") || strings.EqualFold(s, "transferlock") {
			return true, nil
		}
	}
	return false, nil
}

// SetLock toggles the registrar lock.
// RegisterNameserver creates a child nameserver on the domain's order.
func (r *ResellerClub) RegisterNameserver(ctx context.Context, req modules.DomainRequest, host, ip string) error {
	orderID, err := r.orderID(ctx, req.Config, FullDomain(req))
	if err != nil {
		return err
	}
	return r.call(ctx, req.Config, "POST", "/api/domains/add-cns.json",
		url.Values{"order-id": {orderID}, "cns": {host}, "ip": {ip}}, nil)
}

// ModifyNameserver changes a child nameserver's address.
func (r *ResellerClub) ModifyNameserver(ctx context.Context, req modules.DomainRequest, host, oldIP, newIP string) error {
	orderID, err := r.orderID(ctx, req.Config, FullDomain(req))
	if err != nil {
		return err
	}
	return r.call(ctx, req.Config, "POST", "/api/domains/modify-cns-ip.json",
		url.Values{"order-id": {orderID}, "cns": {host}, "old-ip": {oldIP}, "new-ip": {newIP}}, nil)
}

// DeleteNameserver removes a child nameserver. ResellerClub deletes by
// address, so the current one is looked up first.
func (r *ResellerClub) DeleteNameserver(ctx context.Context, req modules.DomainRequest, host string) error {
	orderID, err := r.orderID(ctx, req.Config, FullDomain(req))
	if err != nil {
		return err
	}
	var details map[string]any
	if err := r.call(ctx, req.Config, "GET", "/api/domains/details.json",
		url.Values{"order-id": {orderID}, "options": {"NsDetails"}}, &details); err != nil {
		return err
	}
	ip := ""
	if cns, ok := details["cns"].(map[string]any); ok {
		if ips, ok := cns[host].([]any); ok && len(ips) > 0 {
			ip = fmt.Sprint(ips[0])
		}
	}
	if ip == "" {
		return modules.Remote("resellerclub", "delete-cns", "alt nameserver bulunamadı: "+host)
	}
	return r.call(ctx, req.Config, "POST", "/api/domains/delete-cns-ip.json",
		url.Values{"order-id": {orderID}, "cns": {host}, "ip": {ip}}, nil)
}

func (r *ResellerClub) SetLock(ctx context.Context, req modules.DomainRequest, locked bool) error {
	orderID, err := r.orderID(ctx, req.Config, FullDomain(req))
	if err != nil {
		return err
	}
	path := "/api/domains/enable-theft-protection.json"
	if !locked {
		path = "/api/domains/disable-theft-protection.json"
	}
	return r.call(ctx, req.Config, "POST", path, url.Values{"order-id": {orderID}}, nil)
}

// Sync reads the registrar's authoritative expiry date and status.
func (r *ResellerClub) Sync(ctx context.Context, req modules.DomainRequest) (modules.SyncResult, error) {
	orderID, err := r.orderID(ctx, req.Config, FullDomain(req))
	if err != nil {
		return modules.SyncResult{Error: err.Error()}, err
	}
	d, err := r.details(ctx, req.Config, orderID)
	if err != nil {
		return modules.SyncResult{Error: err.Error()}, err
	}

	res := modules.SyncResult{Active: strings.EqualFold(d.CurrentStatus, "Active")}
	if ts, convErr := strconv.ParseInt(d.EndTime, 10, 64); convErr == nil && ts > 0 {
		t := time.Unix(ts, 0).UTC()
		res.ExpiryDate = &t
		res.Expired = t.Before(time.Now())
	}
	if strings.EqualFold(d.CurrentStatus, "Expired") {
		res.Expired, res.Active = true, false
	}
	if strings.EqualFold(d.CurrentStatus, "Deleted") {
		res.TransferredAway = true
	}
	return res, nil
}

// TransferSync polls the progress of an inbound transfer.
func (r *ResellerClub) TransferSync(ctx context.Context, req modules.DomainRequest) (modules.TransferStatus, error) {
	orderID, err := r.orderID(ctx, req.Config, FullDomain(req))
	if err != nil {
		return modules.TransferStatus{}, err
	}
	d, err := r.details(ctx, req.Config, orderID)
	if err != nil {
		return modules.TransferStatus{}, err
	}
	status := strings.ToLower(d.CurrentStatus)
	out := modules.TransferStatus{
		Completed: status == "active",
		Failed:    strings.Contains(status, "fail") || strings.Contains(status, "cancel"),
		Reason:    d.CurrentStatus,
	}
	if ts, convErr := strconv.ParseInt(d.EndTime, 10, 64); convErr == nil && ts > 0 {
		t := time.Unix(ts, 0).UTC()
		out.ExpiryDate = &t
	}
	return out, nil
}

// SetIDProtect toggles WHOIS privacy protection.
func (r *ResellerClub) SetIDProtect(ctx context.Context, req modules.DomainRequest, enabled bool) error {
	orderID, err := r.orderID(ctx, req.Config, FullDomain(req))
	if err != nil {
		return err
	}
	return r.call(ctx, req.Config, "POST", "/api/domains/modify-privacy-protection.json", url.Values{
		"order-id":        {orderID},
		"protect-privacy": {strconv.FormatBool(enabled)},
		"reason":          {"Müşteri talebi"},
	}, nil)
}

// ImportTLDPricing pulls the reseller's cost price list.
func (r *ResellerClub) ImportTLDPricing(ctx context.Context, cfg modules.RegistrarConfig) ([]modules.TLDPricing, error) {
	var out map[string]map[string]map[string]string
	if err := r.call(ctx, cfg, "GET", "/api/products/reseller-price.json",
		url.Values{"reseller-id": {cfg.Params.Str("auth_userid")}}, &out); err != nil {
		return nil, err
	}

	var prices []modules.TLDPricing
	for product, actions := range out {
		ext := logicBoxesTLD(product)
		if ext == "" {
			continue
		}
		p := modules.TLDPricing{Extension: ext, Currency: "USD", Years: 1}
		p.Register = firstYearPrice(actions["addnewdomain"])
		p.Renew = firstYearPrice(actions["renewdomain"])
		p.Transfer = firstYearPrice(actions["addtransferdomain"])
		p.Redemption = firstYearPrice(actions["restoredomain"])
		if p.Register > 0 || p.Renew > 0 {
			prices = append(prices, p)
		}
	}
	return prices, nil
}

func firstYearPrice(m map[string]string) float64 {
	if m == nil {
		return 0
	}
	if v, ok := m["1"]; ok {
		f, _ := strconv.ParseFloat(v, 64)
		return f
	}
	for _, v := range m {
		f, _ := strconv.ParseFloat(v, 64)
		return f
	}
	return 0
}

// logicBoxesTLD maps LogicBoxes product keys onto extensions.
func logicBoxesTLD(product string) string {
	known := map[string]string{
		"domcno": ".com", "dotnet": ".net", "domorg": ".org", "dotinfo": ".info",
		"dotbiz": ".biz", "dotco": ".co", "dotme": ".me", "dotmobi": ".mobi",
		"dotus": ".us", "dottv": ".tv", "dotcc": ".cc", "dotasia": ".asia",
		"dotxyz": ".xyz", "dotonline": ".online", "dotsite": ".site",
		"dotstore": ".store", "dottech": ".tech", "dotdev": ".dev",
		"dotcomtr": ".com.tr", "dotnl": ".nl", "dotde": ".de", "dotuk": ".uk",
	}
	if v, ok := known[strings.ToLower(product)]; ok {
		return v
	}
	if strings.HasPrefix(product, "dot") {
		return "." + strings.TrimPrefix(product, "dot")
	}
	return ""
}

func firstNonBlank(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func phoneCC(phone, country string) string {
	full := SplitPhone(phone, country)
	full = strings.TrimPrefix(full, "+")
	cc, _, _ := strings.Cut(full, ".")
	return cc
}

func phoneNumber(phone, country string) string {
	full := SplitPhone(phone, country)
	_, num, _ := strings.Cut(full, ".")
	return num
}
