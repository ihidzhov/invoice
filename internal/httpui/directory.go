package httpui

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/ihidzhov/invoice/internal/core"
	"github.com/ihidzhov/invoice/internal/format"
	"github.com/ihidzhov/invoice/internal/money"
)

// Form is a simple record form.
type Form struct {
	Action, Panel, Submit, Class string
	Fields                       []Field
	Error, Note, Script          string
	NoteLink, Cancel             *Button
	Version                      int
	Disabled                     bool
}

// directory describes one of the four simple record types.
type directory struct {
	path, title, single, description, sort string

	list   func(r *http.Request, f core.Filter, fm format.Formatter) (Records, error)
	csv    func(r *http.Request, f core.Filter) ([][]string, map[int]bool, error)
	load   func(r *http.Request, id string) ([]Field, int, string, error) // values of an existing record
	fields func(r *http.Request) ([]Field, error)                         // values of a new record
	save   func(r *http.Request, id string, version int) (string, error)
	detail handler
}

func (d directory) newLabel() string {
	if d.path == "payments" {
		return "Record payment"
	}
	return "New " + d.single
}

func (s *Server) directories() []directory {
	return []directory{
		{path: "clients", title: "Clients", single: "client", description: "Manage billing contacts, client activity and open balances.", sort: "company.asc",
			list: s.clientList, csv: s.clientCSV, load: s.clientLoad, fields: s.clientFields, save: s.clientSave, detail: s.clientDetail},
		{path: "products", title: "Products & services", single: "catalog item", description: "Keep commonly billed products and services ready for invoice line items.", sort: "name.asc",
			list: s.productList, csv: s.productCSV, load: s.productLoad, fields: s.productFields, save: s.productSave, detail: s.productDetail},
		{path: "payments", title: "Payments", single: "payment", description: "Record money received and match it to an issued invoice.", sort: "date.desc",
			list: s.paymentList, csv: s.paymentCSV, fields: s.paymentFields, save: s.paymentSave, detail: s.paymentDetail},
		{path: "expenses", title: "Expenses", single: "expense", description: "Track business spending by vendor and category.", sort: "date.desc",
			list: s.expenseList, csv: s.expenseCSV, load: s.expenseLoad, fields: s.expenseFields, save: s.expenseSave, detail: s.expenseDetail},
	}
}

func (s *Server) directoryList(d directory) handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		_, f, err := s.preferences(r)
		if err != nil {
			return err
		}
		t, err := d.list(r, filterFrom(r, d.sort, pageSize), f)
		if err != nil {
			return err
		}
		return s.render(w, r, http.StatusOK, "records", &View{Active: d.path, Data: t,
			Heading: Heading{Title: d.title, Description: d.description, Actions: []Button{{Text: d.newLabel(), Href: "/" + d.path + "/new", Style: "primary", Icon: "plus"}}}})
	}
}

func (s *Server) directoryCSV(d directory) handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		rows, numeric, err := d.csv(r, filterFrom(r, d.sort, 0))
		if err != nil {
			return err
		}
		return writeCSV(w, d.path, rows, numeric)
	}
}

func (s *Server) directoryForm(d directory) handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, version := r.PathValue("id"), 0
		var fields []Field
		var err error
		if id == "" {
			fields, err = d.fields(r)
		} else {
			fields, version, _, err = d.load(r, id)
		}
		if err != nil {
			return err
		}
		return s.directoryRender(w, r, d, id, version, fields, nil)
	}
}

func (s *Server) directoryRender(w http.ResponseWriter, r *http.Request, d directory, id string, version int, fields []Field, problem error) error {
	target := "/" + d.path
	form := Form{Action: target, Panel: "Record details", Submit: "Save " + d.single, Class: "directory-form", Fields: fields, Version: version, Cancel: &Button{Text: "Cancel", Href: target}}
	title := d.newLabel()
	if id != "" {
		title, target = "Edit "+d.single, target+"/"+id
		form.Action, form.Cancel.Href = target, target
	}
	if d.path == "payments" {
		form.Panel, form.Submit, form.Script = "Payment details", "Record payment", "payment"
	}
	status := http.StatusOK
	if problem != nil {
		status, form.Error = http.StatusUnprocessableEntity, applyErrors(form.Fields, problem)
	}
	return s.render(w, r, status, "form", &View{Active: d.path, Data: form, Heading: Heading{Title: title, Description: d.description, Actions: []Button{{Text: "Cancel", Href: target}}}})
}

