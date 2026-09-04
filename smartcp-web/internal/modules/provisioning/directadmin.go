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

func init() { modules.RegisterServer(&DirectAdmin{}) }

// DirectAdmin drives DirectAdmin through its CMD_API_* endpoints.
// It replaces the WHMCS "directadmin" provisioning module.
type DirectAdmin struct{}

// Meta describes the module to the admin UI.
func (d *DirectAdmin) Meta() modules.Meta {
	return modules.Meta{
		Name:            "directadmin",
		DisplayName:     "DirectAdmin",
		Kind:            modules.KindServer,
		Version:         "1.0.0",
		Author:          "Smart CP",
		Description:     "DirectAdmin sunucularında kullanıcı ve bayi hesabı yönetimi.",
		WHMCSEquivalent: []string{"directadmin"},
		Capabilities: []string{
			modules.CapCreate, modules.CapSuspend, modules.CapUnsuspend, modules.CapTerminate,
			modules.CapChangePackage, modules.CapChangePassword, modules.CapUsage,
			modules.CapSSO, modules.CapAdminSSO,
		},
		Fields: []modules.Field{
			{Name: "package", Label: "DirectAdmin Paketi", Type: modules.FieldText, Required: true},
			{Name: "account_type", Label: "Hesap Tipi", Type: modules.FieldDropdown,
				Options: []string{"user", "reseller"}, Default: "user"},
			{Name: "ip_mode", Label: "IP Ataması", Type: modules.FieldDropdown,
				Options: []string{"shared", "assign", "free"}, Default: "shared"},
			{Name: "username_length", Label: "Kullanıcı Adı Uzunluğu", Type: modules.FieldNumber, Default: "10"},
		},
	}
}

const daDefaultPort = 2222

func (d *DirectAdmin) do(ctx context.Context, cfg modules.ServerConfig, cmd string, form url.Values, method string) (url.Values, error) {
	cl := modules.NewInsecureClient("directadmin", 60*time.Second)
	cl.Action = cmd
	cl.Redact = []string{cfg.Password, cfg.AccessHash}

	user := FirstNonEmpty(modules.Params(cfg.Settings).Str("username"), cfg.Username, "admin")
	pass := FirstNonEmpty(cfg.AccessHash, cfg.Password)
	if pass == "" {
		return nil, fmt.Errorf("%w: DirectAdmin şifresi veya login key gerekli", modules.ErrNotConfigured)
	}

	req := modules.Request{
		Method:  method,
		URL:     cfg.BaseURL(daDefaultPort) + "/" + cmd,
		Headers: map[string]string{"Authorization": "Basic " + basicAuth(user, pass)},
		Action:  cmd,
	}
	if method == "POST" {
		req.Form = form
	} else {
		req.Query = form
	}

	resp, err := cl.Do(ctx, req)
	if err != nil {
		return nil, err
	}
	if !resp.OK() {
		return nil, &modules.RemoteError{Module: "directadmin", Action: cmd,
			Status: resp.Status, Message: strings.TrimSpace(resp.Text())}
	}

	body := strings.TrimSpace(resp.Text())
	// A login form in the response means the credentials were rejected.
	if strings.Contains(strings.ToLower(body), "<html") && strings.Contains(strings.ToLower(body), "login") {
		return nil, modules.Remote("directadmin", cmd, "kimlik doğrulama başarısız")
	}

	values, err := url.ParseQuery(body)
	if err != nil {
		return nil, fmt.Errorf("directadmin: yanıt çözümlenemedi: %w", err)
	}
	if values.Get("error") == "1" {
		msg := FirstNonEmpty(values.Get("details"), values.Get("text"), "bilinmeyen hata")
		return values, &modules.RemoteError{Module: "directadmin", Action: cmd,
			Message: strings.TrimSpace(stripTags(msg))}
	}
	return values, nil
}

// TestConnection verifies the DirectAdmin credentials.
func (d *DirectAdmin) TestConnection(ctx context.Context, cfg modules.ServerConfig) (modules.ServerStatus, error) {
	values, err := d.do(ctx, cfg, "CMD_API_SHOW_ALL_USERS", nil, "GET")
	if err != nil {
		return modules.ServerStatus{Reachable: false, Message: err.Error()}, err
	}
	count := 0
	for _, list := range values {
		count += len(list)
	}
	return modules.ServerStatus{
		Reachable:      true,
		Message:        "DirectAdmin bağlantısı başarılı",
		ActiveAccounts: count,
	}, nil
}

