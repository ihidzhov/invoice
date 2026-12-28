// Package money implements the exact arithmetic used for every authoritative
// financial calculation. No binary floating point is involved: decimal inputs
// are fixed-point integers and amounts are integers in currency minor units.
package money

import (
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"
)

// Decimal is a fixed-point number with six fractional digits. It holds
// quantities, unit prices, shipping, discounts and percentage rates.
type Decimal int64

const (
	scaleDigits = 6
	scale       = 1_000_000
	// MaxDecimal bounds inputs so that totals stay far from integer overflow.
	MaxDecimal Decimal = 1_000_000_000 * scale
	// MaxAmount bounds any calculated amount, in minor units.
	MaxAmount int64 = 100_000_000_000_000
	// Hundred is the decimal 100, the upper limit for percentages.
	Hundred Decimal = 100 * scale
)

var ErrTooLarge = errors.New("the amount is too large")

// currencies maps each supported currency to its number of minor digits.
var currencies = map[string]int{"USD": 2, "EUR": 2, "GBP": 2, "CAD": 2, "AUD": 2, "CHF": 2, "JPY": 0}

// Currencies lists the supported currencies in display order.
var Currencies = []string{"USD", "EUR", "GBP", "CAD", "AUD", "CHF", "JPY"}

func ValidCurrency(code string) bool { _, ok := currencies[code]; return ok }

// Precision returns the number of minor digits of a currency.
func Precision(code string) int {
	if digits, ok := currencies[code]; ok {
		return digits
	}
	return 2
}

func Int(n int64) Decimal { return Decimal(n * scale) }

// Parse reads a non-negative decimal such as "12.5". It rejects exponents,
// separators, more than six fractional digits and values above MaxDecimal.
func Parse(text string) (Decimal, error) {
	text = strings.TrimSpace(text)
	whole, fraction, _ := strings.Cut(text, ".")
	if whole == "" && fraction == "" {
		return 0, errors.New("enter a number")
	}
	for _, r := range whole + fraction {
		if r < '0' || r > '9' {
			return 0, errors.New("enter a positive number such as 12.50")
		}
	}
	fraction = strings.TrimRight(fraction, "0")
	if len(fraction) > scaleDigits {
		return 0, errors.New("use at most six decimal places")
	}
	whole = strings.TrimLeft(whole, "0")
	if len(whole) > 10 {
		return 0, ErrTooLarge
	}
	value, err := strconv.ParseInt(whole+fraction+strings.Repeat("0", scaleDigits-len(fraction)), 10, 64)
	if err != nil {
		return 0, errors.New("enter a number")
	}
	if Decimal(value) > MaxDecimal {
		return 0, ErrTooLarge
	}
	return Decimal(value), nil
}

// MustParse is for constants and tests.
func MustParse(text string) Decimal {
	value, err := Parse(text)
	if err != nil {
		panic(fmt.Sprintf("money: %q: %v", text, err))
	}
	return value
}

// String returns the canonical form without trailing zeros.
func (d Decimal) String() string {
	sign := ""
	if d < 0 {
		sign, d = "-", -d
	}
	text := strconv.FormatInt(int64(d)/scale, 10)
	if fraction := int64(d) % scale; fraction != 0 {
		text += "." + strings.TrimRight(fmt.Sprintf("%06d", fraction), "0")
	}
	return sign + text
}

func pow10(n int) int64 {
	result := int64(1)
	for range n {
		result *= 10
	}
	return result
}

// roundDiv divides and rounds half away from zero.
func roundDiv(numerator, denominator *big.Int) (int64, error) {
	negative := numerator.Sign() < 0
	value := new(big.Int).Abs(numerator)
	value.Mul(value, big.NewInt(2)).Add(value, denominator)
	value.Quo(value, new(big.Int).Mul(denominator, big.NewInt(2)))
	if !value.IsInt64() || value.Int64() > MaxAmount {
		return 0, ErrTooLarge
	}
	if negative {
		return -value.Int64(), nil
	}
	return value.Int64(), nil
}

