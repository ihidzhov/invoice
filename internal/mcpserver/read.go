package mcpserver

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ihidzhov/invoice/internal/core"
	"github.com/ihidzhov/invoice/internal/money"
)

const (
	defaultPage = 25
	maxPage     = 100
)

type none struct{}

type paging struct {
	Page     int `json:"page,omitempty" jsonschema:"page number, starting at 1"`
	PageSize int `json:"pageSize,omitempty" jsonschema:"records per page, 1 to 100, default 25"`
}

type period struct {
	From string `json:"from,omitempty" jsonschema:"first date, YYYY-MM-DD"`
	To   string `json:"to,omitempty" jsonschema:"last date, YYYY-MM-DD"`
}

type page[T any] struct {
	Items []T `json:"items"`
	Total int `json:"total" jsonschema:"matching records on all pages"`
	Page  int `json:"page"`
	Pages int `json:"pages"`
}

func problem(field, format string, args ...any) error {
	return &core.ValidationError{Problems: []core.FieldError{{Field: field, Message: fmt.Sprintf(format, args...)}}}
}

func oneOf(field, value string, allowed ...string) error {
	if value == "" || slices.Contains(allowed, value) {
		return nil
	}
	return problem(field, "%s must be one of: %s.", field, strings.Join(allowed, ", "))
}

func (p paging) filter(f core.Filter) (core.Filter, error) {
	if p.Page < 0 || p.PageSize < 0 || p.PageSize > maxPage {
		return f, problem("pageSize", "page must be positive and pageSize must be from 1 to %d.", maxPage)
	}
	f.Page, f.PerPage = max(p.Page, 1), p.PageSize
	if f.PerPage == 0 {
		f.PerPage = defaultPage
	}
	return f, nil
}

func (p period) check() error {
	for _, date := range [][2]string{{"from", p.From}, {"to", p.To}} {
		if _, err := time.Parse(time.DateOnly, date[1]); date[1] != "" && err != nil {
			return problem(date[0], "%s must be a date such as 2026-01-31.", date[0])
		}
	}
	if p.From != "" && p.To != "" && p.From > p.To {
		return problem("from", "from must not be after to.")
	}
	return nil
}

func paged[S, T any](list core.List[S], convert func(S) T) page[T] {
	out := page[T]{Items: make([]T, 0, len(list.Rows)), Total: list.Total, Page: list.Page, Pages: list.Pages}
	for _, row := range list.Rows {
		out.Items = append(out.Items, convert(row))
	}
	return out
}

// Results. Each type lists exactly what an AI client can see. Private notes,
// bank details and logos are never included.

// address is a postal address. The state is a two-letter code in the United
// States and free text elsewhere.
type address struct {
	Line1      string `json:"line1,omitempty"`
	Line2      string `json:"line2,omitempty"`
	City       string `json:"city,omitempty"`
	State      string `json:"state,omitempty" jsonschema:"US state code such as TX, or the region in other countries"`
	PostalCode string `json:"postalCode,omitempty" jsonschema:"ZIP Code or postal code"`
	Country    string `json:"country,omitempty" jsonschema:"country name, such as United States"`
}

type businessProfile struct {
	Name     string  `json:"name"`
	Email    string  `json:"email,omitempty"`
	Phone    string  `json:"phone,omitempty"`
	Website  string  `json:"website,omitempty"`
	DBA      string  `json:"dba,omitempty"`
	Address  address `json:"address"`
	TaxLabel string  `json:"taxLabel"`
	TaxID    string  `json:"taxId,omitempty"`
	Currency string  `json:"defaultCurrency"`
	Terms    int     `json:"defaultPaymentTermsDays"`
	Today    string  `json:"today" jsonschema:"current date in the business timezone"`
	TaxRates []rate  `json:"taxRates"`
}

type rate struct {
	Name    string `json:"name"`
	Percent string `json:"percent"`
}

