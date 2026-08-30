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

func init() { modules.RegisterServer(&Virtualizor{}) }

// Virtualizor drives Softaculous Virtualizor through its admin API.
type Virtualizor struct{}

// Meta describes the module to the admin UI.
func (v *Virtualizor) Meta() modules.Meta {
	return modules.Meta{
		Name:            "virtualizor",
		DisplayName:     "Virtualizor",
		Kind:            modules.KindServer,
		Version:         "1.0.0",
		Author:          "Smart CP",
		Description:     "Virtualizor üzerinde KVM/OpenVZ/LXC sunucu sağlama ve güç yönetimi.",
		WHMCSEquivalent: []string{"virtualizor", "virtualizor_kvm"},
		Capabilities: []string{
			modules.CapCreate, modules.CapSuspend, modules.CapUnsuspend, modules.CapTerminate,
			modules.CapChangePackage, modules.CapChangePassword,
			modules.CapReboot, modules.CapConsole, modules.CapReinstall, modules.CapStats,
		},
		Fields: []modules.Field{
			{Name: "plan_id", Label: "Plan ID", Type: modules.FieldText, Required: true},
			{Name: "os_id", Label: "İşletim Sistemi ID", Type: modules.FieldText, Required: true},
			{Name: "server_group", Label: "Sunucu Grubu ID", Type: modules.FieldText, Default: "0"},
			{Name: "virt_type", Label: "Sanallaştırma", Type: modules.FieldDropdown,
				Options: []string{"kvm", "openvz", "lxc", "proxk", "proxl"}, Default: "kvm"},
			{Name: "ips", Label: "IP Sayısı", Type: modules.FieldNumber, Default: "1"},
		},
	}
}

const virtualizorDefaultPort = 4085

func (v *Virtualizor) call(ctx context.Context, cfg modules.ServerConfig, act string, params url.Values, out any) error {
	key := strings.TrimSpace(cfg.Username)
	pass := strings.TrimSpace(FirstNonEmpty(cfg.AccessHash, cfg.Password))
	if key == "" || pass == "" {
		return fmt.Errorf("%w: Virtualizor API anahtarı ve şifresi gerekli", modules.ErrNotConfigured)
	}

	q := url.Values{}
	for k, vals := range params {
		for _, val := range vals {
			q.Add(k, val)
		}
	}
	q.Set("act", act)
	q.Set("api", "json")
	q.Set("apikey", key)
	q.Set("apipass", pass)

	cl := modules.NewInsecureClient("virtualizor", 120*time.Second)
	cl.Action = act
	cl.Redact = []string{pass, key}

	resp, err := cl.Do(ctx, modules.Request{
		Method: "POST",
		URL:    cfg.BaseURL(virtualizorDefaultPort) + "/index.php",
		Query:  q,
		Action: act,
	})
	if err != nil {
		return err
	}
	if !resp.OK() {
		return &modules.RemoteError{Module: "virtualizor", Action: act, Status: resp.Status,
			Message: truncatePlesk(resp.Text())}
	}

	// Virtualizor reports failures inside a 200 response, in an "error" key
	// that is sometimes an object and sometimes a list.
	var envelope struct {
		Error any `json:"error"`
		Done  any `json:"done"`
	}
	if err := resp.JSON(&envelope); err == nil {
		if msg := virtErrors(envelope.Error); msg != "" {
			return &modules.RemoteError{Module: "virtualizor", Action: act, Message: msg}
		}
	}
	if out != nil {
		return resp.JSON(out)
	}
	return nil
}

func virtErrors(e any) string {
	switch t := e.(type) {
	case nil:
		return ""
	case string:
		return t
	case []any:
		var parts []string
		for _, item := range t {
			parts = append(parts, fmt.Sprint(item))
		}
		return strings.Join(parts, "; ")
	case map[string]any:
		var parts []string
		for _, item := range t {
			parts = append(parts, fmt.Sprint(item))
		}
		return strings.Join(parts, "; ")
	}
	return ""
}

// TestConnection verifies the API credentials.
func (v *Virtualizor) TestConnection(ctx context.Context, cfg modules.ServerConfig) (modules.ServerStatus, error) {
	var out struct {
		VS map[string]any `json:"vs"`
	}
	if err := v.call(ctx, cfg, "vs", nil, &out); err != nil {
		return modules.ServerStatus{Reachable: false, Message: err.Error()}, err
	}
	return modules.ServerStatus{
		Reachable:      true,
		Message:        "Virtualizor bağlantısı başarılı",
		ActiveAccounts: len(out.VS),
	}, nil
}

// Create provisions a new virtual server.
func (v *Virtualizor) Create(ctx context.Context, req modules.AccountRequest) (modules.AccountResult, error) {
	p := req.Params
	hostname := sanitizeHostname(FirstNonEmpty(req.Domain, "vps"))

	params := url.Values{
		"virt":       {p.StrOr("virt_type", "kvm")},
		"user_email": {req.Email},
		"user_pass":  {req.Password},
		"hostname":   {hostname},
		"rootpass":   {req.Password},
		"osid":       {p.Str("os_id")},
		"plid":       {p.Str("plan_id")},
		"ips":        {strconv.Itoa(p.Int("ips", 1))},
		"addvps":     {"1"},
	}
	if g := p.Str("server_group"); g != "" && g != "0" {
		params.Set("sgid", g)
	}
	// Configurable options override the plan's resources when present.
	for optKey, apiKey := range map[string]string{
		"cpu": "cores", "memory": "ram", "disk": "space", "bandwidth": "bandwidth",
	} {
		if val, ok := req.ConfigOptions[optKey]; ok && strings.TrimSpace(val) != "" {
			params.Set(apiKey, val)
		}
	}

	var out struct {
		VPSID any `json:"vpsid"`
		Done  any `json:"done"`
		IPs   any `json:"ips"`
	}
	if err := v.call(ctx, req.Server, "addvs", params, &out); err != nil {
		return modules.AccountResult{}, err
	}

	vpsID := fmt.Sprint(out.VPSID)
	if vpsID == "" || vpsID == "<nil>" || vpsID == "0" {
		return modules.AccountResult{}, modules.Remote("virtualizor", "addvs", "VPS kimliği alınamadı")
	}

	res := modules.AccountResult{
		RemoteID: vpsID,
		Username: "root",
		Password: req.Password,
		Message:  "Virtualizor sunucusu oluşturuldu (VPSID " + vpsID + ")",
		Extra:    map[string]string{"hostname": hostname},
	}
	if ips, ok := out.IPs.(map[string]any); ok {
		for _, ip := range ips {
			res.IPAddress = fmt.Sprint(ip)
			break
		}
	}
	return res, nil
}

