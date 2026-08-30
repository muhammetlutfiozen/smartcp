package whmcs

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/smartcp/smartcp/internal/auth"
	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/modules"
	"github.com/smartcp/smartcp/internal/services"
)

func (m *Migrator) importCurrencies(ctx context.Context) error {
	rows, err := m.fetch(ctx, "SELECT * FROM tblcurrencies ORDER BY id")
	if err != nil {
		return err
	}

	for _, r := range rows {
		code := strings.ToUpper(r.Str("code"))
		if code == "" {
			continue
		}
		var existing models.Currency
		err := m.svc.DB.WithContext(ctx).Where("code = ?", code).First(&existing).Error
		if err == nil {
			m.remember("currency", r.ID(), existing.ID)
			continue
		}

		currency := models.Currency{
			Code: code, Prefix: r.Str("prefix"), Suffix: r.Str("suffix"),
			Format: r.Int("format"), Rate: r.Money("rate"),
			IsDefault: r.Bool("default"), AutoUpdate: true, LegacyID: r.ID(),
		}
		if currency.Rate.IsZero() {
			currency.Rate = decimal.NewFromInt(1)
		}
		if currency.Format == 0 {
			currency.Format = 1
		}
		if err := m.insert(ctx, "currency", r.ID(), &currency, func() uint { return currency.ID }); err != nil {
			return err
		}
		m.count("currencies", 1)
	}
	m.svc.Pricing.Invalidate()
	return nil
}

func (m *Migrator) importTaxRules(ctx context.Context) error {
	rows, err := m.fetch(ctx, "SELECT * FROM tbltax ORDER BY id")
	if err != nil {
		return err
	}
	for _, r := range rows {
		var count int64
		m.svc.DB.WithContext(ctx).Model(&models.TaxRule{}).
			Where("legacy_id = ?", r.ID()).Count(&count)
		if count > 0 {
			continue
		}
		rule := models.TaxRule{
			Name: r.StrOr("name", "Vergi"), Country: strings.ToUpper(r.Str("country")),
			State: r.Str("state"), Rate: r.Money("taxrate"),
			Level: maxOne(r.Int("level")), LegacyID: r.ID(),
		}
		if err := m.insert(ctx, "tax", r.ID(), &rule, func() uint { return rule.ID }); err != nil {
			return err
		}
		m.count("tax", 1)
	}
	return nil
}

// settingMap translates WHMCS configuration keys onto Smart CP setting keys.
var settingMap = map[string]string{
	"CompanyName":             services.SetCompanyName,
	"Domain":                  "general.website_url",
	"SystemEmailsFromEmail":   "general.from_email",
	"SystemEmailsFromName":    "general.from_name",
	"CompanyAddress":          services.SetCompanyAddress,
	"logo":                    services.SetLogoURL,
	"InvoiceIncrement":        services.SetInvoiceStartNo,
	"CreateInvoiceDaysBefore": services.SetInvoiceGenDays,
	"InvoiceDueDays":          services.SetInvoiceDueDays,
	"LateFeeType":             services.SetLateFeeType,
	"LateFeeAmount":           services.SetLateFeeAmount,
	"LateFeeMinDays":          services.SetLateFeeMinDays,
	"TaxEnabled":              services.SetTaxEnabled,
	"TaxType":                 services.SetTaxType,
	"TaxL2Compound":           services.SetTaxCompound,
	"AutoSuspensionDays":      services.SetSuspendDays,
	"AutoSuspensionWarning":   services.SetSuspendWarnDays,
	"AutoTerminationDays":     services.SetTerminateDays,
	"EnableAutoUnsuspend":     services.SetAutoUnsuspend,
	"DomainSyncEnabled":       services.SetDomainSyncEnable,
	"CCProcessDaysBefore":     services.SetCCProcessDays,
	"AutoRetryPeriod":         services.SetCCRetryDays,
	"AutoAcceptOrders":        services.SetOrderAutoAccept,
	"FraudProtection":         services.SetFraudModule,
	"SupportTicketMask":       services.SetTicketPrefix,
	"CloseInactiveTickets":    services.SetTicketAutoClose,
	"AffiliateEnabled":        services.SetAffiliateEnabled,
	"AffiliatePayAmount":      services.SetAffiliateCommission,
	"AffiliatePayoutAmount":   services.SetAffiliatePayoutMin,
	"AffiliateDelayPeriod":    services.SetAffiliateDelayDays,
	"DisableRegistration":     services.SetClientRegOpen,
	"EmailVerification":       services.SetClientEmailVerify,
	"TermsOfServiceURL":       services.SetClientTOSURL,
}

