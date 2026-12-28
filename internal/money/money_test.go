package money

import (
	"errors"
	"testing"
)

func TestParse(t *testing.T) {
	for in, want := range map[string]string{"0": "0", "12.50": "12.5", ".5": "0.5", "007": "7", "0.000001": "0.000001", "1000000000": "1000000000", "3.": "3"} {
		got, err := Parse(in)
		if err != nil || got.String() != want {
			t.Errorf("Parse(%q) = %s, %v; want %s", in, got, err, want)
		}
	}
	for _, in := range []string{"", ".", "-1", "1e3", "1,5", "abc", "0.0000001", "1000000000.1", "99999999999999999999", "NaN", "+1", "1.2.3"} {
		if got, err := Parse(in); err == nil {
			t.Errorf("Parse(%q) = %s, want an error", in, got)
		}
	}
}

func TestParseMinorRejectsHiddenRounding(t *testing.T) {
	if got, err := ParseMinor("10.05", "USD"); err != nil || got != 1005 {
		t.Fatalf("got %d, %v", got, err)
	}
	if got, err := ParseMinor("500", "JPY"); err != nil || got != 500 {
		t.Fatalf("got %d, %v", got, err)
	}
	for _, c := range [][2]string{{"10.005", "USD"}, {"1.5", "JPY"}} {
		if _, err := ParseMinor(c[0], c[1]); err == nil {
			t.Errorf("%v accepted", c)
		}
	}
}

func TestMajor(t *testing.T) {
	for _, c := range []struct {
		amount   int64
		currency string
		want     string
	}{{123450, "USD", "1234.50"}, {5, "EUR", "0.05"}, {-5, "EUR", "-0.05"}, {1234, "JPY", "1234"}} {
		if got := Major(c.amount, c.currency); got != c.want {
			t.Errorf("Major(%d, %s) = %s, want %s", c.amount, c.currency, got, c.want)
		}
	}
}

func d(text string) Decimal { return MustParse(text) }

func TestCalculateLine(t *testing.T) {
	cases := []struct {
		name, currency, mode string
		line                 Line
		want                 LineTotals
	}{
		{"exclusive", "USD", Exclusive, Line{Quantity: d("2"), Price: d("100"), TaxRate: d("20")}, LineTotals{20000, 0, 20000, 4000, 24000}},
		{"inclusive extracts tax", "EUR", Inclusive, Line{Quantity: d("1"), Price: d("120"), TaxRate: d("20")}, LineTotals{12000, 0, 10000, 2000, 12000}},
		// 1.005 is below the half cent in binary floating point.
		{"half cent rounds up", "USD", Exclusive, Line{Quantity: d("1"), Price: d("1.005")}, LineTotals{101, 0, 101, 0, 101}},
		{"fractional quantity", "USD", Exclusive, Line{Quantity: d("0.3333"), Price: d("3")}, LineTotals{100, 0, 100, 0, 100}},
		{"high precision price", "USD", Exclusive, Line{Quantity: d("12345"), Price: d("0.000123")}, LineTotals{152, 0, 152, 0, 152}},
		{"percentage discount before tax", "USD", Exclusive, Line{Quantity: d("3"), Price: d("33.33"), Discount: d("12.5"), TaxRate: d("8.25")}, LineTotals{9999, 1250, 8749, 722, 9471}},
		{"fixed discount", "USD", Exclusive, Line{Quantity: d("2"), Price: d("50"), DiscountKind: Fixed, Discount: d("15.50"), TaxRate: d("10")}, LineTotals{10000, 1550, 8450, 845, 9295}},
		{"full discount", "USD", Inclusive, Line{Quantity: d("1"), Price: d("9.99"), Discount: d("100"), TaxRate: d("20")}, LineTotals{999, 999, 0, 0, 0}},
		{"zero-decimal currency", "JPY", Exclusive, Line{Quantity: d("3"), Price: d("33.5"), TaxRate: d("10")}, LineTotals{101, 0, 101, 10, 111}},
		{"inclusive rounding", "EUR", Inclusive, Line{Quantity: d("1"), Price: d("0.05"), TaxRate: d("20")}, LineTotals{5, 0, 4, 1, 5}},
	}
	for _, c := range cases {
		got, err := Calculate(Order{Currency: c.currency, TaxMode: c.mode, Lines: []Line{c.line}})
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
		} else if got.Lines[0] != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got.Lines[0], c.want)
		}
	}
}

