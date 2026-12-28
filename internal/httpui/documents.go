package httpui

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/ihidzhov/invoice/internal/core"
	"github.com/ihidzhov/invoice/internal/document"
	"github.com/ihidzhov/invoice/internal/money"
	"github.com/ihidzhov/invoice/internal/pdf"
)

var kindTitles = map[core.Kind]string{core.Invoices: "Invoices", core.Quotes: "Quotes", core.Receipts: "Receipts", core.Credits: "Credit notes"}

var kindDescriptions = map[core.Kind]string{core.Invoices: "Manage issued invoices, track balances and follow up on payments.",
	core.Quotes:   "Prepare estimates, track client decisions and convert accepted quotes to invoices.",
	core.Receipts: "View receipts for payments you have recorded.", core.Credits: "Track adjustments to amounts on issued invoices."}

var kindStates = map[core.Kind][]string{core.Invoices: {"draft", "issued", "sent", "partial", "paid", "overdue", "void"},
	core.Quotes: {"draft", "issued", "expired", "accepted", "rejected", "converted"}, core.Receipts: {"issued", "void"}, core.Credits: {"draft", "issued"}}

func numberLabel(kind core.Kind, number string) string {
	if number == "" {
		return kind.Title() + " draft"
	}
	return number
}

func (s *Server) clientOptions(r *http.Request, selected string) ([]Option, error) {
	list, err := s.Service.Clients(r.Context(), core.Filter{Sort: "company", Activity: "all"})
	options := []Option{{"", "All clients"}}
	for _, c := range list.Rows {
		if !c.Archived || c.ID == selected {
			options = append(options, Option{c.ID, c.DisplayName()})
		}
	}
	return options, err
}

func (s *Server) documentList(kind core.Kind) handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		_, f, err := s.preferences(r)
		if err != nil {
			return err
		}
		filter := filterFrom(r, "date.desc", pageSize)
		list, err := s.Service.Documents(r.Context(), kind, filter)
		if err != nil {
			return err
		}
		clients, err := s.clientOptions(r, filter.ClientID)
		if err != nil {
			return err
		}
		states := []Option{{"", "All statuses"}}
		for _, state := range kindStates[kind] {
			states = append(states, Option{state, statusLabel(state)})
		}
		base := "/" + kindPath(kind)
		hasDue := kind == core.Invoices || kind == core.Quotes
		t := Records{Label: kindTitles[kind], Placeholder: "Search number or client…", Path: base, Selectable: kind == core.Invoices, EmptyHint: "Create a document to start tracking it here.",
			Filters: append([]Field{filterSelect("state", "Status filter", filter.State, states...), filterSelect("client", "Client filter", filter.ClientID, clients...)}, dateFilters(filter)...)}
		t.Columns = []Column{{Label: "Number", Key: "number"}, {Label: "Client", Key: "client"}, {Label: map[bool]string{true: "Payment date", false: "Issued"}[kind == core.Receipts], Key: "date"}}
		if hasDue {
			t.Columns = append(t.Columns, Column{Label: map[bool]string{true: "Expires", false: "Due date"}[kind == core.Quotes], Key: "due"})
		} else {
			t.Columns = append(t.Columns, Column{Label: "Original invoice", Key: "invoice"})
		}
		t.Columns = append(t.Columns, Column{Label: map[bool]string{true: "Received", false: "Total"}[kind == core.Receipts], Key: "total", Numeric: true})
		if kind == core.Invoices {
			t.Columns = append(t.Columns, Column{Label: "Paid", Key: "paid", Numeric: true}, Column{Label: "Balance", Key: "balance", Numeric: true})
		}
		t.Columns = append(t.Columns, Column{Label: "Currency"}, Column{Label: "Status", Key: "status"}, Column{Label: "Actions"})
		for _, d := range list.Rows {
			link := recordURL(string(kind), d.ID)
			menu := []Button{{Text: "View details", Href: link}, {Text: "Preview", Href: link + "/preview"}}
			if d.State == "draft" {
				menu = append(menu, Button{Text: "Edit draft", Href: link + "/edit"})
			}
			label := numberLabel(kind, d.Number)
			cells := []Cell{{Text: label, Href: link}, {Text: d.Client}, {Text: f.Date(d.Date)}}
			if hasDue {
				cells = append(cells, Cell{Text: f.Date(d.Due)})
			} else {
				cells = append(cells, Cell{Text: d.InvoiceNumber})
			}
			cells = append(cells, Cell{Text: f.Money(d.Total, d.Currency), Numeric: true})
			if kind == core.Invoices {
				cells = append(cells, Cell{Text: f.Money(d.Paid, d.Currency), Numeric: true}, Cell{Text: f.Money(d.Balance, d.Currency), Numeric: true})
			}
			t.Rows = append(t.Rows, TableRow{d.ID, label, append(cells, Cell{Text: d.Currency, Muted: true}, Cell{Status: d.Status}, Cell{Text: label, Menu: menu})})
		}
		finish(&t, filter, list, r)
		return s.render(w, r, http.StatusOK, "records", &View{Active: string(kind), Data: t, Heading: Heading{Title: kindTitles[kind], Description: kindDescriptions[kind],
			Actions: []Button{{Text: "New " + kind.Noun(), Href: base + "/new", Style: "primary", Icon: "plus"}}}})
	}
}

