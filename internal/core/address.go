package core

import (
	"encoding/json"
	"regexp"
	"strings"
)

const UnitedStates = "United States"

// Address is a postal address in any country. State and PostalCode hold the
// local equivalents outside the United States.
type Address struct {
	Line1      string `json:"line1"`
	Line2      string `json:"line2"`
	City       string `json:"city"`
	State      string `json:"state"`
	PostalCode string `json:"postalCode"`
	Country    string `json:"country"`
}

// UnmarshalJSON also reads the free text stored by documents that were issued
// before addresses had separate fields.
func (a *Address) UnmarshalJSON(body []byte) error {
	var text string
	if json.Unmarshal(body, &text) == nil {
		*a = Address{Line1: text}
		return nil
	}
	type plain Address
	return json.Unmarshal(body, (*plain)(a))
}

// States lists the states, the federal district and the territories with their
// postal codes.
var States = [][2]string{{"AL", "Alabama"}, {"AK", "Alaska"}, {"AZ", "Arizona"}, {"AR", "Arkansas"}, {"CA", "California"}, {"CO", "Colorado"}, {"CT", "Connecticut"}, {"DE", "Delaware"},
	{"DC", "District of Columbia"}, {"FL", "Florida"}, {"GA", "Georgia"}, {"HI", "Hawaii"}, {"ID", "Idaho"}, {"IL", "Illinois"}, {"IN", "Indiana"}, {"IA", "Iowa"}, {"KS", "Kansas"},
	{"KY", "Kentucky"}, {"LA", "Louisiana"}, {"ME", "Maine"}, {"MD", "Maryland"}, {"MA", "Massachusetts"}, {"MI", "Michigan"}, {"MN", "Minnesota"}, {"MS", "Mississippi"}, {"MO", "Missouri"},
	{"MT", "Montana"}, {"NE", "Nebraska"}, {"NV", "Nevada"}, {"NH", "New Hampshire"}, {"NJ", "New Jersey"}, {"NM", "New Mexico"}, {"NY", "New York"}, {"NC", "North Carolina"},
	{"ND", "North Dakota"}, {"OH", "Ohio"}, {"OK", "Oklahoma"}, {"OR", "Oregon"}, {"PA", "Pennsylvania"}, {"RI", "Rhode Island"}, {"SC", "South Carolina"}, {"SD", "South Dakota"},
	{"TN", "Tennessee"}, {"TX", "Texas"}, {"UT", "Utah"}, {"VT", "Vermont"}, {"VA", "Virginia"}, {"WA", "Washington"}, {"WV", "West Virginia"}, {"WI", "Wisconsin"}, {"WY", "Wyoming"},
	{"AS", "American Samoa"}, {"GU", "Guam"}, {"MP", "Northern Mariana Islands"}, {"PR", "Puerto Rico"}, {"VI", "U.S. Virgin Islands"}}

func stateCode(value string) (string, bool) {
	for _, state := range States {
		if strings.EqualFold(value, state[0]) || strings.EqualFold(value, state[1]) {
			return state[0], true
		}
	}
	return value, false
}

var zipCode = regexp.MustCompile(`^\d{5}(-\d{4})?$`)

func normalCountry(value string) string {
	switch strings.ToUpper(strings.ReplaceAll(value, ".", "")) {
	case "US", "USA", "UNITED STATES", "UNITED STATES OF AMERICA":
		return UnitedStates
	}
	return value
}

// Empty reports whether nothing but the country is known.
func (a Address) Empty() bool { return a.Line1+a.Line2+a.City+a.State+a.PostalCode == "" }

// address validates US formats for US addresses and accepts any other format
// elsewhere. Field names get the given prefix.
func (e *ValidationError) address(prefix string, a Address) Address {
	a.Line1 = e.line(prefix+"line1", "Address line 1", a.Line1, 300, false)
	a.Line2 = e.line(prefix+"line2", "Address line 2", a.Line2, 300, false)
	a.City = e.line(prefix+"city", "City", a.City, 100, false)
	a.State = e.line(prefix+"state", "State", a.State, 100, false)
	a.PostalCode = e.line(prefix+"postalCode", "ZIP or postal code", a.PostalCode, 20, false)
	a.Country = normalCountry(e.line(prefix+"country", "Country", a.Country, 100, false))
	if a.Country == UnitedStates {
		var known bool
		if a.State, known = stateCode(a.State); a.State != "" && !known {
			e.add(prefix+"state", "Choose a US state or territory.")
		}
		if a.PostalCode != "" && !zipCode.MatchString(a.PostalCode) {
			e.add(prefix+"postalCode", "Enter a ZIP Code such as 78701 or 78701-1234.")
		}
	}
	return a
}

