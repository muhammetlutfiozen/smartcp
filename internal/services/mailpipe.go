package services

import (
	"context"
	"fmt"
	"io"
	"mime"
	"regexp"
	"strings"
	"time"

	"github.com/emersion/go-imap"
	"github.com/emersion/go-imap/client"
	"github.com/emersion/go-message"
	"github.com/emersion/go-message/charset"
	"github.com/emersion/go-message/mail"

	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
)

// MailPipeService turns incoming e-mail into support tickets and replies,
// the Smart CP counterpart of the WHMCS e-mail piping/POP import.
type MailPipeService struct{ c *Container }

// ticketRefPattern finds the ticket number a reply belongs to. The number is
// placed in the subject as [TKT-000123] when the platform sends a message.
var ticketRefPattern = regexp.MustCompile(`\[([A-ZĞÜŞİÖÇ]{2,6}-\d{4,12})\]`)

// PipeResult reports one mailbox poll.
type PipeResult struct {
	Department string   `json:"department"`
	Fetched    int      `json:"fetched"`
	Tickets    int      `json:"tickets"`
	Replies    int      `json:"replies"`
	Skipped    int      `json:"skipped"`
	Errors     []string `json:"errors,omitempty"`
}

// PollAll polls every department that has a mailbox configured.
func (s *MailPipeService) PollAll(ctx context.Context) ([]PipeResult, error) {
	var departments []models.TicketDepartment
	if err := s.c.DB.WithContext(ctx).
		Where("pipe_replies = ? AND imap_host <> ''", true).
		Find(&departments).Error; err != nil {
		return nil, httpx.Internal(err)
	}

	results := make([]PipeResult, 0, len(departments))
	for _, department := range departments {
		result, err := s.Poll(ctx, department)
		if err != nil {
			result.Errors = append(result.Errors, err.Error())
			s.c.Log.Warn("posta kutusu okunamadı",
				"department", department.Name, "error", err.Error())
		}
		results = append(results, result)
	}
	return results, nil
}

// Poll reads unseen messages from one department's mailbox.
func (s *MailPipeService) Poll(ctx context.Context, department models.TicketDepartment) (PipeResult, error) {
	result := PipeResult{Department: department.Name}

	password := s.c.Cipher.MustDecrypt(department.IMAPPassEnc)
	if department.IMAPHost == "" || department.IMAPUser == "" || password == "" {
		return result, fmt.Errorf("posta kutusu yapılandırması eksik")
	}

	port := department.IMAPPort
	if port == 0 {
		port = 993
	}
	address := fmt.Sprintf("%s:%d", department.IMAPHost, port)

	var connection *client.Client
	var err error
	if department.IMAPSSL || port == 993 {
		connection, err = client.DialTLS(address, nil)
	} else {
		connection, err = client.Dial(address)
	}
	if err != nil {
		return result, fmt.Errorf("bağlanılamadı: %w", err)
	}
	defer connection.Logout()

	if err := connection.Login(department.IMAPUser, password); err != nil {
		return result, fmt.Errorf("giriş başarısız: %w", err)
	}
	if _, err := connection.Select("INBOX", false); err != nil {
		return result, fmt.Errorf("gelen kutusu açılamadı: %w", err)
	}

	criteria := imap.NewSearchCriteria()
	criteria.WithoutFlags = []string{imap.SeenFlag}
	ids, err := connection.Search(criteria)
	if err != nil {
		return result, fmt.Errorf("arama başarısız: %w", err)
	}
	if len(ids) == 0 {
		return result, nil
	}
	// A single poll never drains an unbounded backlog.
	if len(ids) > 100 {
		ids = ids[:100]
	}

	set := new(imap.SeqSet)
	set.AddNum(ids...)
	section := &imap.BodySectionName{}

	messages := make(chan *imap.Message, 20)
	fetchErr := make(chan error, 1)
	go func() {
		fetchErr <- connection.Fetch(set, []imap.FetchItem{section.FetchItem()}, messages)
	}()

	processed := new(imap.SeqSet)
	for message := range messages {
		result.Fetched++
		body := message.GetBody(section)
		if body == nil {
			result.Skipped++
			continue
		}

		parsed, err := s.parse(body)
		if err != nil {
			result.Skipped++
			result.Errors = append(result.Errors, err.Error())
			continue
		}

		created, err := s.ingest(ctx, department, parsed)
		if err != nil {
			result.Skipped++
			result.Errors = append(result.Errors, err.Error())
			continue
		}
		if created {
			result.Tickets++
		} else {
			result.Replies++
		}
		processed.AddNum(message.SeqNum)
	}

	if err := <-fetchErr; err != nil {
		return result, fmt.Errorf("mesajlar alınamadı: %w", err)
	}

	// Only messages that were actually turned into a ticket are marked read,
	// so a parsing failure can be retried after the cause is fixed.
	if !processed.Empty() {
		item := imap.FormatFlagsOp(imap.AddFlags, true)
		if err := connection.Store(processed, item, []any{imap.SeenFlag}, nil); err != nil {
			s.c.Log.Warn("mesajlar okundu olarak işaretlenemedi", "error", err.Error())
		}
	}
	return result, nil
}

