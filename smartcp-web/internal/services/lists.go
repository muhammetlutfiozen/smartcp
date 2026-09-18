package services

import (
	"context"
	"strings"

	"github.com/smartcp/smartcp/internal/models"
)

// ListService answers the yes/no questions the simple administrative lists
// exist for: is this e-mail banned, does this text trip the spam filter.
type ListService struct{ c *Container }

// entries reads one active list, lower-cased for matching.
func (s *ListService) entries(ctx context.Context, kind string) []string {
	var rows []models.ListEntry
	s.c.DB.WithContext(ctx).Where("kind = ? AND active = ?", kind, true).Find(&rows)
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		if value := strings.ToLower(strings.TrimSpace(row.Value)); value != "" {
			out = append(out, value)
		}
	}
	return out
}

// EmailBanned reports whether an address may not register or open tickets.
// An entry is either a full address or a domain; a leading @ or * is
// tolerated because that is how people write them.
func (s *ListService) EmailBanned(ctx context.Context, email string) bool {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return false
	}
	domain := ""
	if at := strings.LastIndex(email, "@"); at >= 0 {
		domain = email[at+1:]
	}
	for _, entry := range s.entries(ctx, "banned_email") {
		entry = strings.TrimLeft(entry, "@*")
		if entry == email || (domain != "" && (entry == domain || strings.HasSuffix(domain, "."+entry))) {
			return true
		}
	}
	return false
}

// LooksLikeSpam reports whether a ticket's text contains a filtered phrase.
func (s *ListService) LooksLikeSpam(ctx context.Context, parts ...string) (string, bool) {
	text := strings.ToLower(strings.Join(parts, "\n"))
	for _, phrase := range s.entries(ctx, "spam_filter") {
		if strings.Contains(text, phrase) {
			return phrase, true
		}
	}
	return "", false
}
