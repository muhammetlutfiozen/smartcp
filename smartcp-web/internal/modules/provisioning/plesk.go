package provisioning

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/smartcp/smartcp/internal/modules"
)

func init() { modules.RegisterServer(&Plesk{}) }

// Plesk drives Plesk Obsidian through its REST API v2, using the CLI gateway
// for subscription lifecycle operations the REST surface does not expose.
// It replaces the WHMCS "plesk" provisioning module.
type Plesk struct{}

// Meta describes the module to the admin UI.
func (p *Plesk) Meta() modules.Meta {
	return modules.Meta{
		Name:            "plesk",
		DisplayName:     "Plesk Obsidian",
		Kind:            modules.KindServer,
		Version:         "1.0.0",
		Author:          "Smart CP",
		Description:     "Plesk sunucularında abonelik ve müşteri yönetimi (REST API v2).",
		WHMCSEquivalent: []string{"plesk", "pleskextended"},
		Capabilities: []string{
			modules.CapCreate, modules.CapSuspend, modules.CapUnsuspend, modules.CapTerminate,
			modules.CapChangePackage, modules.CapChangePassword, modules.CapUsage,
			modules.CapSSO, modules.CapAdminSSO,
		},
		Fields: []modules.Field{
			{Name: "plan", Label: "Servis Planı", Type: modules.FieldText, Required: true,
				Description: "Plesk üzerindeki hizmet planının adı."},
			{Name: "create_customer", Label: "Müşteri Hesabı Oluştur", Type: modules.FieldCheckbox, Default: "1"},
			{Name: "ip_address", Label: "Abonelik IP Adresi", Type: modules.FieldText,
				Description: "Boş bırakılırsa sunucunun varsayılan IP'si kullanılır."},
			{Name: "username_length", Label: "Kullanıcı Adı Uzunluğu", Type: modules.FieldNumber, Default: "12"},
		},
	}
}

const pleskDefaultPort = 8443

func (p *Plesk) client(cfg modules.ServerConfig) (*modules.Client, string, map[string]string, error) {
	cl := modules.NewInsecureClient("plesk", 90*time.Second)
	cl.Redact = []string{cfg.Password, cfg.AccessHash}

	headers := map[string]string{"Accept": "application/json"}
	if key := strings.TrimSpace(cfg.AccessHash); key != "" {
		headers["X-API-Key"] = key
	} else if cfg.Password != "" {
		user := FirstNonEmpty(modules.Params(cfg.Settings).Str("username"), cfg.Username, "admin")
		headers["Authorization"] = "Basic " + basicAuth(user, cfg.Password)
	} else {
		return nil, "", nil, fmt.Errorf("%w: Plesk API anahtarı veya admin şifresi gerekli", modules.ErrNotConfigured)
	}
	return cl, cfg.BaseURL(pleskDefaultPort) + "/api/v2", headers, nil
}

// cliResult is the response shape of the Plesk CLI gateway.
type cliResult struct {
	Code   int    `json:"code"`
	Stdout string `json:"stdout"`
	Stderr string `json:"stderr"`
}

// cli runs a Plesk command line utility through the REST gateway.
func (p *Plesk) cli(ctx context.Context, cfg modules.ServerConfig, utility string, params []string) (cliResult, error) {
	cl, base, headers, err := p.client(cfg)
	if err != nil {
		return cliResult{}, err
	}
	cl.Action = "cli:" + utility

	var out cliResult
	resp, err := cl.Do(ctx, modules.Request{
		Method:  "POST",
		URL:     base + "/cli/" + utility + "/call",
		Headers: headers,
		JSON:    map[string]any{"params": params},
		Action:  "cli:" + utility,
	})
	if err != nil {
		return out, err
	}
	if !resp.OK() {
		return out, &modules.RemoteError{Module: "plesk", Action: utility,
			Status: resp.Status, Message: truncatePlesk(resp.Text())}
	}
	if err := resp.JSON(&out); err != nil {
		return out, err
	}
	if out.Code != 0 {
		msg := FirstNonEmpty(strings.TrimSpace(out.Stderr), strings.TrimSpace(out.Stdout), "bilinmeyen hata")
		return out, &modules.RemoteError{Module: "plesk", Action: utility, Message: msg}
	}
	return out, nil
}

