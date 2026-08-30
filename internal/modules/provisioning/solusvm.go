package provisioning

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/smartcp/smartcp/internal/modules"
)

func init() { modules.RegisterServer(&SolusVM{}) }

// SolusVM drives SolusVM 1.x through its admin command API.
type SolusVM struct{}

// Meta describes the module to the admin UI.
func (s *SolusVM) Meta() modules.Meta {
	return modules.Meta{
		Name:            "solusvm",
		DisplayName:     "SolusVM",
		Kind:            modules.KindServer,
		Version:         "1.0.0",
		Author:          "Smart CP",
		Description:     "SolusVM üzerinde VPS sağlama, güç yönetimi ve yeniden kurulum.",
		WHMCSEquivalent: []string{"solusvmpro", "solusvm"},
		Capabilities: []string{
			modules.CapCreate, modules.CapSuspend, modules.CapUnsuspend, modules.CapTerminate,
			modules.CapChangePackage, modules.CapChangePassword,
			modules.CapReboot, modules.CapConsole, modules.CapReinstall,
		},
		Fields: []modules.Field{
			{Name: "plan", Label: "SolusVM Planı", Type: modules.FieldText, Required: true},
			{Name: "type", Label: "Sanallaştırma", Type: modules.FieldDropdown,
				Options: []string{"kvm", "openvz", "xen", "xen hvm"}, Default: "kvm"},
			{Name: "node_group", Label: "Node Grubu", Type: modules.FieldText},
			{Name: "template", Label: "OS Şablonu", Type: modules.FieldText, Required: true},
			{Name: "ips", Label: "IP Sayısı", Type: modules.FieldNumber, Default: "1"},
		},
	}
}

func (s *SolusVM) call(ctx context.Context, cfg modules.ServerConfig, action string, params url.Values) (url.Values, error) {
	id := strings.TrimSpace(cfg.Username)
	key := strings.TrimSpace(FirstNonEmpty(cfg.AccessHash, cfg.Password))
	if id == "" || key == "" {
		return nil, fmt.Errorf("%w: SolusVM API ID ve anahtarı gerekli", modules.ErrNotConfigured)
	}

	form := url.Values{}
	for k, vals := range params {
		for _, v := range vals {
			form.Add(k, v)
		}
	}
	form.Set("id", id)
	form.Set("key", key)
	form.Set("action", action)
	form.Set("rdtype", "json")

	cl := modules.NewInsecureClient("solusvm", 120*time.Second)
	cl.Action = action
	cl.Redact = []string{key}

	resp, err := cl.Do(ctx, modules.Request{
		Method: "POST",
		URL:    cfg.BaseURL(5656) + "/api/admin/command.php",
		Form:   form,
		Action: action,
	})
	if err != nil {
		return nil, err
	}
	if !resp.OK() {
		return nil, &modules.RemoteError{Module: "solusvm", Action: action,
			Status: resp.Status, Message: truncatePlesk(resp.Text())}
	}

	// SolusVM answers with either JSON or <tag>value</tag> pairs depending on
	// version; both are normalised into url.Values here.
	values := url.Values{}
	body := strings.TrimSpace(resp.Text())
	if strings.HasPrefix(body, "{") {
		var m map[string]any
		if err := resp.JSON(&m); err != nil {
			return nil, err
		}
		for k, v := range m {
			values.Set(k, fmt.Sprint(v))
		}
	} else {
		for _, tag := range []string{"status", "statusmsg", "vserverid", "ipaddress",
			"rootpassword", "consoleuser", "consolepassword", "consoleip", "consoleport", "hostname"} {
			if v := between(body, "<"+tag+">", "</"+tag+">"); v != "" {
				values.Set(tag, v)
			}
		}
	}

	if st := strings.ToLower(values.Get("status")); st != "" && st != "success" {
		return values, &modules.RemoteError{Module: "solusvm", Action: action,
			Message: FirstNonEmpty(values.Get("statusmsg"), "işlem başarısız")}
	}
	return values, nil
}

func between(s, start, end string) string {
	i := strings.Index(s, start)
	if i < 0 {
		return ""
	}
	rest := s[i+len(start):]
	j := strings.Index(rest, end)
	if j < 0 {
		return ""
	}
	return strings.TrimSpace(rest[:j])
}

// TestConnection verifies the API credentials.
func (s *SolusVM) TestConnection(ctx context.Context, cfg modules.ServerConfig) (modules.ServerStatus, error) {
	if _, err := s.call(ctx, cfg, "node-idlist", nil); err != nil {
		return modules.ServerStatus{Reachable: false, Message: err.Error()}, err
	}
	return modules.ServerStatus{Reachable: true, Message: "SolusVM bağlantısı başarılı"}, nil
}

