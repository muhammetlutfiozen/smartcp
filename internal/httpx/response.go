// Package httpx contains HTTP transport helpers shared by every handler:
// consistent JSON envelopes, typed API errors and list pagination.
package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"gorm.io/gorm"
)

// Envelope is the standard success response body.
type Envelope struct {
	Data any            `json:"data"`
	Meta *PageMeta      `json:"meta,omitempty"`
	Msg  string         `json:"message,omitempty"`
	Ext  map[string]any `json:"extra,omitempty"`
}

// ErrorBody is the standard failure response body.
type ErrorBody struct {
	Error ErrorDetail `json:"error"`
}

// ErrorDetail describes a single API failure.
type ErrorDetail struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
	TraceID string            `json:"trace_id,omitempty"`
}

// APIError is an error carrying an HTTP status and a stable machine code.
type APIError struct {
	Status  int
	Code    string
	Message string
	Fields  map[string]string
	Err     error
}

func (e *APIError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Err)
	}
	return e.Message
}

func (e *APIError) Unwrap() error { return e.Err }

// Constructors for the error shapes used across the API.
func BadRequest(msg string) *APIError {
	return &APIError{http.StatusBadRequest, "bad_request", msg, nil, nil}
}
func Unauthorized(msg string) *APIError {
	return &APIError{http.StatusUnauthorized, "unauthorized", msg, nil, nil}
}
func Forbidden(msg string) *APIError {
	return &APIError{http.StatusForbidden, "forbidden", msg, nil, nil}
}
func NotFound(msg string) *APIError {
	return &APIError{http.StatusNotFound, "not_found", msg, nil, nil}
}
func Conflict(msg string) *APIError { return &APIError{http.StatusConflict, "conflict", msg, nil, nil} }
func TooMany(msg string) *APIError {
	return &APIError{http.StatusTooManyRequests, "rate_limited", msg, nil, nil}
}
func Internal(err error) *APIError {
	return &APIError{http.StatusInternalServerError, "internal_error", "Beklenmeyen bir hata oluştu", nil, err}
}
func Unprocessable(msg string, fields map[string]string) *APIError {
	return &APIError{http.StatusUnprocessableEntity, "validation_failed", msg, fields, nil}
}

// FromDB turns a database error into the right API error. A unique or foreign
// key violation is the operator's mistake, not a server fault, so it must not
// surface as an opaque 500.
func FromDB(err error) *APIError {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, gorm.ErrRecordNotFound):
		return NotFound("Kayıt bulunamadı")
	case errors.Is(err, gorm.ErrDuplicatedKey) || isDuplicate(err):
		return Conflict("Bu kayıt zaten var: benzersiz olması gereken bir alan çakışıyor")
	case errors.Is(err, gorm.ErrForeignKeyViolated):
		return Conflict("Bu kayıt başka kayıtlara bağlı olduğu için işlem yapılamadı")
	default:
		return Internal(err)
	}
}

// isDuplicate catches the drivers whose errors gorm does not translate.
func isDuplicate(err error) bool {
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "unique constraint") ||
		strings.Contains(text, "duplicate entry") ||
		strings.Contains(text, "duplicate key")
}

// JSON writes v as a JSON body with the given status code.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	_ = json.NewEncoder(w).Encode(v)
}

// OK writes a 200 response wrapping data in the standard envelope.
func OK(w http.ResponseWriter, data any) { JSON(w, http.StatusOK, Envelope{Data: data}) }

// Created writes a 201 response wrapping data in the standard envelope.
func Created(w http.ResponseWriter, data any) { JSON(w, http.StatusCreated, Envelope{Data: data}) }

// NoContent writes an empty 204 response.
func NoContent(w http.ResponseWriter) { w.WriteHeader(http.StatusNoContent) }

// Message writes a 200 response carrying only a human readable message.
func Message(w http.ResponseWriter, msg string) {
	JSON(w, http.StatusOK, Envelope{Data: map[string]any{"ok": true}, Msg: msg})
}

// List writes a paginated collection response.
func List(w http.ResponseWriter, items any, meta PageMeta) {
	JSON(w, http.StatusOK, Envelope{Data: items, Meta: &meta})
}

// Error renders err as a JSON problem body, mapping known error types to statuses.
func Error(w http.ResponseWriter, r *http.Request, err error) {
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		apiErr = Internal(err)
	}
	trace := TraceIDFrom(r.Context())
	if apiErr.Status >= 500 {
		LogError(r, apiErr)
	}
	JSON(w, apiErr.Status, ErrorBody{Error: ErrorDetail{
		Code:    apiErr.Code,
		Message: apiErr.Message,
		Fields:  apiErr.Fields,
		TraceID: trace,
	}})
}

// Decode reads and validates a JSON request body into dst.
func Decode(r *http.Request, dst any) error {
	if r.Body == nil {
		return BadRequest("İstek gövdesi boş")
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 8<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var synErr *json.SyntaxError
		var typeErr *json.UnmarshalTypeError
		switch {
		case errors.As(err, &synErr):
			return BadRequest(fmt.Sprintf("Geçersiz JSON (offset %d)", synErr.Offset))
		case errors.As(err, &typeErr):
			return Unprocessable("Alan tipi hatalı", map[string]string{
				typeErr.Field: fmt.Sprintf("%s tipinde olmalı", typeErr.Type.String()),
			})
		case errors.Is(err, io.EOF):
			return BadRequest("İstek gövdesi boş")
		case strings.HasPrefix(err.Error(), "json: unknown field "):
			f := strings.TrimPrefix(err.Error(), "json: unknown field ")
			return BadRequest("Bilinmeyen alan: " + strings.Trim(f, `"`))
		default:
			return BadRequest("İstek gövdesi çözümlenemedi")
		}
	}
	if err := Validate(dst); err != nil {
		return err
	}
	return nil
}

// QueryInt reads an integer query parameter with a default.
func QueryInt(r *http.Request, key string, def int) int {
	if v := r.URL.Query().Get(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

// QueryUint reads an unsigned integer query parameter; 0 means absent.
func QueryUint(r *http.Request, key string) uint {
	if v := r.URL.Query().Get(key); v != "" {
		if n, err := strconv.ParseUint(v, 10, 64); err == nil {
			return uint(n)
		}
	}
	return 0
}

// QueryBool reads a boolean query parameter with a default.
func QueryBool(r *http.Request, key string, def bool) bool {
	if v := r.URL.Query().Get(key); v != "" {
		b, err := strconv.ParseBool(v)
		if err == nil {
			return b
		}
	}
	return def
}

// QueryStr reads a trimmed string query parameter.
func QueryStr(r *http.Request, key string) string {
	return strings.TrimSpace(r.URL.Query().Get(key))
}
