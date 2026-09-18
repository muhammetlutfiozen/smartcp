package admin

import (
	"net/http"
	"time"

	"github.com/smartcp/smartcp/internal/database"
	"github.com/smartcp/smartcp/internal/handlers"
	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
)

// Services lists provisioned services.
func (h *Handler) Services(w http.ResponseWriter, r *http.Request) {
	page := httpx.ParsePage(r)
	q := h.svc.DB.WithContext(r.Context()).Model(&models.Service{})

	if page.Search != "" {
		term := httpx.LikeTerm(page.Search)
		q = q.Where("domain LIKE ? OR username LIKE ? OR remote_id LIKE ?", term, term, term)
	}
	for _, filter := range []string{"status", "client_id", "product_id", "server_id"} {
		if v := page.Filter(filter); v != "" {
			q = q.Where(filter+" = ?", v)
		}
	}
	if due := page.Filter("due_days"); due != "" {
		q = q.Where("next_due_date <= ?", h.svc.Today().AddDate(0, 0, parseInt(due, 7)))
	}
	// The sidebar groups services the way WHMCS does, by product group.
	if group := page.Filter("group_id"); group != "" {
		q = q.Where("product_id IN (?)",
			h.svc.DB.Model(&models.Product{}).Select("id").Where("group_id = ?", group))
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	var out []models.Service
	if err := q.Preload("Client").Preload("Product").Preload("Server").
		Order(page.OrderBy("id", "domain", "next_due_date", "status", "reg_date")).
		Limit(page.Limit()).Offset(page.Offset()).Find(&out).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.List(w, out, httpx.NewMeta(page, total))
}

// Service returns one service with its provisioning context.
func (h *Handler) Service(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var svc models.Service
	if err := h.svc.DB.WithContext(r.Context()).
		Preload("Client").Preload("Product").Preload("Server").
		Preload("Options").Preload("Options.Option").Preload("Options.Value").
		Preload("Addons").First(&svc, id).Error; err != nil {
		httpx.Error(w, r, httpx.NotFound("Hizmet bulunamadı"))
		return
	}

	capabilities := []string{}
	if svc.Product != nil && svc.Product.ModuleName != "" {
		if mod, mErr := h.svc.Registry.Server(svc.Product.ModuleName); mErr == nil {
			capabilities = mod.Meta().Capabilities
		}
	}
	// Staff need the panel password to support the customer; retrieving it is
	// audited so the access is traceable.
	password := h.svc.Cipher.MustDecrypt(svc.PasswordEnc)
	if password != "" {
		h.svc.Activity.Recordf(r.Context(), "service.view_password", "service", svc.ID,
			"Hizmet şifresi görüntülendi")
	}

	httpx.OK(w, map[string]any{
		"service": svc, "capabilities": capabilities, "password": password,
	})
}

// SaveService creates or updates a service record without touching the server.
func (h *Handler) SaveService(w http.ResponseWriter, r *http.Request) {
	var svc models.Service
	if err := httpx.Decode(r, &svc); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.DB.WithContext(r.Context()).Save(&svc).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	h.svc.Activity.Recordf(r.Context(), "service.save", "service", svc.ID,
		"Hizmet kaydı güncellendi: %s", svc.Domain)
	httpx.OK(w, svc)
}

// ServiceAction runs a provisioning lifecycle operation.
func (h *Handler) ServiceAction(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		Action     string `json:"action" validate:"required,oneof=create suspend unsuspend terminate change_package change_password reinstall"`
		Reason     string `json:"reason" validate:"max=255"`
		Package    string `json:"package" validate:"max=190"`
		Password   string `json:"password" validate:"omitempty,min=8,max=64"`
		OSTemplate string `json:"os_template" validate:"max=190"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}

	ctx := r.Context()
	switch req.Action {
	case "create":
		err = h.svc.Provisioning.Create(ctx, id)
	case "suspend":
		err = h.svc.Provisioning.Suspend(ctx, id, defaultText(req.Reason, "Yönetici tarafından askıya alındı"))
	case "unsuspend":
		err = h.svc.Provisioning.Unsuspend(ctx, id)
	case "terminate":
		err = h.svc.Provisioning.Terminate(ctx, id)
	case "change_package":
		err = h.svc.Provisioning.ChangePackage(ctx, id, req.Package)
	case "change_password":
		err = h.svc.Provisioning.ChangePassword(ctx, id, req.Password)
	case "reinstall":
		err = h.svc.Provisioning.Reinstall(ctx, id, req.OSTemplate)
	}
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Message(w, "İşlem tamamlandı")
}

// DeleteService removes a service record.
func (h *Handler) DeleteService(w http.ResponseWriter, r *http.Request) {
	deleteRecord[models.Service](h, w, r, crudOptions{Entity: "service"})
}

// Domains lists registered domains.
func (h *Handler) Domains(w http.ResponseWriter, r *http.Request) {
	page := httpx.ParsePage(r)
	domains, total, err := h.svc.Domains.List(r.Context(), page, httpx.QueryUint(r, "client_id"))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.List(w, domains, httpx.NewMeta(page, total))
}

// Domain returns one domain.
func (h *Handler) Domain(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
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

// SaveDomain updates a domain record.
func (h *Handler) SaveDomain(w http.ResponseWriter, r *http.Request) {
	saveRecord[models.Domain](h, w, r, crudOptions{Entity: "domain"})
}

// DomainAction runs a registrar operation.
func (h *Handler) DomainAction(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		Action string `json:"action" validate:"required,oneof=register transfer renew sync lock unlock epp"`
		Years  int    `json:"years"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}

	ctx := r.Context()
	switch req.Action {
	case "register":
		err = h.svc.Domains.Register(ctx, id)
	case "transfer":
		err = h.svc.Domains.Transfer(ctx, id)
	case "renew":
		err = h.svc.Domains.Renew(ctx, id, req.Years)
	case "sync":
		err = h.svc.Domains.SyncOne(ctx, id)
	case "lock":
		err = h.svc.Domains.SetLock(ctx, id, true)
	case "unlock":
		err = h.svc.Domains.SetLock(ctx, id, false)
	case "epp":
		code, eppErr := h.svc.Domains.EPPCode(ctx, id)
		if eppErr != nil {
			httpx.Error(w, r, eppErr)
			return
		}
		httpx.OK(w, map[string]string{"epp_code": code})
		return
	}
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Message(w, "İşlem tamamlandı")
}

