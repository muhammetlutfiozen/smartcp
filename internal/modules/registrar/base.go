// Package registrar implements Smart CP registrar modules: the counterparts of
// the WHMCS registrar modules that register, transfer and manage domain names.
package registrar

import (
	"context"
	"strings"

	"github.com/smartcp/smartcp/internal/modules"
)

// Base provides ErrNotSupported implementations for every optional registrar
// operation. Embedding it lets a module implement only what its API offers
// while still satisfying modules.RegistrarModule.
type Base struct{}

// CheckAvailability reports that lookups are unsupported.
func (Base) CheckAvailability(ctx context.Context, cfg modules.RegistrarConfig, sld string, tlds []string) ([]modules.Availability, error) {
	return nil, modules.ErrNotSupported
}

// Register reports that registration is unsupported.
func (Base) Register(ctx context.Context, req modules.DomainRequest) (modules.DomainResult, error) {
	return modules.DomainResult{}, modules.ErrNotSupported
}

// Transfer reports that transfers are unsupported.
func (Base) Transfer(ctx context.Context, req modules.DomainRequest) (modules.DomainResult, error) {
	return modules.DomainResult{}, modules.ErrNotSupported
}

// Renew reports that renewals are unsupported.
func (Base) Renew(ctx context.Context, req modules.DomainRequest) (modules.DomainResult, error) {
	return modules.DomainResult{}, modules.ErrNotSupported
}

// GetNameservers reports that nameserver reads are unsupported.
func (Base) GetNameservers(ctx context.Context, req modules.DomainRequest) ([]string, error) {
	return nil, modules.ErrNotSupported
}

// SaveNameservers reports that nameserver writes are unsupported.
func (Base) SaveNameservers(ctx context.Context, req modules.DomainRequest) error {
	return modules.ErrNotSupported
}

// GetContacts reports that contact reads are unsupported.
func (Base) GetContacts(ctx context.Context, req modules.DomainRequest) (modules.ContactSet, error) {
	return modules.ContactSet{}, modules.ErrNotSupported
}

// SaveContacts reports that contact writes are unsupported.
func (Base) SaveContacts(ctx context.Context, req modules.DomainRequest) error {
	return modules.ErrNotSupported
}

// GetEPPCode reports that authorisation code retrieval is unsupported.
func (Base) GetEPPCode(ctx context.Context, req modules.DomainRequest) (string, error) {
	return "", modules.ErrNotSupported
}

// GetLock reports that lock status reads are unsupported.
func (Base) GetLock(ctx context.Context, req modules.DomainRequest) (bool, error) {
	return false, modules.ErrNotSupported
}

// SetLock reports that lock writes are unsupported.
func (Base) SetLock(ctx context.Context, req modules.DomainRequest, locked bool) error {
	return modules.ErrNotSupported
}

// Sync reports that expiry synchronisation is unsupported.
func (Base) Sync(ctx context.Context, req modules.DomainRequest) (modules.SyncResult, error) {
	return modules.SyncResult{}, modules.ErrNotSupported
}

// TransferSync reports that transfer polling is unsupported.
func (Base) TransferSync(ctx context.Context, req modules.DomainRequest) (modules.TransferStatus, error) {
	return modules.TransferStatus{}, modules.ErrNotSupported
}

// SplitDomain separates a domain into its second and top level parts. The TLD
// keeps its leading dot, matching how Smart CP stores extensions.
func SplitDomain(domain string) (sld, tld string) {
	domain = strings.ToLower(strings.TrimSpace(domain))
	domain = strings.TrimPrefix(domain, "www.")
	i := strings.Index(domain, ".")
	if i < 0 {
		return domain, ""
	}
	return domain[:i], domain[i:]
}

// Parts returns the SLD and the TLD without its leading dot, which is the form
// most registrar APIs expect.
func Parts(req modules.DomainRequest) (sld, tld string) {
	sld, tld = req.SLD, req.TLD
	if sld == "" || tld == "" {
		sld, tld = SplitDomain(req.Domain)
	}
	return sld, strings.TrimPrefix(tld, ".")
}

// FullDomain renders the complete domain name for a request.
func FullDomain(req modules.DomainRequest) string {
	if req.Domain != "" {
		return strings.ToLower(req.Domain)
	}
	sld, tld := Parts(req)
	return sld + "." + tld
}

// PadNameservers returns exactly n nameserver slots, blank padded, which the
// query-string style registrar APIs require.
func PadNameservers(ns []string, n int) []string {
	out := make([]string, n)
	for i := 0; i < n && i < len(ns); i++ {
		out[i] = strings.TrimSpace(ns[i])
	}
	return out
}

// CompactNameservers drops empty entries from a nameserver list.
func CompactNameservers(ns []string) []string {
	out := make([]string, 0, len(ns))
	for _, n := range ns {
		if n = strings.TrimSpace(n); n != "" {
			out = append(out, n)
		}
	}
	return out
}

// SplitPhone renders a phone number in the +CC.NUMBER form several registrars
// require, deriving the country code when the number is not already prefixed.
func SplitPhone(phone, country string) string {
	phone = strings.TrimSpace(phone)
	if phone == "" {
		return ""
	}
	if strings.Contains(phone, ".") && strings.HasPrefix(phone, "+") {
		return phone
	}
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, phone)
	cc := dialCode(country)
	digits = strings.TrimPrefix(digits, cc)
	digits = strings.TrimPrefix(digits, "0")
	return "+" + cc + "." + digits
}

// dialCode maps a small set of common ISO country codes onto dial prefixes,
// defaulting to Türkiye which is this platform's primary market.
func dialCode(country string) string {
	switch strings.ToUpper(strings.TrimSpace(country)) {
	case "TR":
		return "90"
	case "US", "CA":
		return "1"
	case "GB", "UK":
		return "44"
	case "DE":
		return "49"
	case "FR":
		return "33"
	case "NL":
		return "31"
	case "AZ":
		return "994"
	case "RU":
		return "7"
	case "AE":
		return "971"
	default:
		return "90"
	}
}