// Lines formats the address for a document. The country is left out when both
// parties are in the same one.
func (a Address) Lines(domestic string) []string {
	join := func(separator string, parts ...string) string {
		var present []string
		for _, part := range parts {
			if part != "" {
				present = append(present, part)
			}
		}
		return strings.Join(present, separator)
	}
	lines := []string{a.Line1, a.Line2}
	switch a.Country {
	case UnitedStates, "Canada", "Australia", "":
		lines = append(lines, join(", ", a.City, join(" ", a.State, a.PostalCode)))
	case "United Kingdom", "Ireland":
		lines = append(lines, a.City, a.State, a.PostalCode)
	default:
		lines = append(lines, join(" ", a.PostalCode, a.City), a.State)
	}
	if a.Country != domestic {
		lines = append(lines, a.Country)
	}
	var out []string
	for _, line := range lines {
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

var socialSecurityNumber = regexp.MustCompile(`^\d{3}[- ]\d{2}[- ]\d{4}$`)

// identifier accepts a business identifier. A value in the format of a Social
// Security Number is refused, because it must never reach a document.
func (e *ValidationError) identifier(field, label, value string) string {
	value = e.line(field, label, value, 60, false)
	if socialSecurityNumber.MatchString(value) {
		e.add(field, "This looks like a Social Security Number. Do not enter one here; use an EIN or leave the field empty.")
		return ""
	}
	return value
}

// Countries are suggestions; any other name can be entered.
var Countries = strings.Split("United States|Afghanistan|Albania|Algeria|Andorra|Angola|Antigua and Barbuda|Argentina|Armenia|Australia|Austria|Azerbaijan|Bahamas|Bahrain|Bangladesh|Barbados|Belarus|Belgium|Belize|Benin|Bhutan|Bolivia|Bosnia and Herzegovina|Botswana|Brazil|Brunei|Bulgaria|Burkina Faso|Burundi|Cambodia|Cameroon|Canada|Cape Verde|Central African Republic|Chad|Chile|China|Colombia|Comoros|Congo|Costa Rica|Croatia|Cuba|Cyprus|Czechia|Democratic Republic of the Congo|Denmark|Djibouti|Dominica|Dominican Republic|Ecuador|Egypt|El Salvador|Equatorial Guinea|Eritrea|Estonia|Eswatini|Ethiopia|Fiji|Finland|France|Gabon|Gambia|Georgia|Germany|Ghana|Greece|Grenada|Guatemala|Guinea|Guinea-Bissau|Guyana|Haiti|Honduras|Hong Kong|Hungary|Iceland|India|Indonesia|Iran|Iraq|Ireland|Israel|Italy|Ivory Coast|Jamaica|Japan|Jordan|Kazakhstan|Kenya|Kiribati|Kosovo|Kuwait|Kyrgyzstan|Laos|Latvia|Lebanon|Lesotho|Liberia|Libya|Liechtenstein|Lithuania|Luxembourg|Macau|Madagascar|Malawi|Malaysia|Maldives|Mali|Malta|Marshall Islands|Mauritania|Mauritius|Mexico|Micronesia|Moldova|Monaco|Mongolia|Montenegro|Morocco|Mozambique|Myanmar|Namibia|Nauru|Nepal|Netherlands|New Zealand|Nicaragua|Niger|Nigeria|North Korea|North Macedonia|Norway|Oman|Pakistan|Palau|Palestine|Panama|Papua New Guinea|Paraguay|Peru|Philippines|Poland|Portugal|Qatar|Romania|Russia|Rwanda|Saint Kitts and Nevis|Saint Lucia|Saint Vincent and the Grenadines|Samoa|San Marino|Sao Tome and Principe|Saudi Arabia|Senegal|Serbia|Seychelles|Sierra Leone|Singapore|Slovakia|Slovenia|Solomon Islands|Somalia|South Africa|South Korea|South Sudan|Spain|Sri Lanka|Sudan|Suriname|Sweden|Switzerland|Syria|Taiwan|Tajikistan|Tanzania|Thailand|Timor-Leste|Togo|Tonga|Trinidad and Tobago|Tunisia|Turkey|Turkmenistan|Tuvalu|Uganda|Ukraine|United Arab Emirates|United Kingdom|Uruguay|Uzbekistan|Vanuatu|Vatican City|Venezuela|Vietnam|Yemen|Zambia|Zimbabwe", "|")
