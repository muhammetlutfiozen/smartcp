// Package models defines the Smart CP domain schema. Every entity that WHMCS
// exposes has a counterpart here, normalised and typed.
package models

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// MoneyType is the SQL column type used for every monetary value.
const MoneyType = "decimal(20,6)"

// Money is a fixed point monetary amount. Float is never used for money.
type Money = decimal.Decimal

// Zero is the neutral monetary amount.
func Zero() Money { return decimal.Zero }

// NewMoney builds a Money from a float, for module boundaries that only speak float.
func NewMoney(f float64) Money { return decimal.NewFromFloat(f) }

// ParseMoney parses a decimal string, returning zero for empty input.
func ParseMoney(s string) (Money, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return decimal.Zero, nil
	}
	return decimal.NewFromString(s)
}

// Base is embedded by every persisted entity.
type Base struct {
	ID        uint      `gorm:"primarykey" json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// SoftBase is embedded by entities that support soft deletion.
type SoftBase struct {
	Base
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

// JSONMap is a schema-less map persisted as a JSON text column.
type JSONMap map[string]any

// Value implements driver.Valuer.
func (m JSONMap) Value() (driver.Value, error) {
	if m == nil {
		return "{}", nil
	}
	b, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

// Scan implements sql.Scanner.
func (m *JSONMap) Scan(src any) error {
	if src == nil {
		*m = JSONMap{}
		return nil
	}
	var b []byte
	switch v := src.(type) {
	case []byte:
		b = v
	case string:
		b = []byte(v)
	default:
		return fmt.Errorf("models: cannot scan %T into JSONMap", src)
	}
	if len(b) == 0 {
		*m = JSONMap{}
		return nil
	}
	return json.Unmarshal(b, m)
}

// GormDataType keeps the column portable across drivers.
func (JSONMap) GormDataType() string { return "text" }

// Get returns a string value from the map.
func (m JSONMap) Get(key string) string {
	if m == nil {
		return ""
	}
	switch v := m[key].(type) {
	case string:
		return v
	case fmt.Stringer:
		return v.String()
	case nil:
		return ""
	default:
		return fmt.Sprint(v)
	}
}

// StringList is a slice of strings persisted as a JSON text column.
type StringList []string

// Value implements driver.Valuer.
func (s StringList) Value() (driver.Value, error) {
	if s == nil {
		return "[]", nil
	}
	b, err := json.Marshal(s)
	return string(b), err
}

// Scan implements sql.Scanner.
func (s *StringList) Scan(src any) error {
	if src == nil {
		*s = nil
		return nil
	}
	var b []byte
	switch v := src.(type) {
	case []byte:
		b = v
	case string:
		b = []byte(v)
	default:
		return fmt.Errorf("models: cannot scan %T into StringList", src)
	}
	if len(b) == 0 {
		*s = nil
		return nil
	}
	// Tolerate legacy comma separated values coming from WHMCS imports.
	if b[0] != '[' {
		*s = strings.Split(string(b), ",")
		return nil
	}
	return json.Unmarshal(b, s)
}

// GormDataType keeps the column portable across drivers.
func (StringList) GormDataType() string { return "text" }

// Contains reports whether the list holds v.
func (s StringList) Contains(v string) bool {
	for _, item := range s {
		if item == v {
			return true
		}
	}
	return false
}

// BillingCycle enumerates the recurring periods a product can be sold on.
type BillingCycle string

// Supported billing cycles, matching the WHMCS set.
const (
	CycleOneTime      BillingCycle = "onetime"
	CycleMonthly      BillingCycle = "monthly"
	CycleQuarterly    BillingCycle = "quarterly"
	CycleSemiAnnually BillingCycle = "semiannually"
	CycleAnnually     BillingCycle = "annually"
	CycleBiennially   BillingCycle = "biennially"
	CycleTriennially  BillingCycle = "triennially"
	CycleFree         BillingCycle = "free"
)

// Months returns the number of months in the cycle; one time and free are 0.
func (c BillingCycle) Months() int {
	switch c {
	case CycleMonthly:
		return 1
	case CycleQuarterly:
		return 3
	case CycleSemiAnnually:
		return 6
	case CycleAnnually:
		return 12
	case CycleBiennially:
		return 24
	case CycleTriennially:
		return 36
	default:
		return 0
	}
}

// Recurring reports whether the cycle renews.
func (c BillingCycle) Recurring() bool { return c.Months() > 0 }

// Next advances from a date by one cycle.
func (c BillingCycle) Next(from time.Time) time.Time {
	m := c.Months()
	if m == 0 {
		return from
	}
	return from.AddDate(0, m, 0)
}

// Label renders a Turkish human readable cycle name.
func (c BillingCycle) Label() string {
	switch c {
	case CycleMonthly:
		return "Aylık"
	case CycleQuarterly:
		return "3 Aylık"
	case CycleSemiAnnually:
		return "6 Aylık"
	case CycleAnnually:
		return "Yıllık"
	case CycleBiennially:
		return "2 Yıllık"
	case CycleTriennially:
		return "3 Yıllık"
	case CycleFree:
		return "Ücretsiz"
	default:
		return "Tek Seferlik"
	}
}

// AllBillingCycles lists every supported cycle in display order.
func AllBillingCycles() []BillingCycle {
	return []BillingCycle{CycleOneTime, CycleMonthly, CycleQuarterly, CycleSemiAnnually,
		CycleAnnually, CycleBiennially, CycleTriennially, CycleFree}
}

// ParseBillingCycle maps a WHMCS or API cycle string onto a BillingCycle.
func ParseBillingCycle(s string) (BillingCycle, error) {
	switch strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), " ", "")) {
	case "onetime", "one-time", "once":
		return CycleOneTime, nil
	case "monthly":
		return CycleMonthly, nil
	case "quarterly":
		return CycleQuarterly, nil
	case "semiannually", "semi-annually":
		return CycleSemiAnnually, nil
	case "annually", "yearly":
		return CycleAnnually, nil
	case "biennially":
		return CycleBiennially, nil
	case "triennially":
		return CycleTriennially, nil
	case "free", "freeaccount":
		return CycleFree, nil
	default:
		return "", errors.New("bilinmeyen faturalama dönemi: " + s)
	}
}
