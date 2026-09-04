package whmcs

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/modules"
	"github.com/smartcp/smartcp/internal/services"
)

func (m *Migrator) importProductGroups(ctx context.Context) error {
	rows, err := m.fetch(ctx, "SELECT * FROM tblproductgroups ORDER BY id")
	if err != nil {
		return err
	}
	for _, r := range rows {
		if id, done := m.alreadyImported(ctx, "product_groups", r.ID()); done {
			m.remember("product_group", r.ID(), id)
			continue
		}
		name := r.StrOr("name", "Grup "+strconv.Itoa(int(r.ID())))
		group := models.ProductGroup{
			Name: name, Slug: uniqueSlug(services.Slugify(name), r.ID()),
			Headline: r.Str("headline"), Tagline: r.Str("tagline"),
			OrderFormTpl: "modern", Hidden: r.Bool("hidden"),
			SortOrder: r.Int("order"), LegacyID: r.ID(),
		}
		if err := m.insert(ctx, "product_group", r.ID(), &group, func() uint { return group.ID }); err != nil {
			return err
		}
		m.count("product_groups", 1)
	}
	return nil
}

func (m *Migrator) importProducts(ctx context.Context) error {
	rows, err := m.fetch(ctx, "SELECT * FROM tblproducts ORDER BY id")
	if err != nil {
		return err
	}

	for _, r := range rows {
		if id, done := m.alreadyImported(ctx, "products", r.ID()); done {
			m.remember("product", r.ID(), id)
			continue
		}
		name := r.StrOr("name", "Ürün "+strconv.Itoa(int(r.ID())))

		legacyModule := strings.ToLower(r.First("servertype", "module"))
		module, ok := m.svc.Registry.ResolveWHMCS(modules.KindServer, legacyModule)
		if !ok {
			module = "manual"
			if legacyModule != "" {
				m.warn(fmt.Sprintf("ürün %s: %q modülünün karşılığı yok, 'manual' atandı", name, legacyModule))
			}
		}

		// WHMCS stores module settings in configoption1..24; they are carried
		// over verbatim so the operator can map them in the product editor.
		moduleConfig := models.JSONMap{}
		for i := 1; i <= 24; i++ {
			key := "configoption" + strconv.Itoa(i)
			if v := r.Str(key); v != "" {
				moduleConfig[key] = v
			}
		}
		// The first option is the package name in every cPanel-style module.
		if pkg := r.Str("configoption1"); pkg != "" {
			moduleConfig["package"] = pkg
			moduleConfig["plan"] = pkg
		}

		var serverGroupID *uint
		if legacy := r.Uint("servergroup"); legacy > 0 {
			var group models.ServerGroup
			if err := m.svc.DB.WithContext(ctx).
				Where("legacy_id = ?", legacy).First(&group).Error; err == nil {
				serverGroupID = &group.ID
			}
		}

		product := models.Product{
			GroupID: m.lookup(ctx, "product_group", r.Uint("gid")),
			Type:    mapProductType(r.Str("type")),
			Name:    name, Slug: uniqueSlug(services.Slugify(name), r.ID()),
			Description: r.Str("description"),
			Hidden:      r.Bool("hidden"), Retired: r.Bool("retired"),
			Featured:          r.Bool("is_featured"),
			ShowDomainOptions: r.Bool("showdomainoptions"),
			SortOrder:         r.Int("order"),
			Stock:             r.Bool("stockcontrol"), QtyInStock: r.Int("qty"),
			ModuleName: module, ServerGroupID: serverGroupID,
			ModuleConfig:           moduleConfig,
			AutoSetup:              mapAutoSetup(r.Str("autosetup")),
			PayType:                r.StrOr("paytype", "recurring"),
			TaxProduct:             r.Bool("tax"),
			AllowQuantity:          r.Bool("allowqty"),
			MaxQuantity:            1,
			ProrataBilling:         r.Bool("proratabilling"),
			ProrataDate:            r.Int("proratadate"),
			ProrataChargeNextMonth: r.Int("proratachargenextmonth"),
			FreeDomain:             r.StrOr("freedomain", "none"),
			FreeDomainTLDs:         models.StringList(r.List("freedomaintlds")),
			FreeDomainPaymentTerms: models.StringList(r.List("freedomainpaymentterms")),
			AutoTerminateDays:      r.Int("autoterminatedays"),
			AffiliateOneTime:       r.Money("affiliatepayamount"),
			AffiliatePayType:       r.StrOr("affiliatepaytype", "none"),
			UpgradeProducts:        models.StringList(r.List("upgradepackages")),
			LegacyID:               r.ID(),
		}
		if product.AllowQuantity {
			product.MaxQuantity = 100
		}

		if err := m.insert(ctx, "product", r.ID(), &product, func() uint { return product.ID }); err != nil {
			m.warn(fmt.Sprintf("ürün aktarılamadı (%s): %v", name, err))
			continue
		}
		m.count("products", 1)
	}
	return nil
}

