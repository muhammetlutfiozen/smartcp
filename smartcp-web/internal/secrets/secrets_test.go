package secrets

import "testing"

func TestEncryptDecryptRoundTrip(t *testing.T) {
	cipher, err := New("test-anahtari-en-az-otuz-iki-bayt")
	if err != nil {
		t.Fatalf("New() hata verdi: %v", err)
	}

	original := "cPanel-api-token-ABC123!şğü"
	sealed, err := cipher.Encrypt(original)
	if err != nil {
		t.Fatalf("Encrypt() hata verdi: %v", err)
	}
	if sealed == original {
		t.Fatal("şifreleme düz metni değiştirmedi")
	}

	opened, err := cipher.Decrypt(sealed)
	if err != nil {
		t.Fatalf("Decrypt() hata verdi: %v", err)
	}
	if opened != original {
		t.Errorf("Decrypt() = %q, beklenen %q", opened, original)
	}
}

func TestEncryptEmptyStaysEmpty(t *testing.T) {
	cipher, _ := New("anahtar")
	sealed, err := cipher.Encrypt("")
	if err != nil || sealed != "" {
		t.Errorf("boş değer şifrelendi: %q (%v)", sealed, err)
	}
}

func TestDecryptPassesThroughPlaintext(t *testing.T) {
	// Rows migrated from WHMCS arrive unencrypted; they must stay readable.
	cipher, _ := New("anahtar")
	got, err := cipher.Decrypt("düz-metin-parola")
	if err != nil {
		t.Fatalf("Decrypt() hata verdi: %v", err)
	}
	if got != "düz-metin-parola" {
		t.Errorf("düz metin bozuldu: %q", got)
	}
}

func TestDecryptWithWrongKeyFails(t *testing.T) {
	first, _ := New("birinci-anahtar")
	second, _ := New("ikinci-anahtar")

	sealed, _ := first.Encrypt("gizli")
	if _, err := second.Decrypt(sealed); err == nil {
		t.Error("yanlış anahtarla çözme başarılı oldu")
	}
}

func TestEncryptIsNonDeterministic(t *testing.T) {
	cipher, _ := New("anahtar")
	first, _ := cipher.Encrypt("aynı-değer")
	second, _ := cipher.Encrypt("aynı-değer")

	// A fresh nonce per call means identical plaintext must not repeat.
	if first == second {
		t.Error("aynı düz metin aynı şifreli metni üretti")
	}
}

func TestEncryptMapOnlySealsSensitiveKeys(t *testing.T) {
	cipher, _ := New("anahtar")
	input := map[string]any{
		"hostname": "sunucu.ornek.com",
		"password": "gizli",
		"port":     2087,
	}

	sealed, err := cipher.EncryptMap(input, IsSensitiveKey)
	if err != nil {
		t.Fatalf("EncryptMap() hata verdi: %v", err)
	}
	if sealed["hostname"] != "sunucu.ornek.com" {
		t.Error("hassas olmayan alan şifrelendi")
	}
	if sealed["password"] == "gizli" {
		t.Error("şifre alanı şifrelenmedi")
	}
	if sealed["port"] != 2087 {
		t.Error("sayısal alan bozuldu")
	}

	opened := cipher.DecryptMap(sealed)
	if opened["password"] != "gizli" {
		t.Errorf("DecryptMap password = %v", opened["password"])
	}
}

func TestIsSensitiveKey(t *testing.T) {
	sensitive := []string{"password", "api_key", "secret_key", "accessHash", "token", "MerchantPass"}
	for _, key := range sensitive {
		if !IsSensitiveKey(key) {
			t.Errorf("IsSensitiveKey(%q) = false", key)
		}
	}
	for _, key := range []string{"hostname", "port", "package", "node"} {
		if IsSensitiveKey(key) {
			t.Errorf("IsSensitiveKey(%q) = true", key)
		}
	}
}

func TestMask(t *testing.T) {
	if got := Mask("sk_live_abcdef1234"); got != "••••••••1234" {
		t.Errorf("Mask() = %q", got)
	}
	if got := Mask("abc"); got != "•••" {
		t.Errorf("kısa değer maskesi = %q", got)
	}
	if Mask("") != "" {
		t.Error("boş değer maskelendi")
	}
}
