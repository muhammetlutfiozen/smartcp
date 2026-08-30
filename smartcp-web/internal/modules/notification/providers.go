// Package notification implements Smart CP notification providers: the
// counterparts of the WHMCS notification modules that push platform events to
// external channels.
package notification

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"strings"
	"text/template"
	"time"

	"github.com/smartcp/smartcp/internal/modules"
)

func init() {
	modules.RegisterNotification(&Slack{})
	modules.RegisterNotification(&Telegram{})
	modules.RegisterNotification(&Discord{})
	modules.RegisterNotification(&Webhook{})
	modules.RegisterNotification(&Twilio{})
	modules.RegisterNotification(&NetGSM{})
}

// levelColour maps a notification level onto a hex colour used by chat cards.
func levelColour(l modules.NotificationLevel) string {
	switch l {
	case modules.LevelSuccess:
		return "#22C55E"
	case modules.LevelWarning:
		return "#EA580C"
	case modules.LevelError:
		return "#DC2626"
	default:
		return "#2563EB"
	}
}

// levelEmoji maps a notification level onto a leading marker for plain text
// channels that cannot render colours.
func levelEmoji(l modules.NotificationLevel) string {
	switch l {
	case modules.LevelSuccess:
		return "✅"
	case modules.LevelWarning:
		return "⚠️"
	case modules.LevelError:
		return "🚨"
	default:
		return "ℹ️"
	}
}

// Slack posts notifications to a Slack incoming webhook.
type Slack struct{}

// Meta describes the module to the admin UI.
func (s *Slack) Meta() modules.Meta {
	return modules.Meta{
		Name: "slack", DisplayName: "Slack", Kind: modules.KindNotification,
		Version: "1.0.0", Author: "Smart CP",
		Description:     "Sistem olaylarını Slack kanalına gönderir.",
		WHMCSEquivalent: []string{"Slack"},
		Fields: []modules.Field{
			{Name: "webhook_url", Label: "Incoming Webhook URL", Type: modules.FieldText, Required: true, Sensitive: true},
			{Name: "channel", Label: "Kanal", Type: modules.FieldText, Description: "#destek gibi. Boşsa webhook varsayılanı kullanılır."},
			{Name: "username", Label: "Gönderen Adı", Type: modules.FieldText, Default: "Smart CP"},
		},
	}
}

// Send posts a formatted attachment to the configured Slack webhook.
func (s *Slack) Send(ctx context.Context, cfg modules.NotificationConfig, n modules.Notification) error {
	if err := cfg.Params.Require("webhook_url"); err != nil {
		return err
	}
	fields := make([]map[string]any, 0, len(n.Attributes))
	for k, v := range n.Attributes {
		fields = append(fields, map[string]any{"title": k, "value": v, "short": len(v) < 40})
	}

	payload := map[string]any{
		"username": cfg.Params.StrOr("username", "Smart CP"),
		"attachments": []map[string]any{{
			"color":      levelColour(n.Level),
			"title":      n.Title,
			"title_link": n.URL,
			"text":       n.Message,
			"fields":     fields,
			"footer":     "Smart CP",
			"ts":         time.Now().Unix(),
		}},
	}
	if ch := cfg.Params.Str("channel"); ch != "" {
		payload["channel"] = ch
	}
	return postJSON(ctx, "slack", cfg.Params.Str("webhook_url"), payload)
}

// Test sends a sample notification to verify the configuration.
func (s *Slack) Test(ctx context.Context, cfg modules.NotificationConfig) error {
	return s.Send(ctx, cfg, testNotification())
}

// Telegram sends notifications through the Telegram Bot API.
type Telegram struct{}

// Meta describes the module to the admin UI.
func (t *Telegram) Meta() modules.Meta {
	return modules.Meta{
		Name: "telegram", DisplayName: "Telegram", Kind: modules.KindNotification,
		Version: "1.0.0", Author: "Smart CP",
		Description:     "Sistem olaylarını Telegram bot üzerinden gönderir.",
		WHMCSEquivalent: []string{"Telegram"},
		Fields: []modules.Field{
			{Name: "bot_token", Label: "Bot Token", Type: modules.FieldPassword, Required: true, Sensitive: true},
			{Name: "chat_id", Label: "Chat ID", Type: modules.FieldText, Required: true,
				Description: "Kanal için @kanaladi, grup için negatif sayısal kimlik."},
			{Name: "silent", Label: "Sessiz Bildirim", Type: modules.FieldCheckbox},
		},
	}
}

