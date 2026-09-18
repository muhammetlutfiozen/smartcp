package server

import (
	"github.com/go-chi/chi/v5"

	"github.com/smartcp/smartcp/internal/handlers/admin"
	"github.com/smartcp/smartcp/internal/middleware"
)

// mountAdmin registers the staff API, gating every route behind a permission.
func mountAdmin(api chi.Router, adm *admin.Handler, authn *middleware.Authenticator) {
	api.Route("/admin", func(a chi.Router) {
		// Machine credentials are accepted alongside staff sessions, which is
		// what the mobile apps and external integrations authenticate with.
		a.Use(authn.RequireAdminOrAPI())

		a.With(middleware.RequirePermission("dashboard.view")).Get("/dashboard", adm.Dashboard)
		a.Get("/search", adm.Search)
		a.Get("/notifications", adm.Notifications)
		a.Post("/notifications/read", adm.MarkNotificationsRead)

		// Clients
		a.Group(func(g chi.Router) {
			g.Use(middleware.RequirePermission("clients.view"))
			g.Get("/clients", adm.Clients)
			g.Get("/clients/{id}", adm.Client)
			g.Get("/client-groups", adm.ClientGroups)
		})
		a.With(middleware.RequirePermission("clients.create")).Post("/clients", adm.CreateClient)
		a.With(middleware.RequirePermission("clients.edit")).Put("/clients/{id}", adm.UpdateClient)
		a.With(middleware.RequirePermission("clients.edit")).Post("/clients/{id}/notes", adm.AddNote)
		a.With(middleware.RequirePermission("clients.edit")).Delete("/clients/{id}/notes/{noteID}", adm.DeleteNote)
		a.With(middleware.RequirePermission("clients.edit")).Post("/clients/{id}/password", adm.ResetClientPassword)
		a.With(middleware.RequirePermission("clients.edit")).Post("/client-groups", adm.SaveClientGroup)
		a.With(middleware.RequirePermission("clients.delete")).Delete("/client-groups/{id}", adm.DeleteClientGroup)
		a.With(middleware.RequirePermission("clients.delete")).Delete("/clients/{id}", adm.DeleteClient)
		a.With(middleware.RequirePermission("clients.login_as")).Post("/clients/{id}/login-as", adm.LoginAs)
		a.With(middleware.RequirePermission("clients.manage_credit")).Post("/clients/{id}/credit", adm.AddCredit)

		// Services
		a.Group(func(g chi.Router) {
			g.Use(middleware.RequirePermission("services.view"))
			g.Get("/services", adm.Services)
			g.Get("/services/{id}", adm.Service)
			g.Get("/services/{id}/client-url", adm.ServiceClientURL)
			g.Get("/cancellations", adm.Cancellations)
			g.Get("/module-queue", adm.ModuleQueue)
		})
		a.With(middleware.RequirePermission("services.edit")).Post("/services", adm.SaveService)
		a.With(middleware.RequirePermission("services.delete")).Delete("/services/{id}", adm.DeleteService)
		a.With(middleware.RequirePermission("services.provision")).Post("/services/{id}/action", adm.ServiceAction)
		// Opening a customer's panel acts on their account, so it sits with the
		// provisioning permission rather than plain viewing.
		a.With(middleware.RequirePermission("services.provision")).Post("/services/{id}/login", adm.ServiceLogin)
		a.With(middleware.RequirePermission("services.provision")).Post("/cancellations/{id}", adm.ProcessCancellation)
		a.With(middleware.RequirePermission("services.provision")).Post("/module-queue/run", adm.RunModuleQueue)

		// Domains
		a.Group(func(g chi.Router) {
			g.Use(middleware.RequirePermission("domains.view"))
			g.Get("/domains", adm.Domains)
			g.Get("/domains/{id}", adm.Domain)
		})
		a.With(middleware.RequirePermission("domains.edit")).Post("/domains", adm.SaveDomain)
		a.With(middleware.RequirePermission("domains.register")).Post("/domains/{id}/action", adm.DomainAction)

		// Orders
		a.With(middleware.RequirePermission("orders.view")).Get("/orders", adm.Orders)
		a.With(middleware.RequirePermission("orders.view")).Get("/orders/{id}", adm.Order)
		a.With(middleware.RequirePermission("orders.manage")).Post("/orders/{id}/action", adm.OrderAction)

		// Billing
		a.Group(func(g chi.Router) {
			g.Use(middleware.RequirePermission("invoices.view"))
			g.Get("/invoices", adm.Invoices)
			g.Get("/invoices/{id}", adm.Invoice)
			g.Get("/transactions", adm.Transactions)
			g.Get("/billable-items", adm.BillableItems)
		})
		a.With(middleware.RequirePermission("invoices.view")).Get("/invoices/{id}/pdf", adm.InvoicePDF)
		a.With(middleware.RequirePermission("quotes.view")).Get("/quotes/{id}/pdf", adm.QuotePDF)
		a.With(middleware.RequirePermission("invoices.create")).Post("/invoices", adm.CreateInvoice)
		a.With(middleware.RequirePermission("invoices.edit")).Put("/invoices/{id}", adm.UpdateInvoice)
		a.With(middleware.RequirePermission("invoices.edit")).Post("/invoices/{id}/items", adm.SaveInvoiceItem)
		a.With(middleware.RequirePermission("invoices.edit")).Delete("/invoices/{id}/items/{itemID}", adm.DeleteInvoiceItem)
		a.With(middleware.RequirePermission("invoices.edit")).Post("/invoices/{id}/cancel", adm.CancelInvoice)
		a.With(middleware.RequirePermission("invoices.edit")).Post("/invoices/{id}/email", adm.SendInvoiceEmail)
		a.With(middleware.RequirePermission("invoices.delete")).Delete("/invoices/{id}", adm.DeleteInvoice)
		a.With(middleware.RequirePermission("invoices.capture")).Post("/invoices/{id}/payments", adm.AddInvoicePayment)
		a.With(middleware.RequirePermission("invoices.capture")).Post("/invoices/{id}/capture", adm.CaptureInvoice)
		a.With(middleware.RequirePermission("invoices.capture")).Post("/invoices/{id}/credit", adm.ApplyInvoiceCredit)
		a.With(middleware.RequirePermission("invoices.capture")).Post("/transactions", adm.SaveTransaction)
		a.With(middleware.RequirePermission("invoices.refund")).Post("/transactions/{id}/refund", adm.RefundTransaction)
		a.With(middleware.RequirePermission("invoices.edit")).Post("/billable-items", adm.SaveBillableItem)
		a.With(middleware.RequirePermission("invoices.edit")).Delete("/billable-items/{id}", adm.DeleteBillableItem)

		// Quotes
		a.With(middleware.RequirePermission("quotes.view")).Get("/quotes", adm.Quotes)
		a.With(middleware.RequirePermission("quotes.manage")).Post("/quotes", adm.SaveQuote)
		a.With(middleware.RequirePermission("quotes.manage")).Delete("/quotes/{id}", adm.DeleteQuote)

		// Catalogue
		a.Group(func(g chi.Router) {
			g.Use(middleware.RequirePermission("products.view"))
			g.Get("/products", adm.Products)
			g.Get("/products/{id}", adm.Product)
			g.Get("/product-groups", adm.ProductGroups)
			g.Get("/config-option-groups", adm.ConfigOptionGroups)
			g.Get("/addons", adm.Addons)
			g.Get("/prices", adm.Prices)
			g.Get("/tlds", adm.TLDs)
		})
		a.Group(func(g chi.Router) {
			g.Use(middleware.RequirePermission("products.manage"))
			g.Post("/products", adm.SaveProduct)
			g.Delete("/products/{id}", adm.DeleteProduct)
			g.Post("/products/{id}/prices", adm.SaveProductPrices)
			g.Post("/product-groups", adm.SaveProductGroup)
			g.Delete("/product-groups/{id}", adm.DeleteProductGroup)
			g.Post("/config-option-groups", adm.SaveConfigOptionGroup)
			g.Delete("/config-option-groups/{id}", adm.DeleteConfigOptionGroup)
			g.Post("/config-options", adm.SaveConfigOption)
			g.Delete("/config-options/{id}", adm.DeleteConfigOption)
			g.Post("/config-option-values", adm.SaveConfigOptionValue)
			g.Delete("/config-option-values/{id}", adm.DeleteConfigOptionValue)
			g.Post("/addons", adm.SaveAddon)
			g.Delete("/addons/{id}", adm.DeleteAddon)
			g.Post("/tlds", adm.SaveTLD)
			g.Delete("/tlds/{id}", adm.DeleteTLD)
			g.Post("/tlds/{id}/prices", adm.SaveTLDPrices)
			g.Post("/tlds/import-pricing", adm.ImportTLDPricing)
		})
		a.With(middleware.RequirePermission("promotions.manage")).Get("/promotions", adm.Promotions)
		a.With(middleware.RequirePermission("promotions.manage")).Post("/promotions", adm.SavePromotion)
		a.With(middleware.RequirePermission("promotions.manage")).Delete("/promotions/{id}", adm.DeletePromotion)

		// Servers
		a.Group(func(g chi.Router) {
			g.Use(middleware.RequirePermission("servers.view"))
			g.Get("/servers", adm.Servers)
			g.Get("/server-groups", adm.ServerGroups)
		})
		a.Group(func(g chi.Router) {
			g.Use(middleware.RequirePermission("servers.manage"))
			g.Post("/servers", adm.SaveServer)
			g.Delete("/servers/{id}", adm.DeleteServer)
			g.Post("/servers/{id}/test", adm.TestServer)
			g.Get("/servers/{id}/packages", adm.ServerPackages)
			// A root session into the server's own panel: managing the server,
			// not viewing it.
			g.Post("/servers/{id}/login", adm.ServerLogin)
			g.Post("/server-groups", adm.SaveServerGroup)
			g.Delete("/server-groups/{id}", adm.DeleteServerGroup)
		})

		// Support desk
		a.Group(func(g chi.Router) {
			g.Use(middleware.RequirePermission("tickets.view"))
			g.Get("/tickets", adm.Tickets)
			g.Get("/tickets/{id}", adm.Ticket)
			g.Get("/ticket-departments", adm.TicketDepartments)
			g.Get("/predefined-replies", adm.PredefinedReplies)
			g.Get("/escalation-rules", adm.EscalationRules)
		})
		a.With(middleware.RequirePermission("tickets.reply")).Post("/tickets", adm.OpenTicket)
		a.With(middleware.RequirePermission("tickets.reply")).Post("/tickets/{id}/reply", adm.ReplyTicket)
		a.With(middleware.RequirePermission("tickets.reply")).Post("/tickets/{id}/notes", adm.AddTicketNote)
		a.Group(func(g chi.Router) {
			g.Use(middleware.RequirePermission("tickets.manage"))
			g.Put("/tickets/{id}", adm.UpdateTicket)
			g.Post("/tickets/{id}/merge", adm.MergeTickets)
			g.Post("/ticket-departments", adm.SaveTicketDepartment)
			g.Delete("/ticket-departments/{id}", adm.DeleteTicketDepartment)
			g.Post("/predefined-replies", adm.SavePredefinedReply)
			g.Delete("/predefined-replies/{id}", adm.DeletePredefinedReply)
			g.Post("/escalation-rules", adm.SaveEscalationRule)
			g.Delete("/escalation-rules/{id}", adm.DeleteEscalationRule)
		})
		a.With(middleware.RequirePermission("tickets.delete")).Delete("/tickets/{id}", adm.DeleteTicket)

		// Content
		a.Group(func(g chi.Router) {
			g.Use(middleware.RequirePermission("support.content"))
			g.Get("/kb-articles", adm.KBArticles)
			g.Post("/kb-articles", adm.SaveKBArticle)
			g.Delete("/kb-articles/{id}", adm.DeleteKBArticle)
			g.Get("/kb-categories", adm.KBCategories)
			g.Post("/kb-categories", adm.SaveKBCategory)
			g.Delete("/kb-categories/{id}", adm.DeleteKBCategory)
			g.Get("/announcements", adm.Announcements)
			g.Post("/announcements", adm.SaveAnnouncement)
			g.Delete("/announcements/{id}", adm.DeleteAnnouncement)
			g.Get("/network-issues", adm.NetworkIssues)
			g.Post("/network-issues", adm.SaveNetworkIssue)
			g.Delete("/network-issues/{id}", adm.DeleteNetworkIssue)
			g.Get("/downloads", adm.Downloads)
			g.Post("/downloads", adm.SaveDownload)
			g.Delete("/downloads/{id}", adm.DeleteDownload)
		})

		// Public site content
		a.Group(func(g chi.Router) {
			g.Use(middleware.RequirePermission("support.content"))
			g.Get("/landing-blocks", adm.LandingBlocks)
			g.Post("/landing-blocks", adm.SaveLandingBlock)
			g.Delete("/landing-blocks/{id}", adm.DeleteLandingBlock)
		})

		// Affiliates
		a.With(middleware.RequirePermission("affiliates.view")).Get("/affiliates", adm.Affiliates)
		a.With(middleware.RequirePermission("affiliates.view")).Get("/withdrawals", adm.Withdrawals)
		a.With(middleware.RequirePermission("affiliates.manage")).Post("/withdrawals/{id}", adm.ProcessWithdrawal)

		// Personal workspace
		a.Get("/todos", adm.Todos)
		a.Post("/todos", adm.SaveTodo)
		a.Delete("/todos/{id}", adm.DeleteTodo)
		a.Get("/calendar", adm.CalendarEvents)
		a.Post("/calendar", adm.SaveCalendarEvent)
		a.Delete("/calendar/{id}", adm.DeleteCalendarEvent)

		// The signed-in staff member's own account. No permission gate: every
		// operator may manage their own profile, password and second factor.
		a.Get("/profile", adm.Profile)
		a.Put("/profile", adm.UpdateProfile)
		a.Post("/profile/password", adm.ChangeOwnPassword)
		a.Post("/profile/2fa/setup", adm.Setup2FA)
		a.Post("/profile/2fa/confirm", adm.Confirm2FA)
		a.Post("/profile/2fa/disable", adm.Disable2FA)
		a.Get("/profile/sessions", adm.Sessions)
		a.Delete("/profile/sessions", adm.RevokeSessions)

		// Reports
		a.With(middleware.RequirePermission("reports.view")).Get("/reports", adm.Reports)

		// Attachments: any operator may read a file a ticket carries.
		a.Post("/files", adm.UploadFile)
		a.Get("/files/{id}", adm.DownloadFile)

		// Tools
		a.With(middleware.RequirePermission("tools.export")).Get("/exports", adm.ExportDatasets)
		a.With(middleware.RequirePermission("tools.export")).Get("/exports/{dataset}", adm.Export)
		a.With(middleware.RequirePermission("tools.mass_mail")).Post("/campaigns/audience", adm.CampaignAudience)
		a.With(middleware.RequirePermission("tools.mass_mail")).Post("/campaigns/send", adm.SendCampaign)

		// Settings and modules
		a.With(middleware.RequirePermission("settings.view")).Get("/settings", adm.Settings)
		a.With(middleware.RequirePermission("settings.manage")).Put("/settings", adm.SaveSettings)
		a.With(middleware.RequirePermission("settings.view")).Get("/currencies", adm.Currencies)
		a.With(middleware.RequirePermission("settings.manage")).Post("/currencies", adm.SaveCurrency)
		a.With(middleware.RequirePermission("settings.manage")).Delete("/currencies/{id}", adm.DeleteCurrency)
		a.With(middleware.RequirePermission("settings.manage")).Post("/currencies/update-rates", adm.UpdateExchangeRates)
		a.With(middleware.RequirePermission("settings.view")).Get("/tax-rules", adm.TaxRules)
		a.With(middleware.RequirePermission("settings.manage")).Post("/tax-rules", adm.SaveTaxRule)
		a.With(middleware.RequirePermission("settings.manage")).Delete("/tax-rules/{id}", adm.DeleteTaxRule)
		a.With(middleware.RequirePermission("settings.view")).Get("/email-templates", adm.EmailTemplates)
		a.With(middleware.RequirePermission("settings.manage")).Post("/email-templates", adm.SaveEmailTemplate)
		a.With(middleware.RequirePermission("settings.manage")).Delete("/email-templates/{id}", adm.DeleteEmailTemplate)
		a.With(middleware.RequirePermission("settings.view")).Post("/email-templates/preview", adm.PreviewEmailTemplate)
		a.With(middleware.RequirePermission("settings.manage")).Post("/email-templates/test-smtp", adm.TestSMTP)
		a.With(middleware.RequirePermission("settings.view")).Get("/notification-rules", adm.NotificationRules)
		a.With(middleware.RequirePermission("settings.manage")).Post("/notification-rules", adm.SaveNotificationRule)
		a.With(middleware.RequirePermission("settings.manage")).Delete("/notification-rules/{id}", adm.DeleteNotificationRule)
		a.With(middleware.RequirePermission("settings.view")).Get("/custom-fields", adm.CustomFields)
		a.With(middleware.RequirePermission("settings.manage")).Post("/custom-fields", adm.SaveCustomField)
		a.With(middleware.RequirePermission("settings.manage")).Delete("/custom-fields/{id}", adm.DeleteCustomField)

		a.With(middleware.RequirePermission("modules.view")).Get("/modules", adm.Modules)
		a.With(middleware.RequirePermission("modules.view")).Get("/modules/whmcs-mapping", adm.WHMCSMapping)
		a.With(middleware.RequirePermission("modules.manage")).Post("/modules", adm.SaveModule)
		a.With(middleware.RequirePermission("modules.manage")).Post("/modules/test", adm.TestModule)
		a.With(middleware.RequirePermission("modules.manage")).Post("/modules/toggle", adm.ToggleModule)

		// Addon modules contribute their own screens; each action is gated by
		// the permission the addon declares on the page it belongs to.
		a.Get("/addon-pages", adm.AddonPages)
		a.Post("/addons/{module}/{action}", adm.AddonAction)

		// Staff and access control
		a.With(middleware.RequirePermission("staff.view")).Get("/staff", adm.Staff)
		a.With(middleware.RequirePermission("staff.view")).Get("/roles", adm.Roles)
		a.With(middleware.RequirePermission("staff.manage")).Post("/staff", adm.SaveStaff)
		a.With(middleware.RequirePermission("staff.manage")).Delete("/staff/{id}", adm.DeleteStaff)
		a.With(middleware.RequirePermission("staff.manage")).Post("/roles", adm.SaveRole)
		a.With(middleware.RequirePermission("staff.manage")).Delete("/roles/{id}", adm.DeleteRole)
		a.With(middleware.RequirePermission("staff.manage")).Get("/api-credentials", adm.APICredentials)
		a.With(middleware.RequirePermission("staff.manage")).Post("/api-credentials", adm.CreateAPICredential)
		a.With(middleware.RequirePermission("staff.manage")).Delete("/api-credentials/{id}", adm.RevokeAPICredential)

		// Login accounts (a user may reach several clients).
		a.With(middleware.RequirePermission("clients.view")).Get("/users", adm.Users)
		a.With(middleware.RequirePermission("clients.edit")).Post("/users/{id}/password", adm.UserPassword)
		a.With(middleware.RequirePermission("clients.edit")).Post("/users/{id}", adm.UserUpdate)
		a.With(middleware.RequirePermission("services.view")).Get("/service-addons", adm.ServiceAddons)
		a.With(middleware.RequirePermission("orders.manage")).Post("/orders", adm.CreateOrder)

		// Reports beyond the dashboard.
		a.Group(func(g chi.Router) {
			g.Use(middleware.RequirePermission("reports.view"))
			g.Get("/reports/invoice-totals", adm.InvoiceTotals)
			g.Get("/reports/daily-performance", adm.DailyPerformance)
			g.Get("/reports/income-forecast", adm.IncomeForecast)
			g.Get("/reports/annual-income", adm.AnnualIncome)
			g.Get("/reports/new-customers", adm.NewCustomers)
			g.Get("/reports/ticket-feedback", adm.TicketFeedbackReport)
			g.Get("/reports/invoice-export", adm.InvoiceExport)
		})

		// Disputes and the gateway callback log.
		a.With(middleware.RequirePermission("invoices.view")).Get("/disputes", adm.Disputes)
		a.With(middleware.RequirePermission("invoices.edit")).Post("/disputes/{id}", adm.UpdateDispute)
		a.With(middleware.RequirePermission("logs.view")).Get("/logs/gateway", adm.GatewayLogs)

		// Tools.
		a.Group(func(g chi.Router) {
			g.Use(middleware.RequirePermission("tools.export"))
			g.Get("/tools/whois", adm.Whois)
			g.Get("/tools/dns", adm.DNSLookup)
			g.Get("/tools/system-info", adm.SystemInfo)
			g.Get("/tracked-links", adm.TrackedLinks)
			g.Post("/tracked-links", adm.SaveTrackedLink)
			g.Delete("/tracked-links/{id}", adm.DeleteTrackedLink)
		})
		a.Group(func(g chi.Router) {
			g.Use(middleware.RequirePermission("settings.manage"))
			g.Get("/tools/database", adm.DatabaseStatus)
			g.Post("/tools/cleanup", adm.Cleanup)
			g.Get("/tools/backup", adm.DatabaseBackup)
			g.Get("/lists/{kind}", adm.ListEntries)
			g.Post("/lists/{kind}", adm.SaveListEntry)
			g.Delete("/lists/{kind}/{id}", adm.DeleteListEntry)
			g.Get("/ip-bans", adm.IPBans)
			g.Post("/ip-bans", adm.SaveIPBan)
			g.Delete("/ip-bans/{id}", adm.DeleteIPBan)
			g.Get("/order-statuses", adm.OrderStatuses)
			g.Post("/order-statuses", adm.SaveOrderStatus)
			g.Delete("/order-statuses/{id}", adm.DeleteOrderStatus)
		})
		a.With(middleware.RequirePermission("products.view")).Get("/bundles", adm.Bundles)
		a.With(middleware.RequirePermission("products.manage")).Post("/bundles", adm.SaveBundle)
		a.With(middleware.RequirePermission("products.manage")).Delete("/bundles/{id}", adm.DeleteBundle)

		// Logs
		a.Group(func(g chi.Router) {
			g.Use(middleware.RequirePermission("logs.view"))
			g.Get("/logs/activity", adm.ActivityLog)
			g.Get("/logs/modules", adm.ModuleLog)
			g.Get("/logs/emails", adm.EmailLog)
			g.Get("/logs/logins", adm.LoginLog)
		})
	})
}
