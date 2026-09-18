package services

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/smartcp/smartcp/internal/auth"
	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/modules"
)

// ProvisioningService drives the server modules: it turns a paid service row
// into a real account on a control panel and manages its lifecycle.
type ProvisioningService struct{ c *Container }

// Action names a provisioning lifecycle operation.
type Action string

// Provisioning actions.
const (
	ActionCreate         Action = "create"
	ActionSuspend        Action = "suspend"
	ActionUnsuspend      Action = "unsuspend"
	ActionTerminate      Action = "terminate"
	ActionChangePackage  Action = "change_package"
	ActionChangePassword Action = "change_password"
)

// resolveServer picks the target server for a service, honouring the product's
// server group fill strategy when no server is pinned.
func (s *ProvisioningService) resolveServer(ctx context.Context, svc *models.Service, product *models.Product) (*models.Server, error) {
	if svc.ServerID != nil && *svc.ServerID > 0 {
		var server models.Server
		if err := s.c.DB.WithContext(ctx).First(&server, *svc.ServerID).Error; err != nil {
			return nil, httpx.NotFound("Hizmete atanmış sunucu bulunamadı")
		}
		return &server, nil
	}
	if product.ServerID != nil && *product.ServerID > 0 {
		var server models.Server
		if err := s.c.DB.WithContext(ctx).First(&server, *product.ServerID).Error; err != nil {
			return nil, httpx.NotFound("Ürüne atanmış sunucu bulunamadı")
		}
		return &server, nil
	}
	if product.ServerGroupID != nil && *product.ServerGroupID > 0 {
		return s.pickFromGroup(ctx, *product.ServerGroupID)
	}
	return nil, httpx.BadRequest("Ürün için sunucu veya sunucu grubu tanımlanmamış")
}

// pickFromGroup applies the group's fill strategy to choose a server.
func (s *ProvisioningService) pickFromGroup(ctx context.Context, groupID uint) (*models.Server, error) {
	var group models.ServerGroup
	if err := s.c.DB.WithContext(ctx).Preload("Servers").First(&group, groupID).Error; err != nil {
		return nil, httpx.NotFound("Sunucu grubu bulunamadı")
	}

	candidates := make([]models.Server, 0, len(group.Servers))
	for _, srv := range group.Servers {
		if srv.Active && !srv.Disabled && !srv.Full() {
			candidates = append(candidates, srv)
		}
	}
	if len(candidates) == 0 {
		return nil, httpx.BadRequest("Sunucu grubunda uygun sunucu yok (hepsi dolu veya devre dışı)")
	}

	switch group.FillType {
	case "next_until_full":
		// Fill servers in order; the first with capacity wins.
		return &candidates[0], nil
	case "random":
		idx := int(time.Now().UnixNano()) % len(candidates)
		return &candidates[idx], nil
	default: // least_full
		best := 0
		for i := range candidates {
			if candidates[i].ActiveAccounts < candidates[best].ActiveAccounts {
				best = i
			}
		}
		return &candidates[best], nil
	}
}

// serverConfig decrypts a server row into a module configuration.
func (s *ProvisioningService) serverConfig(server *models.Server) modules.ServerConfig {
	return modules.ServerConfig{
		ID:         server.ID,
		Name:       server.Name,
		Hostname:   server.Hostname,
		IP:         server.IPAddress,
		Port:       server.Port,
		Secure:     server.Secure,
		Username:   server.Username,
		Password:   s.c.Cipher.MustDecrypt(server.PasswordEnc),
		AccessHash: s.c.Cipher.MustDecrypt(server.AccessHash),
		NS1:        server.NS1, NS2: server.NS2, NS3: server.NS3, NS4: server.NS4,
		Settings: modules.Params(s.c.Cipher.DecryptMap(server.Settings)),
	}
}

