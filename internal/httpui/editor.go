package httpui

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/ihidzhov/invoice/internal/core"
	"github.com/ihidzhov/invoice/internal/document"
	"github.com/ihidzhov/invoice/internal/format"
	"github.com/ihidzhov/invoice/internal/money"
)

// LineView is one row of the line item editor.
type LineView struct {
	Index    string // position, or __i__ in the template for new rows
	Number   string
	Item     core.ItemInput
	Tax      string // selected tax choice
	Taxes    []Option
	Products []Option
	Total    string
	First    bool
	Last     bool
	Only     bool
	Error    string
}

type editorView struct {
	Kind                                                   string
	Credit                                                 bool
	Noun, Action, Live, Error                              string
	Business                                               core.Business
	LogoID, ClientID, ClientLabel, ClientError, ItemsError string
	Clients                                                []Option
	Invoice                                                *Field
	Fields, Notes                                          []Field
	Shipping                                               []Field
	Lines                                                  []LineView
	Blank                                                  LineView
	Summary                                                []document.SummaryRow
	Paper                                                  document.Paper
	Version                                                int
	NewClient                                              []Field
	Script                                                 editorData
}

type clientData struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Currency string `json:"currency"`
	Terms    int    `json:"terms"`
	Exempt   bool   `json:"exempt"`
}

type productData struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Currency    string `json:"currency"`
	Description string `json:"description"`
	Unit        string `json:"unit"`
	Price       string `json:"price"`
	Tax         string `json:"tax"`
	TaxName     string `json:"taxName"` // tax choice
}

// editorData is what editor.js needs to react without a round trip.
type editorData struct {
	Existing bool          `json:"existing"`
	Clients  []clientData  `json:"clients"`
	Products []productData `json:"products"`
}

func (s *Server) documentNew(kind core.Kind) handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		in, err := s.Service.NewInput(r.Context(), kind, r.URL.Query().Get("client"), r.URL.Query().Get("invoice"))
		if err != nil {
			return err
		}
		return s.editor(w, r, kind, in, nil)
	}
}

func (s *Server) documentEdit(kind core.Kind) handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		d, err := s.Service.Document(r.Context(), kind, r.PathValue("id"))
		if err != nil {
			return err
		}
		if d.State != "draft" {
			http.Redirect(w, r, recordURL(string(kind), d.ID), http.StatusSeeOther)
			return nil
		}
		return s.editor(w, r, kind, d.Input(), nil)
	}
}

// readDocument collects the editor form. Line items are named
// item_{index}_{field} with consecutive indexes from zero.
func (s *Server) readDocument(r *http.Request, kind core.Kind) (core.DocumentInput, error) {
	v := r.PostFormValue
	terms := 0
	if kind == core.Invoices {
		terms = readTerms(r)
	}
	version, _ := strconv.Atoi(v("version"))
	shippingTaxName, shippingTax := core.SplitTax(v("shippingTax"))
	in := core.DocumentInput{ShippingTaxName: shippingTaxName, ShippingTax: shippingTax, TaxExempt: v("taxExempt") != "", ID: r.PathValue("id"), Version: version, Number: v("number"), ClientID: v("clientId"), InvoiceID: v("invoiceId"), Date: v("date"), Due: v("due"), Terms: terms,
		PO: v("po"), Currency: v("currency"), Template: v("template"), Paper: v("paper"), TaxMode: v("taxMode"), Shipping: v("shipping"), Notes: v("notes"),
		Conditions: v("conditions"), Instructions: v("instructions"), Bank: v("bank"), LogoID: v("logoId")}
	for i := 0; i <= 500; i++ {
		field := func(name string) string { return v(fmt.Sprintf("item_%d_%s", i, name)) }
		if _, ok := r.PostForm[fmt.Sprintf("item_%d_description", i)]; !ok {
			break
		}
		taxName, tax := readTax(field("taxName"), field("tax"))
		in.Items = append(in.Items, core.ItemInput{TaxName: taxName, ProductID: field("productId"), Description: field("description"), Quantity: field("quantity"), Unit: field("unit"),
			Price: field("price"), DiscountKind: field("discountKind"), Discount: field("discount"), Tax: tax})
	}
	// The visible label decides, so the form also works without JavaScript.
	if label := strings.TrimSpace(v("clientSearch")); kind != core.Credits {
		list, err := s.Service.Clients(r.Context(), core.Filter{Activity: "all"})
		if err != nil {
			return in, err
		}
		chosen := ""
		for _, c := range list.Rows {
			if c.Label() == label && (chosen == "" || c.ID == in.ClientID) {
				chosen = c.ID
			}
		}
		in.ClientID = chosen
	}
	if kind == core.Credits && in.InvoiceID != "" {
		// Both follow the original invoice, whatever the form contains.
		original, err := s.Service.Document(r.Context(), core.Invoices, in.InvoiceID)
		if err == nil {
			in.Currency, in.TaxMode, in.TaxExempt = original.Currency, original.TaxMode, original.TaxExempt
		} else if !errors.Is(err, core.ErrNotFound) {
			return in, err
		}
	}
	if kind == core.Credits || kind == core.Quotes {
		in.Terms = 0
		if settings, err := s.Service.Settings(r.Context()); err == nil && kind == core.Quotes {
			in.Terms = settings.Terms
		}
	}
	return in, nil
}

