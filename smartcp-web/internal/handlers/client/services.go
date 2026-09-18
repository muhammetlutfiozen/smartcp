package client

import (
	"net/http"
	"time"

	"github.com/smartcp/smartcp/internal/handlers"
	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/modules"
)

// owns verifies that a record belongs to the signed-in client.
func (h *Handler) owns(r *http.Request, table string, id uint) (uint, error) {
	clientID, err := handlers.ClientID(r)
	if err != nil {
		return 0, err
	}
	var count int64
	if err := h.svc.DB.WithContext(r.Context()).Table(table).
		Where("id = ? AND client_id = ?", id, clientID).Count(&count).Error; err != nil {
		return 0, httpx.FromDB(err)
	}
	if count == 0 {
		return 0, httpx.NotFound("Kayıt bulunamadı")
	}
	return clientID, nil
}

// Services lists the client's provisioned products.
func (h *Handler) Services(w http.ResponseWriter, r *http.Request) {
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	page := httpx.ParsePage(r)

	q := h.svc.DB.WithContext(r.Context()).Model(&models.Service{}).Where("client_id = ?", clientID)
	if status := page.Filter("status"); status != "" {
		q = q.Where("status = ?", status)
	}
	if page.Search != "" {
		q = q.Where("domain LIKE ?", httpx.LikeTerm(page.Search))
	}

	var total int64
	q.Count(&total)

	var out []models.Service
	if err := q.Preload("Product").Preload("Product.Group").
		Order(page.OrderBy("id", "domain", "next_due_date", "status")).
		Limit(page.Limit()).Offset(page.Offset()).Find(&out).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.List(w, out, httpx.NewMeta(page, total))
}

// Service returns one service with its options and addons.
func (h *Handler) Service(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	clientID, err := h.owns(r, "services", id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}

	var svc models.Service
	if err := h.svc.DB.WithContext(r.Context()).
		Preload("Product").Preload("Product.Group").
		Preload("Options").Preload("Options.Option").Preload("Options.Value").
		Preload("Addons").
		Where("id = ? AND client_id = ?", id, clientID).First(&svc).Error; err != nil {
		httpx.Error(w, r, httpx.NotFound("Hizmet bulunamadı"))
		return
	}

	// The panel capabilities drive which action buttons the UI renders.
	capabilities := []string{}
	if svc.Product != nil && svc.Product.ModuleName != "" {
		if mod, mErr := h.svc.Registry.Server(svc.Product.ModuleName); mErr == nil {
			capabilities = mod.Meta().Capabilities
		}
	}

	var invoices []models.Invoice
	h.svc.DB.WithContext(r.Context()).
		Joins("JOIN invoice_items ON invoice_items.invoice_id = invoices.id").
		Where("invoice_items.type = ? AND invoice_items.rel_id = ?", "hosting", svc.ID).
		Order("invoices.invoice_date desc").Limit(10).Find(&invoices)

	httpx.OK(w, map[string]any{
		"service":      svc,
		"capabilities": capabilities,
		"invoices":     invoices,
	})
}

// ServiceLogin returns a single sign-on link into the remote panel.
func (h *Handler) ServiceLogin(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if _, err := h.owns(r, "services", id); err != nil {
		httpx.Error(w, r, err)
		return
	}
	link, err := h.svc.Provisioning.LoginLink(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, map[string]string{"url": link})
}

// ServicePower runs a power action on a virtual server.
func (h *Handler) ServicePower(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if _, err := h.owns(r, "services", id); err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		Action string `json:"action" validate:"required,oneof=boot start shutdown stop reboot restart"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.Provisioning.Power(r.Context(), id, req.Action); err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Message(w, "İşlem sunucuya iletildi")
}

// ServiceConsole returns a console link for a virtual server.
func (h *Handler) ServiceConsole(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if _, err := h.owns(r, "services", id); err != nil {
		httpx.Error(w, r, err)
		return
	}
	url, err := h.svc.Provisioning.ConsoleURL(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, map[string]string{"url": url})
}

// ServicePassword resets the panel password for a service.
func (h *Handler) ServicePassword(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if _, err := h.owns(r, "services", id); err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		Password string `json:"password" validate:"omitempty,min=10,max=64"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.Provisioning.ChangePassword(r.Context(), id, req.Password); err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Message(w, "Hizmet şifresi güncellendi")
}

