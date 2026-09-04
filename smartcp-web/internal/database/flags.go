package database

import (
	"reflect"
	"strings"
	"sync"

	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

// clearedFlag is one boolean column the caller set to false while the column
// itself defaults to true.
type clearedFlag struct {
	column string
	index  []int
}

// CreateWithFlags inserts a record and then writes back the boolean columns
// GORM left out of the INSERT.
//
// GORM skips a zero-valued field when its column declares a default, so a bool
// tagged `default:true` that the operator cleared is never sent and the column
// takes the default instead: a product saved as untaxed comes back taxed, a
// server saved without SSL comes back secure. Updating an existing row does not
// have the problem — only creation does, which is why this exists rather than a
// change to every model.
func CreateWithFlags(db *gorm.DB, record any) error {
	// Read the cleared flags first: Create writes the column defaults back into
	// the struct, so afterwards there is no trace of what the caller asked for.
	cleared := clearedDefaultBools(db, record)

	// Each step takes its own session: a *gorm.DB carries the conditions of the
	// statement it just ran, and reusing it would apply them to the update.
	if err := db.Session(&gorm.Session{}).Create(record).Error; err != nil {
		return err
	}
	if len(cleared) == 0 {
		return nil
	}

	corrections := make(map[string]any, len(cleared))
	for _, flag := range cleared {
		corrections[flag.column] = false
	}
	if err := db.Session(&gorm.Session{}).Model(record).Updates(corrections).Error; err != nil {
		return err
	}

	// Bring the struct back in step with the row: callers echo it straight back
	// to the browser.
	restore(record, cleared)
	return nil
}

// clearedDefaultBools lists the fields whose value is false while their column
// defaults to true.
func clearedDefaultBools(db *gorm.DB, record any) []clearedFlag {
	value := structValue(record)
	if !value.IsValid() {
		return nil
	}
	parsed, err := schema.Parse(record, &sync.Map{}, db.NamingStrategy)
	if err != nil {
		return nil
	}

	var out []clearedFlag
	for _, field := range parsed.Fields {
		if field.FieldType.Kind() != reflect.Bool || !field.HasDefaultValue {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(field.DefaultValue), "true") {
			continue
		}
		current := value.FieldByIndex(field.StructField.Index)
		if current.Kind() == reflect.Bool && !current.Bool() {
			out = append(out, clearedFlag{column: field.DBName, index: field.StructField.Index})
		}
	}
	return out
}

// restore writes the corrected values back into the struct.
func restore(record any, cleared []clearedFlag) {
	value := structValue(record)
	if !value.IsValid() {
		return
	}
	for _, flag := range cleared {
		target := value.FieldByIndex(flag.index)
		if target.Kind() == reflect.Bool && target.CanSet() {
			target.SetBool(false)
		}
	}
}

// structValue unwraps a pointer to the addressable struct behind it.
func structValue(record any) reflect.Value {
	value := reflect.ValueOf(record)
	for value.Kind() == reflect.Ptr {
		if value.IsNil() {
			return reflect.Value{}
		}
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return reflect.Value{}
	}
	return value
}