func (m *Migrator) importSettings(ctx context.Context) error {
	rows, err := m.fetch(ctx, "SELECT setting, value FROM tblconfiguration")
	if err != nil {
		return err
	}
	for _, r := range rows {
		source := r.Str("setting")
		target, mapped := settingMap[source]
		if !mapped {
			continue
		}
		value := r.Str("value")

		// A few flags invert between the two systems.
		if source == "DisableRegistration" {
			value = strconv.FormatBool(!r.Bool("value"))
		}
		if m.opts.DryRun {
			m.count("settings", 1)
			continue
		}
		if err := m.svc.Settings.Set(ctx, target, value); err != nil {
			m.warn("ayar aktarılamadı: " + source)
			continue
		}
		m.count("settings", 1)
	}
	m.svc.Settings.Invalidate()
	return nil
}

func (m *Migrator) importAdmins(ctx context.Context) error {
	// Roles first: admins reference them.
	if m.tableExists(ctx, "tbladminroles") {
		roles, err := m.fetch(ctx, "SELECT * FROM tbladminroles ORDER BY id")
		if err != nil {
			return err
		}
		for _, r := range roles {
			if id, done := m.alreadyImported(ctx, "admin_roles", r.ID()); done {
				m.remember("admin_role", r.ID(), id)
				continue
			}
			role := models.AdminRole{
				Name:        r.StrOr("name", "Aktarılan Rol"),
				Description: "WHMCS'den aktarıldı",
				// WHMCS permission names differ, so an imported role starts
				// read-only and the operator grants what it actually needs.
				Permissions: models.StringList(auth.ReadOnlyPermissions()),
				LegacyID:    r.ID(),
			}
			if strings.Contains(strings.ToLower(role.Name), "full") ||
				strings.Contains(strings.ToLower(role.Name), "admin") {
				role.IsSuper = true
			}
			if err := m.insert(ctx, "admin_role", r.ID(), &role, func() uint { return role.ID }); err != nil {
				return err
			}
			m.count("admins", 1)
		}
	}

	admins, err := m.fetch(ctx, "SELECT * FROM tbladmins ORDER BY id")
	if err != nil {
		return err
	}

	var fallbackRole models.AdminRole
	m.svc.DB.WithContext(ctx).Where("is_super = ?", true).First(&fallbackRole)

	for _, r := range admins {
		if id, done := m.alreadyImported(ctx, "admins", r.ID()); done {
			m.remember("admin", r.ID(), id)
			continue
		}
		username := r.Str("username")
		email := strings.ToLower(r.Str("email"))
		if username == "" || email == "" {
			continue
		}

		roleID := m.lookup(ctx, "admin_role", r.Uint("roleid"))
		if roleID == 0 {
			roleID = fallbackRole.ID
		}

		admin := models.Admin{
			RoleID: roleID, Username: username, Email: email,
			FirstName: r.Str("firstname"), LastName: r.Str("lastname"),
			// WHMCS bcrypt hashes verify unchanged, so staff keep their password.
			PasswordHash: r.Str("password"),
			Signature:    r.Str("signature"), Notes: r.Str("notes"),
			Active:              !r.Bool("disabled"),
			Departments:         models.StringList(r.List("supportdepts")),
			Language:            r.StrOr("language", "tr"),
			Timezone:            m.svc.Cfg.App.Timezone,
			TicketNotifications: true,
			LegacyID:            r.ID(),
		}
		if err := m.insert(ctx, "admin", r.ID(), &admin, func() uint { return admin.ID }); err != nil {
			m.warn(fmt.Sprintf("yönetici aktarılamadı (%s): %v", username, err))
			continue
		}
		m.count("admins", 1)
	}
	return nil
}