func mapProductType(t string) models.ProductType {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "reselleraccount":
		return models.ProductReseller
	case "server", "dedicated":
		return models.ProductServer
	case "other":
		return models.ProductOther
	default:
		return models.ProductHostingAccount
	}
}

func mapAutoSetup(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "on":
		return "order"
	case "payment":
		return "payment"
	case "order":
		return "order"
	case "":
		return "off"
	default:
		return "manual"
	}
}

func (m *Migrator) importConfigOptions(ctx context.Context) error {
	if !m.tableExists(ctx, "tblproductconfiggroups") {
		return nil
	}

	groups, err := m.fetch(ctx, "SELECT * FROM tblproductconfiggroups ORDER BY id")
	if err != nil {
		return err
	}
	for _, r := range groups {
		if id, done := m.alreadyImported(ctx, "config_option_groups", r.ID()); done {
			m.remember("config_group", r.ID(), id)
			continue
		}
		group := models.ConfigOptionGroup{
			Name: r.StrOr("name", "Seçenek Grubu"), Description: r.Str("description"),
			LegacyID: r.ID(),
		}
		if err := m.insert(ctx, "config_group", r.ID(), &group, func() uint { return group.ID }); err != nil {
			return err
		}
		m.count("config_options", 1)
	}

	options, err := m.fetch(ctx, "SELECT * FROM tblproductconfigoptions ORDER BY id")
	if err != nil {
		return err
	}
	for _, r := range options {
		if id, done := m.alreadyImported(ctx, "config_options", r.ID()); done {
			m.remember("config_option", r.ID(), id)
			continue
		}
		name := r.StrOr("optionname", "Seçenek")
		// WHMCS encodes the display label as "internal|Friendly Name".
		internal, friendly := name, name
		if parts := strings.SplitN(name, "|", 2); len(parts) == 2 {
			internal, friendly = strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
		}

		option := models.ConfigOption{
			GroupID: m.lookup(ctx, "config_group", r.Uint("gid")),
			Name:    internal, FriendlyName: friendly,
			Type:   mapOptionType(r.Int("optiontype")),
			QtyMin: r.Int("qtyminimum"), QtyMax: r.Int("qtymaximum"),
			SortOrder: r.Int("order"), Hidden: r.Bool("hidden"),
			LegacyID: r.ID(),
		}
		if err := m.insert(ctx, "config_option", r.ID(), &option, func() uint { return option.ID }); err != nil {
			continue
		}
		m.count("config_options", 1)
	}

	if !m.tableExists(ctx, "tblproductconfigoptionssub") {
		return nil
	}
	values, err := m.fetch(ctx, "SELECT * FROM tblproductconfigoptionssub ORDER BY id")
	if err != nil {
		return err
	}
	for _, r := range values {
		if id, done := m.alreadyImported(ctx, "config_option_values", r.ID()); done {
			m.remember("config_value", r.ID(), id)
			continue
		}
		value := models.ConfigOptionValue{
			OptionID:  m.lookup(ctx, "config_option", r.Uint("configid")),
			Name:      r.StrOr("optionname", "Değer"),
			SortOrder: r.Int("sortorder"), Hidden: r.Bool("hidden"),
			LegacyID: r.ID(),
		}
		if value.OptionID == 0 {
			continue
		}
		if err := m.insert(ctx, "config_value", r.ID(), &value, func() uint { return value.ID }); err != nil {
			continue
		}
		m.count("config_options", 1)
	}

	// Link option groups back onto their products.
	if m.tableExists(ctx, "tblproductconfiglinks") {
		links, lErr := m.fetch(ctx, "SELECT * FROM tblproductconfiglinks")
		if lErr == nil && !m.opts.DryRun {
			byProduct := map[uint][]string{}
			for _, link := range links {
				productID := m.lookup(ctx, "product", link.Uint("pid"))
				groupID := m.lookup(ctx, "config_group", link.Uint("gid"))
				if productID == 0 || groupID == 0 {
					continue
				}
				byProduct[productID] = append(byProduct[productID],
					strconv.FormatUint(uint64(groupID), 10))
			}
			for productID, groupIDs := range byProduct {
				m.svc.DB.WithContext(ctx).Model(&models.Product{}).
					Where("id = ?", productID).
					Update("config_option_groups", models.StringList(groupIDs))
			}
		}
	}
	return nil
}

