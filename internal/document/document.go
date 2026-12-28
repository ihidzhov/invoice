// Package document turns stored records into the printable page that the HTML
// templates and the PDF renderer share. Both outputs show the same strings.
package document

import (
	"strings"
	"unicode/utf8"

	"github.com/ihidzhov/invoice/internal/core"
	"github.com/ihidzhov/invoice/internal/format"
	"github.com/ihidzhov/invoice/internal/money"
)

type Pair struct{ Label, Value string }

type Party struct {
	Title, Name string
	Lines       []string
}

type Row struct {
	Product                                string // shown in bold when it differs from the description
	Text                                   string
	Rest                                   []string // continuation chunks of a long description
	Quantity, Price, Discount, Tax, Amount string
}

type SummaryRow struct {
	Label, Value string
	Class        string // "", sum-total or sum-balance
}

type Paper struct {
	Theme, Accent, LogoID string
	Letter, Receipt       bool
	Business              string
	Heading, Number       string
	From, To              Party
	Meta                  []Pair
	Items                 []Row
	Summary               []SummaryRow
	Notes                 []Pair
}

// FileName is a safe download name without an extension.
func (p Paper) FileName() string {
	name := strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '-'
		}
		return r
	}, p.Heading+" "+strings.ReplaceAll(p.Number, " · ", " "))
	return strings.Trim(name, ". ")
}

func party(title, name string, lines ...string) Party {
	p := Party{Title: title, Name: name}
	for _, line := range lines {
		if line != "" {
			p.Lines = append(p.Lines, line)
		}
	}
	return p
}

func labelled(label, value string) string {
	if value == "" {
		return ""
	}
	return label + ": " + value
}

func parties(b core.Business, c core.Client, title string) (Party, Party) {
	// Both countries appear only when they differ.
	sender, receiver := b.Address.Lines(c.BillingAddress.Country), c.BillingAddress.Lines(b.Address.Country)
	from := append(sender, b.Email, b.Phone, b.Website)
	if b.ShowLegalName && b.DisplayName() != b.Name {
		from = append([]string{b.Name}, from...)
	}
	if b.ShowTaxID {
		from = append(from, labelled("Tax ID", b.TaxID))
	}
	if b.ShowSalesTaxID {
		from = append(from, labelled("Sales tax registration", b.SalesTaxID))
	}
	to := append(receiver, c.Email)
	if c.Company != "" && c.Name != c.Company {
		to = append([]string{c.Name}, to...)
	}
	if c.ShowTaxIDs {
		to = append(to, labelled("Tax ID", c.TaxID), labelled("VAT", c.VAT))
	}
	return party("From", b.DisplayName(), from...), party(title, c.DisplayName(), to...)
}

func notes(pairs ...Pair) (out []Pair) {
	for _, pair := range pairs {
		if pair.Value != "" {
			out = append(out, pair)
		}
	}
	return out
}

// Summary lists the totals of an invoice, quote or credit note.
func Summary(d core.Document, f format.Formatter) []SummaryRow {
	value := func(amount int64) string { return f.Money(amount, d.Currency) }
	rows := []SummaryRow{{Label: "Subtotal", Value: value(d.Totals.Subtotal)}}
	if d.Totals.Discount != 0 {
		rows = append(rows, SummaryRow{Label: "Discounts", Value: value(-d.Totals.Discount)})
	}
	for _, tax := range d.Totals.Taxes {
		label := tax.Name + " " + tax.Rate.String() + "%"
		if d.TaxMode == money.Inclusive {
			label += " included"
		}
		rows = append(rows, SummaryRow{Label: label, Value: value(tax.Tax)})
	}
	if d.TaxExempt {
		rows = append(rows, SummaryRow{Label: "Tax exempt", Value: value(0)})
	}
	if d.Totals.Shipping != 0 {
		rows = append(rows, SummaryRow{Label: "Shipping", Value: value(d.Totals.Shipping)})
	}
	rows = append(rows, SummaryRow{"Total", value(d.Totals.Total), "sum-total"})
	if d.Kind == core.Invoices {
		rows = append(rows, SummaryRow{Label: "Amount paid", Value: value(d.Paid)})
		if d.Credited != 0 {
			rows = append(rows, SummaryRow{Label: "Credits applied", Value: value(d.Credited)})
		}
		if d.State != "void" {
			rows = append(rows, SummaryRow{"Balance due", value(d.Balance), "sum-balance"})
		}
	}
	return rows
}

// Tax describes the tax treatment of one line.
func Tax(d core.Document, item core.Item) string {
	if d.TaxExempt {
		return "Exempt"
	}
	if item.TaxName == "" {
		return "—"
	}
	return item.TaxRate.String() + "%"
}

