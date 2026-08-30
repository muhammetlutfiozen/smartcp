package addon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/smartcp/smartcp/internal/modules"
)

// errNoStore is returned when an addon is called without the host's store,
// which only happens if a caller builds an AddonConfig by hand.
var errNoStore = errors.New("eklenti deposu kullanılamıyor")

// load reads one document and decodes it into out.
func load[T any](ctx context.Context, cfg modules.AddonConfig, collection, key string, out *T) (bool, error) {
	if cfg.Store == nil {
		return false, errNoStore
	}
	record, ok, err := cfg.Store.Get(ctx, collection, key)
	if err != nil || !ok {
		return false, err
	}
	return true, decode(record.Data, out)
}

// loadAll reads a whole collection, skipping any document that no longer
// matches the current shape rather than failing the entire listing.
func loadAll[T any](ctx context.Context, cfg modules.AddonConfig, collection string) ([]T, error) {
	if cfg.Store == nil {
		return nil, errNoStore
	}
	records, err := cfg.Store.List(ctx, collection)
	if err != nil {
		return nil, err
	}
	out := make([]T, 0, len(records))
	for _, record := range records {
		var item T
		if err := decode(record.Data, &item); err != nil {
			continue
		}
		out = append(out, item)
	}
	return out, nil
}

// save writes one document.
func save[T any](ctx context.Context, cfg modules.AddonConfig, collection, key string, value T) error {
	if cfg.Store == nil {
		return errNoStore
	}
	data, err := encode(value)
	if err != nil {
		return err
	}
	return cfg.Store.Put(ctx, collection, key, data)
}

// decode moves a stored document into a typed struct. It round-trips through
// JSON because the store holds whatever the database returned, where numbers
// are float64 and times are strings.
func decode(data map[string]any, out any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

func encode(value any) (map[string]any, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	out := map[string]any{}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ------------------------------------------------------------ payload helpers

// str reads a string field from an action payload.
func str(payload map[string]any, key string) string {
	if payload == nil {
		return ""
	}
	value, ok := payload[key]
	if !ok || value == nil {
		return ""
	}
	if s, ok := value.(string); ok {
		return strings.TrimSpace(s)
	}
	return strings.TrimSpace(fmt.Sprint(value))
}

// list reads a string list, accepting either a JSON array or a comma or
// newline separated string, which is what a text field in the UI produces.
func list(payload map[string]any, key string) []string {
	if payload == nil {
		return nil
	}
	switch value := payload[key].(type) {
	case []string:
		return clean(value)
	case []any:
		out := make([]string, 0, len(value))
		for _, item := range value {
			out = append(out, fmt.Sprint(item))
		}
		return clean(out)
	case string:
		return clean(strings.FieldsFunc(value, func(r rune) bool {
			return r == ',' || r == '\n' || r == ';'
		}))
	}
	return nil
}

func clean(in []string) []string {
	out := make([]string, 0, len(in))
	for _, item := range in {
		if trimmed := strings.ToLower(strings.TrimSpace(item)); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func num(payload map[string]any, key string) float64 {
	if payload == nil {
		return 0
	}
	switch value := payload[key].(type) {
	case float64:
		return value
	case int:
		return float64(value)
	case string:
		var f float64
		if _, err := fmt.Sscanf(strings.TrimSpace(value), "%g", &f); err == nil {
			return f
		}
	}
	return 0
}

func boolean(payload map[string]any, key string) bool {
	if payload == nil {
		return false
	}
	switch value := payload[key].(type) {
	case bool:
		return value
	case string:
		v := strings.ToLower(strings.TrimSpace(value))
		return v == "1" || v == "true" || v == "on" || v == "evet"
	case float64:
		return value != 0
	}
	return false
}

// date reads an ISO date (YYYY-MM-DD or RFC3339) from a payload.
func date(payload map[string]any, key string) (time.Time, bool) {
	raw := str(payload, key)
	if raw == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04", "2006-01-02"} {
		if parsed, err := time.Parse(layout, raw); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

func toUint(v any) uint {
	switch t := v.(type) {
	case float64:
		return uint(t)
	case int:
		return uint(t)
	case uint:
		return t
	case string:
		var n uint
		if _, err := fmt.Sscanf(strings.TrimSpace(t), "%d", &n); err == nil {
			return n
		}
	}
	return 0
}

func contains(list []string, v string) bool {
	for _, item := range list {
		if strings.EqualFold(item, v) {
			return true
		}
	}
	return false
}

func now(cfg modules.AddonConfig) time.Time {
	if cfg.Host != nil {
		return cfg.Host.Now()
	}
	return time.Now()
}
