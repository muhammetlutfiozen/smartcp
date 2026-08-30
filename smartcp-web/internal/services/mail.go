package services

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"html/template"
	"mime"
	"net"
	"net/smtp"
	"regexp"
	"strings"
	"time"

	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
)

// MailService renders e-mail templates and delivers them over SMTP.
type MailService struct{ c *Container }

// Message is one outbound e-mail.
type Message struct {
	To       []string
	CC       []string
	BCC      []string
	Subject  string
	HTMLBody string
	TextBody string
	FromName string
	FromMail string
	ReplyTo  string
	ClientID uint
	Template string
}

// whmcsVar matches the {$variable} placeholders WHMCS templates use, so
// templates imported from WHMCS render without being rewritten by hand.
var whmcsVar = regexp.MustCompile(`\{\$([a-zA-Z0-9_.]+)\}`)

// normaliseTemplate converts WHMCS placeholder syntax into Go template syntax.
func normaliseTemplate(body string) string {
	return whmcsVar.ReplaceAllString(body, "{{.$1}}")
}

// Render fills a template body with the supplied variables.
func (s *MailService) Render(body string, vars map[string]any) (string, error) {
	tpl, err := template.New("mail").Option("missingkey=zero").Parse(normaliseTemplate(body))
	if err != nil {
		return "", fmt.Errorf("şablon çözümlenemedi: %w", err)
	}
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, vars); err != nil {
		return "", fmt.Errorf("şablon işlenemedi: %w", err)
	}
	return buf.String(), nil
}

// SendTemplate renders a stored template and sends it to a client.
// Delivery failures are logged rather than returned, because e-mail must never
// roll back the business action that triggered it.
func (s *MailService) SendTemplate(ctx context.Context, slug string, clientID uint, vars map[string]any) {
	if err := s.sendTemplate(ctx, slug, clientID, vars); err != nil {
		s.c.Log.Warn("e-posta gönderilemedi",
			"template", slug, "client_id", clientID, "error", err.Error())
	}
}

func (s *MailService) sendTemplate(ctx context.Context, slug string, clientID uint, vars map[string]any) error {
	var tpl models.EmailTemplate
	err := s.c.DB.WithContext(ctx).Where("slug = ?", slug).First(&tpl).Error
	if err != nil {
		return fmt.Errorf("e-posta şablonu bulunamadı: %s", slug)
	}
	if tpl.Disabled {
		return nil
	}

	recipients := []string{}
	if clientID > 0 {
		var client models.Client
		if err := s.c.DB.WithContext(ctx).First(&client, clientID).Error; err == nil {
			recipients = append(recipients, client.Email)
			vars = s.withClientVars(vars, &client)
		}
	}
	if to, ok := vars["to"].(string); ok && to != "" {
		recipients = []string{to}
	}
	if len(recipients) == 0 {
		return fmt.Errorf("alıcı adresi yok")
	}

	vars = s.withSystemVars(ctx, vars)

	subject, err := s.Render(tpl.Subject, vars)
	if err != nil {
		return err
	}
	body, err := s.Render(tpl.Body, vars)
	if err != nil {
		return err
	}

	msg := Message{
		To:       recipients,
		Subject:  subject,
		HTMLBody: body,
		FromName: tpl.FromName,
		FromMail: tpl.FromEmail,
		ClientID: clientID,
		Template: slug,
	}
	if tpl.CopyTo != "" {
		msg.CC = splitAddresses(tpl.CopyTo)
	}
	if tpl.BlindCopyTo != "" {
		msg.BCC = splitAddresses(tpl.BlindCopyTo)
	}
	return s.Send(ctx, msg)
}

// withSystemVars adds the company placeholders every template may reference.
func (s *MailService) withSystemVars(ctx context.Context, vars map[string]any) map[string]any {
	if vars == nil {
		vars = map[string]any{}
	}
	vars["company_name"] = s.c.Settings.GetOr(ctx, SetCompanyName, s.c.Cfg.App.CompanyName)
	vars["company_address"] = s.c.Settings.Get(ctx, SetCompanyAddress)
	vars["support_email"] = s.c.Settings.GetOr(ctx, SetSupportEmail, s.c.Cfg.App.SupportMail)
	vars["client_url"] = s.c.Cfg.App.ClientURL
	vars["logo_url"] = s.c.Settings.Get(ctx, SetLogoURL)
	vars["year"] = time.Now().Year()
	vars["date"] = time.Now().Format("02.01.2006")
	return vars
}