func (s *Server) documentCSV(kind core.Kind) handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		list, err := s.Service.Documents(r.Context(), kind, filterFrom(r, "date.desc", 0))
		if err != nil {
			return err
		}
		head := []string{"Number", "Client", "Date"}
		hasDue := kind == core.Invoices || kind == core.Quotes
		if hasDue {
			head = append(head, map[bool]string{true: "Expires", false: "Due date"}[kind == core.Quotes])
		} else {
			head = append(head, "Original invoice")
		}
		head = append(head, "Total")
		numeric := map[int]bool{4: true}
		if kind == core.Invoices {
			head = append(head, "Paid", "Balance")
			numeric[5], numeric[6] = true, true
		}
		rows := [][]string{append(head, "Currency", "Status")}
		for _, d := range list.Rows {
			row := []string{numberLabel(kind, d.Number), d.Client, d.Date}
			if hasDue {
				row = append(row, d.Due)
			} else {
				row = append(row, d.InvoiceNumber)
			}
			row = append(row, money.Major(d.Total, d.Currency))
			if kind == core.Invoices {
				row = append(row, money.Major(d.Paid, d.Currency), money.Major(d.Balance, d.Currency))
			}
			rows = append(rows, append(row, d.Currency, statusLabel(d.Status)))
		}
		return writeCSV(w, kindPath(kind), rows, numeric)
	}
}

type documentPage struct {
	Status   string
	Overview []Detail
	Items    []document.Row
	Summary  []document.SummaryRow
	Received string
	Linked   []Button
	HasMoney bool // show the payments and credits panel
	Actions  []Button
}

func confirmed(b Button, title, text string, danger bool) Button {
	b.ConfirmTitle, b.Confirm, b.Accept, b.Danger = title, text, b.Text, danger
	return b
}

