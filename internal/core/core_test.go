package core

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ihidzhov/invoice/internal/auth"
	"github.com/ihidzhov/invoice/internal/database"
	"github.com/ihidzhov/invoice/internal/money"
)

type fixture struct {
	*testing.T
	*Service
	ctx context.Context
}

// setup opens an empty workspace on 15 June 2026 with a business name.
func setup(t *testing.T) *fixture {
	t.Helper()
	db, err := database.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	s := New(db)
	s.now = func() time.Time { return time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC) }
	ctx, err := s.LocalContext(context.Background(), auth.Web)
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{t, s, ctx}
	f.must(s.CompleteSetup(ctx, Business{Name: "Студио Север", Address: Address{Line1: "Old street 1"}}, func(p *Preferences) { p.Timezone = "UTC" }))
	return f
}

func (f *fixture) must(err error) {
	f.Helper()
	if err != nil {
		f.Fatal(err)
	}
}

func get[T any](f *fixture) func(T, error) T {
	return func(value T, err error) T {
		f.Helper()
		f.must(err)
		return value
	}
}

func (f *fixture) client(company string) string {
	f.Helper()
	return get[string](f)(f.SaveClient(f.ctx, Client{Type: "company", Name: "Ann Lee", Company: company, Currency: "USD", Terms: 30, Email: "ann@example.com"}))
}

func (f *fixture) input(clientID, price string) DocumentInput {
	in := get[DocumentInput](f)(f.NewInput(f.ctx, Invoices, clientID, ""))
	in.Items = []ItemInput{{Description: "Work", Quantity: "1", Unit: "item", Price: price, DiscountKind: "percent", Discount: "0", Tax: "0"}}
	return in
}

func (f *fixture) invoice(clientID, price string) Document {
	f.Helper()
	id := get[string](f)(f.SaveDocument(f.ctx, Invoices, f.input(clientID, price), true))
	return f.doc(Invoices, id)
}

func (f *fixture) doc(kind Kind, id string) Document {
	f.Helper()
	return get[Document](f)(f.Document(f.ctx, kind, id))
}

func (f *fixture) pay(invoiceID, amount string) string {
	f.Helper()
	return get[string](f)(f.RecordPayment(f.ctx, PaymentInput{InvoiceID: invoiceID, Amount: amount, Method: "Credit Card", Date: "2026-06-15"}))
}

func (f *fixture) rejects(name string, err error, want string) {
	f.Helper()
	if err == nil {
		f.Errorf("%s: no error", name)
	} else if !strings.Contains(err.Error(), want) {
		f.Errorf("%s: got %q, want it to mention %q", name, err, want)
	}
}

func TestFreshWorkspaceIsEmpty(t *testing.T) {
	f := setup(t)
	d := get[Dashboard](f)(f.Dashboard(f.ctx, DashboardQuery{}))
	if d.Paid.Count+d.Outstanding.Count+d.Expenses.Count+len(d.Recent)+len(d.Payments) != 0 || len(d.Months) != 6 {
		t.Errorf("unexpected dashboard %+v", d)
	}
	if p := get[MCPPermissions](f)(f.MCPPermissions(f.ctx)); p != (MCPPermissions{Read: true, Confirm: true}) {
		t.Errorf("MCP must be off by default: %+v", p)
	}
}

func TestDraftDoesNotConsumeNumber(t *testing.T) {
	f := setup(t)
	c := f.client("Acme")
	for range 3 {
		id := get[string](f)(f.SaveDocument(f.ctx, Invoices, f.input(c, "10"), false))
		if d := f.doc(Invoices, id); d.Number != "" || d.State != "draft" {
			t.Fatalf("draft has number %q", d.Number)
		}
		get[string](f)(f.Perform(f.ctx, Invoices, id, 0, Delete))
	}
	if d := f.invoice(c, "10"); d.Number != "INV-0001" {
		t.Errorf("first number is %s", d.Number)
	}
}

