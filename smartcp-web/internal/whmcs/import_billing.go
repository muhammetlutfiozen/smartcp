package whmcs

import (
	"context"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/modules"
)

func (m *Migrator) importServices(ctx context.Context) error {
	return m.fetchPaged(ctx, "tblhosting", "id", func(batch []row) error {
		for _, r := range batch {
			if id, done := m.alreadyImported(ctx, "services", r.ID()); done {
				m.remember("service", r.ID(), id)
				continue
			}
			clientID := m.lookup(ctx, "client", r.Uint("userid"))
			if clientID == 0 {
				continue
			}

			cycle, err := models.ParseBillingCycle(r.StrOr("billingcycle", "monthly"))
			if err != nil {
				cycle = models.CycleMonthly
			}

			var serverID *uint
			if mapped := m.lookup(ctx, "server", r.Uint("server")); mapped > 0 {
				serverID = &mapped
			}

			// The panel password is re-encrypted with the Smart CP key.
			password := ""
			if m.opts.CCHash != "" {
				password = decryptWHMCS(r.Str("password"), m.opts.CCHash)
			}
			encPassword, _ := m.svc.Cipher.Encrypt(password)

			currency := m.svc.Pricing.Default(ctx)
			service := models.Service{
				ClientID:  clientID,
				OrderID:   m.lookup(ctx, "order", r.Uint("orderid")),
				ProductID: m.lookup(ctx, "product", r.Uint("packageid")),
				ServerID:  serverID,
				Domain:    strings.ToLower(r.Str("domain")),
				Status:    mapServiceStatus(r.Str("domainstatus")),
				Username:  r.Str("username"), PasswordEnc: encPassword,
				DedicatedIP: r.Str("dedicatedip"), AssignedIPs: r.Str("assignedips"),
				NS1: r.Str("ns1"), NS2: r.Str("ns2"),
				Notes:        r.Str("notes"),
				BillingCycle: cycle,
				FirstPayment: r.Money("firstpaymentamount"),
				Recurring:    r.Money("amount"),
				Currency:     currency.Code, CurrencyID: currency.ID,
				PaymentMethod:        r.Str("paymentmethod"),
				SuspendReason:        r.Str("suspendreason"),
				OverrideAutoSuspend:  r.Bool("overideautosuspend"),
				OverrideSuspendUntil: r.Time("overidesuspenduntil"),
				RegDate:              r.Time("regdate"),
				NextDueDate:          r.Time("nextduedate"),
				NextInvoiceDate:      r.Time("nextinvoicedate"),
				TerminationDate:      r.Time("termination_date"),
				CompletedAt:          r.Time("completed_date"),
				DiskUsage:            int64(r.Int("diskusage")),
				DiskLimit:            int64(r.Int("disklimit")),
				BWUsage:              int64(r.Int("bwusage")),
				BWLimit:              int64(r.Int("bwlimit")),
				LastUpdateAt:         r.Time("lastupdate"),
				RemoteID:             r.Str("username"),
				LegacyID:             r.ID(),
			}
			if err := m.insert(ctx, "service", r.ID(), &service, func() uint { return service.ID }); err != nil {
				m.warn(fmt.Sprintf("hizmet aktarılamadı (%s): %v", service.Domain, err))
				continue
			}
			m.count("services", 1)
		}
		return nil
	})
}

func mapServiceStatus(s string) models.ServiceStatus {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "active":
		return models.SvcActive
	case "suspended":
		return models.SvcSuspended
	case "terminated":
		return models.SvcTerminated
	case "cancelled":
		return models.SvcCancelled
	case "fraud":
		return models.SvcFraud
	case "completed":
		return models.SvcCompleted
	default:
		return models.SvcPending
	}
}

