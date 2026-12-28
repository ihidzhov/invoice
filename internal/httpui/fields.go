package httpui

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/ihidzhov/invoice/internal/core"
	"github.com/ihidzhov/invoice/internal/money"
)

// Fields that several forms share: addresses, taxes and payment terms.

func addressFields(prefix, label string, a core.Address) []Field {
	domestic := a.Country == core.UnitedStates
	options := []Option{{"", "Choose a state"}}
	for _, state := range core.States {
		options = append(options, Option{state[0], state[1]})
	}
	state, zip := "State / Province / Region", "Postal code"
	if domestic {
		state, zip = "State", "ZIP Code"
	}
	if label != "" {
		label += " "
	}
	name := func(text string) string {
		if label == "" {
			return text
		}
		return label + strings.ToLower(text[:1]) + text[1:]
	}
	return []Field{
		textField(prefix+"line1", name("Address line 1"), a.Line1), textField(prefix+"line2", name("Address line 2"), a.Line2), textField(prefix+"city", "City", a.City),
		{Name: prefix + "state", ID: prefix + "state", Label: state, Type: "state", Value: a.State, Options: options, Checked: domestic},
		attrs(textField(prefix+"postalCode", zip, a.PostalCode), "maxlength", "20"),
		attrs(textField(prefix+"country", "Country", a.Country), "list", "countries", "data-country", "", "autocomplete", "off"),
	}
}

func isDomestic(country string) bool {
	switch strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(country), ".", "")) {
	case "US", "USA", "UNITED STATES", "UNITED STATES OF AMERICA":
		return true
	}
	return false
}

func readAddress(r *http.Request, prefix string) core.Address {
	v := func(name string) string { return r.PostFormValue(prefix + name) }
	return core.Address{Line1: v("line1"), Line2: v("line2"), City: v("city"), State: v("state"), PostalCode: v("postalCode"), Country: v("country")}
}

// resubmit puts submitted values back into a form that needs corrections.
func resubmit(r *http.Request, fields []Field) {
	for i := range fields {
		field := &fields[i]
		values, sent := r.PostForm[field.Name]
		switch {
		case field.Type == "checkbox":
			field.Checked = sent
		case sent:
			field.Value = values[0]
		}
		if field.Type == "state" {
			field.Checked = isDomestic(r.PostFormValue(strings.TrimSuffix(field.Name, "state") + "country"))
		}
	}
}

// taxOptions lists the configured rates, the current one if it is not among
// them, and a custom rate.
func taxOptions(settings core.Settings, name, rate string, custom bool) (string, []Option) {
	selected := ""
	if name != "" {
		selected = settings.TaxLabel + "|"
		if parsed, err := money.Parse(rate); err == nil {
			selected = core.TaxChoice(name, parsed)
		}
	}
	options, found := []Option{{"", "Non-taxable"}}, selected == ""
	for _, tax := range settings.Taxes {
		option := Option{core.TaxChoice(tax.Name, tax.Rate), tax.Name + " " + tax.Rate.String() + "%"}
		options, found = append(options, option), found || option.Value == selected
	}
	if label, percent := core.SplitTax(selected); !found && percent != "" {
		options = append(options, Option{selected, label + " " + percent + "%"})
	}
	if custom {
		options = append(options, Option{settings.TaxLabel + "|", "Custom rate"})
	}
	return selected, options
}

// readTax combines the tax choice with the rate field, which counts for
// custom rates only.
func readTax(choice, rate string) (string, string) {
	name, chosen := core.SplitTax(choice)
	if chosen != "" {
		rate = chosen
	}
	return name, rate
}

func termsFields(label string, days int) []Field {
	selected, options := "custom", []Option{}
	for _, preset := range core.TermPresets {
		if preset == days {
			selected = strconv.Itoa(days)
		}
		options = append(options, Option{strconv.Itoa(preset), core.TermsLabel(preset)})
	}
	return []Field{selectField("termsPreset", label, selected, append(options, Option{"custom", "Custom"})...),
		numberField("terms", "Custom terms (days)", strconv.Itoa(days), "max", "365", "step", "1")}
}

// readTerms returns -1, which no form accepts, for anything but a number.
func readTerms(r *http.Request) int {
	value := r.PostFormValue("termsPreset")
	if value == "" || value == "custom" {
		value = r.PostFormValue("terms")
	}
	days, err := strconv.Atoi(value)
	if err != nil {
		return -1
	}
	return days
}