func TestFailedIssueReturnsNumber(t *testing.T) {
	f := setup(t)
	c := f.client("Acme")
	_, err := f.SaveDocument(f.ctx, Invoices, f.input(c, "0"), true)
	f.rejects("zero total", err, "positive")
	if d := f.invoice(c, "5"); d.Number != "INV-0001" {
		t.Errorf("number %s", d.Number)
	}
}

func TestNumberingSettings(t *testing.T) {
	f := setup(t)
	c := f.client("Acme")
	f.must(f.SaveDocumentSettings(f.ctx, func(p *Preferences) { p.NumberFormat = "{year}/{prefix}/{number}" }, map[Kind]Sequence{Invoices: {"FA", 99}, Quotes: {"Q", 7}}))
	if d := f.invoice(c, "1"); d.Number != "2026/FA/0099" {
		t.Errorf("number %s", d.Number)
	}
	quote := get[string](f)(f.SaveDocument(f.ctx, Quotes, f.input(c, "1"), true))
	if d := f.doc(Quotes, quote); d.Number != "2026/Q/0007" {
		t.Errorf("quote number %s", d.Number)
	}
	// Going back to a used value must skip numbers that exist, also voided ones.
	voided := f.invoice(c, "1")
	get[string](f)(f.Perform(f.ctx, Invoices, voided.ID, voided.Version, Void))
	f.must(f.SaveDocumentSettings(f.ctx, func(*Preferences) {}, map[Kind]Sequence{Invoices: {"FA", 99}}))
	if d := f.invoice(c, "1"); d.Number != "2026/FA/0101" {
		t.Errorf("number after reset %s", d.Number)
	}
	in := f.input(c, "1")
	in.Number = "2026/fa/0100"
	_, err := f.SaveDocument(f.ctx, Invoices, in, false)
	f.rejects("reused voided number", err, "already in use")
	f.rejects("bad format", f.SaveDocumentSettings(f.ctx, func(p *Preferences) { p.NumberFormat = "{prefix}{foo}" }, nil), "{number}")
}

func TestConcurrentIssuingHasNoDuplicates(t *testing.T) {
	f := setup(t)
	c := f.client("Acme")
	const n = 25
	in := f.input(c, "1")
	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			if _, err := f.SaveDocument(f.ctx, Invoices, in, true); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	list := get[List[DocumentRow]](f)(f.Documents(f.ctx, Invoices, Filter{Sort: "number"}))
	if len(list.Rows) != n || list.Rows[0].Number != "INV-0001" || list.Rows[n-1].Number != "INV-0025" {
		t.Errorf("%d invoices, %s to %s", len(list.Rows), list.Rows[0].Number, list.Rows[len(list.Rows)-1].Number)
	}
}

func TestIssuedInvoiceIsHistorical(t *testing.T) {
	f := setup(t)
	c := f.client("Acme")
	product := get[string](f)(f.SaveProduct(f.ctx, ProductInput{Type: "service", Name: "Design", Unit: "hour", Price: "80.50", Tax: "20", Currency: "USD"}))
	in := f.input(c, "80.50")
	in.Items[0].ProductID, in.Items[0].Tax, in.Items[0].Quantity = product, "20", "2.5"
	id := get[string](f)(f.SaveDocument(f.ctx, Invoices, in, true))
	before := f.doc(Invoices, id)
	if before.Totals.Total != 24150 || before.Business.Name != "Студио Север" {
		t.Fatalf("unexpected invoice %+v", before.Totals)
	}
	current := get[Client](f)(f.Client(f.ctx, c))
	current.Company, current.BillingAddress = "Renamed", Address{Line1: "New address"}
	get[string](f)(f.SaveClient(f.ctx, current))
	f.must(f.ArchiveClient(f.ctx, c, true))
	f.must(f.SaveBusiness(f.ctx, Business{Name: "Other name"}))
	get[string](f)(f.SaveProduct(f.ctx, ProductInput{ID: product, Version: 1, Type: "service", Name: "Changed", Unit: "day", Price: "1", Tax: "0", Currency: "USD"}))
	f.must(f.SaveTaxes(f.ctx, func(p *Preferences) { p.TaxMode = "inclusive" }, nil))
	after := f.doc(Invoices, id)
	if after.Client != before.Client || after.Business != before.Business || after.Items[0] != before.Items[0] || after.Totals.Total != before.Totals.Total {
		t.Errorf("history changed: %+v", after)
	}

	edit := before.Input()
	edit.Notes = "changed"
	_, err := f.SaveDocument(f.ctx, Invoices, edit, false)
	f.rejects("editing an issued invoice", err, "no longer be changed")
	_, err = f.Perform(f.ctx, Invoices, id, 0, Delete)
	f.rejects("deleting an issued invoice", err, "not available")
	// The database refuses as well, should application code ever try.
	for _, statement := range []string{"UPDATE invoices SET total = 1", "UPDATE invoices SET notes = 'x'", "DELETE FROM invoices", "UPDATE invoice_items SET description = 'x'", "DELETE FROM invoice_items", "DELETE FROM activity"} {
		if _, err := f.db.Exec(statement); err == nil {
			t.Errorf("%s succeeded", statement)
		}
	}
}

