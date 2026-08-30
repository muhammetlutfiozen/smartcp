package admin

import (
	"net/http"

	"github.com/smartcp/smartcp/internal/handlers"
	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/modules"
)

// Products lists the catalogue.
func (h *Handler) Products(w http.ResponseWriter, r *http.Request) {
	page := httpx.ParsePage(r)
	products, total, err := h.svc.Products.List(r.Context(), page)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.List(w, products, httpx.NewMeta(page, total))
}

// Product returns one product with everything the editor needs.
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
	groups, _ := h.svc.Products.ResolveConfigOptions(r.Context(), product)

	// The module's field definitions drive the provisioning settings form.
	var moduleMeta *modules.Meta
	if product.ModuleName != "" {
		if mod, mErr := h.svc.Registry.Server(product.ModuleName); mErr == nil {
			meta := mod.Meta()
			moduleMeta = &meta
		}
	}
	var config map[string]any
	if product.ModuleConfig != nil {
		config = h.svc.Cipher.DecryptMap(product.ModuleConfig)
	}

	httpx.OK(w, map[string]any{
		"product":              product,
		"config_option_groups": groups,
		"module_meta":          moduleMeta,
		"module_config":        config,
	})
}

// SaveProduct creates or updates a product.
func (h *Handler) SaveProduct(w http.ResponseWriter, r *http.Request) {
	var product models.Product
	if err := httpx.Decode(r, &product); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if product.Name == "" {
		httpx.Error(w, r, httpx.BadRequest("Ürün adı zorunludur"))
		return
	}
	if product.Slug == "" {
		product.Slug = slugify(product.Name)
	}

	// Provisioning credentials inside the module config are encrypted at rest.
	if product.ModuleConfig != nil {
		encrypted, err := h.svc.Cipher.EncryptMap(product.ModuleConfig, sensitiveKey)
		if err != nil {
			httpx.Error(w, r, httpx.FromDB(err))
			return
		}
		product.ModuleConfig = models.JSONMap(encrypted)
	}

	if err := h.svc.DB.WithContext(r.Context()).Save(&product).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	h.svc.Activity.Recordf(r.Context(), "product.save", "product", product.ID,
		"Ürün kaydedildi: %s", product.Name)
	httpx.OK(w, product)
}

// DeleteProduct removes a product that has no services attached.
func (h *Handler) DeleteProduct(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var inUse int64
	h.svc.DB.WithContext(r.Context()).Model(&models.Service{}).
		Where("product_id = ?", id).Count(&inUse)
	if inUse > 0 {
		httpx.Error(w, r, httpx.Conflict(
			"Bu ürüne bağlı hizmetler var. Ürünü silmek yerine 'emekliye ayır' seçeneğini kullanın."))
		return
	}
	if err := h.svc.DB.WithContext(r.Context()).Delete(&models.Product{}, id).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.NoContent(w)
}