// buildRequest assembles the module payload for a service.
func (s *ProvisioningService) buildRequest(ctx context.Context, svc *models.Service) (modules.ServerModule, modules.AccountRequest, error) {
	var product models.Product
	if err := s.c.DB.WithContext(ctx).First(&product, svc.ProductID).Error; err != nil {
		return nil, modules.AccountRequest{}, httpx.NotFound("Hizmete ait ürün bulunamadı")
	}
	moduleName := product.ModuleName
	if moduleName == "" {
		moduleName = "manual"
	}
	mod, err := s.c.Registry.Server(moduleName)
	if err != nil {
		return nil, modules.AccountRequest{}, httpx.BadRequest(err.Error())
	}

	server, err := s.resolveServer(ctx, svc, &product)
	if err != nil {
		// The manual module never needs a real server.
		if moduleName != "manual" {
			return nil, modules.AccountRequest{}, err
		}
		server = &models.Server{Name: "Manuel"}
	}

	var client models.Client
	if err := s.c.DB.WithContext(ctx).First(&client, svc.ClientID).Error; err != nil {
		return nil, modules.AccountRequest{}, httpx.NotFound("Hizmete ait müşteri bulunamadı")
	}

	options, err := s.configOptionValues(ctx, svc.ID)
	if err != nil {
		return nil, modules.AccountRequest{}, err
	}

	req := modules.AccountRequest{
		Server:        s.serverConfig(server),
		Params:        modules.Params(s.c.Cipher.DecryptMap(product.ModuleConfig)),
		ServiceID:     svc.ID,
		ClientID:      svc.ClientID,
		ProductID:     svc.ProductID,
		ProductName:   product.Name,
		Domain:        svc.Domain,
		Username:      svc.Username,
		Password:      s.c.Cipher.MustDecrypt(svc.PasswordEnc),
		BillingCycle:  string(svc.BillingCycle),
		Email:         client.Email,
		FirstName:     client.FirstName,
		LastName:      client.LastName,
		Company:       client.CompanyName,
		Phone:         client.PhoneNumber,
		Address:       strings.TrimSpace(client.Address1 + " " + client.Address2),
		City:          client.City,
		State:         client.State,
		PostCode:      client.PostCode,
		Country:       client.Country,
		ConfigOptions: options,
		CustomFields:  flattenJSON(svc.CustomFields),
		RemoteID:      svc.RemoteID,
		DedicatedIP:   svc.DedicatedIP,
	}
	if svc.ServerID == nil && server.ID > 0 {
		svc.ServerID = &server.ID
	}
	return mod, req, nil
}

// configOptionValues renders a service's chosen options as module parameters.
func (s *ProvisioningService) configOptionValues(ctx context.Context, serviceID uint) (map[string]string, error) {
	var rows []models.ServiceConfigOption
	if err := s.c.DB.WithContext(ctx).Preload("Option").Preload("Value").
		Where("service_id = ?", serviceID).Find(&rows).Error; err != nil {
		return nil, httpx.FromDB(err)
	}
	out := map[string]string{}
	for _, row := range rows {
		if row.Option == nil {
			continue
		}
		key := row.Option.Name
		switch row.Option.Type {
		case models.OptQuantity:
			out[key] = strconv.Itoa(row.Quantity)
		case models.OptText, models.OptTextarea:
			out[key] = row.TextValue
		default:
			if row.Value != nil {
				out[key] = row.Value.Name
			}
		}
	}
	return out, nil
}