func mapOptionType(t int) models.ConfigOptionType {
	switch t {
	case 2:
		return models.OptRadio
	case 3:
		return models.OptYesNo
	case 4:
		return models.OptQuantity
	default:
		return models.OptDropdown
	}
}

func (m *Migrator) importAddons(ctx context.Context) error {
	if !m.tableExists(ctx, "tbladdons") {
		return nil
	}
	rows, err := m.fetch(ctx, "SELECT * FROM tbladdons ORDER BY id")
	if err != nil {
		return err
	}
	for _, r := range rows {
		if id, done := m.alreadyImported(ctx, "addons", r.ID()); done {
			m.remember("addon", r.ID(), id)
			continue
		}
		cycle, cErr := models.ParseBillingCycle(r.StrOr("billingcycle", "monthly"))
		if cErr != nil {
			cycle = models.CycleMonthly
		}
		addon := models.Addon{
			Name: r.StrOr("name", "Ek Hizmet"), Description: r.Str("description"),
			ProductIDs:   models.StringList(mapLegacyIDs(ctx, m, "product", r.List("packages"))),
			BillingCycle: cycle, Taxed: r.Bool("tax"),
			ShowOnOrder: r.Bool("showorder"), AutoActivate: r.Bool("autoactivate"),
			Retired: r.Bool("retired"), LegacyID: r.ID(),
		}
		if err := m.insert(ctx, "addon", r.ID(), &addon, func() uint { return addon.ID }); err != nil {
			continue
		}
		m.count("addons", 1)
	}
	return nil
}

// mapLegacyIDs translates a list of WHMCS ids into Smart CP ids.
func mapLegacyIDs(ctx context.Context, m *Migrator, entity string, legacy []string) []string {
	out := make([]string, 0, len(legacy))
	for _, raw := range legacy {
		n, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 64)
		if err != nil {
			continue
		}
		if mapped := m.lookup(ctx, entity, uint(n)); mapped > 0 {
			out = append(out, strconv.FormatUint(uint64(mapped), 10))
		}
	}
	return out
}

// importPricing rebuilds the price book from tblpricing, which holds product,
// addon, configurable option and domain pricing in one table.
func (m *Migrator) importPricing(ctx context.Context) error {
	return m.fetchPaged(ctx, "tblpricing", "id", func(batch []row) error {
		for _, r := range batch {
			currencyID := m.lookup(ctx, "currency", r.Uint("currency"))
			if currencyID == 0 {
				currencyID = m.svc.Pricing.Default(ctx).ID
			}
			relID := r.Uint("relid")
			kind := strings.ToLower(r.Str("type"))

			switch kind {
			case "product":
				productID := m.lookup(ctx, "product", relID)
				if productID == 0 {
					continue
				}
				m.savePrice(ctx, "product", productID, currencyID, r)
			case "addon":
				addonID := m.lookup(ctx, "addon", relID)
				if addonID == 0 {
					continue
				}
				m.savePrice(ctx, "addon", addonID, currencyID, r)
			case "configoptions":
				valueID := m.lookup(ctx, "config_value", relID)
				if valueID == 0 {
					continue
				}
				m.savePrice(ctx, "configoption", valueID, currencyID, r)
			case "domainregister", "domainrenew", "domaintransfer":
				m.saveDomainPrice(ctx, kind, relID, currencyID, r)
			default:
				continue
			}
			m.count("pricing", 1)
		}
		return nil
	})
}

