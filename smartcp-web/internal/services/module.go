package services

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/modules"
	"github.com/smartcp/smartcp/internal/secrets"
)

// ModuleService exposes module discovery and configuration to the admin area.
type ModuleService struct{ c *Container }

// ModuleView is a module's metadata plus its stored configuration state.
type ModuleView struct {
	modules.Meta
	Configured bool           `json:"configured"`
	Active     bool           `json:"active"`
	TestMode   bool           `json:"test_mode"`
	Settings   map[string]any `json:"settings,omitempty"`
	RecordID   uint           `json:"record_id,omitempty"`
}

// Catalogue lists every compiled module of a kind with its configuration state.
func (s *ModuleService) Catalogue(ctx context.Context, kind modules.Kind) ([]ModuleView, error) {
	metas := s.c.Registry.List(kind)
	out := make([]ModuleView, 0, len(metas))

	for _, meta := range metas {
		// Modules that declare no capabilities or fields leave the slices nil,
		// which encodes as null and has crashed the panel on .length before.
		if meta.Capabilities == nil {
			meta.Capabilities = []string{}
		}
		if meta.Fields == nil {
			meta.Fields = []modules.Field{}
		}
		view := ModuleView{Meta: meta}
		switch kind {
		case modules.KindGateway:
			var row models.Gateway
			if err := s.c.DB.WithContext(ctx).Where("module = ?", meta.Name).First(&row).Error; err == nil {
				view.Configured, view.Active, view.TestMode, view.RecordID = true, row.Active, row.TestMode, row.ID
				view.Settings = s.maskSettings(meta, row.Settings)
			}
		case modules.KindRegistrar:
			var row models.Registrar
			if err := s.c.DB.WithContext(ctx).Where("module = ?", meta.Name).First(&row).Error; err == nil {
				view.Configured, view.Active, view.TestMode, view.RecordID = true, row.Active, row.TestMode, row.ID
				view.Settings = s.maskSettings(meta, row.Settings)
			}
		case modules.KindAddon, modules.KindFraud, modules.KindNotification:
			var row models.AddonModule
			if err := s.c.DB.WithContext(ctx).Where("module = ?", meta.Name).First(&row).Error; err == nil {
				view.Configured, view.Active, view.RecordID = true, row.Active, row.ID
				view.Settings = s.maskSettings(meta, row.Settings)
			}
		case modules.KindServer:
			var count int64
			s.c.DB.WithContext(ctx).Model(&models.Server{}).
				Where("module = ?", meta.Name).Count(&count)
			view.Configured = count > 0
			view.Active = count > 0
		}
		out = append(out, view)
	}
	return out, nil
}

// maskSettings decrypts a stored configuration and masks its secrets, so the
// admin UI can show that a value exists without exposing it.
func (s *ModuleService) maskSettings(meta modules.Meta, stored models.JSONMap) map[string]any {
	decrypted := s.c.Cipher.DecryptMap(stored)
	sensitive := map[string]bool{}
	for _, f := range meta.Fields {
		if f.Sensitive || f.Type == modules.FieldPassword {
			sensitive[f.Name] = true
		}
	}

	out := make(map[string]any, len(decrypted))
	for key, value := range decrypted {
		if str, ok := value.(string); ok && (sensitive[key] || secrets.IsSensitiveKey(key)) {
			out[key] = secrets.Mask(str)
			continue
		}
		out[key] = value
	}
	return out
}

// SaveInput is a module configuration submission.
type SaveInput struct {
	Module   string         `json:"module" validate:"required"`
	Kind     string         `json:"kind" validate:"required"`
	Name     string         `json:"name"`
	Active   bool           `json:"active"`
	TestMode bool           `json:"test_mode"`
	Settings map[string]any `json:"settings"`
}

