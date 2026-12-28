package httpui

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/ihidzhov/invoice/internal/core"
)

const pageSize = 10

type Column struct {
	Label, Key string
	Numeric    bool
	// Set for the header of the current page.
	Arrow, Aria, Next string
}

type TableRow struct {
	ID, Label string
	Cells     []Cell
}

// Records is a filtered, sorted and paged list.
type Records struct {
	Label, Placeholder, Path string
	Query, Sort              string
	Filters                  []Field
	Columns                  []Column
	Rows                     []TableRow
	Selectable               bool
	Range                    string // "1–10 of 42 records"
	Page, Pages              int
	Empty, EmptyHint         string
	CSV                      string
}

// filterFrom reads list parameters. The last sort value wins, because a header
// button is submitted together with the current order.
func filterFrom(r *http.Request, defaultSort string, perPage int) core.Filter {
	q := r.URL.Query()
	order := defaultSort
	if values := q["sort"]; len(values) > 0 {
		order = values[len(values)-1]
	}
	key, direction, _ := strings.Cut(order, ".")
	page, _ := strconv.Atoi(q.Get("page"))
	f := core.Filter{Query: q.Get("q"), State: q.Get("state"), ClientID: q.Get("client"), From: q.Get("from"), To: q.Get("to"), Activity: q.Get("activity"), Kind: q.Get("kind"),
		Category: q.Get("category"), Method: q.Get("method"), Currency: q.Get("currency"), Sort: key, Desc: direction == "desc", Page: page, PerPage: perPage}
	if ids := q.Get("ids"); ids != "" {
		f.IDs = strings.Split(ids, ",")
	}
	return f
}

func orderValue(f core.Filter) string {
	if f.Desc {
		return f.Sort + ".desc"
	}
	return f.Sort + ".asc"
}

func (t Records) Prev() int { return max(1, t.Page-1) }

// finish fills in sorting, paging and export state from the result.
func finish[T any](t *Records, f core.Filter, list core.List[T], r *http.Request) {
	t.Query, t.Sort, t.Page, t.Pages = f.Query, orderValue(f), list.Page, list.Pages
	for i := range t.Columns {
		c := &t.Columns[i]
		if c.Key == "" {
			continue
		}
		c.Next = c.Key + ".asc"
		if c.Key == f.Sort {
			c.Arrow, c.Aria = " ↑", "ascending"
			if f.Desc {
				c.Arrow, c.Aria = " ↓", "descending"
			} else {
				c.Next = c.Key + ".desc"
			}
		}
	}
	t.Range = "0 records"
	if len(list.Rows) > 0 {
		t.Range = fmt.Sprintf("%d–%d of %d records", list.First, list.First+len(list.Rows)-1, list.Total)
	}
	filtered := f.Query != "" || f.State != "" || f.ClientID != "" || f.From != "" || f.To != "" || f.Kind != "" || f.Category != "" || f.Method != "" || (f.Activity != "" && f.Activity != "all")
	if t.Empty = "No records yet"; filtered {
		t.Empty, t.EmptyHint = "No matching records", "Adjust your search or filters to see more results."
	}
	export := url.Values{"sort": {t.Sort}}
	for _, name := range []string{"q", "state", "client", "from", "to", "activity", "kind", "category", "method"} {
		if value := r.URL.Query().Get(name); value != "" {
			export.Set(name, value)
		}
	}
	t.CSV = t.Path + "/export.csv?" + export.Encode()
}

func filterSelect(name, label, value string, options ...Option) Field {
	return selectField(name, label, value, options...)
}

func dateFilters(f core.Filter) []Field {
	return []Field{typed("date", textField("from", "From", f.From)), typed("date", textField("to", "To", f.To))}
}

// writeCSV sends a UTF-8 file. A leading quote stops spreadsheet programs from
// running text as a formula; amounts are generated here and stay numeric.
func writeCSV(w http.ResponseWriter, name string, rows [][]string, numeric map[int]bool) error {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.csv"`)
	if _, err := w.Write([]byte("\ufeff")); err != nil {
		return err
	}
	out := csv.NewWriter(w)
	out.UseCRLF = true
	for index, row := range rows {
		for column, value := range row {
			if index > 0 && numeric[column] {
				continue
			}
			if trimmed := strings.TrimLeft(value, " \t\r\n"); trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0])) || strings.HasPrefix(value, "\t") {
				row[column] = "'" + value
			}
		}
		if err := out.Write(row); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}

// contentDisposition builds a download header that keeps non-ASCII names.
func contentDisposition(kind, name string) string {
	ascii := strings.Map(func(r rune) rune {
		if r < ' ' || r > '~' || r == '"' || r == '\\' {
			return '_'
		}
		return r
	}, name)
	return fmt.Sprintf(`%s; filename="%s"; filename*=UTF-8''%s`, kind, ascii, url.PathEscape(name))
}
