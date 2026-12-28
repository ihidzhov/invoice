package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"

	"github.com/ihidzhov/invoice/internal/auth"
	"github.com/ihidzhov/invoice/internal/money"
)

// Payment records money received for one invoice.
type Payment struct {
	ID, InvoiceID, InvoiceNumber, ClientID, Client, Currency string
	Amount                                                   int64
	Date, Method, Reference, Notes, ReversedAt, Reason       string
	ReceiptID                                                string
}

// Label identifies a payment that has no reference.
func (p Payment) Label() string {
	if p.Reference != "" {
		return p.Reference
	}
	return "Payment " + p.Date
}

type PaymentInput struct{ InvoiceID, Amount, Method, Date, Reference, Notes string }

const paymentSelect = `SELECT p.id, p.invoice_id, (SELECT number FROM invoices WHERE id = p.invoice_id) AS invoice, p.client_id,
	(SELECT coalesce(nullif(company, ''), name) FROM clients WHERE id = p.client_id) AS client, p.currency, p.amount, p.paid_on AS date, p.method, p.reference, p.notes,
	p.reversed_at, p.reversal_reason, coalesce((SELECT id FROM receipts WHERE payment_id = p.id AND state = 'issued'), '') AS receipt_id, p.created_at
	FROM payments p WHERE p.owner_id = ?`

func scanPayment(r interface{ Scan(...any) error }) (p Payment, err error) {
	var created string
	err = r.Scan(&p.ID, &p.InvoiceID, &p.InvoiceNumber, &p.ClientID, &p.Client, &p.Currency, &p.Amount, &p.Date, &p.Method, &p.Reference, &p.Notes,
		&p.ReversedAt, &p.Reason, &p.ReceiptID, &created)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return p, err
}

func (s *Service) Payment(ctx context.Context, id string) (Payment, error) {
	actor, err := auth.Authorize(ctx, auth.Read)
	if err != nil {
		return Payment{}, err
	}
	return scanPayment(s.db.QueryRowContext(ctx, paymentSelect+" AND p.id = ?", actor.OwnerID, id))
}

// Payments lists payments. State "recorded" leaves out reversed ones, Kind
// "receiptable" selects payments that can still get a receipt.
func (s *Service) Payments(ctx context.Context, f Filter) (List[Payment], error) {
	actor, err := auth.Authorize(ctx, auth.Read)
	if err != nil {
		return List[Payment]{}, err
	}
	l := listQuery{base: paymentSelect, args: []any{actor.OwnerID}, tie: "created_at DESC, id", sorts: map[string]string{
		"reference": "fi_lower(reference)", "invoice": "invoice", "client": "fi_lower(client)", "date": "date", "method": "fi_lower(method)", "amount": "amount", "currency": "currency", "status": "reversed_at"}}
	l.common(f, "reference", "invoice", "client", "method", "currency")
	l.dates(f, "date")
	if f.Method != "" {
		l.and("method = ?", f.Method)
	}
	if f.ClientID != "" {
		l.and("client_id = ?", f.ClientID)
	}
	if f.State == "recorded" || f.Kind == "receiptable" {
		l.and("reversed_at = ''")
	}
	if f.State == "reversed" {
		l.and("reversed_at <> ''")
	}
	if f.Kind == "receiptable" {
		l.and("receipt_id = ''")
	}
	return runList(ctx, s.db, l, f, func(r *sql.Rows) (Payment, error) { return scanPayment(r) })
}

// InvoicePayments returns the payment history of one invoice.
func (s *Service) InvoicePayments(ctx context.Context, invoiceID string) ([]Payment, error) {
	actor, err := auth.Authorize(ctx, auth.Read)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, paymentSelect+" AND p.invoice_id = ? ORDER BY p.paid_on, p.created_at", actor.OwnerID, invoiceID)
	return collect(rows, err, func(r *sql.Rows) (Payment, error) { return scanPayment(r) })
}

// PaymentMethodsUsed lists every method that appears on a payment, including
// methods later removed from Settings.
func (s *Service) PaymentMethodsUsed(ctx context.Context) ([]string, error) {
	actor, err := auth.Authorize(ctx, auth.Read)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, "SELECT DISTINCT method FROM payments WHERE owner_id = ? ORDER BY method", actor.OwnerID)
	return collect(rows, err, func(r *sql.Rows) (v string, err error) { err = r.Scan(&v); return })
}

