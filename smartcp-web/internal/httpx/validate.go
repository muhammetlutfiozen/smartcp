package httpx

import (
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"sync"

	"github.com/go-playground/validator/v10"
)

var (
	validateOnce sync.Once
	validate     *validator.Validate
)

func instance() *validator.Validate {
	validateOnce.Do(func() {
		validate = validator.New(validator.WithRequiredStructEnabled())
		// Report errors against the JSON field name the client actually sent.
		validate.RegisterTagNameFunc(func(fld reflect.StructField) string {
			name := strings.SplitN(fld.Tag.Get("json"), ",", 2)[0]
			if name == "-" || name == "" {
				return fld.Name
			}
			return name
		})
	})
	return validate
}

// Validate runs struct tag validation, returning a 422 APIError with per field messages.
func Validate(v any) error {
	if v == nil {
		return nil
	}
	rv := reflect.ValueOf(v)
	for rv.Kind() == reflect.Ptr {
		if rv.IsNil() {
			return nil
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return nil
	}
	if err := instance().Struct(rv.Interface()); err != nil {
		var invalid *validator.InvalidValidationError
		if ok := asInvalid(err, &invalid); ok {
			return nil
		}
		fields := map[string]string{}
		var verrs validator.ValidationErrors
		if asValidation(err, &verrs) {
			for _, fe := range verrs {
				fields[fe.Field()] = describe(fe)
			}
		}
		return Unprocessable("Gönderilen veriler geçersiz", fields)
	}
	return nil
}

func asInvalid(err error, target **validator.InvalidValidationError) bool {
	e, ok := err.(*validator.InvalidValidationError)
	if ok {
		*target = e
	}
	return ok
}

func asValidation(err error, target *validator.ValidationErrors) bool {
	e, ok := err.(validator.ValidationErrors)
	if ok {
		*target = e
	}
	return ok
}

// describe renders a Turkish, human readable message for a failed rule.
func describe(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return "Bu alan zorunludur"
	case "email":
		return "Geçerli bir e-posta adresi giriniz"
	case "min":
		if fe.Kind() == reflect.String {
			return fmt.Sprintf("En az %s karakter olmalıdır", fe.Param())
		}
		return fmt.Sprintf("En az %s olmalıdır", fe.Param())
	case "max":
		if fe.Kind() == reflect.String {
			return fmt.Sprintf("En fazla %s karakter olabilir", fe.Param())
		}
		return fmt.Sprintf("En fazla %s olabilir", fe.Param())
	case "len":
		return fmt.Sprintf("%s karakter olmalıdır", fe.Param())
	case "oneof":
		return fmt.Sprintf("Şu değerlerden biri olmalıdır: %s", strings.ReplaceAll(fe.Param(), " ", ", "))
	case "gt":
		return fmt.Sprintf("%s değerinden büyük olmalıdır", fe.Param())
	case "gte":
		return fmt.Sprintf("%s değerinden küçük olamaz", fe.Param())
	case "lt":
		return fmt.Sprintf("%s değerinden küçük olmalıdır", fe.Param())
	case "lte":
		return fmt.Sprintf("%s değerinden büyük olamaz", fe.Param())
	case "url":
		return "Geçerli bir URL giriniz"
	case "uuid", "uuid4":
		return "Geçerli bir UUID giriniz"
	case "eqfield":
		return "Alanlar eşleşmiyor"
	case "alphanum":
		return "Sadece harf ve rakam içerebilir"
	case "numeric":
		return "Sayısal bir değer giriniz"
	case "iso4217":
		return "Geçerli bir para birimi kodu giriniz"
	case "hostname", "hostname_rfc1123", "fqdn":
		return "Geçerli bir alan adı giriniz"
	case "ip":
		return "Geçerli bir IP adresi giriniz"
	default:
		return "Geçersiz değer"
	}
}

// FormValue reads a trimmed multipart/form value.
func FormValue(r *http.Request, key string) string {
	return strings.TrimSpace(r.FormValue(key))
}
