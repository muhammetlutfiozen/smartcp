package admin

import (
	"net/http"

	"gorm.io/gorm"

	"github.com/smartcp/smartcp/internal/database"
	"github.com/smartcp/smartcp/internal/handlers"
	"github.com/smartcp/smartcp/internal/httpx"
)

// crudOptions configures the generic admin CRUD helpers, which back the many
// simple reference-data screens (departments, categories, tax rules, and so on).
type crudOptions struct {
	// Entity is the audit trail entity name.
	Entity string
	// Searchable lists the columns a text search matches against.
	Searchable []string
	// Sortable lists the columns the client may sort by; the first is default.
	Sortable []string
	// Preload lists associations to eager load.
	Preload []string
	// Scope narrows the query, for example to a parent record.
	Scope func(r *http.Request, db *gorm.DB) *gorm.DB
	// AfterSave runs once a record has been written.
	AfterSave func(r *http.Request, id uint)
}

// listRecords renders a paginated collection of any model.
func listRecords[T any](h *Handler, w http.ResponseWriter, r *http.Request, opts crudOptions) {
	page := httpx.ParsePage(r)
	var model T

	q := h.svc.DB.WithContext(r.Context()).Model(&model)
	if opts.Scope != nil {
		q = opts.Scope(r, q)
	}
	if page.Search != "" && len(opts.Searchable) > 0 {
		term := httpx.LikeTerm(page.Search)
		clause := ""
		args := make([]any, 0, len(opts.Searchable))
		for i, col := range opts.Searchable {
			if i > 0 {
				clause += " OR "
			}
			clause += col + " LIKE ?"
			args = append(args, term)
		}
		q = q.Where(clause, args...)
	}
	for key, value := range page.Filters {
		if isSafeColumn(key) {
			q = q.Where(key+" = ?", value)
		}
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}

	for _, assoc := range opts.Preload {
		q = q.Preload(assoc)
	}
	var out []T
	if err := q.Order(page.OrderBy(opts.Sortable...)).
		Limit(page.Limit()).Offset(page.Offset()).Find(&out).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	httpx.List(w, out, httpx.NewMeta(page, total))
}

// getRecord renders one record by id.
func getRecord[T any](h *Handler, w http.ResponseWriter, r *http.Request, opts crudOptions) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	q := h.svc.DB.WithContext(r.Context())
	for _, assoc := range opts.Preload {
		q = q.Preload(assoc)
	}
	var record T
	if err := q.First(&record, id).Error; err != nil {
		httpx.Error(w, r, httpx.NotFound("Kayıt bulunamadı"))
		return
	}
	httpx.OK(w, record)
}

// saveRecord creates or updates a record from the request body.
// A zero id in the payload means create.
func saveRecord[T any](h *Handler, w http.ResponseWriter, r *http.Request, opts crudOptions) {
	var record T
	if err := httpx.Decode(r, &record); err != nil {
		httpx.Error(w, r, err)
		return
	}
	db := h.svc.DB.WithContext(r.Context())
	var err error
	if recordID(&record) == 0 {
		// A new row needs the flag-preserving create; Save would drop every
		// checkbox the operator cleared.
		err = database.CreateWithFlags(db, &record)
	} else {
		err = db.Save(&record).Error
	}
	if err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}

	id := recordID(&record)
	h.svc.Activity.Recordf(r.Context(), opts.Entity+".save", opts.Entity, id,
		"%s kaydı güncellendi", opts.Entity)
	if opts.AfterSave != nil {
		opts.AfterSave(r, id)
	}
	httpx.OK(w, record)
}

// deleteRecord removes a record by id.
func deleteRecord[T any](h *Handler, w http.ResponseWriter, r *http.Request, opts crudOptions) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var record T
	if err := h.svc.DB.WithContext(r.Context()).Delete(&record, id).Error; err != nil {
		httpx.Error(w, r, httpx.FromDB(err))
		return
	}
	h.svc.Activity.Recordf(r.Context(), opts.Entity+".delete", opts.Entity, id,
		"%s kaydı silindi", opts.Entity)
	httpx.NoContent(w)
}

// recordID reads the ID field of a model through its embedded Base struct.
func recordID(v any) uint {
	type withID interface{ GetID() uint }
	if r, ok := v.(withID); ok {
		return r.GetID()
	}
	// Models embed models.Base, so reflection on the JSON tag is unnecessary:
	// the id is read back from the struct field directly.
	return readIDField(v)
}

// isSafeColumn keeps ad-hoc filter keys from reaching SQL as anything but a
// plain identifier.
func isSafeColumn(s string) bool {
	if s == "" || len(s) > 40 {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '_':
		default:
			return false
		}
	}
	return true
}