// Save writes a module's configuration, encrypting sensitive values.
// Masked values are treated as "unchanged" and never overwrite a real secret.
func (s *ModuleService) Save(ctx context.Context, in SaveInput) error {
	kind := modules.Kind(in.Kind)
	if kind == modules.KindServer {
		// Provisioning modules carry no shared configuration: their credentials
		// belong to individual server records. Writing one here would create a
		// row nothing ever reads.
		return httpx.BadRequest("Sunucu modülleri Sunucular sayfasından yapılandırılır")
	}
	meta, err := s.metaFor(kind, in.Module)
	if err != nil {
		return err
	}

	// Required fields must be present, unless already stored.
	existing := s.existingSettings(ctx, kind, in.Module)
	merged := map[string]any{}
	for k, v := range existing {
		merged[k] = v
	}
	for key, value := range in.Settings {
		if str, ok := value.(string); ok && isMasked(str) {
			continue // the operator did not retype the secret
		}
		merged[key] = value
	}
	// Required fields are enforced when a module is switched on, not when it is
	// saved. A half-filled module is a draft an operator comes back to — and a
	// migration that could not decrypt a secret still needs somewhere to put
	// everything it did recover.
	if in.Active {
		if err := missingRequired(meta, merged); err != nil {
			return err
		}
	}

	sensitive := func(key string) bool {
		for _, f := range meta.Fields {
			if f.Name == key {
				return f.Sensitive || f.Type == modules.FieldPassword
			}
		}
		return secrets.IsSensitiveKey(key)
	}
	encrypted, err := s.c.Cipher.EncryptMap(merged, sensitive)
	if err != nil {
		return httpx.FromDB(err)
	}
	name := in.Name
	if name == "" {
		name = meta.DisplayName
	}

	switch kind {
	case modules.KindGateway:
		var row models.Gateway
		err := s.c.DB.WithContext(ctx).Where("module = ?", in.Module).First(&row).Error
		row.Module, row.Name, row.Active, row.TestMode = in.Module, name, in.Active, in.TestMode
		row.Settings = models.JSONMap(encrypted)
		if row.DisplayName == "" {
			row.DisplayName = meta.DisplayName
		}
		if gw, ok := s.gatewayType(in.Module); ok {
			row.Type = string(gw)
		}
		if errors.Is(err, gorm.ErrRecordNotFound) {
			err = s.c.DB.WithContext(ctx).Create(&row).Error
		} else {
			err = s.c.DB.WithContext(ctx).Save(&row).Error
		}
		if err != nil {
			return httpx.FromDB(err)
		}
		if err := s.forceActive(ctx, &row, in.Active); err != nil {
			return err
		}

	case modules.KindRegistrar:
		var row models.Registrar
		err := s.c.DB.WithContext(ctx).Where("module = ?", in.Module).First(&row).Error
		row.Module, row.Name, row.Active, row.TestMode = in.Module, name, in.Active, in.TestMode
		row.Settings = models.JSONMap(encrypted)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			err = s.c.DB.WithContext(ctx).Create(&row).Error
		} else {
			err = s.c.DB.WithContext(ctx).Save(&row).Error
		}
		if err != nil {
			return httpx.FromDB(err)
		}
		if err := s.forceActive(ctx, &row, in.Active); err != nil {
			return err
		}

	default:
		var row models.AddonModule
		err := s.c.DB.WithContext(ctx).Where("module = ?", in.Module).First(&row).Error
		row.Module, row.Name, row.Active = in.Module, name, in.Active
		row.Version = meta.Version
		row.Settings = models.JSONMap(encrypted)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			err = s.c.DB.WithContext(ctx).Create(&row).Error
		} else {
			err = s.c.DB.WithContext(ctx).Save(&row).Error
		}
		if err != nil {
			return httpx.FromDB(err)
		}
	}

	if kind == modules.KindAddon && in.Active {
		if err := s.c.AddonModules.Activate(ctx, in.Module); err != nil {
			return err
		}
	}

	s.c.Activity.Recordf(ctx, "module.configure", "module", 0,
		"%s modülü yapılandırıldı (%s)", meta.DisplayName, in.Kind)
	return nil
}

func (s *ModuleService) gatewayType(name string) (modules.GatewayType, bool) {
	mod, err := s.c.Registry.Gateway(name)
	if err != nil {
		return "", false
	}
	return mod.Type(), true
}

