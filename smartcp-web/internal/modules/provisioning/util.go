// Package provisioning implements Smart CP server modules: the counterparts of
// the WHMCS provisioning modules that create and manage accounts on control
// panels, virtualisation hosts and bare metal managers.
package provisioning

import (
	"regexp"
	"strconv"
	"strings"
)

var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

// DeriveUsername builds a panel-safe account name from a domain, honouring the
// length limit the target panel enforces. A numeric suffix keeps names unique
// when the caller supplies one.
func DeriveUsername(domain string, maxLen int, suffix int) string {
	if maxLen <= 0 {
		maxLen = 16
	}
	base := nonAlnum.ReplaceAllString(strings.ToLower(domain), "")
	// Panels reject names starting with a digit.
	base = strings.TrimLeft(base, "0123456789")
	if base == "" {
		base = "user"
	}
	suf := ""
	if suffix > 0 {
		suf = strconv.Itoa(suffix)
	}
	if len(base)+len(suf) > maxLen {
		base = base[:maxLen-len(suf)]
	}
	return base + suf
}

// SplitDomain separates a hostname into its second level and top level parts.
func SplitDomain(domain string) (sld, tld string) {
	domain = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(domain)), "www.")
	i := strings.Index(domain, ".")
	if i < 0 {
		return domain, ""
	}
	return domain[:i], domain[i:]
}

// MBFromBytes converts a byte count to whole megabytes.
func MBFromBytes(b int64) int64 { return b / (1024 * 1024) }

// ParseSize parses a panel supplied size string such as "512M", "10G" or
// "unlimited" into megabytes. Unlimited yields 0.
func ParseSize(s string) int64 {
	s = strings.TrimSpace(strings.ToLower(s))
	switch s {
	case "", "unlimited", "unlimited\n", "0", "none", "-1":
		return 0
	}
	mult := int64(1)
	switch {
	case strings.HasSuffix(s, "t"), strings.HasSuffix(s, "tb"):
		mult = 1024 * 1024
	case strings.HasSuffix(s, "g"), strings.HasSuffix(s, "gb"):
		mult = 1024
	case strings.HasSuffix(s, "m"), strings.HasSuffix(s, "mb"):
		mult = 1
	case strings.HasSuffix(s, "k"), strings.HasSuffix(s, "kb"):
		// Round sub-megabyte values down to zero rather than reporting noise.
		mult = 0
	}
	trimmed := strings.TrimRight(s, "tgmkb ")
	f, err := strconv.ParseFloat(trimmed, 64)
	if err != nil {
		return 0
	}
	if mult == 0 {
		return int64(f / 1024)
	}
	return int64(f) * mult
}

// FirstNonEmpty returns the first non-blank string.
func FirstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
