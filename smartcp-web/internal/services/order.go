package services

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"github.com/smartcp/smartcp/internal/auth"
	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/modules"
)

// OrderService turns a basket into an order, an invoice and provisioned
// services. It is the heart of the purchase flow.
type OrderService struct{ c *Container }

// CartItem is one line a customer put in the basket.
type CartItem struct {
	Type            models.OrderItemType `json:"type" validate:"required,oneof=product addon domain_register domain_transfer domain_renew"`
	ProductID       uint                 `json:"product_id"`
	AddonID         uint                 `json:"addon_id"`
	ServiceID       uint                 `json:"service_id"`
	DomainID        uint                 `json:"domain_id"`
	Domain          string               `json:"domain" validate:"max=255"`
	BillingCycle    models.BillingCycle  `json:"billing_cycle"`
	Quantity        int                  `json:"quantity"`
	Years           int                  `json:"years"`
	ConfigOptions   map[uint]string      `json:"config_options"`
	CustomFields    map[string]string    `json:"custom_fields"`
	Nameservers     []string             `json:"nameservers"`
	EPPCode         string               `json:"epp_code"`
	IDProtection    bool                 `json:"id_protection"`
	DNSManagement   bool                 `json:"dns_management"`
	EmailForwarding bool                 `json:"email_forwarding"`
	Addons          []uint               `json:"addons"`
}

// PlaceInput is a checkout submission.
type PlaceInput struct {
	ClientID      uint       `json:"-"`
	Items         []CartItem `json:"items" validate:"required,min=1,dive"`
	PromoCode     string     `json:"promo_code" validate:"max=64"`
	PaymentMethod string     `json:"payment_method" validate:"required,max=64"`
	Notes         string     `json:"notes" validate:"max=2000"`
	AffiliateCode string     `json:"affiliate_code" validate:"max=32"`
	IPAddress     string     `json:"-"`
	CardLast4     string     `json:"-"`
}

// PlaceResult is what checkout returns.
type PlaceResult struct {
	Order   *models.Order        `json:"order"`
	Invoice *models.Invoice      `json:"invoice"`
	Fraud   *modules.FraudResult `json:"fraud,omitempty"`
}

// Preview prices a basket without creating anything, for the cart screen.
func (s *OrderService) Preview(ctx context.Context, clientID uint, items []CartItem, promoCode, currencyCode string) (*CartTotals, error) {
	var client *models.Client
	if clientID > 0 {
		c, err := s.c.Clients.Get(ctx, clientID)
		if err != nil {
			return nil, err
		}
		client = c
	}
	currency := s.c.Pricing.CurrencyOrDefault(ctx, currencyCode)
	if client != nil {
		currency = s.c.Pricing.ClientCurrency(ctx, client)
	}

	lines, err := s.priceItems(ctx, items, currency)
	if err != nil {
		return nil, err
	}
	return s.total(ctx, client, lines, promoCode, currency)
}

// CartLine is one priced basket line.
type CartLine struct {
	Item        CartItem            `json:"item"`
	Description string              `json:"description"`
	Setup       models.Money        `json:"setup"`
	Recurring   models.Money        `json:"recurring"`
	Amount      models.Money        `json:"amount"`
	Taxed       bool                `json:"taxed"`
	Cycle       models.BillingCycle `json:"cycle"`
}

// CartTotals is the priced basket returned to the checkout screen.
type CartTotals struct {
	Lines        []CartLine   `json:"lines"`
	Subtotal     models.Money `json:"subtotal"`
	Discount     models.Money `json:"discount"`
	Tax          models.Money `json:"tax"`
	Tax2         models.Money `json:"tax2"`
	TaxRate      models.Money `json:"tax_rate"`
	Total        models.Money `json:"total"`
	Currency     string       `json:"currency"`
	PromoCode    string       `json:"promo_code,omitempty"`
	PromoValid   bool         `json:"promo_valid"`
	PromoMessage string       `json:"promo_message,omitempty"`
	// GroupDiscount is the part of Discount that came from the client's group.
	GroupDiscount     models.Money `json:"group_discount"`
	GroupDiscountRate models.Money `json:"group_discount_rate"`
}