func (s *Server) documentDetail(kind core.Kind) handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		if kind == core.Receipts {
			return s.receiptDetail(w, r)
		}
		d, err := s.Service.Document(r.Context(), kind, r.PathValue("id"))
		if err != nil {
			return err
		}
		_, f, err := s.preferences(r)
		if err != nil {
			return err
		}
		link := recordURL(string(kind), d.ID)
		label := numberLabel(kind, d.Number)
		page := documentPage{Status: d.Status, Summary: document.Summary(d, f), HasMoney: kind == core.Invoices, Overview: []Detail{{"Client", d.Client.DisplayName(), "/clients/" + d.ClientID}, {"Issue date", f.Date(d.Date), ""}}}
		switch kind {
		case core.Invoices:
			page.Overview = append(page.Overview, Detail{"Due date", f.Date(d.Due), ""})
		case core.Quotes:
			page.Overview = append(page.Overview, Detail{"Expiration date", f.Date(d.Due), ""})
		}
		page.Overview = append(page.Overview, Detail{"Currency", d.Currency, ""}, Detail{"Template", d.Template, ""}, Detail{"Purchase order", d.PO, ""})
		if d.InvoiceID != "" {
			page.Overview = append(page.Overview, Detail{"Original invoice", d.InvoiceNumber, "/invoices/" + d.InvoiceID})
		}
		if d.Notes != "" {
			page.Overview = append(page.Overview, Detail{"Notes", d.Notes, ""})
		}
		for _, item := range d.Items {
			page.Items = append(page.Items, document.Row{Text: item.Description, Quantity: item.Quantity.String() + " " + item.Unit, Tax: strings.TrimSpace(item.TaxName + " " + document.Tax(d, item)), Amount: f.Money(item.Totals.Total, d.Currency)})
		}
		if kind == core.Invoices {
			payments, err := s.Service.InvoicePayments(r.Context(), d.ID)
			if err != nil {
				return err
			}
			for _, p := range payments {
				text := f.Date(p.Date) + " · " + p.Method + " · " + f.Money(p.Amount, p.Currency)
				if p.ReversedAt != "" {
					text += " · Reversed"
				}
				page.Linked = append(page.Linked, Button{Text: text, Href: "/payments/" + p.ID})
			}
			credits, err := s.Service.InvoiceCredits(r.Context(), d.ID)
			if err != nil {
				return err
			}
			for _, c := range credits {
				page.Linked = append(page.Linked, Button{Text: numberLabel(core.Credits, c.Number) + " · " + f.Money(c.Total, c.Currency), Href: "/credit-notes/" + c.ID})
			}
		}
		const local = "This changes the document in your local workspace."
		button := func(action core.Action, text, style string) Button {
			return Button{Text: text, Style: style, Post: link + "/" + string(action)}
		}
		page.Actions = []Button{{Text: "Download PDF", Href: link + "/pdf", Icon: "download"}}
		for _, action := range d.Actions() {
			switch action {
			case core.Issue:
				page.Actions = append(page.Actions, confirmed(button(action, "Issue document", "primary"), "Issue document?", "Issuing locks the document number, line items and totals.", false))
			case core.Delete:
				page.Actions = append(page.Actions, confirmed(button(action, "Delete draft", "outline-danger"), "Delete this draft?", "This removes the draft from your workspace.", true))
			case core.Duplicate:
				page.Actions = append(page.Actions, confirmed(button(action, "Duplicate", ""), "Duplicate "+kind.Noun()+"?", "A new editable draft will open.", false))
			case core.MarkSent:
				page.Actions = append(page.Actions, confirmed(button(action, "Mark as sent", ""), "Mark as sent?", "Record that you already sent this invoice. This action only changes its status.", false))
			case core.Accept:
				page.Actions = append(page.Actions, confirmed(button(action, "Accept", "primary"), "Accept quote?", local, false))
			case core.Reject:
				page.Actions = append(page.Actions, confirmed(button(action, "Reject", "outline-danger"), "Reject quote?", local, true))
			case core.Convert:
				page.Actions = append(page.Actions, confirmed(button(action, "Convert to invoice", "primary"), "Convert quote to invoice?", "A new editable draft will open.", false))
			case core.Void:
				page.Actions = append(page.Actions, confirmed(button(action, "Void invoice", "outline-danger"), "Void invoice?", "The invoice stays in your records with its number, but nothing is owed on it. This cannot be undone.", true))
			}
		}
		if kind == core.Invoices && d.Posted() && d.Totals.Total > d.Credited {
			page.Actions = append(page.Actions, Button{Text: "Create credit note", Href: "/credit-notes/new?invoice=" + d.ID})
		}
		if d.ConvertedInvoiceID != "" {
			page.Actions = append(page.Actions, Button{Text: "Open converted invoice", Href: "/invoices/" + d.ConvertedInvoiceID})
		}
		if d.SourceQuoteID != "" {
			page.Actions = append(page.Actions, Button{Text: "Open original quote", Href: "/quotes/" + d.SourceQuoteID})
		}
		heading := detailHeading(kind, label, d.Client.DisplayName(), link)
		if d.State == "draft" {
			heading.Actions = append(heading.Actions, Button{Text: "Edit draft", Href: link + "/edit", Style: "primary"})
		} else if kind == core.Invoices && d.Posted() && d.Balance > 0 {
			heading.Actions = append(heading.Actions, Button{Text: "Record payment", Href: "/payments/new?invoice=" + d.ID, Style: "primary", Icon: "plus"})
		}
		return s.render(w, r, http.StatusOK, "document", &View{Active: string(kind), Heading: heading, Data: page, Version: d.Version})
	}
}

func detailHeading(kind core.Kind, label, client, link string) Heading {
	return Heading{Title: label, Description: kind.Title() + " · " + client, Back: &Button{Text: kindTitles[kind], Href: "/" + kindPath(kind)},
		Actions: []Button{{Text: "Preview", Href: link + "/preview", Icon: "file-description"}, {Text: "Print", Href: link + "/print", Icon: "printer"}}}
}

