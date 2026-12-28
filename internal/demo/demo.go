// Package demo fills an empty workspace with sample records. It runs only for
// "fastinvoice serve --demo", which uses a data folder of its own.
package demo

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/ihidzhov/invoice/internal/core"
	"github.com/ihidzhov/invoice/internal/money"
)

var (
	companies = strings.Split("Meridian Creative|Oak & Field Co.|Atlas Design Studio|Pacific Supply Co.|Harbor Collective|Sable Architecture|Aster Coffee Roasters|Daybreak Press|Linden Works|Avenue Editions|Fieldwork Labs|Brightwater Agency|Maple House|Juniper Market|Common Ground|Elmwood Interiors|Cedarline Studio|Copper Finch|Olive & Stone|Gridline Systems|Fernwood Books|Horizon Consulting|Bluebird Goods|Pinecrest Media|Westward Paper", "|")
	offerings = strings.Split("Brand strategy|Design consultation|Visual identity|Editorial layout|Web design|UX research|Content strategy|Accessibility review|Creative direction|Design retainer|Brand guidelines|Icon collection|Presentation template|Print artwork|Digital toolkit|Social pack|Photography license|Illustration set|Typography guide|Marketing assets", "|")
	prices    = []int{125, 180, 240, 460, 750, 520, 390, 650, 860, 1100, 300, 240, 225, 160, 275, 290, 420, 190, 130, 300}
	cities    = []core.Address{{City: "San Francisco", State: "CA", PostalCode: "94103"}, {City: "Austin", State: "TX", PostalCode: "78701"}, {City: "Portland", State: "OR", PostalCode: "97205"}, {City: "Denver", State: "CO", PostalCode: "80202"}, {City: "Brooklyn", State: "NY", PostalCode: "11201"}}
)

