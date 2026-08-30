package httpx

import (
	"net/http"
	"strings"
)

const (
	defaultPerPage = 25
	maxPerPage     = 200
)

// Page describes a requested slice of a collection plus sorting and search.
type Page struct {
	Number  int
	Size    int
	Sort    string
	Desc    bool
	Search  string
	Filters map[string]string
}

// Offset is the SQL offset for the page.
func (p Page) Offset() int { return (p.Number - 1) * p.Size }

// Limit is the SQL limit for the page.
func (p Page) Limit() int { return p.Size }

// OrderBy renders a safe ORDER BY clause, restricted to allowed columns.
// When Sort is not allowed the first allowed column is used.
func (p Page) OrderBy(allowed ...string) string {
	col := ""
	for _, a := range allowed {
		if a == p.Sort {
			col = a
			break
		}
	}
	if col == "" {
		if len(allowed) == 0 {
			return "id desc"
		}
		col = allowed[0]
	}
	if p.Desc {
		return col + " desc"
	}
	return col + " asc"
}

// PageMeta is the pagination block returned to clients.
type PageMeta struct {
	Page       int   `json:"page"`
	PerPage    int   `json:"per_page"`
	Total      int64 `json:"total"`
	TotalPages int   `json:"total_pages"`
}

// NewMeta builds pagination metadata for a result set.
func NewMeta(p Page, total int64) PageMeta {
	pages := 0
	if p.Size > 0 {
		pages = int((total + int64(p.Size) - 1) / int64(p.Size))
	}
	return PageMeta{Page: p.Number, PerPage: p.Size, Total: total, TotalPages: pages}
}

// ParsePage extracts pagination, sorting, search and ad-hoc filters from the query string.
// Any query parameter prefixed with "filter." becomes a filter entry.
func ParsePage(r *http.Request) Page {
	q := r.URL.Query()
	p := Page{
		Number:  QueryInt(r, "page", 1),
		Size:    QueryInt(r, "per_page", defaultPerPage),
		Search:  strings.TrimSpace(q.Get("q")),
		Filters: map[string]string{},
	}
	if p.Number < 1 {
		p.Number = 1
	}
	if p.Size < 1 {
		p.Size = defaultPerPage
	}
	if p.Size > maxPerPage {
		p.Size = maxPerPage
	}
	sort := strings.TrimSpace(q.Get("sort"))
	if strings.HasPrefix(sort, "-") {
		p.Desc = true
		sort = sort[1:]
	}
	if q.Get("order") == "desc" {
		p.Desc = true
	}
	p.Sort = sanitizeColumn(sort)
	for k, v := range q {
		if strings.HasPrefix(k, "filter.") && len(v) > 0 && v[0] != "" {
			p.Filters[strings.TrimPrefix(k, "filter.")] = v[0]
		}
	}
	return p
}

// Filter returns a filter value by name.
func (p Page) Filter(name string) string { return p.Filters[name] }

// sanitizeColumn strips anything that is not a plain identifier, so the value
// can never reach SQL as an injection vector.
func sanitizeColumn(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_':
			b.WriteRune(r)
		}
	}
	return strings.ToLower(b.String())
}

// LikeTerm wraps a search term for a SQL LIKE comparison, escaping wildcards.
func LikeTerm(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "%", "\\%")
	s = strings.ReplaceAll(s, "_", "\\_")
	return "%" + s + "%"
}
