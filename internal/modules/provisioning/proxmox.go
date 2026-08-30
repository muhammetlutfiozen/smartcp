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

func init() { modules.RegisterServer(&Proxmox{}) }

// Proxmox drives Proxmox VE through its API v2 using an API token, creating
// either LXC containers or KVM virtual machines from a template.
type Proxmox struct{}

// Meta describes the module to the admin UI.
func (p *Proxmox) Meta() modules.Meta {
	return modules.Meta{
		Name:            "proxmox",
		DisplayName:     "Proxmox VE",
		Kind:            modules.KindServer,
		Version:         "1.0.0",
		Author:          "Smart CP",
		Description:     "Proxmox VE üzerinde LXC konteyner ve KVM sunucu sağlama, güç yönetimi ve konsol erişimi.",
		WHMCSEquivalent: []string{"proxmox", "proxmoxvps"},
		Capabilities: []string{
			modules.CapCreate, modules.CapSuspend, modules.CapUnsuspend, modules.CapTerminate,
			modules.CapChangePackage, modules.CapChangePassword,
			modules.CapReboot, modules.CapConsole, modules.CapReinstall, modules.CapStats,
		},
		Fields: []modules.Field{
			{Name: "node", Label: "Node Adı", Type: modules.FieldText, Required: true, Default: "pve"},
			{Name: "vm_type", Label: "Sanallaştırma Tipi", Type: modules.FieldDropdown,
				Options: []string{"lxc", "qemu"}, Default: "lxc"},
			{Name: "template", Label: "Şablon / OS Template", Type: modules.FieldText, Required: true,
				Description: "LXC için local:vztmpl/debian-12-standard_amd64.tar.zst, KVM için klonlanacak şablon VMID."},
			{Name: "storage", Label: "Depolama Havuzu", Type: modules.FieldText, Default: "local-lvm"},
			{Name: "bridge", Label: "Ağ Köprüsü", Type: modules.FieldText, Default: "vmbr0"},
			{Name: "cores", Label: "vCPU Çekirdek", Type: modules.FieldNumber, Default: "2"},
			{Name: "memory", Label: "RAM (MB)", Type: modules.FieldNumber, Default: "2048"},
			{Name: "swap", Label: "Swap (MB)", Type: modules.FieldNumber, Default: "512"},
			{Name: "disk", Label: "Disk (GB)", Type: modules.FieldNumber, Default: "20"},
			{Name: "bandwidth_limit", Label: "Ağ Hızı (MB/s)", Type: modules.FieldNumber, Default: "0"},
			{Name: "vmid_start", Label: "Başlangıç VMID", Type: modules.FieldNumber, Default: "0",
				Description: "0 ise küme sıradaki boş ID'yi verir."},
			{Name: "start_on_create", Label: "Oluşturunca Başlat", Type: modules.FieldCheckbox, Default: "1"},
		},
	}
}

const proxmoxDefaultPort = 8006

func (p *Proxmox) headers(cfg modules.ServerConfig) (map[string]string, error) {
	token := strings.TrimSpace(cfg.AccessHash)
	if token == "" {
		return nil, fmt.Errorf("%w: Proxmox API token (user@realm!id=uuid) gerekli", modules.ErrNotConfigured)
	}
	// Accept the token either fully qualified or as id=secret plus a username.
	if !strings.Contains(token, "!") && cfg.Username != "" {
		token = cfg.Username + "!" + token
	}
	return map[string]string{"Authorization": "PVEAPIToken=" + token}, nil
}

func (p *Proxmox) call(ctx context.Context, cfg modules.ServerConfig, method, path string, form url.Values, out any) error {
	headers, err := p.headers(cfg)
	if err != nil {
		return err
	}
	cl := modules.NewInsecureClient("proxmox", 120*time.Second)
	cl.Action = method + " " + path
	cl.Redact = []string{cfg.AccessHash}

	req := modules.Request{
		Method:  method,
		URL:     cfg.BaseURL(proxmoxDefaultPort) + "/api2/json" + path,
		Headers: headers,
		Action:  path,
	}
	if method == "GET" {
		req.Query = form
	} else if form != nil {
		req.Form = form
	}

	resp, err := cl.Do(ctx, req)
	if err != nil {
		return err
	}
	if !resp.OK() {
		return &modules.RemoteError{Module: "proxmox", Action: path, Status: resp.Status,
			Message: truncatePlesk(resp.Text())}
	}
	if out != nil {
		return resp.JSON(out)
	}
	return nil
}

