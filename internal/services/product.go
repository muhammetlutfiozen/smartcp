package services

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
)

// ProductService manages the catalogue and resolves the price of a purchase.
type ProductService struct{ c *Container }

// Get loads a product with its prices.
func (s *ProductService) Get(ctx context.Context, id uint) (*models.Product, error) {
	var p models.Product
	// Price rows are keyed by (rel_type, product_id): an addon can share the id,
	// so the preload must filter on the type or foreign prices leak in.
	err := s.c.DB.WithContext(ctx).Preload("Group").
		Preload("Prices", "rel_type = ?", "product").First(&p, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, httpx.NotFound("Ürün bulunamadı")
	}
	if err != nil {
		return nil, httpx.Internal(err)
	}
	return &p, nil
}

// List returns a filtered page of products.
func (s *ProductService) List(ctx context.Context, page httpx.Page) ([]models.Product, int64, error) {
	q := s.c.DB.WithContext(ctx).Model(&models.Product{})

	if page.Search != "" {
		term := httpx.LikeTerm(page.Search)
		q = q.Where("name LIKE ? OR description LIKE ?", term, term)
	}
	if g := page.Filter("group_id"); g != "" {
		q = q.Where("group_id = ?", g)
	}
	if t := page.Filter("type"); t != "" {
		q = q.Where("type = ?", t)
	}
	if page.Filter("hidden") == "" {
		// The catalogue defaults to showing retired products only on request.
		if page.Filter("include_retired") != "true" {
			q = q.Where("retired = ?", false)
		}
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, httpx.Internal(err)
	}

	var out []models.Product
	err := q.Preload("Group").Preload("Prices", "rel_type = ?", "product").
		Order(page.OrderBy("sort_order", "name", "id", "created_at")).
		Limit(page.Limit()).Offset(page.Offset()).Find(&out).Error
	if err != nil {
		return nil, 0, httpx.Internal(err)
	}
	return out, total, nil
}

// Catalogue returns the public order form catalogue for a currency.
type CatalogueGroup struct {
	Group    models.ProductGroup `json:"group"`
	Products []CatalogueProduct  `json:"products"`
}

// CatalogueProduct is one sellable product with resolved prices.
type CatalogueProduct struct {
	models.Product
	Pricing map[string]CyclePrice `json:"pricing"`
}

// CyclePrice is the resolved price of one billing cycle.
type CyclePrice struct {
	Cycle     models.BillingCycle `json:"cycle"`
	Label     string              `json:"label"`
	Recurring models.Money        `json:"recurring"`
	Setup     models.Money        `json:"setup"`
	Monthly   models.Money        `json:"monthly_equivalent"`
}

// Catalogue builds the public product listing.
func (s *ProductService) Catalogue(ctx context.Context, currencyCode string) ([]CatalogueGroup, error) {
	currency := s.c.Pricing.CurrencyOrDefault(ctx, currencyCode)

	var groups []models.ProductGroup
	if err := s.c.DB.WithContext(ctx).Where("hidden = ?", false).
		Order("sort_order asc, name asc").Find(&groups).Error; err != nil {
		return nil, httpx.Internal(err)
	}

	var products []models.Product
	if err := s.c.DB.WithContext(ctx).
		Where("hidden = ? AND retired = ?", false, false).
		Preload("Prices", "rel_type = ?", "product").
		Order("sort_order asc, name asc").Find(&products).Error; err != nil {
		return nil, httpx.Internal(err)
	}

	byGroup := map[uint][]CatalogueProduct{}
	for _, p := range products {
		byGroup[p.GroupID] = append(byGroup[p.GroupID], CatalogueProduct{
			Product: p,
			Pricing: s.pricingFor(p, currency),
		})
	}

	out := make([]CatalogueGroup, 0, len(groups))
	for _, g := range groups {
		items := byGroup[g.ID]
		if len(items) == 0 {
			continue
		}
		out = append(out, CatalogueGroup{Group: g, Products: items})
	}
	return out, nil
}

// pricingFor renders every offered cycle for a product in one currency.
func (s *ProductService) pricingFor(p models.Product, currency models.Currency) map[string]CyclePrice {
	out := map[string]CyclePrice{}
	row := findPrice(p.Prices, currency.ID)
	if row == nil {
		return out
	}
	for _, cycle := range models.AllBillingCycles() {
		recurring, setup, ok := row.For(cycle)
		if !ok {
			continue
		}
		price := CyclePrice{
			Cycle: cycle, Label: cycle.Label(),
			Recurring: recurring, Setup: setup, Monthly: recurring,
		}
		if months := cycle.Months(); months > 1 {
			price.Monthly = recurring.Div(decimal.NewFromInt(int64(months))).Round(2)
		}
		out[string(cycle)] = price
	}
	return out
}