type clientSummary struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Contact  string `json:"contact"`
	Currency string `json:"currency"`
	Archived bool   `json:"archived"`
}

type amount struct {
	Currency string `json:"currency"`
	Amount   string `json:"amount"`
}

type clientDetail struct {
	clientSummary
	Type            string   `json:"type"`
	Email           string   `json:"email,omitempty"`
	Phone           string   `json:"phone,omitempty"`
	Website         string   `json:"website,omitempty"`
	BillingAddress  address  `json:"billingAddress"`
	ShippingAddress address  `json:"shippingAddress"`
	TaxExempt       bool     `json:"taxExempt"`
	TaxID           string   `json:"taxId,omitempty"`
	VAT             string   `json:"vat,omitempty"`
	Terms           int      `json:"paymentTermsDays"`
	Outstanding     []amount `json:"outstanding"`
}

type documentSummary struct {
	ID       string `json:"id"`
	Number   string `json:"number" jsonschema:"empty for a draft without a number"`
	Status   string `json:"status"`
	ClientID string `json:"clientId"`
	Client   string `json:"client"`
	Date     string `json:"date"`
	Due      string `json:"due,omitempty" jsonschema:"due date, or expiration date of a quote"`
	Currency string `json:"currency"`
	Total    string `json:"total"`
	Balance  string `json:"balance,omitempty" jsonschema:"open amount of an issued invoice"`
}

type line struct {
	ProductID    string `json:"productId,omitempty"`
	Description  string `json:"description"`
	Quantity     string `json:"quantity"`
	Unit         string `json:"unit"`
	UnitPrice    string `json:"unitPrice"`
	Discount     string `json:"discount,omitempty"`
	DiscountKind string `json:"discountKind,omitempty" jsonschema:"percent or fixed amount"`
	TaxName      string `json:"taxName,omitempty" jsonschema:"missing for non-taxable lines"`
	TaxPercent   string `json:"taxPercent"`
	Net          string `json:"net"`
	Tax          string `json:"tax"`
	Total        string `json:"total"`
}

type invoiceDetail struct {
	documentSummary
	PurchaseOrder string           `json:"purchaseOrder,omitempty"`
	TaxMode       string           `json:"taxMode" jsonschema:"exclusive adds tax to prices, inclusive contains it"`
	TaxExempt     bool             `json:"taxExempt" jsonschema:"no tax applies to the document, whatever the lines say"`
	Items         []line           `json:"items"`
	Subtotal      string           `json:"subtotal"`
	DiscountTotal string           `json:"discountTotal"`
	TaxTotal      string           `json:"taxTotal"`
	Shipping      string           `json:"shipping"`
	Paid          string           `json:"paid"`
	Credited      string           `json:"credited"`
	Notes         string           `json:"notes,omitempty"`
	Version       int              `json:"version"`
	Payments      []paymentSummary `json:"payments"`
}

type productSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	SKU         string `json:"sku,omitempty"`
	Type        string `json:"type"`
	Description string `json:"description,omitempty"`
	Unit        string `json:"unit"`
	Price       string `json:"price"`
	Currency    string `json:"currency"`
	TaxName     string `json:"taxName,omitempty"`
	TaxPercent  string `json:"taxPercent"`
	Archived    bool   `json:"archived"`
}

type paymentSummary struct {
	ID        string `json:"id"`
	InvoiceID string `json:"invoiceId"`
	Invoice   string `json:"invoice"`
	Client    string `json:"client"`
	Date      string `json:"date"`
	Method    string `json:"method"`
	Reference string `json:"reference,omitempty"`
	Currency  string `json:"currency"`
	Amount    string `json:"amount"`
	Reversed  bool   `json:"reversed" jsonschema:"a reversed payment does not count"`
}

type expenseSummary struct {
	ID       string `json:"id"`
	Vendor   string `json:"vendor"`
	Category string `json:"category"`
	Date     string `json:"date"`
	Currency string `json:"currency"`
	Amount   string `json:"amount"`
	Tax      string `json:"taxIncluded"`
}

