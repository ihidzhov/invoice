package core

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ihidzhov/invoice/internal/auth"
	"github.com/ihidzhov/invoice/internal/database"
	"github.com/ihidzhov/invoice/internal/money"
)

func TestUSDefaults(t *testing.T) {
	f := setup(t)
	s := get[Settings](f)(f.Settings(f.ctx))
	if s.Currency != "USD" || s.Paper != "Letter" || s.DateFormat != "mdy" || s.TaxLabel != "Sales Tax" || s.Terms != 30 || len(s.Taxes) != 0 || len(s.Methods) != 10 || s.Sequences[Invoices] != (Sequence{"INV", 1}) {
		t.Errorf("defaults %+v", s)
	}
	formatter := s.Formatter()
	if got := formatter.Money(123456, "USD") + " " + formatter.Date("2026-06-05"); got != "$1,234.56 06/05/2026" {
		t.Errorf("formats %s", got)
	}
}

func TestAddressValidation(t *testing.T) {
	f := setup(t)
	save := func(a Address) (Address, error) {
		id, err := f.SaveClient(f.ctx, Client{Type: "individual", Name: "Ann", Currency: "USD", BillingAddress: a})
		if err != nil {
			return a, err
		}
		c, err := f.Client(f.ctx, id)
		return c.BillingAddress, err
	}
	got := get[Address](f)(save(Address{City: "Austin", State: "texas", PostalCode: "78701-1234", Country: "U.S.A."}))
	if got.State != "TX" || got.Country != UnitedStates {
		t.Errorf("normalized address %+v", got)
	}
	_, err := save(Address{State: "Bavaria", Country: "US"})
	f.rejects("state", err, "US state")
	_, err = save(Address{PostalCode: "7870", Country: "US"})
	f.rejects("ZIP Code", err, "ZIP Code")
	if got = get[Address](f)(save(Address{City: "Sofia", State: "Sofia City", PostalCode: "1000", Country: "Bulgaria"})); got.State != "Sofia City" {
		t.Errorf("international address %+v", got)
	}
}

func TestSocialSecurityNumbersAreRefused(t *testing.T) {
	f := setup(t)
	_, err := f.SaveClient(f.ctx, Client{Type: "individual", Name: "Ann", Currency: "USD", TaxID: "123-45-6789"})
	f.rejects("client", err, "Social Security Number")
	f.rejects("business", f.SaveBusiness(f.ctx, Business{Name: "A", TaxID: "123 45 6789"}), "Social Security Number")
	f.must(f.SaveBusiness(f.ctx, Business{Name: "A", TaxID: "12-3456789"}))
}

func TestSalesTaxOnDocuments(t *testing.T) {
	f := setup(t)
	f.must(f.SaveTaxes(f.ctx, func(p *Preferences) { p.ShippingTax = "Sales Tax|8.25" }, []TaxRate{{Name: "Sales Tax", Rate: money.MustParse("8.25")}}))
	in := f.input(f.client("Acme"), "100")
	if in.ShippingTaxName != "Sales Tax" || in.ShippingTax != "8.25" {
		t.Fatalf("shipping default %+v", in)
	}
	in.Shipping = "10"
	in.Items[0].Tax, in.Items[0].TaxName = "6", "County Tax"
	in.Items = append(in.Items, ItemInput{Description: "Labor", Quantity: "1", Unit: "item", Price: "50", Discount: "0", Tax: "0"})
	d := f.doc(Invoices, get[string](f)(f.SaveDocument(f.ctx, Invoices, in, true)))
	if d.Totals.Tax != 683 || d.Totals.Total != 16683 || len(d.Totals.Taxes) != 2 || d.Items[1].TaxName != "" {
		t.Errorf("totals %+v", d.Totals)
	}
	report := get[Report](f)(f.Report(f.ctx, ReportQuery{"tax", "USD", "", ""}))
	var labels []string
	for _, row := range report.Rows {
		labels = append(labels, row.Labels[0])
	}
	if strings.Join(labels, ",") != "County Tax 6%,Sales Tax 8.25%,Non-taxable" || report.Total != 683 {
		t.Errorf("report %v, total %d", labels, report.Total)
	}

	credit := get[DocumentInput](f)(f.NewInput(f.ctx, Credits, "", d.ID))
	get[string](f)(f.SaveDocument(f.ctx, Credits, credit, true))
	if report = get[Report](f)(f.Report(f.ctx, ReportQuery{"tax", "USD", "", ""})); report.Total != 0 {
		t.Errorf("tax after a full credit is %d", report.Total)
	}
	if _, err := f.db.Exec("UPDATE invoices SET shipping_tax = 0"); err == nil {
		t.Error("the shipping tax of an issued invoice was changed")
	}
	f.must(Verify(f.ctx, f.db))
}