func (m *Migrator) importClientGroups(ctx context.Context) error {
	if !m.tableExists(ctx, "tblclientgroups") {
		return nil
	}
	rows, err := m.fetch(ctx, "SELECT * FROM tblclientgroups ORDER BY id")
	if err != nil {
		return err
	}
	for _, r := range rows {
		if id, done := m.alreadyImported(ctx, "client_groups", r.ID()); done {
			m.remember("client_group", r.ID(), id)
			continue
		}
		group := models.ClientGroup{
			Name:              r.First("groupname", "name"),
			Colour:            r.StrOr("groupcolour", "#2563EB"),
			DiscountPercent:   r.Money("discountpercent"),
			SuspendedDiscount: r.Bool("susptermexempt"),
			SeparateInvoices:  r.Bool("separateinvoices"),
			LegacyID:          r.ID(),
		}
		if group.Name == "" {
			continue
		}
		if err := m.insert(ctx, "client_group", r.ID(), &group, func() uint { return group.ID }); err != nil {
			return err
		}
		m.count("client_groups", 1)
	}
	return nil
}

func (m *Migrator) importClients(ctx context.Context) error {
	// WHMCS 7.2+ separates logins into tblusers; older versions keep the
	// password on the client row.
	hasUsers := m.tableExists(ctx, "tblusers")
	userByClient := map[uint]row{}
	if hasUsers {
		links, err := m.fetch(ctx,
			`SELECT uc.client_id, u.* FROM tblusers_clients uc
			 JOIN tblusers u ON u.id = uc.auth_user_id
			 WHERE uc.owner = 1`)
		if err == nil {
			for _, link := range links {
				userByClient[link.Uint("client_id")] = link
			}
		}
	}

	return m.fetchPaged(ctx, "tblclients", "id", func(batch []row) error {
		for _, r := range batch {
			if id, done := m.alreadyImported(ctx, "clients", r.ID()); done {
				m.remember("client", r.ID(), id)
				continue
			}
			email := strings.ToLower(r.Str("email"))
			if email == "" {
				m.warn(fmt.Sprintf("müşteri %d e-postasız, atlandı", r.ID()))
				continue
			}

			// Build the login. A duplicate address means two WHMCS clients
			// shared one e-mail, which Smart CP models as one login.
			var user models.User
			existingUser := m.svc.DB.WithContext(ctx).Where("email = ?", email).First(&user).Error == nil
			if !existingUser {
				passwordHash := r.Str("password")
				firstName, lastName := r.Str("firstname"), r.Str("lastname")
				if source, ok := userByClient[r.ID()]; ok {
					passwordHash = source.Str("password")
					firstName = source.StrOr("firstname", firstName)
					lastName = source.StrOr("lastname", lastName)
				}
				if passwordHash == "" {
					// No usable hash: force a reset rather than lock the user out.
					passwordHash = "!"
				}
				user = models.User{
					Email: email, FirstName: firstName, LastName: lastName,
					PasswordHash: passwordHash, Language: r.StrOr("language", "tr"),
					EmailVerified: true, LegacyID: r.ID(),
					LastLoginAt: r.Time("lastlogin"),
				}
				if !m.opts.DryRun {
					if err := m.svc.DB.WithContext(ctx).Create(&user).Error; err != nil {
						m.warn(fmt.Sprintf("kullanıcı oluşturulamadı (%s): %v", email, err))
						continue
					}
				}
			}

			currencyID := m.lookup(ctx, "currency", r.Uint("currency"))
			currency := m.svc.Pricing.ByID(ctx, currencyID)

			status := models.ClientActive
			switch strings.ToLower(r.Str("status")) {
			case "inactive":
				status = models.ClientInactive
			case "closed":
				status = models.ClientClosed
			}

			var groupID *uint
			if legacy := r.Uint("groupid"); legacy > 0 {
				if mapped := m.lookup(ctx, "client_group", legacy); mapped > 0 {
					groupID = &mapped
				}
			}

			client := models.Client{
				UserID:       user.ID,
				ClientNumber: fmt.Sprintf("M%06d", r.ID()),
				FirstName:    r.Str("firstname"), LastName: r.Str("lastname"),
				CompanyName: r.Str("companyname"), Email: email,
				Address1: r.Str("address1"), Address2: r.Str("address2"),
				City: r.Str("city"), State: r.Str("state"),
				PostCode: r.Str("postcode"), Country: strings.ToUpper(r.Str("country")),
				PhoneNumber: r.Str("phonenumber"),
				TaxID:       r.First("tax_id", "taxid", "vatnumber"),
				IsCompany:   r.Str("companyname") != "",
				Currency:    currency.Code, CurrencyID: currency.ID,
				Credit: r.Money("credit"), Status: status, GroupID: groupID,
				Notes: r.Str("notes"), Language: r.StrOr("language", "tr"),
				LateFeeExempt:      r.Bool("latefeeoveride"),
				OverrideDueNotices: r.Bool("overideduenotices"),
				SeparateInvoices:   r.Bool("separateinvoices"),
				DisableAutoCC:      r.Bool("disableautocc"),
				TaxExempt:          r.Bool("taxexempt"),
				MarketingOptIn:     r.Bool("marketing_emails_opt_in"),
				LastLoginAt:        r.Time("lastlogin"),
				IPAddress:          r.Str("ip"),
				LegacyID:           r.ID(),
			}
			if !m.opts.DryRun {
				if err := m.svc.DB.WithContext(ctx).Create(&client).Error; err != nil {
					m.warn(fmt.Sprintf("müşteri aktarılamadı (%s): %v", email, err))
					continue
				}
				m.remember("client", r.ID(), client.ID)
				m.remember("user", r.ID(), user.ID)
			}
			m.count("clients", 1)
		}
		return nil
	})
}

