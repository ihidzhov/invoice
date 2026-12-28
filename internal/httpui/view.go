package httpui

import (
	"fmt"
	"html"
	"html/template"
	"net/http"
	"runtime"
	"sort"
	"strings"

	"github.com/ihidzhov/invoice/internal/core"
	"github.com/ihidzhov/invoice/internal/format"
	"github.com/ihidzhov/invoice/internal/money"
	"github.com/ihidzhov/invoice/web"
)

// View models. Each one corresponds to a component of the original frontend,
// and templates/components.html holds its markup.

type Button struct {
	Text, Href, Style, Icon, ID string
	Disabled                    bool
	// Post turns the button into a submit button of the page's action form.
	Post                          string
	ConfirmTitle, Confirm, Accept string
	Danger                        bool
}

type Heading struct {
	Title, Description string
	Back               *Button
	Actions            []Button
}

type Option struct{ Value, Label string }

type Field struct {
	Name, ID, Label, Value, Type, Help, Error string
	Options                                   []Option
	Attrs                                     map[string]string
	Required, Wide, Checked                   bool
	Rows                                      int
}

type Detail struct{ Label, Text, Href string }

// Cell is one table cell.
type Cell struct {
	Text, Href, Status string
	Numeric, Muted     bool
	Menu               []Button
}

type NavItem struct{ Key, Text, Icon, Href string }
type NavGroup struct {
	Name  string
	Items []NavItem
}

var navigation = []NavGroup{
	{"Overview", []NavItem{{"index", "Dashboard", "layout-dashboard", "/"}}},
	{"Sales", []NavItem{{"invoices", "Invoices", "file-invoice", "/invoices"}, {"quotes", "Quotes", "file-description", "/quotes"}, {"receipts", "Receipts", "receipt", "/receipts"},
		{"credits", "Credit notes", "receipt-refund", "/credit-notes"}, {"payments", "Payments", "credit-card", "/payments"}}},
	{"Business", []NavItem{{"clients", "Clients", "users", "/clients"}, {"products", "Products & services", "package", "/products"}, {"expenses", "Expenses", "wallet", "/expenses"}}},
	{"Insights", []NavItem{{"reports", "Reports", "chart-bar", "/reports"}}},
	{"System", []NavItem{{"settings", "Settings", "settings", "/settings"}, {"backup", "Backup & restore", "database", "/backup"}, {"mcp", "AI & MCP", "plug", "/settings/mcp"}}},
}

// View is the data of a complete page.
type View struct {
	Active, Title string // navigation key and breadcrumb
	MainClass     string
	Heading       Heading
	Data          any
	Version       int // record version submitted with page actions

	// Filled by render.
	Settings            core.Settings
	Business, Initials  string
	CSRF, Assets, Theme string
	AppVersion          string
	Demo, Mac           bool
	Flash               *flash
	Navigation          []NavGroup
}

func (v *View) finish(s *Server, r *http.Request, settings core.Settings) {
	v.Settings, v.CSRF, v.Assets, v.AppVersion, v.Demo, v.Mac, v.Navigation = settings, s.csrf, s.assets, appVersion(), s.Demo, runtime.GOOS == "darwin", navigation
	v.Theme = settings.Theme
	if v.Theme == "system" {
		v.Theme = "light" // theme.js switches before the first paint
	}
	if v.Business = settings.Business.DisplayName(); v.Business == "" {
		v.Business = "My business"
	}
	for i, word := range strings.Fields(v.Business) {
		if i < 2 {
			v.Initials += strings.ToUpper(string([]rune(word)[:1]))
		}
	}
	if v.Title == "" {
		for _, group := range navigation {
			for _, item := range group.Items {
				if item.Key == v.Active {
					v.Title = item.Text
				}
			}
		}
	}
}

var statuses = map[string][2]string{"draft": {"Draft", "neutral"}, "issued": {"Issued", "blue"}, "sent": {"Sent", "blue"}, "paid": {"Paid", "green"},
	"overdue": {"Overdue", "red"}, "partial": {"Partially paid", "amber"}, "void": {"Void", "neutral"}, "accepted": {"Accepted", "green"}, "rejected": {"Rejected", "red"},
	"converted": {"Converted", "blue"}, "expired": {"Expired", "amber"}, "active": {"Active", "green"}, "archived": {"Archived", "neutral"}, "recorded": {"Recorded", "green"}, "reversed": {"Reversed", "neutral"}}

func statusLabel(key string) string {
	if status, ok := statuses[key]; ok {
		return status[0]
	}
	return key
}

func iconHTML(prefix, name string) template.HTML {
	return template.HTML(`<span class="ti" style="--icon:url('` + prefix + `vendor/tabler/icons/` + name + `.svg')" aria-hidden="true"></span>`)
}