// Send delivers a Markdown formatted message to the configured chat.
func (t *Telegram) Send(ctx context.Context, cfg modules.NotificationConfig, n modules.Notification) error {
	if err := cfg.Params.Require("bot_token", "chat_id"); err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString(levelEmoji(n.Level) + " *" + escapeMarkdown(n.Title) + "*\n")
	b.WriteString(escapeMarkdown(n.Message))
	for k, v := range n.Attributes {
		b.WriteString("\n• _" + escapeMarkdown(k) + ":_ " + escapeMarkdown(v))
	}
	if n.URL != "" {
		b.WriteString("\n\n[Detayları görüntüle](" + n.URL + ")")
	}

	cl := modules.NewClient("telegram", 30*time.Second)
	cl.Redact = []string{cfg.Params.Str("bot_token")}
	resp, err := cl.Do(ctx, modules.Request{
		Method: "POST",
		URL:    "https://api.telegram.org/bot" + cfg.Params.Str("bot_token") + "/sendMessage",
		JSON: map[string]any{
			"chat_id":                  cfg.Params.Str("chat_id"),
			"text":                     b.String(),
			"parse_mode":               "Markdown",
			"disable_notification":     cfg.Params.Bool("silent"),
			"disable_web_page_preview": true,
		},
		Action: "sendMessage",
	})
	if err != nil {
		return err
	}
	if !resp.OK() {
		return &modules.RemoteError{Module: "telegram", Action: "sendMessage",
			Status: resp.Status, Message: strings.TrimSpace(resp.Text())}
	}
	return nil
}

// Test sends a sample notification to verify the configuration.
func (t *Telegram) Test(ctx context.Context, cfg modules.NotificationConfig) error {
	return t.Send(ctx, cfg, testNotification())
}

// Discord posts notifications to a Discord webhook.
type Discord struct{}

// Meta describes the module to the admin UI.
func (d *Discord) Meta() modules.Meta {
	return modules.Meta{
		Name: "discord", DisplayName: "Discord", Kind: modules.KindNotification,
		Version: "1.0.0", Author: "Smart CP",
		Description: "Sistem olaylarını Discord kanalına gönderir.",
		Fields: []modules.Field{
			{Name: "webhook_url", Label: "Webhook URL", Type: modules.FieldText, Required: true, Sensitive: true},
			{Name: "username", Label: "Gönderen Adı", Type: modules.FieldText, Default: "Smart CP"},
		},
	}
}

// Send posts a rich embed to the configured Discord webhook.
func (d *Discord) Send(ctx context.Context, cfg modules.NotificationConfig, n modules.Notification) error {
	if err := cfg.Params.Require("webhook_url"); err != nil {
		return err
	}
	fields := make([]map[string]any, 0, len(n.Attributes))
	for k, v := range n.Attributes {
		fields = append(fields, map[string]any{"name": k, "value": v, "inline": len(v) < 40})
	}
	payload := map[string]any{
		"username": cfg.Params.StrOr("username", "Smart CP"),
		"embeds": []map[string]any{{
			"title":       n.Title,
			"url":         n.URL,
			"description": n.Message,
			"color":       hexToInt(levelColour(n.Level)),
			"fields":      fields,
			"timestamp":   time.Now().UTC().Format(time.RFC3339),
			"footer":      map[string]any{"text": "Smart CP"},
		}},
	}
	return postJSON(ctx, "discord", cfg.Params.Str("webhook_url"), payload)
}

// Test sends a sample notification to verify the configuration.
func (d *Discord) Test(ctx context.Context, cfg modules.NotificationConfig) error {
	return d.Send(ctx, cfg, testNotification())
}

// Webhook posts notifications as JSON to an arbitrary endpoint, optionally
// through a custom body template.
type Webhook struct{}

// Meta describes the module to the admin UI.
func (w *Webhook) Meta() modules.Meta {
	return modules.Meta{
		Name: "webhook", DisplayName: "Genel Webhook", Kind: modules.KindNotification,
		Version: "1.0.0", Author: "Smart CP",
		Description: "Olayları kendi sisteminize JSON olarak iletir.",
		Fields: []modules.Field{
			{Name: "url", Label: "Hedef URL", Type: modules.FieldText, Required: true},
			{Name: "secret", Label: "İmza Anahtarı", Type: modules.FieldPassword, Sensitive: true,
				Description: "Ayarlanırsa X-SmartCP-Signature başlığında HMAC-SHA256 gönderilir."},
			{Name: "template", Label: "Gövde Şablonu", Type: modules.FieldTextarea,
				Description: "Boşsa varsayılan JSON gönderilir. {{.Title}}, {{.Message}}, {{.Level}}, {{.URL}} kullanılabilir."},
		},
	}
}

