package provisioning

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/smartcp/smartcp/internal/modules"
)

func init() { modules.RegisterServer(&CyberPanel{}) }

// CyberPanel drives CyberPanel (OpenLiteSpeed / LiteSpeed) through its JSON API.
// It replaces the community WHMCS CyberPanel provisioning module.
type CyberPanel struct{}

// Meta describes the module to the admin UI.
func (c *CyberPanel) Meta() modules.Meta {
	return modules.Meta{
		Name:            "cyberpanel",
		DisplayName:     "CyberPanel",
		Kind:            modules.KindServer,
		Version:         "1.0.0",
		Author:          "Smart CP",
		Description:     "CyberPanel sunucularında web sitesi ve paket yönetimi.",
		WHMCSEquivalent: []string{"cyberpanel"},
		Capabilities: []string{
			modules.CapCreate, modules.CapSuspend, modules.CapUnsuspend,
			modules.CapTerminate, modules.CapChangePackage, modules.CapChangePassword, modules.CapSSO,
		},
		Fields: []modules.Field{
			{Name: "package", Label: "CyberPanel Paketi", Type: modules.FieldText, Required: true},
			{Name: "php_version", Label: "PHP Sürümü", Type: modules.FieldDropdown,
				Options: []string{"PHP 7.4", "PHP 8.0", "PHP 8.1", "PHP 8.2", "PHP 8.3"}, Default: "PHP 8.2"},
			{Name: "acl", Label: "ACL", Type: modules.FieldText, Default: "user"},
			{Name: "ssl", Label: "Otomatik SSL", Type: modules.FieldCheckbox, Default: "1"},
			{Name: "dkim", Label: "DKIM Etkinleştir", Type: modules.FieldCheckbox},
			{Name: "open_basedir", Label: "open_basedir Koruması", Type: modules.FieldCheckbox, Default: "1"},
		},
	}
}

const cyberPanelDefaultPort = 8090

func (c *CyberPanel) call(ctx context.Context, cfg modules.ServerConfig, endpoint string, payload map[string]any) (map[string]any, error) {
	user := FirstNonEmpty(modules.Params(cfg.Settings).Str("username"), cfg.Username, "admin")
	pass := FirstNonEmpty(cfg.AccessHash, cfg.Password)
	if pass == "" {
		return nil, fmt.Errorf("%w: CyberPanel admin şifresi gerekli", modules.ErrNotConfigured)
	}

	body := map[string]any{"adminUser": user, "adminPass": pass}
	for k, v := range payload {
		body[k] = v
	}

	cl := modules.NewInsecureClient("cyberpanel", 90*time.Second)
	cl.Action = endpoint
	cl.Redact = []string{pass}

	var out map[string]any
	resp, err := cl.Do(ctx, modules.Request{
		Method: "POST",
		URL:    cfg.BaseURL(cyberPanelDefaultPort) + "/api/" + endpoint,
		JSON:   body,
		Action: endpoint,
	})
	if err != nil {
		return nil, err
	}
	if !resp.OK() {
		return nil, &modules.RemoteError{Module: "cyberpanel", Action: endpoint,
			Status: resp.Status, Message: truncatePlesk(resp.Text())}
	}
	if err := resp.JSON(&out); err != nil {
		return nil, err
	}
	if !cyberOK(out) {
		msg := firstString(out, "error_message", "errorMessage", "errorMsg")
		if msg == "" || strings.EqualFold(msg, "none") {
			msg = "işlem başarısız"
		}
		return out, &modules.RemoteError{Module: "cyberpanel", Action: endpoint, Message: msg}
	}
	return out, nil
}

func cyberOK(m map[string]any) bool {
	for _, key := range []string{"status", "createWebSiteStatus", "websiteDeleteStatus",
		"websiteStatus", "changePackage", "passwordChanged", "verifyConn", "loginStatus"} {
		if v, ok := m[key]; ok {
			return truthy(v)
		}
	}
	return false
}

func firstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k].(string); ok && v != "" {
			return v
		}
	}
	return ""
}

// TestConnection verifies the CyberPanel credentials.
func (c *CyberPanel) TestConnection(ctx context.Context, cfg modules.ServerConfig) (modules.ServerStatus, error) {
	if _, err := c.call(ctx, cfg, "verifyConn", nil); err != nil {
		return modules.ServerStatus{Reachable: false, Message: err.Error()}, err
	}
	return modules.ServerStatus{Reachable: true, Message: "CyberPanel bağlantısı başarılı"}, nil
}

