package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/ihidzhov/invoice/internal/auth"
	"github.com/ihidzhov/invoice/internal/money"
)

// Kind is a document type. The values double as route and sequence names.
type Kind string

const (
	Invoices Kind = "invoices"
	Quotes   Kind = "quotes"
	Receipts Kind = "receipts"
	Credits  Kind = "credits"
)

var Kinds = []Kind{Invoices, Quotes, Receipts, Credits}

func (k Kind) Title() string {
	return map[Kind]string{Invoices: "Invoice", Quotes: "Quote", Receipts: "Receipt", Credits: "Credit note"}[k]
}

func (k Kind) Noun() string { return strings.ToLower(k.Title()) }

func (k Kind) table() string {
	return map[Kind]string{Invoices: "invoices", Quotes: "quotes", Receipts: "receipts", Credits: "credit_notes"}[k]
}

func (k Kind) items() string {
	return map[Kind]string{Invoices: "invoice_items", Quotes: "quote_items", Credits: "credit_note_items"}[k]
}

// Item is one stored line. Its financial input is embedded for calculation.
type Item struct {
	ProductID, ProductName, Description, Unit string
	money.Line
	Totals money.LineTotals
}

// Document is an invoice, quote or credit note.
type Document struct {
	Kind                                                        Kind
	ID, Number, State, ClientID, Date, Due                      string
	Terms                                                       int
	PO, Currency, Template, Paper, Accent, TaxMode              string
	Shipping                                                    money.Shipping
	TaxExempt                                                   bool
	Notes, Conditions, Instructions, Bank, LogoID               string
	Version                                                     int
	InvoiceID, InvoiceNumber, SourceQuoteID, ConvertedInvoiceID string

	// Business and Client are live while the document is a draft and frozen
	// snapshots afterwards.
	Business Business
	Client   Client

	Items                   []Item
	Totals                  money.Totals
	Paid, Credited, Balance int64
	Status                  string // display state, including paid and overdue
}

// Posted reports whether an invoice or credit note counts financially.
func (d Document) Posted() bool { return d.State == "issued" || d.State == "sent" }

func (d Document) lines() []money.Line {
	lines := make([]money.Line, len(d.Items))
	for i, item := range d.Items {
		lines[i] = item.Line
	}
	return lines
}

func (d *Document) calculate() error {
	totals, err := money.Calculate(money.Order{Currency: d.Currency, TaxMode: d.TaxMode, Lines: d.lines(), Shipping: d.Shipping, Exempt: d.TaxExempt})
	if err != nil {
		return err
	}
	d.Totals = totals
	for i := range d.Items {
		d.Items[i].Totals = totals.Lines[i]
	}
	return nil
}

// invoiceStatus derives the display status. The SQL in documentRows mirrors it.
func invoiceStatus(state string, balance, paid int64, due, today string) string {
	switch {
	case state != "issued" && state != "sent":
		return state
	case balance == 0:
		return "paid"
	case due < today:
		return "overdue"
	case paid > 0:
		return "partial"
	}
	return state
}

func quoteStatus(state, due, today string) string {
	if state == "issued" && due < today {
		return "expired"
	}
	return state
}