func (s *MailService) withClientVars(vars map[string]any, client *models.Client) map[string]any {
	if vars == nil {
		vars = map[string]any{}
	}
	vars["client_id"] = client.ID
	vars["client_name"] = client.FullName()
	vars["client_first_name"] = client.FirstName
	vars["client_last_name"] = client.LastName
	vars["client_email"] = client.Email
	vars["client_company"] = client.CompanyName
	return vars
}

// Send delivers a message and records it in the e-mail log.
func (s *MailService) Send(ctx context.Context, msg Message) error {
	if msg.FromMail == "" {
		msg.FromMail = s.c.Cfg.Mail.FromEmail
	}
	if msg.FromName == "" {
		msg.FromName = s.c.Settings.GetOr(ctx, SetCompanyName, s.c.Cfg.Mail.FromName)
	}
	if msg.TextBody == "" {
		msg.TextBody = htmlToText(msg.HTMLBody)
	}

	logEntry := models.EmailLog{
		ClientID: msg.ClientID,
		Subject:  msg.Subject,
		Body:     msg.HTMLBody,
		To:       strings.Join(msg.To, ", "),
		CC:       strings.Join(msg.CC, ", "),
		BCC:      strings.Join(msg.BCC, ", "),
		Date:     time.Now(),
		Template: msg.Template,
		Status:   "sent",
	}

	err := s.deliver(ctx, msg)
	if err != nil {
		logEntry.Status = "failed"
		logEntry.Error = err.Error()
	}
	if dbErr := s.c.DB.WithContext(ctx).Create(&logEntry).Error; dbErr != nil {
		s.c.Log.Warn("e-posta günlüğü yazılamadı", "error", dbErr)
	}
	return err
}

func (s *MailService) deliver(ctx context.Context, msg Message) error {
	cfg := s.c.Cfg.Mail
	if cfg.Driver == "log" {
		s.c.Log.Info("e-posta (log sürücüsü)",
			"to", strings.Join(msg.To, ","), "subject", msg.Subject)
		return nil
	}

	raw := buildMIME(msg)
	addr := net.JoinHostPort(cfg.Host, fmt.Sprint(cfg.Port))
	recipients := append(append(append([]string{}, msg.To...), msg.CC...), msg.BCC...)

	var auth smtp.Auth
	if cfg.Username != "" {
		auth = smtp.PlainAuth("", cfg.Username, cfg.Password, cfg.Host)
	}

	// Implicit TLS (port 465) needs the connection wrapped before the greeting;
	// STARTTLS upgrades an established plaintext connection.
	if cfg.Encryption == "ssl" {
		conn, err := tls.Dial("tcp", addr, &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12})
		if err != nil {
			return fmt.Errorf("SMTP TLS bağlantısı kurulamadı: %w", err)
		}
		defer conn.Close()

		client, err := smtp.NewClient(conn, cfg.Host)
		if err != nil {
			return fmt.Errorf("SMTP istemcisi oluşturulamadı: %w", err)
		}
		defer client.Quit()
		return sendVia(client, auth, cfg.FromEmail, recipients, raw)
	}

	client, err := smtp.Dial(addr)
	if err != nil {
		return fmt.Errorf("SMTP sunucusuna bağlanılamadı: %w", err)
	}
	defer client.Quit()

	if cfg.Encryption == "tls" {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(&tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12}); err != nil {
				return fmt.Errorf("STARTTLS başarısız: %w", err)
			}
		}
	}
	return sendVia(client, auth, cfg.FromEmail, recipients, raw)
}

