// Package gateway implements Smart CP payment modules: the counterparts of the
// WHMCS payment gateway modules that collect money for invoices.
package gateway

import (
	"strconv"
	"strings"

	"github.com/shopspring/decimal"
)

// zeroDecimalCurrencies never carry minor units, so amounts are sent whole.
var zeroDecimalCurrencies = map[string]bool{
	"JPY": true, "KRW": true, "VND": true, "CLP": true, "ISK": true,
	"BIF": true, "DJF": true, "GNF": true, "KMF": true, "MGA": true,
	"PYG": true, "RWF": true, "UGX": true, "VUV": true, "XAF": true,
	"XOF": true, "XPF": true,
}

// MinorUnits converts an amount into the smallest currency unit (kuruş, cent),
// which is the form most gateway APIs expect.
func MinorUnits(amount decimal.Decimal, currency string) int64 {
	if zeroDecimalCurrencies[strings.ToUpper(currency)] {
		return amount.Round(0).IntPart()
	}
	return amount.Mul(decimal.NewFromInt(100)).Round(0).IntPart()
}

// FromMinorUnits converts a smallest-unit integer back into a decimal amount.
func FromMinorUnits(units int64, currency string) decimal.Decimal {
	if zeroDecimalCurrencies[strings.ToUpper(currency)] {
		return decimal.NewFromInt(units)
	}
	return decimal.NewFromInt(units).Div(decimal.NewFromInt(100))
}

// Amount2 renders an amount with exactly two decimal places.
func Amount2(amount decimal.Decimal) string { return amount.StringFixed(2) }

// InvoiceRef renders the reference a gateway stores against the payment, so an
// asynchronous callback can be matched back to the invoice.
func InvoiceRef(invoiceID uint) string {
	return "SCP-" + strconv.FormatUint(uint64(invoiceID), 10)
}

// ParseInvoiceRef extracts the invoice id from a reference produced by InvoiceRef.
// It tolerates a trailing uniqueness suffix, which gateways such as PayTR need
// because they reject a reused order id after a failed attempt.
func ParseInvoiceRef(ref string) uint {
	ref = strings.TrimSpace(ref)
	ref = strings.TrimPrefix(ref, "SCP-")
	if i := strings.IndexAny(ref, "-_"); i > 0 {
		ref = ref[:i]
	}
	// PayTR strips non-alphanumeric characters, so digits may be run together
	// with the suffix; take the leading digit run.
	end := 0
	for end < len(ref) && ref[end] >= '0' && ref[end] <= '9' {
		end++
	}
	n, err := strconv.ParseUint(ref[:end], 10, 64)
	if err != nil {
		return 0
	}
	return uint(n)
}

// FullName joins a payer's first and last name.
func FullName(first, last string) string {
	return strings.TrimSpace(strings.TrimSpace(first) + " " + strings.TrimSpace(last))
}

// Truncate shortens a string to n runes, which keeps descriptions inside the
// length limits gateways impose.
func Truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// DefaultIfEmpty returns fallback when s is blank.
func DefaultIfEmpty(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}