func TestDocumentValidation(t *testing.T) {
	f := setup(t)
	c := f.client("Acme")
	for name, test := range map[string]struct {
		change func(*DocumentInput)
		want   string
	}{
		"no client":           {func(in *DocumentInput) { in.ClientID = "" }, "Select a client"},
		"unknown client":      {func(in *DocumentInput) { in.ClientID = "x" }, "Select a client"},
		"due before date":     {func(in *DocumentInput) { in.Due = "2020-01-01" }, "on or after"},
		"invalid date":        {func(in *DocumentInput) { in.Date = "2026-02-30" }, "valid issue date"},
		"no items":            {func(in *DocumentInput) { in.Items = nil }, "at least one"},
		"no description":      {func(in *DocumentInput) { in.Items[0].Description = " " }, "description is required"},
		"zero quantity":       {func(in *DocumentInput) { in.Items[0].Quantity = "0" }, "above zero"},
		"negative price":      {func(in *DocumentInput) { in.Items[0].Price = "-5" }, "unit price"},
		"tax above 100":       {func(in *DocumentInput) { in.Items[0].Tax = "101" }, "between 0 and 100"},
		"large discount":      {func(in *DocumentInput) { in.Items[0].DiscountKind, in.Items[0].Discount = "fixed", "11" }, "larger than"},
		"unsupported money":   {func(in *DocumentInput) { in.Currency = "XXX" }, "currency"},
		"unknown template":    {func(in *DocumentInput) { in.Template = "../etc" }, "template"},
		"control characters":  {func(in *DocumentInput) { in.Notes = "a\x00b" }, "cannot be used"},
		"unknown catalog row": {func(in *DocumentInput) { in.Items[0].ProductID = "nope" }, "unknown catalog item"},
	} {
		in := f.input(c, "10")
		test.change(&in)
		_, err := f.SaveDocument(f.ctx, Invoices, in, false)
		var validation *ValidationError
		if !errors.As(err, &validation) {
			t.Errorf("%s: got %v", name, err)
			continue
		}
		f.rejects(name, err, test.want)
	}
}

func TestStaleEditIsRefused(t *testing.T) {
	f := setup(t)
	id := get[string](f)(f.SaveDocument(f.ctx, Invoices, f.input(f.client("Acme"), "10"), false))
	first, second := f.doc(Invoices, id).Input(), f.doc(Invoices, id).Input()
	get[string](f)(f.SaveDocument(f.ctx, Invoices, first, false))
	_, err := f.SaveDocument(f.ctx, Invoices, second, false)
	f.rejects("stale edit", err, "another window")
}

