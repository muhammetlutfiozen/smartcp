package whmcs

import (
	"encoding/base64"
	"strings"
)

// decryptWHMCS reverses the classic WHMCS encryption used for server and
// registrar credentials: a keystream of the cc_encryption_hash added byte-wise
// to the plaintext, then base64 encoded.
//
// Releases from WHMCS 7.2 onward may instead store an AES payload, which is
// tagged with a numeric version prefix. Those cannot be read without the
// vendor's key derivation, so this returns an empty string and the caller
// reports that the credential must be re-entered.
func decryptWHMCS(value, hash string) string {
	value = strings.TrimSpace(value)
	if value == "" || hash == "" {
		return ""
	}
	// Versioned payloads (for example "1:...") use the newer AES format.
	if len(value) > 2 && value[1] == ':' && value[0] >= '0' && value[0] <= '9' {
		return ""
	}

	raw, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return ""
	}

	keyLen := len(hash)
	out := make([]byte, 0, len(raw))
	for i, b := range raw {
		// PHP's substr with a negative start reads from the end of the key,
		// which this index arithmetic reproduces exactly.
		idx := (i % keyLen) - 1
		if idx < 0 {
			idx += keyLen
		}
		out = append(out, byte(int(b)-int(hash[idx])))
	}

	decrypted := string(out)
	// A wrong key yields control characters; treat that as a failure rather
	// than storing garbage as a password.
	for _, r := range decrypted {
		if r < 32 && r != '\t' && r != '\n' && r != '\r' {
			return ""
		}
	}
	return decrypted
}
