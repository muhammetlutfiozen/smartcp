package auth

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image/png"
	"strings"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

// ErrInvalid2FA reports a failed two factor verification.
var ErrInvalid2FA = errors.New("doğrulama kodu geçersiz")

// TwoFactorSetup is everything the UI needs to enrol an authenticator app.
type TwoFactorSetup struct {
	Secret        string   `json:"secret"`
	URI           string   `json:"uri"`
	QRCodeDataURI string   `json:"qr_code"`
	RecoveryCodes []string `json:"recovery_codes"`
}

// GenerateTwoFactor creates a TOTP secret, provisioning URI, QR code and a
// fresh set of single-use recovery codes.
func GenerateTwoFactor(issuer, account string) (*TwoFactorSetup, error) {
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      issuer,
		AccountName: account,
		Period:      30,
		Digits:      otp.DigitsSix,
		Algorithm:   otp.AlgorithmSHA1,
	})
	if err != nil {
		return nil, fmt.Errorf("auth: totp generate: %w", err)
	}

	img, err := key.Image(240, 240)
	if err != nil {
		return nil, fmt.Errorf("auth: totp qr: %w", err)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("auth: totp png: %w", err)
	}

	return &TwoFactorSetup{
		Secret:        key.Secret(),
		URI:           key.URL(),
		QRCodeDataURI: "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()),
		RecoveryCodes: GenerateRecoveryCodes(10),
	}, nil
}

// VerifyTOTP checks a six digit code against a secret, tolerating one period
// of clock skew in each direction.
func VerifyTOTP(secret, code string) bool {
	code = strings.TrimSpace(strings.ReplaceAll(code, " ", ""))
	if secret == "" || code == "" {
		return false
	}
	ok, err := totp.ValidateCustom(code, secret, time.Now().UTC(), totp.ValidateOpts{
		Period:    30,
		Skew:      1,
		Digits:    otp.DigitsSix,
		Algorithm: otp.AlgorithmSHA1,
	})
	return err == nil && ok
}

// GenerateRecoveryCodes returns n formatted single-use backup codes.
func GenerateRecoveryCodes(n int) []string {
	codes := make([]string, 0, n)
	for range n {
		raw := RandomToken(10)
		codes = append(codes, strings.ToUpper(raw[:5]+"-"+raw[5:]))
	}
	return codes
}

// ConsumeRecoveryCode removes a matching recovery code from the list.
// It reports whether the code was valid along with the remaining codes.
func ConsumeRecoveryCode(codes []string, supplied string) ([]string, bool) {
	supplied = strings.ToUpper(strings.TrimSpace(supplied))
	for i, c := range codes {
		if SecureCompare(strings.ToUpper(c), supplied) {
			return append(append([]string{}, codes[:i]...), codes[i+1:]...), true
		}
	}
	return codes, false
}
