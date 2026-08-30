package services

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
)

// SupportService manages the public content: knowledgebase, downloads,
// announcements and the network status page.
type SupportService struct{ c *Container }

var slugStripper = regexp.MustCompile(`[^a-z0-9]+`)

// Slugify renders a URL friendly identifier, transliterating Turkish letters.
func Slugify(s string) string {
	replacer := strings.NewReplacer(
		"ı", "i", "İ", "i", "ş", "s", "Ş", "s", "ğ", "g", "Ğ", "g",
		"ü", "u", "Ü", "u", "ö", "o", "Ö", "o", "ç", "c", "Ç", "c",
	)
	s = replacer.Replace(strings.ToLower(strings.TrimSpace(s)))
	s = slugStripper.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		return "icerik"
	}
	if len(s) > 180 {
		s = s[:180]
	}
	return s
}

// KBSearch returns published articles matching a query.
func (s *SupportService) KBSearch(ctx context.Context, query string, categoryID uint, page httpx.Page) ([]models.KBArticle, int64, error) {
	q := s.c.DB.WithContext(ctx).Model(&models.KBArticle{}).
		Where("published = ? AND private = ?", true, false)

	if query != "" {
		term := httpx.LikeTerm(query)
		q = q.Where("title LIKE ? OR text LIKE ?", term, term)
	}
	if categoryID > 0 {
		// Category ids are stored as a JSON list, so a substring match is the
		// portable way to filter without a join table.
		q = q.Where("category_ids LIKE ?", httpx.LikeTerm(`"`+uintToStr(categoryID)+`"`))
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, httpx.Internal(err)
	}
	var out []models.KBArticle
	err := q.Order(page.OrderBy("sort_order", "views", "title", "id")).
		Limit(page.Limit()).Offset(page.Offset()).Find(&out).Error
	if err != nil {
		return nil, 0, httpx.Internal(err)
	}
	return out, total, nil
}

// KBArticle loads an article by slug and records the view.
func (s *SupportService) KBArticle(ctx context.Context, slug string) (*models.KBArticle, error) {
	var article models.KBArticle
	if err := s.c.DB.WithContext(ctx).
		Where("slug = ? AND published = ?", slug, true).First(&article).Error; err != nil {
		return nil, httpx.NotFound("Makale bulunamadı")
	}
	s.c.DB.WithContext(ctx).Model(&article).Update("views", gorm.Expr("views + 1"))
	return &article, nil
}

// RateArticle records whether an article was useful.
func (s *SupportService) RateArticle(ctx context.Context, id uint, useful bool) error {
	column := "not_useful"
	if useful {
		column = "useful"
	}
	return s.c.DB.WithContext(ctx).Model(&models.KBArticle{}).
		Where("id = ?", id).Update(column, gorm.Expr(column+" + 1")).Error
}

// Announcements returns the published news items.
func (s *SupportService) Announcements(ctx context.Context, page httpx.Page) ([]models.Announcement, int64, error) {
	q := s.c.DB.WithContext(ctx).Model(&models.Announcement{}).Where("published = ?", true)

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, httpx.Internal(err)
	}
	var out []models.Announcement
	err := q.Order("date desc").Limit(page.Limit()).Offset(page.Offset()).Find(&out).Error
	if err != nil {
		return nil, 0, httpx.Internal(err)
	}
	return out, total, nil
}

// Downloads returns the files a client may access.
func (s *SupportService) Downloads(ctx context.Context, categoryID uint, isClient bool, page httpx.Page) ([]models.Download, int64, error) {
	q := s.c.DB.WithContext(ctx).Model(&models.Download{}).Where("hidden = ?", false)
	if !isClient {
		q = q.Where("clients_only = ?", false)
	}
	if categoryID > 0 {
		q = q.Where("category_id = ?", categoryID)
	}
	if page.Search != "" {
		term := httpx.LikeTerm(page.Search)
		q = q.Where("title LIKE ? OR description LIKE ?", term, term)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, httpx.Internal(err)
	}
	var out []models.Download
	err := q.Order("title asc").Limit(page.Limit()).Offset(page.Offset()).Find(&out).Error
	if err != nil {
		return nil, 0, httpx.Internal(err)
	}
	return out, total, nil
}

// NetworkStatus returns the public incident list.
func (s *SupportService) NetworkStatus(ctx context.Context) ([]models.NetworkIssue, error) {
	var out []models.NetworkIssue
	cutoff := time.Now().AddDate(0, 0, -30)
	err := s.c.DB.WithContext(ctx).
		Where("public = ? AND (status <> ? OR start_date >= ?)", true, "resolved", cutoff).
		Order("start_date desc").Limit(50).Find(&out).Error
	if err != nil {
		return nil, httpx.Internal(err)
	}
	return out, nil
}

func uintToStr(v uint) string {
	if v == 0 {
		return "0"
	}
	var b [20]byte
	pos := len(b)
	for v > 0 {
		pos--
		b[pos] = byte('0' + v%10)
		v /= 10
	}
	return string(b[pos:])
}

// OpenDownload resolves a catalogue download for a client, enforcing the
// product entitlement a file may require.
//
// A file returns an open handle; a link returns its URL with a nil reader.
func (s *SupportService) OpenDownload(ctx context.Context, downloadID, clientID uint) (location, filename string, reader io.ReadCloser, err error) {
	var download models.Download
	if err := s.c.DB.WithContext(ctx).First(&download, downloadID).Error; err != nil {
		return "", "", nil, httpx.NotFound("Dosya bulunamadı")
	}
	if download.Hidden {
		return "", "", nil, httpx.NotFound("Dosya bulunamadı")
	}
	if download.ClientsOnly && clientID == 0 {
		return "", "", nil, httpx.Forbidden("Bu dosya yalnızca müşterilere açıktır")
	}

	// A download tied to products is only for clients who own one of them.
	if len(download.ProductIDs) > 0 {
		ids := make([]string, 0, len(download.ProductIDs))
		ids = append(ids, download.ProductIDs...)

		var owned int64
		s.c.DB.WithContext(ctx).Model(&models.Service{}).
			Where("client_id = ? AND product_id IN ? AND status IN ?", clientID, ids,
				[]models.ServiceStatus{models.SvcActive, models.SvcSuspended}).
			Count(&owned)
		if owned == 0 {
			return "", "", nil, httpx.Forbidden("Bu dosya için gerekli ürüne sahip değilsiniz")
		}
	}

	s.c.DB.WithContext(ctx).Model(&download).
		Update("download_count", gorm.Expr("download_count + 1"))

	if download.Type == "link" || strings.HasPrefix(download.Location, "http") {
		return download.Location, download.Title, nil, nil
	}

	// A stored file is read from inside the upload root only.
	root, err := filepath.Abs(s.c.Cfg.Storage.LocalPath)
	if err != nil {
		return "", "", nil, httpx.Internal(err)
	}
	target := filepath.Join(root, filepath.FromSlash(filepath.Clean("/"+download.Location)))
	if !strings.HasPrefix(target, root) {
		return "", "", nil, httpx.NotFound("Dosya bulunamadı")
	}

	file, err := os.Open(target)
	if err != nil {
		return "", "", nil, httpx.NotFound("Dosya diskte bulunamadı")
	}
	name := download.Title
	if ext := filepath.Ext(download.Location); ext != "" && !strings.HasSuffix(name, ext) {
		name += ext
	}
	return "", name, file, nil
}