func (s *Server) directorySave(d directory) handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		id := r.PathValue("id")
		version, _ := strconv.Atoi(r.PostFormValue("version"))
		saved, err := d.save(r, id, version)
		if status, _ := describe(err); err != nil && !wantsJSON(r) && (status == http.StatusUnprocessableEntity || status == http.StatusConflict) {
			// Show the submitted values again, next to what needs attention.
			var fields []Field
			var loadErr error
			if id == "" {
				fields, loadErr = d.fields(r)
			} else {
				fields, _, _, loadErr = d.load(r, id)
			}
			if loadErr != nil {
				return loadErr
			}
			resubmit(r, fields)
			return s.directoryRender(w, r, d, id, version, fields, err)
		} else if err != nil {
			return err
		}
		if wantsJSON(r) && d.path == "clients" {
			client, err := s.Service.Client(r.Context(), saved)
			if err != nil {
				return err
			}
			writeJSON(w, http.StatusOK, clientData{client.ID, client.Label(), client.Currency, client.Terms, client.TaxExempt})
			return nil
		}
		message := "Record saved."
		if d.path == "payments" {
			message = "Payment recorded."
		}
		return s.done(w, r, "/"+d.path+"/"+saved, message)
	}
}

func (s *Server) archive(path string, change func(ctx context.Context, id string, archived bool) error) handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, action := r.PathValue("id"), r.PathValue("action")
		message := map[string]string{"archive": "Record archived.", "restore": "Record restored."}[action]
		if message == "" {
			return core.ErrNotFound
		}
		if err := change(r.Context(), id, action == "archive"); err != nil {
			return err
		}
		return s.done(w, r, "/"+path+"/"+id, message)
	}
}

func archiveButton(path, id, single string, archived bool) Button {
	if archived {
		return confirmed(Button{Text: "Restore", Post: "/" + path + "/" + id + "/restore"}, "Restore "+single+"?", "The record will be available for new documents.", false)
	}
	return confirmed(Button{Text: "Archive", Post: "/" + path + "/" + id + "/archive"}, "Archive "+single+"?",
		"This hides the record from active lists and new documents. Existing documents retain their details.", false)
}

func activeState(archived bool) string {
	if archived {
		return "archived"
	}
	return "active"
}

func activityFilter(value string) Field {
	if value == "" {
		value = "active"
	}
	return filterSelect("activity", "Activity filter", value, Option{"active", "Active"}, Option{"archived", "Archived"}, Option{"all", "All records"})
}

func dash(value string) string {
	if value == "" {
		return "—"
	}
	return value
}

const addHint = "Add a record to start tracking it here."

func records(label, path string, filters []Field, columns ...Column) Records {
	return Records{Label: label, Path: path, Placeholder: "Search records…", Filters: filters, Columns: columns, EmptyHint: addHint}
}

// Clients

func (s *Server) clientList(r *http.Request, f core.Filter, fm format.Formatter) (Records, error) {
	list, err := s.Service.Clients(r.Context(), f)
	t := records("Clients", "/clients", []Field{activityFilter(f.Activity), filterSelect("kind", "Client type", f.Kind, Option{"", "All types"}, Option{"company", "Companies"}, Option{"individual", "Individuals"})},
		Column{Label: "Client", Key: "company"}, Column{Label: "Contact", Key: "name"}, Column{Label: "Email", Key: "email"}, Column{Label: "Country", Key: "country"},
		Column{Label: "Currency", Key: "currency"}, Column{Label: "Status", Key: "status"})
	for _, c := range list.Rows {
		t.Rows = append(t.Rows, TableRow{c.ID, c.DisplayName(), []Cell{{Text: c.DisplayName(), Href: "/clients/" + c.ID}, {Text: c.Name}, {Text: dash(c.Email)}, {Text: dash(c.BillingAddress.Country)}, {Text: c.Currency}, {Status: activeState(c.Archived)}}})
	}
	finish(&t, f, list, r)
	return t, err
}

