// Package fraud implements Smart CP fraud screening modules, the counterparts
// of the WHMCS fraud protection modules.
package fraud

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/smartcp/smartcp/internal/modules"
)

func init() {
	modules.RegisterFraud(&MaxMind{})
	modules.RegisterFraud(&Rules{})
}

// MaxMind screens orders through the MaxMind minFraud Score service.
type MaxMind struct{}

// Meta describes the module to the admin UI.
func (m *MaxMind) Meta() modules.Meta {
	return modules.Meta{
		Name: "maxmind", DisplayName: "MaxMind minFraud", Kind: modules.KindFraud,
		Version: "1.0.0", Author: "Smart CP",
		Description:     "Siparişleri MaxMind minFraud risk skoru ile değerlendirir.",
		WHMCSEquivalent: []string{"maxmind"},
		Fields: []modules.Field{
			{Name: "account_id", Label: "Hesap Kimliği", Type: modules.FieldText, Required: true},
			{Name: "license_key", Label: "Lisans Anahtarı", Type: modules.FieldPassword, Required: true, Sensitive: true},
			{Name: "review_threshold", Label: "İnceleme Eşiği", Type: modules.FieldNumber, Default: "20",
				Description: "Bu risk skorunun üzerindeki siparişler manuel incelemeye alınır."},
			{Name: "reject_threshold", Label: "Ret Eşiği", Type: modules.FieldNumber, Default: "60",
				Description: "Bu risk skorunun üzerindeki siparişler otomatik reddedilir."},
		},
	}
}

// Screen submits the order to minFraud and maps the score onto a decision.
func (m *MaxMind) Screen(ctx context.Context, req modules.FraudRequest) (modules.FraudResult, error) {
	p := req.Config.Params
	if err := p.Require("account_id", "license_key"); err != nil {
		return modules.FraudResult{}, err
	}

	payload := map[string]any{
		"device":  map[string]any{"ip_address": req.IPAddress},
		"event":   map[string]any{"transaction_id": fmt.Sprint(req.OrderID), "type": "purchase"},
		"account": map[string]any{"user_id": fmt.Sprint(req.ClientID)},
		"email":   map[string]any{"address": req.Email},
		"billing": map[string]any{
			"first_name":   req.FirstName,
			"last_name":    req.LastName,
			"company":      req.Company,
			"address":      req.Address1,
			"address_2":    req.Address2,
			"city":         req.City,
			"region":       req.State,
			"country":      req.Country,
			"postal":       req.PostCode,
			"phone_number": req.Phone,
		},
		"order": map[string]any{
			"amount":   req.Amount,
			"currency": req.Currency,
		},
	}
	if req.CardBIN != "" {
		payload["credit_card"] = map[string]any{"issuer_id_number": req.CardBIN, "last_digits": req.CardLast4}
	}

	cl := modules.NewClient("maxmind", 30*time.Second)
	cl.Redact = []string{p.Str("license_key")}

	var out struct {
		RiskScore float64 `json:"risk_score"`
		IPAddress struct {
			Risk    float64 `json:"risk"`
			Country struct {
				IsoCode string `json:"iso_code"`
			} `json:"country"`
		} `json:"ip_address"`
		Warnings []struct {
			Code    string `json:"code"`
			Warning string `json:"warning"`
		} `json:"warnings"`
	}
	resp, err := cl.Do(ctx, modules.Request{
		Method: "POST",
		URL:    "https://minfraud.maxmind.com/minfraud/v2.0/score",
		Headers: map[string]string{
			"Authorization": "Basic " + basicAuth(p.Str("account_id"), p.Str("license_key")),
			"Content-Type":  "application/json",
		},
		JSON:   payload,
		Action: "score",
	})
	if err != nil {
		return modules.FraudResult{}, err
	}
	if !resp.OK() {
		return modules.FraudResult{}, &modules.RemoteError{Module: "maxmind", Action: "score",
			Status: resp.Status, Message: strings.TrimSpace(resp.Text())}
	}
	if err := resp.JSON(&out); err != nil {
		return modules.FraudResult{}, err
	}

	result := modules.FraudResult{
		Score: out.RiskScore,
		Details: map[string]any{
			"ip_risk":    out.IPAddress.Risk,
			"ip_country": out.IPAddress.Country.IsoCode,
		},
	}
	switch {
	case out.RiskScore >= float64(p.Int("reject_threshold", 60)):
		result.Decision = modules.FraudReject
		result.Reason = fmt.Sprintf("MaxMind risk skoru çok yüksek (%.1f)", out.RiskScore)
	case out.RiskScore >= float64(p.Int("review_threshold", 20)):
		result.Decision = modules.FraudReview
		result.Reason = fmt.Sprintf("MaxMind risk skoru inceleme eşiğinin üzerinde (%.1f)", out.RiskScore)
	default:
		result.Decision = modules.FraudAccept
		result.Reason = fmt.Sprintf("MaxMind risk skoru düşük (%.1f)", out.RiskScore)
	}
	return result, nil
}