func TestPaymentLifecycle(t *testing.T) {
	f := setup(t)
	c := f.client("Acme")
	d := f.invoice(c, "100")
	pay := func(amount, date string) error {
		_, err := f.RecordPayment(f.ctx, PaymentInput{InvoiceID: d.ID, Amount: amount, Method: "Credit Card", Date: date})
		return err
	}
	f.rejects("overpayment", pay("100.01", "2026-06-15"), "at or below")
	f.rejects("zero", pay("0", "2026-06-15"), "positive")
	f.rejects("fraction of a cent", pay("10.005", "2026-06-15"), "2 decimal places")
	f.rejects("future date", pay("10", "2026-06-16"), "between")
	f.rejects("before the invoice", pay("10", "2026-06-14"), "between")

	partial := f.pay(d.ID, "40.25")
	if d = f.doc(Invoices, d.ID); d.Status != "partial" || d.Balance != 5975 || d.Paid != 4025 {
		t.Errorf("after partial payment: %s %d", d.Status, d.Balance)
	}
	_, err := f.Perform(f.ctx, Invoices, d.ID, 0, Void)
	f.rejects("voiding a paid invoice", err, "not available")
	rest := f.pay(d.ID, "59.75")
	if d = f.doc(Invoices, d.ID); d.Status != "paid" || d.Balance != 0 {
		t.Errorf("after full payment: %s %d", d.Status, d.Balance)
	}

	receipt := get[string](f)(f.CreateReceipt(f.ctx, ReceiptInput{PaymentID: rest, Template: "Modern", Paper: "A4"}))
	if r := get[Receipt](f)(f.Receipt(f.ctx, receipt)); r.Number != "REC-0001" || r.Amount != 5975 || r.Client.Company != "Acme" {
		t.Errorf("receipt %+v", r)
	}
	_, err = f.CreateReceipt(f.ctx, ReceiptInput{PaymentID: rest, Template: "Modern", Paper: "A4"})
	f.rejects("second receipt", err, "unavailable")

	f.rejects("reversal without a reason", f.ReversePayment(f.ctx, rest, " "), "Reason")
	f.must(f.ReversePayment(f.ctx, rest, "Returned by the bank"))
	f.rejects("second reversal", f.ReversePayment(f.ctx, rest, "again"), "already")
	if d = f.doc(Invoices, d.ID); d.Status != "partial" || d.Balance != 5975 {
		t.Errorf("after reversal: %s %d", d.Status, d.Balance)
	}
	if r := get[Receipt](f)(f.Receipt(f.ctx, receipt)); r.State != "void" {
		t.Errorf("receipt state %s", r.State)
	}
	f.must(f.ReversePayment(f.ctx, partial, "Wrong invoice"))
	get[string](f)(f.Perform(f.ctx, Invoices, d.ID, 0, Void))
	if _, err := f.db.Exec("UPDATE payments SET amount = 1"); err == nil {
		t.Error("a payment amount was changed")
	}
	f.must(Verify(f.ctx, f.db))
}

func TestConcurrentPaymentsCannotOverpay(t *testing.T) {
	f := setup(t)
	d := f.invoice(f.client("Acme"), "100")
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			f.RecordPayment(f.ctx, PaymentInput{InvoiceID: d.ID, Amount: "30", Method: "Credit Card", Date: "2026-06-15"})
		})
	}
	wg.Wait()
	if d = f.doc(Invoices, d.ID); d.Paid != 9000 || d.Balance != 1000 {
		t.Errorf("paid %d, balance %d", d.Paid, d.Balance)
	}
}

func TestStatusOrder(t *testing.T) {
	f := setup(t)
	c := f.client("Acme")
	in := f.input(c, "10")
	in.Date, in.Due = "2026-05-01", "2026-06-14"
	id := get[string](f)(f.SaveDocument(f.ctx, Invoices, in, true))
	if d := f.doc(Invoices, id); d.Status != "overdue" {
		t.Errorf("status %s", d.Status)
	}
	in.Due = "2026-06-15"
	today := get[string](f)(f.SaveDocument(f.ctx, Invoices, in, true))
	if d := f.doc(Invoices, today); d.Status != "issued" {
		t.Errorf("due today is %s", d.Status)
	}
	f.pay(id, "5")
	// The list and the detail page must agree on every status.
	for _, row := range get[List[DocumentRow]](f)(f.Documents(f.ctx, Invoices, Filter{})).Rows {
		if d := f.doc(Invoices, row.ID); d.Status != row.Status || d.Balance != row.Balance || d.Paid != row.Paid {
			t.Errorf("%s: list %s %d, detail %s %d", d.Number, row.Status, row.Balance, d.Status, d.Balance)
		}
	}
	if list := get[List[DocumentRow]](f)(f.Documents(f.ctx, Invoices, Filter{State: "overdue"})); list.Total != 1 || list.Rows[0].ID != id {
		t.Errorf("overdue filter %+v", list)
	}
}