// savePrice writes one product-style price row.
func (m *Migrator) savePrice(ctx context.Context, relType string, relID, currencyID uint, r row) {
	if m.opts.DryRun {
		return
	}
	price := models.ProductPrice{
		RelType: relType, ProductID: relID, CurrencyID: currencyID,
		Setup:             r.Money("msetupfee"),
		Monthly:           r.Money("monthly"),
		Quarterly:         r.Money("quarterly"),
		SemiAnnually:      r.Money("semiannually"),
		Annually:          r.Money("annually"),
		Biennially:        r.Money("biennially"),
		Triennially:       r.Money("triennially"),
		SetupMonthly:      r.Money("msetupfee"),
		SetupQuarterly:    r.Money("qsetupfee"),
		SetupSemiAnnually: r.Money("ssetupfee"),
		SetupAnnually:     r.Money("asetupfee"),
		SetupBiennially:   r.Money("bsetupfee"),
		SetupTriennially:  r.Money("tsetupfee"),
		LegacyID:          r.ID(),
	}

	var existing models.ProductPrice
	err := m.svc.DB.WithContext(ctx).
		Where("rel_type = ? AND product_id = ? AND currency_id = ?", relType, relID, currencyID).
		First(&existing).Error
	if err == nil {
		price.ID = existing.ID
	}
	m.svc.DB.WithContext(ctx).Save(&price)
}

// saveDomainPrice folds the three domain price rows into one TLD price record.
func (m *Migrator) saveDomainPrice(ctx context.Context, kind string, legacyTLDID, currencyID uint, r row) {
	if m.opts.DryRun {
		return
	}
	tldID := m.lookup(ctx, "tld", legacyTLDID)
	if tldID == 0 {
		return
	}

	// WHMCS stores one row per registration length in the cycle columns.
	cycles := map[int]decimal.Decimal{
		1: r.Money("monthly"), 2: r.Money("quarterly"), 3: r.Money("semiannually"),
		4: r.Money("annually"), 5: r.Money("biennially"), 6: r.Money("triennially"),
		7: r.Money("msetupfee"), 8: r.Money("qsetupfee"), 9: r.Money("ssetupfee"),
		10: r.Money("asetupfee"),
	}

	for years, amount := range cycles {
		if amount.IsZero() || amount.IsNegative() {
			continue
		}
		var price models.TLDPrice
		err := m.svc.DB.WithContext(ctx).
			Where("tld_id = ? AND currency_id = ? AND years = ?", tldID, currencyID, years).
			First(&price).Error
		if err != nil {
			price = models.TLDPrice{
				TLDID: tldID, CurrencyID: currencyID, Years: years,
				Register: decimal.NewFromInt(-1), Renew: decimal.NewFromInt(-1),
				Transfer: decimal.NewFromInt(-1), Redemption: decimal.NewFromInt(-1),
			}
		}
		switch kind {
		case "domainregister":
			price.Register = amount
		case "domainrenew":
			price.Renew = amount
		case "domaintransfer":
			price.Transfer = amount
		}
		m.svc.DB.WithContext(ctx).Save(&price)
	}
}