func product(factors ...int64) *big.Int {
	result := big.NewInt(1)
	for _, factor := range factors {
		result.Mul(result, big.NewInt(factor))
	}
	return result
}

// ToMinor rounds a major-unit decimal half away from zero to minor units.
func ToMinor(value Decimal, currency string) (int64, error) {
	return roundDiv(product(int64(value), pow10(Precision(currency))), big.NewInt(scale))
}

// ParseMinor reads an amount that must be exactly representable in the
// currency. It is used for money that actually moved, where silent rounding
// would hide a typing mistake.
func ParseMinor(text, currency string) (int64, error) {
	value, err := Parse(text)
	if err != nil {
		return 0, err
	}
	unit := int64(scale) / pow10(Precision(currency))
	if int64(value)%unit != 0 {
		if Precision(currency) == 0 {
			return 0, fmt.Errorf("%s amounts have no decimal places", currency)
		}
		return 0, fmt.Errorf("%s amounts have at most %d decimal places", currency, Precision(currency))
	}
	return int64(value) / unit, nil
}

// Major writes minor units as a plain decimal such as "1234.50".
func Major(amount int64, currency string) string {
	digits := Precision(currency)
	sign := ""
	if amount < 0 {
		sign, amount = "-", -amount
	}
	if digits == 0 {
		return sign + strconv.FormatInt(amount, 10)
	}
	unit := pow10(digits)
	return fmt.Sprintf("%s%d.%0*d", sign, amount/unit, digits, amount%unit)
}

// Discount kinds and tax modes.
const (
	Percent   = "percent"
	Fixed     = "fixed"
	Exclusive = "exclusive"
	Inclusive = "inclusive"
)

// Line is the financial input of one document line.
type Line struct {
	Quantity, Price Decimal
	DiscountKind    string // Percent or Fixed
	Discount        Decimal
	TaxName         string  // empty for a non-taxable line
	TaxRate         Decimal // percentage
}

// Shipping is one charge for the whole document with its own tax treatment.
type Shipping struct {
	Amount  Decimal
	TaxName string
	TaxRate Decimal
}

// Order is everything that determines the totals of a document.
type Order struct {
	Currency, TaxMode string
	Lines             []Line
	Shipping          Shipping
	Exempt            bool // no tax applies, whatever the lines say
}

// LineTotals holds the rounded result of one line in minor units.
type LineTotals struct {
	Gross    int64 `json:"gross"`
	Discount int64 `json:"discount"`
	Net      int64 `json:"net"` // taxable amount, without tax
	Tax      int64 `json:"tax"`
	Total    int64 `json:"total"`
}

type TaxTotal struct {
	Name string
	Rate Decimal
	Net  int64
	Tax  int64
}

// Totals holds a complete document calculation in minor units.
type Totals struct {
	Lines                                    []LineTotals
	Taxes                                    []TaxTotal
	Subtotal, Discount, Tax, Shipping, Total int64
	ShippingTax                              int64 // part of Tax
}

// LineError identifies the line that could not be calculated.
type LineError struct {
	Index int
	Field string
	Err   error
}

func (e *LineError) Error() string { return fmt.Sprintf("Item %d: %v.", e.Index+1, e.Err) }
func (e *LineError) Unwrap() error { return e.Err }