func (m *Migrator) importContacts(ctx context.Context) error {
	if !m.tableExists(ctx, "tblcontacts") {
		return nil
	}
	return m.fetchPaged(ctx, "tblcontacts", "id", func(batch []row) error {
		for _, r := range batch {
			if _, done := m.alreadyImported(ctx, "contacts", r.ID()); done {
				continue
			}
			clientID := m.lookup(ctx, "client", r.Uint("userid"))
			if clientID == 0 {
				continue
			}
			contact := models.Contact{
				ClientID:  clientID,
				FirstName: r.Str("firstname"), LastName: r.Str("lastname"),
				CompanyName: r.Str("companyname"), Email: strings.ToLower(r.Str("email")),
				Address1: r.Str("address1"), Address2: r.Str("address2"),
				City: r.Str("city"), State: r.Str("state"), PostCode: r.Str("postcode"),
				Country: strings.ToUpper(r.Str("country")), PhoneNumber: r.Str("phonenumber"),
				Type:         "general",
				EmailGeneral: r.Bool("generalemails"), EmailInvoice: r.Bool("invoiceemails"),
				EmailSupport: r.Bool("supportemails"), EmailProduct: r.Bool("productemails"),
				EmailDomain: r.Bool("domainemails"), EmailAffiliate: r.Bool("affiliateemails"),
				LegacyID: r.ID(),
			}
			if err := m.insert(ctx, "contact", r.ID(), &contact, func() uint { return contact.ID }); err != nil {
				continue
			}
			m.count("contacts", 1)
		}
		return nil
	})
}