// RequestCancellation files a cancellation request for a service.
func (h *Handler) RequestCancellation(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	clientID, err := h.owns(r, "services", id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		Reason string `json:"reason" validate:"required,max=2000"`
		Type   string `json:"type" validate:"required,oneof=immediate end_of_billing"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}

	var existing int64
	h.svc.DB.WithContext(r.Context()).Model(&models.CancellationRequest{}).
		Where("service_id = ? AND status = ?", id, "pending").Count(&existing)
	if existing > 0 {
		httpx.Error(w, r, httpx.Conflict("Bu hizmet için bekleyen bir iptal talebi zaten var"))
		return
	}

	cancellation := models.CancellationRequest{
		ClientID: clientID, ServiceID: id,
		Reason: req.Reason, Type: req.Type, Status: "pending",
	}
	if err := h.svc.DB.WithContext(r.Context()).Create(&cancellation).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}

	h.svc.Notify.Dispatch(r.Context(), "service.cancellation_requested", modules.Notification{
		Title:   "İptal talebi alındı",
		Message: req.Reason,
		Level:   modules.LevelWarning,
	})
	h.svc.Activity.Recordf(r.Context(), "service.cancel_request", "service", id,
		"İptal talebi oluşturuldu (%s)", req.Type)
	httpx.Created(w, cancellation)
}

// Domains lists the client's domain names.
func (h *Handler) Domains(w http.ResponseWriter, r *http.Request) {
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	page := httpx.ParsePage(r)
	domains, total, err := h.svc.Domains.List(r.Context(), page, clientID)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.List(w, domains, httpx.NewMeta(page, total))
}

// Domain returns one domain with its registrar state.
func (h *Handler) Domain(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if _, err := h.owns(r, "domains", id); err != nil {
		httpx.Error(w, r, err)
		return
	}
	domain, err := h.svc.Domains.Get(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}

	capabilities := []string{}
	if mod, mErr := h.svc.Registry.Registrar(domain.Registrar); mErr == nil {
		capabilities = mod.Meta().Capabilities
	}
	httpx.OK(w, map[string]any{"domain": domain, "capabilities": capabilities})
}

// DomainNameservers reads the delegated nameservers.
func (h *Handler) DomainNameservers(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if _, err := h.owns(r, "domains", id); err != nil {
		httpx.Error(w, r, err)
		return
	}
	ns, err := h.svc.Domains.Nameservers(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, map[string]any{"nameservers": ns})
}

// SaveDomainNameservers delegates a domain to a new nameserver set.
func (h *Handler) SaveDomainNameservers(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if _, err := h.owns(r, "domains", id); err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		Nameservers []string `json:"nameservers" validate:"required,min=2,max=5,dive,required,hostname"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.Domains.SaveNameservers(r.Context(), id, req.Nameservers); err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Message(w, "İsim sunucuları güncellendi")
}

// DomainDNS reads the DNS zone.
func (h *Handler) DomainDNS(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if _, err := h.owns(r, "domains", id); err != nil {
		httpx.Error(w, r, err)
		return
	}
	records, err := h.svc.Domains.DNSRecords(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, records)
}

// SaveDomainDNS replaces the DNS zone.
func (h *Handler) SaveDomainDNS(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if _, err := h.owns(r, "domains", id); err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		Records []modules.DNSEntry `json:"records" validate:"required,dive"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.Domains.SaveDNSRecords(r.Context(), id, req.Records); err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Message(w, "DNS kayıtları güncellendi")
}

// DomainEPP retrieves the transfer authorisation code.
func (h *Handler) DomainEPP(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if _, err := h.owns(r, "domains", id); err != nil {
		httpx.Error(w, r, err)
		return
	}
	code, err := h.svc.Domains.EPPCode(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, map[string]string{"epp_code": code})
}

// DomainLock toggles the registrar transfer lock.
func (h *Handler) DomainLock(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if _, err := h.owns(r, "domains", id); err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		Locked bool `json:"locked"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.Domains.SetLock(r.Context(), id, req.Locked); err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Message(w, "Kayıt kilidi güncellendi")
}

// DomainAutoRenew toggles automatic renewal.
func (h *Handler) DomainAutoRenew(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	clientID, err := h.owns(r, "domains", id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		AutoRenew bool `json:"auto_renew"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.DB.WithContext(r.Context()).Model(&models.Domain{}).
		Where("id = ? AND client_id = ?", id, clientID).
		Updates(map[string]any{"auto_renew": req.AutoRenew, "do_not_renew": !req.AutoRenew}).
		Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.Message(w, "Otomatik yenileme tercihi güncellendi")
}

// DomainContacts reads the registrar WHOIS contacts.
func (h *Handler) DomainContacts(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if _, err := h.owns(r, "domains", id); err != nil {
		httpx.Error(w, r, err)
		return
	}
	contacts, err := h.svc.Domains.Contacts(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, contacts)
}

// SaveDomainContacts writes the registrar WHOIS contacts.
func (h *Handler) SaveDomainContacts(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if _, err := h.owns(r, "domains", id); err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req modules.ContactSet
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.Domains.SaveContacts(r.Context(), id, req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Message(w, "WHOIS bilgileri güncellendi")
}

// UsageHistory returns the last recorded resource usage of a service.
func (h *Handler) UsageHistory(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	clientID, err := h.owns(r, "services", id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}

	var svc models.Service
	if err := h.svc.DB.WithContext(r.Context()).
		Where("id = ? AND client_id = ?", id, clientID).First(&svc).Error; err != nil {
		httpx.Error(w, r, httpx.NotFound("Hizmet bulunamadı"))
		return
	}
	updated := ""
	if svc.LastUpdateAt != nil {
		updated = svc.LastUpdateAt.Format(time.RFC3339)
	}
	httpx.OK(w, map[string]any{
		"disk_used_mb":  svc.DiskUsage,
		"disk_limit_mb": svc.DiskLimit,
		"bw_used_mb":    svc.BWUsage,
		"bw_limit_mb":   svc.BWLimit,
		"last_update":   updated,
	})
}

// DomainEmailForwards lists the mailbox forwards at the registrar.
func (h *Handler) DomainEmailForwards(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if _, err := h.owns(r, "domains", id); err != nil {
		httpx.Error(w, r, err)
		return
	}
	forwards, err := h.svc.Domains.EmailForwards(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, forwards)
}

// SaveDomainEmailForwards replaces the mailbox forwards.
func (h *Handler) SaveDomainEmailForwards(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if _, err := h.owns(r, "domains", id); err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		Forwards []modules.MailForward `json:"forwards" validate:"dive"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.Domains.SaveEmailForwards(r.Context(), id, req.Forwards); err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Message(w, "E-posta yönlendirmeleri güncellendi")
}

// DomainChildNameserver registers, changes or removes a glue record.
func (h *Handler) DomainChildNameserver(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if _, err := h.owns(r, "domains", id); err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		Action string `json:"action" validate:"required,oneof=register modify delete"`
		Host   string `json:"host" validate:"required,max=253"`
		IP     string `json:"ip" validate:"max=45"`
		NewIP  string `json:"new_ip" validate:"max=45"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.Domains.ChildNameserverAction(r.Context(), id, req.Action, req.Host, req.IP, req.NewIP); err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Message(w, "Nameserver kaydı güncellendi")
}
