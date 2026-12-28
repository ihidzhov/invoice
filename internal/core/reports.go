package core

import (
	"context"
	"database/sql"
	"slices"
	"strconv"

	"github.com/ihidzhov/invoice/internal/auth"
	"github.com/ihidzhov/invoice/internal/money"
)

// ReportNames lists the reports in menu order.
var ReportNames = [][2]string{{"sales", "Sales by period"}, {"clients", "Sales by client"}, {"products", "Sales by product"}, {"payments", "Payments received"},
	{"outstanding", "Outstanding invoices"}, {"overdue", "Overdue invoices"}, {"expenses", "Expenses by category"}, {"tax", "Tax summary"}, {"income", "Income and expenses"}}

// ReportQuery selects one report for one currency.
type ReportQuery struct{ Key, Currency, From, To string }

// ReportRow holds the text columns followed by the amount columns.
type ReportRow struct {
	Labels  []string
	Amounts []int64
}

type Report struct {
	ReportQuery
	Title   string
	Headers []string // labels first, then amounts
	Dates   []int    // label columns that hold calendar dates
	Rows    []ReportRow
	Total   int64
	Bars    bool // a proportional overview is meaningful
}

const (
	// posted sales: issued invoices add, issued credit notes subtract.
	postedDocs = `(SELECT id, owner_id, client_id, issue_date, currency, total, tax_exempt, 1 AS sign FROM invoices WHERE state IN ('issued','sent')
		UNION ALL SELECT id, owner_id, client_id, issue_date, currency, total, tax_exempt, -1 FROM credit_notes WHERE state = 'issued')`
	postedItems = `(SELECT document_id, product_id, product_name, description, tax_name, tax_micro, net, tax FROM invoice_items
		UNION ALL SELECT document_id, product_id, product_name, description, tax_name, tax_micro, net, tax FROM credit_note_items)`
	// Taxed amounts include shipping, which has a tax treatment of its own.
	postedTaxes = `(SELECT document_id, tax_name, tax_micro, net, tax FROM ` + postedItems + `
		UNION ALL SELECT id, shipping_tax_name, shipping_tax_micro, shipping - iif(tax_mode = 'inclusive', shipping_tax, 0), shipping_tax FROM invoices WHERE shipping > 0
		UNION ALL SELECT id, shipping_tax_name, shipping_tax_micro, shipping - iif(tax_mode = 'inclusive', shipping_tax, 0), shipping_tax FROM credit_notes WHERE shipping > 0)`
	period = " AND (?3 = '' OR d.issue_date >= ?3) AND (?4 = '' OR d.issue_date <= ?4)"
)

