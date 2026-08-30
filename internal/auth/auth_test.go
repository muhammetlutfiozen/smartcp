package auth

import (
	"strings"
	"testing"
	"time"

	"github.com/smartcp/smartcp/internal/config"
)

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("GucluSifre123!", 10)
	if err != nil {
		t.Fatalf("HashPassword() hata verdi: %v", err)
	}
	if !VerifyPassword(hash, "GucluSifre123!") {
		t.Error("doğru şifre reddedildi")
	}
	if VerifyPassword(hash, "YanlisSifre") {
		t.Error("yanlış şifre kabul edildi")
	}
}

func TestHashPasswordRejectsShortInput(t *testing.T) {
	if _, err := HashPassword("kisa", 10); err == nil {
		t.Error("kısa şifre kabul edildi")
	}
}

func TestVerifyWHMCSBcryptHash(t *testing.T) {
	// PHP's password_hash() emits the $2y$ prefix; the algorithm is identical
	// to $2a$, so an imported staff account must keep working.
	native, err := HashPassword("MigrasyonSifresi1", 10)
	if err != nil {
		t.Fatalf("HashPassword() hata verdi: %v", err)
	}
	whmcsStyle := "$2y$" + native[4:]

	if !VerifyPassword(whmcsStyle, "MigrasyonSifresi1") {
		t.Error("WHMCS $2y$ hash'i doğrulanamadı")
	}
}

func TestVerifyLegacyMD5(t *testing.T) {
	// md5("test1234") — the pre-5.x WHMCS format.
	if !VerifyPassword("16d7a4fca7442dda3ad93c9a726597e4", "test1234") {
		t.Error("eski md5 hash'i doğrulanamadı")
	}
}

func TestNeedsRehash(t *testing.T) {
	weak, _ := HashPassword("GucluSifre123!", 10)
	if !NeedsRehash(weak, 12) {
		t.Error("düşük maliyetli hash yükseltme gerektirmiyor sayıldı")
	}
	if !NeedsRehash("16d7a4fca7442dda3ad93c9a726597e4", 12) {
		t.Error("md5 hash'i yükseltme gerektirmiyor sayıldı")
	}
	strong, _ := HashPassword("GucluSifre123!", 12)
	if NeedsRehash(strong, 12) {
		t.Error("güncel hash yükseltme gerektiriyor sayıldı")
	}
}

func TestGeneratePasswordSatisfiesPolicy(t *testing.T) {
	for range 20 {
		password := GeneratePassword(16)
		if len(password) != 16 {
			t.Fatalf("uzunluk = %d, beklenen 16", len(password))
		}
		var hasLower, hasUpper, hasDigit, hasSymbol bool
		for _, r := range password {
			switch {
			case r >= 'a' && r <= 'z':
				hasLower = true
			case r >= 'A' && r <= 'Z':
				hasUpper = true
			case r >= '0' && r <= '9':
				hasDigit = true
			default:
				hasSymbol = true
			}
		}
		if !hasLower || !hasUpper || !hasDigit || !hasSymbol {
			t.Fatalf("şifre politikayı karşılamıyor: %q", password)
		}
	}
}

func TestRandomTokenUniqueness(t *testing.T) {
	seen := map[string]bool{}
	for range 500 {
		token := RandomToken(24)
		if len(token) != 24 {
			t.Fatalf("token uzunluğu = %d", len(token))
		}
		if seen[token] {
			t.Fatal("çakışan token üretildi")
		}
		seen[token] = true
	}
}