// Send delivers the notification to the configured endpoint.
func (w *Webhook) Send(ctx context.Context, cfg modules.NotificationConfig, n modules.Notification) error {
	if err := cfg.Params.Require("url"); err != nil {
		return err
	}
	cl := modules.NewClient("webhook", 30*time.Second)
	cl.Redact = []string{cfg.Params.Str("secret")}

	req := modules.Request{Method: "POST", URL: cfg.Params.Str("url"), Action: "notify"}
	if tpl := cfg.Params.Str("template"); tpl != "" {
		t, err := template.New("webhook").Parse(tpl)
		if err != nil {
			return fmt.Errorf("webhook: şablon hatalı: %w", err)
		}
		var buf bytes.Buffer
		if err := t.Execute(&buf, n); err != nil {
			return fmt.Errorf("webhook: şablon çalıştırılamadı: %w", err)
		}
		req.Body = buf.Bytes()
		req.Headers = map[string]string{"Content-Type": "application/json"}
	} else {
		req.JSON = map[string]any{
			"title":      n.Title,
			"message":    n.Message,
			"level":      string(n.Level),
			"url":        n.URL,
			"attributes": n.Attributes,
			"sent_at":    time.Now().UTC().Format(time.RFC3339),
		}
	}

	if secret := cfg.Params.Str("secret"); secret != "" {
		body := req.Body
		if body == nil {
			body = []byte(fmt.Sprint(req.JSON))
		}
		if req.Headers == nil {
			req.Headers = map[string]string{}
		}
		req.Headers["X-SmartCP-Signature"] = signHMAC(secret, body)
	}

	resp, err := cl.Do(ctx, req)
	if err != nil {
		return err
	}
	if !resp.OK() {
		return &modules.RemoteError{Module: "webhook", Action: "notify",
			Status: resp.Status, Message: strings.TrimSpace(resp.Text())}
	}
	return nil
}

// Test sends a sample notification to verify the configuration.
func (w *Webhook) Test(ctx context.Context, cfg modules.NotificationConfig) error {
	return w.Send(ctx, cfg, testNotification())
}

// Twilio sends SMS notifications through the Twilio API.
type Twilio struct{}

// Meta describes the module to the admin UI.
func (t *Twilio) Meta() modules.Meta {
	return modules.Meta{
		Name: "twilio", DisplayName: "Twilio SMS", Kind: modules.KindNotification,
		Version: "1.0.0", Author: "Smart CP",
		Description: "Kritik olaylar için Twilio üzerinden SMS gönderir.",
		Fields: []modules.Field{
			{Name: "account_sid", Label: "Account SID", Type: modules.FieldText, Required: true},
			{Name: "auth_token", Label: "Auth Token", Type: modules.FieldPassword, Required: true, Sensitive: true},
			{Name: "from", Label: "Gönderen Numara", Type: modules.FieldText, Required: true},
			{Name: "default_to", Label: "Varsayılan Alıcı", Type: modules.FieldText},
		},
	}
}

// Send delivers an SMS to every recipient.
func (t *Twilio) Send(ctx context.Context, cfg modules.NotificationConfig, n modules.Notification) error {
	if err := cfg.Params.Require("account_sid", "auth_token", "from"); err != nil {
		return err
	}
	recipients := n.Recipients
	if len(recipients) == 0 {
		if def := cfg.Params.Str("default_to"); def != "" {
			recipients = strings.Split(def, ",")
		}
	}
	if len(recipients) == 0 {
		return fmt.Errorf("twilio: alıcı numara belirtilmedi")
	}

	cl := modules.NewClient("twilio", 30*time.Second)
	cl.Redact = []string{cfg.Params.Str("auth_token")}
	sid := cfg.Params.Str("account_sid")
	text := smsBody(n)

	for _, to := range recipients {
		to = strings.TrimSpace(to)
		if to == "" {
			continue
		}
		resp, err := cl.Do(ctx, modules.Request{
			Method: "POST",
			URL:    "https://api.twilio.com/2010-04-01/Accounts/" + sid + "/Messages.json",
			Headers: map[string]string{
				"Authorization": "Basic " + basicAuth(sid, cfg.Params.Str("auth_token")),
			},
			Form: url.Values{
				"From": {cfg.Params.Str("from")},
				"To":   {to},
				"Body": {text},
			},
			Action: "Messages",
		})
		if err != nil {
			return err
		}
		if !resp.OK() {
			return &modules.RemoteError{Module: "twilio", Action: "Messages",
				Status: resp.Status, Message: strings.TrimSpace(resp.Text())}
		}
	}
	return nil
}

// Test sends a sample notification to verify the configuration.
func (t *Twilio) Test(ctx context.Context, cfg modules.NotificationConfig) error {
	return t.Send(ctx, cfg, testNotification())
}

// NetGSM sends SMS through Netgsm, the common Turkish SMS provider.
type NetGSM struct{}