// TestConnection verifies the Plesk credentials and reports the server version.
func (p *Plesk) TestConnection(ctx context.Context, cfg modules.ServerConfig) (modules.ServerStatus, error) {
	cl, base, headers, err := p.client(cfg)
	if err != nil {
		return modules.ServerStatus{Reachable: false, Message: err.Error()}, err
	}
	cl.Action = "server"

	var info struct {
		Platform struct {
			OS string `json:"os"`
		} `json:"platform"`
		Version  string `json:"version"`
		Hostname string `json:"hostname"`
	}
	resp, err := cl.Do(ctx, modules.Request{Method: "GET", URL: base + "/server", Headers: headers, Action: "server"})
	if err != nil {
		return modules.ServerStatus{Reachable: false, Message: err.Error()}, err
	}
	if !resp.OK() {
		e := &modules.RemoteError{Module: "plesk", Action: "server", Status: resp.Status,
			Message: truncatePlesk(resp.Text())}
		return modules.ServerStatus{Reachable: false, Message: e.Error()}, e
	}
	_ = resp.JSON(&info)

	status := modules.ServerStatus{
		Reachable: true,
		Version:   info.Version,
		Message:   "Plesk " + FirstNonEmpty(info.Version, "bağlantısı") + " başarılı",
	}
	if res, err := p.cli(ctx, cfg, "subscription", []string{"--list"}); err == nil {
		status.ActiveAccounts = countLines(res.Stdout)
	}
	return status, nil
}

// Create provisions a Plesk subscription, optionally with its own customer.
func (p *Plesk) Create(ctx context.Context, req modules.AccountRequest) (modules.AccountResult, error) {
	params := req.Params
	username := req.Username
	if username == "" {
		username = DeriveUsername(req.Domain, params.Int("username_length", 12), 0)
	}
	plan := FirstNonEmpty(req.Package, params.Str("plan"))
	if plan == "" {
		return modules.AccountResult{}, fmt.Errorf("%w: Plesk servis planı seçilmemiş", modules.ErrNotConfigured)
	}

	// A dedicated customer keeps subscriptions isolated per client account.
	if params.Bool("create_customer") {
		args := []string{"--create", username,
			"-name", strings.TrimSpace(req.FirstName + " " + req.LastName),
			"-passwd", req.Password,
			"-email", req.Email,
		}
		if req.Company != "" {
			args = append(args, "-company", req.Company)
		}
		if _, err := p.cli(ctx, req.Server, "customer", args); err != nil {
			// An existing customer with the same login is not a failure.
			if !strings.Contains(strings.ToLower(err.Error()), "already exists") {
				return modules.AccountResult{}, err
			}
		}
	}

	args := []string{"--create", req.Domain,
		"-owner", username,
		"-service-plan", plan,
		"-login", username,
		"-passwd", req.Password,
	}
	ip := FirstNonEmpty(req.DedicatedIP, params.Str("ip_address"), req.Server.IP)
	if ip != "" {
		args = append(args, "-ip", ip)
	}
	if _, err := p.cli(ctx, req.Server, "subscription", args); err != nil {
		return modules.AccountResult{}, err
	}

	return modules.AccountResult{
		RemoteID:  req.Domain,
		Username:  username,
		Password:  req.Password,
		IPAddress: ip,
		Message:   "Plesk aboneliği oluşturuldu: " + req.Domain,
	}, nil
}

// Suspend disables a subscription.
func (p *Plesk) Suspend(ctx context.Context, req modules.AccountRequest) error {
	_, err := p.cli(ctx, req.Server, "subscription", []string{"--suspend", p.target(req)})
	return err
}

// Unsuspend re-enables a subscription.
func (p *Plesk) Unsuspend(ctx context.Context, req modules.AccountRequest) error {
	_, err := p.cli(ctx, req.Server, "subscription", []string{"--activate", p.target(req)})
	return err
}

// Terminate removes a subscription and its data.
func (p *Plesk) Terminate(ctx context.Context, req modules.AccountRequest) error {
	_, err := p.cli(ctx, req.Server, "subscription", []string{"--remove", p.target(req)})
	return err
}

// ChangePackage switches a subscription onto a different service plan.
func (p *Plesk) ChangePackage(ctx context.Context, req modules.AccountRequest) error {
	plan := FirstNonEmpty(req.NewPackage, req.Package, req.Params.Str("plan"))
	if plan == "" {
		return fmt.Errorf("%w: hedef servis planı belirtilmedi", modules.ErrNotConfigured)
	}
	_, err := p.cli(ctx, req.Server, "subscription",
		[]string{"--switch-subscription", p.target(req), "-service-plan", plan})
	return err
}