func (s *Server) clientCSV(r *http.Request, f core.Filter) ([][]string, map[int]bool, error) {
	list, err := s.Service.Clients(r.Context(), f)
	rows := [][]string{{"Client", "Contact", "Email", "Phone", "Address line 1", "Address line 2", "City", "State", "ZIP Code", "Country", "EIN / Business Tax ID", "VAT / GST number", "Tax exempt", "Currency", "Status"}}
	for _, c := range list.Rows {
		rows = append(rows, []string{c.DisplayName(), c.Name, c.Email, c.Phone, c.BillingAddress.Line1, c.BillingAddress.Line2, c.BillingAddress.City, c.BillingAddress.State, c.BillingAddress.PostalCode,
			c.BillingAddress.Country, c.TaxID, c.VAT, yesNo(c.TaxExempt), c.Currency, statusLabel(activeState(c.Archived))})
	}
	return rows, nil, err
}

func clientForm(c core.Client) []Field {
	if c.ShippingAddress.Country == "" {
		c.ShippingAddress.Country = c.BillingAddress.Country
	}
	fields := []Field{selectField("type", "Client type", c.Type, Option{"company", "Company"}, Option{"individual", "Individual"}), required(textField("name", "Contact name", c.Name)),
		textField("company", "Company name", c.Company), typed("email", textField("email", "Email", c.Email)), typed("tel", textField("phone", "Phone", c.Phone)),
		typed("url", textField("website", "Website", c.Website)), currencyField(c.Currency)}
	fields = append(fields, termsFields("Payment terms", c.Terms)...)
	fields = append(fields, addressFields("billing_", "Billing", c.BillingAddress)...)
	fields = append(fields, addressFields("shipping_", "Shipping", c.ShippingAddress)...)
	return append(fields, help("Do not enter a Social Security Number.", textField("taxId", "EIN / Business Tax ID", c.TaxID)), textField("vat", "VAT / GST number", c.VAT),
		checkbox("showTaxIds", "Show tax identifiers on documents", c.ShowTaxIDs), checkbox("taxExempt", "Tax-exempt client", c.TaxExempt),
		textField("exemption", "Exemption certificate number", c.Exemption), wide(area("notes", "Notes", c.Notes)))
}

func (s *Server) clientFields(r *http.Request) ([]Field, error) {
	settings, _, err := s.preferences(r)
	return clientForm(core.Client{Type: "company", Currency: settings.Currency, Terms: settings.Terms, BillingAddress: core.Address{Country: settings.Business.Address.Country}}), err
}

func (s *Server) clientLoad(r *http.Request, id string) ([]Field, int, string, error) {
	c, err := s.Service.Client(r.Context(), id)
	return clientForm(c), c.Version, c.DisplayName(), err
}

func (s *Server) clientSave(r *http.Request, id string, version int) (string, error) {
	v := r.PostFormValue
	terms := readTerms(r)
	if v("terms")+v("termsPreset") == "" { // the short form in the editor leaves out terms and type
		settings, settingsErr := s.Service.Settings(r.Context())
		if settingsErr != nil {
			return "", settingsErr
		}
		terms = settings.Terms
	}
	c := core.Client{ID: id, Version: version, Type: v("type"), Name: v("name"), Company: v("company"), Email: v("email"), Phone: v("phone"), Website: v("website"),
		TaxID: v("taxId"), VAT: v("vat"), Currency: v("currency"), Terms: terms, BillingAddress: readAddress(r, "billing_"), ShippingAddress: readAddress(r, "shipping_"),
		ShowTaxIDs: v("showTaxIds") != "", TaxExempt: v("taxExempt") != "", Exemption: v("exemption"), Notes: v("notes")}
	if c.Type == "" {
		if c.Type = "individual"; c.Company != "" {
			c.Type = "company"
		}
	}
	return s.Service.SaveClient(r.Context(), c)
}

type listItem struct{ Text, Href, Middle, End string }

type tabbed struct {
	Tabs    []tab
	Title   string
	Status  string
	Details []Detail
	List    []listItem
	Empty   string
}