func TestTaxExemptClient(t *testing.T) {
	f := setup(t)
	id := get[string](f)(f.SaveClient(f.ctx, Client{Type: "company", Name: "Ann", Company: "School", Currency: "USD", TaxExempt: true, Exemption: "EX-1"}))
	in := f.input(id, "100")
	in.Items[0].Tax = "8.25"
	if !in.TaxExempt {
		t.Fatal("the client default was not applied")
	}
	d := f.doc(Invoices, get[string](f)(f.SaveDocument(f.ctx, Invoices, in, true)))
	if d.Totals.Total != 10000 || d.Client.Exemption != "EX-1" || d.Items[0].TaxRate == 0 {
		t.Errorf("exempt invoice %+v", d)
	}
	credit := get[DocumentInput](f)(f.NewInput(f.ctx, Credits, "", d.ID))
	credit.TaxExempt = false // must follow the invoice
	if n := f.doc(Credits, get[string](f)(f.SaveDocument(f.ctx, Credits, credit, true))); !n.TaxExempt || n.Totals.Total != 10000 {
		t.Errorf("credit note %+v", n.Totals)
	}
	f.must(Verify(f.ctx, f.db))
}

// A workspace from version 1 keeps its data, numbers and printed defaults.
func TestUpgradeFromVersion1(t *testing.T) {
	ctx, path := context.Background(), filepath.Join(t.TempDir(), "old.db")
	old, err := database.OpenScratch(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(ctx, old, 1); err != nil {
		t.Fatal(err)
	}
	const stamp = "'2026-01-01T00:00:00Z'"
	for _, statement := range []string{
		"INSERT INTO owners VALUES ('o', 'Local', " + stamp + ")",
		"INSERT INTO business_profiles (owner_id, name, address, tax_id, updated_at) VALUES ('o', 'Old Studio', 'Street 1' || char(10) || 'Sofia', 'BG1', " + stamp + ")",
		"INSERT INTO settings VALUES ('o', 'dateFormat', '\"iso\"')",
		"INSERT INTO clients (id, owner_id, type, name, country, vat, currency, terms, created_at, updated_at) VALUES ('c', 'o', 'individual', 'Ann', 'Bulgaria', 'BG2', 'EUR', 14, " + stamp + ", " + stamp + ")",
		`INSERT INTO invoices (id, owner_id, number, state, client_id, issue_date, due_date, terms, currency, template, paper, accent, tax_mode, shipping_micro, business_json, client_json, subtotal, discount, tax, shipping, total, issued_at, created_at, updated_at)
			VALUES ('i', 'o', 'INV-0001', 'draft', 'c', '2026-01-01', '2026-01-15', 14, 'EUR', 'Modern', 'A4', '#066fd1', 'exclusive', 5000000,
			'{"name":"Old Studio","address":"Street 1\nSofia","taxId":"BG1"}', '{"id":"c","name":"Ann","country":"Bulgaria","billingAddress":"Road 2","vat":"BG2"}', 10000, 0, 2000, 500, 12500, ` + stamp + ", " + stamp + ", " + stamp + ")",
		"INSERT INTO invoice_items VALUES ('i', 0, NULL, '', 'Work', 1000000, 'item', 100000000, 'percent', 0, 20000000, 10000, 0, 10000, 2000, 12000)",
		"UPDATE invoices SET state = 'issued'",
	} {
		if _, err := old.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	old.Close()

	db, err := database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := New(db)
	if ctx, err = s.LocalContext(ctx, auth.Web); err != nil {
		t.Fatal(err)
	}
	f := &fixture{t, s, ctx}
	f.must(Verify(ctx, db))
	settings := get[Settings](f)(s.Settings(ctx))
	if settings.Paper != "A4" || settings.DateFormat != "iso" || settings.TaxLabel != "Tax" || settings.Business.Address.Line1 != "Street 1, Sofia" || !settings.Business.ShowTaxID {
		t.Errorf("settings %+v", settings)
	}
	if c := get[Client](f)(s.Client(ctx, "c")); c.BillingAddress.Country != "Bulgaria" || !c.ShowTaxIDs {
		t.Errorf("client %+v", c)
	}
	d := f.doc(Invoices, "i")
	if d.Totals.Total != 12500 || d.Totals.Taxes[0].Name != "Tax" || d.Business.Address.Line1 != "Street 1\nSofia" || !d.Business.ShowTaxID ||
		d.Client.BillingAddress != (Address{Line1: "Road 2", Country: "Bulgaria"}) || !d.Client.ShowTaxIDs {
		t.Errorf("invoice %+v", d)
	}
}
