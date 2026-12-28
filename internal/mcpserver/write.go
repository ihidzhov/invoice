package mcpserver

import (
	"context"
	"fmt"

	"github.com/ihidzhov/invoice/internal/core"
	"github.com/ihidzhov/invoice/internal/money"
)

type createClient struct {
	Name           string  `json:"name" jsonschema:"contact name"`
	Company        string  `json:"company,omitempty"`
	Email          string  `json:"email,omitempty"`
	Phone          string  `json:"phone,omitempty"`
	Website        string  `json:"website,omitempty" jsonschema:"address starting with https://"`
	BillingAddress address `json:"billingAddress,omitempty"`
	TaxID          string  `json:"taxId,omitempty" jsonschema:"EIN or other business tax ID; never a Social Security Number"`
	TaxExempt      bool    `json:"taxExempt,omitempty"`
	VAT            string  `json:"vat,omitempty"`
	Currency       string  `json:"currency,omitempty" jsonschema:"three-letter code; default is the business currency"`
	Terms          *int    `json:"paymentTermsDays,omitempty" jsonschema:"0 to 365; default comes from the settings"`
}

func (in *createClient) prepare(ctx context.Context, s *core.Service) error {
	settings, err := s.Settings(ctx)
	if in.Currency == "" {
		in.Currency = settings.Currency
	}
	if in.Terms == nil {
		in.Terms = &settings.Terms
	}
	return err
}

func (in *createClient) apply(ctx context.Context, s *core.Service) (string, error) {
	c := core.Client{Type: "individual", Name: in.Name, Company: in.Company, Email: in.Email, Phone: in.Phone, Website: in.Website, BillingAddress: core.Address(in.BillingAddress), TaxExempt: in.TaxExempt,
		TaxID: in.TaxID, VAT: in.VAT, Currency: in.Currency}
	if in.Terms != nil {
		c.Terms = *in.Terms
	}
	if c.Company != "" {
		c.Type = "company"
	}
	return s.SaveClient(ctx, c)
}

func (in *createClient) summary(context.Context, *core.Service) string {
	return "New client: " + core.Client{Name: in.Name, Company: in.Company}.DisplayName()
}

type createProduct struct {
	Name        string `json:"name"`
	Type        string `json:"type,omitempty" jsonschema:"product or service; default service"`
	SKU         string `json:"sku,omitempty"`
	Description string `json:"description,omitempty"`
	Unit        string `json:"unit,omitempty" jsonschema:"such as hour or item; default item"`
	Price       string `json:"price" jsonschema:"unit price as decimal text, such as 120.50"`
	Currency    string `json:"currency,omitempty" jsonschema:"three-letter code; default is the business currency"`
	TaxName     string `json:"taxName,omitempty" jsonschema:"such as Sales Tax; default is the tax label of the business when taxPercent is above 0"`
	TaxPercent  string `json:"taxPercent,omitempty" jsonschema:"default tax rate as decimal text; default 0"`
}

func (in *createProduct) prepare(ctx context.Context, s *core.Service) error {
	settings, err := s.Settings(ctx)
	in.Type, in.Unit, in.Currency, in.TaxPercent = or(in.Type, "service"), or(in.Unit, "item"), or(in.Currency, settings.Currency), or(in.TaxPercent, "0")
	return err
}

func (in *createProduct) apply(ctx context.Context, s *core.Service) (string, error) {
	return s.SaveProduct(ctx, core.ProductInput{Type: in.Type, Name: in.Name, SKU: in.SKU, Description: in.Description, Unit: in.Unit, Price: in.Price, Currency: in.Currency, Tax: in.TaxPercent, TaxName: in.TaxName})
}

func (in *createProduct) summary(context.Context, *core.Service) string {
	return fmt.Sprintf("New catalog item: %s, %s %s per %s", in.Name, in.Currency, in.Price, in.Unit)
}