// priceItems resolves the cost of every basket line.
func (s *OrderService) priceItems(ctx context.Context, items []CartItem, currency models.Currency) ([]CartLine, error) {
	lines := make([]CartLine, 0, len(items))

	for _, item := range items {
		switch item.Type {
		case models.ItemProduct:
			cycle := item.BillingCycle
			if cycle == "" {
				cycle = models.CycleMonthly
			}
			quote, err := s.c.Products.Quote(ctx, item.ProductID, cycle, currency, item.ConfigOptions, item.Quantity)
			if err != nil {
				return nil, err
			}
			product, err := s.c.Products.Get(ctx, item.ProductID)
			if err != nil {
				return nil, err
			}
			desc := product.Name
			if item.Domain != "" {
				desc += " — " + item.Domain
			}
			desc += " (" + cycle.Label() + ")"
			lines = append(lines, CartLine{
				Item: item, Description: desc, Cycle: cycle,
				Setup: quote.Setup, Recurring: quote.Recurring,
				Amount: quote.FirstPayment, Taxed: product.TaxProduct,
			})

			// Extras ticked on the order form are billed as their own lines so
			// each one carries its own cycle, tax flag and renewal date.
			for _, addonID := range item.Addons {
				addon, price, err := s.addonPrice(ctx, addonID, "", currency)
				if err != nil {
					return nil, err
				}
				lines = append(lines, CartLine{
					Item: CartItem{
						Type: models.ItemAddon, AddonID: addonID,
						Domain: item.Domain, BillingCycle: addon.BillingCycle,
					},
					Description: addon.Name + " (" + addon.BillingCycle.Label() + ")",
					Cycle:       addon.BillingCycle,
					Setup:       price.setup, Recurring: price.recurring,
					Amount: price.setup.Add(price.recurring), Taxed: addon.Taxed,
				})
			}

		case models.ItemAddon:
			addon, price, err := s.addonPrice(ctx, item.AddonID, item.BillingCycle, currency)
			if err != nil {
				return nil, err
			}
			lines = append(lines, CartLine{
				Item: item, Description: addon.Name + " (" + addon.BillingCycle.Label() + ")",
				Cycle: addon.BillingCycle, Setup: price.setup, Recurring: price.recurring,
				Amount: price.setup.Add(price.recurring), Taxed: addon.Taxed,
			})

		case models.ItemDomainReg, models.ItemDomainXfer, models.ItemDomainRenew:
			line, err := s.domainLine(ctx, item, currency)
			if err != nil {
				return nil, err
			}
			lines = append(lines, *line)

		default:
			return nil, httpx.BadRequest("Desteklenmeyen sepet kalemi: " + string(item.Type))
		}
	}
	return lines, nil
}

type addonPricing struct{ setup, recurring models.Money }

func (s *OrderService) addonPrice(ctx context.Context, addonID uint, cycle models.BillingCycle, currency models.Currency) (*models.Addon, addonPricing, error) {
	var addon models.Addon
	if err := s.c.DB.WithContext(ctx).First(&addon, addonID).Error; err != nil {
		return nil, addonPricing{}, httpx.NotFound("Ek hizmet bulunamadı")
	}
	if cycle == "" {
		cycle = addon.BillingCycle
	}

	var row models.ProductPrice
	err := s.c.DB.WithContext(ctx).
		Where("rel_type = ? AND product_id = ? AND currency_id = ?", "addon", addonID, currency.ID).
		First(&row).Error
	if err != nil {
		return &addon, addonPricing{setup: decimal.Zero, recurring: decimal.Zero}, nil
	}
	recurring, setup, ok := row.For(cycle)
	if !ok {
		return nil, addonPricing{}, httpx.BadRequest("Ek hizmet bu dönem için satılmıyor")
	}
	return &addon, addonPricing{setup: setup, recurring: recurring}, nil
}

// domainLine prices a domain registration, transfer or renewal.
func (s *OrderService) domainLine(ctx context.Context, item CartItem, currency models.Currency) (*CartLine, error) {
	name := strings.ToLower(strings.TrimSpace(item.Domain))
	if name == "" {
		return nil, httpx.BadRequest("Alan adı belirtilmedi")
	}
	dot := strings.Index(name, ".")
	if dot <= 0 {
		return nil, httpx.BadRequest("Geçersiz alan adı: " + name)
	}
	extension := name[dot:]

	years := item.Years
	if years < 1 {
		years = 1
	}
	price, tld, err := s.c.Domains.Price(ctx, extension, years, currency)
	if err != nil {
		return nil, err
	}

	var amount models.Money
	var label string
	switch item.Type {
	case models.ItemDomainReg:
		if !tld.AllowRegister {
			return nil, httpx.BadRequest("Bu uzantı için kayıt kapalı: " + extension)
		}
		amount, label = price.Register, "Alan adı kaydı"
	case models.ItemDomainXfer:
		if !tld.AllowTransfer {
			return nil, httpx.BadRequest("Bu uzantı için transfer kapalı: " + extension)
		}
		amount, label = price.Transfer, "Alan adı transferi"
	default:
		if !tld.AllowRenew {
			return nil, httpx.BadRequest("Bu uzantı için yenileme kapalı: " + extension)
		}
		amount, label = price.Renew, "Alan adı yenileme"
	}
	if amount.IsNegative() {
		return nil, httpx.BadRequest("Bu işlem için fiyat tanımlanmamış: " + extension)
	}
	amount = amount.Mul(decimal.NewFromInt(int64(years)))

	// Optional registrar extras are billed as part of the same line.
	if item.IDProtection && tld.IDProtection {
		if extra := s.c.Settings.Get(ctx, "domains.idprotect_price"); extra != "" {
			if v, convErr := decimal.NewFromString(extra); convErr == nil {
				amount = amount.Add(v.Mul(decimal.NewFromInt(int64(years))))
				label += " + gizlilik koruması"
			}
		}
	}

	return &CartLine{
		Item:        item,
		Description: fmt.Sprintf("%s: %s (%d yıl)", label, name, years),
		Cycle:       models.CycleAnnually,
		Setup:       decimal.Zero,
		Recurring:   amount,
		Amount:      amount,
		Taxed:       true,
	}, nil
}