func (m *Migrator) importServiceOptions(ctx context.Context) error {
	if !m.tableExists(ctx, "tblhostingconfigoptions") {
		return nil
	}
	return m.fetchPaged(ctx, "tblhostingconfigoptions", "id", func(batch []row) error {
		for _, r := range batch {
			serviceID := m.lookup(ctx, "service", r.Uint("relid"))
			optionID := m.lookup(ctx, "config_option", r.Uint("configid"))
			if serviceID == 0 || optionID == 0 {
				continue
			}
			if m.opts.DryRun {
				m.count("service_options", 1)
				continue
			}
			option := models.ServiceConfigOption{
				ServiceID: serviceID, OptionID: optionID,
				ValueID:  m.lookup(ctx, "config_value", r.Uint("optionid")),
				Quantity: maxOne(r.Int("qty")),
				LegacyID: r.ID(),
			}
			var count int64
			m.svc.DB.WithContext(ctx).Model(&models.ServiceConfigOption{}).
				Where("legacy_id = ?", r.ID()).Count(&count)
			if count > 0 {
				continue
			}
			if err := m.svc.DB.WithContext(ctx).Create(&option).Error; err != nil {
				continue
			}
			m.count("service_options", 1)
		}
		return nil
	})
}

func (m *Migrator) importServiceAddons(ctx context.Context) error {
	if !m.tableExists(ctx, "tblhostingaddons") {
		return nil
	}
	return m.fetchPaged(ctx, "tblhostingaddons", "id", func(batch []row) error {
		for _, r := range batch {
			if _, done := m.alreadyImported(ctx, "service_addons", r.ID()); done {
				continue
			}
			clientID := m.lookup(ctx, "client", r.Uint("userid"))
			if clientID == 0 {
				continue
			}
			cycle, err := models.ParseBillingCycle(r.StrOr("billingcycle", "monthly"))
			if err != nil {
				cycle = models.CycleMonthly
			}
			addon := models.ServiceAddon{
				ClientID:  clientID,
				ServiceID: m.lookup(ctx, "service", r.Uint("hostingid")),
				AddonID:   m.lookup(ctx, "addon", r.Uint("addonid")),
				OrderID:   m.lookup(ctx, "order", r.Uint("orderid")),
				Name:      r.StrOr("name", "Ek Hizmet"),
				Status:    mapServiceStatus(r.Str("status")),
				Setup:     r.Money("setupfee"), Recurring: r.Money("recurring"),
				BillingCycle: cycle,
				RegDate:      r.Time("regdate"), NextDueDate: r.Time("nextduedate"),
				NextInvoiceDate: r.Time("nextinvoicedate"),
				TerminationDate: r.Time("termination_date"),
				Notes:           r.Str("notes"), LegacyID: r.ID(),
			}
			if m.opts.DryRun {
				m.count("service_addons", 1)
				continue
			}
			if err := m.svc.DB.WithContext(ctx).Create(&addon).Error; err != nil {
				continue
			}
			m.count("service_addons", 1)
		}
		return nil
	})
}

