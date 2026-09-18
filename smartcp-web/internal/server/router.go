// Package server wires the HTTP router: middleware, route table and the
// embedded front end.
package server

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"

	"github.com/smartcp/smartcp/internal/config"
	"github.com/smartcp/smartcp/internal/handlers/admin"
	"github.com/smartcp/smartcp/internal/handlers/client"
	"github.com/smartcp/smartcp/internal/handlers/public"
	"github.com/smartcp/smartcp/internal/middleware"
	"github.com/smartcp/smartcp/internal/services"
	"github.com/smartcp/smartcp/internal/tasks"
)

// Router builds the complete HTTP handler.
func Router(svc *services.Container, cfg *config.Config, scheduler *tasks.Scheduler) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(chimw.RealIP)
	r.Use(middleware.Recover(svc.Log))
	r.Use(middleware.Logger(svc.Log))
	r.Use(middleware.SecurityHeaders)
	r.Use(chimw.Compress(5))
	r.Use(middleware.Timeout(90 * time.Second))
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   cfg.HTTP.CORSOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-Request-ID", "X-Cron-Key"},
		ExposedHeaders:   []string{"X-Request-ID", "X-RateLimit-Remaining"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	authn := middleware.NewAuthenticator(svc, cfg)
	loginLimiter := middleware.NewRateLimiter(cfg.HTTP.RateLimit, time.Minute, cfg.HTTP.TrustedProxies)
	strictLimiter := middleware.NewRateLimiter(10, time.Minute, cfg.HTTP.TrustedProxies)

	pub := public.New(svc, cfg)
	cli := client.New(svc, cfg)
	adm := admin.New(svc, cfg)

	r.Route("/api/v1", func(api chi.Router) {
		api.Get("/health", pub.Health)
		api.Get("/bootstrap", pub.Bootstrap)

		// Licensed software checks its key here. It is rate limited because the
		// key is the only credential the caller presents.
		api.With(loginLimiter.Middleware).Post("/license/check", pub.LicenseCheck)

		mountAuth(api, pub, loginLimiter, strictLimiter)
		mountPublic(api, pub, authn)
		mountWebhooks(api, pub)
		mountClient(api, cli, pub, authn)
		mountAdmin(api, adm, authn)
		mountCron(api, svc, cfg, scheduler)
	})

	// Short tracked links live outside /api so they read well in a campaign.
	r.Get("/go/{slug}", pub.TrackedRedirect)

	// The compiled front end is served from the same origin as the API.
	mountFrontend(r, cfg)
	return r
}

func mountAuth(api chi.Router, pub *public.Handler, loginLimiter, strictLimiter *middleware.RateLimiter) {
	api.Route("/auth", func(a chi.Router) {
		a.Use(loginLimiter.Middleware)
		a.Post("/login", pub.ClientLogin)
		a.Post("/admin/login", pub.AdminLogin)
		a.Post("/refresh", pub.Refresh)
		a.Post("/logout", pub.Logout)
		a.Post("/verify-email", pub.VerifyEmail)

		a.Group(func(s chi.Router) {
			// Registration and password reset are the abuse-prone endpoints,
			// so they carry a tighter budget than ordinary logins.
			s.Use(strictLimiter.Middleware)
			s.Post("/register", pub.Register)
			s.Post("/forgot-password", pub.ForgotPassword)
			s.Post("/reset-password", pub.ResetPassword)
		})
	})
}

func mountPublic(api chi.Router, pub *public.Handler, authn *middleware.Authenticator) {
	api.Group(func(p chi.Router) {
		// An optional session lets these endpoints return client-specific data
		// without ever requiring authentication.
		p.Use(authn.Optional())

		p.Get("/me", pub.Me)
		p.Put("/me/language", pub.SetLanguage)
		p.Get("/site/landing", pub.Landing)
		p.Get("/store/catalogue", pub.Catalogue)
		p.Get("/store/products/{id}", pub.Product)
		p.Get("/store/gateways", pub.Gateways)
		p.Post("/store/cart/preview", pub.CartPreview)
		p.Get("/domains/search", pub.DomainSearch)
		p.Get("/domains/tlds", pub.TLDs)
		p.Get("/support/departments", pub.TicketDepartments)
		p.Get("/support/knowledgebase", pub.Knowledgebase)
		p.Get("/support/knowledgebase/categories", pub.KBCategories)
		p.Get("/support/knowledgebase/{slug}", pub.KBArticle)
		p.Post("/support/knowledgebase/{id}/rate", pub.RateArticle)
		p.Get("/support/announcements", pub.Announcements)
		p.Get("/support/network-status", pub.NetworkStatus)
		p.Get("/support/downloads", pub.Downloads)
		p.Get("/affiliate/track", pub.TrackReferral)
	})
}

func mountWebhooks(api chi.Router, pub *public.Handler) {
	// Webhooks authenticate through the gateway's own signature scheme, so
	// they must not sit behind the bearer token middleware.
	api.Route("/webhooks", func(wh chi.Router) {
		wh.HandleFunc("/gateway/{gateway}", pub.GatewayWebhook)
	})
}