// Create provisions a service on its target server.
func (s *ProvisioningService) Create(ctx context.Context, serviceID uint) error {
	svc, err := s.getService(ctx, serviceID)
	if err != nil {
		return err
	}
	if svc.Status == models.SvcActive && svc.RemoteID != "" {
		return httpx.BadRequest("Bu hizmet zaten oluşturulmuş")
	}

	// Generate the panel password now so it can be mailed to the client.
	if svc.PasswordEnc == "" {
		plain := auth.GeneratePassword(16)
		enc, encErr := s.c.Cipher.Encrypt(plain)
		if encErr != nil {
			return httpx.Internal(encErr)
		}
		svc.PasswordEnc = enc
		if err := s.c.DB.WithContext(ctx).Model(svc).Update("password_enc", enc).Error; err != nil {
			return httpx.FromDB(err)
		}
	}

	mod, req, err := s.buildRequest(ctx, svc)
	if err != nil {
		return err
	}

	result, err := mod.Create(ctx, req)
	if err != nil {
		s.queueRetry(ctx, svc, string(ActionCreate), err)
		s.c.Notify.Dispatch(ctx, EventProvisionFailed, modules.Notification{
			Title:   "Sağlama başarısız: " + svc.Domain,
			Message: err.Error(),
			Level:   modules.LevelError,
			URL:     s.adminServiceURL(svc.ID),
		})
		return httpx.BadRequest("Hizmet oluşturulamadı: " + err.Error())
	}

	now := time.Now()
	updates := map[string]any{
		"status":         models.SvcActive,
		"remote_id":      result.RemoteID,
		"reg_date":       now,
		"suspend_reason": "",
	}
	if result.Username != "" {
		updates["username"] = result.Username
	}
	if result.IPAddress != "" {
		updates["dedicated_ip"] = result.IPAddress
	}
	if len(result.Nameservers) > 0 {
		updates["ns1"] = result.Nameservers[0]
		if len(result.Nameservers) > 1 {
			updates["ns2"] = result.Nameservers[1]
		}
	}
	if svc.ServerID != nil {
		updates["server_id"] = *svc.ServerID
	}
	if err := s.c.DB.WithContext(ctx).Model(svc).Updates(updates).Error; err != nil {
		return httpx.FromDB(err)
	}
	s.bumpServerCount(ctx, svc.ServerID, 1)

	s.c.Activity.Recordf(ctx, "service.create", "service", svc.ID,
		"Hizmet oluşturuldu: %s (%s)", svc.Domain, result.RemoteID)

	s.sendWelcome(ctx, svc, result)
	s.c.Notify.Client(ctx, svc.ClientID, "Hizmetiniz hazır: "+svc.Domain,
		"Giriş bilgileri e-posta ile gönderildi.", "success",
		"/panel/hizmetler/"+strconv.FormatUint(uint64(svc.ID), 10))
	s.c.Notify.Dispatch(ctx, EventServiceCreated, modules.Notification{
		Title:   "Hizmet oluşturuldu: " + svc.Domain,
		Message: result.Message,
		Level:   modules.LevelSuccess,
		URL:     s.adminServiceURL(svc.ID),
	})
	return nil
}

// sendWelcome mails the client their new account credentials.
func (s *ProvisioningService) sendWelcome(ctx context.Context, svc *models.Service, result modules.AccountResult) {
	var product models.Product
	if err := s.c.DB.WithContext(ctx).First(&product, svc.ProductID).Error; err != nil {
		return
	}
	slug := "service_welcome"
	if product.WelcomeEmail > 0 {
		var tpl models.EmailTemplate
		if err := s.c.DB.WithContext(ctx).First(&tpl, product.WelcomeEmail).Error; err == nil {
			slug = tpl.Slug
		}
	}
	password := result.Password
	if password == "" {
		password = s.c.Cipher.MustDecrypt(svc.PasswordEnc)
	}

	go s.c.Mail.SendTemplate(context.WithoutCancel(ctx), slug, svc.ClientID, map[string]any{
		"service_id":       svc.ID,
		"service_domain":   svc.Domain,
		"service_username": firstNonEmpty(result.Username, svc.Username),
		"service_password": password,
		"service_ip":       firstNonEmpty(result.IPAddress, svc.DedicatedIP),
		"product_name":     product.Name,
		"ns1":              svc.NS1,
		"ns2":              svc.NS2,
		"panel_url":        s.c.Cfg.App.ClientURL + "/hizmetler/" + strconv.FormatUint(uint64(svc.ID), 10),
	})
}

// Suspend disables a service on its server.
func (s *ProvisioningService) Suspend(ctx context.Context, serviceID uint, reason string) error {
	svc, err := s.getService(ctx, serviceID)
	if err != nil {
		return err
	}
	if svc.Status == models.SvcSuspended {
		return nil
	}
	if svc.OverrideAutoSuspend {
		return httpx.BadRequest("Bu hizmet için otomatik askıya alma devre dışı")
	}

	mod, req, err := s.buildRequest(ctx, svc)
	if err != nil {
		return err
	}
	req.Reason = reason

	if err := mod.Suspend(ctx, req); err != nil {
		s.queueRetry(ctx, svc, string(ActionSuspend), err)
		return httpx.BadRequest("Hizmet askıya alınamadı: " + err.Error())
	}

	now := time.Now()
	if err := s.c.DB.WithContext(ctx).Model(svc).Updates(map[string]any{
		"status": models.SvcSuspended, "suspend_reason": reason, "suspended_at": now,
	}).Error; err != nil {
		return httpx.FromDB(err)
	}

	s.c.Activity.Recordf(ctx, "service.suspend", "service", svc.ID,
		"Hizmet askıya alındı: %s (%s)", svc.Domain, reason)
	go s.c.Mail.SendTemplate(context.WithoutCancel(ctx), "service_suspended", svc.ClientID, map[string]any{
		"service_domain": svc.Domain, "suspend_reason": reason,
	})
	s.c.Notify.Client(ctx, svc.ClientID, "Hizmetiniz askıya alındı: "+svc.Domain, reason,
		"error", "/panel/hizmetler/"+strconv.FormatUint(uint64(svc.ID), 10))
	s.c.Notify.Dispatch(ctx, EventServiceSuspended, modules.Notification{
		Title: "Hizmet askıya alındı: " + svc.Domain, Message: reason,
		Level: modules.LevelWarning, URL: s.adminServiceURL(svc.ID),
	})
	return nil
}