func sendVia(client *smtp.Client, auth smtp.Auth, from string, to []string, body []byte) error {
	if auth != nil {
		if ok, _ := client.Extension("AUTH"); ok {
			if err := client.Auth(auth); err != nil {
				return fmt.Errorf("SMTP kimlik doğrulaması başarısız: %w", err)
			}
		}
	}
	if err := client.Mail(from); err != nil {
		return fmt.Errorf("gönderen reddedildi: %w", err)
	}
	for _, addr := range to {
		if addr = strings.TrimSpace(addr); addr == "" {
			continue
		}
		if err := client.Rcpt(addr); err != nil {
			return fmt.Errorf("alıcı reddedildi (%s): %w", addr, err)
		}
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("veri aktarımı başlatılamadı: %w", err)
	}
	if _, err := w.Write(body); err != nil {
		return fmt.Errorf("mesaj yazılamadı: %w", err)
	}
	return w.Close()
}

// buildMIME renders a multipart/alternative message with both bodies.
func buildMIME(msg Message) []byte {
	boundary := "scp-boundary-" + fmt.Sprint(time.Now().UnixNano())
	var b strings.Builder

	b.WriteString("From: " + mime.QEncoding.Encode("utf-8", msg.FromName) + " <" + msg.FromMail + ">\r\n")
	b.WriteString("To: " + strings.Join(msg.To, ", ") + "\r\n")
	if len(msg.CC) > 0 {
		b.WriteString("Cc: " + strings.Join(msg.CC, ", ") + "\r\n")
	}
	if msg.ReplyTo != "" {
		b.WriteString("Reply-To: " + msg.ReplyTo + "\r\n")
	}
	b.WriteString("Subject: " + mime.QEncoding.Encode("utf-8", msg.Subject) + "\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Date: " + time.Now().Format(time.RFC1123Z) + "\r\n")
	b.WriteString("X-Mailer: Smart CP\r\n")
	b.WriteString("Content-Type: multipart/alternative; boundary=\"" + boundary + "\"\r\n\r\n")

	b.WriteString("--" + boundary + "\r\n")
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	b.WriteString("Content-Transfer-Encoding: 8bit\r\n\r\n")
	b.WriteString(msg.TextBody + "\r\n\r\n")

	b.WriteString("--" + boundary + "\r\n")
	b.WriteString("Content-Type: text/html; charset=UTF-8\r\n")
	b.WriteString("Content-Transfer-Encoding: 8bit\r\n\r\n")
	b.WriteString(msg.HTMLBody + "\r\n\r\n")

	b.WriteString("--" + boundary + "--\r\n")
	return []byte(b.String())
}

var tagStripper = regexp.MustCompile(`<[^>]*>`)

// htmlToText renders a rough plain text alternative for HTML bodies.
func htmlToText(html string) string {
	text := strings.ReplaceAll(html, "<br>", "\n")
	text = strings.ReplaceAll(text, "<br/>", "\n")
	text = strings.ReplaceAll(text, "<br />", "\n")
	text = strings.ReplaceAll(text, "</p>", "\n\n")
	text = strings.ReplaceAll(text, "</tr>", "\n")
	text = tagStripper.ReplaceAllString(text, "")
	replacer := strings.NewReplacer("&nbsp;", " ", "&amp;", "&", "&lt;", "<",
		"&gt;", ">", "&quot;", `"`, "&#39;", "'")
	text = replacer.Replace(text)
	// Collapse the blank lines stripping tags leaves behind.
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	blank := 0
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			blank++
			if blank > 1 {
				continue
			}
		} else {
			blank = 0
		}
		out = append(out, line)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

func splitAddresses(s string) []string {
	var out []string
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' }) {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// TestConnection verifies the SMTP settings by sending a probe message.
func (s *MailService) TestConnection(ctx context.Context, to string) error {
	if to == "" {
		return httpx.BadRequest("Test için bir e-posta adresi girin")
	}
	return s.Send(ctx, Message{
		To:       []string{to},
		Subject:  "Smart CP SMTP testi",
		HTMLBody: "<p>Bu mesajı aldıysanız SMTP yapılandırmanız doğru çalışıyor.</p>",
		Template: "smtp_test",
	})
}
