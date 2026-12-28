package core

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/ihidzhov/invoice/internal/money"
)

// Verify recalculates every document and checks relations between amounts. It
// guards restore and import against damaged or edited files.
func Verify(ctx context.Context, db *sql.DB) error {
	var owners int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM owners").Scan(&owners); err != nil {
		return err
	}
	if owners != 1 {
		return fmt.Errorf("expected one workspace, found %d", owners)
	}
	for _, kind := range []Kind{Invoices, Quotes, Credits} {
		if err := verifyTotals(ctx, db, kind); err != nil {
			return err
		}
	}
	for _, check := range []struct{ problem, query string }{
		{"payments exceed the invoice total", "SELECT i.number FROM invoices i JOIN invoice_balances b USING (id) WHERE b.paid > i.total"},
		{"credits exceed the invoice total", "SELECT i.number FROM invoices i JOIN invoice_balances b USING (id) WHERE b.credited > i.total"},
		{"a payment does not match its invoice", "SELECT i.number FROM payments p JOIN invoices i ON i.id = p.invoice_id WHERE p.currency <> i.currency OR p.client_id <> i.client_id OR i.state = 'draft' OR (i.state = 'void' AND p.reversed_at = '')"},
		{"a credit note does not match its invoice", "SELECT i.number FROM credit_notes c JOIN invoices i ON i.id = c.invoice_id WHERE c.currency <> i.currency OR c.client_id <> i.client_id OR (c.state = 'issued' AND i.state NOT IN ('issued','sent'))"},
		{"a receipt does not match its payment", "SELECT r.number FROM receipts r JOIN payments p ON p.id = r.payment_id WHERE r.amount <> p.amount OR r.currency <> p.currency OR r.invoice_id <> p.invoice_id"},
	} {
		var number string
		switch err := db.QueryRowContext(ctx, check.query+" LIMIT 1").Scan(&number); err {
		case sql.ErrNoRows:
		case nil:
			return fmt.Errorf("%s (%s)", check.problem, number)
		default:
			return err
		}
	}
	return nil
}

func verifyTotals(ctx context.Context, db *sql.DB, kind Kind) error {
	type stored struct {
		id, number, currency, mode string
		shipping                   money.Shipping
		exempt                     bool
		subtotal, tax, total       int64
		shippingTax                int64
	}
	rows, err := db.QueryContext(ctx, "SELECT id, number, currency, tax_mode, shipping_micro, shipping_tax_name, shipping_tax_micro, shipping_tax, tax_exempt, subtotal, tax, total FROM "+kind.table())
	documents, err := collect(rows, err, func(r *sql.Rows) (d stored, err error) {
		err = r.Scan(&d.id, &d.number, &d.currency, &d.mode, &d.shipping.Amount, &d.shipping.TaxName, &d.shipping.TaxRate, &d.shippingTax, &d.exempt, &d.subtotal, &d.tax, &d.total)
		return d, err
	})
	if err != nil {
		return err
	}
	for _, d := range documents {
		if !money.ValidCurrency(d.currency) {
			return fmt.Errorf("%s %s uses the unsupported currency %q", kind.Noun(), d.number, d.currency)
		}
		type line struct {
			money.Line
			totals money.LineTotals
		}
		rows, err := db.QueryContext(ctx, `SELECT quantity_micro, price_micro, discount_kind, discount_micro, tax_name, tax_micro, gross, discount, net, tax, total FROM `+kind.items()+` WHERE document_id = ? ORDER BY position`, d.id)
		items, err := collect(rows, err, func(r *sql.Rows) (l line, err error) {
			err = r.Scan(&l.Quantity, &l.Price, &l.DiscountKind, &l.Discount, &l.TaxName, &l.TaxRate, &l.totals.Gross, &l.totals.Discount, &l.totals.Net, &l.totals.Tax, &l.totals.Total)
			return l, err
		})
		if err != nil {
			return err
		}
		lines := make([]money.Line, len(items))
		for i, item := range items {
			lines[i] = item.Line
		}
		totals, err := money.Calculate(money.Order{Currency: d.currency, TaxMode: d.mode, Lines: lines, Shipping: d.shipping, Exempt: d.exempt})
		if err != nil || totals.Total != d.total || totals.Subtotal != d.subtotal || totals.Tax != d.tax || totals.ShippingTax != d.shippingTax || len(items) == 0 {
			return fmt.Errorf("the totals of %s %s do not match its line items", kind.Noun(), d.number)
		}
		for i, item := range items {
			if totals.Lines[i] != item.totals {
				return fmt.Errorf("line %d of %s %s does not match its totals", i+1, kind.Noun(), d.number)
			}
		}
	}
	return nil
}
