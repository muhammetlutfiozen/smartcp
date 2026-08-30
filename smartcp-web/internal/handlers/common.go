// Package handlers holds helpers shared by the admin, client and public
// HTTP handler packages.
package handlers

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/smartcp/smartcp/internal/auth"
	"github.com/smartcp/smartcp/internal/httpx"
)

// ParamUint reads a numeric path parameter.
func ParamUint(r *http.Request, name string) (uint, error) {
	raw := chi.URLParam(r, name)
	n, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || n == 0 {
		return 0, httpx.BadRequest("Geçersiz " + name + " değeri")
	}
	return uint(n), nil
}

// Param reads a string path parameter.
func Param(r *http.Request, name string) string {
	return strings.TrimSpace(chi.URLParam(r, name))
}

// ClientID returns the client account the request acts on behalf of.
func ClientID(r *http.Request) (uint, error) {
	actor := auth.FromRequest(r)
	if actor == nil || actor.ClientID == 0 {
		return 0, httpx.Forbidden("Bu işlem için bir müşteri hesabı gereklidir")
	}
	return actor.ClientID, nil
}

// Actor returns the request principal.
func Actor(r *http.Request) *auth.Actor { return auth.FromRequest(r) }

// IDList parses a comma separated list of ids from a query parameter.
func IDList(r *http.Request, key string) []uint {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return nil
	}
	var out []uint
	for _, part := range strings.Split(raw, ",") {
		if n, err := strconv.ParseUint(strings.TrimSpace(part), 10, 64); err == nil {
			out = append(out, uint(n))
		}
	}
	return out
}

// UploadedFile is one file taken from a multipart request.
type UploadedFile struct {
	Filename string
	MIME     string
	Size     int64
	Reader   io.Reader
	Close    func() error
}

// ReadUpload parses a multipart request and returns the named file part.
// The caller must call Close when done.
func ReadUpload(r *http.Request, field string, maxBytes int64) (*UploadedFile, error) {
	if err := r.ParseMultipartForm(maxBytes); err != nil {
		return nil, httpx.BadRequest("Dosya okunamadı: " + err.Error())
	}

	file, header, err := r.FormFile(field)
	if err != nil {
		return nil, httpx.BadRequest("Dosya seçilmedi")
	}
	return &UploadedFile{
		Filename: header.Filename,
		MIME:     header.Header.Get("Content-Type"),
		Size:     header.Size,
		Reader:   file,
		Close:    file.Close,
	}, nil
}

// ServeAttachment writes a stored file to the response with a safe filename.
func ServeAttachment(w http.ResponseWriter, name, mimeType string, size int64, body io.Reader, inline bool) {
	disposition := "attachment"
	if inline {
		disposition = "inline"
	}
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}

	// The filename is sent twice: a plain ASCII fallback and a UTF-8 form, so
	// Turkish characters survive in browsers that support RFC 5987.
	ascii := strings.Map(func(r rune) rune {
		if r < 32 || r > 126 || r == '"' || r == '\\' {
			return '_'
		}
		return r
	}, name)

	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`%s; filename="%s"; filename*=UTF-8''%s`,
		disposition, ascii, url.PathEscape(name)))
	if size > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	}
	// Downloads are per-user; a shared cache must never keep one.
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")

	// A copy failure here means the client hung up mid-download; the headers
	// are already sent, so there is nothing useful left to report.
	_, _ = io.Copy(w, body)
}
