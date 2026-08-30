package admin

import (
	"bytes"
	"net/http"
	"strings"

	"github.com/smartcp/smartcp/internal/handlers"
	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/services"
)

// ExportDatasets lists the collections that can be downloaded as CSV.
func (h *Handler) ExportDatasets(w http.ResponseWriter, r *http.Request) {
	httpx.OK(w, h.svc.Exports.Datasets())
}

// Export streams one collection as a CSV attachment. The dataset is rendered
// into memory first so a mid-stream failure still returns a JSON error rather
// than a truncated file.
func (h *Handler) Export(w http.ResponseWriter, r *http.Request) {
	dataset := handlers.Param(r, "dataset")

	var buf bytes.Buffer
	filename, err := h.svc.Exports.Export(r.Context(), dataset, httpx.ParsePage(r), &buf)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}

	h.svc.Activity.Recordf(r.Context(), "data.export", "export", 0,
		"%s dışa aktarıldı", dataset)
	handlers.ServeAttachment(w, services.SafeFilename(filename), "text/csv; charset=utf-8",
		int64(buf.Len()), &buf, false)
}

// InvoicePDF streams a printable copy of any invoice.
func (h *Handler) InvoicePDF(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}

	document, filename, err := h.svc.Invoices.InvoicePDF(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	handlers.ServeAttachment(w, filename, "application/pdf",
		int64(len(document)), bytes.NewReader(document), true)
}

// QuotePDF streams a printable copy of any quote.
func (h *Handler) QuotePDF(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}

	document, filename, err := h.svc.Invoices.QuotePDF(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	handlers.ServeAttachment(w, filename, "application/pdf",
		int64(len(document)), bytes.NewReader(document), true)
}

// UploadFile stores a file staff attach to a ticket reply. It is kept
// unlinked ("pending") until the reply that references it is created.
func (h *Handler) UploadFile(w http.ResponseWriter, r *http.Request) {
	upload, err := handlers.ReadUpload(r, "file", h.cfg.Storage.MaxUpload)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	defer upload.Close()

	attachment, err := h.svc.Storage.Upload(r.Context(), services.UploadInput{
		Filename: upload.Filename, MIME: upload.MIME, Size: upload.Size,
		Reader: upload.Reader, RelType: "pending",
	})
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Created(w, attachment)
}

// DownloadFile streams an attachment to staff. The storage layer authorises the
// read, and it lets any signed-in operator see every file.
func (h *Handler) DownloadFile(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}

	attachment, file, err := h.svc.Storage.Open(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	defer file.Close()

	inline := strings.HasPrefix(attachment.MimeType, "image/")
	handlers.ServeAttachment(w, attachment.Filename, attachment.MimeType,
		attachment.Size, file, inline)
}

// CampaignAudience reports how many clients a filter would reach, so the
// operator sees the blast radius before sending.
func (h *Handler) CampaignAudience(w http.ResponseWriter, r *http.Request) {
	var filter services.AudienceFilter
	if err := httpx.Decode(r, &filter); err != nil {
		httpx.Error(w, r, err)
		return
	}

	count, err := h.svc.Marketing.Count(r.Context(), filter)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, map[string]int{"recipients": count})
}

// SendCampaign starts a bulk e-mail send, or delivers a single test message.
func (h *Handler) SendCampaign(w http.ResponseWriter, r *http.Request) {
	var in services.CampaignInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, r, err)
		return
	}

	result, err := h.svc.Marketing.Send(r.Context(), in)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, result)
}
