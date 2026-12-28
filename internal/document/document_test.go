package document

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/ihidzhov/invoice/internal/core"
	"github.com/ihidzhov/invoice/internal/format"
	"github.com/ihidzhov/invoice/internal/money"
)

func TestSplitDescriptionKeepsText(t *testing.T) {
	text := strings.TrimSpace(strings.Repeat("дълго описание ", 150)) + "\nsecond line\n" + strings.Repeat("x", 1200)
	chunks := splitDescription(text)
	squeeze := func(s string) string { return strings.Join(strings.Fields(s), "") }
	if squeeze(strings.Join(chunks, " ")) != squeeze(text) {
		t.Error("text was lost")
	}
	for _, chunk := range chunks {
		if utf8.RuneCountInString(chunk) > 560 || !utf8.ValidString(chunk) {
			t.Errorf("bad chunk of %d characters", utf8.RuneCountInString(chunk))
		}
	}
}

func TestSummary(t *testing.T) {
	totals, err := money.Calculate(money.Order{Currency: "EUR", TaxMode: money.Inclusive, Shipping: money.Shipping{Amount: money.Int(5)}, Lines: []money.Line{{TaxName: "VAT", Quantity: money.Int(1), Price: money.Int(120), TaxRate: money.Int(20), Discount: money.Int(50)}}})
	if err != nil {
		t.Fatal(err)
	}
	d := core.Document{Kind: core.Invoices, State: "issued", Currency: "EUR", TaxMode: money.Inclusive, Totals: totals, Credited: 100, Balance: 6400}
	var got []string
	for _, row := range Summary(d, format.Formatter{}) {
		got = append(got, row.Label+" "+row.Value)
	}
	want := "Subtotal €120.00|Discounts -€60.00|VAT 20% included €10.00|Shipping €5.00|Total €65.00|Amount paid €0.00|Credits applied €1.00|Balance due €64.00"
	if strings.Join(got, "|") != want {
		t.Errorf("got  %s\nwant %s", strings.Join(got, "|"), want)
	}
}

func TestFileName(t *testing.T) {
	if got := (Paper{Heading: "Invoice", Number: `2026/A:1 · Void`}).FileName(); got != "Invoice 2026-A-1 Void" {
		t.Errorf("got %q", got)
	}
}

func TestPartiesShowChosenIdentifiers(t *testing.T) {
	austin := core.Address{Line1: "128 Market St", Line2: "Suite 4", City: "Austin", State: "TX", PostalCode: "78701", Country: core.UnitedStates}
	d := core.Document{Kind: core.Invoices, State: "issued", Currency: "USD", Date: "2026-01-15", Due: "2026-01-15", TaxExempt: true,
		Business: core.Business{Name: "Harbor Studio LLC", DBA: "Harbor", ShowDBA: true, ShowLegalName: true, TaxID: "12-3456789", SalesTaxID: "SR-1", ShowSalesTaxID: true, Address: austin},
		Client:   core.Client{Name: "Cam Reed", Company: "Oak LLC", TaxID: "98-7654321", TaxExempt: true, Exemption: "EX-7", BillingAddress: austin}}
	text := func() string {
		p := FromDocument(d, format.Formatter{DateStyle: "mdy"})
		out := p.From.Name + "|" + strings.Join(p.From.Lines, "|") + "|" + p.To.Name + "|" + strings.Join(p.To.Lines, "|")
		for _, pair := range append(p.Meta, p.Notes...) {
			out += "|" + pair.Label + "=" + pair.Value
		}
		return out
	}
	got := text()
	for _, want := range []string{"Harbor|Harbor Studio LLC|128 Market St|Suite 4|Austin, TX 78701|", "SR-1", "Oak LLC|Cam Reed|", "01/15/2026", "Terms=Due on Receipt", "Certificate EX-7"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is missing in %s", want, got)
		}
	}
	for _, hidden := range []string{"12-3456789", "98-7654321", core.UnitedStates} {
		if strings.Contains(got, hidden) {
			t.Errorf("%q must not be shown in %s", hidden, got)
		}
	}
	d.Client.BillingAddress = core.Address{Line1: "Hauptstr. 1", City: "Berlin", PostalCode: "10115", Country: "Germany"}
	if got = text(); !strings.Contains(got, "10115 Berlin|Germany") || !strings.Contains(got, core.UnitedStates) {
		t.Errorf("international document lacks countries: %s", got)
	}
}
