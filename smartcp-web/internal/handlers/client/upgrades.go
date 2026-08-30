package client

import (
	"net/http"

	"github.com/smartcp/smartcp/internal/handlers"
	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/services"
)

// UpgradeOptions lists the products a service can move to, each priced with
// the pro-rata credit for the current term already applied.
func (h *Handler) UpgradeOptions(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if _, err := h.owns(r, "services", id); err != nil {
		httpx.Error(w, r, err)
		return
	}

	options, err := h.svc.Upgrades.AvailableUpgrades(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, options)
}

// QuoteUpgrade prices one specific change before the customer commits.
func (h *Handler) QuoteUpgrade(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if _, err := h.owns(r, "services", id); err != nil {
		httpx.Error(w, r, err)
		return
	}

	var req services.UpgradeInput
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	req.ServiceID = id

	quote, err := h.svc.Upgrades.Quote(r.Context(), req)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, quote)
}

// ApplyUpgrade raises the upgrade order and its invoice.
func (h *Handler) ApplyUpgrade(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if _, err := h.owns(r, "services", id); err != nil {
		httpx.Error(w, r, err)
		return
	}

	var req services.UpgradeInput
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	req.ServiceID = id

	order, invoice, err := h.svc.Upgrades.Apply(r.Context(), req)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Created(w, map[string]any{"order": order, "invoice": invoice})
}

// ServiceAddons lists the extras attached to a service plus what may be added.
func (h *Handler) ServiceAddons(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if _, err := h.owns(r, "services", id); err != nil {
		httpx.Error(w, r, err)
		return
	}

	owned, err := h.svc.Addons.ForService(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	available, err := h.svc.Addons.Available(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, map[string]any{"owned": owned, "available": available})
}

// PurchaseAddon orders an extra for a service.
func (h *Handler) PurchaseAddon(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if _, err := h.owns(r, "services", id); err != nil {
		httpx.Error(w, r, err)
		return
	}

	var req struct {
		AddonID       uint   `json:"addon_id" validate:"required"`
		PaymentMethod string `json:"payment_method" validate:"max=64"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}

	record, invoice, err := h.svc.Addons.Purchase(r.Context(), id, req.AddonID, req.PaymentMethod)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Created(w, map[string]any{"addon": record, "invoice": invoice})
}

// CancelAddon terminates one of the client's addons.
func (h *Handler) CancelAddon(w http.ResponseWriter, r *http.Request) {
	addonID, err := handlers.ParamUint(r, "addonID")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}

	// The addon must belong to the signed-in account.
	var count int64
	h.svc.DB.WithContext(r.Context()).Table("service_addons").
		Where("id = ? AND client_id = ?", addonID, clientID).Count(&count)
	if count == 0 {
		httpx.Error(w, r, httpx.NotFound("Ek hizmet bulunamadı"))
		return
	}

	if err := h.svc.Addons.Cancel(r.Context(), addonID); err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Message(w, "Ek hizmet iptal edildi")
}

// Bundles lists the discounted product packages on offer.
func (h *Handler) Bundles(w http.ResponseWriter, r *http.Request) {
	offers, err := h.svc.Bundles.List(r.Context(), httpx.QueryStr(r, "currency"), false)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, offers)
}

// OrderBundle places an order for every product in a bundle at once.
func (h *Handler) OrderBundle(w http.ResponseWriter, r *http.Request) {
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}

	var req struct {
		BundleID      uint   `json:"bundle_id" validate:"required"`
		Domain        string `json:"domain" validate:"max=255"`
		PaymentMethod string `json:"payment_method" validate:"required,max=64"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}

	items, err := h.svc.Bundles.CartItems(r.Context(), req.BundleID, req.Domain)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}

	result, err := h.svc.Orders.Place(r.Context(), services.PlaceInput{
		ClientID:      clientID,
		Items:         items,
		PaymentMethod: req.PaymentMethod,
		IPAddress:     httpx.ClientIP(r, h.cfg.HTTP.TrustedProxies),
	})
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	h.svc.Bundles.RecordUse(r.Context(), req.BundleID)
	httpx.Created(w, result)
}

// CustomFields returns the extra account fields the client may fill in.
func (h *Handler) CustomFields(w http.ResponseWriter, r *http.Request) {
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	fields, err := h.svc.CustomFields.ForRecord(r.Context(), "client", 0, clientID, false)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, fields)
}

// SaveCustomFields stores the client's own extra field values.
func (h *Handler) SaveCustomFields(w http.ResponseWriter, r *http.Request) {
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}

	var req map[string]string
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.CustomFields.Validate(r.Context(), "client", 0, req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.CustomFields.Save(r.Context(), clientID, req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Message(w, "Bilgileriniz kaydedildi")
}