func TestTokenIssueAndParse(t *testing.T) {
	issuer := NewTokenIssuer(config.Auth{
		JWTSecret: "test-secret-en-az-otuz-iki-karakter-olmali",
		Issuer:    "smartcp-test",
		AccessTTL: time.Minute,
	})

	token, expires, err := issuer.Issue(42, ScopeAdmin, func(c *Claims) {
		c.Email = "admin@ornek.com"
		c.Permissions = []string{"clients.view"}
		c.TwoFactorOK = true
	})
	if err != nil {
		t.Fatalf("Issue() hata verdi: %v", err)
	}
	if !expires.After(time.Now()) {
		t.Error("belirteç geçmişte sona eriyor")
	}

	claims, err := issuer.ParseScoped(token, ScopeAdmin)
	if err != nil {
		t.Fatalf("ParseScoped() hata verdi: %v", err)
	}
	if claims.SubjectID() != 42 {
		t.Errorf("SubjectID() = %d, beklenen 42", claims.SubjectID())
	}
	if !claims.Can("clients.view") || claims.Can("settings.manage") {
		t.Error("izin kontrolü hatalı")
	}

	// A client-scoped read of an admin token must fail.
	if _, err := issuer.ParseScoped(token, ScopeClient); err == nil {
		t.Error("yanlış kapsamlı belirteç kabul edildi")
	}
}

func TestTokenRejectsForeignSecret(t *testing.T) {
	mine := NewTokenIssuer(config.Auth{JWTSecret: "birinci-gizli-anahtar-otuz-iki", Issuer: "smartcp", AccessTTL: time.Minute})
	theirs := NewTokenIssuer(config.Auth{JWTSecret: "ikinci-gizli-anahtar-otuz-iki", Issuer: "smartcp", AccessTTL: time.Minute})

	token, _, _ := theirs.Issue(1, ScopeAdmin, nil)
	if _, err := mine.Parse(token); err == nil {
		t.Error("başka anahtarla imzalanmış belirteç kabul edildi")
	}
}

func TestExpiredTokenIsRejected(t *testing.T) {
	issuer := NewTokenIssuer(config.Auth{
		JWTSecret: "test-secret-en-az-otuz-iki-karakter-olmali",
		Issuer:    "smartcp",
		AccessTTL: -time.Minute, // already expired
	})
	token, _, _ := issuer.Issue(1, ScopeClient, nil)

	if _, err := issuer.Parse(token); err != ErrTokenExpired {
		t.Errorf("süresi dolmuş belirteç hatası = %v, beklenen ErrTokenExpired", err)
	}
}

func TestRecoveryCodeConsumption(t *testing.T) {
	codes := GenerateRecoveryCodes(5)
	if len(codes) != 5 {
		t.Fatalf("kod sayısı = %d", len(codes))
	}

	remaining, ok := ConsumeRecoveryCode(codes, strings.ToLower(codes[2]))
	if !ok {
		t.Fatal("geçerli kurtarma kodu reddedildi")
	}
	if len(remaining) != 4 {
		t.Errorf("kalan kod sayısı = %d, beklenen 4", len(remaining))
	}

	// A consumed code must not work twice.
	if _, ok := ConsumeRecoveryCode(remaining, codes[2]); ok {
		t.Error("kullanılmış kurtarma kodu tekrar kabul edildi")
	}
}

func TestActorPermissions(t *testing.T) {
	admin := &Actor{Scope: ScopeAdmin, Permissions: []string{"clients.view", "invoices.view"}}
	if !admin.Can("clients.view") || admin.Can("settings.manage") {
		t.Error("yönetici izinleri hatalı")
	}
	if !admin.CanAny("settings.manage", "invoices.view") {
		t.Error("CanAny() hatalı")
	}

	super := &Actor{Scope: ScopeAdmin, Permissions: []string{"*"}}
	if !super.Can("her.sey") {
		t.Error("joker izin çalışmadı")
	}

	// A client login must never hold an admin permission.
	client := &Actor{Scope: ScopeClient, Permissions: []string{"*"}}
	if client.Can("clients.view") {
		t.Error("müşteri kapsamı yönetici izni aldı")
	}
	if client.AdminID() != 0 {
		t.Error("müşteri aktörü yönetici kimliği döndürdü")
	}
}

func TestFilterValidPermissions(t *testing.T) {
	// Unknown keys are dropped and duplicates collapse, so four inputs with one
	// invalid and one repeat leave two.
	got := FilterValid([]string{"clients.view", "uydurma.izin", "clients.view", "settings.manage"})
	if len(got) != 2 {
		t.Errorf("FilterValid() = %v, beklenen 2 kayıt", got)
	}
	for _, key := range got {
		if key == "uydurma.izin" {
			t.Error("geçersiz izin filtrelenmedi")
		}
	}
}