type tab struct {
	Label, Href string
	Active      bool
}

func (s *Server) clientDetail(w http.ResponseWriter, r *http.Request) error {
	ctx, id := r.Context(), r.PathValue("id")
	c, err := s.Service.Client(ctx, id)
	if err != nil {
		return err
	}
	_, f, err := s.preferences(r)
	if err != nil {
		return err
	}
	balances, err := s.Service.ClientBalances(ctx, id)
	if err != nil {
		return err
	}
	view := tabbed{Status: activeState(c.Archived)}
	active := r.URL.Query().Get("view")
	names := [][2]string{{"overview", "Overview"}, {"invoices", "Invoices"}, {"quotes", "Quotes"}, {"payments", "Payments"}, {"balances", "Outstanding balances"}, {"activity", "Activity history"}}
	for _, name := range names {
		if name[0] == active {
			view.Title = name[1]
		}
	}
	if view.Title == "" {
		active, view.Title = "overview", "Overview"
	}
	for _, name := range names {
		view.Tabs = append(view.Tabs, tab{name[1], "/clients/" + id + "?view=" + name[0], name[0] == active})
	}
	view.Empty = "No " + map[string]string{"invoices": "invoices", "quotes": "quotes", "payments": "payments", "balances": "outstanding balances", "activity": "activity"}[active] + " yet"
	filter := core.Filter{ClientID: id, Sort: "date", Desc: true}
	documents := func(kind core.Kind, open bool) error {
		list, err := s.Service.Documents(ctx, kind, filter)
		for _, d := range list.Rows {
			amount := d.Total
			if open {
				if d.State != "issued" && d.State != "sent" || d.Balance == 0 {
					continue
				}
				amount = d.Balance
			}
			view.List = append(view.List, listItem{numberLabel(kind, d.Number), recordURL(string(kind), d.ID), f.Date(d.Date), f.Money(amount, d.Currency)})
		}
		return err
	}
	switch active {
	case "invoices":
		err = documents(core.Invoices, false)
	case "quotes":
		err = documents(core.Quotes, false)
	case "payments":
		payments, listErr := s.Service.Payments(ctx, filter)
		for _, p := range payments.Rows {
			end := f.Money(p.Amount, p.Currency)
			if p.ReversedAt != "" {
				end = "Reversed"
			}
			view.List = append(view.List, listItem{p.Label(), "/payments/" + p.ID, f.Date(p.Date), end})
		}
		err = listErr
	case "balances":
		for _, amount := range balances {
			view.Details = append(view.Details, Detail{amount.Currency, f.Money(amount.Minor, amount.Currency), ""})
		}
		err = documents(core.Invoices, true)
	case "activity":
		settings, _, prefErr := s.preferences(r)
		if prefErr != nil {
			return prefErr
		}
		events, listErr := s.Service.ClientActivity(ctx, id, 200)
		for _, e := range events {
			item := listItem{e.Label, recordURL(e.EntityType, e.EntityID), f.Time(e.At, settings.Location()), capitalize(e.Action)}
			if e.Action == "deleted" {
				item.Href = ""
			}
			view.List = append(view.List, item)
		}
		err = listErr
	default:
		view.Details = []Detail{{"Contact", c.Name, ""}, {"Type", c.Type, ""}, {"Email", c.Email, ""}, {"Phone", c.Phone, ""}, {"Website", c.Website, ""},
			{"Billing address", strings.Join(c.BillingAddress.Lines("-"), ", "), ""}, {"Shipping address", strings.Join(c.ShippingAddress.Lines("-"), ", "), ""},
			{"EIN / Business Tax ID", c.TaxID, ""}, {"VAT / GST number", c.VAT, ""}, {"Tax exempt", exemptLabel(c), ""},
			{"Default currency", c.Currency, ""}, {"Payment terms", core.TermsLabel(c.Terms), ""}, {"Notes", c.Notes, ""}}
		for _, amount := range balances {
			view.Details = append(view.Details, Detail{"Outstanding · " + amount.Currency, f.Money(amount.Minor, amount.Currency), ""})
		}
		view.Empty = ""
	}
	if err != nil {
		return err
	}
	heading := Heading{Title: c.DisplayName(), Back: &Button{Text: "Clients", Href: "/clients"}, Actions: []Button{{Text: "Edit client", Href: "/clients/" + id + "/edit", Style: "primary"}, archiveButton("clients", id, "client", c.Archived)}}
	if !c.Archived {
		heading.Actions = append(heading.Actions, Button{Text: "New invoice", Href: "/invoices/new?client=" + id, Icon: "plus"})
	}
	return s.render(w, r, http.StatusOK, "client", &View{Active: "clients", Heading: heading, Data: view, Version: c.Version})
}

