package services

import (
	"context"
	"strconv"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
)

// BundleService prices and validates product bundles — a fixed set of items
// sold together at a discount, the counterpart of WHMCS bundles.
type BundleService struct{ c *Container }

// BundleOffer is a bundle prepared for the storefront.
type BundleOffer struct {
	Bundle    models.Bundle     `json:"bundle"`
	Items     []BundleOfferItem `json:"items"`
	Total     models.Money      `json:"total"`
	Saving    models.Money      `json:"saving"`
	Currency  string            `json:"currency"`
	Available bool              `json:"available"`
	Reason    string            `json:"reason,omitempty"`
}

// BundleOfferItem is one priced product inside a bundle.
type BundleOfferItem struct {
	Item        models.BundleItem   `json:"item"`
	ProductName string              `json:"product_name"`
	Cycle       models.BillingCycle `json:"cycle"`
	ListPrice   models.Money        `json:"list_price"`
	BundlePrice models.Money        `json:"bundle_price"`
}

// List returns the bundles on offer, priced in one currency.
func (s *BundleService) List(ctx context.Context, currencyCode string, includeHidden bool) ([]BundleOffer, error) {
	currency := s.c.Pricing.CurrencyOrDefault(ctx, currencyCode)

	query := s.c.DB.WithContext(ctx).Preload("Items")
	if !includeHidden {
		query = query.Where("hidden = ?", false)
	}

	var bundles []models.Bundle
	if err := query.Order("id asc").Find(&bundles).Error; err != nil {
		return nil, httpx.Internal(err)
	}

	out := make([]BundleOffer, 0, len(bundles))
	for _, bundle := range bundles {
		offer, err := s.price(ctx, bundle, currency)
		if err != nil {
			continue
		}
		out = append(out, *offer)
	}
	return out, nil
}

// Get prices one bundle.
func (s *BundleService) Get(ctx context.Context, id uint, currencyCode string) (*BundleOffer, error) {
	var bundle models.Bundle
	if err := s.c.DB.WithContext(ctx).Preload("Items").First(&bundle, id).Error; err != nil {
		return nil, httpx.NotFound("Paket bulunamadı")
	}
	return s.price(ctx, bundle, s.c.Pricing.CurrencyOrDefault(ctx, currencyCode))
}

// price resolves every item's list and discounted price.
func (s *BundleService) price(ctx context.Context, bundle models.Bundle, currency models.Currency) (*BundleOffer, error) {
	offer := &BundleOffer{
		Bundle: bundle, Currency: currency.Code,
		Total: decimal.Zero, Saving: decimal.Zero, Available: true,
	}

	// Usage and expiry gates decide whether the bundle can still be bought.
	if bundle.LimitedUses > 0 && bundle.Uses >= bundle.LimitedUses {
		offer.Available, offer.Reason = false, "Kullanım limiti doldu"
	}
	if bundle.ExpiryDate != nil {
		if expiry, err := time.Parse("2006-01-02", *bundle.ExpiryDate); err == nil && expiry.Before(time.Now()) {
			offer.Available, offer.Reason = false, "Kampanya süresi doldu"
		}
	}

	for _, item := range bundle.Items {
		if item.ItemType != "product" {
			continue
		}
		product, err := s.c.Products.Get(ctx, item.ProductID)
		if err != nil {
			continue
		}

		cycle := item.BillingCycle
		if cycle == "" {
			cycle = models.CycleMonthly
		}
		quote, err := s.c.Products.Quote(ctx, product.ID, cycle, currency, nil, maxQty(item.Quantity))
		if err != nil {
			continue
		}

		list := quote.Recurring
		discounted := applyDiscount(list, item.DiscountType, item.Discount)

		offer.Items = append(offer.Items, BundleOfferItem{
			Item: item, ProductName: product.Name, Cycle: cycle,
			ListPrice: list, BundlePrice: discounted,
		})
		offer.Total = offer.Total.Add(discounted)
		offer.Saving = offer.Saving.Add(list.Sub(discounted))
	}

	offer.Total = offer.Total.Round(2)
	offer.Saving = offer.Saving.Round(2)
	return offer, nil
}

// applyDiscount reduces a price by a percentage or a fixed amount.
func applyDiscount(price models.Money, discountType string, value models.Money) models.Money {
	if !value.IsPositive() {
		return price
	}
	if discountType == "fixed" {
		result := price.Sub(value)
		if result.IsNegative() {
			return decimal.Zero
		}
		return result.Round(2)
	}
	return price.Sub(price.Mul(value).Div(decimal.NewFromInt(100))).Round(2)
}

// CartItems expands a bundle into the basket lines a checkout expects.
func (s *BundleService) CartItems(ctx context.Context, bundleID uint, domain string) ([]CartItem, error) {
	offer, err := s.Get(ctx, bundleID, "")
	if err != nil {
		return nil, err
	}
	if !offer.Available {
		return nil, httpx.BadRequest("Bu paket şu anda satın alınamaz: " + offer.Reason)
	}

	items := make([]CartItem, 0, len(offer.Items))
	for _, line := range offer.Items {
		items = append(items, CartItem{
			Type:         models.ItemProduct,
			ProductID:    line.Item.ProductID,
			BillingCycle: line.Cycle,
			Quantity:     maxQty(line.Item.Quantity),
			Domain:       domain,
		})
	}
	return items, nil
}

// RecordUse increments a bundle's usage counter after a successful purchase.
func (s *BundleService) RecordUse(ctx context.Context, bundleID uint) {
	s.c.DB.WithContext(ctx).Model(&models.Bundle{}).
		Where("id = ?", bundleID).Update("uses", gorm.Expr("uses + 1"))
}

// SaveItems replaces a bundle's item list.
func (s *BundleService) SaveItems(ctx context.Context, bundleID uint, items []models.BundleItem) error {
	return s.c.Tx(ctx, func(tx *gorm.DB) error {
		if err := tx.Where("bundle_id = ?", bundleID).Delete(&models.BundleItem{}).Error; err != nil {
			return err
		}
		for i := range items {
			items[i].ID = 0
			items[i].BundleID = bundleID
			if err := tx.Create(&items[i]).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// groupDiscount returns the percentage discount a client's group grants.
func (s *PricingService) groupDiscount(ctx context.Context, client *models.Client) models.Money {
	if client == nil || client.GroupID == nil || *client.GroupID == 0 {
		return decimal.Zero
	}
	var group models.ClientGroup
	if err := s.c.DB.WithContext(ctx).First(&group, *client.GroupID).Error; err != nil {
		return decimal.Zero
	}
	return group.DiscountPercent
}

// GroupDiscount exposes the client group discount to the order pipeline.
func (s *PricingService) GroupDiscount(ctx context.Context, client *models.Client) models.Money {
	return s.groupDiscount(ctx, client)
}

// bundleIDString renders a bundle id for a cart payload.
func bundleIDString(id uint) string { return strconv.FormatUint(uint64(id), 10) }
