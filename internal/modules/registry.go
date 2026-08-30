package modules

import (
	"fmt"
	"sort"
	"sync"
)

// Registry holds every module compiled into the binary. Modules register
// themselves from an init function in their own package.
type Registry struct {
	mu         sync.RWMutex
	servers    map[string]ServerModule
	registrars map[string]RegistrarModule
	gateways   map[string]GatewayModule
	notifiers  map[string]NotificationModule
	fraud      map[string]FraudModule
	addons     map[string]AddonModule
}

// Default is the process wide registry.
var Default = NewRegistry()

// NewRegistry builds an empty registry.
func NewRegistry() *Registry {
	return &Registry{
		servers:    map[string]ServerModule{},
		registrars: map[string]RegistrarModule{},
		gateways:   map[string]GatewayModule{},
		notifiers:  map[string]NotificationModule{},
		fraud:      map[string]FraudModule{},
		addons:     map[string]AddonModule{},
	}
}

// RegisterServer adds a provisioning module. It panics on a duplicate name,
// which can only happen through a programming error at init time.
func RegisterServer(m ServerModule) { Default.RegisterServer(m) }

// RegisterServer adds a provisioning module to this registry.
func (r *Registry) RegisterServer(m ServerModule) {
	r.mu.Lock()
	defer r.mu.Unlock()
	name := m.Meta().Name
	if _, dup := r.servers[name]; dup {
		panic("modules: duplicate server module " + name)
	}
	r.servers[name] = m
}

// RegisterRegistrar adds a registrar module.
func RegisterRegistrar(m RegistrarModule) { Default.RegisterRegistrar(m) }

// RegisterRegistrar adds a registrar module to this registry.
func (r *Registry) RegisterRegistrar(m RegistrarModule) {
	r.mu.Lock()
	defer r.mu.Unlock()
	name := m.Meta().Name
	if _, dup := r.registrars[name]; dup {
		panic("modules: duplicate registrar module " + name)
	}
	r.registrars[name] = m
}

// RegisterGateway adds a payment module.
func RegisterGateway(m GatewayModule) { Default.RegisterGateway(m) }

// RegisterGateway adds a payment module to this registry.
func (r *Registry) RegisterGateway(m GatewayModule) {
	r.mu.Lock()
	defer r.mu.Unlock()
	name := m.Meta().Name
	if _, dup := r.gateways[name]; dup {
		panic("modules: duplicate gateway module " + name)
	}
	r.gateways[name] = m
}

// RegisterNotification adds a notification provider.
func RegisterNotification(m NotificationModule) { Default.RegisterNotification(m) }

// RegisterNotification adds a notification provider to this registry.
func (r *Registry) RegisterNotification(m NotificationModule) {
	r.mu.Lock()
	defer r.mu.Unlock()
	name := m.Meta().Name
	if _, dup := r.notifiers[name]; dup {
		panic("modules: duplicate notification module " + name)
	}
	r.notifiers[name] = m
}

// RegisterFraud adds a fraud screening module.
func RegisterFraud(m FraudModule) { Default.RegisterFraud(m) }

// RegisterFraud adds a fraud screening module to this registry.
func (r *Registry) RegisterFraud(m FraudModule) {
	r.mu.Lock()
	defer r.mu.Unlock()
	name := m.Meta().Name
	if _, dup := r.fraud[name]; dup {
		panic("modules: duplicate fraud module " + name)
	}
	r.fraud[name] = m
}

// RegisterAddon adds an addon module.
func RegisterAddon(m AddonModule) { Default.RegisterAddon(m) }

// RegisterAddon adds an addon module to this registry.
func (r *Registry) RegisterAddon(m AddonModule) {
	r.mu.Lock()
	defer r.mu.Unlock()
	name := m.Meta().Name
	if _, dup := r.addons[name]; dup {
		panic("modules: duplicate addon module " + name)
	}
	r.addons[name] = m
}

// Server looks up a provisioning module by name.
func (r *Registry) Server(name string) (ServerModule, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	m, ok := r.servers[name]
	if !ok {
		return nil, fmt.Errorf("modules: sunucu modülü bulunamadı: %s", name)
	}
	return m, nil
}

// Registrar looks up a registrar module by name.
func (r *Registry) Registrar(name string) (RegistrarModule, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	m, ok := r.registrars[name]
	if !ok {
		return nil, fmt.Errorf("modules: kayıt firması modülü bulunamadı: %s", name)
	}
	return m, nil
}

// Gateway looks up a payment module by name.
func (r *Registry) Gateway(name string) (GatewayModule, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	m, ok := r.gateways[name]
	if !ok {
		return nil, fmt.Errorf("modules: ödeme modülü bulunamadı: %s", name)
	}
	return m, nil
}

// Notification looks up a notification provider by name.
func (r *Registry) Notification(name string) (NotificationModule, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	m, ok := r.notifiers[name]
	if !ok {
		return nil, fmt.Errorf("modules: bildirim modülü bulunamadı: %s", name)
	}
	return m, nil
}

// Fraud looks up a fraud module by name.
func (r *Registry) Fraud(name string) (FraudModule, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	m, ok := r.fraud[name]
	if !ok {
		return nil, fmt.Errorf("modules: dolandırıcılık modülü bulunamadı: %s", name)
	}
	return m, nil
}

// Addon looks up an addon module by name.
func (r *Registry) Addon(name string) (AddonModule, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	m, ok := r.addons[name]
	if !ok {
		return nil, fmt.Errorf("modules: eklenti modülü bulunamadı: %s", name)
	}
	return m, nil
}

// List returns the metadata of every module of a kind, sorted by display name.
func (r *Registry) List(kind Kind) []Meta {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []Meta
	switch kind {
	case KindServer:
		for _, m := range r.servers {
			out = append(out, m.Meta())
		}
	case KindRegistrar:
		for _, m := range r.registrars {
			out = append(out, m.Meta())
		}
	case KindGateway:
		for _, m := range r.gateways {
			out = append(out, m.Meta())
		}
	case KindNotification:
		for _, m := range r.notifiers {
			out = append(out, m.Meta())
		}
	case KindFraud:
		for _, m := range r.fraud {
			out = append(out, m.Meta())
		}
	case KindAddon:
		for _, m := range r.addons {
			out = append(out, m.Meta())
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DisplayName < out[j].DisplayName })
	return out
}

// All returns every registered module's metadata, grouped by kind.
func (r *Registry) All() map[Kind][]Meta {
	return map[Kind][]Meta{
		KindServer:       r.List(KindServer),
		KindRegistrar:    r.List(KindRegistrar),
		KindGateway:      r.List(KindGateway),
		KindNotification: r.List(KindNotification),
		KindFraud:        r.List(KindFraud),
		KindAddon:        r.List(KindAddon),
	}
}

// Count returns the total number of registered modules.
func (r *Registry) Count() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.servers) + len(r.registrars) + len(r.gateways) +
		len(r.notifiers) + len(r.fraud) + len(r.addons)
}

// ResolveWHMCS maps a WHMCS module name onto the Smart CP module that replaces
// it. It is used by the migration tool to rewrite servers, products, registrars
// and gateways. The second return value reports whether a mapping was found.
func (r *Registry) ResolveWHMCS(kind Kind, whmcsName string) (string, bool) {
	for _, meta := range r.List(kind) {
		if meta.Name == whmcsName {
			return meta.Name, true
		}
		for _, eq := range meta.WHMCSEquivalent {
			if eq == whmcsName {
				return meta.Name, true
			}
		}
	}
	return "", false
}
