package admin

import (
	"strconv"

	"github.com/shopspring/decimal"
)

// decimalFromInt lifts an integer quantity into the money type.
func decimalFromInt(n int) decimal.Decimal { return decimal.NewFromInt(int64(n)) }

// decimalZero is the neutral money value.
func decimalZero() decimal.Decimal { return decimal.Zero }

// uintText renders an id for use inside a URL.
func uintText(v uint) string { return strconv.FormatUint(uint64(v), 10) }

// maxInt clamps a quantity to at least one.
func maxInt(v, min int) int {
	if v < min {
		return min
	}
	return v
}
