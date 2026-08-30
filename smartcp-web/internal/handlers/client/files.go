package client

import (
	"net/http"

	"github.com/smartcp/smartcp/internal/handlers"
	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/services"
)

// UploadFile accepts a ticket attachment before the ticket itself exists.
// The file is stored as "pending" and linked once the ticket is created.
func (h *Handler) UploadFile(w http.ResponseWriter, r *http.Request) {
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}

	upload, err := handlers.ReadUpload(r, "file", h.cfg.Storage.MaxUpload)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	defer upload.Close()

	attachment, err := h.svc.Storage.Upload(r.Context(), services.UploadInput{
		Filename: upload.Filename, MIME: upload.MIME, Size: upload.Size,
		Reader: upload.Reader, RelType: "pending", ClientID: clientID,
	})
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Created(w, attachment)
}

// DownloadFile streams an attachment the signed-in client may read.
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

	// Images open in the browser; everything else downloads.
	inline := len(attachment.MimeType) > 6 && attachment.MimeType[:6] == "image/"
	handlers.ServeAttachment(w, attachment.Filename, attachment.MimeType,
		attachment.Size, file, inline)
}

// InvoicePDF streams a printable copy of one of the client's invoices.
func (h *Handler) InvoicePDF(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if _, err := h.owns(r, "invoices", id); err != nil {
		httpx.Error(w, r, err)
		return
	}

	document, filename, err := h.svc.Invoices.InvoicePDF(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	handlers.ServeAttachment(w, filename, "application/pdf",
		int64(len(document)), bytesReader(document), true)
}

// QuotePDF streams a printable copy of a quote addressed to the client.
func (h *Handler) QuotePDF(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if _, err := h.owns(r, "quotes", id); err != nil {
		httpx.Error(w, r, err)
		return
	}

	document, filename, err := h.svc.Invoices.QuotePDF(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	handlers.ServeAttachment(w, filename, "application/pdf",
		int64(len(document)), bytesReader(document), true)
}

// Downloads lists the files the client may fetch, honouring the entitlement
// rules a download carries.
func (h *Handler) Downloads(w http.ResponseWriter, r *http.Request) {
	page := httpx.ParsePage(r)
	items, total, err := h.svc.Support.Downloads(r.Context(),
		httpx.QueryUint(r, "category_id"), true, page)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.List(w, items, httpx.NewMeta(page, total))
}

// DownloadItem redirects to, or streams, a catalogue download after checking
// that the client is entitled to it.
func (h *Handler) DownloadItem(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}

	location, filename, reader, err := h.svc.Support.OpenDownload(r.Context(), id, clientID)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if reader == nil {
		// An external link is handed back for the browser to follow.
		httpx.OK(w, map[string]string{"url": location})
		return
	}
	defer reader.Close()
	handlers.ServeAttachment(w, filename, "application/octet-stream", 0, reader, false)
}
