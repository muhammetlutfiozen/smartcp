package modules

import "context"

// Server capability identifiers advertised in Meta.Capabilities.
const (
	CapCreate         = "create"
	CapSuspend        = "suspend"
	CapUnsuspend      = "unsuspend"
	CapTerminate      = "terminate"
	CapChangePackage  = "change_package"
	CapChangePassword = "change_password"
	CapUsage          = "usage"
	CapSSO            = "sso"
	CapAdminSSO       = "admin_sso"
	CapReboot         = "reboot"
	CapConsole        = "console"
	CapReinstall      = "reinstall"
	CapBackup         = "backup"
	CapStats          = "stats"
)

// ServerConfig carries the credentials of one provisioning target.
type ServerConfig struct {
	ID         uint
	Name       string
	Hostname   string
	IP         string
	Port       int
	Secure     bool
	Username   string
	Password   string // already decrypted
	AccessHash string // API token / key, already decrypted
	NS1, NS2   string
	NS3, NS4   string
	Settings   Params
}

// BaseURL renders the scheme, host and port for the server's API.
func (s ServerConfig) BaseURL(defaultPort int) string {
	scheme := "http"
	if s.Secure {
		scheme = "https"
	}
	host := s.Hostname
	if host == "" {
		host = s.IP
	}
	port := s.Port
	if port == 0 {
		port = defaultPort
	}
	return scheme + "://" + host + ":" + itoa(port)
}

// PanelAddress renders the server's address for a browser. Unlike BaseURL it
// leaves the port out when none is configured, so the scheme's default applies
// rather than a literal :0.
func (s ServerConfig) PanelAddress() string {
	scheme := "http"
	if s.Secure {
		scheme = "https"
	}
	host := s.Hostname
	if host == "" {
		host = s.IP
	}
	if s.Port == 0 {
		return scheme + "://" + host
	}
	return scheme + "://" + host + ":" + itoa(s.Port)
}

// AccountRequest is the payload for every provisioning action. It mirrors the
// WHMCS module parameter array, in typed form.
type AccountRequest struct {
	Server ServerConfig
	Params Params // product module settings merged with service overrides

	ServiceID    uint
	ClientID     uint
	ProductID    uint
	ProductName  string
	Domain       string
	Username     string
	Password     string
	Package      string // remote plan / package name
	BillingCycle string

	// Client identity, passed to panels that create their own user records.
	Email     string
	FirstName string
	LastName  string
	Company   string
	Phone     string
	Address   string
	City      string
	State     string
	PostCode  string
	Country   string

	// Configurable options and custom fields chosen at order time.
	ConfigOptions map[string]string
	CustomFields  map[string]string

	// RemoteID is the identifier previously returned by Create.
	RemoteID string
	// DedicatedIP is assigned when the product requires one.
	DedicatedIP string
	// NewPackage is set for change-package calls.
	NewPackage string
	// Reason carries a suspension reason.
	Reason string
}

// AccountResult is what a provisioning call reports back.
type AccountResult struct {
	RemoteID    string            `json:"remote_id,omitempty"`
	Username    string            `json:"username,omitempty"`
	Password    string            `json:"password,omitempty"`
	IPAddress   string            `json:"ip_address,omitempty"`
	Nameservers []string          `json:"nameservers,omitempty"`
	Message     string            `json:"message,omitempty"`
	Extra       map[string]string `json:"extra,omitempty"`
}

// Usage is a disk and bandwidth reading for one remote account.
type Usage struct {
	Username    string `json:"username"`
	Domain      string `json:"domain"`
	DiskUsedMB  int64  `json:"disk_used_mb"`
	DiskLimitMB int64  `json:"disk_limit_mb"`
	BWUsedMB    int64  `json:"bw_used_mb"`
	BWLimitMB   int64  `json:"bw_limit_mb"`
	Suspended   bool   `json:"suspended"`
}

// ServerStatus is a health snapshot of a provisioning target.
type ServerStatus struct {
	Reachable      bool   `json:"reachable"`
	Message        string `json:"message"`
	Version        string `json:"version,omitempty"`
	LoadAverage    string `json:"load_average,omitempty"`
	DiskUsedPct    int    `json:"disk_used_pct,omitempty"`
	ActiveAccounts int    `json:"active_accounts,omitempty"`
}

// ServerModule provisions and manages accounts on a remote control panel,
// virtualisation host or bare metal manager.
type ServerModule interface {
	Meta() Meta

	// TestConnection verifies credentials against the remote API.
	TestConnection(ctx context.Context, cfg ServerConfig) (ServerStatus, error)

	// Lifecycle. Implementations return ErrNotSupported for actions they lack.
	Create(ctx context.Context, req AccountRequest) (AccountResult, error)
	Suspend(ctx context.Context, req AccountRequest) error
	Unsuspend(ctx context.Context, req AccountRequest) error
	Terminate(ctx context.Context, req AccountRequest) error
	ChangePackage(ctx context.Context, req AccountRequest) error
	ChangePassword(ctx context.Context, req AccountRequest) error
}

// UsageReporter is implemented by modules that can report account usage.
type UsageReporter interface {
	UsageUpdate(ctx context.Context, cfg ServerConfig) ([]Usage, error)
}

// SingleSignOn is implemented by modules that can hand a client a one-shot
// login URL into the remote panel.
type SingleSignOn interface {
	LoginLink(ctx context.Context, req AccountRequest) (string, error)
}

// ServerAdminSSO is implemented by modules that can hand an operator a
// one-shot login into the server's own management interface — WHM rather than
// one cPanel account, the Plesk admin rather than a subscription.
//
// Only implement it where the remote API really issues a session. A module
// that can only return its panel address must leave this unimplemented: the
// caller then labels the link honestly instead of promising a login it cannot
// deliver.
type ServerAdminSSO interface {
	AdminLoginLink(ctx context.Context, cfg ServerConfig) (string, error)
}

// PowerController is implemented by VPS and dedicated server modules.
type PowerController interface {
	Boot(ctx context.Context, req AccountRequest) error
	Shutdown(ctx context.Context, req AccountRequest) error
	Reboot(ctx context.Context, req AccountRequest) error
	Reinstall(ctx context.Context, req AccountRequest, osTemplate string) error
	ConsoleURL(ctx context.Context, req AccountRequest) (string, error)
}

// PackageLister is implemented by modules that can enumerate remote plans,
// which the product editor offers as a dropdown.
type PackageLister interface {
	ListPackages(ctx context.Context, cfg ServerConfig) ([]RemotePackage, error)
}

// RemotePackage is a plan defined on the remote system.
type RemotePackage struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Notes string `json:"notes,omitempty"`
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := i < 0
	if neg {
		i = -i
	}
	var b [20]byte
	pos := len(b)
	for i > 0 {
		pos--
		b[pos] = byte('0' + i%10)
		i /= 10
	}
	if neg {
		pos--
		b[pos] = '-'
	}
	return string(b[pos:])
}