// incoming is a parsed message reduced to what a ticket needs.
type incoming struct {
	From    string
	Name    string
	Subject string
	Body    string
	Date    time.Time
}

// parse reads an RFC 5322 message, preferring its plain text part.
func (s *MailPipeService) parse(r io.Reader) (*incoming, error) {
	reader, err := mail.CreateReader(r)
	if err != nil {
		return nil, fmt.Errorf("mesaj çözümlenemedi: %w", err)
	}
	defer reader.Close()

	out := &incoming{Date: time.Now()}

	if addresses, err := reader.Header.AddressList("From"); err == nil && len(addresses) > 0 {
		out.From = strings.ToLower(addresses[0].Address)
		out.Name = addresses[0].Name
	}
	if subject, err := reader.Header.Subject(); err == nil {
		out.Subject = subject
	}
	if date, err := reader.Header.Date(); err == nil && !date.IsZero() {
		out.Date = date
	}
	if out.From == "" {
		return nil, fmt.Errorf("gönderen adresi okunamadı")
	}

	var plain, html string
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			break
		}
		header, ok := part.Header.(*mail.InlineHeader)
		if !ok {
			// Attachments are not imported; the text body is what matters.
			continue
		}
		contentType, _, _ := header.ContentType()
		content, err := io.ReadAll(io.LimitReader(part.Body, 1<<20))
		if err != nil {
			continue
		}
		switch {
		case strings.HasPrefix(contentType, "text/plain") && plain == "":
			plain = string(content)
		case strings.HasPrefix(contentType, "text/html") && html == "":
			html = string(content)
		}
	}

	body := plain
	if body == "" {
		body = htmlToText(html)
	}
	out.Body = stripQuotedReply(strings.TrimSpace(body))
	if out.Body == "" {
		return nil, fmt.Errorf("boş mesaj gövdesi")
	}
	if out.Subject == "" {
		out.Subject = "(konu yok)"
	}
	return out, nil
}

// quoteMarkers begin the quoted history a mail client appends to a reply.
var quoteMarkers = []string{
	"\n-----Original Message-----",
	"\n________________________________",
	"\n--- Orijinal mesaj ---",
	"\nOn ", // "On <date>, <name> wrote:"
	"\ntarihinde ",
}

// stripQuotedReply removes the quoted original from a reply so a ticket thread
// does not grow a copy of itself with every message.
func stripQuotedReply(body string) string {
	cut := len(body)
	for _, marker := range quoteMarkers {
		if index := strings.Index(body, marker); index > 0 && index < cut {
			cut = index
		}
	}
	// A line of ">" quoting also marks the start of the history.
	lines := strings.Split(body[:cut], "\n")
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), ">") {
			break
		}
		kept = append(kept, line)
	}
	return strings.TrimSpace(strings.Join(kept, "\n"))
}

