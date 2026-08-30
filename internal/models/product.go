package models

// ProductType enumerates what a product provisions.
type ProductType string

// Product types, mirroring the WHMCS set.
const (
	ProductHostingAccount ProductType = "hostingaccount"
	ProductReseller       ProductType = "reselleraccount"
	ProductServer         ProductType = "server"
	ProductOther          ProductType = "other"
	ProductDownloadable   ProductType = "downloadable"
)

// ProductGroup groups products in the order form (WHMCS tblproductgroups).
type ProductGroup struct {
	Base
	Name          string     `gorm:"size:160" json:"name"`
	Slug          string     `gorm:"size:160;uniqueIndex" json:"slug"`
	Headline      string     `gorm:"size:255" json:"headline"`
	Tagline       string     `gorm:"size:255" json:"tagline"`
	OrderFormTpl  string     `gorm:"size:64;default:modern" json:"order_form_template"`
	Hidden        bool       `json:"hidden"`
	SortOrder     int        `gorm:"default:0" json:"sort_order"`
	PayTypeFilter StringList `gorm:"type:text" json:"pay_type_filter"`
	Icon          string     `gorm:"size:64" json:"icon"`
	LegacyID      uint       `gorm:"index" json:"legacy_id,omitempty"`

	Products []Product `gorm:"foreignKey:GroupID" json:"products,omitempty"`
}

// TableName pins the table name.
func (ProductGroup) TableName() string { return "product_groups" }

// Product is a sellable item (WHMCS tblproducts).
type Product struct {
	SoftBase
	GroupID           uint        `gorm:"index" json:"group_id"`
	Type              ProductType `gorm:"size:32;default:hostingaccount" json:"type"`
	Name              string      `gorm:"size:190" json:"name"`
	Slug              string      `gorm:"size:190;index" json:"slug"`
	Description       string      `gorm:"type:text" json:"description"`
	ShortDesc         string      `gorm:"size:255" json:"short_description"`
	Features          StringList  `gorm:"type:text" json:"features"`
	Hidden            bool        `json:"hidden"`
	ShowDomainOptions bool        `gorm:"default:true" json:"show_domain_options"`
	Featured          bool        `json:"featured"`
	Retired           bool        `json:"retired"`
	SortOrder         int         `gorm:"default:0" json:"sort_order"`
	Stock             bool        `json:"stock_control"`
	QtyInStock        int         `json:"qty_in_stock"`

	// Provisioning
	ModuleName    string  `gorm:"size:64" json:"module"` // cpanel, plesk, proxmox...
	ServerGroupID *uint   `json:"server_group_id"`
	ServerID      *uint   `json:"server_id"`
	ModuleConfig  JSONMap `gorm:"type:text" json:"module_config"`            // package, plan, template...
	AutoSetup     string  `gorm:"size:24;default:payment" json:"auto_setup"` // off|order|payment|manual
	WelcomeEmail  uint    `json:"welcome_email_id"`

	// Pricing (per currency rows live in ProductPrice)
	PayType                string     `gorm:"size:16;default:recurring" json:"pay_type"` // free|onetime|recurring
	ProrataBilling         bool       `json:"prorata_billing"`
	ProrataDate            int        `json:"prorata_date"`
	ProrataChargeNextMonth int        `json:"prorata_charge_next_month"`
	TaxProduct             bool       `gorm:"default:true" json:"taxed"`
	AllowQuantity          bool       `json:"allow_quantity"`
	MaxQuantity            int        `gorm:"default:1" json:"max_quantity"`
	FreeDomain             string     `gorm:"size:24;default:none" json:"free_domain"` // none|free|freedomain
	FreeDomainTLDs         StringList `gorm:"type:text" json:"free_domain_tlds"`
	FreeDomainPaymentTerms StringList `gorm:"type:text" json:"free_domain_payment_terms"`
	SubdomainOptions       StringList `gorm:"type:text" json:"subdomain_options"`

	// Order/upgrade behaviour
	AutoTerminateDays  int        `json:"auto_terminate_days"`
	AutoTerminateEmail uint       `json:"auto_terminate_email_id"`
	AffiliateOneTime   Money      `gorm:"type:decimal(20,6);default:0" json:"affiliate_onetime"`
	AffiliateRecurring Money      `gorm:"type:decimal(20,6);default:0" json:"affiliate_recurring"`
	AffiliatePayType   string     `gorm:"size:16;default:none" json:"affiliate_pay_type"` // none|percentage|fixed
	UpgradeProducts    StringList `gorm:"type:text" json:"upgrade_product_ids"`
	UpgradeEmail       uint       `json:"upgrade_email_id"`
	OverageBilling     bool       `json:"overage_billing"`
	DiskLimit          int64      `json:"disk_limit_mb"`
	BWLimit            int64      `json:"bw_limit_mb"`
	DiskOverageRate    Money      `gorm:"type:decimal(20,6);default:0" json:"disk_overage_rate"`
	BWOverageRate      Money      `gorm:"type:decimal(20,6);default:0" json:"bw_overage_rate"`
	ConfigOptionGroups StringList `gorm:"type:text" json:"config_option_group_ids"`
	DownloadIDs        StringList `gorm:"type:text" json:"download_ids"`
	LegacyID           uint       `gorm:"index" json:"legacy_id,omitempty"`

	Group  *ProductGroup  `gorm:"foreignKey:GroupID" json:"group,omitempty"`
	Prices []ProductPrice `gorm:"foreignKey:ProductID" json:"prices,omitempty"`
}