func (s *Server) receiptDetail(w http.ResponseWriter, r *http.Request) error {
	receipt, err := s.Service.Receipt(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	_, f, err := s.preferences(r)
	if err != nil {
		return err
	}
	link := "/receipts/" + receipt.ID
	page := documentPage{Status: receipt.State, Received: f.Money(receipt.Amount, receipt.Currency), Overview: []Detail{{"Client", receipt.Client.DisplayName(), "/clients/" + receipt.ClientID},
		{"Payment date", f.Date(receipt.Date), ""}, {"Currency", receipt.Currency, ""}, {"Template", receipt.Template, ""}, {"Payment method", receipt.Method, ""},
		{"Original invoice", receipt.InvoiceNumber, "/invoices/" + receipt.InvoiceID}},
		Actions: []Button{{Text: "Download PDF", Href: link + "/pdf", Icon: "download"}, {Text: "Linked payment", Href: "/payments/" + receipt.PaymentID}}}
	if receipt.Notes != "" {
		page.Overview = append(page.Overview, Detail{"Notes", receipt.Notes, ""})
	}
	return s.render(w, r, http.StatusOK, "document", &View{Active: "receipts", Heading: detailHeading(core.Receipts, receipt.Number, receipt.Client.DisplayName(), link), Data: page})
}

// paper loads any document as a printable page. Template and paper size can be
// changed for one preview without changing the record.
func (s *Server) paper(r *http.Request, kind core.Kind) (document.Paper, string, string, error) {
	_, f, err := s.preferences(r)
	if err != nil {
		return document.Paper{}, "", "", err
	}
	template, size := r.URL.Query().Get("template"), r.URL.Query().Get("paper")
	pick := func(chosen string, options []string, current string) string {
		if slices.Contains(options, chosen) {
			return chosen
		}
		return current
	}
	if kind == core.Receipts {
		receipt, err := s.Service.Receipt(r.Context(), r.PathValue("id"))
		receipt.Template, receipt.Paper = pick(template, core.Templates, receipt.Template), pick(size, core.Papers, receipt.Paper)
		return document.FromReceipt(receipt, f), receipt.Template, receipt.Paper, err
	}
	d, err := s.Service.Document(r.Context(), kind, r.PathValue("id"))
	if err != nil {
		return document.Paper{}, "", "", err
	}
	d.Template, d.Paper = pick(template, core.Templates, d.Template), pick(size, core.Papers, d.Paper)
	return document.FromDocument(d, f), d.Template, d.Paper, nil
}

func (s *Server) documentPreview(kind core.Kind, print bool) handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		paper, template, size, err := s.paper(r, kind)
		if err != nil {
			return err
		}
		link := recordURL(string(kind), r.PathValue("id"))
		choice := url.Values{"template": {template}, "paper": {size}}.Encode()
		return s.render(w, r, http.StatusOK, "preview", &View{Active: string(kind), MainClass: "document-preview-page", Data: map[string]any{"Paper": paper, "Path": link + "/preview", "AutoPrint": print,
			"Template": selectField("template", "Template", template, plain(core.Templates...)...), "Size": selectField("paper", "Paper size", size, paperOptions...)},
			Heading: Heading{Title: strings.TrimSpace(paper.Number + " preview"), Description: "Review the document before printing or saving a PDF.",
				Actions: []Button{{Text: "Back to details", Href: link}, {Text: "Download PDF", Href: link + "/pdf?" + choice, Icon: "download"}, {Text: "Print / Save PDF", ID: "print-document", Style: "primary", Icon: "printer"}}}})
	}
}

func (s *Server) documentPDF(kind core.Kind) handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		paper, template, size, err := s.paper(r, kind)
		if err != nil {
			return err
		}
		var logo []byte
		if paper.LogoID != "" {
			asset, err := s.Service.Asset(r.Context(), paper.LogoID)
			if err != nil {
				return err
			}
			logo = asset.Data
		}
		body, err := pdf.Render(paper, logo, paper.FileName())
		var unsupported *pdf.UnsupportedError
		if errors.As(err, &unsupported) {
			link := recordURL(string(kind), r.PathValue("id"))
			return s.render(w, r, http.StatusUnprocessableEntity, "error", &View{Active: string(kind), Heading: Heading{Title: "Use the browser to create this PDF",
				Actions: []Button{{Text: "Back to details", Href: link}, {Text: "Open print view", Href: link + "/print?" + url.Values{"template": {template}, "paper": {size}}.Encode(), Style: "primary", Icon: "printer"}}},
				Data: "The built-in PDF fonts cannot draw some characters in this document: " + unsupported.Characters + ". No file was created. Open the print view and choose Save as PDF, which uses the fonts of your computer."})
		} else if err != nil {
			return err
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", contentDisposition("attachment", paper.FileName()+".pdf"))
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		_, err = w.Write(body)
		return err
	}
}

