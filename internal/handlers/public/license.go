package public

import (
	"net/http"

	"github.com/smartcp/smartcp/internal/httpx"
)

// LicenseCheck is the endpoint licensed software calls to verify its key. It
// is public by design — the key is the credential — and answers with a plain
// valid/invalid verdict rather than an error, so a customer's installation can
// show its own message.
func (h *Handler) LicenseCheck(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Key    string `json:"key" validate:"required,max=190"`
		Domain string `json:"domain" validate:"max=253"`
		IP     string `json:"ip" validate:"max=45"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}

	// The caller may declare its own address, but the observed one wins: a
	// licence bound to an IP must not be unlockable by claiming another.
	ip := httpx.ClientIP(r, h.cfg.HTTP.TrustedProxies)
	if ip == "" {
		ip = req.IP
	}

	result, err := h.svc.AddonModules.Invoke(r.Context(), "license_manager", "validate",
		map[string]any{"key": req.Key, "domain": req.Domain, "ip": ip})
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, result)
}
