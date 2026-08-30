package admin

import (
	"strings"

	"gorm.io/gorm"

	"github.com/smartcp/smartcp/internal/services"
)

// gormDB aliases the GORM handle so Preload callbacks stay readable.
type gormDB = gorm.DB

// slugify renders a URL friendly identifier from a display name.
func slugify(s string) string { return services.Slugify(s) }

// containsFold reports a case-insensitive substring match.
func containsFold(haystack, needle string) bool {
	return strings.Contains(strings.ToLower(haystack), strings.ToLower(needle))
}
