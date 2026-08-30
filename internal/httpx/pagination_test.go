package httpx

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"gorm.io/gorm"
)

func TestParsePageDefaults(t *testing.T) {
	page := ParsePage(httptest.NewRequest("GET", "/api/v1/clients", nil))
	if page.Number != 1 || page.Size != 25 {
		t.Errorf("varsayılan sayfalama = %d/%d", page.Number, page.Size)
	}
}

func TestParsePageClampsSize(t *testing.T) {
	// An unbounded per_page would let one request read the whole table.
	page := ParsePage(httptest.NewRequest("GET", "/x?per_page=9999", nil))
	if page.Size != maxPerPage {
		t.Errorf("per_page = %d, beklenen %d", page.Size, maxPerPage)
	}

	page = ParsePage(httptest.NewRequest("GET", "/x?page=-3&per_page=0", nil))
	if page.Number != 1 || page.Size != defaultPerPage {
		t.Errorf("negatif değerler düzeltilmedi: %d/%d", page.Number, page.Size)
	}
}

func TestParsePageSortDirection(t *testing.T) {
	page := ParsePage(httptest.NewRequest("GET", "/x?sort=-created_at", nil))
	if page.Sort != "created_at" || !page.Desc {
		t.Errorf("sıralama = %q desc=%v", page.Sort, page.Desc)
	}
}

func TestParsePageSanitisesSortColumn(t *testing.T) {
	// A sort value reaches SQL, so anything but a plain identifier is stripped.
	page := ParsePage(httptest.NewRequest("GET", "/x?sort=id%3BDROP%20TABLE%20clients", nil))
	if page.Sort != "iddroptableclients" {
		t.Errorf("sıralama sütunu temizlenmedi: %q", page.Sort)
	}
}

func TestOrderByRestrictsToAllowedColumns(t *testing.T) {
	page := ParsePage(httptest.NewRequest("GET", "/x?sort=-email", nil))

	if got := page.OrderBy("id", "email"); got != "email desc" {
		t.Errorf("OrderBy() = %q", got)
	}
	// An unlisted column falls back to the first allowed one, keeping the
	// requested direction.
	if got := page.OrderBy("id", "created_at"); got != "id desc" {
		t.Errorf("izinsiz sütun için OrderBy() = %q", got)
	}
}

func TestParsePageFilters(t *testing.T) {
	page := ParsePage(httptest.NewRequest("GET", "/x?filter.status=active&filter.country=TR&q=ayse", nil))
	if page.Filter("status") != "active" || page.Filter("country") != "TR" {
		t.Errorf("filtreler = %v", page.Filters)
	}
	if page.Search != "ayse" {
		t.Errorf("arama = %q", page.Search)
	}
}

func TestOffsetAndMeta(t *testing.T) {
	page := ParsePage(httptest.NewRequest("GET", "/x?page=3&per_page=20", nil))
	if page.Offset() != 40 {
		t.Errorf("Offset() = %d, beklenen 40", page.Offset())
	}

	meta := NewMeta(page, 95)
	if meta.TotalPages != 5 {
		t.Errorf("TotalPages = %d, beklenen 5", meta.TotalPages)
	}
}

func TestLikeTermEscapesWildcards(t *testing.T) {
	// Without escaping, a user typing "%" would match every row.
	if got := LikeTerm("50%"); got != "%50\\%%" {
		t.Errorf("LikeTerm() = %q", got)
	}
	if got := LikeTerm("a_b"); got != "%a\\_b%" {
		t.Errorf("alt çizgi kaçırılmadı: %q", got)
	}
}

func TestFromDBMapsDuplicateKeyToConflict(t *testing.T) {
	err := FromDB(gorm.ErrDuplicatedKey)
	if err == nil || err.Status != http.StatusConflict {
		t.Fatalf("yinelenen anahtar = %v, 409 bekleniyordu", err)
	}

	// Drivers gorm does not translate must still be recognised by their text.
	raw := FromDB(errors.New("constraint failed: UNIQUE constraint failed: admin_roles.name"))
	if raw == nil || raw.Status != http.StatusConflict {
		t.Errorf("sürücü metni = %v, 409 bekleniyordu", raw)
	}
}

func TestFromDBMapsNotFound(t *testing.T) {
	err := FromDB(gorm.ErrRecordNotFound)
	if err == nil || err.Status != http.StatusNotFound {
		t.Fatalf("kayıt yok = %v, 404 bekleniyordu", err)
	}
}

func TestFromDBFallsBackToInternal(t *testing.T) {
	err := FromDB(errors.New("disk dolu"))
	if err == nil || err.Status != http.StatusInternalServerError {
		t.Fatalf("bilinmeyen hata = %v, 500 bekleniyordu", err)
	}
	if FromDB(nil) != nil {
		t.Error("nil hata için nil dönmeliydi")
	}
}
