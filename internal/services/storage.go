package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/smartcp/smartcp/internal/auth"
	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
)

// StorageService stores uploaded files and serves them back with an
// authorisation check, so an attachment can never be read by guessing a URL.
type StorageService struct{ c *Container }

// allowedMIME lists the content types an upload may declare. Anything that a
// browser could execute is refused outright.
var allowedMIME = map[string]bool{
	"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true,
	"application/pdf": true, "text/plain": true, "text/csv": true,
	"application/zip": true, "application/x-zip-compressed": true,
	"application/gzip": true, "application/x-gzip": true,
	"application/msword": true,
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document": true,
	"application/vnd.ms-excel": true,
	"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet": true,
	"application/octet-stream": true,
}

// blockedExtensions can never be uploaded regardless of declared MIME type.
var blockedExtensions = map[string]bool{
	".php": true, ".php3": true, ".php4": true, ".php5": true, ".phtml": true,
	".exe": true, ".sh": true, ".bash": true, ".bat": true, ".cmd": true,
	".com": true, ".cgi": true, ".pl": true, ".py": true, ".rb": true,
	".jsp": true, ".asp": true, ".aspx": true, ".js": true, ".htaccess": true,
	".svg": true, // SVG can carry script; images are accepted in raster formats
}

// UploadInput describes one incoming file.
type UploadInput struct {
	Filename string
	MIME     string
	Size     int64
	Reader   io.Reader
	RelType  string
	RelID    uint
	// ClientID scopes the file to an account for later authorisation.
	ClientID uint
}

// Upload validates and stores a file, returning its attachment record.
func (s *StorageService) Upload(ctx context.Context, in UploadInput) (*models.Attachment, error) {
	name := filepath.Base(strings.TrimSpace(in.Filename))
	if name == "" || name == "." || name == "/" {
		return nil, httpx.BadRequest("Dosya adı geçersiz")
	}
	if in.Size > s.c.Cfg.Storage.MaxUpload {
		return nil, httpx.BadRequest(fmt.Sprintf("Dosya çok büyük (en fazla %d MB)",
			s.c.Cfg.Storage.MaxUpload>>20))
	}

	ext := strings.ToLower(filepath.Ext(name))
	if blockedExtensions[ext] {
		return nil, httpx.BadRequest("Bu dosya türü yüklenemez: " + ext)
	}
	mimeType := in.MIME
	if mimeType == "" {
		mimeType = mime.TypeByExtension(ext)
	}
	if mimeType != "" && !allowedMIME[strings.SplitN(mimeType, ";", 2)[0]] {
		return nil, httpx.BadRequest("Desteklenmeyen dosya türü: " + mimeType)
	}

	// The stored name is random, so the original name can never influence the
	// path on disk and two uploads never collide.
	stored := time.Now().UTC().Format("2006/01/") + auth.RandomToken(32) + ext
	target := filepath.Join(s.c.Cfg.Storage.LocalPath, filepath.FromSlash(stored))

	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return nil, httpx.Internal(fmt.Errorf("dizin oluşturulamadı: %w", err))
	}

	file, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o640)
	if err != nil {
		return nil, httpx.Internal(fmt.Errorf("dosya oluşturulamadı: %w", err))
	}
	defer file.Close()

	// The hash lets duplicate uploads be spotted and integrity verified later.
	hasher := sha256.New()
	written, err := io.Copy(io.MultiWriter(file, hasher),
		io.LimitReader(in.Reader, s.c.Cfg.Storage.MaxUpload+1))
	if err != nil {
		os.Remove(target)
		return nil, httpx.Internal(fmt.Errorf("dosya yazılamadı: %w", err))
	}
	if written > s.c.Cfg.Storage.MaxUpload {
		os.Remove(target)
		return nil, httpx.BadRequest("Dosya boyut sınırını aştı")
	}

	uploader := "system"
	if actor := auth.FromContext(ctx); actor != nil {
		uploader = string(actor.Scope) + ":" + fmt.Sprint(actor.ID)
	}

	attachment := models.Attachment{
		RelType:    in.RelType,
		RelID:      in.RelID,
		Filename:   name,
		StoredName: stored,
		MimeType:   mimeType,
		Size:       written,
		UploadedBy: uploader,
		Checksum:   hex.EncodeToString(hasher.Sum(nil)),
	}
	if err := s.c.DB.WithContext(ctx).Create(&attachment).Error; err != nil {
		os.Remove(target)
		return nil, httpx.Internal(err)
	}
	return &attachment, nil
}

