package public

import (
	"net/http"

	"github.com/smartcp/smartcp/internal/handlers"
	"github.com/smartcp/smartcp/internal/httpx"
)

// GatewayWebhook receives asynchronous payment notifications.
// The gateway module owns authenticity verification; this handler only routes
// the request and writes back the exact acknowledgement the gateway expects.
func (h *Handler) GatewayWebhook(w http.ResponseWriter, r *http.Request) {
	gateway := handlers.Param(r, "gateway")
	if gateway == "" {
		httpx.Error(w, r, httpx.BadRequest("Ödeme yöntemi belirtilmedi"))
		return
	}

	body, status, err := h.svc.Payments.HandleWebhook(r.Context(), gateway, r)
	if err != nil {
		// A failed verification is logged by the service; the gateway is told
		// plainly so it stops retrying a request it cannot sign correctly.
		h.svc.Log.Warn("gateway webhook reddedildi", "gateway", gateway, "error", err.Error())
		w.WriteHeader(status)
		_, _ = w.Write([]byte("REJECTED"))
		return
	}

	if status == 0 {
		status = http.StatusOK
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	if body != "" {
		_, _ = w.Write([]byte(body))
	}
}