type reportResult struct {
	Title    string      `json:"title"`
	Currency string      `json:"currency"`
	From     string      `json:"from"`
	To       string      `json:"to"`
	Columns  []string    `json:"columns" jsonschema:"text columns followed by amount columns"`
	Rows     []reportRow `json:"rows"`
	Total    string      `json:"total"`
}

type reportRow struct {
	Labels  []string `json:"labels"`
	Amounts []string `json:"amounts"`
}

func toClient(c core.Client) clientSummary {
	return clientSummary{c.ID, c.DisplayName(), c.Name, c.Currency, c.Archived}
}

func toDocument(d core.DocumentRow) documentSummary {
	out := documentSummary{ID: d.ID, Number: d.Number, Status: d.Status, ClientID: d.ClientID, Client: d.Client, Date: d.Date, Due: d.Due, Currency: d.Currency, Total: money.Major(d.Total, d.Currency)}
	if d.State == "issued" || d.State == "sent" {
		out.Balance = money.Major(d.Balance, d.Currency)
	}
	return out
}

func toQuote(d core.DocumentRow) documentSummary {
	out := toDocument(d)
	out.Balance = ""
	return out
}

func toPayment(p core.Payment) paymentSummary {
	return paymentSummary{p.ID, p.InvoiceID, p.InvoiceNumber, p.Client, p.Date, p.Method, p.Reference, p.Currency, money.Major(p.Amount, p.Currency), p.ReversedAt != ""}
}

func toProduct(p core.Product) productSummary {
	return productSummary{p.ID, p.Name, p.SKU, p.Type, p.Description, p.Unit, p.Price.String(), p.Currency, p.TaxName, p.Tax.String(), p.Archived}
}

func toExpense(e core.Expense) expenseSummary {
	return expenseSummary{e.ID, e.Vendor, e.Category, e.Date, e.Currency, money.Major(e.Amount, e.Currency), money.Major(e.Tax, e.Currency)}
}

type idInput struct {
	ID string `json:"id" jsonschema:"record ID from a list or search tool"`
}

type listClients struct {
	paging
	IncludeArchived bool `json:"includeArchived,omitempty"`
}

type searchClients struct {
	paging
	Query string `json:"query" jsonschema:"part of a client name, company or email"`
}

type historyInput struct {
	ID    string `json:"id" jsonschema:"client ID"`
	Limit int    `json:"limit,omitempty" jsonschema:"entries per section, 1 to 100, default 25"`
}

type historyEvent struct {
	At     string `json:"at"`
	Record string `json:"record"`
	Label  string `json:"label"`
	Action string `json:"action"`
}

type clientHistory struct {
	Client   clientSummary     `json:"client"`
	Invoices []documentSummary `json:"invoices"`
	Quotes   []documentSummary `json:"quotes"`
	Payments []paymentSummary  `json:"payments"`
	Activity []historyEvent    `json:"activity"`
}

type listInvoices struct {
	paging
	period
	Query    string `json:"query,omitempty" jsonschema:"part of a number, client or purchase order"`
	Status   string `json:"status,omitempty" jsonschema:"draft, issued, sent, partial, paid, overdue or void"`
	ClientID string `json:"clientId,omitempty"`
	Currency string `json:"currency,omitempty" jsonschema:"three-letter code such as EUR"`
}

type listQuotes struct {
	paging
	period
	Query    string `json:"query,omitempty" jsonschema:"part of a number, client or purchase order"`
	Status   string `json:"status,omitempty" jsonschema:"draft, issued, expired, accepted, rejected or converted"`
	ClientID string `json:"clientId,omitempty"`
}

type overdueInput struct {
	paging
	ClientID string `json:"clientId,omitempty"`
	Currency string `json:"currency,omitempty" jsonschema:"three-letter code such as EUR"`
}

