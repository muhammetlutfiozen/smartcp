package addon

import (
	"crypto/rand"
	"math/big"
	"strings"
)

const keyAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// generateKey renders a grouped, human transcribable identifier such as
// SCP-A4K9-2M7X-QP3L.
func generateKey(prefix string) string {
	groups := make([]string, 0, 4)
	groups = append(groups, prefix)
	for range 3 {
		var b strings.Builder
		for range 4 {
			n, err := rand.Int(rand.Reader, big.NewInt(int64(len(keyAlphabet))))
			if err != nil {
				panic("addon: secure random unavailable: " + err.Error())
			}
			b.WriteByte(keyAlphabet[n.Int64()])
		}
		groups = append(groups, b.String())
	}
	return strings.Join(groups, "-")
}