func (m *Migrator) importDomains(ctx context.Context) error {
	return m.fetchPaged(ctx, "tbldomains", "id", func(batch []row) error {
		for _, r := range batch {
			if id, done := m.alreadyImported(ctx, "domains", r.ID()); done {
				m.remember("domain", r.ID(), id)
				continue
			}
			clientID := m.lookup(ctx, "client", r.Uint("userid"))
			if clientID == 0 {
				continue
			}
			name := strings.ToLower(r.Str("domain"))
			if name == "" {
				continue
			}
			sld, tld := name, ""
			if i := strings.Index(name, "."); i > 0 {
				sld, tld = name[:i], name[i:]
			}

			registrar := ""
			if legacy := r.Str("registrar"); legacy != "" {
				if mapped, ok := m.svc.Registry.ResolveWHMCS(modules.KindRegistrar, legacy); ok {
					registrar = mapped
				}
			}

			currency := m.svc.Pricing.Default(ctx)
			domain := models.Domain{
				ClientID: clientID,
				OrderID:  m.lookup(ctx, "order", r.Uint("orderid")),
				Name:     name, SLD: sld, TLD: tld,
				Type:               strings.ToLower(r.StrOr("type", "register")),
				Status:             mapDomainStatus(r.Str("status")),
				Registrar:          registrar,
				RegistrationPeriod: maxOne(r.Int("registrationperiod")),
				BillingCycle:       models.CycleAnnually,
				FirstPayment:       r.Money("firstpaymentamount"),
				Recurring:          r.Money("recurringamount"),
				Currency:           currency.Code, CurrencyID: currency.ID,
				PaymentMethod:   r.Str("paymentmethod"),
				RegDate:         r.Time("registrationdate"),
				ExpiryDate:      r.Time("expirydate"),
				NextDueDate:     r.Time("nextduedate"),
				NextInvoiceDate: r.Time("nextinvoicedate"),
				AutoRenew:       !r.Bool("donotrenew"),
				DoNotRenew:      r.Bool("donotrenew"),
				IDProtection:    r.Bool("idprotection"),
				DNSManagement:   r.Bool("dnsmanagement"),
				EmailForwarding: r.Bool("emailforwarding"),
				IsPremium:       r.Bool("is_premium"),
				Notes:           r.Str("additionalnotes"),
				SyncNextDue:     true,
				LegacyID:        r.ID(),
			}
			if err := m.insert(ctx, "domain", r.ID(), &domain, func() uint { return domain.ID }); err != nil {
				m.warn(fmt.Sprintf("alan adı aktarılamadı (%s): %v", name, err))
				continue
			}
			m.count("domains", 1)
		}
		return nil
	})
}

func mapDomainStatus(s string) models.DomainStatus {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "active":
		return models.DomainActive
	case "expired":
		return models.DomainExpired
	case "cancelled":
		return models.DomainCancelled
	case "fraud":
		return models.DomainFraud
	case "transferred away":
		return models.DomainTransferred
	case "grace":
		return models.DomainGrace
	case "redemption":
		return models.DomainRedemption
	case "pending transfer":
		return models.DomainPendingXfer
	default:
		return models.DomainPending
	}
}

func (m *Migrator) importOrders(ctx context.Context) error {
	return m.fetchPaged(ctx, "tblorders", "id", func(batch []row) error {
		for _, r := range batch {
			if id, done := m.alreadyImported(ctx, "orders", r.ID()); done {
				m.remember("order", r.ID(), id)
				continue
			}
			clientID := m.lookup(ctx, "client", r.Uint("userid"))
			if clientID == 0 {
				continue
			}
			currency := m.svc.Pricing.Default(ctx)
			order := models.Order{
				ClientID:      clientID,
				Number:        r.StrOr("ordernum", fmt.Sprintf("SIP-%06d", r.ID())),
				Status:        mapOrderStatus(r.Str("status")),
				Date:          r.TimeOr("date", m.svc.Now()),
				PaymentMethod: r.Str("paymentmethod"),
				Amount:        r.Money("amount"),
				Currency:      currency.Code, CurrencyID: currency.ID,
				PromoCode:   r.Str("promocode"),
				Discount:    r.Money("promovalue"),
				IPAddress:   r.Str("ipaddress"),
				Notes:       r.Str("notes"),
				FraudModule: r.Str("fraudmodule"),
				LegacyID:    r.ID(),
			}
			if err := m.insert(ctx, "order", r.ID(), &order, func() uint { return order.ID }); err != nil {
				continue
			}
			m.count("orders", 1)
		}
		return nil
	})
}

func mapOrderStatus(s string) models.OrderStatus {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "active":
		return models.OrderActive
	case "fraud":
		return models.OrderFraud
	case "cancelled":
		return models.OrderCancelled
	default:
		return models.OrderPending
	}
}