func (m *Migrator) importTLDs(ctx context.Context) error {
	if !m.tableExists(ctx, "tbldomainpricing") {
		return nil
	}
	rows, err := m.fetch(ctx, "SELECT * FROM tbldomainpricing ORDER BY id")
	if err != nil {
		return err
	}
	for _, r := range rows {
		extension := strings.ToLower(r.Str("extension"))
		if extension == "" {
			continue
		}
		if !strings.HasPrefix(extension, ".") {
			extension = "." + extension
		}

		var existing models.TLD
		if err := m.svc.DB.WithContext(ctx).
			Where("extension = ?", extension).First(&existing).Error; err == nil {
			m.remember("tld", r.ID(), existing.ID)
			// Refresh the registrar binding from the source.
			if registrar := r.Str("autoreg"); registrar != "" && !m.opts.DryRun {
				if mapped, ok := m.svc.Registry.ResolveWHMCS(modules.KindRegistrar, registrar); ok {
					m.svc.DB.WithContext(ctx).Model(&existing).Update("registrar", mapped)
				}
			}
			continue
		}

		registrar := ""
		if legacy := r.Str("autoreg"); legacy != "" {
			if mapped, ok := m.svc.Registry.ResolveWHMCS(modules.KindRegistrar, legacy); ok {
				registrar = mapped
			} else {
				m.warn(fmt.Sprintf("%s: %q kayıt firmasının karşılığı yok", extension, legacy))
			}
		}

		tld := models.TLD{
			Extension: extension, Registrar: registrar,
			SortOrder: r.Int("order"), Group: r.Str("group"),
			AllowRegister: true, AllowTransfer: true, AllowRenew: true,
			IDProtection: r.Bool("idprotection"), DNSManagement: r.Bool("dnsmanagement"),
			EmailForwarding: r.Bool("emailforwarding"), EPPRequired: r.Bool("eppcode"),
			GracePeriod: r.Int("graceperiod"), RedemptionPeriod: r.Int("redemptionperiod"),
			GraceFee: r.Money("gracefee"), RedemptionFee: r.Money("redemptionfee"),
			AutoRegister: r.Str("autoreg"), LegacyID: r.ID(),
		}
		if err := m.insert(ctx, "tld", r.ID(), &tld, func() uint { return tld.ID }); err != nil {
			continue
		}
		m.count("tlds", 1)
	}
	return nil
}

// importRegistrars rebuilds registrar module configuration from the WHMCS
// key/value table.
func (m *Migrator) importRegistrars(ctx context.Context) error {
	if !m.tableExists(ctx, "tblregistrars") {
		return nil
	}
	rows, err := m.fetch(ctx, "SELECT * FROM tblregistrars")
	if err != nil {
		return err
	}

	settings := map[string]map[string]any{}
	for _, r := range rows {
		name := strings.ToLower(r.Str("registrar"))
		if name == "" {
			continue
		}
		if settings[name] == nil {
			settings[name] = map[string]any{}
		}
		value := r.Str("value")
		if m.opts.CCHash != "" {
			if decrypted := decryptWHMCS(value, m.opts.CCHash); decrypted != "" {
				value = decrypted
			}
		}
		settings[name][r.Str("setting")] = value
	}

	for legacyName, values := range settings {
		module, ok := m.svc.Registry.ResolveWHMCS(modules.KindRegistrar, legacyName)
		if !ok {
			m.warn(fmt.Sprintf("kayıt firması %q için karşılık modül yok, yapılandırma atlandı", legacyName))
			continue
		}
		if m.opts.DryRun {
			m.count("registrars", 1)
			continue
		}
		if err := m.svc.ModuleAdmin.Save(ctx, services.SaveInput{
			Module: module, Kind: string(modules.KindRegistrar),
			Active: true, Settings: values,
		}); err != nil {
			m.warn(fmt.Sprintf("kayıt firması yapılandırılamadı (%s): %v", module, err))
			continue
		}
		m.count("registrars", 1)
	}
	return nil
}