// Unsuspend re-enables a suspended service.
func (s *ProvisioningService) Unsuspend(ctx context.Context, serviceID uint) error {
	svc, err := s.getService(ctx, serviceID)
	if err != nil {
		return err
	}
	if svc.Status != models.SvcSuspended {
		return httpx.BadRequest("Hizmet askıda değil")
	}

	mod, req, err := s.buildRequest(ctx, svc)
	if err != nil {
		return err
	}
	if err := mod.Unsuspend(ctx, req); err != nil {
		s.queueRetry(ctx, svc, string(ActionUnsuspend), err)
		return httpx.BadRequest("Hizmet aktifleştirilemedi: " + err.Error())
	}

	if err := s.c.DB.WithContext(ctx).Model(svc).Updates(map[string]any{
		"status": models.SvcActive, "suspend_reason": "", "suspended_at": nil,
	}).Error; err != nil {
		return httpx.FromDB(err)
	}

	s.c.Activity.Recordf(ctx, "service.unsuspend", "service", svc.ID, "Hizmet aktifleştirildi: %s", svc.Domain)
	go s.c.Mail.SendTemplate(context.WithoutCancel(ctx), "service_unsuspended", svc.ClientID,
		map[string]any{"service_domain": svc.Domain})
	return nil
}

// Terminate permanently removes a service from its server.
func (s *ProvisioningService) Terminate(ctx context.Context, serviceID uint) error {
	svc, err := s.getService(ctx, serviceID)
	if err != nil {
		return err
	}
	if svc.Status == models.SvcTerminated {
		return nil
	}

	mod, req, err := s.buildRequest(ctx, svc)
	if err != nil {
		return err
	}
	if err := mod.Terminate(ctx, req); err != nil {
		s.queueRetry(ctx, svc, string(ActionTerminate), err)
		return httpx.BadRequest("Hizmet sonlandırılamadı: " + err.Error())
	}

	now := time.Now()
	if err := s.c.DB.WithContext(ctx).Model(svc).Updates(map[string]any{
		"status": models.SvcTerminated, "termination_date": now,
	}).Error; err != nil {
		return httpx.FromDB(err)
	}
	s.bumpServerCount(ctx, svc.ServerID, -1)

	s.c.Activity.Recordf(ctx, "service.terminate", "service", svc.ID, "Hizmet sonlandırıldı: %s", svc.Domain)
	go s.c.Mail.SendTemplate(context.WithoutCancel(ctx), "service_terminated", svc.ClientID,
		map[string]any{"service_domain": svc.Domain})
	s.c.Notify.Dispatch(ctx, EventServiceTerminated, modules.Notification{
		Title: "Hizmet sonlandırıldı: " + svc.Domain, Level: modules.LevelWarning,
		URL: s.adminServiceURL(svc.ID),
	})
	return nil
}

// ChangePackage moves a service onto a different remote plan.
func (s *ProvisioningService) ChangePackage(ctx context.Context, serviceID uint, newPackage string) error {
	svc, err := s.getService(ctx, serviceID)
	if err != nil {
		return err
	}
	mod, req, err := s.buildRequest(ctx, svc)
	if err != nil {
		return err
	}
	req.NewPackage = newPackage

	if err := mod.ChangePackage(ctx, req); err != nil {
		s.queueRetry(ctx, svc, string(ActionChangePackage), err)
		return httpx.BadRequest("Paket değiştirilemedi: " + err.Error())
	}
	s.c.Activity.Recordf(ctx, "service.change_package", "service", svc.ID,
		"Paket değiştirildi: %s", newPackage)
	return nil
}

