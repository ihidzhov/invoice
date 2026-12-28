package format

import (
	"testing"

	"github.com/ihidzhov/invoice/internal/money"
)

// Expected values were taken from Intl.NumberFormat and Intl.DateTimeFormat.
func TestMoneyMatchesIntl(t *testing.T) {
	for _, c := range []struct{ locale, currency, negative, small string }{
		{"en-US", "USD", "-$1,234,567.50", "$9.50"},
		{"en-US", "CHF", "-CHF\u00a01,234,567.50", "CHF\u00a09.50"},
		{"en-GB", "USD", "-US$1,234,567.50", "US$9.50"},
		{"de-DE", "EUR", "-1.234.567,50\u00a0€", "9,50\u00a0€"},
		{"de-DE", "CHF", "-1.234.567,50\u00a0CHF", "9,50\u00a0CHF"},
		{"fr-FR", "USD", "-1\u202f234\u202f567,50\u00a0$US", "9,50\u00a0$US"},
	} {
		f := Formatter{Locale: c.locale}
		if got := f.Money(-123456750, c.currency); got != c.negative {
			t.Errorf("%s %s: got %q, want %q", c.locale, c.currency, got, c.negative)
		}
		if got := f.Money(950, c.currency); got != c.small {
			t.Errorf("%s %s: got %q, want %q", c.locale, c.currency, got, c.small)
		}
	}
	if got := (Formatter{Locale: "en-US"}).Money(1234568, "JPY"); got != "¥1,234,568" {
		t.Errorf("JPY: %q", got)
	}
}

func TestPriceKeepsPrecision(t *testing.T) {
	f := Formatter{Locale: "en-US"}
	for in, want := range map[string]string{"0.0035": "$0.0035", "12": "$12.00", "1234.5": "$1,234.50"} {
		if got := f.Price(money.MustParse(in), "USD"); got != want {
			t.Errorf("Price(%s) = %q, want %q", in, got, want)
		}
	}
}

func TestDateMatchesIntl(t *testing.T) {
	for _, c := range []struct{ locale, medium, short string }{
		{"en-US", "Sep 5, 2026", "9/5/26"}, {"en-GB", "5 Sept 2026", "05/09/2026"},
		{"de-DE", "05.09.2026", "05.09.26"}, {"fr-FR", "5 sept. 2026", "05/09/2026"},
	} {
		if got := (Formatter{c.locale, "medium"}).Date("2026-09-05"); got != c.medium {
			t.Errorf("%s medium: %q", c.locale, got)
		}
		if got := (Formatter{c.locale, "short"}).Date("2026-09-05"); got != c.short {
			t.Errorf("%s short: %q", c.locale, got)
		}
	}
	if got := (Formatter{"en-US", "iso"}).Date("2026-09-05"); got != "2026-09-05" {
		t.Errorf("iso: %q", got)
	}
}