func TestCreditNotes(t *testing.T) {
	f := setup(t)
	d := f.invoice(f.client("Acme"), "100")
	credit := func(price string, issue bool) (string, error) {
		in := get[DocumentInput](f)(f.NewInput(f.ctx, Credits, "", d.ID))
		in.Items[0].Price = price
		in.Currency = "EUR" // must follow the invoice, not the form
		return f.SaveDocument(f.ctx, Credits, in, issue)
	}
	_, err := credit("100.01", false)
	f.rejects("credit above the total", err, "exceeds")
	partial := get[string](f)(credit("30", true))
	if n := f.doc(Credits, partial); n.Number != "CN-0001" || n.Currency != "USD" || n.InvoiceNumber != d.Number || n.Client.Company != "Acme" {
		t.Errorf("credit note %+v", n)
	}
	if d = f.doc(Invoices, d.ID); d.Balance != 7000 || d.Credited != 3000 || d.Status != "issued" {
		t.Errorf("after credit: %s %d", d.Status, d.Balance)
	}
	// Two drafts that fit separately cannot both be issued.
	first, second := get[string](f)(credit("50", false)), get[string](f)(credit("50", false))
	get[string](f)(f.Perform(f.ctx, Credits, first, 0, Issue))
	_, err = f.Perform(f.ctx, Credits, second, 0, Issue)
	f.rejects("credits above the total", err, "exceeds")
	if _, err := f.RecordPayment(f.ctx, PaymentInput{InvoiceID: d.ID, Amount: "20.01", Method: "Credit Card", Date: "2026-06-15"}); err == nil {
		t.Error("payment above the credited balance was accepted")
	}
	f.pay(d.ID, "20")
	get[string](f)(credit("20", true))
	if d = f.doc(Invoices, d.ID); d.Status != "paid" || d.Balance != 0 {
		t.Errorf("settled invoice: %s %d", d.Status, d.Balance)
	}
	f.must(Verify(f.ctx, f.db))
}

func TestQuoteConversion(t *testing.T) {
	f := setup(t)
	c := f.client("Acme")
	id := get[string](f)(f.SaveDocument(f.ctx, Quotes, f.input(c, "250"), true))
	_, err := f.Perform(f.ctx, Quotes, id, 0, Convert)
	f.rejects("converting an unaccepted quote", err, "not available")
	get[string](f)(f.Perform(f.ctx, Quotes, id, 0, Accept))

	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() { f.Perform(f.ctx, Quotes, id, 0, Convert) })
	}
	wg.Wait()
	list := get[List[DocumentRow]](f)(f.Documents(f.ctx, Invoices, Filter{}))
	quote := f.doc(Quotes, id)
	if list.Total != 1 || quote.State != "converted" || quote.ConvertedInvoiceID != list.Rows[0].ID || list.Rows[0].Total != 25000 || list.Rows[0].State != "draft" {
		t.Fatalf("converted into %d invoices, quote %s", list.Total, quote.State)
	}
	// Deleting the unissued invoice makes the quote convertible again.
	get[string](f)(f.Perform(f.ctx, Invoices, list.Rows[0].ID, 0, Delete))
	if quote = f.doc(Quotes, id); quote.State != "accepted" || !quote.Can(Convert) {
		t.Errorf("quote is %s", quote.State)
	}
}

func TestExpiredQuote(t *testing.T) {
	f := setup(t)
	in := f.input(f.client("Acme"), "10")
	in.Date, in.Due = "2026-05-01", "2026-06-01"
	id := get[string](f)(f.SaveDocument(f.ctx, Quotes, in, true))
	if d := f.doc(Quotes, id); d.Status != "expired" {
		t.Errorf("status %s", d.Status)
	}
	_, err := f.Perform(f.ctx, Quotes, id, 0, Accept)
	f.rejects("accepting an expired quote", err, "expired")
	copyID := get[string](f)(f.Perform(f.ctx, Quotes, id, 0, Duplicate))
	if d := f.doc(Quotes, copyID); d.Date != "2026-06-15" || d.State != "draft" || d.Totals.Total != 1000 {
		t.Errorf("duplicate %+v", d)
	}
}