// Orders lists checkout submissions.
func (h *Handler) Orders(w http.ResponseWriter, r *http.Request) {
	page := httpx.ParsePage(r)
	orders, total, err := h.svc.Orders.List(r.Context(), page, httpx.QueryUint(r, "client_id"))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.List(w, orders, httpx.NewMeta(page, total))
}

// Order returns one order with its items.
func (h *Handler) Order(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	order, err := h.svc.Orders.Get(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, order)
}

// OrderAction accepts, cancels or marks an order fraudulent.
func (h *Handler) OrderAction(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		Action    string `json:"action" validate:"required,oneof=accept cancel fraud"`
		Reason    string `json:"reason" validate:"max=1000"`
		Provision bool   `json:"provision"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}

	switch req.Action {
	case "accept":
		err = h.svc.Orders.Accept(r.Context(), id, req.Provision)
	case "cancel":
		err = h.svc.Orders.Cancel(r.Context(), id, req.Reason)
	case "fraud":
		err = h.svc.DB.WithContext(r.Context()).Model(&models.Order{}).
			Where("id = ?", id).Updates(map[string]any{
			"status": models.OrderFraud, "admin_notes": req.Reason,
		}).Error
	}
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Message(w, "İşlem tamamlandı")
}

// Servers lists provisioning targets.
func (h *Handler) Servers(w http.ResponseWriter, r *http.Request) {
	listRecords[models.Server](h, w, r, crudOptions{
		Entity: "server", Searchable: []string{"name", "hostname", "ip_address"},
		Sortable: []string{"name", "id", "active_accounts"}, Preload: []string{"Groups"},
	})
}

// SaveServer creates or updates a provisioning target, encrypting its secrets.
func (h *Handler) SaveServer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		models.Server
		Password   string `json:"password"`
		AccessHash string `json:"access_hash_plain"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	server := req.Server
	if server.Name == "" || server.Module == "" {
		httpx.Error(w, r, httpx.BadRequest("Sunucu adı ve modül zorunludur"))
		return
	}

	// An existing secret is preserved when the form leaves the field blank.
	if server.ID > 0 {
		var existing models.Server
		if err := h.svc.DB.WithContext(r.Context()).First(&existing, server.ID).Error; err == nil {
			server.PasswordEnc = existing.PasswordEnc
			server.AccessHash = existing.AccessHash
			server.ActiveAccounts = existing.ActiveAccounts
		}
	}
	if req.Password != "" {
		enc, err := h.svc.Cipher.Encrypt(req.Password)
		if err != nil {
			httpx.Error(w, r, httpx.FromDB(err))
			return
		}
		server.PasswordEnc = enc
	}
	if req.AccessHash != "" {
		enc, err := h.svc.Cipher.Encrypt(req.AccessHash)
		if err != nil {
			httpx.Error(w, r, httpx.FromDB(err))
			return
		}
		server.AccessHash = enc
	}
	if server.Settings != nil {
		encrypted, err := h.svc.Cipher.EncryptMap(server.Settings, sensitiveKey)
		if err != nil {
			httpx.Error(w, r, httpx.FromDB(err))
			return
		}
		server.Settings = models.JSONMap(encrypted)
	}

	db := h.svc.DB.WithContext(r.Context())
	var saveErr error
	if server.ID == 0 {
		// A server saved without SSL must stay without SSL: the flag defaults
		// to true in the schema, and a plain Create would drop the false.
		saveErr = database.CreateWithFlags(db, &server)
	} else {
		saveErr = db.Save(&server).Error
	}
	if saveErr != nil {
		httpx.Error(w, r, httpx.FromDB(saveErr))
		return
	}
	h.svc.Activity.Recordf(r.Context(), "server.save", "server", server.ID,
		"Sunucu kaydedildi: %s", server.Name)
	httpx.OK(w, server)
}

