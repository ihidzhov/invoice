package httpui

import (
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ihidzhov/invoice/internal/core"
	"github.com/ihidzhov/invoice/internal/format"
	"github.com/ihidzhov/invoice/internal/money"
)

type Metric struct{ Label, Value, Hint, Icon, Tone string }

// Table is a plain table without paging. The last column is numeric.
type Table struct {
	Label   string
	Headers []string
	Rows    [][]Cell
}

type dueItem struct{ Number, Href, Client, Amount, When string }

type dashboardView struct {
	Range, Currency           Field
	From, To, Error           string
	Custom                    bool
	Metrics                   []Metric
	Charts                    []chart
	ChartNote                 string
	Upcoming                  []dueItem
	Recent, Payments, Clients Table
	Setup                     bool
}

func currencySelect(value string) Field {
	return selectField("currency", "Currency", value, plain(money.Currencies...)...)
}

func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) error {
	settings, f, err := s.preferences(r)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	d, err := s.Service.Dashboard(r.Context(), core.DashboardQuery{Range: q.Get("range"), Currency: q.Get("currency"), From: q.Get("from"), To: q.Get("to")})
	view := dashboardView{Range: selectField("range", "Date range", d.Range, Option{"6", "Last 6 months"}, Option{"3", "Last 3 months"}, Option{"1", "This month"}, Option{"custom", "Custom range"}),
		Currency: currencySelect(d.Currency), From: d.From, To: d.To, Custom: d.Range == "custom", Setup: settings.SetupDone}
	status := http.StatusOK
	if err != nil {
		if status, view.Error = describe(err); status >= http.StatusInternalServerError {
			return err
		}
	} else {
		value := func(amount int64) string { return f.Money(amount, d.Currency) }
		view.Metrics = []Metric{
			{"Paid invoices", value(d.Paid.Amount), fmt.Sprintf("%d fully settled with payments", d.Paid.Count), "circle-check", "green"},
			{"Outstanding", value(d.Outstanding.Amount), fmt.Sprintf("%d open invoices", d.Outstanding.Count), "clock", "blue"},
			{"Overdue", value(d.Overdue.Amount), fmt.Sprintf("%d past their due date", d.Overdue.Count), "file-invoice", "red"},
			{"Expenses", value(d.Expenses.Amount), fmt.Sprintf("%d recorded expenses", d.Expenses.Count), "wallet", "amber"}}
		view.Charts = []chart{newChart(d.Months, d.Currency, f, false), newChart(d.Months, d.Currency, f, true)}
		view.ChartNote = "Cash activity · " + d.Currency
		if d.Clipped {
			view.ChartNote += " · Last 12 months of selection"
		}
		for _, row := range d.Upcoming {
			when := f.Date(row.Due)
			if row.Due == d.Today {
				when = "Due today"
			} else if row.Due == core.AddDays(d.Today, 1) {
				when = "Due tomorrow"
			}
			view.Upcoming = append(view.Upcoming, dueItem{row.Number, "/invoices/" + row.ID, row.Client, f.Money(row.Balance, row.Currency), when})
		}
		view.Recent = Table{Label: "Recent invoices", Headers: []string{"Invoice", "Client", "Issued", "Status", "Total"}}
		for _, row := range d.Recent {
			view.Recent.Rows = append(view.Recent.Rows, []Cell{{Text: numberLabel(core.Invoices, row.Number), Href: "/invoices/" + row.ID}, {Text: row.Client}, {Text: f.Date(row.Date)}, {Status: row.Status}, {Text: value(row.Total)}})
		}
		view.Payments = Table{Label: "Recent payments", Headers: []string{"Invoice", "Date", "Received"}}
		for _, p := range d.Payments {
			view.Payments.Rows = append(view.Payments.Rows, []Cell{{Text: p.InvoiceNumber, Href: "/invoices/" + p.InvoiceID}, {Text: f.Date(p.Date)}, {Text: value(p.Amount)}})
		}
		view.Clients = Table{Label: "Top clients", Headers: []string{"Client", "Received"}}
		for _, row := range d.TopClients {
			view.Clients.Rows = append(view.Clients.Rows, []Cell{{Text: row.Labels[0]}, {Text: value(row.Amounts[0])}})
		}
	}
	return s.render(w, r, status, "dashboard", &View{Active: "index", Data: view})
}