func (s *Server) documentAction(kind core.Kind) handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, action := r.PathValue("id"), core.Action(r.PathValue("action"))
		version, _ := strconv.Atoi(r.PostFormValue("version"))
		link := recordURL(string(kind), id)
		result, err := s.Service.Perform(r.Context(), kind, id, version, action)
		if err != nil {
			return s.refuse(w, r, link, err)
		}
		switch action {
		case core.Delete:
			return s.done(w, r, "/"+kindPath(kind), "Draft deleted.")
		case core.Duplicate:
			return s.done(w, r, recordURL(string(kind), result)+"/edit", "Draft created from the original "+kind.Noun()+".")
		case core.Convert:
			return s.done(w, r, "/invoices/"+result+"/edit", "Invoice draft created from the quote.")
		}
		return s.done(w, r, link, "Document status updated.")
	}
}

// Receipts have a short form of their own.

func (s *Server) receiptFields(r *http.Request, in core.ReceiptInput) ([]Field, int, error) {
	payments, err := s.Service.Payments(r.Context(), core.Filter{Kind: "receiptable", Sort: "date", Desc: true})
	options := []Option{{"", "Choose a payment"}}
	for _, p := range payments.Rows {
		options = append(options, Option{p.ID, p.InvoiceNumber + " · " + p.Date + " · " + p.Currency + " " + money.Major(p.Amount, p.Currency)})
	}
	return []Field{required(selectField("paymentId", "Linked payment", in.PaymentID, options...)), selectField("template", "Document template", in.Template, plain(core.Templates...)...),
		selectField("paper", "Paper size", in.Paper, paperOptions...), wide(area("notes", "Notes", in.Notes))}, len(payments.Rows), err
}

func (s *Server) receiptView(w http.ResponseWriter, r *http.Request, in core.ReceiptInput, problem error) error {
	fields, available, err := s.receiptFields(r, in)
	if err != nil {
		return err
	}
	form := Form{Action: "/receipts", Panel: "Payment and receipt details", Fields: fields, Submit: "Create receipt", Class: "stack", Disabled: available == 0}
	if available == 0 {
		form.Note, form.NoteLink = "All recorded payments have a receipt.", &Button{Text: "Record a payment", Href: "/payments/new"}
	}
	status := http.StatusOK
	if problem != nil {
		status, form.Error = http.StatusUnprocessableEntity, applyErrors(form.Fields, problem)
	}
	return s.render(w, r, status, "form", &View{Active: "receipts", Data: form, Heading: Heading{Title: "New receipt", Description: "Create a receipt for a recorded payment.", Actions: []Button{{Text: "Cancel", Href: "/receipts"}}}})
}

func (s *Server) receiptForm(w http.ResponseWriter, r *http.Request) error {
	settings, _, err := s.preferences(r)
	if err != nil {
		return err
	}
	return s.receiptView(w, r, core.ReceiptInput{PaymentID: r.URL.Query().Get("payment"), Template: settings.Template, Paper: settings.Paper}, nil)
}

func (s *Server) receiptCreate(w http.ResponseWriter, r *http.Request) error {
	in := core.ReceiptInput{PaymentID: r.PostFormValue("paymentId"), Template: r.PostFormValue("template"), Paper: r.PostFormValue("paper"), Notes: r.PostFormValue("notes")}
	id, err := s.Service.CreateReceipt(r.Context(), in)
	if status, _ := describe(err); err != nil && status < http.StatusInternalServerError {
		return s.receiptView(w, r, in, err)
	} else if err != nil {
		return err
	}
	return s.done(w, r, "/receipts/"+id, "Receipt created.")
}

// readLogo returns an uploaded file, or nil when none was chosen.
func readLogo(r *http.Request) ([]byte, error) {
	file, _, err := r.FormFile("logo")
	if errors.Is(err, http.ErrMissingFile) || errors.Is(err, http.ErrNotMultipart) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, core.MaxLogoBytes+1))
}

// storeLogo saves an uploaded logo and returns its ID, or current without one.
func (s *Server) storeLogo(r *http.Request, current string) (string, error) {
	data, err := readLogo(r)
	if err != nil || len(data) == 0 {
		return current, err
	}
	id, err := s.Service.SaveLogo(r.Context(), data)
	if err != nil {
		return current, err
	}
	return id, nil
}

func (s *Server) uploadLogo(w http.ResponseWriter, r *http.Request) error {
	id, err := s.storeLogo(r, "")
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": id})
	return nil
}
