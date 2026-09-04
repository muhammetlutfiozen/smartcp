package provisioning

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/smartcp/smartcp/internal/modules"
)

func init() { modules.RegisterServer(&CPanel{}) }

// CPanel drives cPanel/WHM through WHM API 1 using an API token.
// It replaces the WHMCS "cpanel" provisioning module.
type CPanel struct{}

// Meta describes the module to the admin UI.
func (c *CPanel) Meta() modules.Meta {
	return modules.Meta{
		Name:            "cpanel",
		DisplayName:     "cPanel / WHM",
		Kind:            modules.KindServer,
		Version:         "1.0.0",
		Author:          "Smart CP",
		Description:     "cPanel & WHM sunucularında hesap açma, askıya alma, paket değiştirme ve tek tıkla giriş.",
		WHMCSEquivalent: []string{"cpanel", "cpanelextended"},
		Capabilities: []string{
			modules.CapCreate, modules.CapSuspend, modules.CapUnsuspend, modules.CapTerminate,
			modules.CapChangePackage, modules.CapChangePassword, modules.CapUsage,
			modules.CapSSO, modules.CapAdminSSO, modules.CapStats,
		},
		Fields: []modules.Field{
			{Name: "package", Label: "WHM Paketi", Type: modules.FieldText, Required: true,
				Description: "Sunucudaki paket adı (örn. reseller_baslangic)."},
			{Name: "shell_access", Label: "Kabuk (SSH) Erişimi", Type: modules.FieldCheckbox},
			{Name: "dedicated_ip", Label: "Adanmış IP Ata", Type: modules.FieldCheckbox},
			{Name: "reseller", Label: "Bayi Hesabı Oluştur", Type: modules.FieldCheckbox},
			{Name: "username_length", Label: "Kullanıcı Adı Uzunluğu", Type: modules.FieldNumber, Default: "8"},
		},
	}
}

const cpanelDefaultPort = 2087

func (c *CPanel) client(cfg modules.ServerConfig, action string) (*modules.Client, string) {
	cl := modules.NewInsecureClient("cpanel", 60*time.Second)
	cl.Action = action
	cl.Redact = []string{cfg.AccessHash, cfg.Password}
	return cl, cfg.BaseURL(cpanelDefaultPort) + "/json-api/"
}

func (c *CPanel) authHeader(cfg modules.ServerConfig) (map[string]string, error) {
	user := modules.Params(cfg.Settings).StrOr("username", cfg.Username)
	if user == "" {
		user = "root"
	}
	token := strings.TrimSpace(cfg.AccessHash)
	if token != "" {
		// WHM API tokens are the supported credential; remote access keys are legacy.
		return map[string]string{"Authorization": "whm " + user + ":" + strings.Join(strings.Fields(token), "")}, nil
	}
	if cfg.Password == "" {
		return nil, fmt.Errorf("%w: cPanel API belirteci veya şifre gerekli", modules.ErrNotConfigured)
	}
	return map[string]string{"Authorization": "Basic " + basicAuth(user, cfg.Password)}, nil
}

// whmEnvelope is the metadata block every WHM API 1 response carries.
type whmEnvelope struct {
	Metadata struct {
		Result any    `json:"result"`
		Reason string `json:"reason"`
		Output struct {
			Warnings any `json:"warnings"`
		} `json:"output"`
	} `json:"metadata"`
}

// ok reports whether WHM reported success, returning its reason otherwise.
func (e whmEnvelope) ok() (bool, string) {
	switch v := e.Metadata.Result.(type) {
	case float64:
		return v == 1, e.Metadata.Reason
	case string:
		return v == "1", e.Metadata.Reason
	case bool:
		return v, e.Metadata.Reason
	}
	return false, e.Metadata.Reason
}