// Create provisions a new virtual server.
func (s *SolusVM) Create(ctx context.Context, req modules.AccountRequest) (modules.AccountResult, error) {
	p := req.Params
	hostname := sanitizeHostname(FirstNonEmpty(req.Domain, "vps"))

	params := url.Values{
		"type":      {p.StrOr("type", "kvm")},
		"node":      {p.Str("node_group")},
		"hostname":  {hostname},
		"password":  {req.Password},
		"username":  {FirstNonEmpty(req.Username, DeriveUsername(req.Domain, 12, 0))},
		"plan":      {FirstNonEmpty(req.Package, p.Str("plan"))},
		"template":  {p.Str("template")},
		"ips":       {fmt.Sprint(p.Int("ips", 1))},
		"password2": {req.Password},
	}
	if g := p.Str("node_group"); g != "" {
		params.Set("nodegroup", g)
		params.Del("node")
	}

	out, err := s.call(ctx, req.Server, "vserver-create", params)
	if err != nil {
		return modules.AccountResult{}, err
	}
	vid := out.Get("vserverid")
	if vid == "" {
		return modules.AccountResult{}, modules.Remote("solusvm", "vserver-create", "sunucu kimliği alınamadı")
	}
	return modules.AccountResult{
		RemoteID:  vid,
		Username:  "root",
		Password:  FirstNonEmpty(out.Get("rootpassword"), req.Password),
		IPAddress: out.Get("ipaddress"),
		Message:   "SolusVM sunucusu oluşturuldu (ID " + vid + ")",
	}, nil
}

// Suspend disables the virtual server.
func (s *SolusVM) Suspend(ctx context.Context, req modules.AccountRequest) error {
	_, err := s.call(ctx, req.Server, "vserver-suspend", url.Values{"vserverid": {req.RemoteID}})
	return err
}

// Unsuspend re-enables the virtual server.
func (s *SolusVM) Unsuspend(ctx context.Context, req modules.AccountRequest) error {
	_, err := s.call(ctx, req.Server, "vserver-unsuspend", url.Values{"vserverid": {req.RemoteID}})
	return err
}

// Terminate destroys the virtual server.
func (s *SolusVM) Terminate(ctx context.Context, req modules.AccountRequest) error {
	_, err := s.call(ctx, req.Server, "vserver-terminate",
		url.Values{"vserverid": {req.RemoteID}, "deleteclient": {"false"}})
	return err
}

// ChangePackage moves the server onto a different plan.
func (s *SolusVM) ChangePackage(ctx context.Context, req modules.AccountRequest) error {
	plan := FirstNonEmpty(req.NewPackage, req.Package, req.Params.Str("plan"))
	if plan == "" {
		return fmt.Errorf("%w: hedef plan belirtilmedi", modules.ErrNotConfigured)
	}
	_, err := s.call(ctx, req.Server, "vserver-change",
		url.Values{"vserverid": {req.RemoteID}, "plan": {plan}})
	return err
}

// ChangePassword sets a new root password.
func (s *SolusVM) ChangePassword(ctx context.Context, req modules.AccountRequest) error {
	_, err := s.call(ctx, req.Server, "vserver-rootpassword",
		url.Values{"vserverid": {req.RemoteID}, "rootpassword": {req.Password}})
	return err
}

// Boot powers the guest on.
func (s *SolusVM) Boot(ctx context.Context, req modules.AccountRequest) error {
	_, err := s.call(ctx, req.Server, "vserver-boot", url.Values{"vserverid": {req.RemoteID}})
	return err
}

// Shutdown powers the guest off.
func (s *SolusVM) Shutdown(ctx context.Context, req modules.AccountRequest) error {
	_, err := s.call(ctx, req.Server, "vserver-shutdown", url.Values{"vserverid": {req.RemoteID}})
	return err
}

// Reboot restarts the guest.
func (s *SolusVM) Reboot(ctx context.Context, req modules.AccountRequest) error {
	_, err := s.call(ctx, req.Server, "vserver-reboot", url.Values{"vserverid": {req.RemoteID}})
	return err
}

// Reinstall rebuilds the guest from an operating system template.
func (s *SolusVM) Reinstall(ctx context.Context, req modules.AccountRequest, osTemplate string) error {
	_, err := s.call(ctx, req.Server, "vserver-rebuild", url.Values{
		"vserverid": {req.RemoteID},
		"template":  {FirstNonEmpty(osTemplate, req.Params.Str("template"))},
	})
	return err
}

// ConsoleURL returns a serial or VNC console link for the guest.
func (s *SolusVM) ConsoleURL(ctx context.Context, req modules.AccountRequest) (string, error) {
	out, err := s.call(ctx, req.Server, "vserver-console",
		url.Values{"vserverid": {req.RemoteID}, "access": {"enable"}, "time": {"1"}})
	if err != nil {
		return "", err
	}
	host := FirstNonEmpty(out.Get("consoleip"), req.Server.IP)
	if host == "" {
		return "", modules.Remote("solusvm", "vserver-console", "konsol bilgisi alınamadı")
	}
	return fmt.Sprintf("https://%s:%s/", host, FirstNonEmpty(out.Get("consoleport"), "5900")), nil
}