// Create provisions a new website.
func (c *CyberPanel) Create(ctx context.Context, req modules.AccountRequest) (modules.AccountResult, error) {
	p := req.Params
	username := req.Username
	if username == "" {
		username = DeriveUsername(req.Domain, 12, 0)
	}
	pkg := FirstNonEmpty(req.Package, p.Str("package"))
	if pkg == "" {
		return modules.AccountResult{}, fmt.Errorf("%w: CyberPanel paketi seçilmemiş", modules.ErrNotConfigured)
	}

	_, err := c.call(ctx, req.Server, "createWebsite", map[string]any{
		"domainName":    req.Domain,
		"ownerEmail":    req.Email,
		"packageName":   pkg,
		"websiteOwner":  username,
		"ownerPassword": req.Password,
		"acl":           p.StrOr("acl", "user"),
		"php":           strings.TrimPrefix(p.StrOr("php_version", "PHP 8.2"), "PHP "),
		"ssl":           boolInt(p.Bool("ssl")),
		"dkimCheck":     boolInt(p.Bool("dkim")),
		"openBasedir":   boolInt(p.Bool("open_basedir")),
	})
	if err != nil {
		return modules.AccountResult{}, err
	}
	return modules.AccountResult{
		RemoteID: req.Domain,
		Username: username,
		Password: req.Password,
		Message:  "CyberPanel sitesi oluşturuldu: " + req.Domain,
	}, nil
}

// Suspend disables a website.
func (c *CyberPanel) Suspend(ctx context.Context, req modules.AccountRequest) error {
	_, err := c.call(ctx, req.Server, "submitWebsiteStatus", map[string]any{
		"websiteName": c.site(req), "state": "SUSPEND",
	})
	return err
}

// Unsuspend re-enables a website.
func (c *CyberPanel) Unsuspend(ctx context.Context, req modules.AccountRequest) error {
	_, err := c.call(ctx, req.Server, "submitWebsiteStatus", map[string]any{
		"websiteName": c.site(req), "state": "UNSUSPEND",
	})
	return err
}

// Terminate deletes a website and its data.
func (c *CyberPanel) Terminate(ctx context.Context, req modules.AccountRequest) error {
	_, err := c.call(ctx, req.Server, "deleteWebsite", map[string]any{"domainName": c.site(req)})
	return err
}

// ChangePackage moves a website onto a different package.
func (c *CyberPanel) ChangePackage(ctx context.Context, req modules.AccountRequest) error {
	pkg := FirstNonEmpty(req.NewPackage, req.Package, req.Params.Str("package"))
	if pkg == "" {
		return fmt.Errorf("%w: hedef paket belirtilmedi", modules.ErrNotConfigured)
	}
	_, err := c.call(ctx, req.Server, "changePackage", map[string]any{
		"websiteName": c.site(req), "packageName": pkg,
	})
	return err
}

// ChangePassword sets a new panel password for the site owner.
func (c *CyberPanel) ChangePassword(ctx context.Context, req modules.AccountRequest) error {
	if req.Password == "" {
		return fmt.Errorf("cyberpanel: yeni şifre boş olamaz")
	}
	_, err := c.call(ctx, req.Server, "changeUserPassAPI", map[string]any{
		"websiteOwner":  FirstNonEmpty(req.Username, c.site(req)),
		"ownerPassword": req.Password,
	})
	return err
}

// LoginLink returns a CyberPanel single sign-on URL.
func (c *CyberPanel) LoginLink(ctx context.Context, req modules.AccountRequest) (string, error) {
	out, err := c.call(ctx, req.Server, "loginAsUser", map[string]any{
		"childDomain": c.site(req),
	})
	if err != nil {
		return req.Server.BaseURL(cyberPanelDefaultPort), nil
	}
	if u := firstString(out, "loginURL", "url", "token"); u != "" {
		if strings.HasPrefix(u, "http") {
			return u, nil
		}
		return req.Server.BaseURL(cyberPanelDefaultPort) + "/" + strings.TrimPrefix(u, "/"), nil
	}
	return req.Server.BaseURL(cyberPanelDefaultPort), nil
}

func (c *CyberPanel) site(req modules.AccountRequest) string {
	return FirstNonEmpty(req.RemoteID, req.Domain)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