// total applies promotions and tax to the priced lines.
func (s *OrderService) total(ctx context.Context, client *models.Client, lines []CartLine, promoCode string, currency models.Currency) (*CartTotals, error) {
	out := &CartTotals{
		Lines: lines, Currency: currency.Code, PromoCode: promoCode,
		Subtotal: decimal.Zero, Discount: decimal.Zero,
		Tax: decimal.Zero, Tax2: decimal.Zero, Total: decimal.Zero, TaxRate: decimal.Zero,
		GroupDiscount: decimal.Zero, GroupDiscountRate: decimal.Zero,
	}
	for _, line := range lines {
		out.Subtotal = out.Subtotal.Add(line.Amount)
	}

	// A client group discount applies to every order the group's members place,
	// before any promotion code is considered.
	if rate := s.c.Pricing.GroupDiscount(ctx, client); rate.IsPositive() {
		groupDiscount := out.Subtotal.Mul(rate).Div(decimal.NewFromInt(100)).Round(2)
		out.Discount = out.Discount.Add(groupDiscount)
		out.GroupDiscount = groupDiscount
		out.GroupDiscountRate = rate
	}

	if promoCode != "" {
		discount, promo, err := s.applyPromotion(ctx, client, lines, promoCode, currency)
		if err != nil {
			out.PromoMessage = err.Error()
		} else {
			out.Discount = out.Discount.Add(discount)
			out.PromoValid = true
			out.PromoMessage = "Promosyon uygulandı: " + promo.Code
		}
	}

	taxable := decimal.Zero
	for _, line := range lines {
		if line.Taxed {
			taxable = taxable.Add(line.Amount)
		}
	}
	// The discount reduces the taxable base proportionally.
	if out.Discount.IsPositive() && out.Subtotal.IsPositive() {
		ratio := taxable.Div(out.Subtotal)
		taxable = taxable.Sub(out.Discount.Mul(ratio)).Round(2)
	}

	tax, err := s.c.Pricing.CalculateTax(ctx, client, taxable)
	if err != nil {
		return nil, err
	}
	out.Tax, out.Tax2, out.TaxRate = tax.Tax1, tax.Tax2, tax.Rate1

	net := out.Subtotal.Sub(out.Discount)
	if tax.Inclusive {
		out.Total = net
	} else {
		out.Total = net.Add(tax.Total)
	}
	if out.Total.IsNegative() {
		out.Total = decimal.Zero
	}
	return out, nil
}

// applyPromotion validates a promo code and computes its discount.
func (s *OrderService) applyPromotion(ctx context.Context, client *models.Client, lines []CartLine, code string, currency models.Currency) (models.Money, *models.Promotion, error) {
	var promo models.Promotion
	if err := s.c.DB.WithContext(ctx).
		Where("code = ?", strings.ToUpper(strings.TrimSpace(code))).First(&promo).Error; err != nil {
		return decimal.Zero, nil, errors.New("Promosyon kodu geçersiz")
	}
	if !promo.Valid(time.Now()) {
		return decimal.Zero, nil, errors.New("Promosyon kodunun süresi dolmuş veya kullanım limiti aşılmış")
	}
	if client == nil && !promo.NewSignups {
		return decimal.Zero, nil, errors.New("Bu promosyon sadece mevcut müşteriler içindir")
	}
	if client != nil && promo.OncePerClient {
		var used int64
		s.c.DB.WithContext(ctx).Model(&models.Order{}).
			Where("client_id = ? AND promo_id = ?", client.ID, promo.ID).Count(&used)
		if used > 0 {
			return decimal.Zero, nil, errors.New("Bu promosyonu daha önce kullandınız")
		}
	}

	eligible := decimal.Zero
	for _, line := range lines {
		if len(promo.AppliesTo) > 0 {
			if line.Item.Type != models.ItemProduct ||
				!promo.AppliesTo.Contains(strconv.FormatUint(uint64(line.Item.ProductID), 10)) {
				continue
			}
		}
		if len(promo.Cycles) > 0 && !promo.Cycles.Contains(string(line.Cycle)) {
			continue
		}
		eligible = eligible.Add(line.Amount)
	}
	if !eligible.IsPositive() {
		return decimal.Zero, nil, errors.New("Sepetinizde bu promosyona uygun ürün yok")
	}

	var discount models.Money
	switch promo.Type {
	case "percentage":
		discount = eligible.Mul(promo.Value).Div(decimal.NewFromInt(100)).Round(2)
	case "fixed":
		discount = decimal.Min(promo.Value, eligible)
	case "free_setup":
		for _, line := range lines {
			discount = discount.Add(line.Setup)
		}
	case "price_override":
		discount = eligible.Sub(promo.Value)
		if discount.IsNegative() {
			discount = decimal.Zero
		}
	default:
		discount = decimal.Zero
	}
	return discount, &promo, nil
}

