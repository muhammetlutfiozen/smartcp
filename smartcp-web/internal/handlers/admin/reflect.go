package admin

import "reflect"

// readIDField extracts the ID field from a model, including one promoted
// through an embedded Base struct.
func readIDField(v any) uint {
	rv := reflect.ValueOf(v)
	for rv.Kind() == reflect.Ptr {
		if rv.IsNil() {
			return 0
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return 0
	}
	field := rv.FieldByName("ID")
	if !field.IsValid() || !field.CanUint() {
		return 0
	}
	return uint(field.Uint())
}