func findPrice(prices []models.ProductPrice, currencyID uint) *models.ProductPrice {
	for i := range prices {
		if prices[i].CurrencyID == currencyID && prices[i].RelType == "product" {
			return &prices[i]
		}
	}
	// Fall back to any row so a mis-seeded currency still renders a price.
	for i := range prices {
		if prices[i].RelType == "product" {
			return &prices[i]
		}
	}
	return nil
}

// PriceQuote is the resolved cost of one configured purchase.
type PriceQuote struct {
	Recurring    models.Money `json:"recurring"`
	Setup        models.Money `json:"setup"`
	OptionsTotal models.Money `json:"options_total"`
	FirstPayment models.Money `json:"first_payment"`
	Currency     string       `json:"currency"`
	CurrencyID   uint         `json:"currency_id"`
	Breakdown    []QuoteLine  `json:"breakdown"`
}

// QuoteLine is one component of a price quote.
type QuoteLine struct {
	Label     string       `json:"label"`
	Recurring models.Money `json:"recurring"`
	Setup     models.Money `json:"setup"`
}

// Quote resolves the price of a product with its chosen configurable options.
// optionSelections maps a config option id to either a value id or a quantity.
func (s *ProductService) Quote(ctx context.Context, productID uint, cycle models.BillingCycle,
	currency models.Currency, optionSelections map[uint]string, quantity int) (*PriceQuote, error) {

	product, err := s.Get(ctx, productID)
	if err != nil {
		return nil, err
	}
	if product.Retired {
		return nil, httpx.BadRequest("Bu ürün artık satışta değil")
	}
	if quantity < 1 {
		quantity = 1
	}

	row := findPrice(product.Prices, currency.ID)
	if row == nil {
		return nil, httpx.BadRequest("Bu ürün için " + currency.Code + " fiyatı tanımlanmamış")
	}
	recurring, setup, ok := row.For(cycle)
	if !ok {
		return nil, httpx.BadRequest("Bu ürün " + cycle.Label() + " dönem için satılmıyor")
	}

	quote := &PriceQuote{
		Recurring:    recurring.Mul(decimal.NewFromInt(int64(quantity))),
		Setup:        setup.Mul(decimal.NewFromInt(int64(quantity))),
		OptionsTotal: decimal.Zero,
		Currency:     currency.Code,
		CurrencyID:   currency.ID,
		Breakdown: []QuoteLine{{
			Label: product.Name, Recurring: recurring, Setup: setup,
		}},
	}

	optionTotal, optionSetup, lines, err := s.priceOptions(ctx, cycle, currency, optionSelections)
	if err != nil {
		return nil, err
	}
	quote.OptionsTotal = optionTotal
	quote.Recurring = quote.Recurring.Add(optionTotal)
	quote.Setup = quote.Setup.Add(optionSetup)
	quote.Breakdown = append(quote.Breakdown, lines...)
	quote.FirstPayment = quote.Recurring.Add(quote.Setup)
	return quote, nil
}