// Seed adds the sample records once. An interrupted seed leaves the workspace
// without a completed setup and is reported on the next start.
func Seed(ctx context.Context, s *core.Service) error {
	ctx, err := s.LocalContext(ctx, "web")
	if err != nil {
		return err
	}
	settings, err := s.Settings(ctx)
	if err != nil || settings.SetupDone {
		return err
	}
	if list, err := s.Clients(ctx, core.Filter{Activity: "all"}); err != nil {
		return err
	} else if list.Total > 0 {
		return fmt.Errorf("an earlier start was interrupted; delete the demo data folder and start again")
	}
	if err := s.SaveTaxes(ctx, func(p *core.Preferences) { p.Notes = "Thank you for your business." }, []core.TaxRate{{Name: "Sales Tax", Rate: money.MustParse("8.25")}}); err != nil {
		return err
	}
	if err := s.SavePaymentSettings(ctx, settings.Methods, "", "Please include the document number with your payment."); err != nil {
		return err
	}
	if err := s.SaveDocumentSettings(ctx, func(*core.Preferences) {}, map[core.Kind]core.Sequence{core.Invoices: {Prefix: "INV", Next: 101}}); err != nil {
		return err
	}
	business := settings.Business
	business.Name, business.Email, business.Phone = "Northstar Studio", "accounts@northstar.example", "(415) 555-0142"
	business.Address = core.Address{Line1: "180 Montgomery Street", Line2: "Suite 400", City: "San Francisco", State: "CA", PostalCode: "94104", Country: core.UnitedStates}
	if err := s.SaveBusiness(ctx, business); err != nil {
		return err
	}
	today, err := s.Today(ctx)
	if err != nil {
		return err
	}

	clients := make([]core.Client, len(companies))
	for i, company := range companies {
		address := cities[i%len(cities)]
		address.Line1, address.Country = strconv.Itoa(120+i*6)+" Market Street", core.UnitedStates
		c := core.Client{Type: "company", Name: []string{"Avery", "Jordan", "Morgan", "Cameron", "Sam"}[i%5] + " " + []string{"Reed", "Shaw", "Wells"}[i%3], Company: company,
			Email: "accounts@" + strings.Map(letter, strings.ToLower(company)) + ".example", BillingAddress: address, Currency: "USD", Terms: 30}
		if i%4 == 3 {
			c.Terms = 15
		}
		if i > 19 {
			c.Currency = "EUR"
			c.BillingAddress = core.Address{Line1: strconv.Itoa(10+i) + " Rue de Rivoli", City: "Paris", PostalCode: "75001", Country: "France"}
		}
		if c.ID, err = s.SaveClient(ctx, c); err != nil {
			return err
		}
		clients[i] = c
	}
	products := make([]core.ProductInput, len(offerings))
	for i, name := range offerings {
		p := core.ProductInput{Type: "service", Name: name, SKU: "NS-" + strconv.Itoa(100+i), Description: name + " for an agreed project scope.", Unit: "item", Price: strconv.Itoa(prices[i]), Currency: "USD", Tax: "0"}
		if i >= 10 {
			p.Type = "product"
		}
		if i < 3 {
			p.Unit = "hour"
		}
		if i > 16 {
			p.Currency = "EUR"
		}
		if i%5 == 4 {
			p.Tax, p.TaxName = "8.25", "Sales Tax"
		}
		if p.ID, err = s.SaveProduct(ctx, p); err != nil {
			return err
		}
		products[i] = p
	}
	draft := func(kind core.Kind, i int, date string) (core.DocumentInput, error) {
		client, product := clients[i%len(clients)], products[i%16]
		in, err := s.NewInput(ctx, kind, client.ID, "")
		in.Date, in.Due = date, core.AddDays(date, 30)
		item := core.ItemInput{Description: product.Name, Quantity: strconv.Itoa(2 + i%6), Unit: product.Unit, Price: product.Price, DiscountKind: money.Percent, Discount: "0", Tax: product.Tax, TaxName: product.TaxName}
		if product.Currency == client.Currency {
			item.ProductID = product.ID
		}
		if i%7 == 0 {
			item.Discount = "5"
		}
		in.Items = []core.ItemInput{item}
		return in, err
	}

	// Oldest first, so that numbers follow the dates.
	for i := 49; i >= 0; i-- {
		in, err := draft(core.Invoices, i, core.AddDays(today, -2-i*3))
		if err != nil {
			return err
		}
		if i == 1 {
			in.Due = in.Date
		}
		issue := i%12 != 3
		id, err := s.SaveDocument(ctx, core.Invoices, in, issue)
		if err != nil {
			return err
		}
		switch {
		case !issue:
			continue
		case i == 37:
			if _, err := s.Perform(ctx, core.Invoices, id, 0, core.Void); err != nil {
				return err
			}
			continue
		case i%3 != 0:
			if _, err := s.Perform(ctx, core.Invoices, id, 0, core.MarkSent); err != nil {
				return err
			}
		}
		if i == 7 || i == 14 {
			credit, err := s.NewInput(ctx, core.Credits, "", id)
			if err != nil {
				return err
			}
			credit.Date, credit.Notes, credit.Items[0].Quantity = min(today, core.AddDays(in.Date, 7)), "Adjustment for a reduction in project scope.", "1"
			if _, err := s.SaveDocument(ctx, core.Credits, credit, true); err != nil {
				return err
			}
			continue
		}
		if i%8 >= 6 {
			continue
		}
		d, err := s.Document(ctx, core.Invoices, id)
		if err != nil {
			return err
		}
		amount := d.Balance
		if i%5 == 2 {
			amount = amount * 2 / 5
		}
		payment, err := s.RecordPayment(ctx, core.PaymentInput{InvoiceID: id, Amount: money.Major(amount, d.Currency), Date: min(today, core.AddDays(in.Date, 7)),
			Method: []string{"ACH", "Check", "Credit Card"}[i%3], Reference: "TRX-" + strconv.Itoa(8350-i)})
		if err != nil {
			return err
		}
		if i < 6 {
			if _, err := s.CreateReceipt(ctx, core.ReceiptInput{PaymentID: payment, Template: "Modern", Paper: "Letter"}); err != nil {
				return err
			}
		}
	}
	for i := 14; i >= 0; i-- {
		in, err := draft(core.Quotes, i+3, core.AddDays(today, -i))
		if err != nil {
			return err
		}
		id, err := s.SaveDocument(ctx, core.Quotes, in, i%4 != 0)
		if err != nil {
			return err
		}
		if action := map[int]core.Action{2: core.Accept, 3: core.Reject}[i%4]; action != "" {
			if _, err := s.Perform(ctx, core.Quotes, id, 0, action); err != nil {
				return err
			}
		}
	}
	for i := range 20 {
		e := core.ExpenseInput{Category: []string{"Software", "Office", "Travel", "Contractors", "Marketing"}[i%5], Vendor: []string{"Studio Tools", "Market Street Supply", "Regional Transit", "Common Type", "Publish Works"}[i%5],
			Date: core.AddDays(today, -i*5-1), Currency: "USD", Amount: money.Major(int64(3500+i*2144), "USD"), Tax: "0"}
		if i%3 == 1 {
			e.Tax = "4.25"
		}
		if i%6 == 5 {
			e.Currency = "EUR"
		}
		if _, err := s.SaveExpense(ctx, e); err != nil {
			return err
		}
	}
	return s.CompleteSetup(ctx, business, func(*core.Preferences) {})
}

func letter(r rune) rune {
	if r >= 'a' && r <= 'z' {
		return r
	}
	return -1
}
