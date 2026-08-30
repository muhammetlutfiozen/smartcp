package public

import (
	"net/http"
	"strings"

	"github.com/smartcp/smartcp/internal/handlers"
	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/services"
)

// Catalogue returns the storefront product listing.
func (h *Handler) Catalogue(w http.ResponseWriter, r *http.Request) {
	groups, err := h.svc.Products.Catalogue(r.Context(), httpx.QueryStr(r, "currency"))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, groups)
}

// Product returns one product with its configurable options, so the order form
// can render the full configuration step.
func (h *Handler) Product(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	product, err := h.svc.Products.Get(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if product.Hidden || product.Retired {
		httpx.Error(w, r, httpx.NotFound("Ürün bulunamadı"))
		return
	}

	groups, err := h.svc.Products.ResolveConfigOptions(r.Context(), product)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	currency := h.svc.Pricing.CurrencyOrDefault(r.Context(), httpx.QueryStr(r, "currency"))

	var addons []models.Addon
	h.svc.DB.WithContext(r.Context()).
		Where("show_on_order = ? AND retired = ?", true, false).Find(&addons)
	eligible := addons[:0]
	for _, addon := range addons {
		if len(addon.ProductIDs) == 0 || addon.ProductIDs.Contains(uintString(product.ID)) {
			eligible = append(eligible, addon)
		}
	}

	httpx.OK(w, map[string]any{
		"product":              product,
		"config_option_groups": groups,
		"addons":               eligible,
		"currency":             currency,
	})
}

// DomainSearch checks availability across the configured extensions.
func (h *Handler) DomainSearch(w http.ResponseWriter, r *http.Request) {
	query := httpx.QueryStr(r, "q")
	if query == "" {
		httpx.Error(w, r, httpx.BadRequest("Aranacak alan adını girin"))
		return
	}
	var extensions []string
	if raw := httpx.QueryStr(r, "tlds"); raw != "" {
		extensions = strings.Split(raw, ",")
	}

	results, err := h.svc.Domains.Search(r.Context(), query, httpx.QueryStr(r, "currency"), extensions)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, results)
}

// TLDs lists the extensions offered with their prices.
func (h *Handler) TLDs(w http.ResponseWriter, r *http.Request) {
	currency := h.svc.Pricing.CurrencyOrDefault(r.Context(), httpx.QueryStr(r, "currency"))

	var tlds []models.TLD
	if err := h.svc.DB.WithContext(r.Context()).
		Preload("Prices", "currency_id = ? AND years = ?", currency.ID, 1).
		Where("allow_register = ?", true).
		Order("sort_order asc, extension asc").Find(&tlds).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.OK(w, map[string]any{"tlds": tlds, "currency": currency})
}

// CartPreview prices a basket without creating an order.
func (h *Handler) CartPreview(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Items     []services.CartItem `json:"items" validate:"required,min=1,dive"`
		PromoCode string              `json:"promo_code" validate:"max=64"`
		Currency  string              `json:"currency" validate:"max=3"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}

	clientID := uint(0)
	if actor := handlers.Actor(r); actor != nil {
		clientID = actor.ClientID
	}
	totals, err := h.svc.Orders.Preview(r.Context(), clientID, req.Items, req.PromoCode, req.Currency)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, totals)
}

// Landing returns the marketing page content: operator-edited copy, the cards
// they arranged and the live catalogue, in one request.
func (h *Handler) Landing(w http.ResponseWriter, r *http.Request) {
	page, err := h.svc.Landing.Page(r.Context(), httpx.QueryStr(r, "currency"))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, page)
}

// Knowledgebase returns published help articles.
func (h *Handler) Knowledgebase(w http.ResponseWriter, r *http.Request) {
	page := httpx.ParsePage(r)
	articles, total, err := h.svc.Support.KBSearch(r.Context(),
		page.Search, httpx.QueryUint(r, "category_id"), page)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.List(w, articles, httpx.NewMeta(page, total))
}

// KBCategories lists the knowledgebase categories.
func (h *Handler) KBCategories(w http.ResponseWriter, r *http.Request) {
	var categories []models.KBCategory
	if err := h.svc.DB.WithContext(r.Context()).
		Where("hidden = ?", false).Order("sort_order asc, name asc").
		Find(&categories).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.OK(w, categories)
}

// KBArticle returns a single article by slug.
func (h *Handler) KBArticle(w http.ResponseWriter, r *http.Request) {
	article, err := h.svc.Support.KBArticle(r.Context(), handlers.Param(r, "slug"))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, article)
}

// RateArticle records whether an article was helpful.
func (h *Handler) RateArticle(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		Useful bool `json:"useful"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.Support.RateArticle(r.Context(), id, req.Useful); err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.Message(w, "Geri bildiriminiz için teşekkürler")
}

// Announcements returns the published news items.
func (h *Handler) Announcements(w http.ResponseWriter, r *http.Request) {
	page := httpx.ParsePage(r)
	items, total, err := h.svc.Support.Announcements(r.Context(), page)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.List(w, items, httpx.NewMeta(page, total))
}

// NetworkStatus returns the public incident list.
func (h *Handler) NetworkStatus(w http.ResponseWriter, r *http.Request) {
	issues, err := h.svc.Support.NetworkStatus(r.Context())
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, issues)
}

// Downloads lists publicly available files.
func (h *Handler) Downloads(w http.ResponseWriter, r *http.Request) {
	page := httpx.ParsePage(r)
	isClient := false
	if actor := handlers.Actor(r); actor != nil && actor.IsClient() {
		isClient = true
	}
	items, total, err := h.svc.Support.Downloads(r.Context(),
		httpx.QueryUint(r, "category_id"), isClient, page)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.List(w, items, httpx.NewMeta(page, total))
}

// TicketDepartments lists the departments a visitor may write to.
func (h *Handler) TicketDepartments(w http.ResponseWriter, r *http.Request) {
	q := h.svc.DB.WithContext(r.Context()).Where("hidden = ?", false)
	if actor := handlers.Actor(r); actor == nil || !actor.IsClient() {
		q = q.Where("clients_only = ?", false)
	}
	var departments []models.TicketDepartment
	if err := q.Order("sort_order asc, name asc").Find(&departments).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.OK(w, departments)
}

// Gateways lists the payment methods available at checkout.
func (h *Handler) Gateways(w http.ResponseWriter, r *http.Request) {
	gateways, err := h.svc.Payments.Gateways(r.Context(), true)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	// The stored settings are never exposed to the browser.
	out := make([]map[string]any, 0, len(gateways))
	for _, g := range gateways {
		out = append(out, map[string]any{
			"module":       g.Module,
			"name":         g.Name,
			"display_name": g.DisplayName,
			"type":         g.Type,
			"instructions": g.Instructions,
			"fee_type":     g.FeeType,
			"fee_amount":   g.FeeAmount,
		})
	}
	httpx.OK(w, out)
}

// TrackReferral records an affiliate link click.
func (h *Handler) TrackReferral(w http.ResponseWriter, r *http.Request) {
	code := httpx.QueryStr(r, "ref")
	if code == "" {
		httpx.NoContent(w)
		return
	}
	h.svc.Affiliates.TrackClick(r.Context(), code,
		httpx.ClientIP(r, h.cfg.HTTP.TrustedProxies),
		r.Referer(), httpx.QueryStr(r, "page"))
	httpx.NoContent(w)
}

func uintString(v uint) string {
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