// Discount describes a line discount in its own unit.
func Discount(line money.Line, currency string, f format.Formatter) string {
	switch {
	case line.Discount == 0:
		return "—"
	case line.DiscountKind == money.Fixed:
		return f.Price(line.Discount, currency)
	}
	return line.Discount.String() + "%"
}

func FromDocument(d core.Document, f format.Formatter) Paper {
	p := Paper{Theme: strings.ToLower(d.Template), Accent: d.Accent, LogoID: d.Business.LogoID, Letter: d.Paper == "Letter", Business: d.Business.DisplayName(), Heading: d.Kind.Title(), Number: d.Number}
	switch {
	case d.Number == "":
		p.Number = "Draft"
	case d.State == "draft":
		p.Number += " · Draft"
	case d.State == "void":
		p.Number += " · Void"
	}
	p.From, p.To = parties(d.Business, d.Client, "Bill to")
	p.Meta = []Pair{{"Date", f.Date(d.Date)}}
	switch d.Kind {
	case core.Invoices:
		p.Meta = append(p.Meta, Pair{"Due date", f.Date(d.Due)})
		if core.AddDays(d.Date, d.Terms) == d.Due {
			p.Meta = append(p.Meta, Pair{"Terms", core.TermsLabel(d.Terms)})
		}
	case core.Quotes:
		p.Meta = append(p.Meta, Pair{"Valid until", f.Date(d.Due)})
	}
	p.Meta = append(p.Meta, notes(Pair{"Invoice", d.InvoiceNumber}, Pair{"PO number", d.PO}, Pair{"Currency", d.Currency})...)
	for _, item := range d.Items {
		chunks := splitDescription(item.Description)
		row := Row{Text: chunks[0], Rest: chunks[1:], Quantity: strings.TrimSpace(item.Quantity.String() + " " + item.Unit), Price: f.Price(item.Price, d.Currency),
			Discount: Discount(item.Line, d.Currency, f), Tax: Tax(d, item), Amount: f.Money(item.Totals.Total, d.Currency)}
		if first, _, _ := strings.Cut(item.Description, "\n"); item.ProductName != first {
			row.Product = item.ProductName
		}
		p.Items = append(p.Items, row)
	}
	p.Summary = Summary(d, f)
	if d.TaxExempt && d.Client.Exemption != "" {
		p.Notes = []Pair{{"Tax exemption", "Certificate " + d.Client.Exemption}}
	}
	p.Notes = append(p.Notes, notes(Pair{"Notes", d.Notes}, Pair{"Terms and conditions", d.Conditions})...)
	if d.Kind != core.Credits {
		p.Notes = append(p.Notes, notes(Pair{"Payment instructions", d.Instructions}, Pair{"Bank details", d.Bank})...)
	}
	return p
}

func FromReceipt(r core.Receipt, f format.Formatter) Paper {
	p := Paper{Theme: strings.ToLower(r.Template), Accent: r.Accent, LogoID: r.Business.LogoID, Letter: r.Paper == "Letter", Receipt: true, Business: r.Business.DisplayName(),
		Heading: core.Receipts.Title(), Number: r.Number}
	if r.State == "void" {
		p.Number += " · Void"
	}
	p.From, p.To = parties(r.Business, r.Client, "Received from")
	p.Meta = []Pair{{"Received", f.Date(r.Date)}, {"Invoice", r.InvoiceNumber}, {"Currency", r.Currency}}
	p.Summary = []SummaryRow{{Label: "Payment method", Value: r.Method}}
	if r.Reference != "" {
		p.Summary = append(p.Summary, SummaryRow{Label: "Reference", Value: r.Reference})
	}
	p.Summary = append(p.Summary, SummaryRow{"Amount received", f.Money(r.Amount, r.Currency), "sum-balance"})
	p.Notes = notes(Pair{"Notes", r.Notes})
	return p
}

// splitDescription breaks long text into rows, because browsers cannot break a
// single table row across printed pages.
func splitDescription(text string) []string {
	var chunks []string
	limit := 430
	for _, line := range strings.Split(text, "\n") {
		for utf8.RuneCountInString(line) > limit {
			runes := []rune(line)
			boundary := strings.LastIndexAny(string(runes[:limit]), " \t")
			cut := string(runes[:limit])
			if boundary > len(cut)*6/10 {
				cut = cut[:boundary]
			}
			chunks = append(chunks, cut)
			line = strings.TrimSpace(line[len(cut):])
			limit = 560
		}
		chunks = append(chunks, line)
	}
	return chunks
}