func (s *Server) documentSave(kind core.Kind) handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		in, err := s.readDocument(r, kind)
		if err != nil {
			return err
		}
		issue := r.PostFormValue("intent") == "issue"
		id := in.ID
		if in.LogoID, err = s.storeLogo(r, in.LogoID); err == nil {
			id, err = s.Service.SaveDocument(r.Context(), kind, in, issue)
		}
		if err != nil {
			if status, _ := describe(err); status >= http.StatusInternalServerError || status == http.StatusNotFound {
				return err
			}
			return s.editor(w, r, kind, in, err)
		}
		if issue {
			return s.done(w, r, recordURL(string(kind), id), kind.Title()+" issued.")
		}
		return s.done(w, r, recordURL(string(kind), id), "Draft saved.")
	}
}

// documentLive calculates the form while the user types. The numbers and the
// page come from the same code as the saved document.
func (s *Server) documentLive(kind core.Kind) handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		in, err := s.readDocument(r, kind)
		if err != nil {
			return err
		}
		_, f, err := s.preferences(r)
		if err != nil {
			return err
		}
		d, problem := s.Service.Preview(r.Context(), kind, in)
		status, message := describe(problem)
		if problem != nil && status != http.StatusUnprocessableEntity {
			return problem
		}
		if problem == nil {
			message = ""
		}
		summary, err := s.fragment("summary", document.Summary(d, f))
		if err != nil {
			return err
		}
		paper, err := s.fragment("paper", document.FromDocument(d, f))
		if err != nil {
			return err
		}
		lines := make([]string, len(d.Items))
		for i, item := range d.Items {
			lines[i] = f.Money(item.Totals.Total, d.Currency)
		}
		writeJSON(w, http.StatusOK, map[string]any{"summary": summary, "paper": paper, "lines": lines, "error": message})
		return nil
	}
}

func lineViews(settings core.Settings, items []core.ItemInput, totals []string, products []Option, find map[string]Option) []LineView {
	lines := make([]LineView, len(items))
	for i, item := range items {
		options := products
		if selected, ok := find[item.ProductID]; ok {
			listed := false
			for _, option := range products {
				listed = listed || option.Value == item.ProductID
			}
			if !listed {
				options = append(append([]Option{}, products...), selected)
			}
		}
		lines[i] = LineView{Index: strconv.Itoa(i), Number: strconv.Itoa(i + 1), Item: item, Products: options, First: i == 0, Last: i == len(items)-1, Only: len(items) == 1}
		lines[i].Tax, lines[i].Taxes = taxOptions(settings, item.TaxName, item.Tax, true)
		if i < len(totals) {
			lines[i].Total = totals[i]
		}
	}
	return lines
}

// catalog returns the selectable options for a currency and all items by ID.
func (s *Server) catalog(r *http.Request, currency string) ([]Option, map[string]Option, []productData, error) {
	list, err := s.Service.Products(r.Context(), core.Filter{Activity: "all", Sort: "name"})
	options, find := []Option{{"", "Custom line"}}, map[string]Option{}
	data := []productData{}
	for _, p := range list.Rows {
		label := p.Name
		if p.SKU != "" {
			label += " · " + p.SKU
		}
		option := Option{p.ID, label}
		find[p.ID] = option
		if p.Archived {
			continue
		}
		description := p.Description
		if description == "" {
			description = p.Name
		}
		data = append(data, productData{p.ID, label, p.Currency, description, p.Unit, p.Price.String(), p.Tax.String(), core.TaxChoice(p.TaxName, p.Tax)})
		if p.Currency == currency {
			options = append(options, option)
		}
	}
	return options, find, data, err
}