// TestConnection verifies the API token and reports cluster health.
func (p *Proxmox) TestConnection(ctx context.Context, cfg modules.ServerConfig) (modules.ServerStatus, error) {
	var version struct {
		Data struct {
			Version string `json:"version"`
			Release string `json:"release"`
		} `json:"data"`
	}
	if err := p.call(ctx, cfg, "GET", "/version", nil, &version); err != nil {
		return modules.ServerStatus{Reachable: false, Message: err.Error()}, err
	}

	status := modules.ServerStatus{
		Reachable: true,
		Version:   version.Data.Version,
		Message:   "Proxmox VE " + version.Data.Version + " bağlantısı başarılı",
	}

	var nodes struct {
		Data []struct {
			Node   string  `json:"node"`
			CPU    float64 `json:"cpu"`
			MaxMem int64   `json:"maxmem"`
			Mem    int64   `json:"mem"`
		} `json:"data"`
	}
	if err := p.call(ctx, cfg, "GET", "/nodes", nil, &nodes); err == nil && len(nodes.Data) > 0 {
		n := nodes.Data[0]
		status.LoadAverage = fmt.Sprintf("CPU %%%.1f", n.CPU*100)
		if n.MaxMem > 0 {
			status.DiskUsedPct = int(float64(n.Mem) / float64(n.MaxMem) * 100)
		}
	}
	return status, nil
}

func (p *Proxmox) node(req modules.AccountRequest) string {
	return req.Params.StrOr("node", "pve")
}

func (p *Proxmox) vmType(req modules.AccountRequest) string {
	t := req.Params.StrOr("vm_type", "lxc")
	if t != "qemu" {
		return "lxc"
	}
	return "qemu"
}

// nextVMID asks the cluster for a free VMID, honouring a configured floor.
func (p *Proxmox) nextVMID(ctx context.Context, req modules.AccountRequest) (int, error) {
	var out struct {
		Data any `json:"data"`
	}
	if err := p.call(ctx, req.Server, "GET", "/cluster/nextid", nil, &out); err != nil {
		return 0, err
	}
	id := 0
	switch v := out.Data.(type) {
	case float64:
		id = int(v)
	case string:
		id, _ = strconv.Atoi(v)
	}
	if id == 0 {
		return 0, modules.Remote("proxmox", "nextid", "boş VMID alınamadı")
	}
	if floor := req.Params.Int("vmid_start", 0); floor > id {
		id = floor
	}
	return id, nil
}

