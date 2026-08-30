package gateway

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// stripeToleranceSeconds bounds replay of a captured webhook request.
const stripeToleranceSeconds = 300

// verifyStripeSignature validates the Stripe-Signature header against the body.
func verifyStripeSignature(header string, body []byte, secret string) error {
	if header == "" {
		return errors.New("stripe: webhook imzası yok")
	}

	var timestamp string
	var signatures []string
	for _, part := range strings.Split(header, ",") {
		key, value, found := strings.Cut(strings.TrimSpace(part), "=")
		if !found {
			continue
		}
		switch key {
		case "t":
			timestamp = value
		case "v1":
			signatures = append(signatures, value)
		}
	}
	if timestamp == "" || len(signatures) == 0 {
		return errors.New("stripe: webhook imzası hatalı biçimde")
	}

	ts, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return errors.New("stripe: webhook zaman damgası geçersiz")
	}
	if delta := time.Now().Unix() - ts; delta > stripeToleranceSeconds || delta < -stripeToleranceSeconds {
		return fmt.Errorf("stripe: webhook zaman damgası tolerans dışında (%d sn)", delta)
	}

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "." + string(body)))
	expected := hex.EncodeToString(mac.Sum(nil))

	for _, sig := range signatures {
		if hmac.Equal([]byte(sig), []byte(expected)) {
			return nil
		}
	}
	return errors.New("stripe: webhook imzası doğrulanamadı")
}
