package provisioning

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/smartcp/smartcp/internal/modules"
)

func init() { modules.RegisterServer(&VirtFusion{}) }

// VirtFusion drives the VirtFusion control panel through its REST API v1.
type VirtFusion struct{}

// Meta describes the module to the admin UI.
func (v *VirtFusion) Meta() modules.Meta {
	return modules.Meta{
		Name:            "virtfusion",
		DisplayName:     "VirtFusion",
		Kind:            modules.KindServer,
		Version:         "1.0.0",
		Author:          "Smart CP",
		Description:     "VirtFusion üzerinde KVM sunucu sağlama, güç yönetimi ve konsol.",
		WHMCSEquivalent: []string{"virtfusion"},
		Capabilities: []string{
			modules.CapCreate, modules.CapSuspend, modules.CapUnsuspend, modules.CapTerminate,
			modules.CapChangePackage, modules.CapReboot, modules.CapConsole,
			modules.CapReinstall, modules.CapSSO,
		},
		Fields: []modules.Field{
			{Name: "package_id", Label: "Paket ID", Type: modules.FieldNumber, Required: true},
			{Name: "hypervisor_group_id", Label: "Hypervisor Grup ID", Type: modules.FieldNumber, Required: true},
			{Name: "os_template_id", Label: "OS Şablon ID", Type: modules.FieldNumber},
			{Name: "ipv4", Label: "IPv4 Adet", Type: modules.FieldNumber, Default: "1"},
			{Name: "ssh_keys", Label: "SSH Anahtarlarını Aktar", Type: modules.FieldCheckbox},
		},
	}
}

const virtFusionDefaultPort = 443

func (v *VirtFusion) call(ctx context.Context, cfg modules.ServerConfig, method, path string, body any, out any) error {
	token := strings.TrimSpace(FirstNonEmpty(cfg.AccessHash, cfg.Password))
	if token == "" {
		return fmt.Errorf("%w: VirtFusion API belirteci gerekli", modules.ErrNotConfigured)
	}
	cl := modules.NewInsecureClient("virtfusion", 120*time.Second)
	cl.Action = path
	cl.Redact = []string{token}

	resp, err := cl.Do(ctx, modules.Request{
		Method: method,
		URL:    cfg.BaseURL(virtFusionDefaultPort) + "/api/v1" + path,
		Headers: map[string]string{
			"Authorization": "Bearer " + token,
			"Accept":        "application/json",
		},
		JSON:   body,
		Action: path,
	})
	if err != nil {
		return err
	}
	if !resp.OK() {
		return &modules.RemoteError{Module: "virtfusion", Action: path, Status: resp.Status,
			Message: truncatePlesk(resp.Text())}
	}
	if out != nil {
		return resp.JSON(out)
	}
	return nil
}

// TestConnection verifies the API token.
func (v *VirtFusion) TestConnection(ctx context.Context, cfg modules.ServerConfig) (modules.ServerStatus, error) {
	var out struct {
		Data []struct {
			ID int `json:"id"`
		} `json:"data"`
	}
	if err := v.call(ctx, cfg, "GET", "/servers?results=1", nil, &out); err != nil {
		return modules.ServerStatus{Reachable: false, Message: err.Error()}, err
	}
	return modules.ServerStatus{Reachable: true, Message: "VirtFusion bağlantısı başarılı"}, nil
}

// Create provisions and builds a new server.
func (v *VirtFusion) Create(ctx context.Context, req modules.AccountRequest) (modules.AccountResult, error) {
	p := req.Params

	// VirtFusion links servers to its own users, keyed by an external id so a
	// Smart CP client always maps to the same panel user.
	var user struct {
		Data struct {
			ID int `json:"id"`
		} `json:"data"`
	}
	extID := strconv.FormatUint(uint64(req.ClientID), 10)
	if err := v.call(ctx, req.Server, "POST", "/users", map[string]any{
		"name":          strings.TrimSpace(req.FirstName + " " + req.LastName),
		"email":         req.Email,
		"extRelationId": req.ClientID,
	}, &user); err != nil || user.Data.ID == 0 {
		// The user may already exist; look it up by external relation id.
		var lookup struct {
			Data struct {
				ID int `json:"id"`
			} `json:"data"`
		}
		if lErr := v.call(ctx, req.Server, "GET", "/users/"+extID+"/byExtRelation", nil, &lookup); lErr != nil {
			if err != nil {
				return modules.AccountResult{}, err
			}
			return modules.AccountResult{}, lErr
		}
		user.Data.ID = lookup.Data.ID
	}

	var created struct {
		Data struct {
			ID   int    `json:"id"`
			UUID string `json:"uuid"`
		} `json:"data"`
	}
	if err := v.call(ctx, req.Server, "POST", "/servers", map[string]any{
		"packageId":    p.Int("package_id", 0),
		"userId":       user.Data.ID,
		"hypervisorId": p.Int("hypervisor_group_id", 0),
		"ipv4":         p.Int("ipv4", 1),
		"hostname":     sanitizeHostname(req.Domain),
	}, &created); err != nil {
		return modules.AccountResult{}, err
	}
	if created.Data.ID == 0 {
		return modules.AccountResult{}, modules.Remote("virtfusion", "create", "sunucu kimliği alınamadı")
	}

	serverID := strconv.Itoa(created.Data.ID)
	// Building installs the operating system; without it the server stays empty.
	if osID := p.Int("os_template_id", 0); osID > 0 {
		_ = v.call(ctx, req.Server, "POST", "/servers/"+serverID+"/build", map[string]any{
			"operatingSystemId": osID,
			"name":              sanitizeHostname(req.Domain),
			"hostname":          sanitizeHostname(req.Domain),
			"vnc":               true,
			"sshKeys":           p.Bool("ssh_keys"),
		}, nil)
	}

	return modules.AccountResult{
		RemoteID: serverID,
		Username: "root",
		Password: req.Password,
		Message:  "VirtFusion sunucusu oluşturuldu (ID " + serverID + ")",
		Extra:    map[string]string{"uuid": created.Data.UUID, "user_id": strconv.Itoa(user.Data.ID)},
	}, nil
}