// priceOptions resolves the recurring and setup cost of configurable options.
func (s *ProductService) priceOptions(ctx context.Context, cycle models.BillingCycle,
	currency models.Currency, selections map[uint]string) (models.Money, models.Money, []QuoteLine, error) {

	total, setupTotal := decimal.Zero, decimal.Zero
	var lines []QuoteLine
	if len(selections) == 0 {
		return total, setupTotal, lines, nil
	}

	ids := make([]uint, 0, len(selections))
	for id := range selections {
		ids = append(ids, id)
	}

	var options []models.ConfigOption
	if err := s.c.DB.WithContext(ctx).Preload("Values").Where("id IN ?", ids).
		Find(&options).Error; err != nil {
		return total, setupTotal, nil, httpx.Internal(err)
	}

	for _, opt := range options {
		selected := selections[opt.ID]
		switch opt.Type {
		case models.OptQuantity:
			qty, err := strconv.Atoi(strings.TrimSpace(selected))
			if err != nil || qty < 0 {
				return total, setupTotal, nil, httpx.Unprocessable("Geçersiz miktar",
					map[string]string{fmt.Sprintf("option_%d", opt.ID): "Sayısal bir değer girin"})
			}
			if opt.QtyMin > 0 && qty < opt.QtyMin {
				return total, setupTotal, nil, httpx.Unprocessable(opt.FriendlyName+" için en az "+strconv.Itoa(opt.QtyMin)+" seçilmelidir", nil)
			}
			if opt.QtyMax > 0 && qty > opt.QtyMax {
				return total, setupTotal, nil, httpx.Unprocessable(opt.FriendlyName+" için en fazla "+strconv.Itoa(opt.QtyMax)+" seçilebilir", nil)
			}
			if qty == 0 || len(opt.Values) == 0 {
				continue
			}
			// A quantity option carries its unit price on its single value row.
			unit, unitSetup := s.optionValuePrice(ctx, opt.Values[0].ID, cycle, currency)
			line := unit.Mul(decimal.NewFromInt(int64(qty)))
			total = total.Add(line)
			setupTotal = setupTotal.Add(unitSetup.Mul(decimal.NewFromInt(int64(qty))))
			lines = append(lines, QuoteLine{
				Label:     fmt.Sprintf("%s × %d", displayName(opt), qty),
				Recurring: line, Setup: unitSetup,
			})

		case models.OptText, models.OptTextarea:
			// Free-text options carry no price of their own.
			continue

		default:
			valueID, err := strconv.ParseUint(strings.TrimSpace(selected), 10, 64)
			if err != nil {
				if opt.Required {
					return total, setupTotal, nil, httpx.Unprocessable(displayName(opt)+" seçilmelidir", nil)
				}
				continue
			}
			var chosen *models.ConfigOptionValue
			for i := range opt.Values {
				if opt.Values[i].ID == uint(valueID) {
					chosen = &opt.Values[i]
					break
				}
			}
			if chosen == nil {
				return total, setupTotal, nil, httpx.BadRequest("Geçersiz seçenek değeri: " + displayName(opt))
			}
			price, setup := s.optionValuePrice(ctx, chosen.ID, cycle, currency)
			total = total.Add(price)
			setupTotal = setupTotal.Add(setup)
			if !price.IsZero() || !setup.IsZero() {
				lines = append(lines, QuoteLine{
					Label:     displayName(opt) + ": " + chosen.Name,
					Recurring: price, Setup: setup,
				})
			}
		}
	}
	return total, setupTotal, lines, nil
}

// optionValuePrice looks up the price row of a configurable option value.
func (s *ProductService) optionValuePrice(ctx context.Context, valueID uint,
	cycle models.BillingCycle, currency models.Currency) (models.Money, models.Money) {

	var row models.ProductPrice
	err := s.c.DB.WithContext(ctx).
		Where("rel_type = ? AND product_id = ? AND currency_id = ?", "configoption", valueID, currency.ID).
		First(&row).Error
	if err != nil {
		return decimal.Zero, decimal.Zero
	}
	recurring, setup, ok := row.For(cycle)
	if !ok {
		return decimal.Zero, decimal.Zero
	}
	return recurring, setup
}

func displayName(opt models.ConfigOption) string {
	if opt.FriendlyName != "" {
		return opt.FriendlyName
	}
	return opt.Name
}

// SavePrices replaces the price rows of a product for one currency.
func (s *ProductService) SavePrices(ctx context.Context, relType string, relID uint, prices []models.ProductPrice) error {
	return s.c.Tx(ctx, func(tx *gorm.DB) error {
		for i := range prices {
			prices[i].RelType = relType
			prices[i].ProductID = relID

			var existing models.ProductPrice
			err := tx.Where("rel_type = ? AND product_id = ? AND currency_id = ?",
				relType, relID, prices[i].CurrencyID).First(&existing).Error
			if err == nil {
				prices[i].ID = existing.ID
				if err := tx.Save(&prices[i]).Error; err != nil {
					return err
				}
				continue
			}
			if err := tx.Create(&prices[i]).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// ResolveConfigOptions loads the option groups attached to a product.
func (s *ProductService) ResolveConfigOptions(ctx context.Context, product *models.Product) ([]models.ConfigOptionGroup, error) {
	if len(product.ConfigOptionGroups) == 0 {
		return nil, nil
	}
	ids := make([]uint, 0, len(product.ConfigOptionGroups))
	for _, raw := range product.ConfigOptionGroups {
		if n, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 64); err == nil {
			ids = append(ids, uint(n))
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}

	var groups []models.ConfigOptionGroup
	err := s.c.DB.WithContext(ctx).
		Preload("Options", func(db *gorm.DB) *gorm.DB {
			return db.Where("hidden = ?", false).Order("sort_order asc")
		}).
		Preload("Options.Values", func(db *gorm.DB) *gorm.DB {
			return db.Where("hidden = ?", false).Order("sort_order asc")
		}).
		Where("id IN ?", ids).Find(&groups).Error
	if err != nil {
		return nil, httpx.Internal(err)
	}
	return groups, nil
}