// Create opens a new DirectAdmin user or reseller account.
func (d *DirectAdmin) Create(ctx context.Context, req modules.AccountRequest) (modules.AccountResult, error) {
	p := req.Params
	username := req.Username
	if username == "" {
		username = DeriveUsername(req.Domain, p.Int("username_length", 10), 0)
	}
	pkg := FirstNonEmpty(req.Package, p.Str("package"))
	if pkg == "" {
		return modules.AccountResult{}, fmt.Errorf("%w: DirectAdmin paketi seçilmemiş", modules.ErrNotConfigured)
	}

	form := url.Values{
		"action":   {"create"},
		"add":      {"Submit"},
		"username": {username},
		"email":    {req.Email},
		"passwd":   {req.Password},
		"passwd2":  {req.Password},
		"domain":   {req.Domain},
		"package":  {pkg},
		"notify":   {"no"},
	}

	switch p.StrOr("ip_mode", "shared") {
	case "assign":
		form.Set("ip", req.DedicatedIP)
	case "free":
		form.Set("ip", "free")
	default:
		form.Set("ip", "shared")
	}

	cmd := "CMD_API_ACCOUNT_USER"
	if p.Str("account_type") == "reseller" {
		cmd = "CMD_API_ACCOUNT_RESELLER"
		form.Set("ippick", "shared")
	}

	if _, err := d.do(ctx, req.Server, cmd, form, "POST"); err != nil {
		return modules.AccountResult{}, err
	}
	return modules.AccountResult{
		RemoteID: username,
		Username: username,
		Password: req.Password,
		Message:  "DirectAdmin hesabı oluşturuldu: " + username,
	}, nil
}

// Suspend disables an account.
func (d *DirectAdmin) Suspend(ctx context.Context, req modules.AccountRequest) error {
	form := url.Values{
		"location": {"CMD_SELECT_USERS"},
		"suspend":  {"Suspend"},
		"select0":  {d.user(req)},
	}
	if req.Reason != "" {
		form.Set("reason", req.Reason)
	}
	_, err := d.do(ctx, req.Server, "CMD_API_SELECT_USERS", form, "POST")
	return err
}

// Unsuspend re-enables an account.
func (d *DirectAdmin) Unsuspend(ctx context.Context, req modules.AccountRequest) error {
	_, err := d.do(ctx, req.Server, "CMD_API_SELECT_USERS", url.Values{
		"location": {"CMD_SELECT_USERS"},
		"suspend":  {"Unsuspend"},
		"select0":  {d.user(req)},
	}, "POST")
	return err
}

// Terminate deletes an account and all of its data.
func (d *DirectAdmin) Terminate(ctx context.Context, req modules.AccountRequest) error {
	_, err := d.do(ctx, req.Server, "CMD_API_SELECT_USERS", url.Values{
		"confirmed": {"Confirm"},
		"delete":    {"yes"},
		"select0":   {d.user(req)},
	}, "POST")
	return err
}

// ChangePackage moves an account onto a different package.
func (d *DirectAdmin) ChangePackage(ctx context.Context, req modules.AccountRequest) error {
	pkg := FirstNonEmpty(req.NewPackage, req.Package, req.Params.Str("package"))
	if pkg == "" {
		return fmt.Errorf("%w: hedef paket belirtilmedi", modules.ErrNotConfigured)
	}
	_, err := d.do(ctx, req.Server, "CMD_API_MODIFY_USER", url.Values{
		"action":  {"package"},
		"user":    {d.user(req)},
		"package": {pkg},
	}, "POST")
	return err
}

// ChangePassword sets a new panel password.
func (d *DirectAdmin) ChangePassword(ctx context.Context, req modules.AccountRequest) error {
	if req.Password == "" {
		return fmt.Errorf("directadmin: yeni şifre boş olamaz")
	}
	_, err := d.do(ctx, req.Server, "CMD_API_USER_CHANGE_PASSWORD", url.Values{
		"username": {d.user(req)},
		"passwd":   {req.Password},
		"passwd2":  {req.Password},
	}, "POST")
	return err
}