func loadDocument(ctx context.Context, q querier, owner string, kind Kind, id, today string) (Document, error) {
	d := Document{Kind: kind, ID: id}
	if kind.items() == "" {
		return d, ErrNotFound
	}
	due, link := "due_date, terms", "coalesce(source_quote_id, ''), '', '', ''"
	switch kind {
	case Quotes:
		link = "'', coalesce((SELECT id FROM invoices WHERE source_quote_id = d.id), ''), '', ''"
	case Credits:
		due, link = "'', 0", "'', '', invoice_id, (SELECT number FROM invoices WHERE id = d.invoice_id)"
	}
	var business, client string
	err := q.QueryRowContext(ctx, `SELECT number, state, client_id, issue_date, `+due+`, po, currency, template, paper, accent, tax_mode, shipping_micro, shipping_tax_name, shipping_tax_micro, tax_exempt,
		notes, conditions, instructions, bank, coalesce(logo_id, ''), version, business_json, client_json, `+link+
		` FROM `+kind.table()+` d WHERE id = ? AND owner_id = ?`, id, owner).
		Scan(&d.Number, &d.State, &d.ClientID, &d.Date, &d.Due, &d.Terms, &d.PO, &d.Currency, &d.Template, &d.Paper, &d.Accent, &d.TaxMode, &d.Shipping.Amount, &d.Shipping.TaxName, &d.Shipping.TaxRate, &d.TaxExempt,
			&d.Notes, &d.Conditions, &d.Instructions, &d.Bank, &d.LogoID, &d.Version, &business, &client, &d.SourceQuoteID, &d.ConvertedInvoiceID, &d.InvoiceID, &d.InvoiceNumber)
	if errors.Is(err, sql.ErrNoRows) {
		return d, ErrNotFound
	} else if err != nil {
		return d, err
	}
	rows, err := q.QueryContext(ctx, `SELECT coalesce(product_id, ''), product_name, description, quantity_micro, unit, price_micro, discount_kind, discount_micro, tax_name, tax_micro
		FROM `+kind.items()+` WHERE document_id = ? ORDER BY position`, id)
	d.Items, err = collect(rows, err, func(r *sql.Rows) (i Item, err error) {
		err = r.Scan(&i.ProductID, &i.ProductName, &i.Description, &i.Quantity, &i.Unit, &i.Price, &i.DiscountKind, &i.Discount, &i.TaxName, &i.TaxRate)
		return i, err
	})
	if err != nil {
		return d, err
	}
	if err := d.calculate(); err != nil {
		return d, err
	}
	if d.State == "draft" {
		err = d.fillParties(ctx, q, owner)
	} else {
		d.Business, d.Client, err = decodeParties(business, client)
	}
	if err != nil {
		return d, err
	}
	d.Status = d.State
	d.Balance = d.Totals.Total
	switch kind {
	case Invoices:
		if err := q.QueryRowContext(ctx, "SELECT paid, credited, balance FROM invoice_balances WHERE id = ?", id).Scan(&d.Paid, &d.Credited, &d.Balance); err != nil {
			return d, err
		}
		d.Status = invoiceStatus(d.State, d.Balance, d.Paid, d.Due, today)
	case Quotes:
		d.Status = quoteStatus(d.State, d.Due, today)
	}
	return d, nil
}

// fillParties loads the live details for a draft. Credit notes repeat the
// parties of the invoice they adjust.
func (d *Document) fillParties(ctx context.Context, q querier, owner string) (err error) {
	if d.Kind == Credits && d.InvoiceID != "" {
		var business, client string
		if err := q.QueryRowContext(ctx, "SELECT business_json, client_json FROM invoices WHERE id = ? AND owner_id = ?", d.InvoiceID, owner).Scan(&business, &client); err != nil {
			return err
		}
		if business != "" {
			if d.Business, d.Client, err = decodeParties(business, client); err != nil {
				return err
			}
		}
	} else {
		if d.Business, err = loadBusiness(ctx, q, owner); err != nil {
			return err
		}
		if d.ClientID != "" {
			if d.Client, err = loadClient(ctx, q, owner, d.ClientID); err != nil {
				return err
			}
		}
	}
	if d.LogoID != "" {
		d.Business.LogoID = d.LogoID
	}
	return nil
}

func (s *Service) Document(ctx context.Context, kind Kind, id string) (Document, error) {
	actor, err := auth.Authorize(ctx, auth.Read)
	if err != nil {
		return Document{}, err
	}
	prefs, err := loadPreferences(ctx, s.db, actor.OwnerID)
	if err != nil {
		return Document{}, err
	}
	return loadDocument(ctx, s.db, actor.OwnerID, kind, id, prefs.today(s.now()))
}

// ItemInput and DocumentInput carry submitted text. Totals are deliberately
// absent: they are always calculated here.
type ItemInput struct {
	ProductID, Description, Quantity, Unit, Price, DiscountKind, Discount, Tax string
	TaxName                                                                    string // empty with a zero rate means non-taxable
}

type DocumentInput struct {
	ID                                            string
	Version                                       int
	Number, ClientID, InvoiceID, Date, Due        string
	Terms                                         int
	PO, Currency, Template, Paper, TaxMode        string
	Shipping, ShippingTaxName, ShippingTax        string
	TaxExempt                                     bool
	Notes, Conditions, Instructions, Bank, LogoID string
	Items                                         []ItemInput
}

const maxItems = 500

