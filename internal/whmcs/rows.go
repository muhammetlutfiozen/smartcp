package whmcs

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// row is one source record, keyed by lower-cased column name. Reading rows
// generically keeps the migration working across WHMCS versions, which add and
// remove columns between releases.
type row map[string]any

// fetch reads every row a query returns into generic maps.
func (m *Migrator) fetch(ctx context.Context, query string, args ...any) ([]row, error) {
	rows, err := m.query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	lower := make([]string, len(columns))
	for i, c := range columns {
		lower[i] = strings.ToLower(c)
	}

	var out []row
	for rows.Next() {
		values := make([]any, len(columns))
		holders := make([]any, len(columns))
		for i := range values {
			holders[i] = &values[i]
		}
		if err := rows.Scan(holders...); err != nil {
			return nil, err
		}
		record := make(row, len(columns))
		for i, name := range lower {
			record[name] = normalise(values[i])
		}
		out = append(out, record)
	}
	return out, rows.Err()
}

// fetchPaged streams a table in batches, calling fn for each chunk. Large
// WHMCS installations have millions of invoice items, so nothing is ever
// loaded whole.
func (m *Migrator) fetchPaged(ctx context.Context, table, orderBy string, fn func([]row) error) error {
	offset := 0
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		query := fmt.Sprintf("SELECT * FROM %s ORDER BY %s LIMIT %d OFFSET %d",
			table, orderBy, m.opts.BatchSize, offset)
		batch, err := m.fetch(ctx, query)
		if err != nil {
			return err
		}
		if len(batch) == 0 {
			return nil
		}
		if err := fn(batch); err != nil {
			return err
		}
		if len(batch) < m.opts.BatchSize {
			return nil
		}
		offset += len(batch)
	}
}

// normalise converts driver values into plain Go types.
func normalise(v any) any {
	switch t := v.(type) {
	case []byte:
		return string(t)
	case nil:
		return nil
	default:
		return v
	}
}

// Str returns a trimmed string column.
func (r row) Str(key string) string {
	v, ok := r[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case time.Time:
		return t.Format(time.RFC3339)
	case int64:
		return strconv.FormatInt(t, 10)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(t)
	default:
		return strings.TrimSpace(fmt.Sprint(t))
	}
}

// StrOr returns a string column with a fallback for empty values.
func (r row) StrOr(key, fallback string) string {
	if v := r.Str(key); v != "" {
		return v
	}
	return fallback
}

// First returns the first non-empty value among several candidate columns,
// which absorbs the column renames between WHMCS versions.
func (r row) First(keys ...string) string {
	for _, key := range keys {
		if v := r.Str(key); v != "" {
			return v
		}
	}
	return ""
}

// Int returns an integer column.
func (r row) Int(key string) int {
	switch t := r[key].(type) {
	case int64:
		return int(t)
	case float64:
		return int(t)
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(t))
		if err != nil {
			return 0
		}
		return n
	}
	return 0
}

// Uint returns an unsigned integer column.
func (r row) Uint(key string) uint {
	n := r.Int(key)
	if n < 0 {
		return 0
	}
	return uint(n)
}

// ID returns the primary key of the row.
func (r row) ID() uint { return r.Uint("id") }

// Bool returns a boolean column. WHMCS stores these as 0/1, "on"/"", or enums.
func (r row) Bool(key string) bool {
	switch t := r[key].(type) {
	case bool:
		return t
	case int64:
		return t != 0
	case float64:
		return t != 0
	case string:
		s := strings.ToLower(strings.TrimSpace(t))
		return s == "1" || s == "on" || s == "yes" || s == "y" || s == "true" || s == "enabled"
	}
	return false
}

// Money returns a decimal column.
func (r row) Money(key string) decimal.Decimal {
	switch t := r[key].(type) {
	case float64:
		return decimal.NewFromFloat(t)
	case int64:
		return decimal.NewFromInt(t)
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return decimal.Zero
		}
		d, err := decimal.NewFromString(s)
		if err != nil {
			return decimal.Zero
		}
		return d
	}
	return decimal.Zero
}

// Time returns a date column, or nil when the value is absent or the WHMCS
// zero date.
func (r row) Time(key string) *time.Time {
	v, ok := r[key]
	if !ok || v == nil {
		return nil
	}
	switch t := v.(type) {
	case time.Time:
		if t.IsZero() || t.Year() < 1970 {
			return nil
		}
		return &t
	case string:
		s := strings.TrimSpace(t)
		if s == "" || strings.HasPrefix(s, "0000-00-00") {
			return nil
		}
		for _, layout := range []string{
			"2006-01-02 15:04:05", "2006-01-02T15:04:05Z07:00",
			"2006-01-02", time.RFC3339,
		} {
			if parsed, err := time.Parse(layout, s); err == nil {
				if parsed.Year() < 1970 {
					return nil
				}
				return &parsed
			}
		}
	}
	return nil
}

// TimeOr returns a date column with a fallback.
func (r row) TimeOr(key string, fallback time.Time) time.Time {
	if t := r.Time(key); t != nil {
		return *t
	}
	return fallback
}

// List splits a comma separated column into a slice.
func (r row) List(key string) []string {
	raw := r.Str(key)
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Has reports whether the source table had a column at all.
func (r row) Has(key string) bool {
	_, ok := r[key]
	return ok
}

// nullString is a convenience for the rare typed scan.
type nullString = sql.NullString
