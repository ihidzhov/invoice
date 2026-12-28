// Package format writes money and dates for display. It reproduces the
// browser's Intl output for the locales offered in Settings, so server-rendered
// pages look the same as the original frontend.
package format

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ihidzhov/invoice/internal/money"
)

type Locale struct{ Code, Label string }

var Locales = []Locale{{"en-US", "English (US)"}, {"en-GB", "English (UK)"}, {"de-DE", "German (Germany)"}, {"fr-FR", "French (France)"}}

const (
	nbsp       = "\u00a0"
	narrowNbsp = "\u202f"
)

type style struct {
	group, decimal string
	suffix         bool
	symbols        map[string]string
	months         []string
}

var english = []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}

var styles = map[string]style{
	"en-US": {",", ".", false, map[string]string{"USD": "$", "EUR": "€", "GBP": "£", "CAD": "CA$", "AUD": "A$", "CHF": "CHF" + nbsp, "JPY": "¥"}, english},
	"en-GB": {",", ".", false, map[string]string{"USD": "US$", "EUR": "€", "GBP": "£", "CAD": "CA$", "AUD": "A$", "CHF": "CHF" + nbsp, "JPY": "JP¥"},
		[]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sept", "Oct", "Nov", "Dec"}},
	"de-DE": {".", ",", true, map[string]string{"USD": "$", "EUR": "€", "GBP": "£", "CAD": "CA$", "AUD": "AU$", "CHF": "CHF", "JPY": "¥"}, nil},
	"fr-FR": {narrowNbsp, ",", true, map[string]string{"USD": "$US", "EUR": "€", "GBP": "£GB", "CAD": "$CA", "AUD": "$AU", "CHF": "CHF", "JPY": "JPY"},
		[]string{"janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."}},
}

func ValidLocale(code string) bool { _, ok := styles[code]; return ok }

// Formatter carries the display preferences of a workspace.
type Formatter struct {
	Locale    string
	DateStyle string // mdy, dmy, medium, short or iso
}

func (f Formatter) style() style {
	if s, ok := styles[f.Locale]; ok {
		return s
	}
	return styles["en-US"]
}

// Money formats minor units with the currency symbol.
func (f Formatter) Money(amount int64, currency string) string {
	return f.write(money.Major(amount, currency), currency)
}

// Price formats a unit price, keeping digits beyond the currency precision.
func (f Formatter) Price(value money.Decimal, currency string) string {
	whole, fraction, _ := strings.Cut(value.String(), ".")
	for len(fraction) < money.Precision(currency) {
		fraction += "0"
	}
	if fraction != "" {
		whole += "." + fraction
	}
	return f.write(whole, currency)
}

func (f Formatter) write(plain, currency string) string {
	s := f.style()
	sign := ""
	if strings.HasPrefix(plain, "-") {
		sign, plain = "-", plain[1:]
	}
	whole, fraction, hasFraction := strings.Cut(plain, ".")
	var grouped strings.Builder
	for i, digit := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			grouped.WriteString(s.group)
		}
		grouped.WriteRune(digit)
	}
	number := grouped.String()
	if hasFraction {
		number += s.decimal + fraction
	}
	symbol := s.symbols[currency]
	if symbol == "" {
		symbol = currency + nbsp
	}
	if s.suffix {
		return sign + number + nbsp + strings.TrimSuffix(symbol, nbsp)
	}
	return sign + symbol + number
}

// Date formats a YYYY-MM-DD calendar date. Empty dates become a dash.
func (f Formatter) Date(value string) string {
	if value == "" {
		return "—"
	}
	date, err := time.Parse(time.DateOnly, value)
	if err != nil || f.DateStyle == "iso" {
		return value
	}
	switch f.DateStyle {
	case "mdy":
		return date.Format("01/02/2006")
	case "dmy":
		return date.Format("02/01/2006")
	}
	s := f.style()
	if f.DateStyle == "short" {
		switch f.Locale {
		case "en-GB", "fr-FR":
			return date.Format("02/01/2006")
		case "de-DE":
			return date.Format("02.01.06")
		}
		return date.Format("1/2/06")
	}
	switch f.Locale {
	case "de-DE":
		return date.Format("02.01.2006")
	case "en-GB", "fr-FR":
		return fmt.Sprintf("%d %s %d", date.Day(), s.months[date.Month()-1], date.Year())
	}
	return fmt.Sprintf("%s %d, %d", s.months[date.Month()-1], date.Day(), date.Year())
}

// Time formats a stored RFC 3339 timestamp in the business timezone.
func (f Formatter) Time(stamp string, zone *time.Location) string {
	at, err := time.Parse(time.RFC3339, stamp)
	if err != nil {
		return stamp
	}
	at = at.In(zone)
	return f.Date(at.Format(time.DateOnly)) + ", " + at.Format("15:04")
}

// Bytes formats a file size.
func Bytes(size int64) string {
	if size < 1<<20 {
		return strconv.FormatInt((size+1023)/1024, 10) + " KB"
	}
	return fmt.Sprintf("%.1f MB", float64(size)/(1<<20))
}