func (s *ModuleService) existingSettings(ctx context.Context, kind modules.Kind, module string) map[string]any {
	switch kind {
	case modules.KindGateway:
		var row models.Gateway
		if err := s.c.DB.WithContext(ctx).Where("module = ?", module).First(&row).Error; err == nil {
			return s.c.Cipher.DecryptMap(row.Settings)
		}
	case modules.KindRegistrar:
		var row models.Registrar
		if err := s.c.DB.WithContext(ctx).Where("module = ?", module).First(&row).Error; err == nil {
			return s.c.Cipher.DecryptMap(row.Settings)
		}
	default:
		var row models.AddonModule
		if err := s.c.DB.WithContext(ctx).Where("module = ?", module).First(&row).Error; err == nil {
			return s.c.Cipher.DecryptMap(row.Settings)
		}
	}
	return map[string]any{}
}

func (s *ModuleService) metaFor(kind modules.Kind, name string) (modules.Meta, error) {
	for _, meta := range s.c.Registry.List(kind) {
		if meta.Name == name {
			return meta, nil
		}
	}
	return modules.Meta{}, httpx.NotFound("Modül bulunamadı: " + name)
}

// forceActive writes the active flag explicitly. Gateway and registrar rows
// declare `default:true`, and GORM omits a false bool from the INSERT when the
// column has a default — so a module saved as disabled would come back enabled.
func (s *ModuleService) forceActive(ctx context.Context, row any, active bool) error {
	if active {
		return nil
	}
	if err := s.c.DB.WithContext(ctx).Model(row).Update("active", false).Error; err != nil {
		return httpx.FromDB(err)
	}
	return nil
}

// missingRequired reports the first required field a configuration leaves
// empty, as the error the operator sees.
func missingRequired(meta modules.Meta, settings map[string]any) error {
	for _, field := range meta.Fields {
		if !field.Required {
			continue
		}
		if v, ok := settings[field.Name]; !ok || strings.TrimSpace(toStr(v)) == "" {
			return httpx.Unprocessable("Zorunlu alan eksik: "+field.Label,
				map[string]string{field.Name: "Bu alan zorunludur"})
		}
	}
	return nil
}

// isMasked reports whether a submitted value is the masked placeholder the UI
// renders for a stored secret.
func isMasked(s string) bool { return strings.HasPrefix(s, "••••") }

// Test verifies a configured module's credentials.
func (s *ModuleService) Test(ctx context.Context, kind, name string) (string, error) {
	switch modules.Kind(kind) {
	case modules.KindRegistrar:
		mod, cfg, err := s.c.Domains.registrarFor(ctx, name)
		if err != nil {
			return "", err
		}
		if err := mod.TestConnection(ctx, cfg); err != nil {
			return "", httpx.BadRequest("Bağlantı testi başarısız: " + err.Error())
		}
		return "Kayıt firması bağlantısı başarılı", nil

	case modules.KindNotification:
		mod, err := s.c.Registry.Notification(name)
		if err != nil {
			return "", httpx.NotFound(err.Error())
		}
		var row models.AddonModule
		if err := s.c.DB.WithContext(ctx).Where("module = ?", name).First(&row).Error; err != nil {
			return "", httpx.BadRequest("Önce modülü yapılandırın")
		}
		cfg := modules.NotificationConfig{
			Provider: name,
			Params:   modules.Params(s.c.Cipher.DecryptMap(row.Settings)),
		}
		if err := mod.Test(ctx, cfg); err != nil {
			return "", httpx.BadRequest("Test bildirimi gönderilemedi: " + err.Error())
		}
		return "Test bildirimi gönderildi", nil

	case modules.KindGateway:
		if _, _, err := s.c.Payments.gatewayConfig(ctx, name, 0); err != nil {
			return "", err
		}
		return "Ödeme modülü yapılandırması geçerli", nil

	case modules.KindFraud:
		mod, err := s.c.Registry.Fraud(name)
		if err != nil {
			return "", httpx.NotFound(err.Error())
		}
		var row models.AddonModule
		if err := s.c.DB.WithContext(ctx).Where("module = ?", name).First(&row).Error; err != nil {
			return "", httpx.BadRequest("Önce modülü yapılandırın")
		}
		// A harmless probe order: the point is to prove the credentials and
		// the rule set answer, not to judge this particular request.
		result, err := mod.Screen(ctx, modules.FraudRequest{
			Config: modules.FraudConfig{
				Module: name,
				Params: modules.Params(s.c.Cipher.DecryptMap(row.Settings)),
			},
			IPAddress: "8.8.8.8", Email: "test@example.com", Amount: "1",
			Currency: s.c.Pricing.Default(ctx).Code, Country: "TR",
		})
		if err != nil {
			return "", httpx.BadRequest("Risk taraması başarısız: " + err.Error())
		}
		return fmt.Sprintf("Risk taraması çalıştı (karar: %s, skor: %.0f)",
			result.Decision, result.Score), nil

	case modules.KindAddon:
		if _, err := s.c.Registry.Addon(name); err != nil {
			return "", httpx.NotFound(err.Error())
		}
		var row models.AddonModule
		if err := s.c.DB.WithContext(ctx).Where("module = ?", name).First(&row).Error; err != nil {
			return "", httpx.BadRequest("Önce modülü yapılandırın")
		}
		if err := s.c.AddonModules.Activate(ctx, name); err != nil {
			return "", err
		}
		return "Eklenti yapılandırması geçerli", nil

	case modules.KindServer:
		return "", httpx.BadRequest("Sunucu modülleri Sunucular sayfasından test edilir")

	default:
		return "", httpx.BadRequest("Bu modül tipi için test desteklenmiyor")
	}
}