func (m *Migrator) importInvoices(ctx context.Context) error {
	err := m.fetchPaged(ctx, "tblinvoices", "id", func(batch []row) error {
		for _, r := range batch {
			if id, done := m.alreadyImported(ctx, "invoices", r.ID()); done {
				m.remember("invoice", r.ID(), id)
				continue
			}
			clientID := m.lookup(ctx, "client", r.Uint("userid"))
			if clientID == 0 {
				continue
			}
			currency := m.svc.Pricing.Default(ctx)

			number := r.Str("invoicenum")
			if number == "" {
				number = fmt.Sprintf("WHMCS-%d", r.ID())
			}
			// Numbers must stay unique; a collision gets the legacy id appended.
			var clash int64
			m.svc.DB.WithContext(ctx).Model(&models.Invoice{}).
				Where("number = ?", number).Count(&clash)
			if clash > 0 {
				number = fmt.Sprintf("%s-%d", number, r.ID())
			}

			status := mapInvoiceStatus(r.Str("status"))
			total := r.Money("total")
			paid := decimal.Zero
			if status == models.InvoicePaid {
				paid = total
			}

			invoice := models.Invoice{
				ClientID: clientID, Number: number, Status: status,
				InvoiceDate: r.TimeOr("date", m.svc.Now()),
				DueDate:     r.TimeOr("duedate", m.svc.Now()),
				DatePaid:    r.Time("datepaid"),
				Subtotal:    r.Money("subtotal"), CreditUsed: r.Money("credit"),
				Tax: r.Money("tax"), Tax2: r.Money("tax2"),
				TaxRate: r.Money("taxrate"), TaxRate2: r.Money("taxrate2"),
				Total: total, AmountPaid: paid,
				Currency: currency.Code, CurrencyID: currency.ID,
				PaymentMethod: r.Str("paymentmethod"),
				Notes:         r.Str("notes"), LegacyID: r.ID(),
			}
			if err := m.insert(ctx, "invoice", r.ID(), &invoice, func() uint { return invoice.ID }); err != nil {
				m.warn(fmt.Sprintf("fatura aktarılamadı (%s): %v", number, err))
				continue
			}
			m.count("invoices", 1)
		}
		return nil
	})
	if err != nil {
		return err
	}

	// Invoice lines are a separate, much larger table.
	return m.fetchPaged(ctx, "tblinvoiceitems", "id", func(batch []row) error {
		for _, r := range batch {
			invoiceID := m.lookup(ctx, "invoice", r.Uint("invoiceid"))
			if invoiceID == 0 {
				continue
			}
			if m.opts.DryRun {
				m.count("invoice_items", 1)
				continue
			}
			var count int64
			m.svc.DB.WithContext(ctx).Model(&models.InvoiceItem{}).
				Where("legacy_id = ?", r.ID()).Count(&count)
			if count > 0 {
				continue
			}

			itemType := strings.ToLower(r.Str("type"))
			relID := r.Uint("relid")
			// Line references are remapped so the paid-invoice hooks still
			// find the right service or domain.
			switch itemType {
			case "hosting":
				relID = m.lookup(ctx, "service", relID)
			case "domain", "domainrenew", "domaintransfer":
				relID = m.lookup(ctx, "domain", relID)
			case "addon":
				relID = m.lookup(ctx, "addon", relID)
			default:
				relID = 0
			}

			amount := r.Money("amount")
			item := models.InvoiceItem{
				InvoiceID: invoiceID,
				ClientID:  m.lookup(ctx, "client", r.Uint("userid")),
				Type:      itemType, RelID: relID,
				Description: r.Str("description"),
				Quantity:    1, UnitAmount: amount, Amount: amount,
				Taxed:    r.Bool("taxed"),
				LegacyID: r.ID(),
			}
			if err := m.svc.DB.WithContext(ctx).Create(&item).Error; err != nil {
				continue
			}
			m.count("invoice_items", 1)
		}
		return nil
	})
}

func mapInvoiceStatus(s string) models.InvoiceStatus {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "paid":
		return models.InvoicePaid
	case "cancelled":
		return models.InvoiceCancelled
	case "refunded":
		return models.InvoiceRefunded
	case "collections":
		return models.InvoiceCollections
	case "payment pending":
		return models.InvoicePaymentPending
	case "draft":
		return models.InvoiceDraft
	default:
		return models.InvoiceUnpaid
	}
}