// Place creates the order, its invoice and the pending service rows.
func (s *OrderService) Place(ctx context.Context, in PlaceInput) (*PlaceResult, error) {
	client, err := s.c.Clients.Get(ctx, in.ClientID)
	if err != nil {
		return nil, err
	}
	if client.Status != models.ClientActive {
		return nil, httpx.Forbidden("Hesabınız sipariş vermek için aktif değil")
	}

	currency := s.c.Pricing.ClientCurrency(ctx, client)
	lines, err := s.priceItems(ctx, in.Items, currency)
	if err != nil {
		return nil, err
	}
	totals, err := s.total(ctx, client, lines, in.PromoCode, currency)
	if err != nil {
		return nil, err
	}

	order := models.Order{
		ClientID:      client.ID,
		Status:        models.OrderPending,
		Date:          time.Now(),
		PaymentMethod: in.PaymentMethod,
		Amount:        totals.Total,
		Currency:      currency.Code,
		CurrencyID:    currency.ID,
		Discount:      totals.Discount,
		PromoCode:     in.PromoCode,
		IPAddress:     in.IPAddress,
		Notes:         in.Notes,
		AffiliateID:   client.AffiliateID,
	}

	var invoice *models.Invoice
	err = s.c.Tx(ctx, func(tx *gorm.DB) error {
		number, err := NextSequence[models.Order](tx, "number", "SIP-", 1)
		if err != nil {
			return err
		}
		order.Number = number
		if err := tx.Create(&order).Error; err != nil {
			return err
		}

		for _, line := range lines {
			item := models.OrderItem{
				OrderID:      order.ID,
				ClientID:     client.ID,
				Type:         line.Item.Type,
				ProductID:    line.Item.ProductID,
				AddonID:      line.Item.AddonID,
				Domain:       line.Item.Domain,
				Description:  line.Description,
				BillingCycle: line.Cycle,
				Quantity:     maxQty(line.Item.Quantity),
				Years:        maxYears(line.Item.Years),
				Setup:        line.Setup,
				Recurring:    line.Recurring,
				Amount:       line.Amount,
				Status:       "pending",
				Nameservers:  models.StringList(line.Item.Nameservers),
				EPPCode:      line.Item.EPPCode,
			}
			if line.Item.ConfigOptions != nil {
				opts := models.JSONMap{}
				for id, value := range line.Item.ConfigOptions {
					opts[strconv.FormatUint(uint64(id), 10)] = value
				}
				item.ConfigOptions = opts
			}
			if line.Item.CustomFields != nil {
				fields := models.JSONMap{}
				for k, v := range line.Item.CustomFields {
					fields[k] = v
				}
				item.CustomFields = fields
			}
			item.DomainOptions = models.JSONMap{
				"id_protection":    line.Item.IDProtection,
				"dns_management":   line.Item.DNSManagement,
				"email_forwarding": line.Item.EmailForwarding,
			}
			if err := tx.Create(&item).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, httpx.FromDB(err)
	}

	// Screen for fraud before anything is provisioned.
	fraudResult := s.screen(ctx, &order, client, in)
	if fraudResult != nil && fraudResult.Decision == modules.FraudReject {
		s.c.DB.WithContext(ctx).Model(&order).Updates(map[string]any{
			"status": models.OrderFraud, "fraud_score": fraudResult.Score,
			"admin_notes": fraudResult.Reason,
		})
		s.c.Notify.Dispatch(ctx, EventOrderFraud, modules.Notification{
			Title:   "Dolandırıcılık şüpheli sipariş: " + order.Number,
			Message: fraudResult.Reason, Level: modules.LevelError,
		})
		return nil, httpx.Forbidden("Siparişiniz güvenlik kontrolünden geçemedi. Lütfen destek ekibimizle iletişime geçin.")
	}

	// The service and domain rows are created first so the invoice lines can
	// reference them; the paid-invoice hooks resolve renewals through that link.
	if err := s.createPendingRecords(ctx, &order); err != nil {
		return nil, err
	}

	invoice, err = s.buildInvoice(ctx, &order, totals)
	if err != nil {
		return nil, err
	}
	if err := s.c.DB.WithContext(ctx).Model(&order).Update("invoice_id", invoice.ID).Error; err != nil {
		return nil, httpx.FromDB(err)
	}
	order.InvoiceID = invoice.ID

	s.c.Activity.Recordf(ctx, "order.place", "order", order.ID,
		"Sipariş oluşturuldu: %s (%s %s)", order.Number, totals.Total.StringFixed(2), currency.Code)

	go s.c.Mail.SendTemplate(context.WithoutCancel(ctx), "order_confirmation", client.ID, map[string]any{
		"order_number": order.Number,
		"order_total":  s.c.Pricing.Format(totals.Total, currency),
		"invoice_link": s.c.Cfg.App.ClientURL + "/faturalar/" + strconv.FormatUint(uint64(invoice.ID), 10),
	})
	s.c.Notify.Dispatch(ctx, EventOrderPlaced, modules.Notification{
		Title:   "Yeni sipariş: " + order.Number,
		Message: fmt.Sprintf("%s — %s %s", client.DisplayName(), totals.Total.StringFixed(2), currency.Code),
		Level:   modules.LevelSuccess,
		URL:     s.c.Cfg.App.URL + "/admin/siparisler/" + strconv.FormatUint(uint64(order.ID), 10),
	})

	// An offline payment (bank transfer, cash) leaves the order waiting for
	// staff to confirm the money arrived; that is the moment they need to know.
	if gw, err := s.c.Registry.Gateway(order.PaymentMethod); err == nil &&
		gw.Type() == modules.GatewayOffline && totals.Total.IsPositive() {
		s.c.Notify.Dispatch(ctx, EventOrderPending, modules.Notification{
			Title: "Ödeme onayı bekleyen sipariş: " + order.Number,
			Message: fmt.Sprintf("%s — %s %s, %s ile ödenecek", client.DisplayName(),
				totals.Total.StringFixed(2), currency.Code, gw.Meta().DisplayName),
			Level: modules.LevelWarning,
			URL:   s.c.Cfg.App.URL + "/admin/siparisler/" + strconv.FormatUint(uint64(order.ID), 10),
		})
	}

	// A zero-total order (fully discounted or free) activates immediately.
	if !totals.Total.IsPositive() {
		if err := s.Accept(ctx, order.ID, true); err != nil {
			s.c.Log.Warn("ücretsiz sipariş otomatik onaylanamadı", "order_id", order.ID, "error", err)
		}
	}

	return &PlaceResult{Order: &order, Invoice: invoice, Fraud: fraudResult}, nil
}

// screen runs the configured fraud module against a new order.
func (s *OrderService) screen(ctx context.Context, order *models.Order, client *models.Client, in PlaceInput) *modules.FraudResult {
	moduleName := s.c.Settings.Get(ctx, SetFraudModule)
	if moduleName == "" {
		return nil
	}
	mod, err := s.c.Registry.Fraud(moduleName)
	if err != nil {
		return nil
	}

	var addonRow models.AddonModule
	params := modules.Params{}
	if err := s.c.DB.WithContext(ctx).Where("module = ?", moduleName).First(&addonRow).Error; err == nil {
		params = modules.Params(s.c.Cipher.DecryptMap(addonRow.Settings))
	}

	result, err := mod.Screen(ctx, modules.FraudRequest{
		Config:    modules.FraudConfig{Module: moduleName, Params: params},
		OrderID:   order.ID,
		ClientID:  client.ID,
		Email:     client.Email,
		FirstName: client.FirstName,
		LastName:  client.LastName,
		Company:   client.CompanyName,
		Address1:  client.Address1,
		Address2:  client.Address2,
		City:      client.City,
		State:     client.State,
		PostCode:  client.PostCode,
		Country:   client.Country,
		Phone:     client.PhoneNumber,
		IPAddress: in.IPAddress,
		Amount:    order.Amount.String(),
		Currency:  order.Currency,
		CardLast4: in.CardLast4,
	})
	if err != nil {
		s.c.Log.Warn("dolandırıcılık kontrolü başarısız", "module", moduleName, "error", err.Error())
		return nil
	}

	s.c.DB.WithContext(ctx).Model(order).Updates(map[string]any{
		"fraud_module": moduleName,
		"fraud_score":  result.Score,
		"fraud_data":   models.JSONMap{"decision": string(result.Decision), "reason": result.Reason},
	})
	return &result
}

// buildInvoice issues the invoice for an order.
func (s *OrderService) buildInvoice(ctx context.Context, order *models.Order, totals *CartTotals) (*models.Invoice, error) {
	var orderItems []models.OrderItem
	if err := s.c.DB.WithContext(ctx).Where("order_id = ?", order.ID).
		Order("id asc").Find(&orderItems).Error; err != nil {
		return nil, httpx.FromDB(err)
	}

	items := make([]LineInput, 0, len(totals.Lines)+1)
	for idx, line := range totals.Lines {
		input := LineInput{
			Type:        invoiceItemType(line.Item.Type),
			Description: line.Description,
			Quantity:    1,
			UnitAmount:  line.Amount,
			Taxed:       line.Taxed,
		}
		// The priced lines and the persisted order items share the same order,
		// so each invoice line can point at the record it pays for.
		if idx < len(orderItems) {
			switch orderItems[idx].Type {
			case models.ItemProduct:
				input.RelID = orderItems[idx].ServiceID
			case models.ItemDomainReg, models.ItemDomainXfer, models.ItemDomainRenew:
				input.RelID = orderItems[idx].DomainID
			case models.ItemAddon:
				input.RelID = orderItems[idx].AddonID
			}
		}
		items = append(items, input)
	}
	if totals.GroupDiscount.IsPositive() {
		items = append(items, LineInput{
			Type: "discount", Quantity: 1, Taxed: false,
			Description: fmt.Sprintf("Müşteri grubu indirimi (%%%s)",
				totals.GroupDiscountRate.StringFixed(0)),
			UnitAmount: totals.GroupDiscount.Neg(),
		})
	}
	if promoDiscount := totals.Discount.Sub(totals.GroupDiscount); promoDiscount.IsPositive() {
		items = append(items, LineInput{
			Type:        "promo",
			Description: "Promosyon indirimi (" + totals.PromoCode + ")",
			Quantity:    1,
			UnitAmount:  promoDiscount.Neg(),
			Taxed:       false,
		})
	}

	return s.c.Invoices.Create(ctx, CreateInput{
		ClientID:      order.ClientID,
		Items:         items,
		PaymentMethod: order.PaymentMethod,
		ApplyCredit:   true,
		SendEmail:     true,
	})
}

func invoiceItemType(t models.OrderItemType) string {
	switch t {
	case models.ItemProduct:
		return "hosting"
	case models.ItemAddon:
		return "addon"
	case models.ItemDomainReg, models.ItemDomainXfer:
		return "domain"
	case models.ItemDomainRenew:
		return "domainrenew"
	default:
		return "item"
	}
}

// createPendingRecords creates the service and domain rows an order will
// provision once it is paid.
func (s *OrderService) createPendingRecords(ctx context.Context, order *models.Order) error {
	var items []models.OrderItem
	if err := s.c.DB.WithContext(ctx).Where("order_id = ?", order.ID).
		Order("id asc").Find(&items).Error; err != nil {
		return httpx.FromDB(err)
	}

	// lastServiceID lets an addon ordered alongside a product attach to the
	// service that product just created: addon lines always follow their
	// product line in the basket.
	var lastServiceID uint

	for i := range items {
		item := &items[i]
		switch item.Type {
		case models.ItemProduct:
			// The first billing period starts today, so the renewal date is
			// correct even before provisioning completes.
			today := s.c.Today()
			nextDue := item.BillingCycle.Next(today)

			svc := models.Service{
				ClientID:        order.ClientID,
				OrderID:         order.ID,
				ProductID:       item.ProductID,
				Domain:          item.Domain,
				Status:          models.SvcPending,
				RegDate:         &today,
				NextDueDate:     &nextDue,
				NextInvoiceDate: &nextDue,
				BillingCycle:    item.BillingCycle,
				FirstPayment:    item.Amount,
				Recurring:       item.Recurring,
				Currency:        order.Currency,
				CurrencyID:      order.CurrencyID,
				PaymentMethod:   order.PaymentMethod,
				CustomFields:    item.CustomFields,
			}
			if err := s.c.DB.WithContext(ctx).Create(&svc).Error; err != nil {
				return httpx.FromDB(err)
			}
			if err := s.persistConfigOptions(ctx, svc.ID, item.ConfigOptions); err != nil {
				return err
			}
			if err := s.c.DB.WithContext(ctx).Model(item).Update("service_id", svc.ID).Error; err != nil {
				return httpx.FromDB(err)
			}
			lastServiceID = svc.ID

		case models.ItemAddon:
			serviceID := item.ServiceID
			if serviceID == 0 {
				serviceID = lastServiceID
			}
			var addon models.Addon
			if err := s.c.DB.WithContext(ctx).First(&addon, item.AddonID).Error; err != nil {
				continue
			}
			today := s.c.Today()
			nextDue := item.BillingCycle.Next(today)

			record := models.ServiceAddon{
				ClientID:     order.ClientID,
				ServiceID:    serviceID,
				AddonID:      addon.ID,
				OrderID:      order.ID,
				Name:         addon.Name,
				Status:       models.SvcPending,
				Setup:        item.Setup,
				Recurring:    item.Recurring,
				BillingCycle: item.BillingCycle,
				RegDate:      &today,
				NextDueDate:  &nextDue,
			}
			if err := s.c.DB.WithContext(ctx).Create(&record).Error; err != nil {
				return httpx.FromDB(err)
			}

		case models.ItemDomainReg, models.ItemDomainXfer:
			sld, tld := splitDomainName(item.Domain)
			registrar, _ := s.registrarForTLD(ctx, tld)
			kind := "register"
			if item.Type == models.ItemDomainXfer {
				kind = "transfer"
			}
			// A freshly ordered domain gets its expiry from the term bought;
			// the registrar's authoritative date replaces it after sync.
			domainToday := s.c.Today()
			domainDue := domainToday.AddDate(maxYears(item.Years), 0, 0)

			domain := models.Domain{
				ClientID:           order.ClientID,
				OrderID:            order.ID,
				NextDueDate:        &domainDue,
				ExpiryDate:         &domainDue,
				Name:               item.Domain,
				SLD:                sld,
				TLD:                tld,
				Type:               kind,
				Status:             models.DomainPending,
				Registrar:          registrar,
				RegistrationPeriod: maxYears(item.Years),
				BillingCycle:       models.CycleAnnually,
				FirstPayment:       item.Amount,
				Recurring:          item.Recurring,
				Currency:           order.Currency,
				CurrencyID:         order.CurrencyID,
				Nameservers:        item.Nameservers,
				AutoRenew:          true,
			}
			if opts := item.DomainOptions; opts != nil {
				domain.IDProtection = truthyValue(opts["id_protection"])
				domain.DNSManagement = truthyValue(opts["dns_management"])
				domain.EmailForwarding = truthyValue(opts["email_forwarding"])
			}
			if item.EPPCode != "" {
				if enc, err := s.c.Cipher.Encrypt(item.EPPCode); err == nil {
					domain.EPPCodeEnc = enc
				}
			}
			if err := s.c.DB.WithContext(ctx).Create(&domain).Error; err != nil {
				return httpx.FromDB(err)
			}
			if err := s.c.DB.WithContext(ctx).Model(item).Update("domain_id", domain.ID).Error; err != nil {
				return httpx.FromDB(err)
			}
		}
	}
	return nil
}

func (s *OrderService) persistConfigOptions(ctx context.Context, serviceID uint, options models.JSONMap) error {
	for rawID, rawValue := range options {
		optionID, err := strconv.ParseUint(rawID, 10, 64)
		if err != nil {
			continue
		}
		var opt models.ConfigOption
		if err := s.c.DB.WithContext(ctx).First(&opt, optionID).Error; err != nil {
			continue
		}

		row := models.ServiceConfigOption{ServiceID: serviceID, OptionID: uint(optionID), Quantity: 1}
		value := fmt.Sprint(rawValue)
		switch opt.Type {
		case models.OptQuantity:
			row.Quantity = parseIntDefault(value, 1)
			if len(value) > 0 {
				var vals []models.ConfigOptionValue
				s.c.DB.WithContext(ctx).Where("option_id = ?", optionID).Limit(1).Find(&vals)
				if len(vals) > 0 {
					row.ValueID = vals[0].ID
				}
			}
		case models.OptText, models.OptTextarea:
			row.TextValue = value
		default:
			if n, err := strconv.ParseUint(value, 10, 64); err == nil {
				row.ValueID = uint(n)
			}
		}
		if err := s.c.DB.WithContext(ctx).Create(&row).Error; err != nil {
			return httpx.FromDB(err)
		}
	}
	return nil
}

// Accept activates an order: provisioning services and registering domains.
func (s *OrderService) Accept(ctx context.Context, orderID uint, autoProvision bool) error {
	order, err := s.Get(ctx, orderID)
	if err != nil {
		return err
	}
	if order.Status == models.OrderActive {
		return nil
	}
	if order.Status == models.OrderCancelled {
		return httpx.BadRequest("İptal edilmiş sipariş onaylanamaz")
	}

	if err := s.c.DB.WithContext(ctx).Model(order).
		Update("status", models.OrderActive).Error; err != nil {
		return httpx.FromDB(err)
	}

	var failures, manual []string
	for _, item := range order.Items {
		switch item.Type {
		case models.ItemProduct:
			if item.ServiceID == 0 || !autoProvision {
				continue
			}
			var product models.Product
			if err := s.c.DB.WithContext(ctx).First(&product, item.ProductID).Error; err != nil {
				continue
			}
			// Respect the product's auto setup policy.
			if product.AutoSetup == "off" || product.AutoSetup == "manual" {
				manual = append(manual, item.Description)
				continue
			}
			if err := s.c.Provisioning.Create(ctx, item.ServiceID); err != nil {
				failures = append(failures, item.Description+": "+err.Error())
			}

		case models.ItemDomainReg:
			if item.DomainID == 0 {
				continue
			}
			if err := s.c.Domains.Register(ctx, item.DomainID); err != nil {
				failures = append(failures, item.Domain+": "+err.Error())
			}

		case models.ItemDomainXfer:
			if item.DomainID == 0 {
				continue
			}
			if err := s.c.Domains.Transfer(ctx, item.DomainID); err != nil {
				failures = append(failures, item.Domain+": "+err.Error())
			}
		}
	}

	s.c.Activity.Recordf(ctx, "order.accept", "order", order.ID,
		"Sipariş onaylandı: %s", order.Number)

	// Products set to manual setup are paid for but not provisioned; someone
	// has to do that by hand, and nothing else tells them.
	if len(manual) > 0 {
		s.c.Notify.Dispatch(ctx, EventOrderPending, modules.Notification{
			Title:   "Elle kurulum bekleyen sipariş: " + order.Number,
			Message: strings.Join(manual, "\n"),
			Level:   modules.LevelWarning,
			URL:     s.c.Cfg.App.URL + "/admin/siparisler/" + strconv.FormatUint(uint64(order.ID), 10),
		})
	}

	if len(failures) > 0 {
		s.c.Notify.Dispatch(ctx, EventProvisionFailed, modules.Notification{
			Title:   "Sipariş kurulumunda hata: " + order.Number,
			Message: strings.Join(failures, "\n"),
			Level:   modules.LevelError,
		})
		return httpx.BadRequest("Bazı kalemler kurulamadı:\n" + strings.Join(failures, "\n"))
	}
	return nil
}

// Cancel voids a pending order and its invoice.
func (s *OrderService) Cancel(ctx context.Context, orderID uint, reason string) error {
	order, err := s.Get(ctx, orderID)
	if err != nil {
		return err
	}
	err = s.c.Tx(ctx, func(tx *gorm.DB) error {
		if err := tx.Model(order).Updates(map[string]any{
			"status": models.OrderCancelled, "admin_notes": reason,
		}).Error; err != nil {
			return err
		}
		if err := tx.Model(&models.Service{}).Where("order_id = ? AND status = ?",
			order.ID, models.SvcPending).Update("status", models.SvcCancelled).Error; err != nil {
			return err
		}
		return tx.Model(&models.Domain{}).Where("order_id = ? AND status = ?",
			order.ID, models.DomainPending).Update("status", models.DomainCancelled).Error
	})
	if err != nil {
		return httpx.FromDB(err)
	}
	if order.InvoiceID > 0 {
		if err := s.c.Invoices.Cancel(ctx, order.InvoiceID); err != nil {
			s.c.Log.Warn("sipariş faturası iptal edilemedi", "invoice_id", order.InvoiceID, "error", err)
		}
	}
	s.c.Activity.Recordf(ctx, "order.cancel", "order", order.ID, "Sipariş iptal edildi: %s", reason)
	return nil
}

// Get loads an order with its items.
func (s *OrderService) Get(ctx context.Context, id uint) (*models.Order, error) {
	var order models.Order
	err := s.c.DB.WithContext(ctx).Preload("Client").Preload("Items").First(&order, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, httpx.NotFound("Sipariş bulunamadı")
	}
	if err != nil {
		return nil, httpx.FromDB(err)
	}
	return &order, nil
}

// List returns a filtered page of orders.
func (s *OrderService) List(ctx context.Context, page httpx.Page, clientID uint) ([]models.Order, int64, error) {
	q := s.c.DB.WithContext(ctx).Model(&models.Order{})
	if clientID > 0 {
		q = q.Where("client_id = ?", clientID)
	}
	if page.Search != "" {
		q = q.Where("number LIKE ?", httpx.LikeTerm(page.Search))
	}
	if status := page.Filter("status"); status != "" {
		q = q.Where("status = ?", status)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, httpx.FromDB(err)
	}
	var out []models.Order
	err := q.Preload("Client").Preload("Items").
		Order(page.OrderBy("id", "date", "amount", "status")).
		Limit(page.Limit()).Offset(page.Offset()).Find(&out).Error
	if err != nil {
		return nil, 0, httpx.FromDB(err)
	}
	return out, total, nil
}

// registrarForTLD resolves which registrar module handles an extension.
func (s *OrderService) registrarForTLD(ctx context.Context, extension string) (string, error) {
	var tld models.TLD
	if err := s.c.DB.WithContext(ctx).Where("extension = ?", extension).First(&tld).Error; err != nil {
		return "", httpx.BadRequest("Bu uzantı desteklenmiyor: " + extension)
	}
	return tld.Registrar, nil
}

func splitDomainName(name string) (sld, tld string) {
	name = strings.ToLower(strings.TrimSpace(name))
	if i := strings.Index(name, "."); i > 0 {
		return name[:i], name[i:]
	}
	return name, ""
}

func maxQty(q int) int {
	if q < 1 {
		return 1
	}
	return q
}

func truthyValue(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		return t == "true" || t == "1"
	case float64:
		return t != 0
	}
	return false
}

// CurrentActor exposes the request principal to callers that need it for
// authorisation decisions inside the order flow.
func CurrentActor(ctx context.Context) *auth.Actor { return auth.FromContext(ctx) }