// Toggle enables or disables a configured module.
func (s *ModuleService) Toggle(ctx context.Context, kind, name string, active bool) error {
	if active {
		// Save lets a draft through; switching one on is where a missing
		// credential has to be caught, before it reaches a customer.
		meta, err := s.metaFor(modules.Kind(kind), name)
		if err != nil {
			return err
		}
		if err := missingRequired(meta, s.existingSettings(ctx, modules.Kind(kind), name)); err != nil {
			return err
		}
	}

	switch modules.Kind(kind) {
	case modules.KindServer:
		return httpx.BadRequest("Sunucu modülleri Sunucular sayfasından yönetilir")

	case modules.KindAddon:
		if active {
			// Activation may fail (a missing dependency, an unreachable
			// service); the module then stays off rather than half enabled.
			if err := s.c.AddonModules.Activate(ctx, name); err != nil {
				return err
			}
		}
		if err := s.c.DB.WithContext(ctx).Model(&models.AddonModule{}).
			Where("module = ?", name).Update("active", active).Error; err != nil {
			return err
		}
		if !active {
			s.c.AddonModules.Deactivate(ctx, name)
		}
		return nil

	case modules.KindGateway:
		return s.c.DB.WithContext(ctx).Model(&models.Gateway{}).
			Where("module = ?", name).Update("active", active).Error
	case modules.KindRegistrar:
		return s.c.DB.WithContext(ctx).Model(&models.Registrar{}).
			Where("module = ?", name).Update("active", active).Error
	default:
		return s.c.DB.WithContext(ctx).Model(&models.AddonModule{}).
			Where("module = ?", name).Update("active", active).Error
	}
}

// WHMCSMapping reports, for every WHMCS module name Smart CP knows, which
// module replaces it. The migration tool and the admin UI both use this.
func (s *ModuleService) WHMCSMapping() map[string]map[string]string {
	out := map[string]map[string]string{}
	for _, kind := range []modules.Kind{modules.KindServer, modules.KindRegistrar,
		modules.KindGateway, modules.KindNotification, modules.KindFraud, modules.KindAddon} {
		mapping := map[string]string{}
		for _, meta := range s.c.Registry.List(kind) {
			for _, legacy := range meta.WHMCSEquivalent {
				if legacy != "" {
					mapping[legacy] = meta.Name
				}
			}
			mapping[meta.Name] = meta.Name
		}
		out[string(kind)] = mapping
	}
	return out
}
