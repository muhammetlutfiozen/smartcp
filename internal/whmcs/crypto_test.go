package whmcs

import (
	"encoding/base64"
	"testing"
)

// encryptWHMCS reproduces the classic WHMCS encrypt() so the decoder can be
// tested against a known good payload without a live installation.
func encryptWHMCS(plaintext, hash string) string {
	keyLen := len(hash)
	out := make([]byte, 0, len(plaintext))
	for i := 0; i < len(plaintext); i++ {
		idx := (i % keyLen) - 1
		if idx < 0 {
			idx += keyLen
		}
		out = append(out, byte(int(plaintext[i])+int(hash[idx])))
	}
	return base64.StdEncoding.EncodeToString(out)
}

func TestDecryptWHMCSRoundTrip(t *testing.T) {
	const hash = "a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6"
	const secret = "cPanelR00tSifresi!"

	encrypted := encryptWHMCS(secret, hash)
	if got := decryptWHMCS(encrypted, hash); got != secret {
		t.Errorf("decryptWHMCS() = %q, beklenen %q", got, secret)
	}
}

func TestDecryptWHMCSWrongHashFails(t *testing.T) {
	encrypted := encryptWHMCS("gizli-sifre", "a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6")

	// A wrong key yields bytes that are not printable text, which the decoder
	// reports as a failure rather than storing as a password.
	if got := decryptWHMCS(encrypted, "tamamen-baska-bir-anahtar-degeri"); got == "gizli-sifre" {
		t.Error("yanlış anahtarla doğru sonuç döndü")
	}
}

func TestDecryptWHMCSHandlesEmptyAndVersioned(t *testing.T) {
	if got := decryptWHMCS("", "hash"); got != "" {
		t.Errorf("boş değer = %q", got)
	}
	if got := decryptWHMCS("değer", ""); got != "" {
		t.Errorf("anahtarsız çözme = %q", got)
	}
	// A versioned AES payload cannot be read; the caller must be told so.
	if got := decryptWHMCS("1:abcdefghijklmnop", "hash"); got != "" {
		t.Errorf("sürümlü yük çözüldü: %q", got)
	}
}