func TestArchivedClient(t *testing.T) {
	f := setup(t)
	c := f.client("Acme")
	in := f.input(c, "10")
	f.must(f.ArchiveClient(f.ctx, c, true))
	_, err := f.SaveDocument(f.ctx, Invoices, in, false)
	f.rejects("invoice for an archived client", err, "archived")
	if n := get[List[Client]](f)(f.Clients(f.ctx, Filter{})).Total; n != 0 {
		t.Errorf("%d active clients", n)
	}
	if n := get[List[Client]](f)(f.Clients(f.ctx, Filter{Activity: "archived"})).Total; n != 1 {
		t.Errorf("%d archived clients", n)
	}
	f.must(f.ArchiveClient(f.ctx, c, false))
	get[string](f)(f.SaveDocument(f.ctx, Invoices, in, false))
}

func TestSearchFoldsUnicode(t *testing.T) {
	f := setup(t)
	f.client("Фирма Изток")
	f.client("100% Wool_Co")
	for query, want := range map[string]int{"фирма": 1, "ИЗТОК": 1, "%": 1, "_": 1, "zzz": 0, "": 2} {
		if got := get[List[Client]](f)(f.Clients(f.ctx, Filter{Query: query})).Total; got != want {
			t.Errorf("search %q found %d, want %d", query, got, want)
		}
	}
}

func TestPaginationAndSort(t *testing.T) {
	f := setup(t)
	c := f.client("Acme")
	for _, price := range []string{"3", "1", "2", "5", "4"} {
		f.invoice(c, price)
	}
	page := get[List[DocumentRow]](f)(f.Documents(f.ctx, Invoices, Filter{Sort: "total", PerPage: 2, Page: 3}))
	if page.Total != 5 || page.Pages != 3 || len(page.Rows) != 1 || page.Rows[0].Total != 500 || page.First != 5 {
		t.Errorf("page %+v", page)
	}
	if page = get[List[DocumentRow]](f)(f.Documents(f.ctx, Invoices, Filter{Sort: "total; DROP TABLE invoices", PerPage: 2, Page: 99})); page.Page != 3 {
		t.Errorf("page %d", page.Page)
	}
}