func (s *Server) parseTemplates() (map[string]*template.Template, error) {
	functions := template.FuncMap{
		"icon":  func(name string) template.HTML { return iconHTML(s.assets, name) },
		"csrf":  func() string { return s.csrf },
		"asset": func(id string) string { return "/assets/" + id },
		"badge": func(key string) template.HTML {
			tone := "neutral"
			if status, ok := statuses[key]; ok {
				tone = status[1]
			}
			return template.HTML(`<span class="status status-` + tone + `">` + html.EscapeString(statusLabel(key)) + `</span>`)
		},
		"attrs": func(values map[string]string) template.HTMLAttr {
			names := make([]string, 0, len(values))
			for name := range values {
				names = append(names, name)
			}
			sort.Strings(names)
			var out strings.Builder
			for _, name := range names { // names are constants in this package
				fmt.Fprintf(&out, ` %s="%s"`, name, html.EscapeString(values[name]))
			}
			return template.HTMLAttr(out.String())
		},
		"countries": func() []string { return core.Countries },
		"inc":       func(n int) int { return n + 1 },
		"dict": func(pairs ...any) map[string]any {
			out := map[string]any{}
			for i := 0; i+1 < len(pairs); i += 2 {
				out[pairs[i].(string)] = pairs[i+1]
			}
			return out
		},
	}
	shared, err := template.New("").Funcs(functions).ParseFS(web.Files, "templates/layout.html", "templates/components.html", "templates/paper.html", "templates/editor-parts.html")
	if err != nil {
		return nil, err
	}
	pages, err := web.Files.ReadDir("templates/pages")
	if err != nil {
		return nil, err
	}
	out := map[string]*template.Template{}
	for _, page := range pages {
		clone, err := shared.Clone()
		if err != nil {
			return nil, err
		}
		if clone, err = clone.ParseFS(web.Files, "templates/pages/"+page.Name()); err != nil {
			return nil, err
		}
		out[strings.TrimSuffix(page.Name(), ".html")] = clone
	}
	return out, nil
}

// Field constructors mirror the helpers of the original frontend.

func textField(name, label, value string) Field {
	return Field{Name: name, ID: name, Label: label, Value: value, Type: "text"}
}

func typed(kind string, f Field) Field { f.Type = kind; return f }

func required(f Field) Field { f.Required = true; return f }

func wide(f Field) Field { f.Wide = true; return f }

func help(text string, f Field) Field { f.Help = text; return f }

func attrs(f Field, pairs ...string) Field {
	if f.Attrs == nil {
		f.Attrs = map[string]string{}
	}
	for i := 0; i+1 < len(pairs); i += 2 {
		f.Attrs[pairs[i]] = pairs[i+1]
	}
	return f
}

func area(name, label, value string) Field {
	return Field{Name: name, ID: name, Label: label, Value: value, Type: "textarea", Rows: 3}
}

func numberField(name, label, value string, pairs ...string) Field {
	return attrs(required(typed("number", textField(name, label, value))), append([]string{"min", "0", "step", "any"}, pairs...)...)
}

func selectField(name, label, value string, options ...Option) Field {
	return Field{Name: name, ID: name, Label: label, Value: value, Type: "select", Options: options}
}

func checkbox(name, label string, checked bool) Field {
	return Field{Name: name, ID: name, Label: label, Type: "checkbox", Checked: checked}
}

func plain(values ...string) []Option {
	out := make([]Option, len(values))
	for i, value := range values {
		out[i] = Option{value, value}
	}
	return out
}

func labelledPairs(values [][2]string) []Option {
	out := make([]Option, len(values))
	for i, value := range values {
		out[i] = Option{value[0], value[1]}
	}
	return out
}

var paperOptions = []Option{{"Letter", "US Letter"}, {"A4", "A4"}}

func currencyField(value string) Field {
	return selectField("currency", "Currency", value, plain(money.Currencies...)...)
}

// applyErrors attaches validation messages to their fields and returns the
// summary for the top of the form.
func applyErrors(fields []Field, err error) string {
	validation, ok := err.(*core.ValidationError)
	if !ok {
		_, message := describe(err)
		return message
	}
	for i := range fields {
		for _, problem := range validation.Problems {
			if problem.Field == fields[i].Name && fields[i].Error == "" {
				fields[i].Error = problem.Message
			}
		}
	}
	return validation.Error()
}

func (s *Server) preferences(r *http.Request) (core.Settings, format.Formatter, error) {
	settings, err := s.Service.Settings(r.Context())
	return settings, settings.Formatter(), err
}