func (m *Migrator) importTransactions(ctx context.Context) error {
	return m.fetchPaged(ctx, "tblaccounts", "id", func(batch []row) error {
		for _, r := range batch {
			var count int64
			m.svc.DB.WithContext(ctx).Model(&models.Transaction{}).
				Where("legacy_id = ?", r.ID()).Count(&count)
			if count > 0 {
				continue
			}
			clientID := m.lookup(ctx, "client", r.Uint("userid"))
			if clientID == 0 {
				continue
			}
			currency := m.svc.Pricing.Default(ctx)
			txn := models.Transaction{
				ClientID:  clientID,
				InvoiceID: m.lookup(ctx, "invoice", r.Uint("invoiceid")),
				Gateway:   r.Str("gateway"), TransactionID: r.Str("transid"),
				Date:        r.TimeOr("date", m.svc.Now()),
				Description: r.Str("description"),
				Amount:      r.Money("amountin"), AmountOut: r.Money("amountout"),
				Fees: r.Money("fees"), Rate: r.Money("rate"),
				Currency: currency.Code, CurrencyID: currency.ID,
				LegacyID: r.ID(),
			}
			if txn.Rate.IsZero() {
				txn.Rate = decimal.NewFromInt(1)
			}
			if m.opts.DryRun {
				m.count("transactions", 1)
				continue
			}
			if err := m.svc.DB.WithContext(ctx).Create(&txn).Error; err != nil {
				continue
			}
			m.count("transactions", 1)
		}
		return nil
	})
}

func (m *Migrator) importCredits(ctx context.Context) error {
	if !m.tableExists(ctx, "tblcredit") {
		return nil
	}
	return m.fetchPaged(ctx, "tblcredit", "id", func(batch []row) error {
		for _, r := range batch {
			var count int64
			m.svc.DB.WithContext(ctx).Model(&models.Credit{}).
				Where("legacy_id = ?", r.ID()).Count(&count)
			if count > 0 {
				continue
			}
			// WHMCS renamed this column between releases.
			legacyClient := r.Uint("clientid")
			if legacyClient == 0 {
				legacyClient = r.Uint("userid")
			}
			mapped := m.lookup(ctx, "client", legacyClient)
			if mapped == 0 {
				continue
			}
			credit := models.Credit{
				ClientID:    mapped,
				InvoiceID:   m.lookup(ctx, "invoice", r.Uint("relid")),
				Date:        r.TimeOr("date", m.svc.Now()),
				Description: r.Str("description"),
				Amount:      r.Money("amount"), LegacyID: r.ID(),
			}
			if m.opts.DryRun {
				m.count("credits", 1)
				continue
			}
			if err := m.svc.DB.WithContext(ctx).Create(&credit).Error; err != nil {
				continue
			}
			m.count("credits", 1)
		}
		return nil
	})
}

func (m *Migrator) importBillableItems(ctx context.Context) error {
	if !m.tableExists(ctx, "tblbillableitems") {
		return nil
	}
	return m.fetchPaged(ctx, "tblbillableitems", "id", func(batch []row) error {
		for _, r := range batch {
			var count int64
			m.svc.DB.WithContext(ctx).Model(&models.BillableItem{}).
				Where("legacy_id = ?", r.ID()).Count(&count)
			if count > 0 {
				continue
			}
			clientID := m.lookup(ctx, "client", r.Uint("userid"))
			if clientID == 0 {
				continue
			}
			amount := r.Money("amount")
			item := models.BillableItem{
				ClientID: clientID, Description: r.Str("description"),
				Amount: amount, Quantity: 1, UnitAmount: amount,
				Hours: r.Money("hours"), Recur: r.Int("recur"),
				RecurCycle: r.Str("recurcycle"), RecurFor: r.Int("recurfor"),
				InvoiceCount:  r.Int("invoicecount"),
				DueDate:       r.TimeOr("duedate", m.svc.Now()),
				InvoiceID:     m.lookup(ctx, "invoice", r.Uint("invoiceid")),
				InvoiceAction: r.StrOr("invoiceaction", "next_invoice"),
				LegacyID:      r.ID(),
			}
			if m.opts.DryRun {
				m.count("billable_items", 1)
				continue
			}
			if err := m.svc.DB.WithContext(ctx).Create(&item).Error; err != nil {
				continue
			}
			m.count("billable_items", 1)
		}
		return nil
	})
}