// Rules screens orders against locally configured lists, which needs no
// third party account and covers the most common abuse patterns.
type Rules struct{}

// Meta describes the module to the admin UI.
func (r *Rules) Meta() modules.Meta {
	return modules.Meta{
		Name: "rules", DisplayName: "Kural Tabanlı Kontrol", Kind: modules.KindFraud,
		Version: "1.0.0", Author: "Smart CP",
		Description: "Ülke, e-posta alan adı, IP ve tutar kurallarıyla yerel dolandırıcılık kontrolü. Harici servis gerektirmez.",
		Fields: []modules.Field{
			{Name: "blocked_countries", Label: "Engelli Ülkeler", Type: modules.FieldText,
				Description: "Virgülle ayrılmış ISO ülke kodları (örn. KP,IR)."},
			{Name: "review_countries", Label: "İncelemeye Alınacak Ülkeler", Type: modules.FieldText},
			{Name: "blocked_email_domains", Label: "Engelli E-posta Alan Adları", Type: modules.FieldTextarea,
				Description: "Her satıra bir alan adı. Geçici e-posta servisleri için kullanın."},
			{Name: "blocked_ips", Label: "Engelli IP / CIDR", Type: modules.FieldTextarea},
			{Name: "review_over_amount", Label: "İnceleme Tutarı", Type: modules.FieldNumber, Default: "0",
				Description: "Bu tutarın üzerindeki siparişler incelemeye alınır. 0 = kapalı."},
			{Name: "require_phone", Label: "Telefon Zorunlu", Type: modules.FieldCheckbox, Default: "1"},
		},
	}
}

// Screen evaluates the configured rules in order of severity.
func (r *Rules) Screen(ctx context.Context, req modules.FraudRequest) (modules.FraudResult, error) {
	p := req.Config.Params
	country := strings.ToUpper(strings.TrimSpace(req.Country))

	if listContains(p.Str("blocked_countries"), country) {
		return modules.FraudResult{Decision: modules.FraudReject, Score: 100,
			Reason: "Sipariş engelli bir ülkeden geldi: " + country}, nil
	}

	emailDomain := ""
	if at := strings.LastIndex(req.Email, "@"); at >= 0 {
		emailDomain = strings.ToLower(req.Email[at+1:])
	}
	if emailDomain != "" && multilineContains(p.Str("blocked_email_domains"), emailDomain) {
		return modules.FraudResult{Decision: modules.FraudReject, Score: 90,
			Reason: "Engelli e-posta alan adı: " + emailDomain}, nil
	}

	if ipBlocked(p.Str("blocked_ips"), req.IPAddress) {
		return modules.FraudResult{Decision: modules.FraudReject, Score: 95,
			Reason: "Engelli IP adresi: " + req.IPAddress}, nil
	}

	if p.Bool("require_phone") && strings.TrimSpace(req.Phone) == "" {
		return modules.FraudResult{Decision: modules.FraudReview, Score: 40,
			Reason: "Telefon numarası girilmemiş"}, nil
	}

	if listContains(p.Str("review_countries"), country) {
		return modules.FraudResult{Decision: modules.FraudReview, Score: 35,
			Reason: "İnceleme listesindeki ülke: " + country}, nil
	}

	if limit := p.Int("review_over_amount", 0); limit > 0 {
		if amount := parseAmount(req.Amount); amount > float64(limit) {
			return modules.FraudResult{Decision: modules.FraudReview, Score: 30,
				Reason: fmt.Sprintf("Sipariş tutarı inceleme eşiğinin üzerinde (%.2f)", amount)}, nil
		}
	}

	return modules.FraudResult{Decision: modules.FraudAccept, Score: 0,
		Reason: "Tanımlı kurallara takılmadı"}, nil
}

func listContains(csv, value string) bool {
	if strings.TrimSpace(csv) == "" || value == "" {
		return false
	}
	for _, item := range strings.Split(csv, ",") {
		if strings.EqualFold(strings.TrimSpace(item), value) {
			return true
		}
	}
	return false
}

func multilineContains(list, value string) bool {
	for _, line := range strings.Fields(strings.ReplaceAll(list, ",", " ")) {
		if strings.EqualFold(strings.TrimSpace(line), value) {
			return true
		}
	}
	return false
}

func ipBlocked(list, ip string) bool {
	parsed := net.ParseIP(strings.TrimSpace(ip))
	if parsed == nil {
		return false
	}
	for _, entry := range strings.Fields(strings.ReplaceAll(list, ",", " ")) {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if strings.Contains(entry, "/") {
			if _, cidr, err := net.ParseCIDR(entry); err == nil && cidr.Contains(parsed) {
				return true
			}
			continue
		}
		if entry == ip {
			return true
		}
	}
	return false
}

func parseAmount(s string) float64 {
	var f float64
	_, err := fmt.Sscanf(strings.TrimSpace(s), "%f", &f)
	if err != nil {
		return 0
	}
	return f
}