// TableName pins the table name.
func (Product) TableName() string { return "products" }

// ProductPrice holds one currency's price row for a product, addon or config option.
// RelType distinguishes what the row belongs to (WHMCS tblpricing).
type ProductPrice struct {
	Base
	RelType    string `gorm:"size:32;index;default:product" json:"rel_type"` // product|addon|configoption|configoptions
	ProductID  uint   `gorm:"index" json:"product_id"`
	CurrencyID uint   `gorm:"index" json:"currency_id"`

	Setup        Money `gorm:"type:decimal(20,6);default:0" json:"setup"`
	Monthly      Money `gorm:"type:decimal(20,6);default:-1" json:"monthly"`
	Quarterly    Money `gorm:"type:decimal(20,6);default:-1" json:"quarterly"`
	SemiAnnually Money `gorm:"type:decimal(20,6);default:-1" json:"semiannually"`
	Annually     Money `gorm:"type:decimal(20,6);default:-1" json:"annually"`
	Biennially   Money `gorm:"type:decimal(20,6);default:-1" json:"biennially"`
	Triennially  Money `gorm:"type:decimal(20,6);default:-1" json:"triennially"`

	SetupMonthly      Money `gorm:"type:decimal(20,6);default:0" json:"setup_monthly"`
	SetupQuarterly    Money `gorm:"type:decimal(20,6);default:0" json:"setup_quarterly"`
	SetupSemiAnnually Money `gorm:"type:decimal(20,6);default:0" json:"setup_semiannually"`
	SetupAnnually     Money `gorm:"type:decimal(20,6);default:0" json:"setup_annually"`
	SetupBiennially   Money `gorm:"type:decimal(20,6);default:0" json:"setup_biennially"`
	SetupTriennially  Money `gorm:"type:decimal(20,6);default:0" json:"setup_triennially"`
	LegacyID          uint  `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (ProductPrice) TableName() string { return "product_prices" }

// For returns the recurring price and setup fee for a billing cycle.
// A negative recurring price means the cycle is not offered.
func (p ProductPrice) For(cycle BillingCycle) (recurring Money, setup Money, available bool) {
	switch cycle {
	case CycleMonthly:
		recurring, setup = p.Monthly, p.SetupMonthly
	case CycleQuarterly:
		recurring, setup = p.Quarterly, p.SetupQuarterly
	case CycleSemiAnnually:
		recurring, setup = p.SemiAnnually, p.SetupSemiAnnually
	case CycleAnnually:
		recurring, setup = p.Annually, p.SetupAnnually
	case CycleBiennially:
		recurring, setup = p.Biennially, p.SetupBiennially
	case CycleTriennially:
		recurring, setup = p.Triennially, p.SetupTriennially
	case CycleOneTime, CycleFree:
		recurring, setup = p.Monthly, p.Setup
	default:
		return Zero(), Zero(), false
	}
	if recurring.IsNegative() {
		return Zero(), Zero(), false
	}
	return recurring, setup, true
}

// ConfigOptionGroup bundles configurable options (WHMCS tblproductconfiggroups).
type ConfigOptionGroup struct {
	Base
	Name        string `gorm:"size:190" json:"name"`
	Description string `gorm:"type:text" json:"description"`
	LegacyID    uint   `gorm:"index" json:"legacy_id,omitempty"`

	Options []ConfigOption `gorm:"foreignKey:GroupID" json:"options,omitempty"`
}

// TableName pins the table name.
func (ConfigOptionGroup) TableName() string { return "config_option_groups" }

// ConfigOptionType enumerates the input widget for a configurable option.
type ConfigOptionType string

// Configurable option widgets.
const (
	OptDropdown ConfigOptionType = "dropdown"
	OptRadio    ConfigOptionType = "radio"
	OptYesNo    ConfigOptionType = "yesno"
	OptQuantity ConfigOptionType = "quantity"
	OptText     ConfigOptionType = "text"
	OptTextarea ConfigOptionType = "textarea"
)

// ConfigOption is a single configurable option (WHMCS tblproductconfigoptions).
type ConfigOption struct {
	Base
	GroupID      uint             `gorm:"index" json:"group_id"`
	Name         string           `gorm:"size:190" json:"name"`
	FriendlyName string           `gorm:"size:190" json:"friendly_name"`
	Type         ConfigOptionType `gorm:"size:24;default:dropdown" json:"type"`
	QtyMin       int              `json:"qty_min"`
	QtyMax       int              `json:"qty_max"`
	SortOrder    int              `json:"sort_order"`
	Hidden       bool             `json:"hidden"`
	Required     bool             `json:"required"`
	LegacyID     uint             `gorm:"index" json:"legacy_id,omitempty"`

	Values []ConfigOptionValue `gorm:"foreignKey:OptionID" json:"values,omitempty"`
}

// TableName pins the table name.
func (ConfigOption) TableName() string { return "config_options" }

// ConfigOptionValue is a selectable value for an option (WHMCS tblproductconfigoptionssub).
type ConfigOptionValue struct {
	Base
	OptionID  uint   `gorm:"index" json:"option_id"`
	Name      string `gorm:"size:190" json:"name"`
	SortOrder int    `json:"sort_order"`
	Hidden    bool   `json:"hidden"`
	LegacyID  uint   `gorm:"index" json:"legacy_id,omitempty"`

	Prices []ProductPrice `gorm:"-" json:"prices,omitempty"`
}

// TableName pins the table name.
func (ConfigOptionValue) TableName() string { return "config_option_values" }

// Addon is an optional extra sold alongside products (WHMCS tbladdons).
type Addon struct {
	SoftBase
	Name         string       `gorm:"size:190" json:"name"`
	Description  string       `gorm:"type:text" json:"description"`
	ProductIDs   StringList   `gorm:"type:text" json:"product_ids"`
	BillingCycle BillingCycle `gorm:"size:24;default:monthly" json:"billing_cycle"`
	Taxed        bool         `gorm:"default:true" json:"taxed"`
	ShowOnOrder  bool         `gorm:"default:true" json:"show_on_order"`
	AutoActivate bool         `json:"auto_activate"`
	ModuleName   string       `gorm:"size:64" json:"module"`
	ModuleConfig JSONMap      `gorm:"type:text" json:"module_config"`
	WelcomeEmail uint         `json:"welcome_email_id"`
	Downloads    StringList   `gorm:"type:text" json:"download_ids"`
	Retired      bool         `json:"retired"`
	LegacyID     uint         `gorm:"index" json:"legacy_id,omitempty"`

	Prices []ProductPrice `gorm:"-" json:"prices,omitempty"`
}

// TableName pins the table name.
func (Addon) TableName() string { return "addons" }

// BundleItem is one product line inside a bundle (WHMCS tblbundles).
type Bundle struct {
	Base
	Name        string  `gorm:"size:190" json:"name"`
	Description string  `gorm:"type:text" json:"description"`
	Hidden      bool    `json:"hidden"`
	ApplyType   string  `gorm:"size:24;default:percentage" json:"apply_type"` // percentage|fixed
	MinTerm     int     `json:"min_term"`
	LimitedUses int     `json:"limited_uses"`
	Uses        int     `json:"uses"`
	ExpiryDate  *string `json:"expiry_date"`
	LegacyID    uint    `gorm:"index" json:"legacy_id,omitempty"`

	Items []BundleItem `gorm:"foreignKey:BundleID" json:"items,omitempty"`
}

// TableName pins the table name.
func (Bundle) TableName() string { return "bundles" }

// BundleItem is a single discounted product inside a bundle.
type BundleItem struct {
	Base
	BundleID      uint         `gorm:"index" json:"bundle_id"`
	ItemType      string       `gorm:"size:24;default:product" json:"item_type"` // product|addon|domain
	ProductID     uint         `json:"product_id"`
	BillingCycle  BillingCycle `gorm:"size:24" json:"billing_cycle"`
	DiscountType  string       `gorm:"size:24;default:percentage" json:"discount_type"`
	Discount      Money        `gorm:"type:decimal(20,6);default:0" json:"discount"`
	SetupDiscount Money        `gorm:"type:decimal(20,6);default:0" json:"setup_discount"`
	Quantity      int          `gorm:"default:1" json:"quantity"`
	ConfigOptions JSONMap      `gorm:"type:text" json:"config_options"`
	LegacyID      uint         `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (BundleItem) TableName() string { return "bundle_items" }