// SaveProductPrices writes the per-currency price rows of a product.
func (h *Handler) SaveProductPrices(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		RelType string                `json:"rel_type" validate:"omitempty,oneof=product addon configoption"`
		Prices  []models.ProductPrice `json:"prices" validate:"required,dive"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	relType := req.RelType
	if relType == "" {
		relType = "product"
	}
	if err := h.svc.Products.SavePrices(r.Context(), relType, id, req.Prices); err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.Message(w, "Fiyatlar kaydedildi")
}

// Prices returns the stored price rows for one catalogue record, so the price
// editor opens on the current figures rather than on defaults.
func (h *Handler) Prices(w http.ResponseWriter, r *http.Request) {
	relType := httpx.QueryStr(r, "rel_type")
	if relType == "" {
		relType = "product"
	}
	relID := httpx.QueryUint(r, "rel_id")
	if relID == 0 {
		httpx.Error(w, r, httpx.BadRequest("rel_id gerekli"))
		return
	}

	var prices []models.ProductPrice
	if err := h.svc.DB.WithContext(r.Context()).
		Where("rel_type = ? AND product_id = ?", relType, relID).
		Order("currency_id asc").Find(&prices).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.OK(w, prices)
}

// LandingBlocks lists every marketing card, including hidden ones so the
// operator can bring one back.
func (h *Handler) LandingBlocks(w http.ResponseWriter, r *http.Request) {
	var blocks []models.LandingBlock
	q := h.svc.DB.WithContext(r.Context())
	if kind := httpx.QueryStr(r, "kind"); kind != "" {
		q = q.Where("kind = ?", kind)
	}
	if err := q.Order("kind asc, sort_order asc, id asc").Find(&blocks).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.OK(w, blocks)
}

// SaveLandingBlock creates or updates a marketing card.
func (h *Handler) SaveLandingBlock(w http.ResponseWriter, r *http.Request) {
	saveRecord[models.LandingBlock](h, w, r, crudOptions{Entity: "landing_block"})
}

// DeleteLandingBlock removes a marketing card.
func (h *Handler) DeleteLandingBlock(w http.ResponseWriter, r *http.Request) {
	deleteRecord[models.LandingBlock](h, w, r, crudOptions{Entity: "landing_block"})
}

// ProductGroups lists the catalogue groups.
func (h *Handler) ProductGroups(w http.ResponseWriter, r *http.Request) {
	listRecords[models.ProductGroup](h, w, r, crudOptions{
		Entity: "product_group", Searchable: []string{"name"},
		Sortable: []string{"sort_order", "name", "id"},
	})
}

// SaveProductGroup creates or updates a catalogue group.
func (h *Handler) SaveProductGroup(w http.ResponseWriter, r *http.Request) {
	var group models.ProductGroup
	if err := httpx.Decode(r, &group); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if group.Slug == "" {
		group.Slug = slugify(group.Name)
	}
	if err := h.svc.DB.WithContext(r.Context()).Save(&group).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.OK(w, group)
}

// DeleteProductGroup removes a catalogue group.
func (h *Handler) DeleteProductGroup(w http.ResponseWriter, r *http.Request) {
	deleteRecord[models.ProductGroup](h, w, r, crudOptions{Entity: "product_group"})
}

// ConfigOptionGroups lists configurable option groups with their options.
func (h *Handler) ConfigOptionGroups(w http.ResponseWriter, r *http.Request) {
	var groups []models.ConfigOptionGroup
	if err := h.svc.DB.WithContext(r.Context()).
		Preload("Options", func(db *gormDB) *gormDB { return db.Order("sort_order asc") }).
		Preload("Options.Values", func(db *gormDB) *gormDB { return db.Order("sort_order asc") }).
		Order("name asc").Find(&groups).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.OK(w, groups)
}

// SaveConfigOptionGroup creates or updates an option group.
func (h *Handler) SaveConfigOptionGroup(w http.ResponseWriter, r *http.Request) {
	saveRecord[models.ConfigOptionGroup](h, w, r, crudOptions{Entity: "config_option_group"})
}

// DeleteConfigOptionGroup removes an option group.
func (h *Handler) DeleteConfigOptionGroup(w http.ResponseWriter, r *http.Request) {
	deleteRecord[models.ConfigOptionGroup](h, w, r, crudOptions{Entity: "config_option_group"})
}

// SaveConfigOption creates or updates a configurable option.
func (h *Handler) SaveConfigOption(w http.ResponseWriter, r *http.Request) {
	saveRecord[models.ConfigOption](h, w, r, crudOptions{Entity: "config_option"})
}

// DeleteConfigOption removes a configurable option.
func (h *Handler) DeleteConfigOption(w http.ResponseWriter, r *http.Request) {
	deleteRecord[models.ConfigOption](h, w, r, crudOptions{Entity: "config_option"})
}

// SaveConfigOptionValue creates or updates a selectable option value.
func (h *Handler) SaveConfigOptionValue(w http.ResponseWriter, r *http.Request) {
	saveRecord[models.ConfigOptionValue](h, w, r, crudOptions{Entity: "config_option_value"})
}

// DeleteConfigOptionValue removes a selectable option value.
func (h *Handler) DeleteConfigOptionValue(w http.ResponseWriter, r *http.Request) {
	deleteRecord[models.ConfigOptionValue](h, w, r, crudOptions{Entity: "config_option_value"})
}

// Addons lists the optional extras.
func (h *Handler) Addons(w http.ResponseWriter, r *http.Request) {
	listRecords[models.Addon](h, w, r, crudOptions{
		Entity: "addon", Searchable: []string{"name"}, Sortable: []string{"name", "id"},
	})
}

// SaveAddon creates or updates an addon.
func (h *Handler) SaveAddon(w http.ResponseWriter, r *http.Request) {
	saveRecord[models.Addon](h, w, r, crudOptions{Entity: "addon"})
}

// DeleteAddon removes an addon.
func (h *Handler) DeleteAddon(w http.ResponseWriter, r *http.Request) {
	deleteRecord[models.Addon](h, w, r, crudOptions{Entity: "addon"})
}

// Promotions lists the discount codes.
func (h *Handler) Promotions(w http.ResponseWriter, r *http.Request) {
	listRecords[models.Promotion](h, w, r, crudOptions{
		Entity: "promotion", Searchable: []string{"code"}, Sortable: []string{"id", "code", "uses"},
	})
}

// SavePromotion creates or updates a discount code.
func (h *Handler) SavePromotion(w http.ResponseWriter, r *http.Request) {
	saveRecord[models.Promotion](h, w, r, crudOptions{Entity: "promotion"})
}

// DeletePromotion removes a discount code.
func (h *Handler) DeletePromotion(w http.ResponseWriter, r *http.Request) {
	deleteRecord[models.Promotion](h, w, r, crudOptions{Entity: "promotion"})
}

// TLDs lists the domain extensions with their prices.
func (h *Handler) TLDs(w http.ResponseWriter, r *http.Request) {
	listRecords[models.TLD](h, w, r, crudOptions{
		Entity: "tld", Searchable: []string{"extension"},
		Sortable: []string{"sort_order", "extension", "id"}, Preload: []string{"Prices"},
	})
}

// SaveTLD creates or updates a domain extension.
func (h *Handler) SaveTLD(w http.ResponseWriter, r *http.Request) {
	saveRecord[models.TLD](h, w, r, crudOptions{Entity: "tld"})
}

// DeleteTLD removes a domain extension.
func (h *Handler) DeleteTLD(w http.ResponseWriter, r *http.Request) {
	deleteRecord[models.TLD](h, w, r, crudOptions{Entity: "tld"})
}

// SaveTLDPrices writes the price rows of a domain extension.
func (h *Handler) SaveTLDPrices(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		Prices []models.TLDPrice `json:"prices" validate:"required,dive"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}

	for i := range req.Prices {
		req.Prices[i].TLDID = id
		var existing models.TLDPrice
		err := h.svc.DB.WithContext(r.Context()).
			Where("tld_id = ? AND currency_id = ? AND years = ?",
				id, req.Prices[i].CurrencyID, req.Prices[i].Years).
			First(&existing).Error
		if err == nil {
			req.Prices[i].ID = existing.ID
		}
		if err := h.svc.DB.WithContext(r.Context()).Save(&req.Prices[i]).Error; err != nil {
			httpx.Error(w, r, httpx.FromDB(err))
			return
		}
	}
	httpx.Message(w, "Alan adı fiyatları kaydedildi")
}

// ImportTLDPricing pulls a registrar's price list into the price book.
func (h *Handler) ImportTLDPricing(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Registrar string       `json:"registrar" validate:"required,max=64"`
		Markup    models.Money `json:"markup_percent"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	imported, err := h.svc.Domains.ImportPricing(r.Context(), req.Registrar, req.Markup)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, map[string]any{
		"imported": imported,
		"message":  "Fiyat listesi aktarıldı",
	})
}

// sensitiveKey reports whether a module setting must be stored encrypted.
func sensitiveKey(key string) bool {
	for _, needle := range []string{"pass", "secret", "token", "key", "hash"} {
		if containsFold(key, needle) {
			return true
		}
	}
	return false
}