// Suspend disables the server.
func (v *VirtFusion) Suspend(ctx context.Context, req modules.AccountRequest) error {
	return v.call(ctx, req.Server, "POST", "/servers/"+req.RemoteID+"/suspend", nil, nil)
}

// Unsuspend re-enables the server.
func (v *VirtFusion) Unsuspend(ctx context.Context, req modules.AccountRequest) error {
	return v.call(ctx, req.Server, "POST", "/servers/"+req.RemoteID+"/unsuspend", nil, nil)
}

// Terminate deletes the server.
func (v *VirtFusion) Terminate(ctx context.Context, req modules.AccountRequest) error {
	return v.call(ctx, req.Server, "DELETE", "/servers/"+req.RemoteID+"?delay=0", nil, nil)
}

// ChangePackage moves the server onto a different package.
func (v *VirtFusion) ChangePackage(ctx context.Context, req modules.AccountRequest) error {
	pkg := FirstNonEmpty(req.NewPackage, strconv.Itoa(req.Params.Int("package_id", 0)))
	if pkg == "" || pkg == "0" {
		return fmt.Errorf("%w: hedef paket belirtilmedi", modules.ErrNotConfigured)
	}
	return v.call(ctx, req.Server, "PUT", "/servers/"+req.RemoteID+"/package/"+pkg, nil, nil)
}

// ChangePassword is not exposed by the VirtFusion API; guests are rebuilt or
// managed over SSH instead.
func (v *VirtFusion) ChangePassword(ctx context.Context, req modules.AccountRequest) error {
	return modules.ErrNotSupported
}

// Boot powers the server on.
func (v *VirtFusion) Boot(ctx context.Context, req modules.AccountRequest) error {
	return v.call(ctx, req.Server, "POST", "/servers/"+req.RemoteID+"/power/boot", nil, nil)
}

// Shutdown powers the server off.
func (v *VirtFusion) Shutdown(ctx context.Context, req modules.AccountRequest) error {
	return v.call(ctx, req.Server, "POST", "/servers/"+req.RemoteID+"/power/shutdown", nil, nil)
}

// Reboot restarts the server.
func (v *VirtFusion) Reboot(ctx context.Context, req modules.AccountRequest) error {
	return v.call(ctx, req.Server, "POST", "/servers/"+req.RemoteID+"/power/restart", nil, nil)
}

// Reinstall rebuilds the server with a new operating system.
func (v *VirtFusion) Reinstall(ctx context.Context, req modules.AccountRequest, osTemplate string) error {
	osID := req.Params.Int("os_template_id", 0)
	if osTemplate != "" {
		if n, err := strconv.Atoi(osTemplate); err == nil {
			osID = n
		}
	}
	return v.call(ctx, req.Server, "POST", "/servers/"+req.RemoteID+"/build", map[string]any{
		"operatingSystemId": osID,
		"hostname":          sanitizeHostname(req.Domain),
		"vnc":               true,
	}, nil)
}

// ConsoleURL returns a VNC console link for the server.
func (v *VirtFusion) ConsoleURL(ctx context.Context, req modules.AccountRequest) (string, error) {
	var out struct {
		Data struct {
			IP       string `json:"ip"`
			Port     int    `json:"port"`
			Hostname string `json:"hostname"`
		} `json:"data"`
	}
	if err := v.call(ctx, req.Server, "POST", "/servers/"+req.RemoteID+"/vnc", nil, &out); err != nil {
		return "", err
	}
	host := FirstNonEmpty(out.Data.Hostname, out.Data.IP)
	if host == "" {
		return "", modules.Remote("virtfusion", "vnc", "konsol bilgisi alınamadı")
	}
	return fmt.Sprintf("https://%s:%d/", host, out.Data.Port), nil
}

// LoginLink returns a VirtFusion single sign-on URL for the owning user.
func (v *VirtFusion) LoginLink(ctx context.Context, req modules.AccountRequest) (string, error) {
	var out struct {
		Data struct {
			Endpoint string `json:"endpoint_complete"`
		} `json:"data"`
	}
	extID := strconv.FormatUint(uint64(req.ClientID), 10)
	if err := v.call(ctx, req.Server, "POST", "/users/"+extID+"/byExtRelation/authenticationTokens", nil, &out); err != nil {
		return "", err
	}
	if out.Data.Endpoint == "" {
		return "", modules.Remote("virtfusion", "sso", "oturum bağlantısı alınamadı")
	}
	if strings.HasPrefix(out.Data.Endpoint, "http") {
		return out.Data.Endpoint, nil
	}
	return req.Server.BaseURL(virtFusionDefaultPort) + out.Data.Endpoint, nil
}