// importGateways rebuilds payment module configuration from the WHMCS
// key/value table.
func (m *Migrator) importGateways(ctx context.Context) error {
	if !m.tableExists(ctx, "tblpaymentgateways") {
		return nil
	}
	rows, err := m.fetch(ctx, "SELECT * FROM tblpaymentgateways ORDER BY id")
	if err != nil {
		return err
	}

	settings := map[string]map[string]any{}
	names := map[string]string{}
	for _, r := range rows {
		gateway := strings.ToLower(r.Str("gateway"))
		if gateway == "" {
			continue
		}
		if settings[gateway] == nil {
			settings[gateway] = map[string]any{}
		}
		setting := r.Str("setting")
		value := r.Str("value")
		if setting == "name" || setting == "displayName" {
			names[gateway] = value
			continue
		}
		if m.opts.CCHash != "" {
			if decrypted := decryptWHMCS(value, m.opts.CCHash); decrypted != "" {
				value = decrypted
			}
		}
		settings[gateway][setting] = value
	}

	for legacyName, values := range settings {
		module, ok := m.svc.Registry.ResolveWHMCS(modules.KindGateway, legacyName)
		if !ok {
			m.warn(fmt.Sprintf("ödeme yöntemi %q için karşılık modül yok, yapılandırma atlandı", legacyName))
			continue
		}
		if m.opts.DryRun {
			m.count("gateways", 1)
			continue
		}
		input := services.SaveInput{
			Module: module, Kind: string(modules.KindGateway),
			Name: names[legacyName], Active: true, Settings: values,
		}
		if err := m.svc.ModuleAdmin.Save(ctx, input); err != nil {
			// Usually a secret WHMCS stored encrypted and this run could not
			// decrypt. Keeping everything that was recovered, switched off, is
			// far better than dropping the gateway: the operator only has to
			// retype the one missing value.
			input.Active = false
			if retry := m.svc.ModuleAdmin.Save(ctx, input); retry == nil {
				m.warn(fmt.Sprintf(
					"ödeme yöntemi %s kapalı olarak aktarıldı, eksik alanı girip etkinleştirin (%v)",
					module, err))
				m.count("gateways", 1)
				continue
			}
			m.warn(fmt.Sprintf("ödeme yöntemi yapılandırılamadı (%s): %v", module, err))
			continue
		}
		m.count("gateways", 1)
	}
	return nil
}

func (m *Migrator) importPromotions(ctx context.Context) error {
	if !m.tableExists(ctx, "tblpromotions") {
		return nil
	}
	rows, err := m.fetch(ctx, "SELECT * FROM tblpromotions ORDER BY id")
	if err != nil {
		return err
	}
	for _, r := range rows {
		if id, done := m.alreadyImported(ctx, "promotions", r.ID()); done {
			m.remember("promotion", r.ID(), id)
			continue
		}
		code := strings.ToUpper(r.Str("code"))
		if code == "" {
			continue
		}
		promo := models.Promotion{
			Code: code, Type: mapPromoType(r.Str("type")),
			Recurring: r.Bool("recurring"), Value: r.Money("value"),
			Cycles:        models.StringList(r.List("cycles")),
			AppliesTo:     models.StringList(mapLegacyIDs(ctx, m, "product", r.List("appliesto"))),
			RequiresPromo: r.Str("requires"),
			StartDate:     r.Time("startdate"), ExpirationDate: r.Time("expirationdate"),
			MaxUses: r.Int("maxuses"), Uses: r.Int("uses"),
			LifetimePromo: r.Bool("lifetimepromo"), AppliesOnce: r.Bool("applyonce"),
			NewSignups: r.Bool("newsignups"), ExistingClient: r.Bool("existingclient"),
			OncePerClient: r.Bool("onceperclient"), RecurFor: r.Int("recurfor"),
			Notes: r.Str("notes"), LegacyID: r.ID(),
		}
		if err := m.insert(ctx, "promotion", r.ID(), &promo, func() uint { return promo.ID }); err != nil {
			continue
		}
		m.count("promotions", 1)
	}
	return nil
}

func mapPromoType(t string) string {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "fixed amount", "fixed":
		return "fixed"
	case "price override":
		return "price_override"
	case "free setup":
		return "free_setup"
	default:
		return "percentage"
	}
}

// uniqueSlug appends the legacy id when a slug would otherwise collide.
func uniqueSlug(base string, legacyID uint) string {
	if base == "" {
		return "kayit-" + strconv.FormatUint(uint64(legacyID), 10)
	}
	return base + "-" + strconv.FormatUint(uint64(legacyID), 10)
}
