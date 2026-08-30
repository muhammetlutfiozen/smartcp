package services

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
)

// CustomFieldService renders, validates and stores the admin-defined extra
// fields that appear on client accounts, products, domains and tickets.
type CustomFieldService struct{ c *Container }

// FieldDefinition is a custom field prepared for a form, with its current value.
type FieldDefinition struct {
	models.CustomField
	Value string `json:"value"`
}

// Definitions lists the fields that apply to a record type. relID narrows
// product or department specific fields; zero means "all".
func (s *CustomFieldService) Definitions(ctx context.Context, fieldType string, relID uint, adminView bool) ([]models.CustomField, error) {
	query := s.c.DB.WithContext(ctx).Where("type = ?", fieldType)
	if relID > 0 {
		query = query.Where("rel_id = ? OR rel_id = 0", relID)
	}
	if !adminView {
		query = query.Where("admin_only = ?", false)
	}

	var fields []models.CustomField
	if err := query.Order("sort_order asc, id asc").Find(&fields).Error; err != nil {
		return nil, httpx.Internal(err)
	}
	return fields, nil
}

// ForRecord returns the definitions with the values stored against one record.
func (s *CustomFieldService) ForRecord(ctx context.Context, fieldType string, relID, recordID uint, adminView bool) ([]FieldDefinition, error) {
	fields, err := s.Definitions(ctx, fieldType, relID, adminView)
	if err != nil {
		return nil, err
	}
	if len(fields) == 0 {
		return nil, nil
	}

	ids := make([]uint, 0, len(fields))
	for _, field := range fields {
		ids = append(ids, field.ID)
	}

	var values []models.CustomFieldValue
	s.c.DB.WithContext(ctx).
		Where("field_id IN ? AND rel_id = ?", ids, recordID).Find(&values)

	byField := make(map[uint]string, len(values))
	for _, value := range values {
		byField[value.FieldID] = value.Value
	}

	out := make([]FieldDefinition, 0, len(fields))
	for _, field := range fields {
		out = append(out, FieldDefinition{CustomField: field, Value: byField[field.ID]})
	}
	return out, nil
}

// Validate checks submitted values against each field's rules, returning the
// per-field messages the API's 422 response expects.
func (s *CustomFieldService) Validate(ctx context.Context, fieldType string, relID uint, values map[string]string) error {
	fields, err := s.Definitions(ctx, fieldType, relID, false)
	if err != nil {
		return err
	}

	problems := map[string]string{}
	for _, field := range fields {
		key := strconv.FormatUint(uint64(field.ID), 10)
		value := strings.TrimSpace(values[key])

		if field.Required && value == "" {
			problems[key] = field.FieldName + " alanı zorunludur"
			continue
		}
		if value == "" {
			continue
		}

		switch field.FieldType {
		case "dropdown", "radio":
			if len(field.Options) > 0 && !field.Options.Contains(value) {
				problems[key] = "Geçersiz seçim"
			}
		case "tickbox":
			if value != "on" && value != "1" && value != "true" && value != "0" && value != "false" {
				problems[key] = "Geçersiz değer"
			}
		case "link":
			if !strings.HasPrefix(value, "http://") && !strings.HasPrefix(value, "https://") {
				problems[key] = "Geçerli bir adres giriniz (http:// veya https://)"
			}
		}

		// An admin supplied pattern is applied last so it can tighten any type.
		if field.Regexpr != "" {
			pattern, compileErr := regexp.Compile(field.Regexpr)
			if compileErr != nil {
				s.c.Log.Warn("özel alan deseni derlenemedi",
					"field", field.FieldName, "error", compileErr.Error())
			} else if !pattern.MatchString(value) {
				problems[key] = field.FieldName + " biçimi geçersiz"
			}
		}
	}

	if len(problems) > 0 {
		return httpx.Unprocessable("Ek alanlar geçersiz", problems)
	}
	return nil
}

// Save writes the submitted values for one record, replacing what was there.
func (s *CustomFieldService) Save(ctx context.Context, recordID uint, values map[string]string) error {
	for rawID, value := range values {
		fieldID, err := strconv.ParseUint(rawID, 10, 64)
		if err != nil {
			continue
		}

		var existing models.CustomFieldValue
		found := s.c.DB.WithContext(ctx).
			Where("field_id = ? AND rel_id = ?", fieldID, recordID).
			First(&existing).Error == nil

		if found {
			if err := s.c.DB.WithContext(ctx).Model(&existing).
				Update("value", value).Error; err != nil {
				return httpx.Internal(err)
			}
			continue
		}
		row := models.CustomFieldValue{FieldID: uint(fieldID), RelID: recordID, Value: value}
		if err := s.c.DB.WithContext(ctx).Create(&row).Error; err != nil {
			return httpx.Internal(err)
		}
	}
	return nil
}

// Flatten renders a record's custom fields as a label/value map, which is what
// e-mail templates and module payloads consume.
func (s *CustomFieldService) Flatten(ctx context.Context, fieldType string, relID, recordID uint) map[string]string {
	definitions, err := s.ForRecord(ctx, fieldType, relID, recordID, true)
	if err != nil {
		return map[string]string{}
	}
	out := make(map[string]string, len(definitions))
	for _, field := range definitions {
		if field.Value != "" {
			out[field.FieldName] = field.Value
		}
	}
	return out
}