// Create provisions a container or virtual machine.
func (p *Proxmox) Create(ctx context.Context, req modules.AccountRequest) (modules.AccountResult, error) {
	prm := req.Params
	vmid, err := p.nextVMID(ctx, req)
	if err != nil {
		return modules.AccountResult{}, err
	}

	node := p.node(req)
	hostname := sanitizeHostname(FirstNonEmpty(req.Domain, "vps-"+strconv.Itoa(vmid)))
	cores := optInt(req.ConfigOptions, "cpu", prm.Int("cores", 2))
	memory := optInt(req.ConfigOptions, "memory", prm.Int("memory", 2048))
	diskGB := optInt(req.ConfigOptions, "disk", prm.Int("disk", 20))

	form := url.Values{}
	form.Set("vmid", strconv.Itoa(vmid))
	form.Set("cores", strconv.Itoa(cores))
	form.Set("memory", strconv.Itoa(memory))

	netRate := ""
	if r := prm.Int("bandwidth_limit", 0); r > 0 {
		netRate = ",rate=" + strconv.Itoa(r)
	}

	if p.vmType(req) == "lxc" {
		template := prm.Str("template")
		if template == "" {
			return modules.AccountResult{}, fmt.Errorf("%w: LXC şablonu belirtilmedi", modules.ErrNotConfigured)
		}
		form.Set("ostemplate", template)
		form.Set("hostname", hostname)
		form.Set("password", req.Password)
		form.Set("swap", strconv.Itoa(prm.Int("swap", 512)))
		form.Set("rootfs", fmt.Sprintf("%s:%d", prm.StrOr("storage", "local-lvm"), diskGB))
		form.Set("net0", fmt.Sprintf("name=eth0,bridge=%s,ip=dhcp%s", prm.StrOr("bridge", "vmbr0"), netRate))
		form.Set("unprivileged", "1")
		form.Set("start", boolArg(prm.Bool("start_on_create")))

		if err := p.call(ctx, req.Server, "POST", "/nodes/"+node+"/lxc", form, nil); err != nil {
			return modules.AccountResult{}, err
		}
	} else {
		// KVM guests are cloned from a template VMID, which is how Proxmox
		// expects prebuilt operating system images to be deployed.
		tmplID := prm.Str("template")
		if tmplID == "" {
			return modules.AccountResult{}, fmt.Errorf("%w: KVM şablon VMID'si belirtilmedi", modules.ErrNotConfigured)
		}
		clone := url.Values{
			"newid":  {strconv.Itoa(vmid)},
			"name":   {hostname},
			"full":   {"1"},
			"target": {node},
		}
		if s := prm.Str("storage"); s != "" {
			clone.Set("storage", s)
		}
		if err := p.call(ctx, req.Server, "POST", "/nodes/"+node+"/qemu/"+tmplID+"/clone", clone, nil); err != nil {
			return modules.AccountResult{}, err
		}
		// Resize and reconfigure after the clone finishes.
		cfgForm := url.Values{
			"cores":  {strconv.Itoa(cores)},
			"memory": {strconv.Itoa(memory)},
			"net0":   {fmt.Sprintf("virtio,bridge=%s%s", prm.StrOr("bridge", "vmbr0"), netRate)},
		}
		if err := p.call(ctx, req.Server, "PUT", "/nodes/"+node+"/qemu/"+strconv.Itoa(vmid)+"/config", cfgForm, nil); err != nil {
			return modules.AccountResult{}, err
		}
		if prm.Bool("start_on_create") {
			_ = p.call(ctx, req.Server, "POST", "/nodes/"+node+"/qemu/"+strconv.Itoa(vmid)+"/status/start", nil, nil)
		}
	}

	return modules.AccountResult{
		RemoteID: strconv.Itoa(vmid),
		Username: "root",
		Password: req.Password,
		Message:  fmt.Sprintf("Proxmox %s oluşturuldu (VMID %d)", strings.ToUpper(p.vmType(req)), vmid),
		Extra:    map[string]string{"node": node, "vmid": strconv.Itoa(vmid), "hostname": hostname},
	}, nil
}

func (p *Proxmox) resource(req modules.AccountRequest) string {
	return "/nodes/" + p.node(req) + "/" + p.vmType(req) + "/" + req.RemoteID
}

// Suspend stops the guest.
func (p *Proxmox) Suspend(ctx context.Context, req modules.AccountRequest) error {
	return p.call(ctx, req.Server, "POST", p.resource(req)+"/status/stop", nil, nil)
}

// Unsuspend starts the guest again.
func (p *Proxmox) Unsuspend(ctx context.Context, req modules.AccountRequest) error {
	return p.call(ctx, req.Server, "POST", p.resource(req)+"/status/start", nil, nil)
}

// Terminate stops and destroys the guest.
func (p *Proxmox) Terminate(ctx context.Context, req modules.AccountRequest) error {
	// A running guest cannot be destroyed; stopping first is expected to fail
	// harmlessly when it is already down.
	_ = p.call(ctx, req.Server, "POST", p.resource(req)+"/status/stop", nil, nil)
	time.Sleep(2 * time.Second)
	return p.call(ctx, req.Server, "DELETE", p.resource(req), url.Values{
		"purge": {"1"}, "destroy-unreferenced-disks": {"1"},
	}, nil)
}

// ChangePackage applies new CPU, memory and disk limits.
func (p *Proxmox) ChangePackage(ctx context.Context, req modules.AccountRequest) error {
	prm := req.Params
	form := url.Values{
		"cores":  {strconv.Itoa(optInt(req.ConfigOptions, "cpu", prm.Int("cores", 2)))},
		"memory": {strconv.Itoa(optInt(req.ConfigOptions, "memory", prm.Int("memory", 2048)))},
	}
	if p.vmType(req) == "lxc" {
		form.Set("swap", strconv.Itoa(prm.Int("swap", 512)))
	}
	if err := p.call(ctx, req.Server, "PUT", p.resource(req)+"/config", form, nil); err != nil {
		return err
	}

	// Disk growth is a separate call and can only ever increase.
	if diskGB := optInt(req.ConfigOptions, "disk", prm.Int("disk", 0)); diskGB > 0 {
		disk := "rootfs"
		if p.vmType(req) == "qemu" {
			disk = "scsi0"
		}
		_ = p.call(ctx, req.Server, "PUT", p.resource(req)+"/resize", url.Values{
			"disk": {disk}, "size": {strconv.Itoa(diskGB) + "G"},
		}, nil)
	}
	return nil
}