// ChangePassword sets a new panel password for a service.
func (s *ProvisioningService) ChangePassword(ctx context.Context, serviceID uint, newPassword string) error {
	svc, err := s.getService(ctx, serviceID)
	if err != nil {
		return err
	}
	if newPassword == "" {
		newPassword = auth.GeneratePassword(16)
	}

	mod, req, err := s.buildRequest(ctx, svc)
	if err != nil {
		return err
	}
	req.Password = newPassword

	if err := mod.ChangePassword(ctx, req); err != nil {
		return httpx.BadRequest("Şifre değiştirilemedi: " + err.Error())
	}
	enc, err := s.c.Cipher.Encrypt(newPassword)
	if err != nil {
		return httpx.FromDB(err)
	}
	if err := s.c.DB.WithContext(ctx).Model(svc).Update("password_enc", enc).Error; err != nil {
		return httpx.FromDB(err)
	}
	s.c.Activity.Recordf(ctx, "service.change_password", "service", svc.ID,
		"Hizmet şifresi değiştirildi: %s", svc.Domain)
	return nil
}

// LoginLink returns a single sign-on URL into the remote panel.
func (s *ProvisioningService) LoginLink(ctx context.Context, serviceID uint) (string, error) {
	svc, err := s.getService(ctx, serviceID)
	if err != nil {
		return "", err
	}
	if svc.Status != models.SvcActive {
		return "", httpx.BadRequest("Sadece aktif hizmetler için panel girişi yapılabilir")
	}

	mod, req, err := s.buildRequest(ctx, svc)
	if err != nil {
		return "", err
	}
	sso, ok := mod.(modules.SingleSignOn)
	if !ok {
		return "", httpx.BadRequest("Bu modül tek tıkla girişi desteklemiyor")
	}
	link, err := sso.LoginLink(ctx, req)
	if err != nil {
		return "", httpx.BadRequest("Panel bağlantısı alınamadı: " + err.Error())
	}
	s.c.Activity.Recordf(ctx, "service.sso", "service", svc.ID, "Panele giriş bağlantısı oluşturuldu")
	return link, nil
}

// ServicePanelLink is the staff counterpart of LoginLink: opening a customer's
// control panel is the most common support action there is, and it was only
// reachable from the customer's own session.
func (s *ProvisioningService) ServicePanelLink(ctx context.Context, serviceID uint) (PanelLink, error) {
	svc, err := s.getService(ctx, serviceID)
	if err != nil {
		return PanelLink{}, err
	}
	link, err := s.LoginLink(ctx, serviceID)
	if err != nil {
		return PanelLink{}, err
	}
	return PanelLink{URL: link, SingleSignOn: true, Server: svc.Domain}, nil
}

// PanelLink is a way into a remote control panel. SingleSignOn separates a
// real one-shot session from a bare address the operator still has to log in
// at: the button must not promise a login the module cannot deliver.
type PanelLink struct {
	URL          string `json:"url"`
	SingleSignOn bool   `json:"single_sign_on"`
	Server       string `json:"server,omitempty"`
}

// ServerPanelLink hands an operator the way into a server's own management
// interface — WHM, the Plesk admin, the DirectAdmin admin level. Where the
// module can issue a session it is one-shot; otherwise it is the panel address.
func (s *ProvisioningService) ServerPanelLink(ctx context.Context, serverID uint) (PanelLink, error) {
	var server models.Server
	if err := s.c.DB.WithContext(ctx).First(&server, serverID).Error; err != nil {
		return PanelLink{}, httpx.NotFound("Sunucu bulunamadı")
	}

	mod, err := s.c.Registry.Server(server.Module)
	if err != nil {
		return PanelLink{}, httpx.BadRequest("Sunucu modülü bulunamadı: " + server.Module)
	}
	cfg := s.serverConfig(&server)

	out := PanelLink{Server: server.Name}
	if sso, ok := mod.(modules.ServerAdminSSO); ok {
		link, err := sso.AdminLoginLink(ctx, cfg)
		if err != nil {
			return PanelLink{}, httpx.BadRequest("Sunucu paneline giriş alınamadı: " + err.Error())
		}
		out.URL, out.SingleSignOn = link, true
	} else {
		// No session API: send the operator to the panel's own login page.
		out.URL = cfg.PanelAddress()
	}

	// A root session is worth a record of who opened it and when.
	s.c.Activity.Recordf(ctx, "server.login", "server", server.ID,
		"%s sunucusunun yönetim paneline giriş bağlantısı oluşturuldu", server.Name)
	return out, nil
}