func TestCalculateDocument(t *testing.T) {
	got, err := Calculate(Order{Currency: "USD", TaxMode: Exclusive, Shipping: Shipping{Amount: d("4.99")}, Lines: []Line{
		{Quantity: d("1"), Price: d("10"), TaxRate: d("20")},
		{Quantity: d("1"), Price: d("10"), TaxRate: d("5")},
		{Quantity: d("2"), Price: d("10"), TaxRate: d("20"), Discount: d("10")},
		{Quantity: d("1"), Price: d("7")},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Subtotal != 4700 || got.Discount != 200 || got.Tax != 610 || got.Shipping != 499 || got.Total != 5609 {
		t.Errorf("unexpected totals %+v", got)
	}
	want := []TaxTotal{{"", d("5"), 1000, 50}, {"", d("20"), 2800, 560}}
	if len(got.Taxes) != 2 || got.Taxes[0] != want[0] || got.Taxes[1] != want[1] {
		t.Errorf("taxes %+v, want %+v", got.Taxes, want)
	}
}

// Whatever the inputs, printed lines must add up to the printed totals.
func TestLinesAlwaysReconcile(t *testing.T) {
	for _, mode := range []string{Exclusive, Inclusive} {
		var lines []Line
		for i := int64(1); i <= 200; i++ {
			lines = append(lines, Line{Quantity: Decimal(i * 333_333), Price: Decimal(i * 7_777_777), Discount: Decimal(i * 123_456), TaxRate: Decimal((i % 5) * 4_375_000)})
		}
		got, err := Calculate(Order{Currency: "USD", TaxMode: mode, Lines: lines, Shipping: Shipping{d("3.335"), "Sales Tax", d("8.25")}})
		if err != nil {
			t.Fatal(err)
		}
		var sum, tax, byRate int64
		for _, line := range got.Lines {
			if line.Net+line.Tax != line.Total {
				t.Fatalf("%s: line does not reconcile %+v", mode, line)
			}
			sum, tax = sum+line.Total, tax+line.Tax
		}
		for _, group := range got.Taxes {
			byRate += group.Tax
		}
		shipping := got.Shipping
		if tax += got.ShippingTax; mode == Exclusive {
			shipping += got.ShippingTax
		}
		if sum+shipping != got.Total || tax != got.Tax || byRate != got.Tax {
			t.Errorf("%s: totals do not reconcile", mode)
		}
	}
}

func TestCalculateRejects(t *testing.T) {
	for name, line := range map[string]Line{
		"discount above 100%":       {Quantity: d("1"), Price: d("1"), Discount: d("101")},
		"fixed discount above line": {Quantity: d("1"), Price: d("1"), DiscountKind: Fixed, Discount: d("1.01")},
		"tax above 100%":            {Quantity: d("1"), Price: d("1"), TaxRate: d("100.1")},
		"overflow":                  {Quantity: MaxDecimal, Price: MaxDecimal},
		"unknown discount kind":     {Quantity: d("1"), Price: d("1"), DiscountKind: "other"},
	} {
		_, err := Calculate(Order{Currency: "USD", TaxMode: Exclusive, Lines: []Line{line}})
		var lineError *LineError
		if !errors.As(err, &lineError) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestProrate(t *testing.T) {
	if got := Prorate(d("10"), d("1"), d("3")); got.String() != "3.333333" {
		t.Errorf("got %s", got)
	}
}

func TestNamedTaxesShippingAndExemption(t *testing.T) {
	order := Order{Currency: "USD", TaxMode: Exclusive, Shipping: Shipping{d("10"), "Sales Tax", d("8.25")}, Lines: []Line{
		{Quantity: d("1"), Price: d("100"), TaxName: "Sales Tax", TaxRate: d("8.25")},
		{Quantity: d("1"), Price: d("50"), TaxName: "City Tax", TaxRate: d("8.25")},
		{Quantity: d("1"), Price: d("20")},
	}}
	got, err := Calculate(order)
	if err != nil {
		t.Fatal(err)
	}
	// 0.825 of shipping tax rounds to 83 cents.
	want := []TaxTotal{{"City Tax", d("8.25"), 5000, 413}, {"Sales Tax", d("8.25"), 11000, 908}}
	if len(got.Taxes) != 2 || got.Taxes[0] != want[0] || got.Taxes[1] != want[1] {
		t.Errorf("taxes %+v, want %+v", got.Taxes, want)
	}
	if got.Tax != 1321 || got.ShippingTax != 83 || got.Shipping != 1000 || got.Total != 19321 {
		t.Errorf("totals %+v", got)
	}
	order.TaxMode = Inclusive
	if got, _ = Calculate(order); got.Total != 18000 || got.ShippingTax != 76 {
		t.Errorf("inclusive totals %+v", got)
	}
	order.TaxMode, order.Exempt = Exclusive, true
	if got, _ = Calculate(order); got.Tax != 0 || got.Total != 18000 || len(got.Taxes) != 0 {
		t.Errorf("exempt totals %+v", got)
	}
}