func TestReports(t *testing.T) {
	f := setup(t)
	a, b := f.client("Acme"), f.client("Beta")
	sale := func(client, currency, date, price, tax string) string {
		in := f.input(client, price)
		in.Currency, in.Date, in.Due, in.Items[0].Tax = currency, date, "2026-12-31", tax
		return get[string](f)(f.SaveDocument(f.ctx, Invoices, in, true))
	}
	may := sale(a, "USD", "2026-05-10", "100", "20")
	june := sale(b, "USD", "2026-06-02", "50", "10")
	sale(a, "EUR", "2026-06-03", "999", "0")
	voided := sale(a, "USD", "2026-06-04", "777", "0")
	get[string](f)(f.Perform(f.ctx, Invoices, voided, 0, Void))
	get[string](f)(f.SaveDocument(f.ctx, Invoices, f.input(a, "888"), false))
	credit := get[DocumentInput](f)(f.NewInput(f.ctx, Credits, "", june))
	credit.Items[0].Price = "10"
	get[string](f)(f.SaveDocument(f.ctx, Credits, credit, true))
	f.pay(may, "70")
	reversed := f.pay(may, "5")
	f.must(f.ReversePayment(f.ctx, reversed, "Mistake"))
	get[string](f)(f.SaveExpense(f.ctx, ExpenseInput{Category: "Office", Vendor: "Shop", Date: "2026-06-01", Currency: "USD", Amount: "12.34", Tax: "2"}))

	report := func(key, from, to string) Report {
		return get[Report](f)(f.Report(f.ctx, ReportQuery{key, "USD", from, to}))
	}
	for _, c := range []struct {
		key, from, to string
		total         int64
		rows          int
	}{
		{"sales", "", "", 12000 + 5500 - 1100, 2}, {"sales", "2026-06-01", "2026-06-30", 4400, 1}, {"clients", "", "", 16400, 2},
		{"products", "", "", 14000, 1}, {"tax", "", "", 2000 + 400, 2}, {"payments", "", "", 7000, 1}, {"outstanding", "", "", 5000 + 4400, 2},
		{"overdue", "", "", 0, 0}, {"expenses", "", "", 1234, 1}, {"income", "", "", 7000 - 1234, 1},
	} {
		if r := report(c.key, c.from, c.to); r.Total != c.total || len(r.Rows) != c.rows {
			t.Errorf("%s: total %d in %d rows, want %d in %d", c.key, r.Total, len(r.Rows), c.total, c.rows)
		}
	}
	if r := report("tax", "", ""); r.Rows[0].Labels[0] != "Sales Tax 20%" || r.Rows[0].Amounts[0] != 10000 || r.Rows[1].Amounts[1] != 400 {
		t.Errorf("tax rows %+v", r.Rows)
	}
	_, err := f.Report(f.ctx, ReportQuery{"sales", "USD", "2026-07-01", "2026-06-01"})
	f.rejects("reversed period", err, "before")

	d := get[Dashboard](f)(f.Dashboard(f.ctx, DashboardQuery{Currency: "USD"}))
	if d.Outstanding != (Metric{9400, 2}) || d.Paid.Count != 0 || d.Expenses != (Metric{1234, 1}) || d.Months[5] != (MonthTotals{"2026-06", 7000, 1234}) {
		t.Errorf("dashboard %+v", d)
	}
	if amounts := get[[]Amount](f)(f.ClientBalances(f.ctx, a)); len(amounts) != 2 || amounts[0] != (Amount{"EUR", 99900}) || amounts[1] != (Amount{"USD", 5000}) {
		t.Errorf("balances must stay separate per currency: %+v", amounts)
	}
}

func TestCustomDashboardRange(t *testing.T) {
	f := setup(t)
	d := get[Dashboard](f)(f.Dashboard(f.ctx, DashboardQuery{Range: "custom", From: "2026-01-20", To: "2026-03-02"}))
	if len(d.Months) != 3 || d.Months[0].Month != "2026-01" || d.Months[2].Month != "2026-03" {
		t.Errorf("months %+v", d.Months)
	}
	d = get[Dashboard](f)(f.Dashboard(f.ctx, DashboardQuery{Range: "custom", From: "2020-01-20", To: "2026-01-31"}))
	if len(d.Months) != 12 || !d.Clipped || d.Months[0].Month != "2025-02" {
		t.Errorf("clipped months %+v", d.Months)
	}
}

func TestExpenseValidation(t *testing.T) {
	f := setup(t)
	base := ExpenseInput{Category: "Office", Vendor: "Shop", Date: "2026-06-01", Currency: "JPY", Amount: "500", Tax: "50"}
	id := get[string](f)(f.SaveExpense(f.ctx, base))
	if e := get[Expense](f)(f.Expense(f.ctx, id)); e.Amount != 500 || e.Tax != 50 {
		t.Errorf("JPY expense %+v", e)
	}
	for want, change := range map[string]func(*ExpenseInput){
		"no decimal places": func(e *ExpenseInput) { e.Amount = "1.5" }, "cannot exceed": func(e *ExpenseInput) { e.Tax = "501" },
		"category": func(e *ExpenseInput) { e.Category = "Yachts" }, "Vendor": func(e *ExpenseInput) { e.Vendor = "" }, "above zero": func(e *ExpenseInput) { e.Amount, e.Tax = "0", "0" },
	} {
		in := base
		change(&in)
		_, err := f.SaveExpense(f.ctx, in)
		f.rejects(want, err, want)
	}
}