func (c *CPanel) call(ctx context.Context, cfg modules.ServerConfig, fn string, args url.Values, out any) error {
	headers, err := c.authHeader(cfg)
	if err != nil {
		return err
	}
	cl, base := c.client(cfg, fn)
	if args == nil {
		args = url.Values{}
	}
	args.Set("api.version", "1")

	resp, err := cl.Do(ctx, modules.Request{
		Method:  "POST",
		URL:     base + fn,
		Headers: headers,
		Form:    args,
		Action:  fn,
	})
	if err != nil {
		return err
	}
	if !resp.OK() {
		return &modules.RemoteError{Module: "cpanel", Action: fn, Status: resp.Status,
			Message: strings.TrimSpace(resp.Text())}
	}

	var env whmEnvelope
	if err := resp.JSON(&env); err != nil {
		return err
	}
	if ok, reason := env.ok(); !ok {
		return &modules.RemoteError{Module: "cpanel", Action: fn, Message: reason}
	}
	if out != nil {
		return resp.JSON(out)
	}
	return nil
}

// TestConnection verifies the WHM credentials and reports server health.
func (c *CPanel) TestConnection(ctx context.Context, cfg modules.ServerConfig) (modules.ServerStatus, error) {
	var out struct {
		Data struct {
			Version string `json:"version"`
		} `json:"data"`
	}
	if err := c.call(ctx, cfg, "version", nil, &out); err != nil {
		return modules.ServerStatus{Reachable: false, Message: err.Error()}, err
	}

	status := modules.ServerStatus{Reachable: true, Version: out.Data.Version,
		Message: "WHM " + out.Data.Version + " bağlantısı başarılı"}

	// Account count is best effort; a failure here must not fail the test.
	var accts struct {
		Data struct {
			Acct []struct {
				User string `json:"user"`
			} `json:"acct"`
		} `json:"data"`
	}
	if err := c.call(ctx, cfg, "listaccts", nil, &accts); err == nil {
		status.ActiveAccounts = len(accts.Data.Acct)
	}
	if load, err := c.loadAverage(ctx, cfg); err == nil {
		status.LoadAverage = load
	}
	return status, nil
}

func (c *CPanel) loadAverage(ctx context.Context, cfg modules.ServerConfig) (string, error) {
	var out struct {
		Data struct {
			One     any `json:"one"`
			Five    any `json:"five"`
			Fifteen any `json:"fifteen"`
		} `json:"data"`
	}
	if err := c.call(ctx, cfg, "systemloadavg", nil, &out); err != nil {
		return "", err
	}
	return fmt.Sprintf("%v / %v / %v", out.Data.One, out.Data.Five, out.Data.Fifteen), nil
}