// build turns input into a calculated document. With lenient set, unfinished
// fields are tolerated so that the editor can show a preview while typing.
func build(ctx context.Context, q querier, owner string, kind Kind, in DocumentInput, prefs Preferences, lenient bool) (Document, error) {
	e := &ValidationError{}
	d := Document{Kind: kind, ID: in.ID, Version: in.Version, State: "draft", ClientID: in.ClientID, InvoiceID: in.InvoiceID, LogoID: in.LogoID, Accent: prefs.DocumentAccent, TaxExempt: in.TaxExempt}
	d.Number = e.line("number", kind.Title()+" number", in.Number, 60, false)
	d.Date = e.date("date", "Issue date", in.Date)
	d.PO = e.line("po", "Purchase order number", in.PO, 100, false)
	d.Currency = e.choice("currency", "currency", in.Currency, money.Currencies...)
	d.Template = e.choice("template", "document template", in.Template, Templates...)
	d.Paper = e.choice("paper", "paper size", in.Paper, Papers...)
	d.TaxMode = e.choice("taxMode", "tax mode", in.TaxMode, money.Exclusive, money.Inclusive)
	d.Shipping.Amount = e.decimal("shipping", "Shipping", orZero(in.Shipping))
	d.Shipping.TaxName, d.Shipping.TaxRate = e.tax("shippingTax", "Shipping tax", in.ShippingTaxName, in.ShippingTax, prefs.TaxLabel)
	d.Notes = e.text("notes", "Notes", in.Notes, 10000, false)
	d.Conditions = e.text("conditions", "Terms and conditions", in.Conditions, 20000, false)
	d.Instructions = e.text("instructions", "Payment instructions", in.Instructions, 10000, false)
	d.Bank = e.text("bank", "Bank details", in.Bank, 5000, false)
	if kind != Credits {
		d.Terms = e.days("terms", "Payment terms", in.Terms)
		label := "Due date"
		if kind == Quotes {
			label = "Expiration date"
		}
		if d.Due = e.date("due", label, in.Due); validDate(d.Date) && validDate(d.Due) && d.Due < d.Date {
			e.add("due", "The %s must be on or after the issue date.", strings.ToLower(label))
		}
	}
	if len(in.Items) == 0 {
		e.add("items", "Add at least one line item.")
	}
	if len(in.Items) > maxItems {
		return d, invalid("items", "A document can have at most %d line items.", maxItems)
	}
	for index, row := range in.Items {
		name := func(key string) string { return fmt.Sprintf("item_%d_%s", index, key) }
		label := func(text string) string { return fmt.Sprintf("Item %d %s", index+1, text) }
		item := Item{ProductID: row.ProductID, Description: e.text(name("description"), label("description"), row.Description, 10000, true),
			Unit: e.line(name("unit"), label("unit"), row.Unit, 30, false)}
		item.Quantity = e.decimal(name("quantity"), label("quantity"), row.Quantity)
		if item.Quantity == 0 && row.Quantity != "" {
			e.add(name("quantity"), "Item %d needs a quantity above zero.", index+1)
		}
		item.Price = e.decimal(name("price"), label("unit price"), row.Price)
		item.DiscountKind = row.DiscountKind
		if item.DiscountKind != money.Fixed {
			item.DiscountKind = money.Percent
		}
		item.Discount = e.decimal(name("discount"), label("discount"), orZero(row.Discount))
		item.TaxName, item.TaxRate = e.tax(name("tax"), label("tax"), row.TaxName, row.Tax, prefs.TaxLabel)
		if item.ProductID != "" {
			product, err := scanProduct(q.QueryRowContext(ctx, productSelect+" AND id = ?", owner, item.ProductID))
			if errors.Is(err, ErrNotFound) {
				e.add(name("productId"), "Item %d uses an unknown catalog item.", index+1)
				item.ProductID = ""
			} else if err != nil {
				return d, err
			}
			item.ProductName = product.Name
		}
		d.Items = append(d.Items, item)
	}
	if lenient {
		e = &ValidationError{}
	}
	if err := d.calculate(); err != nil {
		field := "shipping"
		var line *money.LineError
		if errors.As(err, &line) {
			field = fmt.Sprintf("item_%d_%s", line.Index, line.Field)
		}
		message := err.Error()
		if line == nil {
			message = "The document total is too large."
		}
		e.add(field, "%s", message)
	}
	if err := d.linkParties(ctx, q, owner, e, lenient); err != nil {
		return d, err
	}
	d.Status, d.Balance = "draft", d.Totals.Total
	return d, e.err()
}

func orZero(value string) string {
	if strings.TrimSpace(value) == "" {
		return "0"
	}
	return value
}