// Power runs a power action on a virtual server.
func (s *ProvisioningService) Power(ctx context.Context, serviceID uint, action string) error {
	svc, err := s.getService(ctx, serviceID)
	if err != nil {
		return err
	}
	mod, req, err := s.buildRequest(ctx, svc)
	if err != nil {
		return err
	}
	controller, ok := mod.(modules.PowerController)
	if !ok {
		return httpx.BadRequest("Bu modül güç yönetimini desteklemiyor")
	}

	switch action {
	case "boot", "start":
		err = controller.Boot(ctx, req)
	case "shutdown", "stop":
		err = controller.Shutdown(ctx, req)
	case "reboot", "restart":
		err = controller.Reboot(ctx, req)
	default:
		return httpx.BadRequest("Geçersiz güç işlemi: " + action)
	}
	if err != nil {
		return httpx.BadRequest("İşlem başarısız: " + err.Error())
	}
	s.c.Activity.Recordf(ctx, "service.power", "service", svc.ID, "Güç işlemi: %s", action)
	return nil
}

// ConsoleURL returns a VNC or serial console link for a virtual server.
func (s *ProvisioningService) ConsoleURL(ctx context.Context, serviceID uint) (string, error) {
	svc, err := s.getService(ctx, serviceID)
	if err != nil {
		return "", err
	}
	mod, req, err := s.buildRequest(ctx, svc)
	if err != nil {
		return "", err
	}
	controller, ok := mod.(modules.PowerController)
	if !ok {
		return "", httpx.BadRequest("Bu modül konsol erişimini desteklemiyor")
	}
	url, err := controller.ConsoleURL(ctx, req)
	if err != nil {
		return "", httpx.BadRequest("Konsol bağlantısı alınamadı: " + err.Error())
	}
	return url, nil
}

// Reinstall rebuilds a virtual server with a new operating system.
func (s *ProvisioningService) Reinstall(ctx context.Context, serviceID uint, osTemplate string) error {
	svc, err := s.getService(ctx, serviceID)
	if err != nil {
		return err
	}
	mod, req, err := s.buildRequest(ctx, svc)
	if err != nil {
		return err
	}
	controller, ok := mod.(modules.PowerController)
	if !ok {
		return httpx.BadRequest("Bu modül yeniden kurulumu desteklemiyor")
	}
	if err := controller.Reinstall(ctx, req, osTemplate); err != nil {
		return httpx.BadRequest("Yeniden kurulum başarısız: " + err.Error())
	}
	s.c.Activity.Recordf(ctx, "service.reinstall", "service", svc.ID,
		"Sunucu yeniden kuruldu: %s", osTemplate)
	return nil
}

// TestServer verifies a server's credentials and stores the health snapshot.
func (s *ProvisioningService) TestServer(ctx context.Context, serverID uint) (*modules.ServerStatus, error) {
	var server models.Server
	if err := s.c.DB.WithContext(ctx).First(&server, serverID).Error; err != nil {
		return nil, httpx.NotFound("Sunucu bulunamadı")
	}
	mod, err := s.c.Registry.Server(server.Module)
	if err != nil {
		return nil, httpx.BadRequest(err.Error())
	}

	status, testErr := mod.TestConnection(ctx, s.serverConfig(&server))

	// The result is written through the struct, selecting the fields
	// explicitly: a map keyed by JSON names silently failed ("no such column:
	// load_average"), so no test — and no nightly check — ever persisted, and
	// every server showed as unreachable regardless of the answer.
	now := time.Now()
	server.LastCheckAt = &now
	server.Reachable = status.Reachable
	server.StatusMsg = status.Message
	fields := []string{"LastCheckAt", "Reachable", "StatusMsg"}
	if status.LoadAverage != "" {
		server.LoadAvg = status.LoadAverage
		fields = append(fields, "LoadAvg")
	}
	if status.ActiveAccounts > 0 {
		server.ActiveAccounts = status.ActiveAccounts
		fields = append(fields, "ActiveAccounts")
	}
	if status.DiskUsedPct > 0 {
		server.DiskUsedPct = status.DiskUsedPct
		fields = append(fields, "DiskUsedPct")
	}
	if err := s.c.DB.WithContext(ctx).Model(&server).Select(fields).Updates(&server).Error; err != nil {
		s.c.Log.Error("sunucu durumu kaydedilemedi", "server_id", server.ID, "error", err)
	}

	if testErr != nil {
		return &status, httpx.BadRequest("Bağlantı testi başarısız: " + testErr.Error())
	}
	return &status, nil
}