func lineTotals(d core.Document, f format.Formatter) []string {
	totals := make([]string, len(d.Items))
	for i, item := range d.Items {
		totals[i] = f.Money(item.Totals.Total, d.Currency)
	}
	return totals
}

func (s *Server) editor(w http.ResponseWriter, r *http.Request, kind core.Kind, in core.DocumentInput, problem error) error {
	settings, f, err := s.preferences(r)
	if err != nil {
		return err
	}
	preview, _ := s.Service.Preview(r.Context(), kind, in)
	existing := in.ID != ""
	link := "/" + kindPath(kind)
	action := link
	if existing {
		action = recordURL(string(kind), in.ID)
	}
	view := editorView{Kind: string(kind), Credit: kind == core.Credits, Noun: kind.Noun(), Action: action, Live: link + "/live", Business: preview.Business, LogoID: in.LogoID, ClientID: in.ClientID,
		Summary: document.Summary(preview, f), Paper: document.FromDocument(preview, f), Version: in.Version, Script: editorData{Existing: existing, Clients: []clientData{}}}
	products, find, catalog, err := s.catalog(r, in.Currency)
	if err != nil {
		return err
	}
	view.Script.Products = catalog
	if len(in.Items) == 0 {
		in.Items = []core.ItemInput{{Quantity: "1", Unit: "item", Price: "0", Discount: "0", Tax: "0"}}
	}
	view.Lines = lineViews(settings, in.Items, lineTotals(preview, f), products, find)
	view.Blank = LineView{Index: "__i__", Number: "__n__", Item: core.ItemInput{Quantity: "1", Unit: "item", Price: "0", DiscountKind: money.Percent, Discount: "0", Tax: "0"}, Products: products}
	view.Blank.Tax, view.Blank.Taxes = taxOptions(settings, "", "0", true)
	readonly := func(field Field) Field {
		if view.Credit {
			return attrs(field, "disabled", "disabled")
		}
		return field
	}
	number := attrs(textField("number", kind.Title()+" number", in.Number), "placeholder", "Assigned when issued", "maxlength", "60")
	fields := []Field{number, required(typed("date", textField("date", "Issue date", in.Date)))}
	if kind == core.Quotes {
		fields = append(fields, required(typed("date", textField("due", "Expiration date", in.Due))))
	} else if kind == core.Invoices {
		fields = append(fields, required(typed("date", textField("due", "Due date", in.Due))))
		fields = append(fields, termsFields("Payment terms", in.Terms)...)
	}
	fields = append(fields, textField("po", "Purchase order number", in.PO), readonly(currencyField(in.Currency)),
		selectField("template", "Document template", in.Template, plain(core.Templates...)...), selectField("paper", "Paper size", in.Paper, paperOptions...),
		readonly(selectField("taxMode", "Line tax mode", in.TaxMode, Option{money.Exclusive, "Exclusive"}, Option{money.Inclusive, "Inclusive"})),
		help("Optional. Uses the business logo by default.", attrs(typed("file", textField("logo", "Document logo", "")), "accept", "image/png,image/jpeg,image/webp")), readonly(checkbox("taxExempt", "Tax-exempt transaction", in.TaxExempt)))
	view.Fields = fields
	view.Notes = []Field{area("notes", "Notes", in.Notes), area("conditions", "Terms and conditions", in.Conditions)}
	if !view.Credit {
		view.Notes = append(view.Notes, area("instructions", "Payment instructions", in.Instructions), area("bank", "Bank details", in.Bank))
	}
	choice, options := taxOptions(settings, in.ShippingTaxName, in.ShippingTax, false)
	view.Shipping = []Field{attrs(typed("number", textField("shipping", "Shipping", in.Shipping)), "min", "0", "step", "any"), selectField("shippingTax", "Shipping tax", choice, options...)}
	if view.Credit {
		options, err := s.Service.CreditOptions(r.Context())
		if err != nil {
			return err
		}
		choices := []Option{{"", "Choose an issued invoice"}}
		for _, invoice := range options {
			choices = append(choices, Option{invoice.ID, invoice.Number + " · " + invoice.Client})
		}
		field := required(selectField("invoiceId", "Invoice to credit", in.InvoiceID, choices...))
		view.Invoice = &field
	} else {
		clients, err := s.Service.Clients(r.Context(), core.Filter{Activity: "all", Sort: "company"})
		if err != nil {
			return err
		}
		for _, c := range clients.Rows {
			if c.ID == in.ClientID {
				view.ClientLabel = c.Label()
			}
			if !c.Archived || c.ID == in.ClientID {
				view.Clients = append(view.Clients, Option{c.Label(), ""})
				view.Script.Clients = append(view.Script.Clients, clientData{c.ID, c.Label(), c.Currency, c.Terms, c.TaxExempt})
			}
		}
		if view.ClientLabel == "" {
			view.ClientLabel = r.PostFormValue("clientSearch")
		}
		view.NewClient = []Field{required(textField("name", "Contact name", "")), textField("company", "Company name", ""), typed("email", textField("email", "Email", "")),
			currencyField(settings.Currency)}
		view.NewClient = append(view.NewClient, addressFields("billing_", "", core.Address{Country: settings.Business.Address.Country})...)
		for i := range view.NewClient {
			view.NewClient[i].ID = "client-" + view.NewClient[i].Name
		}
	}
	status := http.StatusOK
	if problem != nil {
		status = http.StatusUnprocessableEntity
		view.Error = applyErrors(view.Fields, problem)
		applyErrors(view.Notes, problem)
		applyErrors(view.Shipping, problem)
		if validation, ok := problem.(*core.ValidationError); ok {
			for _, p := range validation.Problems {
				var index int
				switch {
				case p.Field == "clientId":
					view.ClientError = p.Message
				case p.Field == "items":
					view.ItemsError = p.Message
				case p.Field == "invoiceId" && view.Invoice != nil:
					view.Invoice.Error = p.Message
				case strings.HasPrefix(p.Field, "item_"):
					if _, err := fmt.Sscanf(p.Field, "item_%d_", &index); err == nil && index < len(view.Lines) {
						view.Lines[index].Error = strings.TrimSpace(view.Lines[index].Error + " " + p.Message)
					}
				}
			}
		}
	}
	verb, description := "New ", "Enter client details, add line items and review the document before issuing."
	if existing {
		verb = "Edit "
	}
	if view.Credit {
		description = "Choose the original invoice and adjust its quantities or amounts."
	}
	return s.render(w, r, status, "editor", &View{Active: string(kind), Data: view, Version: in.Version,
		Heading: Heading{Title: verb + kind.Noun(), Description: description, Actions: []Button{{Text: "Cancel", Href: action}}}})
}

