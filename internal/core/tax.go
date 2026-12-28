package core

import (
	"strconv"
	"strings"

	"github.com/ihidzhov/invoice/internal/money"
)

// TaxChoice joins a tax name and rate into one form value, such as
// "Sales Tax|8.25". An empty value means non-taxable.
func TaxChoice(name string, rate money.Decimal) string {
	if name == "" {
		return ""
	}
	return name + "|" + rate.String()
}

// SplitTax separates a form value into its name and rate.
func SplitTax(choice string) (name, rate string) {
	if index := strings.LastIndex(choice, "|"); index >= 0 {
		return strings.TrimSpace(choice[:index]), strings.TrimSpace(choice[index+1:])
	}
	return strings.TrimSpace(choice), ""
}

// tax validates a name and rate. A rate without a name uses the general tax
// label of the business; neither means non-taxable.
func (e *ValidationError) tax(field, label, name, rate, general string) (string, money.Decimal) {
	parsed := e.percent(field, label, orZero(rate))
	name = strings.ReplaceAll(e.line(field, label+" name", name, 60, false), "|", " ")
	if name == "" && parsed > 0 {
		name = general
	}
	return name, parsed
}

// TermPresets are the usual payment terms in days.
var TermPresets = []int{0, 7, 10, 15, 30, 45, 60, 90}

func TermsLabel(days int) string {
	if days == 0 {
		return "Due on Receipt"
	}
	return "Net " + strconv.Itoa(days)
}