func yesNo(value bool) string {
	if value {
		return "Yes"
	}
	return "No"
}

func exemptLabel(c core.Client) string {
	if c.TaxExempt && c.Exemption != "" {
		return "Yes · " + c.Exemption
	}
	return yesNo(c.TaxExempt)
}

func capitalize(text string) string {
	if text == "" {
		return text
	}
	return string(text[0]-'a'+'A') + text[1:]
}

type detailPage struct {
	Status  string
	Details []Detail
	Reverse string // action URL for reversing a payment
}

// Products

func (s *Server) productList(r *http.Request, f core.Filter, fm format.Formatter) (Records, error) {
	list, err := s.Service.Products(r.Context(), f)
	t := records("Products & services", "/products", []Field{activityFilter(f.Activity), filterSelect("kind", "Catalog type", f.Kind, Option{"", "All types"}, Option{"product", "Products"}, Option{"service", "Services"})},
		Column{Label: "Item", Key: "name"}, Column{Label: "SKU", Key: "sku"}, Column{Label: "Type", Key: "type"}, Column{Label: "Unit", Key: "unit"},
		Column{Label: "Unit price", Key: "price", Numeric: true}, Column{Label: "Currency", Key: "currency"}, Column{Label: "Status", Key: "status"})
	for _, p := range list.Rows {
		t.Rows = append(t.Rows, TableRow{p.ID, p.Name, []Cell{{Text: p.Name, Href: "/products/" + p.ID}, {Text: dash(p.SKU)}, {Text: p.Type}, {Text: p.Unit},
			{Text: fm.Price(p.Price, p.Currency), Numeric: true}, {Text: p.Currency}, {Status: activeState(p.Archived)}}})
	}
	finish(&t, f, list, r)
	return t, err
}

func (s *Server) productCSV(r *http.Request, f core.Filter) ([][]string, map[int]bool, error) {
	list, err := s.Service.Products(r.Context(), f)
	rows := [][]string{{"Item", "SKU", "Type", "Unit", "Unit price", "Currency", "Default tax", "Default tax %", "Description", "Status"}}
	for _, p := range list.Rows {
		rows = append(rows, []string{p.Name, p.SKU, p.Type, p.Unit, p.Price.String(), p.Currency, p.TaxName, p.Tax.String(), p.Description, statusLabel(activeState(p.Archived))})
	}
	return rows, map[int]bool{4: true, 7: true}, err
}

func productForm(p core.Product, settings core.Settings) []Field {
	choice, options := taxOptions(settings, p.TaxName, p.Tax.String(), true)
	return []Field{required(textField("name", "Name", p.Name)), textField("sku", "SKU", p.SKU), selectField("type", "Type", p.Type, Option{"service", "Service"}, Option{"product", "Product"}),
		required(textField("unit", "Unit", p.Unit)), numberField("price", "Price", p.Price.String()), currencyField(p.Currency),
		selectField("taxName", "Default tax", choice, options...), numberField("tax", "Default tax rate (%)", p.Tax.String(), "max", "100"), wide(area("description", "Description", p.Description))}
}

func (s *Server) productFields(r *http.Request) ([]Field, error) {
	settings, _, err := s.preferences(r)
	return productForm(core.Product{Type: "service", Unit: "item", Currency: settings.Currency}, settings), err
}

func (s *Server) productLoad(r *http.Request, id string) ([]Field, int, string, error) {
	p, err := s.Service.Product(r.Context(), id)
	if err != nil {
		return nil, 0, "", err
	}
	settings, _, err := s.preferences(r)
	return productForm(p, settings), p.Version, p.Name, err
}