func (m *Migrator) importServers(ctx context.Context) error {
	// Groups first so membership can be linked.
	groupIDs := map[uint]uint{}
	if m.tableExists(ctx, "tblservergroups") {
		groups, err := m.fetch(ctx, "SELECT * FROM tblservergroups ORDER BY id")
		if err == nil {
			for _, r := range groups {
				group := models.ServerGroup{
					Name:     r.StrOr("name", "Grup "+strconv.Itoa(int(r.ID()))),
					FillType: mapFillType(r.Int("filltype")),
					LegacyID: r.ID(),
				}
				var existing models.ServerGroup
				if err := m.svc.DB.WithContext(ctx).
					Where("legacy_id = ?", r.ID()).First(&existing).Error; err == nil {
					groupIDs[r.ID()] = existing.ID
					continue
				}
				if !m.opts.DryRun {
					if err := m.svc.DB.WithContext(ctx).Create(&group).Error; err == nil {
						groupIDs[r.ID()] = group.ID
					}
				}
				m.count("servers", 1)
			}
		}
	}

	servers, err := m.fetch(ctx, "SELECT * FROM tblservers ORDER BY id")
	if err != nil {
		return err
	}
	for _, r := range servers {
		if id, done := m.alreadyImported(ctx, "servers", r.ID()); done {
			m.remember("server", r.ID(), id)
			continue
		}

		// The WHMCS module name is remapped onto the Smart CP module.
		legacyModule := strings.ToLower(r.First("type", "module"))
		module, ok := m.svc.Registry.ResolveWHMCS(modules.KindServer, legacyModule)
		if !ok {
			module = "manual"
			m.warn(fmt.Sprintf("sunucu %s: %q modülünün karşılığı yok, 'manual' atandı",
				r.Str("name"), legacyModule))
		}

		// WHMCS encrypts credentials with cc_encryption_hash. Re-encrypting
		// them requires that key; without it the operator re-enters them.
		password, accessHash := "", ""
		if m.opts.CCHash != "" {
			password = decryptWHMCS(r.Str("password"), m.opts.CCHash)
			accessHash = decryptWHMCS(r.Str("accesshash"), m.opts.CCHash)
		}
		if password == "" && accessHash == "" {
			m.warn(fmt.Sprintf("sunucu %s: kimlik bilgileri çözülemedi, yeniden girilmeli", r.Str("name")))
		}

		encPassword, _ := m.svc.Cipher.Encrypt(password)
		encHash, _ := m.svc.Cipher.Encrypt(accessHash)

		server := models.Server{
			Name: r.StrOr("name", r.Str("hostname")), Hostname: r.Str("hostname"),
			IPAddress: r.Str("ipaddress"), AssignedIPs: r.Str("assignedips"),
			MonthlyCost: r.Money("monthlycost"), NOC: r.Str("noc"),
			StatusURL: r.Str("statusaddress"), Module: module,
			Username: r.Str("username"), PasswordEnc: encPassword, AccessHash: encHash,
			Port: r.Int("port"), Secure: r.Bool("secure"),
			Active: r.Bool("active"), Disabled: r.Bool("disabled"),
			MaxAccounts: r.Int("maxaccounts"),
			NS1:         r.First("nameserver1", "ns1"), NS2: r.First("nameserver2", "ns2"),
			NS3: r.First("nameserver3", "ns3"), NS4: r.First("nameserver4", "ns4"),
			LegacyID: r.ID(),
		}
		if err := m.insert(ctx, "server", r.ID(), &server, func() uint { return server.ID }); err != nil {
			m.warn(fmt.Sprintf("sunucu aktarılamadı (%s): %v", server.Name, err))
			continue
		}
		m.count("servers", 1)

		// Link the server into its groups.
		if !m.opts.DryRun && m.tableExists(ctx, "tblservergroupsrel") {
			links, lErr := m.fetch(ctx,
				"SELECT groupid FROM tblservergroupsrel WHERE serverid = ?", r.ID())
			if lErr == nil {
				for _, link := range links {
					if newGroupID, found := groupIDs[link.Uint("groupid")]; found {
						m.svc.DB.WithContext(ctx).Exec(
							"INSERT INTO server_group_members (server_group_id, server_id) VALUES (?, ?)",
							newGroupID, server.ID)
					}
				}
			}
		}
	}
	return nil
}

func mapFillType(v int) string {
	switch v {
	case 2:
		return "next_until_full"
	case 3:
		return "random"
	default:
		return "least_full"
	}
}

func maxOne(v int) int {
	if v < 1 {
		return 1
	}
	return v
}

// nowPtr returns a pointer to the current time, for fields WHMCS leaves blank.
func nowPtr() *time.Time {
	t := time.Now()
	return &t
}