// ListPackages enumerates the remote plans a server offers.
func (s *ProvisioningService) ListPackages(ctx context.Context, serverID uint) ([]modules.RemotePackage, error) {
	var server models.Server
	if err := s.c.DB.WithContext(ctx).First(&server, serverID).Error; err != nil {
		return nil, httpx.NotFound("Sunucu bulunamadı")
	}
	mod, err := s.c.Registry.Server(server.Module)
	if err != nil {
		return nil, httpx.BadRequest(err.Error())
	}
	lister, ok := mod.(modules.PackageLister)
	if !ok {
		return nil, httpx.BadRequest("Bu modül paket listelemeyi desteklemiyor")
	}
	packages, err := lister.ListPackages(ctx, s.serverConfig(&server))
	if err != nil {
		return nil, httpx.BadRequest("Paketler alınamadı: " + err.Error())
	}
	return packages, nil
}

// SyncUsage refreshes disk and bandwidth figures from every reporting server.
func (s *ProvisioningService) SyncUsage(ctx context.Context) (int, error) {
	var servers []models.Server
	if err := s.c.DB.WithContext(ctx).Where("active = ? AND disabled = ?", true, false).
		Find(&servers).Error; err != nil {
		return 0, httpx.FromDB(err)
	}

	updated := 0
	for _, server := range servers {
		mod, err := s.c.Registry.Server(server.Module)
		if err != nil {
			continue
		}
		reporter, ok := mod.(modules.UsageReporter)
		if !ok {
			continue
		}
		readings, err := reporter.UsageUpdate(ctx, s.serverConfig(&server))
		if err != nil {
			s.c.Log.Warn("kullanım verisi alınamadı",
				"server", server.Name, "error", err.Error())
			continue
		}

		now := time.Now()
		for _, usage := range readings {
			q := s.c.DB.WithContext(ctx).Model(&models.Service{}).
				Where("server_id = ?", server.ID)
			if usage.Username != "" {
				q = q.Where("username = ?", usage.Username)
			} else {
				q = q.Where("domain = ?", usage.Domain)
			}
			res := q.Updates(map[string]any{
				"disk_usage":     usage.DiskUsedMB,
				"disk_limit":     usage.DiskLimitMB,
				"bw_usage":       usage.BWUsedMB,
				"bw_limit":       usage.BWLimitMB,
				"last_update_at": now,
			})
			if res.Error == nil {
				updated += int(res.RowsAffected)
			}
		}
	}
	return updated, nil
}

// UnsuspendOverdue reactivates services suspended for non-payment once the
// client no longer has an overdue invoice.
func (s *ProvisioningService) UnsuspendOverdue(ctx context.Context, clientID uint) {
	var overdue int64
	if err := s.c.DB.WithContext(ctx).Model(&models.Invoice{}).
		Where("client_id = ? AND status = ? AND due_date < ?",
			clientID, models.InvoiceUnpaid, s.c.Today()).
		Count(&overdue).Error; err != nil || overdue > 0 {
		return
	}

	var services []models.Service
	if err := s.c.DB.WithContext(ctx).
		Where("client_id = ? AND status = ? AND suspend_reason LIKE ?",
			clientID, models.SvcSuspended, "%dem%").
		Find(&services).Error; err != nil {
		return
	}
	for _, svc := range services {
		if err := s.Unsuspend(ctx, svc.ID); err != nil {
			s.c.Log.Warn("otomatik aktifleştirme başarısız",
				"service_id", svc.ID, "error", err.Error())
		}
	}
}