// Meta describes the module to the admin UI.
func (n *NetGSM) Meta() modules.Meta {
	return modules.Meta{
		Name: "netgsm", DisplayName: "Netgsm SMS", Kind: modules.KindNotification,
		Version: "1.0.0", Author: "Smart CP",
		Description: "Netgsm üzerinden Türkiye içi SMS bildirimi gönderir.",
		Fields: []modules.Field{
			{Name: "usercode", Label: "Kullanıcı Kodu", Type: modules.FieldText, Required: true},
			{Name: "password", Label: "Şifre", Type: modules.FieldPassword, Required: true, Sensitive: true},
			{Name: "msgheader", Label: "Mesaj Başlığı", Type: modules.FieldText, Required: true,
				Description: "Netgsm panelinde onaylanmış gönderici adı."},
			{Name: "default_to", Label: "Varsayılan Alıcı", Type: modules.FieldText},
		},
	}
}

// Send delivers an SMS to every recipient through the Netgsm HTTP API.
func (g *NetGSM) Send(ctx context.Context, cfg modules.NotificationConfig, n modules.Notification) error {
	if err := cfg.Params.Require("usercode", "password", "msgheader"); err != nil {
		return err
	}
	recipients := n.Recipients
	if len(recipients) == 0 {
		if def := cfg.Params.Str("default_to"); def != "" {
			recipients = strings.Split(def, ",")
		}
	}
	if len(recipients) == 0 {
		return fmt.Errorf("netgsm: alıcı numara belirtilmedi")
	}

	numbers := make([]string, 0, len(recipients))
	for _, r := range recipients {
		if r = strings.TrimSpace(r); r != "" {
			numbers = append(numbers, r)
		}
	}

	cl := modules.NewClient("netgsm", 30*time.Second)
	cl.Redact = []string{cfg.Params.Str("password")}
	resp, err := cl.Do(ctx, modules.Request{
		Method: "POST",
		URL:    "https://api.netgsm.com.tr/sms/send/get",
		Query: url.Values{
			"usercode":  {cfg.Params.Str("usercode")},
			"password":  {cfg.Params.Str("password")},
			"gsmno":     {strings.Join(numbers, ",")},
			"message":   {smsBody(n)},
			"msgheader": {cfg.Params.Str("msgheader")},
			"dil":       {"TR"},
		},
		Action: "sms/send",
	})
	if err != nil {
		return err
	}
	// Netgsm answers with a bare status code; 00 and 01 mean accepted.
	code := strings.Fields(strings.TrimSpace(resp.Text()))
	if len(code) == 0 || (code[0] != "00" && code[0] != "01" && code[0] != "02") {
		return &modules.RemoteError{Module: "netgsm", Action: "sms/send",
			Message: "gönderim reddedildi, kod: " + strings.TrimSpace(resp.Text())}
	}
	return nil
}

// Test sends a sample notification to verify the configuration.
func (g *NetGSM) Test(ctx context.Context, cfg modules.NotificationConfig) error {
	return g.Send(ctx, cfg, testNotification())
}

// smsBody renders a notification into a single SMS friendly line.
func smsBody(n modules.Notification) string {
	text := n.Title
	if n.Message != "" {
		text += ": " + n.Message
	}
	// Keep well inside the concatenated-SMS limit.
	if len([]rune(text)) > 300 {
		text = string([]rune(text)[:297]) + "..."
	}
	return text
}

func postJSON(ctx context.Context, module, endpoint string, payload any) error {
	cl := modules.NewClient(module, 30*time.Second)
	cl.Redact = []string{endpoint}
	resp, err := cl.Do(ctx, modules.Request{
		Method: "POST", URL: endpoint, JSON: payload, Action: "notify",
	})
	if err != nil {
		return err
	}
	if !resp.OK() {
		return &modules.RemoteError{Module: module, Action: "notify",
			Status: resp.Status, Message: strings.TrimSpace(resp.Text())}
	}
	return nil
}

func testNotification() modules.Notification {
	return modules.Notification{
		Title:   "Smart CP bağlantı testi",
		Message: "Bu mesajı görüyorsanız bildirim yapılandırmanız çalışıyor.",
		Level:   modules.LevelSuccess,
		Attributes: map[string]string{
			"Zaman": time.Now().Format("02.01.2006 15:04"),
		},
	}
}

// escapeMarkdown neutralises the characters Telegram's Markdown parser treats
// as formatting, so user supplied text cannot break the message.
func escapeMarkdown(s string) string {
	r := strings.NewReplacer("_", "\\_", "*", "\\*", "[", "\\[", "`", "\\`")
	return r.Replace(s)
}

func hexToInt(hex string) int {
	hex = strings.TrimPrefix(hex, "#")
	n := 0
	for _, c := range hex {
		n <<= 4
		switch {
		case c >= '0' && c <= '9':
			n |= int(c - '0')
		case c >= 'a' && c <= 'f':
			n |= int(c-'a') + 10
		case c >= 'A' && c <= 'F':
			n |= int(c-'A') + 10
		default:
			return 0x2563EB
		}
	}
	return n
}