// Calculate applies the documented order: gross, discount, tax, sum, shipping.
// Shipping is taxed like a line, with the same tax mode.
// Every line step is rounded to minor units, so the printed lines always add up
// to the printed totals.
func Calculate(order Order) (Totals, error) {
	var result Totals
	type key struct {
		name string
		rate Decimal
	}
	groups := map[key]*TaxTotal{}
	addTax := func(name string, rate Decimal, net, tax int64) {
		if order.Exempt || rate == 0 {
			return
		}
		group := groups[key{name, rate}]
		if group == nil {
			group = &TaxTotal{Name: name, Rate: rate}
			groups[key{name, rate}] = group
		}
		group.Net += net
		group.Tax += tax
	}
	for index, line := range order.Lines {
		if order.Exempt {
			line.TaxRate = 0
		}
		totals, field, err := calculateLine(order.Currency, order.TaxMode, line)
		if err != nil {
			return Totals{}, &LineError{index, field, err}
		}
		result.Lines = append(result.Lines, totals)
		result.Subtotal += totals.Gross
		result.Discount += totals.Discount
		result.Tax += totals.Tax
		result.Total += totals.Total
		if result.Subtotal > MaxAmount || result.Total > MaxAmount {
			return Totals{}, ErrTooLarge
		}
		addTax(line.TaxName, line.TaxRate, totals.Net, totals.Tax)
	}
	charge := Line{Quantity: Int(1), Price: order.Shipping.Amount, TaxRate: order.Shipping.TaxRate}
	if order.Exempt {
		charge.TaxRate = 0
	}
	shipping, _, err := calculateLine(order.Currency, order.TaxMode, charge)
	if err != nil {
		return Totals{}, err
	}
	result.Shipping, result.ShippingTax = shipping.Gross, shipping.Tax
	result.Tax += shipping.Tax
	if shipping.Gross > 0 {
		addTax(order.Shipping.TaxName, order.Shipping.TaxRate, shipping.Net, shipping.Tax)
	}
	for _, group := range groups {
		result.Taxes = append(result.Taxes, *group)
	}
	sort.Slice(result.Taxes, func(i, j int) bool {
		a, b := result.Taxes[i], result.Taxes[j]
		return a.Rate < b.Rate || (a.Rate == b.Rate && a.Name < b.Name)
	})
	if result.Total += shipping.Total; result.Total > MaxAmount {
		return Totals{}, ErrTooLarge
	}
	return result, nil
}

func calculateLine(currency, taxMode string, line Line) (LineTotals, string, error) {
	var out LineTotals
	var err error
	if line.Quantity < 0 || line.Price < 0 || line.Discount < 0 || line.TaxRate < 0 {
		return out, "quantity", errors.New("negative values are not allowed")
	}
	if line.TaxRate > Hundred {
		return out, "tax", errors.New("the tax rate must be between 0 and 100")
	}
	minorUnits := pow10(Precision(currency))
	out.Gross, err = roundDiv(product(int64(line.Quantity), int64(line.Price), minorUnits), product(scale, scale))
	if err != nil {
		return out, "price", err
	}
	switch line.DiscountKind {
	case Percent, "":
		if line.Discount > Hundred {
			return out, "discount", errors.New("a percentage discount must be between 0 and 100")
		}
		out.Discount, err = roundDiv(product(out.Gross, int64(line.Discount)), big.NewInt(int64(Hundred)))
	case Fixed:
		if out.Discount, err = ToMinor(line.Discount, currency); err == nil && out.Discount > out.Gross {
			err = errors.New("the discount is larger than the line amount")
		}
	default:
		err = errors.New("unknown discount type")
	}
	if err != nil {
		return out, "discount", err
	}
	charged := out.Gross - out.Discount
	rate := int64(line.TaxRate)
	switch taxMode {
	case Inclusive:
		out.Tax, err = roundDiv(product(charged, rate), big.NewInt(int64(Hundred)+rate))
		out.Net, out.Total = charged-out.Tax, charged
	case Exclusive:
		out.Tax, err = roundDiv(product(charged, rate), big.NewInt(int64(Hundred)))
		out.Net, out.Total = charged, charged+out.Tax
	default:
		err = errors.New("unknown tax mode")
	}
	return out, "tax", err
}

// Prorate scales a decimal by part/whole, rounding half up. It is used to
// carry a fixed discount over to a partial credit.
func Prorate(value, part, whole Decimal) Decimal {
	if whole <= 0 {
		return 0
	}
	n := product(int64(value), int64(part), 2)
	n.Add(n, big.NewInt(int64(whole)))
	return Decimal(n.Quo(n, big.NewInt(2*int64(whole))).Int64())
}