// queueRetry parks a failed provisioning call for the retry task.
func (s *ProvisioningService) queueRetry(ctx context.Context, svc *models.Service, action string, cause error) {
	next := time.Now().Add(15 * time.Minute)
	entry := models.ModuleQueue{
		ServiceID:   svc.ID,
		ServiceType: "service",
		Action:      action,
		NextAttempt: &next,
		LastError:   cause.Error(),
		Attempts:    1,
	}
	var product models.Product
	if err := s.c.DB.WithContext(ctx).First(&product, svc.ProductID).Error; err == nil {
		entry.Module = product.ModuleName
	}

	// Collapse repeated failures of the same action onto one queue row.
	var existing models.ModuleQueue
	err := s.c.DB.WithContext(ctx).
		Where("service_id = ? AND action = ? AND completed = ?", svc.ID, action, false).
		First(&existing).Error
	if err == nil {
		now := time.Now()
		s.c.DB.WithContext(ctx).Model(&existing).Updates(map[string]any{
			"attempts": existing.Attempts + 1, "last_error": cause.Error(),
			"last_attempt": now, "next_attempt": backoff(existing.Attempts + 1),
		})
		return
	}
	if err := s.c.DB.WithContext(ctx).Create(&entry).Error; err != nil {
		s.c.Log.Warn("modül kuyruğu yazılamadı", "error", err)
	}
}

// backoff spaces retries out exponentially, capped at six hours.
func backoff(attempt int) time.Time {
	minutes := 15
	for i := 1; i < attempt && minutes < 360; i++ {
		minutes *= 2
	}
	if minutes > 360 {
		minutes = 360
	}
	return time.Now().Add(time.Duration(minutes) * time.Minute)
}

// RunQueue retries parked provisioning calls that are due.
func (s *ProvisioningService) RunQueue(ctx context.Context) (int, error) {
	var queue []models.ModuleQueue
	if err := s.c.DB.WithContext(ctx).
		Where("completed = ? AND next_attempt <= ? AND attempts < ?", false, time.Now(), 8).
		Limit(50).Find(&queue).Error; err != nil {
		return 0, httpx.FromDB(err)
	}

	processed := 0
	for _, item := range queue {
		var err error
		switch Action(item.Action) {
		case ActionCreate:
			err = s.Create(ctx, item.ServiceID)
		case ActionSuspend:
			err = s.Suspend(ctx, item.ServiceID, "Otomatik yeniden deneme")
		case ActionUnsuspend:
			err = s.Unsuspend(ctx, item.ServiceID)
		case ActionTerminate:
			err = s.Terminate(ctx, item.ServiceID)
		default:
			err = fmt.Errorf("bilinmeyen kuyruk işlemi: %s", item.Action)
		}

		now := time.Now()
		if err == nil {
			s.c.DB.WithContext(ctx).Model(&item).Updates(map[string]any{
				"completed": true, "last_attempt": now, "last_error": "",
			})
			processed++
			continue
		}
		s.c.DB.WithContext(ctx).Model(&item).Updates(map[string]any{
			"attempts": item.Attempts + 1, "last_attempt": now,
			"next_attempt": backoff(item.Attempts + 1), "last_error": err.Error(),
		})
	}
	return processed, nil
}

func (s *ProvisioningService) getService(ctx context.Context, id uint) (*models.Service, error) {
	var svc models.Service
	err := s.c.DB.WithContext(ctx).First(&svc, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, httpx.NotFound("Hizmet bulunamadı")
	}
	if err != nil {
		return nil, httpx.FromDB(err)
	}
	return &svc, nil
}

func (s *ProvisioningService) bumpServerCount(ctx context.Context, serverID *uint, delta int) {
	if serverID == nil || *serverID == 0 {
		return
	}
	s.c.DB.WithContext(ctx).Model(&models.Server{}).Where("id = ?", *serverID).
		Update("active_accounts", gorm.Expr("CASE WHEN active_accounts + ? < 0 THEN 0 ELSE active_accounts + ? END", delta, delta))
}

func (s *ProvisioningService) adminServiceURL(id uint) string {
	return s.c.Cfg.App.URL + "/admin/hizmetler/" + strconv.FormatUint(uint64(id), 10)
}

func flattenJSON(m models.JSONMap) map[string]string {
	out := map[string]string{}
	for k, v := range m {
		out[k] = fmt.Sprint(v)
	}
	return out
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