// RecordPayment records money already received. It never moves money.
func (s *Service) RecordPayment(ctx context.Context, in PaymentInput) (string, error) {
	id := newID()
	err := s.write(ctx, auth.WritePayments, func(t *tx) error {
		settings, err := loadSettings(t.ctx, t, t.owner)
		if err != nil {
			return err
		}
		today := settings.today(t.now)
		invoice, err := loadDocument(t.ctx, t, t.owner, Invoices, in.InvoiceID, today)
		if errors.Is(err, ErrNotFound) || err == nil && !invoice.Posted() {
			return invalid("invoiceId", "Choose a currently issued invoice.")
		} else if err != nil {
			return err
		}
		e := &ValidationError{}
		amount, err := money.ParseMinor(in.Amount, invoice.Currency)
		if err != nil {
			e.add("amount", "Amount received: %v.", err)
		} else if amount <= 0 || amount > invoice.Balance {
			e.add("amount", "Enter a positive amount at or below the open balance of %s %s.", invoice.Currency, money.Major(invoice.Balance, invoice.Currency))
		}
		date := e.date("date", "Payment date", in.Date)
		if validDate(date) && (date < invoice.Date || date > today) {
			e.add("date", "Choose a payment date between the invoice date and today.")
		}
		if !slices.Contains(settings.Methods, in.Method) {
			e.add("method", "Choose a payment method.")
		}
		reference := e.line("reference", "Payment reference", in.Reference, 100, false)
		notes := e.text("notes", "Notes", in.Notes, 5000, false)
		if err := e.err(); err != nil {
			return err
		}
		if err := t.exec(`INSERT INTO payments (id, owner_id, invoice_id, client_id, currency, amount, paid_on, method, reference, notes, created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
			id, t.owner, invoice.ID, invoice.ClientID, invoice.Currency, amount, date, in.Method, reference, notes, t.stamp); err != nil {
			return err
		}
		return t.log("recorded", "payments", id, invoice.ClientID, "Payment for "+invoice.Number)
	})
	return id, err
}

// ReversePayment cancels a payment that was recorded by mistake or returned.
// The record and its number stay in the history, and its receipt is voided.
func (s *Service) ReversePayment(ctx context.Context, id, reason string) error {
	return s.write(ctx, auth.WritePayments, func(t *tx) error {
		p, err := scanPayment(t.QueryRowContext(t.ctx, paymentSelect+" AND p.id = ?", t.owner, id))
		if err != nil {
			return err
		}
		if p.ReversedAt != "" {
			return conflict("This payment has already been reversed.")
		}
		e := &ValidationError{}
		reason = e.line("reason", "Reason", reason, 300, true)
		if err := e.err(); err != nil {
			return err
		}
		if err := t.execOne(errStale, "UPDATE payments SET reversed_at = ?, reversal_reason = ? WHERE id = ? AND reversed_at = ''", t.stamp, reason, id); err != nil {
			return err
		}
		if p.ReceiptID != "" {
			var number string
			if err := t.scan("SELECT number FROM receipts WHERE id = ?", []any{p.ReceiptID}, &number); err != nil {
				return err
			}
			if err := t.exec("UPDATE receipts SET state = 'void', updated_at = ? WHERE id = ?", t.stamp, p.ReceiptID); err != nil {
				return err
			}
			if err := t.log("voided", "receipts", p.ReceiptID, p.ClientID, number); err != nil {
				return err
			}
		}
		return t.log("reversed", "payments", id, p.ClientID, "Payment for "+p.InvoiceNumber)
	})
}

// Receipt confirms one payment.
type Receipt struct {
	ID, Number, State, PaymentID, InvoiceID, InvoiceNumber, ClientID, Date, Currency string
	Amount                                                                           int64
	Method, Reference, Template, Paper, Accent, Notes                                string
	Business                                                                         Business
	Client                                                                           Client
}

type ReceiptInput struct{ PaymentID, Template, Paper, Notes string }

func (s *Service) Receipt(ctx context.Context, id string) (r Receipt, err error) {
	actor, err := auth.Authorize(ctx, auth.Read)
	if err != nil {
		return r, err
	}
	var business, client string
	err = s.db.QueryRowContext(ctx, `SELECT id, number, state, payment_id, invoice_id, (SELECT number FROM invoices WHERE id = invoice_id), client_id, receipt_date, currency, amount,
		method, reference, template, paper, accent, notes, business_json, client_json FROM receipts WHERE id = ? AND owner_id = ?`, id, actor.OwnerID).
		Scan(&r.ID, &r.Number, &r.State, &r.PaymentID, &r.InvoiceID, &r.InvoiceNumber, &r.ClientID, &r.Date, &r.Currency, &r.Amount,
			&r.Method, &r.Reference, &r.Template, &r.Paper, &r.Accent, &r.Notes, &business, &client)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNotFound
	} else if err != nil {
		return r, err
	}
	return r, errors.Join(json.Unmarshal([]byte(business), &r.Business), json.Unmarshal([]byte(client), &r.Client))
}

// CreateReceipt issues a receipt. Amount, date and parties come from the
// payment and its invoice, never from the form.
func (s *Service) CreateReceipt(ctx context.Context, in ReceiptInput) (string, error) {
	id := newID()
	err := s.write(ctx, auth.Finalize, func(t *tx) error {
		prefs, err := loadPreferences(t.ctx, t, t.owner)
		if err != nil {
			return err
		}
		p, err := scanPayment(t.QueryRowContext(t.ctx, paymentSelect+" AND p.id = ?", t.owner, in.PaymentID))
		if errors.Is(err, ErrNotFound) || err == nil && (p.ReversedAt != "" || p.ReceiptID != "") {
			return invalid("paymentId", "This payment is unavailable for a new receipt.")
		} else if err != nil {
			return err
		}
		e := &ValidationError{}
		template := e.choice("template", "document template", in.Template, Templates...)
		paper := e.choice("paper", "paper size", in.Paper, Papers...)
		notes := e.text("notes", "Notes", in.Notes, 10000, false)
		if err := e.err(); err != nil {
			return err
		}
		number, err := t.nextNumber(Receipts, prefs)
		if err != nil {
			return err
		}
		if err := t.exec(`INSERT INTO receipts SELECT ?, ?, ?, 'issued', ?, id, client_id, ?, ?, ?, ?, ?, ?, ?, ?, ?, business_json, client_json, ?, ? FROM invoices WHERE id = ?`,
			id, t.owner, number, p.ID, p.Date, p.Currency, p.Amount, p.Method, p.Reference, template, paper, prefs.DocumentAccent, notes, t.stamp, t.stamp, p.InvoiceID); err != nil {
			return err
		}
		return t.log("issued", "receipts", id, p.ClientID, number)
	})
	return id, err
}