// ChangePassword sets a new subscription system user password.
func (p *Plesk) ChangePassword(ctx context.Context, req modules.AccountRequest) error {
	if req.Password == "" {
		return fmt.Errorf("plesk: yeni şifre boş olamaz")
	}
	_, err := p.cli(ctx, req.Server, "subscription",
		[]string{"--update", p.target(req), "-passwd", req.Password})
	return err
}

// UsageUpdate reads per-subscription disk and traffic usage.
func (p *Plesk) UsageUpdate(ctx context.Context, cfg modules.ServerConfig) ([]modules.Usage, error) {
	res, err := p.cli(ctx, cfg, "subscription", []string{"--list"})
	if err != nil {
		return nil, err
	}

	var out []modules.Usage
	for _, domain := range strings.Fields(res.Stdout) {
		domain = strings.TrimSpace(domain)
		if domain == "" || strings.HasPrefix(domain, "-") {
			continue
		}
		info, err := p.cli(ctx, cfg, "subscription", []string{"--info", domain})
		if err != nil {
			continue
		}
		u := modules.Usage{Domain: domain, Username: domain}
		for _, line := range strings.Split(info.Stdout, "\n") {
			key, value, found := strings.Cut(line, ":")
			if !found {
				continue
			}
			key = strings.ToLower(strings.TrimSpace(key))
			value = strings.TrimSpace(value)
			switch {
			case strings.Contains(key, "disk space used"):
				u.DiskUsedMB = ParseSize(value)
			case strings.Contains(key, "disk space limit"), key == "disk space":
				u.DiskLimitMB = ParseSize(value)
			case strings.Contains(key, "traffic used"):
				u.BWUsedMB = ParseSize(value)
			case strings.Contains(key, "traffic limit"), key == "traffic":
				u.BWLimitMB = ParseSize(value)
			case key == "status":
				u.Suspended = !strings.EqualFold(value, "active") && !strings.EqualFold(value, "enabled")
			}
		}
		out = append(out, u)
	}
	return out, nil
}

// LoginLink returns a one-time Plesk session URL for the subscription owner.
func (p *Plesk) LoginLink(ctx context.Context, req modules.AccountRequest) (string, error) {
	login := FirstNonEmpty(req.Username, req.RemoteID)
	res, err := p.cli(ctx, req.Server, "admin", []string{"--get-login-link", "-login", login})
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(res.Stdout, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "http") {
			return line, nil
		}
	}
	return "", modules.Remote("plesk", "get-login-link", "oturum bağlantısı bulunamadı")
}

// AdminLoginLink asks Plesk for a login link without naming a subscription,
// which lands the operator in the Plesk admin.
func (p *Plesk) AdminLoginLink(ctx context.Context, cfg modules.ServerConfig) (string, error) {
	res, err := p.cli(ctx, cfg, "admin", []string{"--get-login-link"})
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(res.Stdout, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "http") {
			return line, nil
		}
	}
	return "", modules.Remote("plesk", "get-login-link", "oturum bağlantısı bulunamadı")
}

// ListPackages enumerates Plesk service plans.
func (p *Plesk) ListPackages(ctx context.Context, cfg modules.ServerConfig) ([]modules.RemotePackage, error) {
	res, err := p.cli(ctx, cfg, "service_plan", []string{"--list"})
	if err != nil {
		return nil, err
	}
	var out []modules.RemotePackage
	for _, line := range strings.Split(res.Stdout, "\n") {
		name := strings.TrimSpace(line)
		if name == "" || strings.HasPrefix(name, "-") {
			continue
		}
		out = append(out, modules.RemotePackage{ID: name, Name: name})
	}
	return out, nil
}

func (p *Plesk) target(req modules.AccountRequest) string {
	return FirstNonEmpty(req.RemoteID, req.Domain)
}

func countLines(s string) int {
	n := 0
	for _, line := range strings.Split(s, "\n") {
		if strings.TrimSpace(line) != "" {
			n++
		}
	}
	return n
}

func truncatePlesk(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 400 {
		return s[:400]
	}
	return s
}