// Create opens a new cPanel account.
func (c *CPanel) Create(ctx context.Context, req modules.AccountRequest) (modules.AccountResult, error) {
	p := req.Params
	nameLen := p.Int("username_length", 8)

	username := req.Username
	if username == "" {
		username = DeriveUsername(req.Domain, nameLen, 0)
	}
	password := req.Password
	if password == "" {
		return modules.AccountResult{}, fmt.Errorf("cpanel: hesap şifresi boş olamaz")
	}
	pkg := FirstNonEmpty(req.Package, p.Str("package"))
	if pkg == "" {
		return modules.AccountResult{}, fmt.Errorf("%w: WHM paketi seçilmemiş", modules.ErrNotConfigured)
	}

	args := url.Values{}
	args.Set("username", username)
	args.Set("domain", req.Domain)
	args.Set("password", password)
	args.Set("plan", pkg)
	args.Set("contactemail", req.Email)
	args.Set("useregns", "0")
	args.Set("reseller", boolArg(p.Bool("reseller")))
	args.Set("hasshell", boolArg(p.Bool("shell_access")))
	if p.Bool("dedicated_ip") || req.DedicatedIP != "" {
		args.Set("ip", "y")
	} else {
		args.Set("ip", "n")
	}
	if len(req.ConfigOptions) > 0 {
		applyCPanelOverrides(args, req.ConfigOptions)
	}

	var out struct {
		Data struct {
			Result []struct {
				Options struct {
					IP          string `json:"ip"`
					Nameserver  string `json:"nameserver"`
					Nameserver2 string `json:"nameserver2"`
					Nameserver3 string `json:"nameserver3"`
					Nameserver4 string `json:"nameserver4"`
					Package     string `json:"package"`
				} `json:"options"`
				RawOut string `json:"rawout"`
				Status int    `json:"status"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := c.call(ctx, cfg(req), "createacct", args, &out); err != nil {
		return modules.AccountResult{}, err
	}

	res := modules.AccountResult{RemoteID: username, Username: username, Password: password}
	if len(out.Data.Result) > 0 {
		o := out.Data.Result[0].Options
		res.IPAddress = o.IP
		for _, ns := range []string{o.Nameserver, o.Nameserver2, o.Nameserver3, o.Nameserver4} {
			if ns != "" {
				res.Nameservers = append(res.Nameservers, ns)
			}
		}
	}
	res.Message = "cPanel hesabı oluşturuldu: " + username
	return res, nil
}

// applyCPanelOverrides maps configurable options onto createacct arguments so
// resource limits sold as options reach the panel.
func applyCPanelOverrides(args url.Values, opts map[string]string) {
	mapping := map[string]string{
		"disk_space":     "quota",
		"bandwidth":      "bwlimit",
		"addon_domains":  "maxaddon",
		"subdomains":     "maxsub",
		"parked_domains": "maxpark",
		"email_accounts": "maxpop",
		"databases":      "maxsql",
		"ftp_accounts":   "maxftp",
	}
	for key, whmArg := range mapping {
		if v, ok := opts[key]; ok && strings.TrimSpace(v) != "" {
			args.Set(whmArg, v)
		}
	}
}

// Suspend disables an account.
func (c *CPanel) Suspend(ctx context.Context, req modules.AccountRequest) error {
	args := url.Values{"user": {c.remoteUser(req)}}
	if req.Reason != "" {
		args.Set("reason", req.Reason)
	}
	return c.call(ctx, cfg(req), "suspendacct", args, nil)
}

// Unsuspend re-enables an account.
func (c *CPanel) Unsuspend(ctx context.Context, req modules.AccountRequest) error {
	return c.call(ctx, cfg(req), "unsuspendacct", url.Values{"user": {c.remoteUser(req)}}, nil)
}

// Terminate permanently removes an account.
func (c *CPanel) Terminate(ctx context.Context, req modules.AccountRequest) error {
	return c.call(ctx, cfg(req), "removeacct",
		url.Values{"user": {c.remoteUser(req)}, "keepdns": {"0"}}, nil)
}

// ChangePackage moves an account to a different WHM package.
func (c *CPanel) ChangePackage(ctx context.Context, req modules.AccountRequest) error {
	pkg := FirstNonEmpty(req.NewPackage, req.Package, req.Params.Str("package"))
	if pkg == "" {
		return fmt.Errorf("%w: hedef paket belirtilmedi", modules.ErrNotConfigured)
	}
	if err := c.call(ctx, cfg(req), "changepackage",
		url.Values{"user": {c.remoteUser(req)}, "pkg": {pkg}}, nil); err != nil {
		return err
	}
	// Resource overrides from configurable options must be re-applied after a
	// package change, because WHM resets limits to the package defaults.
	if len(req.ConfigOptions) > 0 {
		args := url.Values{"user": {c.remoteUser(req)}}
		applyCPanelOverrides(args, req.ConfigOptions)
		if len(args) > 1 {
			return c.call(ctx, cfg(req), "modifyacct", args, nil)
		}
	}
	return nil
}

// ChangePassword sets a new cPanel password.
func (c *CPanel) ChangePassword(ctx context.Context, req modules.AccountRequest) error {
	if req.Password == "" {
		return fmt.Errorf("cpanel: yeni şifre boş olamaz")
	}
	return c.call(ctx, cfg(req), "passwd",
		url.Values{"user": {c.remoteUser(req)}, "password": {req.Password},
			"db_pass_update": {"1"}}, nil)
}

// UsageUpdate pulls disk and bandwidth figures for every account on the server.
func (c *CPanel) UsageUpdate(ctx context.Context, cfg modules.ServerConfig) ([]modules.Usage, error) {
	var out struct {
		Data struct {
			Acct []struct {
				User      string `json:"user"`
				Domain    string `json:"domain"`
				DiskUsed  string `json:"diskused"`
				DiskLimit string `json:"disklimit"`
				Suspended any    `json:"suspended"`
				// WHM reports bandwidth in megabytes as a bare number.
				BWUsed  any `json:"totalbytes"`
				BWLimit any `json:"bwlimit"`
			} `json:"acct"`
		} `json:"data"`
	}
	if err := c.call(ctx, cfg, "listaccts", nil, &out); err != nil {
		return nil, err
	}

	usage := make([]modules.Usage, 0, len(out.Data.Acct))
	for _, a := range out.Data.Acct {
		usage = append(usage, modules.Usage{
			Username:    a.User,
			Domain:      a.Domain,
			DiskUsedMB:  ParseSize(a.DiskUsed),
			DiskLimitMB: ParseSize(a.DiskLimit),
			BWUsedMB:    anyToMB(a.BWUsed),
			BWLimitMB:   anyToMB(a.BWLimit),
			Suspended:   truthy(a.Suspended),
		})
	}
	return usage, nil
}

// LoginLink creates a one-shot cPanel session URL for the client area.
func (c *CPanel) LoginLink(ctx context.Context, req modules.AccountRequest) (string, error) {
	var out struct {
		Data struct {
			URL string `json:"url"`
		} `json:"data"`
	}
	args := url.Values{
		"user":    {c.remoteUser(req)},
		"service": {"cpaneld"},
	}
	if err := c.call(ctx, cfg(req), "create_user_session", args, &out); err != nil {
		return "", err
	}
	if out.Data.URL == "" {
		return "", modules.Remote("cpanel", "create_user_session", "oturum bağlantısı alınamadı")
	}
	return out.Data.URL, nil
}

// AdminLoginLink opens WHM itself, as the account the server is configured
// with. This is the operator's own way in, not a customer's: WHMCS calls it
// the server login button on the servers screen.
func (c *CPanel) AdminLoginLink(ctx context.Context, cfg modules.ServerConfig) (string, error) {
	user := FirstNonEmpty(modules.Params(cfg.Settings).Str("username"), cfg.Username, "root")
	var out struct {
		Data struct {
			URL string `json:"url"`
		} `json:"data"`
	}
	args := url.Values{
		"user": {user},
		// whostmgrd is WHM; cpaneld would land in a single account.
		"service": {"whostmgrd"},
	}
	if err := c.call(ctx, cfg, "create_user_session", args, &out); err != nil {
		return "", err
	}
	if out.Data.URL == "" {
		return "", modules.Remote("cpanel", "create_user_session", "oturum bağlantısı alınamadı")
	}
	return out.Data.URL, nil
}

// ListPackages enumerates WHM packages for the product editor dropdown.
func (c *CPanel) ListPackages(ctx context.Context, cfg modules.ServerConfig) ([]modules.RemotePackage, error) {
	var out struct {
		Data struct {
			Pkg []struct {
				Name  string `json:"name"`
				Quota string `json:"QUOTA"`
			} `json:"pkg"`
		} `json:"data"`
	}
	if err := c.call(ctx, cfg, "listpkgs", nil, &out); err != nil {
		return nil, err
	}
	pkgs := make([]modules.RemotePackage, 0, len(out.Data.Pkg))
	for _, p := range out.Data.Pkg {
		pkgs = append(pkgs, modules.RemotePackage{ID: p.Name, Name: p.Name, Notes: "Kota: " + p.Quota})
	}
	return pkgs, nil
}

func (c *CPanel) remoteUser(req modules.AccountRequest) string {
	return FirstNonEmpty(req.RemoteID, req.Username, DeriveUsername(req.Domain, 8, 0))
}

// cfg extracts the server configuration from a request.
func cfg(req modules.AccountRequest) modules.ServerConfig { return req.Server }

func boolArg(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func truthy(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case float64:
		return t != 0
	case string:
		return t == "1" || strings.EqualFold(t, "true") || strings.EqualFold(t, "yes")
	}
	return false
}

func anyToMB(v any) int64 {
	switch t := v.(type) {
	case float64:
		return int64(t)
	case string:
		if n, err := strconv.ParseFloat(strings.TrimSpace(t), 64); err == nil {
			return int64(n)
		}
		return ParseSize(t)
	}
	return 0
}