func or(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

type draftItem struct {
	ProductID       string `json:"productId,omitempty" jsonschema:"catalog item that provides defaults for the empty fields"`
	Description     string `json:"description,omitempty" jsonschema:"required without productId"`
	Quantity        string `json:"quantity" jsonschema:"decimal text, such as 1.5"`
	Unit            string `json:"unit,omitempty" jsonschema:"such as hour or item"`
	UnitPrice       string `json:"unitPrice,omitempty" jsonschema:"decimal text; required without productId"`
	DiscountPercent string `json:"discountPercent,omitempty" jsonschema:"decimal text from 0 to 100"`
	DiscountAmount  string `json:"discountAmount,omitempty" jsonschema:"fixed discount for the line; use instead of discountPercent"`
	TaxName         string `json:"taxName,omitempty" jsonschema:"such as Sales Tax; default is the tax label of the business when taxPercent is above 0"`
	TaxPercent      string `json:"taxPercent,omitempty" jsonschema:"decimal text from 0 to 100; 0 without taxName means non-taxable"`
}

// fill completes items from the catalog.
func fill(ctx context.Context, s *core.Service, items []draftItem, currency string) error {
	for i := range items {
		item := &items[i]
		if item.DiscountPercent != "" && item.DiscountAmount != "" {
			return problem("items", "Item %d: use either discountPercent or discountAmount.", i+1)
		}
		if item.ProductID != "" {
			p, err := s.Product(ctx, item.ProductID)
			if err != nil {
				return problem("items", "Item %d: no catalog item has this productId.", i+1)
			}
			if p.Currency != currency && item.UnitPrice == "" {
				return problem("items", "Item %d: %s is priced in %s, but the document uses %s. Enter unitPrice.", i+1, p.Name, p.Currency, currency)
			}
			item.Description, item.Unit = or(item.Description, or(p.Description, p.Name)), or(item.Unit, p.Unit)
			item.UnitPrice = or(item.UnitPrice, p.Price.String())
			if item.TaxPercent == "" {
				item.TaxName, item.TaxPercent = or(item.TaxName, p.TaxName), p.Tax.String()
			}
		}
		if item.UnitPrice == "" {
			return problem("items", "Item %d: enter unitPrice or productId.", i+1)
		}
		item.Unit, item.TaxPercent = or(item.Unit, "item"), or(item.TaxPercent, "0")
	}
	return nil
}

func inputs(items []draftItem) []core.ItemInput {
	out := make([]core.ItemInput, len(items))
	for i, item := range items {
		out[i] = core.ItemInput{ProductID: item.ProductID, Description: item.Description, Quantity: item.Quantity, Unit: item.Unit, Price: item.UnitPrice, Tax: item.TaxPercent, TaxName: item.TaxName,
			DiscountKind: money.Percent, Discount: or(item.DiscountPercent, "0")}
		if item.DiscountAmount != "" {
			out[i].DiscountKind, out[i].Discount = money.Fixed, item.DiscountAmount
		}
	}
	return out
}

type draftFields struct {
	ClientID      string      `json:"clientId" jsonschema:"client ID from search_clients"`
	Date          string      `json:"date,omitempty" jsonschema:"issue date, YYYY-MM-DD; default today"`
	Due           string      `json:"due,omitempty" jsonschema:"due or expiration date, YYYY-MM-DD; default follows the payment terms"`
	Currency      string      `json:"currency,omitempty" jsonschema:"three-letter code; default is the currency of the client"`
	PurchaseOrder string      `json:"purchaseOrder,omitempty"`
	Shipping      string      `json:"shipping,omitempty" jsonschema:"decimal text; default 0"`
	TaxExempt     *bool       `json:"taxExempt,omitempty" jsonschema:"true when no tax applies; default comes from the client"`
	Notes         string      `json:"notes,omitempty" jsonschema:"text printed on the document"`
	Items         []draftItem `json:"items" jsonschema:"one to 500 lines"`
}

func (in *draftFields) prepareAs(ctx context.Context, s *core.Service, kind core.Kind) error {
	client, err := s.Client(ctx, in.ClientID)
	if err != nil {
		return problem("clientId", "No client has this clientId.")
	}
	draft, err := s.NewInput(ctx, kind, client.ID, "")
	if err != nil {
		return err
	}
	if in.Due == "" {
		in.Due = draft.Due
		if in.Date != "" {
			if err := (period{From: in.Date}).check(); err != nil {
				return problem("date", "date must be a date such as 2026-01-31.")
			}
			in.Due = core.AddDays(in.Date, draft.Terms)
		}
	}
	in.Date, in.Currency, in.Shipping, in.Notes = or(in.Date, draft.Date), or(in.Currency, draft.Currency), or(in.Shipping, "0"), or(in.Notes, draft.Notes)
	if in.TaxExempt == nil {
		in.TaxExempt = &draft.TaxExempt
	}
	return fill(ctx, s, in.Items, in.Currency)
}

func (in *draftFields) input(ctx context.Context, s *core.Service, kind core.Kind) (core.DocumentInput, error) {
	draft, err := s.NewInput(ctx, kind, in.ClientID, "")
	draft.Date, draft.Due, draft.Currency, draft.PO, draft.Shipping, draft.Notes, draft.Items = in.Date, in.Due, in.Currency, in.PurchaseOrder, in.Shipping, in.Notes, inputs(in.Items)
	if in.TaxExempt != nil {
		draft.TaxExempt = *in.TaxExempt
	}
	return draft, err
}

func (in *draftFields) applyAs(ctx context.Context, s *core.Service, kind core.Kind) (string, error) {
	draft, err := in.input(ctx, s, kind)
	if err != nil {
		return "", err
	}
	return s.SaveDocument(ctx, kind, draft, false)
}

func describe(ctx context.Context, s *core.Service, action string, kind core.Kind, draft core.DocumentInput) string {
	d, err := s.Preview(ctx, kind, draft)
	if err != nil {
		return action
	}
	return fmt.Sprintf("%s for %s: %d line(s), total %s %s", action, d.Client.DisplayName(), len(d.Items), d.Currency, money.Major(d.Totals.Total, d.Currency))
}

type createInvoice struct{ draftFields }

func (in *createInvoice) prepare(ctx context.Context, s *core.Service) error {
	return in.prepareAs(ctx, s, core.Invoices)
}
func (in *createInvoice) apply(ctx context.Context, s *core.Service) (string, error) {
	return in.applyAs(ctx, s, core.Invoices)
}
func (in *createInvoice) summary(ctx context.Context, s *core.Service) string {
	draft, _ := in.input(ctx, s, core.Invoices)
	return describe(ctx, s, "New invoice draft", core.Invoices, draft)
}

type createQuote struct{ draftFields }

func (in *createQuote) prepare(ctx context.Context, s *core.Service) error {
	return in.prepareAs(ctx, s, core.Quotes)
}
func (in *createQuote) apply(ctx context.Context, s *core.Service) (string, error) {
	return in.applyAs(ctx, s, core.Quotes)
}
func (in *createQuote) summary(ctx context.Context, s *core.Service) string {
	draft, _ := in.input(ctx, s, core.Quotes)
	return describe(ctx, s, "New quote draft", core.Quotes, draft)
}

type updateInvoice struct {
	ID            string      `json:"id" jsonschema:"ID of an invoice that is still a draft"`
	Version       int         `json:"version,omitempty" jsonschema:"version from get_invoice; the change is refused if the draft changed since then"`
	Date          *string     `json:"date,omitempty" jsonschema:"new issue date, YYYY-MM-DD"`
	Due           *string     `json:"due,omitempty" jsonschema:"new due date, YYYY-MM-DD"`
	PurchaseOrder *string     `json:"purchaseOrder,omitempty"`
	Shipping      *string     `json:"shipping,omitempty" jsonschema:"decimal text"`
	TaxExempt     *bool       `json:"taxExempt,omitempty"`
	Notes         *string     `json:"notes,omitempty"`
	Items         []draftItem `json:"items,omitempty" jsonschema:"replaces all lines; leave out to keep them"`
}

func (in *updateInvoice) draft(ctx context.Context, s *core.Service) (core.DocumentInput, error) {
	d, err := s.Document(ctx, core.Invoices, in.ID)
	if err != nil {
		return core.DocumentInput{}, err
	}
	draft := d.Input()
	if in.Version != 0 {
		draft.Version = in.Version
	}
	for _, field := range []struct {
		value  *string
		target *string
	}{{in.Date, &draft.Date}, {in.Due, &draft.Due}, {in.PurchaseOrder, &draft.PO}, {in.Shipping, &draft.Shipping}, {in.Notes, &draft.Notes}} {
		if field.value != nil {
			*field.target = *field.value
		}
	}
	if in.TaxExempt != nil {
		draft.TaxExempt = *in.TaxExempt
	}
	if len(in.Items) > 0 {
		draft.Items = inputs(in.Items)
	}
	return draft, nil
}

func (in *updateInvoice) prepare(ctx context.Context, s *core.Service) error {
	d, err := s.Document(ctx, core.Invoices, in.ID)
	if err != nil {
		return err
	}
	if in.Version == 0 {
		in.Version = d.Version
	}
	return fill(ctx, s, in.Items, d.Currency)
}

func (in *updateInvoice) apply(ctx context.Context, s *core.Service) (string, error) {
	draft, err := in.draft(ctx, s)
	if err != nil {
		return "", err
	}
	return s.SaveDocument(ctx, core.Invoices, draft, false)
}

func (in *updateInvoice) summary(ctx context.Context, s *core.Service) string {
	draft, _ := in.draft(ctx, s)
	return describe(ctx, s, "Update invoice draft", core.Invoices, draft)
}

func registerWrites(r *registry) {
	write[createClient](r, "create_client", "Add a client.")
	write[createProduct](r, "create_product", "Add a product or service to the catalog.")
	write[createInvoice](r, "create_invoice_draft", "Create an editable invoice draft. It gets no number until the owner issues it.")
	write[updateInvoice](r, "update_invoice_draft", "Change an invoice that is still a draft. Issued invoices cannot be changed.")
	write[createQuote](r, "create_quote_draft", "Create an editable quote draft. It gets no number until the owner issues it.")
}