func (s *Server) productSave(r *http.Request, id string, version int) (string, error) {
	v := r.PostFormValue
	taxName, tax := readTax(v("taxName"), v("tax"))
	return s.Service.SaveProduct(r.Context(), core.ProductInput{ID: id, Version: version, Type: v("type"), Name: v("name"), SKU: v("sku"), Description: v("description"), Unit: v("unit"),
		Currency: v("currency"), Price: v("price"), Tax: tax, TaxName: taxName})
}

func (s *Server) productDetail(w http.ResponseWriter, r *http.Request) error {
	p, err := s.Service.Product(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	_, f, err := s.preferences(r)
	if err != nil {
		return err
	}
	return s.render(w, r, http.StatusOK, "detail", &View{Active: "products", Version: p.Version, Data: detailPage{Status: activeState(p.Archived), Details: []Detail{{"SKU", p.SKU, ""}, {"Type", p.Type, ""},
		{"Unit", p.Unit, ""}, {"Price", f.Price(p.Price, p.Currency), ""}, {"Currency", p.Currency, ""}, {"Default tax", taxText(p), ""}, {"Description", p.Description, ""}}},
		Heading: Heading{Title: p.Name, Back: &Button{Text: "Products & services", Href: "/products"},
			Actions: []Button{{Text: "Edit catalog item", Href: "/products/" + p.ID + "/edit", Style: "primary"}, archiveButton("products", p.ID, "catalog item", p.Archived)}}})
}

func taxText(p core.Product) string {
	if p.TaxName == "" {
		return "Non-taxable"
	}
	return p.TaxName + " " + p.Tax.String() + "%"
}

// Payments

func paymentState(p core.Payment) string {
	if p.ReversedAt != "" {
		return "reversed"
	}
	return "recorded"
}

func (s *Server) paymentList(r *http.Request, f core.Filter, fm format.Formatter) (Records, error) {
	list, err := s.Service.Payments(r.Context(), f)
	if err != nil {
		return Records{}, err
	}
	methods, err := s.Service.PaymentMethodsUsed(r.Context())
	if err != nil {
		return Records{}, err
	}
	clients, err := s.clientOptions(r, f.ClientID)
	t := records("Payments", "/payments", append([]Field{filterSelect("method", "Method filter", f.Method, append([]Option{{"", "All methods"}}, plain(methods...)...)...),
		filterSelect("client", "Client filter", f.ClientID, clients...)}, dateFilters(f)...),
		Column{Label: "Reference", Key: "reference"}, Column{Label: "Invoice", Key: "invoice"}, Column{Label: "Client", Key: "client"}, Column{Label: "Received", Key: "date"},
		Column{Label: "Method", Key: "method"}, Column{Label: "Amount", Key: "amount", Numeric: true}, Column{Label: "Currency", Key: "currency"}, Column{Label: "Status", Key: "status"})
	for _, p := range list.Rows {
		t.Rows = append(t.Rows, TableRow{p.ID, p.Label(), []Cell{{Text: p.Label(), Href: "/payments/" + p.ID}, {Text: p.InvoiceNumber, Href: "/invoices/" + p.InvoiceID}, {Text: p.Client},
			{Text: fm.Date(p.Date)}, {Text: p.Method}, {Text: fm.Money(p.Amount, p.Currency), Numeric: true}, {Text: p.Currency}, {Status: paymentState(p)}}})
	}
	finish(&t, f, list, r)
	return t, err
}

func (s *Server) paymentCSV(r *http.Request, f core.Filter) ([][]string, map[int]bool, error) {
	list, err := s.Service.Payments(r.Context(), f)
	rows := [][]string{{"Reference", "Invoice", "Client", "Received", "Method", "Amount", "Currency", "Status"}}
	for _, p := range list.Rows {
		rows = append(rows, []string{p.Reference, p.InvoiceNumber, p.Client, p.Date, p.Method, money.Major(p.Amount, p.Currency), p.Currency, statusLabel(paymentState(p))})
	}
	return rows, map[int]bool{5: true}, err
}

func (s *Server) paymentFields(r *http.Request) ([]Field, error) {
	settings, f, err := s.preferences(r)
	if err != nil {
		return nil, err
	}
	today, err := s.Service.Today(r.Context())
	if err != nil {
		return nil, err
	}
	open, err := s.Service.PayableInvoices(r.Context())
	selected := r.URL.Query().Get("invoice")
	if r.Method == http.MethodPost {
		selected = r.PostFormValue("invoiceId")
	}
	options := []Option{{"", "Choose an open invoice"}}
	invoice := required(selectField("invoiceId", "Linked invoice", selected))
	amount := numberField("amount", "Amount received", "")
	date := attrs(required(typed("date", textField("date", "Payment date", today))), "max", today)
	invoice.Help = "Choose an invoice to see its current balance."
	for _, d := range open {
		due := money.Major(d.Balance, d.Currency)
		options = append(options, Option{d.ID, d.Number + " · " + d.Client + " · " + d.Currency + " " + due})
		attrs(invoice, "data-"+d.ID, due+"|"+d.Date+"|"+d.Currency+" "+f.Money(d.Balance, d.Currency))
		if d.ID == selected {
			amount.Value = due
			invoice.Help = "Available to pay: " + d.Currency + " " + f.Money(d.Balance, d.Currency) + "."
			attrs(amount, "max", due)
			attrs(date, "min", d.Date)
		}
	}
	invoice.Options = options
	return []Field{invoice, amount, required(selectField("method", "Payment method", "", plain(settings.Methods...)...)), date,
		textField("reference", "Payment reference", ""), wide(area("notes", "Notes", ""))}, err
}

func (s *Server) paymentSave(r *http.Request, _ string, _ int) (string, error) {
	v := r.PostFormValue
	return s.Service.RecordPayment(r.Context(), core.PaymentInput{InvoiceID: v("invoiceId"), Amount: v("amount"), Method: v("method"), Date: v("date"), Reference: v("reference"), Notes: v("notes")})
}

func (s *Server) paymentDetail(w http.ResponseWriter, r *http.Request) error {
	p, err := s.Service.Payment(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	settings, f, err := s.preferences(r)
	if err != nil {
		return err
	}
	page := detailPage{Status: paymentState(p), Details: []Detail{{"Amount received", f.Money(p.Amount, p.Currency), ""}, {"Currency", p.Currency, ""}, {"Payment date", f.Date(p.Date), ""}, {"Method", p.Method, ""},
		{"Reference", p.Reference, ""}, {"Client", p.Client, "/clients/" + p.ClientID}, {"Invoice", p.InvoiceNumber, "/invoices/" + p.InvoiceID}, {"Notes", p.Notes, ""}}}
	heading := Heading{Title: p.Label(), Back: &Button{Text: "Payments", Href: "/payments"}}
	switch {
	case p.ReversedAt != "":
		page.Details = append(page.Details, Detail{"Reversed", f.Time(p.ReversedAt, settings.Location()), ""}, Detail{"Reversal reason", p.Reason, ""})
	case p.ReceiptID != "":
		heading.Actions = []Button{{Text: "View receipt", Href: "/receipts/" + p.ReceiptID, Style: "primary"}}
	default:
		heading.Actions = []Button{{Text: "Create receipt", Href: "/receipts/new?payment=" + p.ID, Style: "primary"}}
	}
	if p.ReversedAt == "" {
		page.Reverse = "/payments/" + p.ID + "/reverse"
	}
	return s.render(w, r, http.StatusOK, "detail", &View{Active: "payments", Heading: heading, Data: page})
}

func (s *Server) paymentReverse(w http.ResponseWriter, r *http.Request) error {
	link := "/payments/" + r.PathValue("id")
	if err := s.Service.ReversePayment(r.Context(), r.PathValue("id"), r.PostFormValue("reason")); err != nil {
		return s.refuse(w, r, link, err)
	}
	return s.done(w, r, link, "Payment reversed. The invoice balance was updated.")
}

// Expenses

func (s *Server) expenseList(r *http.Request, f core.Filter, fm format.Formatter) (Records, error) {
	list, err := s.Service.Expenses(r.Context(), f)
	if err != nil {
		return Records{}, err
	}
	categories, err := s.Service.ExpenseCategories(r.Context())
	t := records("Expenses", "/expenses", append([]Field{filterSelect("category", "Category filter", f.Category, append([]Option{{"", "All categories"}}, plain(categories...)...)...)}, dateFilters(f)...),
		Column{Label: "Vendor", Key: "vendor"}, Column{Label: "Category", Key: "category"}, Column{Label: "Date", Key: "date"}, Column{Label: "Amount", Key: "amount", Numeric: true},
		Column{Label: "Tax included", Key: "tax", Numeric: true}, Column{Label: "Currency", Key: "currency"})
	for _, e := range list.Rows {
		t.Rows = append(t.Rows, TableRow{e.ID, e.Vendor, []Cell{{Text: e.Vendor, Href: "/expenses/" + e.ID}, {Text: e.Category}, {Text: fm.Date(e.Date)}, {Text: fm.Money(e.Amount, e.Currency), Numeric: true},
			{Text: fm.Money(e.Tax, e.Currency), Numeric: true}, {Text: e.Currency}}})
	}
	finish(&t, f, list, r)
	return t, err
}

func (s *Server) expenseCSV(r *http.Request, f core.Filter) ([][]string, map[int]bool, error) {
	list, err := s.Service.Expenses(r.Context(), f)
	rows := [][]string{{"Vendor", "Category", "Date", "Amount", "Tax included", "Currency", "Notes"}}
	for _, e := range list.Rows {
		rows = append(rows, []string{e.Vendor, e.Category, e.Date, money.Major(e.Amount, e.Currency), money.Major(e.Tax, e.Currency), e.Currency, e.Notes})
	}
	return rows, map[int]bool{3: true, 4: true}, err
}

func (s *Server) expenseForm(r *http.Request, e core.Expense) ([]Field, error) {
	categories, err := s.Service.ExpenseCategories(r.Context())
	return []Field{required(textField("vendor", "Vendor", e.Vendor)), selectField("category", "Category", e.Category, plain(categories...)...),
		required(typed("date", textField("date", "Expense date", e.Date))), currencyField(e.Currency), numberField("amount", "Total amount", money.Major(e.Amount, e.Currency)),
		numberField("tax", "Tax included in total", money.Major(e.Tax, e.Currency)), wide(area("notes", "Notes", e.Notes))}, err
}

func (s *Server) expenseFields(r *http.Request) ([]Field, error) {
	settings, _, err := s.preferences(r)
	if err != nil {
		return nil, err
	}
	today, err := s.Service.Today(r.Context())
	if err != nil {
		return nil, err
	}
	return s.expenseForm(r, core.Expense{Date: today, Currency: settings.Currency})
}

func (s *Server) expenseLoad(r *http.Request, id string) ([]Field, int, string, error) {
	e, err := s.Service.Expense(r.Context(), id)
	if err != nil {
		return nil, 0, "", err
	}
	fields, err := s.expenseForm(r, e)
	return fields, e.Version, e.Vendor, err
}

func (s *Server) expenseSave(r *http.Request, id string, version int) (string, error) {
	v := r.PostFormValue
	return s.Service.SaveExpense(r.Context(), core.ExpenseInput{ID: id, Version: version, Category: v("category"), Vendor: v("vendor"), Date: v("date"), Currency: v("currency"), Amount: v("amount"), Tax: v("tax"), Notes: v("notes")})
}

func (s *Server) expenseDetail(w http.ResponseWriter, r *http.Request) error {
	e, err := s.Service.Expense(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	_, f, err := s.preferences(r)
	if err != nil {
		return err
	}
	return s.render(w, r, http.StatusOK, "detail", &View{Active: "expenses", Data: detailPage{Details: []Detail{{"Category", e.Category, ""}, {"Expense date", f.Date(e.Date), ""}, {"Amount", f.Money(e.Amount, e.Currency), ""},
		{"Tax included", f.Money(e.Tax, e.Currency), ""}, {"Currency", e.Currency, ""}, {"Notes", e.Notes, ""}}},
		Heading: Heading{Title: e.Vendor, Back: &Button{Text: "Expenses", Href: "/expenses"}, Actions: []Button{{Text: "Edit expense", Href: "/expenses/" + e.ID + "/edit", Style: "primary"}}}})
}