// linkParties resolves the client, or the original invoice for a credit note.
func (d *Document) linkParties(ctx context.Context, q querier, owner string, e *ValidationError, lenient bool) error {
	if d.Kind == Credits {
		original, err := loadDocument(ctx, q, owner, Invoices, d.InvoiceID, "")
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		if err != nil || !original.Posted() {
			d.InvoiceID = ""
			if !lenient {
				e.add("invoiceId", "Choose an issued original invoice.")
			}
			return nil
		}
		// These always follow the original, whatever the form submitted.
		if d.Currency != original.Currency || d.TaxMode != original.TaxMode || d.TaxExempt != original.TaxExempt {
			d.Currency, d.TaxMode, d.TaxExempt = original.Currency, original.TaxMode, original.TaxExempt
			if err := d.calculate(); err != nil {
				e.add("items", "%v", err)
			}
		}
		d.ClientID, d.InvoiceNumber = original.ClientID, original.Number
		if available := original.Totals.Total - original.Credited; !lenient && d.Totals.Total > available {
			e.add("items", "The adjustment exceeds the %s %s available to credit.", d.Currency, money.Major(available, d.Currency))
		}
	} else if d.ClientID == "" {
		if !lenient {
			e.add("clientId", "Select a client from the suggestions.")
		}
	} else if _, err := loadClient(ctx, q, owner, d.ClientID); errors.Is(err, ErrNotFound) {
		d.ClientID = ""
		e.add("clientId", "Select a client from the suggestions.")
	} else if err != nil {
		return err
	}
	return d.fillParties(ctx, q, owner)
}

// Preview calculates an unfinished document without storing it. The returned
// document is usable even when there is a validation error.
func (s *Service) Preview(ctx context.Context, kind Kind, in DocumentInput) (Document, error) {
	actor, err := auth.Authorize(ctx, auth.Read)
	if err != nil {
		return Document{}, err
	}
	prefs, err := loadPreferences(ctx, s.db, actor.OwnerID)
	if err != nil {
		return Document{}, err
	}
	return build(ctx, s.db, actor.OwnerID, kind, in, prefs, true)
}

// NewInput returns the starting values of the document editor.
func (s *Service) NewInput(ctx context.Context, kind Kind, clientID, invoiceID string) (DocumentInput, error) {
	settings, err := s.Settings(ctx)
	if err != nil {
		return DocumentInput{}, err
	}
	in := settings.newInput(settings.today(s.now()))
	if clientID != "" {
		if client, err := s.Client(ctx, clientID); err == nil && !client.Archived {
			in.ClientID, in.Currency, in.Terms, in.Due = client.ID, client.Currency, client.Terms, AddDays(in.Date, client.Terms)
			in.TaxExempt = client.TaxExempt
		}
	}
	if kind == Credits && invoiceID != "" {
		if original, err := s.Document(ctx, Invoices, invoiceID); err == nil && original.Posted() {
			credit := original.Input()
			in.InvoiceID, in.Currency, in.TaxMode, in.TaxExempt, in.Items = original.ID, original.Currency, original.TaxMode, original.TaxExempt, credit.Items
			in.Shipping, in.ShippingTaxName, in.ShippingTax = credit.Shipping, credit.ShippingTaxName, credit.ShippingTax
		}
	}
	return in, nil
}

func (p Preferences) newInput(today string) DocumentInput {
	shippingTax, shippingRate := SplitTax(p.ShippingTax)
	return DocumentInput{Date: today, Due: AddDays(today, p.Terms), Terms: p.Terms, Currency: p.Currency, Template: p.Template, Paper: p.Paper, TaxMode: p.TaxMode,
		Shipping: "0", ShippingTaxName: shippingTax, ShippingTax: orZero(shippingRate), Notes: p.Notes, Conditions: p.Conditions, Instructions: p.Instructions, Bank: p.Bank,
		Items: []ItemInput{{Quantity: "1", Unit: "item", Price: "0", DiscountKind: money.Percent, Discount: "0", Tax: "0"}}}
}

// Input converts a stored document back to editable values.
func (d Document) Input() DocumentInput {
	in := DocumentInput{ID: d.ID, Version: d.Version, Number: d.Number, ClientID: d.ClientID, InvoiceID: d.InvoiceID, Date: d.Date, Due: d.Due, Terms: d.Terms,
		PO: d.PO, Currency: d.Currency, Template: d.Template, Paper: d.Paper, TaxMode: d.TaxMode, Shipping: d.Shipping.Amount.String(),
		ShippingTaxName: d.Shipping.TaxName, ShippingTax: d.Shipping.TaxRate.String(), TaxExempt: d.TaxExempt,
		Notes: d.Notes, Conditions: d.Conditions, Instructions: d.Instructions, Bank: d.Bank, LogoID: d.LogoID}
	for _, item := range d.Items {
		in.Items = append(in.Items, ItemInput{item.ProductID, item.Description, item.Quantity.String(), item.Unit, item.Price.String(), item.DiscountKind, item.Discount.String(), item.TaxRate.String(), item.TaxName})
	}
	return in
}