// chart holds the geometry of the revenue chart. Floating point is fine here:
// it only places pixels, while every label is formatted from exact amounts.
type chart struct {
	Suffix                   string
	Width, Height            int
	Left, Right              string
	Description              string
	Grid                     []gridLine
	Payments, Expenses, Area string
	Points                   []chartPoint
	Bars                     []chartBar
	Labels                   []chartLabel
	LabelY                   int
}

type gridLine struct{ Y, TextX, TextY, Label string }
type chartPoint struct{ X, Y, Title string }
type chartBar struct{ X, Y, Height, Fill string }
type chartLabel struct{ X, Text string }

func compactNumber(value float64) string {
	for _, unit := range []struct {
		size   float64
		suffix string
	}{{1e9, "B"}, {1e6, "M"}, {1e3, "K"}} {
		if value >= unit.size {
			return strconv.FormatFloat(math.Round(value/unit.size*10)/10, 'f', -1, 64) + unit.suffix
		}
	}
	return strconv.FormatFloat(math.Round(value*10)/10, 'f', -1, 64)
}

func newChart(months []core.MonthTotals, currency string, f format.Formatter, compact bool) chart {
	c := chart{Suffix: "wide", Width: 684, Height: 228}
	left := 64.0
	if compact {
		c, left = chart{Suffix: "compact", Width: 410, Height: 188}, 48
	}
	right, floor, ceiling := float64(c.Width-18), float64(c.Height-33), 16.0
	peak := 100.0
	for _, m := range months {
		peak = max(peak, float64(m.Payments), float64(m.Expenses))
	}
	magnitude := math.Pow(10, math.Floor(math.Log10(peak)))
	top := math.Ceil(peak/magnitude) * magnitude
	px := func(value float64) string { return strconv.FormatFloat(value, 'f', 2, 64) }
	x := func(i int) float64 { return left + (right-left)*(float64(i)+0.5)/float64(len(months)) }
	y := func(amount float64) float64 { return floor - (floor-ceiling)*amount/top }
	c.Left, c.Right, c.LabelY = px(left), px(right), c.Height-10
	scale := math.Pow10(money.Precision(currency))
	for i := range 5 {
		value := top * float64(i) / 4
		c.Grid = append(c.Grid, gridLine{px(y(value)), px(left - 10), px(y(value) + 4), compactNumber(value / scale)})
	}
	var income, spent, description []string
	for i, m := range months {
		start, _ := time.Parse("2006-01", m.Month)
		label := start.Format("Jan")
		income = append(income, px(x(i))+","+px(y(float64(m.Payments))))
		spent = append(spent, px(x(i))+","+px(y(float64(m.Expenses))))
		description = append(description, fmt.Sprintf("%s: %s payments and %s expenses.", label, f.Money(m.Payments, currency), f.Money(m.Expenses, currency)))
		c.Labels = append(c.Labels, chartLabel{px(x(i)), label})
		c.Points = append(c.Points, chartPoint{px(x(i)), px(y(float64(m.Payments))), label + " · " + f.Money(m.Payments, currency)})
	}
	c.Description = strings.Join(description, " ")
	c.Payments, c.Expenses = "M"+strings.Join(income, " L"), "M"+strings.Join(spent, " L")
	c.Area = fmt.Sprintf("%s L%s,%s L%s,%s Z", c.Payments, px(x(len(months)-1)), px(floor), px(x(0)), px(floor))
	if len(months) == 1 { // a single month has no line, so draw two bars
		c.Points = nil
		first, second := y(float64(months[0].Payments)), y(float64(months[0].Expenses))
		c.Bars = []chartBar{{px(x(0) - 24), px(first), px(floor - first), "var(--fi-primary)"}, {px(x(0) + 4), px(second), px(floor - second), "#8c75cc"}}
	}
	return c
}

type reportBar struct{ Label, Value, Amount, Max string }

type reportView struct {
	Report, Currency           Field
	From, To, Error            string
	Title, Total, Unit, Period string
	Bars                       []reportBar
	Table                      Table
	CSV                        string
}