type balanceInput struct {
	ClientID string `json:"clientId,omitempty" jsonschema:"only this client"`
}

type balance struct {
	Currency    string `json:"currency"`
	Outstanding string `json:"outstanding"`
	Invoices    int    `json:"invoices"`
	Overdue     string `json:"overdue" jsonschema:"part of outstanding that is past its due date"`
}

type balances struct {
	Balances []balance `json:"balances" jsonschema:"one entry per currency"`
}

type listProducts struct {
	paging
	Query           string `json:"query,omitempty" jsonschema:"part of a name, SKU or description"`
	Type            string `json:"type,omitempty" jsonschema:"product or service"`
	IncludeArchived bool   `json:"includeArchived,omitempty"`
}

type listPayments struct {
	paging
	period
	Query    string `json:"query,omitempty" jsonschema:"part of a reference, invoice number or client"`
	ClientID string `json:"clientId,omitempty"`
	Currency string `json:"currency,omitempty" jsonschema:"three-letter code such as EUR"`
}

type listExpenses struct {
	paging
	period
	Query    string `json:"query,omitempty" jsonschema:"part of a vendor or category"`
	Category string `json:"category,omitempty"`
	Currency string `json:"currency,omitempty" jsonschema:"three-letter code such as EUR"`
}

type reportInput struct {
	period
	Currency string `json:"currency,omitempty" jsonschema:"three-letter code; default is the business currency"`
}

type salesInput struct {
	reportInput
	GroupBy string `json:"groupBy,omitempty" jsonschema:"month, client or product; default month"`
}

type metric struct {
	Amount string `json:"amount"`
	Count  int    `json:"count"`
}

type dashboard struct {
	Currency    string            `json:"currency"`
	From        string            `json:"from"`
	To          string            `json:"to"`
	Paid        metric            `json:"paidInvoices"`
	Outstanding metric            `json:"outstanding"`
	Overdue     metric            `json:"overdue"`
	Expenses    metric            `json:"expenses"`
	Upcoming    []documentSummary `json:"dueWithin30Days"`
}

func report(ctx context.Context, s *core.Service, key string, in reportInput) (reportResult, error) {
	if err := in.check(); err != nil {
		return reportResult{}, err
	}
	q := core.ReportQuery{Key: key, Currency: in.Currency, From: in.From, To: in.To}
	if q.Currency == "" {
		settings, err := s.Settings(ctx)
		if err != nil {
			return reportResult{}, err
		}
		q.Currency = settings.Currency
	}
	if q.From == "" && q.To == "" {
		today, err := s.Today(ctx)
		if err != nil {
			return reportResult{}, err
		}
		q.From, q.To = core.AddMonths(today[:7]+"-01", -11), today
	}
	r, err := s.Report(ctx, q)
	if err != nil {
		return reportResult{}, err
	}
	out := reportResult{Title: r.Title, Currency: q.Currency, From: q.From, To: q.To, Columns: r.Headers, Rows: []reportRow{}, Total: money.Major(r.Total, q.Currency)}
	for _, row := range r.Rows {
		converted := reportRow{Labels: row.Labels}
		for _, value := range row.Amounts {
			converted.Amounts = append(converted.Amounts, money.Major(value, q.Currency))
		}
		out.Rows = append(out.Rows, converted)
	}
	return out, nil
}

func invoices(ctx context.Context, s *core.Service, in listInvoices) (out page[documentSummary], err error) {
	if err = oneOf("status", in.Status, "draft", "issued", "sent", "partial", "paid", "overdue", "void"); err == nil {
		err = in.check()
	}
	if err != nil {
		return out, err
	}
	f, err := in.filter(core.Filter{Query: in.Query, State: in.Status, ClientID: in.ClientID, Currency: in.Currency, From: in.From, To: in.To, Sort: "date", Desc: true})
	if err != nil {
		return out, err
	}
	list, err := s.Documents(ctx, core.Invoices, f)
	return paged(list, toDocument), err
}