// UsageUpdate pulls per-account disk and bandwidth usage.
func (d *DirectAdmin) UsageUpdate(ctx context.Context, cfg modules.ServerConfig) ([]modules.Usage, error) {
	list, err := d.do(ctx, cfg, "CMD_API_SHOW_ALL_USERS", nil, "GET")
	if err != nil {
		return nil, err
	}

	var users []string
	for _, vals := range list {
		users = append(users, vals...)
	}

	out := make([]modules.Usage, 0, len(users))
	for _, u := range users {
		usage, err := d.do(ctx, cfg, "CMD_API_SHOW_USER_USAGE", url.Values{"user": {u}}, "GET")
		if err != nil {
			continue
		}
		conf, err := d.do(ctx, cfg, "CMD_API_SHOW_USER_CONFIG", url.Values{"user": {u}}, "GET")
		if err != nil {
			continue
		}
		out = append(out, modules.Usage{
			Username:    u,
			Domain:      conf.Get("domain"),
			DiskUsedMB:  parseFloatMB(usage.Get("quota")),
			DiskLimitMB: parseFloatMB(conf.Get("quota")),
			BWUsedMB:    parseFloatMB(usage.Get("bandwidth")),
			BWLimitMB:   parseFloatMB(conf.Get("bandwidth")),
			Suspended:   strings.EqualFold(conf.Get("suspended"), "yes"),
		})
	}
	return out, nil
}

// LoginLink issues a one-time DirectAdmin login URL.
func (d *DirectAdmin) LoginLink(ctx context.Context, req modules.AccountRequest) (string, error) {
	user := d.user(req)
	values, err := d.do(ctx, req.Server, "CMD_API_LOGIN_KEYS", url.Values{
		"action":     {"create"},
		"type":       {"one_time_url"},
		"login_keys": {"one_time"},
		"redirect":   {"/"},
		"user":       {user},
	}, "POST")
	if err != nil {
		// Older builds lack one-time URLs; fall back to the plain panel URL so
		// the client can still sign in manually.
		return req.Server.BaseURL(daDefaultPort) + "/", nil
	}
	if u := values.Get("url"); u != "" {
		return u, nil
	}
	return req.Server.BaseURL(daDefaultPort) + "/", nil
}

// AdminLoginLink issues a one-time URL for the administrative account the
// server is configured with.
func (d *DirectAdmin) AdminLoginLink(ctx context.Context, cfg modules.ServerConfig) (string, error) {
	user := FirstNonEmpty(modules.Params(cfg.Settings).Str("username"), cfg.Username, "admin")
	values, err := d.do(ctx, cfg, "CMD_API_LOGIN_KEYS", url.Values{
		"action":     {"create"},
		"type":       {"one_time_url"},
		"login_keys": {"one_time"},
		"redirect":   {"/"},
		"user":       {user},
	}, "POST")
	if err != nil {
		return "", err
	}
	if u := values.Get("url"); u != "" {
		return u, nil
	}
	return "", modules.Remote("directadmin", "login_keys", "oturum bağlantısı alınamadı")
}

// ListPackages enumerates DirectAdmin packages.
func (d *DirectAdmin) ListPackages(ctx context.Context, cfg modules.ServerConfig) ([]modules.RemotePackage, error) {
	values, err := d.do(ctx, cfg, "CMD_API_PACKAGES_USER", nil, "GET")
	if err != nil {
		return nil, err
	}
	var out []modules.RemotePackage
	for _, list := range values {
		for _, name := range list {
			out = append(out, modules.RemotePackage{ID: name, Name: name})
		}
	}
	return out, nil
}

func (d *DirectAdmin) user(req modules.AccountRequest) string {
	return FirstNonEmpty(req.RemoteID, req.Username, DeriveUsername(req.Domain, 10, 0))
}

func parseFloatMB(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" || s == "unlimited" {
		return 0
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return ParseSize(s)
	}
	return int64(f)
}

// stripTags removes the HTML markup DirectAdmin embeds in error details.
func stripTags(s string) string {
	var b strings.Builder
	depth := 0
	for _, r := range s {
		switch r {
		case '<':
			depth++
		case '>':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 {
				b.WriteRune(r)
			}
		}
	}
	return strings.TrimSpace(b.String())
}