// SaveDocument stores a draft and optionally issues it in the same transaction.
func (s *Service) SaveDocument(ctx context.Context, kind Kind, in DocumentInput, issue bool) (string, error) {
	permission := auth.WriteDrafts
	if issue {
		permission = auth.Finalize
	}
	id := in.ID
	err := s.write(ctx, permission, func(t *tx) (err error) {
		if id, err = t.saveDraft(kind, in, ""); err == nil && issue {
			err = t.issue(kind, id)
		}
		return err
	})
	return id, err
}

func (t *tx) saveDraft(kind Kind, in DocumentInput, sourceQuoteID string) (string, error) {
	prefs, err := loadPreferences(t.ctx, t, t.owner)
	if err != nil {
		return "", err
	}
	d, err := build(t.ctx, t, t.owner, kind, in, prefs, false)
	if err != nil {
		return "", err
	}
	if err := t.checkAsset(d.LogoID); err != nil {
		return "", err
	}
	if d.Number != "" {
		if taken, err := t.numberTaken(kind, d.Number, d.ID); err != nil {
			return "", err
		} else if taken {
			return "", invalid("number", "This document number is already in use.")
		}
	}
	columns := []string{"number", "client_id", "issue_date", "po", "currency", "template", "paper", "tax_mode", "shipping_micro", "shipping_tax_name", "shipping_tax_micro", "shipping_tax", "tax_exempt", "notes", "conditions", "instructions", "bank",
		"logo_id", "subtotal", "discount", "tax", "shipping", "total", "updated_at"}
	values := []any{d.Number, d.ClientID, d.Date, d.PO, d.Currency, d.Template, d.Paper, d.TaxMode, d.Shipping.Amount, d.Shipping.TaxName, d.Shipping.TaxRate, d.Totals.ShippingTax, d.TaxExempt, d.Notes, d.Conditions, d.Instructions, d.Bank,
		nullable(d.LogoID), d.Totals.Subtotal, d.Totals.Discount, d.Totals.Tax, d.Totals.Shipping, d.Totals.Total, t.stamp}
	if kind == Credits {
		columns, values = append(columns, "invoice_id"), append(values, d.InvoiceID)
	} else {
		columns, values = append(columns, "due_date", "terms"), append(values, d.Due, d.Terms)
	}
	action := "updated"
	if d.ID == "" {
		action, d.ID = "created", newID()
		if client, err := loadClient(t.ctx, t, t.owner, d.ClientID); err != nil {
			return "", err
		} else if client.Archived && kind != Credits && sourceQuoteID == "" {
			return "", invalid("clientId", "This client is archived. Restore the client before creating new documents.")
		}
		columns, values = append(columns, "id", "owner_id", "state", "accent", "created_at"), append(values, d.ID, t.owner, "draft", d.Accent, t.stamp)
		if sourceQuoteID != "" {
			columns, values = append(columns, "source_quote_id"), append(values, sourceQuoteID)
		}
		err = t.exec("INSERT INTO "+kind.table()+" ("+strings.Join(columns, ", ")+") VALUES (?"+strings.Repeat(",?", len(columns)-1)+")", values...)
	} else {
		if err := t.requireDraft(kind, d.ID); err != nil {
			return "", err
		}
		values = append(values, d.ID, t.owner, d.Version)
		err = t.execOne(errStale, "UPDATE "+kind.table()+" SET "+strings.Join(columns, " = ?, ")+" = ?, version = version + 1 WHERE id = ? AND owner_id = ? AND version = ? AND state = 'draft'", values...)
	}
	if err != nil {
		return "", err
	}
	if err := t.exec("DELETE FROM "+kind.items()+" WHERE document_id = ?", d.ID); err != nil {
		return "", err
	}
	for i, item := range d.Items {
		if err := t.exec("INSERT INTO "+kind.items()+" VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)", d.ID, i, nullable(item.ProductID), item.ProductName, item.Description,
			item.Quantity, item.Unit, item.Price, item.DiscountKind, item.Discount, item.TaxRate,
			item.Totals.Gross, item.Totals.Discount, item.Totals.Net, item.Totals.Tax, item.Totals.Total, item.TaxName); err != nil {
			return "", err
		}
	}
	return d.ID, t.log(action, string(kind), d.ID, d.ClientID, draftLabel(kind, d.Number))
}