// ChangePassword sets the guest root password. Proxmox supports this for LXC
// containers only; KVM guests need an agent, which this module does not assume.
func (p *Proxmox) ChangePassword(ctx context.Context, req modules.AccountRequest) error {
	if p.vmType(req) != "lxc" {
		return fmt.Errorf("%w: KVM misafirlerinde şifre değişimi desteklenmiyor", modules.ErrNotSupported)
	}
	return p.call(ctx, req.Server, "PUT", p.resource(req)+"/config",
		url.Values{"password": {req.Password}}, nil)
}

// Boot starts the guest.
func (p *Proxmox) Boot(ctx context.Context, req modules.AccountRequest) error {
	return p.call(ctx, req.Server, "POST", p.resource(req)+"/status/start", nil, nil)
}

// Shutdown requests a graceful shutdown.
func (p *Proxmox) Shutdown(ctx context.Context, req modules.AccountRequest) error {
	return p.call(ctx, req.Server, "POST", p.resource(req)+"/status/shutdown", nil, nil)
}

// Reboot restarts the guest.
func (p *Proxmox) Reboot(ctx context.Context, req modules.AccountRequest) error {
	return p.call(ctx, req.Server, "POST", p.resource(req)+"/status/reboot", nil, nil)
}

// Reinstall destroys and recreates the guest from a template.
func (p *Proxmox) Reinstall(ctx context.Context, req modules.AccountRequest, osTemplate string) error {
	if osTemplate != "" {
		req.Params = req.Params.Merge(modules.Params{"template": osTemplate})
	}
	if err := p.Terminate(ctx, req); err != nil {
		return err
	}
	_, err := p.Create(ctx, req)
	return err
}

// ConsoleURL returns a noVNC console link for the guest.
func (p *Proxmox) ConsoleURL(ctx context.Context, req modules.AccountRequest) (string, error) {
	var out struct {
		Data struct {
			Ticket string `json:"ticket"`
			Port   any    `json:"port"`
		} `json:"data"`
	}
	if err := p.call(ctx, req.Server, "POST", p.resource(req)+"/vncproxy",
		url.Values{"websocket": {"1"}}, &out); err != nil {
		return "", err
	}
	base := req.Server.BaseURL(proxmoxDefaultPort)
	return fmt.Sprintf("%s/?console=%s&novnc=1&vmid=%s&node=%s&resize=scale",
		base, p.vmType(req), req.RemoteID, p.node(req)), nil
}

// ListPackages enumerates the LXC templates available on the node.
func (p *Proxmox) ListPackages(ctx context.Context, cfg modules.ServerConfig) ([]modules.RemotePackage, error) {
	node := modules.Params(cfg.Settings).StrOr("node", "pve")
	var out struct {
		Data []struct {
			VolID  string `json:"volid"`
			Format string `json:"format"`
		} `json:"data"`
	}
	if err := p.call(ctx, cfg, "GET", "/nodes/"+node+"/storage/local/content",
		url.Values{"content": {"vztmpl"}}, &out); err != nil {
		return nil, err
	}
	pkgs := make([]modules.RemotePackage, 0, len(out.Data))
	for _, t := range out.Data {
		pkgs = append(pkgs, modules.RemotePackage{ID: t.VolID, Name: t.VolID})
	}
	return pkgs, nil
}

// optInt reads an integer from the configurable options, falling back to def.
func optInt(opts map[string]string, key string, def int) int {
	if opts == nil {
		return def
	}
	if v, ok := opts[key]; ok {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n > 0 {
			return n
		}
	}
	return def
}

// sanitizeHostname renders a domain as a valid guest hostname.
func sanitizeHostname(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '.':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	out := strings.Trim(b.String(), "-.")
	if out == "" {
		return "smartcp-guest"
	}
	if len(out) > 63 {
		out = out[:63]
	}
	return out
}