func (s *Server) reportQuery(r *http.Request) (core.ReportQuery, core.Settings, format.Formatter, error) {
	settings, f, err := s.preferences(r)
	if err != nil {
		return core.ReportQuery{}, settings, f, err
	}
	today, err := s.Service.Today(r.Context())
	q := r.URL.Query()
	query := core.ReportQuery{Key: q.Get("report"), Currency: q.Get("currency"), From: q.Get("from"), To: q.Get("to")}
	if query.Key == "" {
		query.Key = "sales"
	}
	if query.Currency == "" {
		query.Currency = settings.Currency
	}
	if !q.Has("from") && !q.Has("to") && today != "" {
		query.From, query.To = core.AddMonths(today[:7]+"-01", -5), today
	}
	return query, settings, f, err
}

func (s *Server) reports(w http.ResponseWriter, r *http.Request) error {
	query, _, f, err := s.reportQuery(r)
	if err != nil {
		return err
	}
	view := reportView{Report: selectField("report", "Report", query.Key, labelledPairs(core.ReportNames)...), Currency: currencySelect(query.Currency), From: query.From, To: query.To}
	status := http.StatusOK
	report, err := s.Service.Report(r.Context(), query)
	if err != nil {
		if status, view.Error = describe(err); status >= http.StatusInternalServerError {
			return err
		}
	} else {
		value := func(amount int64) string { return f.Money(amount, query.Currency) }
		view.Title, view.Total, view.Unit = report.Title, value(report.Total), query.Currency
		view.Period = f.Date(query.From) + " – " + f.Date(query.To)
		view.CSV = "/reports.csv?" + r.URL.RawQuery
		view.Table = Table{Label: "Report breakdown", Headers: report.Headers}
		var peak int64 = 1
		last := func(row core.ReportRow) int64 { return row.Amounts[len(row.Amounts)-1] }
		for _, row := range report.Rows[:min(8, len(report.Rows))] {
			peak = max(peak, last(row), -last(row))
		}
		for i, row := range report.Rows {
			if report.Bars && i < 8 {
				view.Bars = append(view.Bars, reportBar{row.Labels[0], value(last(row)), strconv.FormatInt(max(last(row), -last(row)), 10), strconv.FormatInt(peak, 10)})
			}
			var cells []Cell
			for column, label := range row.Labels {
				if slices.Contains(report.Dates, column) {
					label = f.Date(label)
				}
				cells = append(cells, Cell{Text: label})
			}
			for _, amount := range row.Amounts {
				cells = append(cells, Cell{Text: value(amount)})
			}
			view.Table.Rows = append(view.Table.Rows, cells)
		}
	}
	return s.render(w, r, status, "reports", &View{Active: "reports", MainClass: "report-page", Data: view})
}

func (s *Server) reportCSV(w http.ResponseWriter, r *http.Request) error {
	query, _, _, err := s.reportQuery(r)
	if err != nil {
		return err
	}
	report, err := s.Service.Report(r.Context(), query)
	if err != nil {
		return err
	}
	rows := [][]string{append(slices.Clone(report.Headers), "Currency")}
	numeric := map[int]bool{}
	for _, row := range report.Rows {
		cells := slices.Clone(row.Labels)
		for _, amount := range row.Amounts {
			numeric[len(cells)] = true
			cells = append(cells, money.Major(amount, query.Currency))
		}
		rows = append(rows, append(cells, query.Currency))
	}
	return writeCSV(w, query.Key+"-"+query.Currency, rows, numeric)
}

// search answers the global search dialog. Pages match in the browser.
func (s *Server) search(w http.ResponseWriter, r *http.Request) error {
	type result struct {
		Title string `json:"title"`
		Href  string `json:"href"`
		Meta  string `json:"meta"`
	}
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	out := []result{}
	for _, group := range navigation {
		for _, item := range group.Items {
			if len(out) < 6 && strings.Contains(strings.ToLower(item.Text+" page"), strings.ToLower(query)) {
				out = append(out, result{item.Text, item.Href, "Page"})
			}
		}
	}
	if query != "" {
		found, err := s.Service.Search(r.Context(), query, 10)
		if err != nil {
			return err
		}
		for _, item := range found {
			out = append(out, result{item.Title, recordURL(item.Kind, item.ID), item.Meta})
		}
	}
	writeJSON(w, http.StatusOK, out[:min(10, len(out))])
	return nil
}