// Suspend disables the virtual server.
func (v *Virtualizor) Suspend(ctx context.Context, req modules.AccountRequest) error {
	return v.call(ctx, req.Server, "vs", url.Values{"suspend": {req.RemoteID}}, nil)
}

// Unsuspend re-enables the virtual server.
func (v *Virtualizor) Unsuspend(ctx context.Context, req modules.AccountRequest) error {
	return v.call(ctx, req.Server, "vs", url.Values{"unsuspend": {req.RemoteID}}, nil)
}

// Terminate destroys the virtual server.
func (v *Virtualizor) Terminate(ctx context.Context, req modules.AccountRequest) error {
	return v.call(ctx, req.Server, "vs", url.Values{"delete": {req.RemoteID}}, nil)
}

// ChangePackage moves the server onto a different plan.
func (v *Virtualizor) ChangePackage(ctx context.Context, req modules.AccountRequest) error {
	plan := FirstNonEmpty(req.NewPackage, req.Params.Str("plan_id"))
	if plan == "" {
		return fmt.Errorf("%w: hedef plan belirtilmedi", modules.ErrNotConfigured)
	}
	return v.call(ctx, req.Server, "managevps", url.Values{
		"vpsid": {req.RemoteID}, "plid": {plan}, "editvps": {"1"},
	}, nil)
}

// ChangePassword sets a new root password on the guest.
func (v *Virtualizor) ChangePassword(ctx context.Context, req modules.AccountRequest) error {
	return v.call(ctx, req.Server, "managevps", url.Values{
		"vpsid": {req.RemoteID}, "rootpass": {req.Password}, "editvps": {"1"},
	}, nil)
}

// Boot powers the guest on.
func (v *Virtualizor) Boot(ctx context.Context, req modules.AccountRequest) error {
	return v.call(ctx, req.Server, "start", url.Values{"vpsid": {req.RemoteID}}, nil)
}

// Shutdown powers the guest off.
func (v *Virtualizor) Shutdown(ctx context.Context, req modules.AccountRequest) error {
	return v.call(ctx, req.Server, "stop", url.Values{"vpsid": {req.RemoteID}}, nil)
}

// Reboot restarts the guest.
func (v *Virtualizor) Reboot(ctx context.Context, req modules.AccountRequest) error {
	return v.call(ctx, req.Server, "restart", url.Values{"vpsid": {req.RemoteID}}, nil)
}

// Reinstall rebuilds the guest with a new operating system template.
func (v *Virtualizor) Reinstall(ctx context.Context, req modules.AccountRequest, osTemplate string) error {
	osID := FirstNonEmpty(osTemplate, req.Params.Str("os_id"))
	return v.call(ctx, req.Server, "rebuild", url.Values{
		"vpsid": {req.RemoteID}, "osid": {osID},
		"newpass": {req.Password}, "conf": {req.Password}, "reinsos": {"1"},
	}, nil)
}

// ConsoleURL returns a VNC console link for the guest.
func (v *Virtualizor) ConsoleURL(ctx context.Context, req modules.AccountRequest) (string, error) {
	var out struct {
		Info struct {
			Host string `json:"vncip"`
			Port any    `json:"vncport"`
			Pass string `json:"vncpass"`
		} `json:"info"`
	}
	if err := v.call(ctx, req.Server, "vnc", url.Values{"novnc": {req.RemoteID}}, &out); err != nil {
		return "", err
	}
	if out.Info.Host == "" {
		return "", modules.Remote("virtualizor", "vnc", "konsol bilgisi alınamadı")
	}
	return fmt.Sprintf("%s/novnc/vnc.html?host=%s&port=%v&password=%s",
		req.Server.BaseURL(virtualizorDefaultPort), out.Info.Host, out.Info.Port, out.Info.Pass), nil
}

// ListPackages enumerates Virtualizor plans.
func (v *Virtualizor) ListPackages(ctx context.Context, cfg modules.ServerConfig) ([]modules.RemotePackage, error) {
	var out struct {
		Plans map[string]struct {
			PlanName string `json:"plan_name"`
			PlID     any    `json:"plid"`
			RAM      any    `json:"ram"`
			Space    any    `json:"space"`
		} `json:"plans"`
	}
	if err := v.call(ctx, cfg, "plans", nil, &out); err != nil {
		return nil, err
	}
	pkgs := make([]modules.RemotePackage, 0, len(out.Plans))
	for id, p := range out.Plans {
		pkgs = append(pkgs, modules.RemotePackage{
			ID:    id,
			Name:  p.PlanName,
			Notes: fmt.Sprintf("RAM %v MB / Disk %v GB", p.RAM, p.Space),
		})
	}
	return pkgs, nil
}