func (m *Migrator) importQuotes(ctx context.Context) error {
	if !m.tableExists(ctx, "tblquotes") {
		return nil
	}
	rows, err := m.fetch(ctx, "SELECT * FROM tblquotes ORDER BY id")
	if err != nil {
		return err
	}
	for _, r := range rows {
		if id, done := m.alreadyImported(ctx, "quotes", r.ID()); done {
			m.remember("quote", r.ID(), id)
			continue
		}
		currency := m.svc.Pricing.Default(ctx)
		quote := models.Quote{
			ClientID:     m.lookup(ctx, "client", r.Uint("userid")),
			Number:       fmt.Sprintf("TKF-%06d", r.ID()),
			Subject:      r.StrOr("subject", "Teklif"),
			Stage:        mapQuoteStage(r.Str("stage")),
			ValidUntil:   r.TimeOr("validuntil", m.svc.Now()),
			DateCreated:  r.TimeOr("datecreated", m.svc.Now()),
			DateSent:     r.Time("datesent"),
			DateAccepted: r.Time("dateaccepted"),
			Subtotal:     r.Money("subtotal"), Tax: r.Money("tax"), Tax2: r.Money("tax2"),
			Total: r.Money("total"), Currency: currency.Code, CurrencyID: currency.ID,
			Proposal: r.Str("proposal"), CustomerNotes: r.Str("customernotes"),
			AdminNotes: r.Str("adminnotes"),
			FirstName:  r.Str("firstname"), LastName: r.Str("lastname"),
			CompanyName: r.Str("companyname"), Email: r.Str("email"),
			Phone: r.Str("phonenumber"), LegacyID: r.ID(),
		}
		if err := m.insert(ctx, "quote", r.ID(), &quote, func() uint { return quote.ID }); err != nil {
			continue
		}
		m.count("quotes", 1)
	}

	if !m.tableExists(ctx, "tblquoteitems") {
		return nil
	}
	items, err := m.fetch(ctx, "SELECT * FROM tblquoteitems ORDER BY id")
	if err != nil {
		return err
	}
	for _, r := range items {
		quoteID := m.lookup(ctx, "quote", r.Uint("quoteid"))
		if quoteID == 0 {
			continue
		}
		if m.opts.DryRun {
			m.count("quote_items", 1)
			continue
		}
		var count int64
		m.svc.DB.WithContext(ctx).Model(&models.QuoteItem{}).
			Where("legacy_id = ?", r.ID()).Count(&count)
		if count > 0 {
			continue
		}
		item := models.QuoteItem{
			QuoteID: quoteID, Description: r.Str("description"),
			Quantity: maxOne(r.Int("quantity")), UnitPrice: r.Money("unitprice"),
			Discount: r.Money("discount"), Taxable: r.Bool("taxable"),
			SortOrder: r.Int("order"), LegacyID: r.ID(),
		}
		if err := m.svc.DB.WithContext(ctx).Create(&item).Error; err != nil {
			continue
		}
		m.count("quotes", 1)
	}
	return nil
}

func mapQuoteStage(s string) models.QuoteStatus {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "delivered":
		return models.QuoteDelivered
	case "on hold":
		return models.QuoteOnHold
	case "accepted":
		return models.QuoteAccepted
	case "lost":
		return models.QuoteLost
	case "dead":
		return models.QuoteDead
	default:
		return models.QuoteDraft
	}
}