// Report calculates one report. Sales use issue dates and exclude drafts and
// void invoices, cash activity uses payment and expense dates.
func (s *Service) Report(ctx context.Context, q ReportQuery) (Report, error) {
	out := Report{ReportQuery: q}
	actor, err := auth.Authorize(ctx, auth.Read)
	if err != nil {
		return out, err
	}
	index := slices.IndexFunc(ReportNames, func(name [2]string) bool { return name[0] == q.Key })
	e := &ValidationError{}
	if index < 0 {
		e.add("report", "Choose a valid report.")
	}
	if !money.ValidCurrency(q.Currency) {
		e.add("currency", "Choose a valid currency.")
	}
	if (q.From != "" && !validDate(q.From)) || (q.To != "" && !validDate(q.To)) {
		e.add("from", "Enter valid dates.")
	} else if q.From != "" && q.To != "" && q.From > q.To {
		e.add("from", "Choose a start date before the end date.")
	}
	if err := e.err(); err != nil {
		return out, err
	}
	today, err := s.Today(ctx)
	if err != nil {
		return out, err
	}
	out.Title = ReportNames[index][1]
	args := []any{actor.OwnerID, q.Currency, q.From, q.To}
	var query string
	labels, amounts := 1, 1
	switch q.Key {
	case "sales":
		out.Headers, out.Bars = []string{"Month", "Net invoiced total"}, true
		query = `SELECT substr(d.issue_date, 1, 7) AS label, sum(d.sign * d.total) FROM ` + postedDocs + ` d WHERE d.owner_id = ?1 AND d.currency = ?2` + period + ` GROUP BY label ORDER BY label`
	case "clients":
		out.Headers, out.Bars = []string{"Client", "Net invoiced total"}, true
		query = `SELECT (SELECT coalesce(nullif(company, ''), name) FROM clients WHERE id = d.client_id) AS label, sum(d.sign * d.total) AS amount FROM ` + postedDocs + ` d
			WHERE d.owner_id = ?1 AND d.currency = ?2` + period + ` GROUP BY d.client_id ORDER BY amount DESC, label`
	case "products":
		out.Headers, out.Bars = []string{"Product or service", "Net sales before tax"}, true
		query = `SELECT coalesce((SELECT name FROM catalog_items WHERE id = i.product_id), i.description) AS label, sum(d.sign * i.net) AS amount
			FROM ` + postedDocs + ` d JOIN ` + postedItems + ` i ON i.document_id = d.id WHERE d.owner_id = ?1 AND d.currency = ?2` + period + `
			GROUP BY coalesce(i.product_id, i.description) ORDER BY amount DESC, label`
	case "tax":
		out.Headers, out.Bars = []string{"Tax", "Sales before tax", "Tax amount"}, true
		amounts = 2
		query = `SELECT CASE WHEN d.tax_exempt THEN 'Tax-exempt' WHEN i.tax_name = '' THEN 'Non-taxable' ELSE i.tax_name || '|' || i.tax_micro END AS label,
			sum(d.sign * i.net), sum(d.sign * i.tax) AS amount FROM ` + postedDocs + ` d JOIN ` + postedTaxes + ` i ON i.document_id = d.id
			WHERE d.owner_id = ?1 AND d.currency = ?2` + period + ` GROUP BY label ORDER BY amount DESC, label`
	case "payments":
		out.Headers, out.Dates = []string{"Reference", "Client", "Date", "Received"}, []int{2}
		labels = 3
		query = `SELECT coalesce(nullif(reference, ''), 'Payment for ' || (SELECT number FROM invoices WHERE id = p.invoice_id)), (SELECT coalesce(nullif(company, ''), name) FROM clients WHERE id = p.client_id), paid_on, amount
			FROM payments p WHERE owner_id = ?1 AND currency = ?2 AND reversed_at = '' AND (?3 = '' OR paid_on >= ?3) AND (?4 = '' OR paid_on <= ?4) ORDER BY paid_on DESC, created_at DESC`
	case "outstanding", "overdue":
		out.Headers, out.Dates = []string{"Invoice", "Client", "Due date", "Balance"}, []int{2}
		labels = 3
		query = `SELECT d.number, (SELECT coalesce(nullif(company, ''), name) FROM clients WHERE id = d.client_id), d.due_date, b.balance FROM invoices d JOIN invoice_balances b ON b.id = d.id
			WHERE d.owner_id = ?1 AND d.currency = ?2 AND d.state IN ('issued','sent') AND b.balance > 0` + period + ` AND (?5 = '' OR d.due_date < ?5) ORDER BY d.due_date, d.number`
		cutoff := ""
		if q.Key == "overdue" {
			cutoff = today
		}
		args = append(args, cutoff)
	case "expenses":
		out.Headers, out.Bars = []string{"Category", "Expenses"}, true
		query = `SELECT c.name AS label, sum(e.amount) AS amount FROM expenses e JOIN expense_categories c ON c.id = e.category_id
			WHERE e.owner_id = ?1 AND e.currency = ?2 AND (?3 = '' OR e.spent_on >= ?3) AND (?4 = '' OR e.spent_on <= ?4) GROUP BY c.id ORDER BY amount DESC, label`
	case "income":
		out.Headers, out.Bars = []string{"Month", "Payments", "Expenses", "Net cash"}, true
		amounts = 3
		query = `SELECT substr(day, 1, 7) AS label, sum(income), sum(spent), sum(income) - sum(spent) FROM (
			SELECT paid_on AS day, amount AS income, 0 AS spent FROM payments WHERE owner_id = ?1 AND currency = ?2 AND reversed_at = ''
			UNION ALL SELECT spent_on, 0, amount FROM expenses WHERE owner_id = ?1 AND currency = ?2)
			WHERE (?3 = '' OR day >= ?3) AND (?4 = '' OR day <= ?4) GROUP BY label ORDER BY label`
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	out.Rows, err = collect(rows, err, func(r *sql.Rows) (ReportRow, error) {
		row := ReportRow{make([]string, labels), make([]int64, amounts)}
		var targets []any
		for i := range row.Labels {
			targets = append(targets, &row.Labels[i])
		}
		for i := range row.Amounts {
			targets = append(targets, &row.Amounts[i])
		}
		return row, r.Scan(targets...)
	})
	if err != nil {
		return out, err
	}
	for i, row := range out.Rows {
		if q.Key == "tax" {
			if name, scaled := SplitTax(row.Labels[0]); scaled != "" {
				rate, _ := strconv.ParseInt(scaled, 10, 64)
				out.Rows[i].Labels[0] = name + " " + money.Decimal(rate).String() + "%"
			}
		}
		out.Total += row.Amounts[len(row.Amounts)-1]
	}
	return out, nil
}

// Metric is a total with the number of records behind it.
type Metric struct {
	Amount int64
	Count  int
}

type MonthTotals struct {
	Month              string // YYYY-MM
	Payments, Expenses int64
}

type DashboardQuery struct{ Range, Currency, From, To string }

type Dashboard struct {
	DashboardQuery
	Today                                string
	Paid, Outstanding, Overdue, Expenses Metric
	Months                               []MonthTotals
	Clipped                              bool // only the last 12 months are charted
	Upcoming, Recent                     []DocumentRow
	Payments                             []Payment
	TopClients                           []ReportRow
}

func monthStart(date string, offset int) string {
	return AddDays(AddMonths(date[:7]+"-01", offset), 0)
}

// AddMonths shifts the first day of a month.
func AddMonths(first string, months int) string {
	year, month := 0, 0
	for _, r := range first[:4] {
		year = year*10 + int(r-'0')
	}
	for _, r := range first[5:7] {
		month = month*10 + int(r-'0')
	}
	total := year*12 + month - 1 + months
	return pad(total/12, 4) + "-" + pad(total%12+1, 2) + "-01"
}

func pad(n, width int) string {
	digits := make([]byte, width)
	for i := width - 1; i >= 0; i-- {
		digits[i] = byte('0' + n%10)
		n /= 10
	}
	return string(digits)
}

func (s *Service) Dashboard(ctx context.Context, q DashboardQuery) (Dashboard, error) {
	out := Dashboard{DashboardQuery: q}
	actor, err := auth.Authorize(ctx, auth.Read)
	if err != nil {
		return out, err
	}
	prefs, err := loadPreferences(ctx, s.db, actor.OwnerID)
	if err != nil {
		return out, err
	}
	out.Today = prefs.today(s.now())
	if !money.ValidCurrency(q.Currency) {
		out.Currency = prefs.Currency
	}
	months := 6
	switch q.Range {
	case "3":
		months = 3
	case "1":
		months = 1
	case "custom":
		if out.To == "" {
			out.To = out.Today
		}
		if out.From == "" {
			out.From = AddDays(out.To, -30)
		}
		if !validDate(out.From) || !validDate(out.To) || out.From > out.To {
			return out, invalid("from", "The start date must be on or before the end date.")
		}
		months = 0
		for first := out.To[:7]; first >= out.From[:7]; months++ {
			first = monthStart(out.To, -months-1)[:7]
		}
		out.Clipped = months > 12
		months = min(months, 12)
	default:
		out.Range = "6"
	}
	if out.Range != "custom" {
		out.To, out.From = out.Today, monthStart(out.Today, 1-months)
	}
	owner, currency := actor.OwnerID, out.Currency
	args := []any{owner, currency, out.From, out.To, out.Today}
	if err := s.db.QueryRowContext(ctx, `SELECT
		coalesce(sum(CASE WHEN b.balance = 0 AND b.paid > 0 THEN b.paid END), 0), count(CASE WHEN b.balance = 0 AND b.paid > 0 THEN 1 END),
		coalesce(sum(b.balance), 0), count(CASE WHEN b.balance > 0 THEN 1 END),
		coalesce(sum(CASE WHEN d.due_date < ?5 THEN b.balance END), 0), count(CASE WHEN b.balance > 0 AND d.due_date < ?5 THEN 1 END)
		FROM invoices d JOIN invoice_balances b ON b.id = d.id WHERE d.owner_id = ?1 AND d.currency = ?2 AND d.state IN ('issued','sent')`+period, args...).
		Scan(&out.Paid.Amount, &out.Paid.Count, &out.Outstanding.Amount, &out.Outstanding.Count, &out.Overdue.Amount, &out.Overdue.Count); err != nil {
		return out, err
	}
	if err := s.db.QueryRowContext(ctx, "SELECT coalesce(sum(amount), 0), count(*) FROM expenses WHERE owner_id = ? AND currency = ? AND spent_on BETWEEN ? AND ?", args[:4]...).
		Scan(&out.Expenses.Amount, &out.Expenses.Count); err != nil {
		return out, err
	}
	income, err := s.Report(ctx, ReportQuery{"income", currency, out.From, out.To})
	if err != nil {
		return out, err
	}
	for i := range months {
		month := MonthTotals{Month: monthStart(out.To, i+1-months)[:7]}
		for _, row := range income.Rows {
			if row.Labels[0] == month.Month {
				month.Payments, month.Expenses = row.Amounts[0], row.Amounts[1]
			}
		}
		out.Months = append(out.Months, month)
	}
	upcoming := documentRows(Invoices, owner, out.Today)
	upcoming.and("state IN ('issued','sent') AND balance > 0 AND currency = ? AND due BETWEEN ? AND ?", currency, out.Today, AddDays(out.Today, 30))
	upcoming.dates(Filter{From: out.From, To: out.To}, "date")
	list, err := runList(ctx, s.db, upcoming, Filter{Sort: "due", PerPage: 5}, scanDocumentRow)
	if err != nil {
		return out, err
	}
	out.Upcoming = list.Rows
	period := Filter{Currency: currency, From: out.From, To: out.To, Sort: "date", Desc: true, PerPage: 7}
	if list, err = s.Documents(ctx, Invoices, period); err != nil {
		return out, err
	}
	out.Recent = list.Rows
	period.PerPage, period.State = 4, "recorded"
	payments, err := s.Payments(ctx, period)
	if err != nil {
		return out, err
	}
	out.Payments = payments.Rows
	rows, err := s.db.QueryContext(ctx, `SELECT (SELECT coalesce(nullif(company, ''), name) FROM clients WHERE id = p.client_id) AS label, sum(p.amount) AS amount FROM payments p
		WHERE p.owner_id = ? AND p.currency = ? AND p.paid_on BETWEEN ? AND ? AND p.reversed_at = '' GROUP BY p.client_id ORDER BY amount DESC, label LIMIT 5`, args[:4]...)
	out.TopClients, err = collect(rows, err, func(r *sql.Rows) (ReportRow, error) {
		row := ReportRow{make([]string, 1), make([]int64, 1)}
		return row, r.Scan(&row.Labels[0], &row.Amounts[0])
	})
	return out, err
}

// Search finds documents and clients for the global search dialog.
type SearchResult struct{ Kind, ID, Title, Meta string }

func (s *Service) Search(ctx context.Context, query string, limit int) ([]SearchResult, error) {
	out := []SearchResult{}
	for _, kind := range Kinds {
		list, err := s.Documents(ctx, kind, Filter{Query: query, Sort: "date", Desc: true, PerPage: limit})
		if err != nil {
			return nil, err
		}
		for _, row := range list.Rows {
			out = append(out, SearchResult{string(kind), row.ID, draftLabel(kind, row.Number), row.Client})
		}
	}
	clients, err := s.Clients(ctx, Filter{Query: query, Activity: "all", PerPage: limit})
	for _, c := range clients.Rows {
		out = append(out, SearchResult{"clients", c.ID, c.DisplayName(), c.Email})
	}
	return out[:min(len(out), limit)], err
}
