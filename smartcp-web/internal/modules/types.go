// Package modules defines the Smart CP extension contracts. Every WHMCS module
// category has a counterpart interface here: provisioning (server), registrar,
// payment gateway, notification provider, fraud screening and addon modules.
package modules

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Kind classifies a module.
type Kind string

// Module categories.
const (
	KindServer       Kind = "server"
	KindRegistrar    Kind = "registrar"
	KindGateway      Kind = "gateway"
	KindNotification Kind = "notification"
	KindFraud        Kind = "fraud"
	KindAddon        Kind = "addon"
)

// Common module errors.
var (
	// ErrNotSupported marks an optional capability a module does not implement.
	ErrNotSupported = errors.New("bu modül bu işlemi desteklemiyor")
	// ErrNotConfigured marks missing or incomplete module credentials.
	ErrNotConfigured = errors.New("modül yapılandırması eksik")
	// ErrRemote wraps a failure reported by the remote system.
	ErrRemote = errors.New("uzak sistem hatası")
)

// RemoteError describes a failure returned by a third party API.
type RemoteError struct {
	Module  string
	Action  string
	Code    string
	Message string
	Status  int
}

func (e *RemoteError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("%s.%s: [%s] %s", e.Module, e.Action, e.Code, e.Message)
	}
	return fmt.Sprintf("%s.%s: %s", e.Module, e.Action, e.Message)
}

func (e *RemoteError) Unwrap() error { return ErrRemote }

// Remote builds a RemoteError.
func Remote(module, action, msg string) error {
	return &RemoteError{Module: module, Action: action, Message: msg}
}

// FieldType enumerates the config field widgets rendered in the admin UI.
type FieldType string

// Config field widgets.
const (
	FieldText     FieldType = "text"
	FieldPassword FieldType = "password"
	FieldTextarea FieldType = "textarea"
	FieldCheckbox FieldType = "checkbox"
	FieldDropdown FieldType = "dropdown"
	FieldNumber   FieldType = "number"
)

// Field describes one configurable module setting.
type Field struct {
	Name        string    `json:"name"`
	Label       string    `json:"label"`
	Type        FieldType `json:"type"`
	Default     string    `json:"default,omitempty"`
	Description string    `json:"description,omitempty"`
	Options     []string  `json:"options,omitempty"`
	Required    bool      `json:"required"`
	Sensitive   bool      `json:"sensitive"` // stored encrypted, masked in responses
}

// Meta describes a module to the admin UI and the registry.
type Meta struct {
	Name         string   `json:"name"` // stable identifier, e.g. "cpanel"
	DisplayName  string   `json:"display_name"`
	Kind         Kind     `json:"kind"`
	Version      string   `json:"version"`
	Author       string   `json:"author"`
	Description  string   `json:"description"`
	Fields       []Field  `json:"fields"`
	Capabilities []string `json:"capabilities"`
	// WHMCSEquivalent names the WHMCS module this one replaces, which the
	// migration tool uses to remap products, servers and registrars.
	WHMCSEquivalent []string `json:"whmcs_equivalent,omitempty"`
}

// Supports reports whether the module advertises a capability.
func (m Meta) Supports(cap string) bool {
	for _, c := range m.Capabilities {
		if c == cap {
			return true
		}
	}
	return false
}

// Params is a decoded module configuration map with typed accessors.
type Params map[string]any

// Str returns a string setting.
func (p Params) Str(key string) string {
	if p == nil {
		return ""
	}
	switch v := p[key].(type) {
	case string:
		return v
	case nil:
		return ""
	case bool:
		return strconv.FormatBool(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case int:
		return strconv.Itoa(v)
	default:
		return fmt.Sprint(v)
	}
}

// StrOr returns a string setting with a fallback for empty values.
func (p Params) StrOr(key, def string) string {
	if v := strings.TrimSpace(p.Str(key)); v != "" {
		return v
	}
	return def
}

// Int returns an integer setting.
func (p Params) Int(key string, def int) int {
	switch v := p[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return n
		}
	}
	return def
}

// Bool returns a boolean setting.
func (p Params) Bool(key string) bool {
	switch v := p[key].(type) {
	case bool:
		return v
	case string:
		b, err := strconv.ParseBool(strings.TrimSpace(v))
		return err == nil && b
	case float64:
		return v != 0
	case int:
		return v != 0
	}
	return false
}

// Require verifies that every listed key holds a non-empty value.
func (p Params) Require(keys ...string) error {
	var missing []string
	for _, k := range keys {
		if strings.TrimSpace(p.Str(k)) == "" {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%w: %s", ErrNotConfigured, strings.Join(missing, ", "))
	}
	return nil
}

// Merge overlays other on top of p, returning a new map.
func (p Params) Merge(other Params) Params {
	out := make(Params, len(p)+len(other))
	for k, v := range p {
		out[k] = v
	}
	for k, v := range other {
		out[k] = v
	}
	return out
}