// ingest turns a parsed message into a new ticket or a reply on an existing one.
func (s *MailPipeService) ingest(ctx context.Context, department models.TicketDepartment, message *incoming) (created bool, err error) {
	// A known sender is linked to their account so the ticket lands correctly.
	var client models.Client
	hasClient := s.c.DB.WithContext(ctx).
		Where("email = ?", message.From).First(&client).Error == nil

	// A subject carrying a ticket number is a reply to that ticket.
	if match := ticketRefPattern.FindStringSubmatch(message.Subject); len(match) == 2 {
		var ticket models.Ticket
		if err := s.c.DB.WithContext(ctx).
			Where("number = ?", match[1]).First(&ticket).Error; err == nil {
			// The sender must own the ticket, otherwise anyone quoting a number
			// could post into someone else's conversation.
			authorised := ticket.Email == message.From ||
				(hasClient && ticket.ClientID != nil && *ticket.ClientID == client.ID)
			if !authorised {
				return false, fmt.Errorf("yetkisiz yanıt denemesi: %s", message.From)
			}

			reply := models.TicketReply{
				TicketID: ticket.ID, Name: message.Name, Email: message.From,
				Message: message.Body, Date: message.Date,
			}
			if ticket.ClientID != nil {
				reply.ClientID = ticket.ClientID
			}
			if err := s.c.DB.WithContext(ctx).Create(&reply).Error; err != nil {
				return false, err
			}
			s.c.DB.WithContext(ctx).Model(&ticket).Updates(map[string]any{
				"status": models.TicketCustomerReply, "last_reply": message.Date,
				"last_replier": "client",
			})
			return false, nil
		}
	}

	// Otherwise this opens a new ticket.
	input := OpenInput{
		DepartmentID: department.ID,
		Subject:      cleanSubject(message.Subject),
		Message:      message.Body,
		Priority:     models.PriorityMedium,
		Name:         message.Name,
		Email:        message.From,
	}
	if hasClient {
		id := client.ID
		input.ClientID = &id
	} else if department.ClientsOnly {
		return false, fmt.Errorf("bilinmeyen gönderen, departman yalnızca müşterilere açık: %s", message.From)
	}

	if _, err := s.c.Tickets.Open(ctx, input); err != nil {
		return false, err
	}
	return true, nil
}

// subjectPrefixes are the reply and forward markers mail clients prepend.
var subjectPrefixes = []string{"re:", "ynt:", "fwd:", "fw:", "ilt:"}

// cleanSubject strips reply prefixes and any ticket reference.
func cleanSubject(subject string) string {
	subject = ticketRefPattern.ReplaceAllString(subject, "")
	subject = strings.TrimSpace(subject)

	// Prefixes can be stacked ("Re: Ynt: …"), so strip until none remain.
	for changed := true; changed; {
		changed = false
		lower := strings.ToLower(subject)
		for _, prefix := range subjectPrefixes {
			if strings.HasPrefix(lower, prefix) {
				subject = strings.TrimSpace(subject[len(prefix):])
				changed = true
				break
			}
		}
	}
	if subject == "" {
		return "(konu yok)"
	}
	return subject
}

// init installs a permissive charset reader so mail in ISO-8859-9 or
// windows-1254 — still common from older Turkish clients — is decoded rather
// than rejected.
func init() {
	mime.AddExtensionType(".txt", "text/plain")

	message.CharsetReader = func(label string, input io.Reader) (io.Reader, error) {
		reader, err := charset.Reader(label, input)
		if err != nil {
			// An unknown charset must not lose the message; fall back to raw
			// bytes, which are readable for the Latin subset at least.
			return input, nil
		}
		return reader, nil
	}
}