func mountClient(api chi.Router, cli *client.Handler, pub *public.Handler, authn *middleware.Authenticator) {
	api.Route("/client", func(c chi.Router) {
		c.Use(authn.RequireClient())

		c.Get("/dashboard", cli.Dashboard)
		c.Get("/profile", cli.Profile)
		c.Put("/profile", cli.UpdateProfile)
		c.Post("/profile/password", cli.ChangePassword)
		c.Get("/profile/security-question", cli.SecurityQuestions)
		c.Post("/profile/security-question", cli.SetSecurityQuestion)
		c.Post("/profile/2fa/setup", cli.Setup2FA)
		c.Post("/profile/2fa/confirm", cli.Confirm2FA)
		c.Post("/profile/2fa/disable", cli.Disable2FA)
		c.Get("/notifications", cli.Notifications)
		c.Post("/notifications/read", cli.MarkNotificationsRead)
		c.Get("/emails", cli.Emails)

		c.Get("/contacts", cli.Contacts)
		c.Post("/contacts", cli.CreateContact)
		c.Put("/contacts/{id}", cli.UpdateContact)
		c.Delete("/contacts/{id}", cli.DeleteContact)

		c.Get("/services", cli.Services)
		c.Get("/services/{id}", cli.Service)
		c.Get("/services/{id}/usage", cli.UsageHistory)
		c.Get("/services/{id}/upgrades", cli.UpgradeOptions)
		c.Post("/services/{id}/login", cli.ServiceLogin)
		c.Post("/services/{id}/power", cli.ServicePower)
		c.Post("/services/{id}/console", cli.ServiceConsole)
		c.Post("/services/{id}/password", cli.ServicePassword)
		c.Post("/services/{id}/cancel", cli.RequestCancellation)
		c.Post("/services/{id}/upgrade/quote", cli.QuoteUpgrade)
		c.Post("/services/{id}/upgrade", cli.ApplyUpgrade)
		c.Get("/services/{id}/addons", cli.ServiceAddons)
		c.Post("/services/{id}/addons", cli.PurchaseAddon)
		c.Delete("/addons/{addonID}", cli.CancelAddon)

		c.Get("/domains", cli.Domains)
		c.Get("/domains/{id}", cli.Domain)
		c.Get("/domains/{id}/nameservers", cli.DomainNameservers)
		c.Put("/domains/{id}/nameservers", cli.SaveDomainNameservers)
		c.Get("/domains/{id}/dns", cli.DomainDNS)
		c.Put("/domains/{id}/dns", cli.SaveDomainDNS)
		c.Get("/domains/{id}/contacts", cli.DomainContacts)
		c.Put("/domains/{id}/contacts", cli.SaveDomainContacts)
		c.Post("/domains/{id}/epp", cli.DomainEPP)
		c.Post("/domains/{id}/lock", cli.DomainLock)
		c.Post("/domains/{id}/auto-renew", cli.DomainAutoRenew)
		c.Get("/domains/{id}/email-forwards", cli.DomainEmailForwards)
		c.Put("/domains/{id}/email-forwards", cli.SaveDomainEmailForwards)
		c.Post("/domains/{id}/child-nameservers", cli.DomainChildNameserver)

		c.Get("/invoices", cli.Invoices)
		c.Get("/invoices/{id}", cli.Invoice)
		c.Post("/invoices/{id}/pay", cli.PayInvoice)
		c.Post("/invoices/{id}/pay-credit", cli.PayInvoiceWithCredit)
		c.Get("/transactions", cli.Transactions)
		c.Get("/credits", cli.Credits)
		c.Get("/invoices/{id}/pdf", cli.InvoicePDF)
		c.Get("/quotes", cli.Quotes)
		c.Get("/quotes/{id}/pdf", cli.QuotePDF)
		c.Post("/quotes/{id}/accept", cli.AcceptQuote)

		c.Get("/paymethods", cli.PayMethods)
		c.Post("/paymethods", cli.AddPayMethod)
		c.Delete("/paymethods/{id}", cli.DeletePayMethod)

		c.Get("/orders", cli.Orders)
		c.Post("/orders", cli.Checkout)
		c.Get("/bundles", cli.Bundles)
		c.Post("/bundles/order", cli.OrderBundle)

		c.Get("/tickets", cli.Tickets)
		c.Post("/tickets", cli.OpenTicket)
		c.Get("/tickets/{id}", cli.Ticket)
		c.Post("/tickets/{id}/reply", cli.ReplyTicket)
		c.Post("/tickets/{id}/close", cli.CloseTicket)
		c.Post("/tickets/{id}/rate", cli.RateTicket)

		c.Get("/custom-fields", cli.CustomFields)
		c.Put("/custom-fields", cli.SaveCustomFields)

		c.Post("/files", cli.UploadFile)
		c.Get("/files/{id}", cli.DownloadFile)
		c.Get("/downloads", cli.Downloads)
		c.Get("/downloads/{id}", cli.DownloadItem)

		c.Get("/affiliate", cli.Affiliate)
		c.Post("/affiliate/activate", cli.ActivateAffiliate)
		c.Post("/affiliate/withdraw", cli.RequestWithdrawal)
	})
}