// creditLines returns the lines of the invoice chosen in the credit editor.
// Mode "partial" starts from at most one unit of each line.
func (s *Server) creditLines(w http.ResponseWriter, r *http.Request) error {
	original, err := s.Service.Document(r.Context(), core.Invoices, r.URL.Query().Get("invoice"))
	if err != nil {
		return err
	}
	in := original.Input()
	if r.URL.Query().Get("mode") == "partial" {
		in.Shipping = "0"
		for i, item := range original.Items {
			if item.Quantity > money.Int(1) {
				in.Items[i].Quantity = "1"
				if item.DiscountKind == money.Fixed {
					in.Items[i].Discount = money.Prorate(item.Discount, money.Int(1), item.Quantity).String()
				}
			}
		}
	}
	settings, _, err := s.preferences(r)
	if err != nil {
		return err
	}
	products, find, _, err := s.catalog(r, in.Currency)
	if err != nil {
		return err
	}
	var lines strings.Builder
	for _, line := range lineViews(settings, in.Items, nil, products, find) {
		body, err := s.fragment("line-item", line)
		if err != nil {
			return err
		}
		lines.WriteString(body)
	}
	writeJSON(w, http.StatusOK, map[string]any{"lines": lines.String(), "currency": in.Currency, "taxMode": in.TaxMode, "taxExempt": in.TaxExempt, "shipping": in.Shipping,
		"shippingTax": core.TaxChoice(original.Shipping.TaxName, original.Shipping.TaxRate)})
	return nil
}