func registerReads(r *registry) {
	read(r, "get_business_profile", "Read the business name, contact details, default currency and tax rates.", func(ctx context.Context, s *core.Service, _ none) (out businessProfile, err error) {
		settings, err := s.Settings(ctx)
		if err != nil {
			return out, err
		}
		today, err := s.Today(ctx)
		b := settings.Business
		out = businessProfile{b.Name, b.Email, b.Phone, b.Website, b.DBA, address(b.Address), settings.TaxLabel, b.TaxID, settings.Currency, settings.Terms, today, []rate{}}
		for _, tax := range settings.Taxes {
			out.TaxRates = append(out.TaxRates, rate{tax.Name, tax.Rate.String()})
		}
		return out, err
	})
	read(r, "list_clients", "List clients by name.", func(ctx context.Context, s *core.Service, in listClients) (out page[clientSummary], err error) {
		f, err := in.filter(core.Filter{Sort: "company", Activity: activity(in.IncludeArchived)})
		if err != nil {
			return out, err
		}
		list, err := s.Clients(ctx, f)
		return paged(list, toClient), err
	})
	read(r, "search_clients", "Find clients by part of a name, company or email.", func(ctx context.Context, s *core.Service, in searchClients) (out page[clientSummary], err error) {
		if strings.TrimSpace(in.Query) == "" {
			return out, problem("query", "Enter a search text.")
		}
		f, err := in.filter(core.Filter{Query: in.Query, Sort: "company", Activity: "all"})
		if err != nil {
			return out, err
		}
		list, err := s.Clients(ctx, f)
		return paged(list, toClient), err
	})
	read(r, "get_client", "Read contact details, payment terms and open balances of one client.", func(ctx context.Context, s *core.Service, in idInput) (out clientDetail, err error) {
		c, err := s.Client(ctx, in.ID)
		if err != nil {
			return out, err
		}
		open, err := s.ClientBalances(ctx, c.ID)
		out = clientDetail{toClient(c), c.Type, c.Email, c.Phone, c.Website, address(c.BillingAddress), address(c.ShippingAddress), c.TaxExempt, c.TaxID, c.VAT, c.Terms, []amount{}}
		for _, value := range open {
			out.Outstanding = append(out.Outstanding, amount{value.Currency, money.Major(value.Minor, value.Currency)})
		}
		return out, err
	})
	read(r, "get_client_history", "Read recent invoices, quotes, payments and changes for one client.", func(ctx context.Context, s *core.Service, in historyInput) (out clientHistory, err error) {
		c, err := s.Client(ctx, in.ID)
		if err != nil {
			return out, err
		}
		f, err := paging{PageSize: in.Limit}.filter(core.Filter{ClientID: c.ID, Sort: "date", Desc: true})
		if err != nil {
			return out, err
		}
		invoices, err := s.Documents(ctx, core.Invoices, f)
		if err != nil {
			return out, err
		}
		quotes, err := s.Documents(ctx, core.Quotes, f)
		if err != nil {
			return out, err
		}
		payments, err := s.Payments(ctx, f)
		if err != nil {
			return out, err
		}
		events, err := s.ClientActivity(ctx, c.ID, f.PerPage)
		out = clientHistory{toClient(c), paged(invoices, toDocument).Items, paged(quotes, toQuote).Items, paged(payments, toPayment).Items, []historyEvent{}}
		for _, e := range events {
			out.Activity = append(out.Activity, historyEvent{e.At, e.EntityType, e.Label, e.Action})
		}
		return out, err
	})
	read(r, "list_invoices", "List invoices with status, total and balance.", invoices)
	read(r, "get_invoice", "Read one invoice with its lines, totals and payments.", func(ctx context.Context, s *core.Service, in idInput) (out invoiceDetail, err error) {
		d, err := s.Document(ctx, core.Invoices, in.ID)
		if err != nil {
			return out, err
		}
		payments, err := s.InvoicePayments(ctx, d.ID)
		if err != nil {
			return out, err
		}
		value := func(minor int64) string { return money.Major(minor, d.Currency) }
		out = invoiceDetail{documentSummary: toDocument(core.DocumentRow{ID: d.ID, Number: d.Number, State: d.State, Status: d.Status, ClientID: d.ClientID, Client: d.Client.DisplayName(), Date: d.Date, Due: d.Due,
			Currency: d.Currency, Total: d.Totals.Total, Balance: d.Balance}), PurchaseOrder: d.PO, TaxMode: d.TaxMode, TaxExempt: d.TaxExempt, Items: []line{}, Subtotal: value(d.Totals.Subtotal), DiscountTotal: value(d.Totals.Discount),
			TaxTotal: value(d.Totals.Tax), Shipping: value(d.Totals.Shipping), Paid: value(d.Paid), Credited: value(d.Credited), Notes: d.Notes, Version: d.Version, Payments: []paymentSummary{}}
		for _, item := range d.Items {
			entry := line{ProductID: item.ProductID, Description: item.Description, Quantity: item.Quantity.String(), Unit: item.Unit, UnitPrice: item.Price.String(), TaxName: item.TaxName, TaxPercent: item.TaxRate.String(),
				Net: value(item.Totals.Net), Tax: value(item.Totals.Tax), Total: value(item.Totals.Total)}
			if item.Discount != 0 {
				entry.Discount, entry.DiscountKind = item.Discount.String(), item.DiscountKind
			}
			out.Items = append(out.Items, entry)
		}
		for _, p := range payments {
			out.Payments = append(out.Payments, toPayment(p))
		}
		return out, nil
	})
	read(r, "get_overdue_invoices", "List unpaid invoices that are past their due date, oldest first.", func(ctx context.Context, s *core.Service, in overdueInput) (out page[documentSummary], err error) {
		f, err := in.filter(core.Filter{State: "overdue", ClientID: in.ClientID, Currency: in.Currency, Sort: "due"})
		if err != nil {
			return out, err
		}
		list, err := s.Documents(ctx, core.Invoices, f)
		return paged(list, toDocument), err
	})
	read(r, "get_outstanding_balance", "Read the open and overdue amounts, separately for each currency.", func(ctx context.Context, s *core.Service, in balanceInput) (out balances, err error) {
		if in.ClientID != "" {
			if _, err := s.Client(ctx, in.ClientID); err != nil {
				return out, err
			}
		}
		open, err := s.PayableInvoices(ctx)
		if err != nil {
			return out, err
		}
		today, err := s.Today(ctx)
		totals := map[string][3]int64{}
		for _, d := range open {
			if in.ClientID != "" && d.ClientID != in.ClientID {
				continue
			}
			sum := totals[d.Currency]
			sum[0], sum[1] = sum[0]+d.Balance, sum[1]+1
			if d.Due < today {
				sum[2] += d.Balance
			}
			totals[d.Currency] = sum
		}
		out.Balances = []balance{}
		for _, currency := range money.Currencies {
			if sum, ok := totals[currency]; ok {
				out.Balances = append(out.Balances, balance{currency, money.Major(sum[0], currency), int(sum[1]), money.Major(sum[2], currency)})
			}
		}
		return out, err
	})
	read(r, "list_quotes", "List quotes with status and total.", func(ctx context.Context, s *core.Service, in listQuotes) (out page[documentSummary], err error) {
		if err = oneOf("status", in.Status, "draft", "issued", "expired", "accepted", "rejected", "converted"); err == nil {
			err = in.check()
		}
		if err != nil {
			return out, err
		}
		f, err := in.filter(core.Filter{Query: in.Query, State: in.Status, ClientID: in.ClientID, From: in.From, To: in.To, Sort: "date", Desc: true})
		if err != nil {
			return out, err
		}
		list, err := s.Documents(ctx, core.Quotes, f)
		return paged(list, toQuote), err
	})
	read(r, "list_products", "List catalog items with prices and tax rates.", func(ctx context.Context, s *core.Service, in listProducts) (out page[productSummary], err error) {
		if err = oneOf("type", in.Type, "product", "service"); err != nil {
			return out, err
		}
		f, err := in.filter(core.Filter{Query: in.Query, Kind: in.Type, Activity: activity(in.IncludeArchived), Sort: "name"})
		if err != nil {
			return out, err
		}
		list, err := s.Products(ctx, f)
		return paged(list, toProduct), err
	})
	read(r, "list_payments", "List received payments and their invoices.", func(ctx context.Context, s *core.Service, in listPayments) (out page[paymentSummary], err error) {
		if err = in.check(); err != nil {
			return out, err
		}
		f, err := in.filter(core.Filter{Query: in.Query, ClientID: in.ClientID, Currency: in.Currency, From: in.From, To: in.To, Sort: "date", Desc: true})
		if err != nil {
			return out, err
		}
		list, err := s.Payments(ctx, f)
		return paged(list, toPayment), err
	})
	read(r, "list_expenses", "List business expenses.", func(ctx context.Context, s *core.Service, in listExpenses) (out page[expenseSummary], err error) {
		if err = in.check(); err != nil {
			return out, err
		}
		f, err := in.filter(core.Filter{Query: in.Query, Category: in.Category, Currency: in.Currency, From: in.From, To: in.To, Sort: "date", Desc: true})
		if err != nil {
			return out, err
		}
		list, err := s.Expenses(ctx, f)
		return paged(list, toExpense), err
	})
	read(r, "get_revenue_report", "Read payments received, expenses and net cash by month for one currency.", func(ctx context.Context, s *core.Service, in reportInput) (reportResult, error) {
		return report(ctx, s, "income", in)
	})
	read(r, "get_sales_report", "Read invoiced sales less credit notes by month, client or product for one currency.", func(ctx context.Context, s *core.Service, in salesInput) (reportResult, error) {
		if err := oneOf("groupBy", in.GroupBy, "month", "client", "product"); err != nil {
			return reportResult{}, err
		}
		return report(ctx, s, map[string]string{"": "sales", "month": "sales", "client": "clients", "product": "products"}[in.GroupBy], in.reportInput)
	})
	read(r, "get_expense_report", "Read expenses by category for one currency.", func(ctx context.Context, s *core.Service, in reportInput) (reportResult, error) {
		return report(ctx, s, "expenses", in)
	})
	read(r, "get_tax_summary", "Read taxed, non-taxable and tax-exempt sales by tax for one currency. This is not a tax return.", func(ctx context.Context, s *core.Service, in reportInput) (reportResult, error) {
		return report(ctx, s, "tax", in)
	})
	read(r, "get_dashboard_summary", "Read paid, outstanding, overdue and expense totals for one currency. The default period is six months.", func(ctx context.Context, s *core.Service, in reportInput) (out dashboard, err error) {
		if err = in.check(); err != nil {
			return out, err
		}
		q := core.DashboardQuery{Currency: in.Currency, From: in.From, To: in.To}
		if in.From != "" || in.To != "" {
			q.Range = "custom"
		}
		d, err := s.Dashboard(ctx, q)
		if err != nil {
			return out, err
		}
		convert := func(m core.Metric) metric { return metric{money.Major(m.Amount, d.Currency), m.Count} }
		out = dashboard{d.Currency, d.From, d.To, convert(d.Paid), convert(d.Outstanding), convert(d.Overdue), convert(d.Expenses), []documentSummary{}}
		for _, row := range d.Upcoming {
			out.Upcoming = append(out.Upcoming, toDocument(row))
		}
		return out, nil
	})
}

func activity(includeArchived bool) string {
	if includeArchived {
		return "all"
	}
	return "active"
}