// DeleteServer removes a provisioning target that has no services on it.
func (h *Handler) DeleteServer(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var inUse int64
	h.svc.DB.WithContext(r.Context()).Model(&models.Service{}).
		Where("server_id = ? AND status IN ?", id,
			[]models.ServiceStatus{models.SvcActive, models.SvcSuspended}).Count(&inUse)
	if inUse > 0 {
		httpx.Error(w, r, httpx.Conflict("Bu sunucuda aktif hizmetler var"))
		return
	}
	if err := h.svc.DB.WithContext(r.Context()).Delete(&models.Server{}, id).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.NoContent(w)
}

// TestServer verifies a server's credentials.
func (h *Handler) TestServer(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	status, err := h.svc.Provisioning.TestServer(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, status)
}

// ServerPackages enumerates a server's remote plans.
func (h *Handler) ServerPackages(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	packages, err := h.svc.Provisioning.ListPackages(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, packages)
}

// ServerGroups lists the load balancing groups.
func (h *Handler) ServerGroups(w http.ResponseWriter, r *http.Request) {
	var groups []models.ServerGroup
	if err := h.svc.DB.WithContext(r.Context()).Preload("Servers").
		Order("name asc").Find(&groups).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.OK(w, groups)
}

// SaveServerGroup creates or updates a server group and its membership.
func (h *Handler) SaveServerGroup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		models.ServerGroup
		ServerIDs []uint `json:"server_ids"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	group := req.ServerGroup
	if err := h.svc.DB.WithContext(r.Context()).Save(&group).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}

	if req.ServerIDs != nil {
		var servers []models.Server
		if len(req.ServerIDs) > 0 {
			h.svc.DB.WithContext(r.Context()).Where("id IN ?", req.ServerIDs).Find(&servers)
		}
		if err := h.svc.DB.WithContext(r.Context()).Model(&group).
			Association("Servers").Replace(servers); err != nil {
			httpx.Error(w, r, httpx.FromDB(err))
			return
		}
	}
	httpx.OK(w, group)
}

// DeleteServerGroup removes a server group.
func (h *Handler) DeleteServerGroup(w http.ResponseWriter, r *http.Request) {
	deleteRecord[models.ServerGroup](h, w, r, crudOptions{Entity: "server_group"})
}

// Cancellations lists pending cancellation requests.
func (h *Handler) Cancellations(w http.ResponseWriter, r *http.Request) {
	listRecords[models.CancellationRequest](h, w, r, crudOptions{
		Entity: "cancellation", Sortable: []string{"id", "created_at"},
	})
}

// ProcessCancellation completes or rejects a cancellation request.
func (h *Handler) ProcessCancellation(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		Action string `json:"action" validate:"required,oneof=complete reject"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}

	var request models.CancellationRequest
	if err := h.svc.DB.WithContext(r.Context()).First(&request, id).Error; err != nil {
		httpx.Error(w, r, httpx.NotFound("İptal talebi bulunamadı"))
		return
	}

	status := "cancelled"
	if req.Action == "complete" {
		if err := h.svc.Provisioning.Terminate(r.Context(), request.ServiceID); err != nil {
			httpx.Error(w, r, err)
			return
		}
		status = "completed"
	}
	now := time.Now()
	if err := h.svc.DB.WithContext(r.Context()).Model(&request).Updates(map[string]any{
		"status": status, "handled_at": now,
	}).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.Message(w, "İptal talebi işlendi")
}

// ModuleQueue lists the provisioning calls awaiting retry.
func (h *Handler) ModuleQueue(w http.ResponseWriter, r *http.Request) {
	listRecords[models.ModuleQueue](h, w, r, crudOptions{
		Entity: "module_queue", Sortable: []string{"next_attempt", "id"},
	})
}

// RunModuleQueue retries the parked provisioning calls now.
func (h *Handler) RunModuleQueue(w http.ResponseWriter, r *http.Request) {
	processed, err := h.svc.Provisioning.RunQueue(r.Context())
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, map[string]any{"processed": processed})
}

func defaultText(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

func parseInt(s string, def int) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return def
		}
		n = n*10 + int(r-'0')
	}
	if n == 0 {
		return def
	}
	return n
}

// ServerLogin hands the operator a way into a server's own management panel,
// the counterpart of the login button on the WHMCS servers screen.
func (h *Handler) ServerLogin(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	link, err := h.svc.Provisioning.ServerPanelLink(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, link)
}

// ServiceLogin opens a customer's control panel for a staff member, which is
// the everyday support action.
func (h *Handler) ServiceLogin(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	link, err := h.svc.Provisioning.ServicePanelLink(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, link)
}