func TestUniqueSKU(t *testing.T) {
	f := setup(t)
	p := ProductInput{Type: "product", Name: "A", SKU: "ab-1", Unit: "item", Price: "0.0035", Tax: "0", Currency: "USD"}
	id := get[string](f)(f.SaveProduct(f.ctx, p))
	if got := get[Product](f)(f.Product(f.ctx, id)); got.Price != money.MustParse("0.0035") {
		t.Errorf("price %s", got.Price)
	}
	p.SKU = "AB-1"
	_, err := f.SaveProduct(f.ctx, p)
	f.rejects("duplicate SKU", err, "already in use")
}

func TestMCPActorLimits(t *testing.T) {
	f := setup(t)
	c := f.client("Acme")
	draft := get[string](f)(f.SaveDocument(f.ctx, Invoices, f.input(c, "10"), false))
	issued := f.invoice(c, "10")
	ctx, err := f.LocalContext(context.Background(), auth.MCP)
	f.must(err)
	_, issue := f.Perform(ctx, Invoices, draft, 0, Issue)
	_, saveIssued := f.SaveDocument(ctx, Invoices, f.input(c, "1"), true)
	_, pay := f.RecordPayment(ctx, PaymentInput{InvoiceID: issued.ID, Amount: "1", Method: "Credit Card", Date: "2026-06-15"})
	_, remove := f.Perform(ctx, Invoices, draft, 0, Delete)
	for name, err := range map[string]error{"issue": issue, "save and issue": saveIssued, "pay": pay, "delete": remove,
		"settings": f.SaveMCPPermissions(ctx, MCPPermissions{Enabled: true, Write: true}), "business": f.SaveBusiness(ctx, Business{Name: "x"})} {
		if !errors.Is(err, auth.ErrForbidden) {
			t.Errorf("%s through MCP: %v", name, err)
		}
	}
	get[string](f)(f.SaveDocument(ctx, Invoices, f.input(c, "1"), false))
}

func TestDryRunStoresNothing(t *testing.T) {
	f := setup(t)
	if _, err := f.SaveClient(DryRun(f.ctx), Client{Type: "individual", Name: "Ann", Currency: "USD"}); err != nil {
		t.Fatal(err)
	}
	if n := get[List[Client]](f)(f.Clients(f.ctx, Filter{Activity: "all"})).Total; n != 0 {
		t.Errorf("%d clients stored", n)
	}
	_, err := f.SaveClient(DryRun(f.ctx), Client{Type: "company", Name: "Ann", Currency: "USD"})
	f.rejects("invalid dry run", err, "Company name")
}

func TestChangeRequestRunsOnce(t *testing.T) {
	f := setup(t)
	id := get[string](f)(f.AddChangeRequest(f.ctx, "create_client", "Create Ann", map[string]string{"name": "Ann"}))
	f.must(f.DecideRequest(f.ctx, id, true))
	f.rejects("second approval", f.DecideRequest(f.ctx, id, true), "already been decided")
}

func TestActivityHistory(t *testing.T) {
	f := setup(t)
	c := f.client("Acme")
	d := f.invoice(c, "10")
	f.pay(d.ID, "10")
	events := get[[]Event](f)(f.ClientActivity(f.ctx, c, 10))
	if len(events) != 4 || events[0].Action != "recorded" || events[1].Action != "issued" || events[3].Label != "Acme" {
		t.Errorf("events %+v", events)
	}
}

func TestLogoValidation(t *testing.T) {
	f := setup(t)
	for _, data := range [][]byte{nil, []byte("<svg onload=alert(1)>"), []byte("\x89PNG\r\n\x1a\nbroken"), make([]byte, MaxLogoBytes+1)} {
		if _, err := f.SaveLogo(f.ctx, data); err == nil {
			t.Errorf("accepted %d bytes that are not an image", len(data))
		}
	}
}

func TestVerifyDetectsTampering(t *testing.T) {
	f := setup(t)
	get[string](f)(f.SaveDocument(f.ctx, Invoices, f.input(f.client("Acme"), "10"), false))
	f.must(Verify(f.ctx, f.db))
	if _, err := f.db.Exec("UPDATE invoices SET total = total + 1"); err != nil {
		t.Fatal(err)
	}
	f.rejects("changed total", Verify(f.ctx, f.db), "do not match")
}