func draftLabel(kind Kind, number string) string {
	if number != "" {
		return number
	}
	return kind.Title() + " draft"
}

func nullable(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func (t *tx) requireDraft(kind Kind, id string) error {
	var state string
	if err := t.scan("SELECT state FROM "+kind.table()+" WHERE id = ? AND owner_id = ?", []any{id, t.owner}, &state); err != nil {
		return err
	}
	if state != "draft" {
		return conflict("This %s has been issued and can no longer be changed.", kind.Noun())
	}
	return nil
}

func (t *tx) numberTaken(kind Kind, number, except string) (bool, error) {
	var n int
	err := t.scan("SELECT count(*) FROM "+kind.table()+" WHERE owner_id = ? AND number = ? COLLATE NOCASE AND id <> ?", []any{t.owner, number, except}, &n)
	return n > 0, err
}

// nextNumber takes the next free number of a sequence. The write transaction
// holds SQLite's only write lock, so concurrent issuing cannot read the same
// value, and a rollback returns the number unused.
func (t *tx) nextNumber(kind Kind, prefs Preferences) (string, error) {
	var sequence Sequence
	if err := t.scan("SELECT prefix, next FROM document_sequences WHERE owner_id = ? AND kind = ?", []any{t.owner, kind}, &sequence.Prefix, &sequence.Next); err != nil {
		return "", err
	}
	for {
		number := strings.NewReplacer("{prefix}", sequence.Prefix, "{number}", fmt.Sprintf("%04d", sequence.Next), "{year}", prefs.today(t.now)[:4]).Replace(prefs.NumberFormat)
		sequence.Next++
		taken, err := t.numberTaken(kind, number, "")
		if err != nil {
			return "", err
		}
		if !taken {
			return number, t.exec("UPDATE document_sequences SET next = ? WHERE owner_id = ? AND kind = ?", sequence.Next, t.owner, kind)
		}
	}
}

// issue finalizes a draft: it assigns the number and freezes both parties.
func (t *tx) issue(kind Kind, id string) error {
	if err := t.requireDraft(kind, id); err != nil {
		return err
	}
	prefs, err := loadPreferences(t.ctx, t, t.owner)
	if err != nil {
		return err
	}
	d, err := loadDocument(t.ctx, t, t.owner, kind, id, prefs.today(t.now))
	if err != nil {
		return err
	}
	if d.Totals.Total <= 0 {
		return conflict("The document total must be positive to issue it.")
	}
	if strings.TrimSpace(d.Business.Name) == "" {
		return conflict("Enter your business name in Settings before you issue documents.")
	}
	if kind == Credits {
		original, err := loadDocument(t.ctx, t, t.owner, Invoices, d.InvoiceID, "")
		if err != nil {
			return err
		}
		if !original.Posted() || original.Currency != d.Currency {
			return conflict("The original invoice is no longer open for adjustments.")
		}
		if available := original.Totals.Total - original.Credited; d.Totals.Total > available {
			return conflict("The adjustment exceeds the %s %s available to credit.", d.Currency, money.Major(available, d.Currency))
		}
	}
	if d.Number == "" {
		if d.Number, err = t.nextNumber(kind, prefs); err != nil {
			return err
		}
	}
	business, err := json.Marshal(d.Business)
	if err != nil {
		return err
	}
	client, err := json.Marshal(d.Client)
	if err != nil {
		return err
	}
	if err := t.execOne(errStale, "UPDATE "+kind.table()+" SET state='issued', number=?, business_json=?, client_json=?, issued_at=?, updated_at=?, version=version+1 WHERE id=? AND state='draft'",
		d.Number, string(business), string(client), t.stamp, t.stamp, id); err != nil {
		return err
	}
	return t.log("issued", string(kind), id, d.ClientID, d.Number)
}

// Action is a document state transition offered in the interface.
type Action string

const (
	Issue     Action = "issue"
	MarkSent  Action = "send"
	Accept    Action = "accept"
	Reject    Action = "reject"
	Void      Action = "void"
	Delete    Action = "delete"
	Duplicate Action = "duplicate"
	Convert   Action = "convert"
)

// Actions lists the transitions that the current state permits.
func (d Document) Actions() []Action {
	var out []Action
	if d.State == "draft" {
		out = append(out, Issue, Delete)
	}
	if d.Kind != Credits {
		out = append(out, Duplicate)
	}
	switch {
	case d.Kind == Invoices && d.Posted():
		if d.State == "issued" {
			out = append(out, MarkSent)
		}
		if d.Paid == 0 && d.Credited == 0 {
			out = append(out, Void)
		}
	case d.Kind == Quotes && d.Status == "issued":
		out = append(out, Accept, Reject)
	case d.Kind == Quotes && d.Status == "expired":
		out = append(out, Reject)
	case d.Kind == Quotes && d.State == "accepted":
		out = append(out, Convert)
	}
	return out
}

func (d Document) Can(action Action) bool {
	for _, allowed := range d.Actions() {
		if allowed == action {
			return true
		}
	}
	return false
}

var transitions = map[Action]struct{ state, past string }{
	MarkSent: {"sent", "marked as sent"}, Accept: {"accepted", "accepted"}, Reject: {"rejected", "rejected"}, Void: {"void", "voided"},
}

// Perform executes a transition. It returns the ID of the document to show
// next: a new draft for Duplicate and Convert, empty after Delete.
func (s *Service) Perform(ctx context.Context, kind Kind, id string, version int, action Action) (string, error) {
	result := id
	err := s.write(ctx, auth.Finalize, func(t *tx) error {
		prefs, err := loadPreferences(t.ctx, t, t.owner)
		if err != nil {
			return err
		}
		today := prefs.today(t.now)
		d, err := loadDocument(t.ctx, t, t.owner, kind, id, today)
		if err != nil {
			return err
		}
		if !d.Can(action) {
			return conflict("This %s is %s, so the action is not available.", kind.Noun(), d.Status)
		}
		if version != 0 && version != d.Version && action != Duplicate {
			return errStale
		}
		switch action {
		case Issue:
			return t.issue(kind, id)
		case Delete:
			result = ""
			return t.deleteDraft(d)
		case Duplicate:
			in := d.Input()
			in.ID, in.Version, in.Number, in.Date, in.Due = "", 0, "", today, AddDays(today, d.Terms)
			result, err = t.saveDraft(kind, in, "")
			return err
		case Convert:
			in := d.Input()
			in.ID, in.Version, in.Number, in.Date, in.Due = "", 0, "", today, AddDays(today, d.Terms)
			if result, err = t.saveDraft(Invoices, in, id); err != nil {
				return err
			}
			if err := t.setState(d, "converted"); err != nil {
				return err
			}
			return t.log("converted to an invoice", string(kind), id, d.ClientID, d.Number)
		}
		next := transitions[action]
		if err := t.setState(d, next.state); err != nil {
			return err
		}
		return t.log(next.past, string(kind), id, d.ClientID, d.Number)
	})
	return result, err
}

func (t *tx) setState(d Document, state string) error {
	return t.execOne(errStale, "UPDATE "+d.Kind.table()+" SET state = ?, updated_at = ?, version = version + 1 WHERE id = ? AND state = ?", state, t.stamp, d.ID, d.State)
}

func (t *tx) deleteDraft(d Document) error {
	if err := t.execOne(errStale, "DELETE FROM "+d.Kind.table()+" WHERE id = ? AND owner_id = ? AND state = 'draft'", d.ID, t.owner); err != nil {
		return err
	}
	if d.SourceQuoteID != "" {
		// Without its invoice, the quote can be converted again.
		if err := t.exec("UPDATE quotes SET state = 'accepted', updated_at = ?, version = version + 1 WHERE id = ? AND state = 'converted'", t.stamp, d.SourceQuoteID); err != nil {
			return err
		}
	}
	return t.log("deleted", string(d.Kind), d.ID, d.ClientID, draftLabel(d.Kind, d.Number))
}

// CreditOptions lists issued invoices that still have an amount to credit.
func (s *Service) CreditOptions(ctx context.Context) ([]DocumentRow, error) {
	return s.openInvoices(ctx, "total > credited")
}

// PayableInvoices lists issued invoices with an open balance.
func (s *Service) PayableInvoices(ctx context.Context) ([]DocumentRow, error) {
	return s.openInvoices(ctx, "balance > 0")
}

func (s *Service) openInvoices(ctx context.Context, condition string) ([]DocumentRow, error) {
	actor, err := auth.Authorize(ctx, auth.Read)
	if err != nil {
		return nil, err
	}
	l := documentRows(Invoices, actor.OwnerID, "")
	l.and("state IN ('issued','sent') AND " + condition)
	list, err := runList(ctx, s.db, l, Filter{Sort: "date", Desc: true}, scanDocumentRow)
	return list.Rows, err
}

// DocumentRow is one line of a document list.
type DocumentRow struct {
	ID, Number, State, Status, ClientID, Client, Date, Due, PO, Currency, InvoiceID, InvoiceNumber string
	Total, Paid, Credited, Balance                                                                 int64
}

func documentRows(kind Kind, owner, today string) listQuery {
	client := `coalesce(nullif(json_extract(nullif(d.client_json, ''), '$.company'), ''), json_extract(nullif(d.client_json, ''), '$.name'),
		(SELECT coalesce(nullif(company, ''), name) FROM clients WHERE id = d.client_id))`
	var args []any
	var base string
	switch kind {
	case Invoices:
		base = `SELECT d.id, d.number, d.state, CASE WHEN d.state NOT IN ('issued','sent') THEN d.state WHEN b.balance = 0 THEN 'paid' WHEN d.due_date < ? THEN 'overdue'
			WHEN b.paid > 0 THEN 'partial' ELSE d.state END AS status, d.client_id, ` + client + ` AS client, d.issue_date AS date, d.due_date AS due, d.po, d.currency,
			'' AS invoice_id, '' AS invoice, d.total, b.paid, b.credited, b.balance FROM invoices d JOIN invoice_balances b ON b.id = d.id WHERE d.owner_id = ?`
		args = []any{today, owner}
	case Quotes:
		base = `SELECT d.id, d.number, d.state, CASE WHEN d.state = 'issued' AND d.due_date < ? THEN 'expired' ELSE d.state END AS status, d.client_id, ` + client + ` AS client,
			d.issue_date AS date, d.due_date AS due, d.po, d.currency, '' AS invoice_id, '' AS invoice, d.total, 0 AS paid, 0 AS credited, 0 AS balance FROM quotes d WHERE d.owner_id = ?`
		args = []any{today, owner}
	case Credits:
		base = `SELECT d.id, d.number, d.state, d.state AS status, d.client_id, ` + client + ` AS client, d.issue_date AS date, '' AS due, d.po, d.currency,
			d.invoice_id, (SELECT number FROM invoices WHERE id = d.invoice_id) AS invoice, d.total, 0 AS paid, 0 AS credited, 0 AS balance FROM credit_notes d WHERE d.owner_id = ?`
		args = []any{owner}
	case Receipts:
		base = `SELECT d.id, d.number, d.state, d.state AS status, d.client_id, ` + client + ` AS client, d.receipt_date AS date, '' AS due, '' AS po, d.currency,
			d.invoice_id, (SELECT number FROM invoices WHERE id = d.invoice_id) AS invoice, d.amount AS total, 0 AS paid, 0 AS credited, 0 AS balance FROM receipts d WHERE d.owner_id = ?`
		args = []any{owner}
	}
	return listQuery{base: base, args: args, tie: "number DESC, id", sorts: map[string]string{"number": "number", "client": "fi_lower(client)", "date": "date", "due": "due",
		"invoice": "invoice", "total": "total", "paid": "paid", "balance": "balance", "status": "status"}}
}

func scanDocumentRow(r *sql.Rows) (d DocumentRow, err error) {
	err = r.Scan(&d.ID, &d.Number, &d.State, &d.Status, &d.ClientID, &d.Client, &d.Date, &d.Due, &d.PO, &d.Currency, &d.InvoiceID, &d.InvoiceNumber,
		&d.Total, &d.Paid, &d.Credited, &d.Balance)
	return d, err
}

// Documents lists one document type.
func (s *Service) Documents(ctx context.Context, kind Kind, f Filter) (List[DocumentRow], error) {
	actor, err := auth.Authorize(ctx, auth.Read)
	if err != nil {
		return List[DocumentRow]{}, err
	}
	today, err := s.Today(ctx)
	if err != nil {
		return List[DocumentRow]{}, err
	}
	l := documentRows(kind, actor.OwnerID, today)
	l.common(f, "number", "client", "po")
	l.dates(f, "date")
	if f.State != "" {
		l.and("status = ?", f.State)
	}
	if f.ClientID != "" {
		l.and("client_id = ?", f.ClientID)
	}
	return runList(ctx, s.db, l, f, scanDocumentRow)
}

// InvoiceCredits lists every credit note of one invoice, drafts included.
func (s *Service) InvoiceCredits(ctx context.Context, invoiceID string) ([]DocumentRow, error) {
	actor, err := auth.Authorize(ctx, auth.Read)
	if err != nil {
		return nil, err
	}
	l := documentRows(Credits, actor.OwnerID, "")
	l.and("invoice_id = ?", invoiceID)
	list, err := runList(ctx, s.db, l, Filter{Sort: "date"}, scanDocumentRow)
	return list.Rows, err
}