// Open returns a readable handle for an attachment the actor may see.
func (s *StorageService) Open(ctx context.Context, id uint) (*models.Attachment, *os.File, error) {
	var attachment models.Attachment
	if err := s.c.DB.WithContext(ctx).First(&attachment, id).Error; err != nil {
		return nil, nil, httpx.NotFound("Dosya bulunamadı")
	}
	if err := s.authorise(ctx, &attachment); err != nil {
		return nil, nil, err
	}

	// Cleaning and re-rooting the path defeats any traversal in the stored name.
	target := filepath.Join(s.c.Cfg.Storage.LocalPath,
		filepath.FromSlash(filepath.Clean("/"+attachment.StoredName)))
	root, err := filepath.Abs(s.c.Cfg.Storage.LocalPath)
	if err != nil {
		return nil, nil, httpx.Internal(err)
	}
	absolute, err := filepath.Abs(target)
	if err != nil || !strings.HasPrefix(absolute, root) {
		return nil, nil, httpx.NotFound("Dosya bulunamadı")
	}

	file, err := os.Open(absolute)
	if err != nil {
		return nil, nil, httpx.NotFound("Dosya diskte bulunamadı")
	}
	return &attachment, file, nil
}

// authorise checks that the requesting actor may read an attachment.
func (s *StorageService) authorise(ctx context.Context, attachment *models.Attachment) error {
	actor := auth.FromContext(ctx)
	if actor == nil {
		return httpx.Unauthorized("Oturum açmanız gerekiyor")
	}
	// Staff see every attachment; clients only their own records.
	if actor.IsAdmin() {
		return nil
	}
	if actor.ClientID == 0 {
		return httpx.Forbidden("Bu dosyaya erişiminiz yok")
	}

	switch attachment.RelType {
	case "ticket":
		var count int64
		s.c.DB.WithContext(ctx).Model(&models.Ticket{}).
			Where("id = ? AND client_id = ?", attachment.RelID, actor.ClientID).Count(&count)
		if count > 0 {
			return nil
		}
	case "ticket_reply":
		var count int64
		s.c.DB.WithContext(ctx).Model(&models.TicketReply{}).
			Joins("JOIN tickets ON tickets.id = ticket_replies.ticket_id").
			Where("ticket_replies.id = ? AND tickets.client_id = ? AND ticket_replies.internal = ?",
				attachment.RelID, actor.ClientID, false).Count(&count)
		if count > 0 {
			return nil
		}
	case "client":
		if attachment.RelID == actor.ClientID {
			return nil
		}
	case "pending":
		// A freshly uploaded file not yet linked belongs to its uploader.
		if attachment.UploadedBy == "client:"+fmt.Sprint(actor.ID) {
			return nil
		}
	}
	return httpx.Forbidden("Bu dosyaya erişiminiz yok")
}

// Attach links previously uploaded files to a record once it exists.
func (s *StorageService) Attach(ctx context.Context, ids []uint, relType string, relID uint) error {
	if len(ids) == 0 {
		return nil
	}
	return s.c.DB.WithContext(ctx).Model(&models.Attachment{}).
		Where("id IN ? AND rel_type = ?", ids, "pending").
		Updates(map[string]any{"rel_type": relType, "rel_id": relID}).Error
}

// For lists the attachments of a record.
func (s *StorageService) For(ctx context.Context, relType string, relID uint) []models.Attachment {
	var out []models.Attachment
	s.c.DB.WithContext(ctx).
		Where("rel_type = ? AND rel_id = ?", relType, relID).
		Order("id asc").Find(&out)
	return out
}

// Delete removes an attachment and its file.
func (s *StorageService) Delete(ctx context.Context, id uint) error {
	var attachment models.Attachment
	if err := s.c.DB.WithContext(ctx).First(&attachment, id).Error; err != nil {
		return httpx.NotFound("Dosya bulunamadı")
	}
	if err := s.authorise(ctx, &attachment); err != nil {
		return err
	}

	target := filepath.Join(s.c.Cfg.Storage.LocalPath, filepath.FromSlash(attachment.StoredName))
	// A missing file must not block removing the record.
	if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
		s.c.Log.Warn("dosya silinemedi", "path", target, "error", err)
	}
	return s.c.DB.WithContext(ctx).Delete(&attachment).Error
}

// PruneOrphans deletes uploads that were never linked to a record.
func (s *StorageService) PruneOrphans(ctx context.Context, olderThan time.Duration) (int, error) {
	var orphans []models.Attachment
	cutoff := time.Now().Add(-olderThan)
	if err := s.c.DB.WithContext(ctx).
		Where("rel_type = ? AND created_at < ?", "pending", cutoff).
		Limit(500).Find(&orphans).Error; err != nil {
		return 0, err
	}

	removed := 0
	for _, attachment := range orphans {
		target := filepath.Join(s.c.Cfg.Storage.LocalPath, filepath.FromSlash(attachment.StoredName))
		if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
			continue
		}
		if err := s.c.DB.WithContext(ctx).Delete(&attachment).Error; err == nil {
			removed++
		}
	}
	return removed, nil
}
