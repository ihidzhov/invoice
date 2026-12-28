package core

import (
	"context"
	"database/sql"
	"errors"

	"github.com/ihidzhov/invoice/internal/auth"
	"github.com/ihidzhov/invoice/internal/money"
)

// Expense is one business cost. Tax is included in Amount.
type Expense struct {
	ID, Category, Vendor, Date, Currency, Notes string
	Amount, Tax                                 int64
	Version                                     int
}

type ExpenseInput struct {
	ID, Category, Vendor, Date, Currency, Amount, Tax, Notes string
	Version                                                  int
}

const expenseSelect = `SELECT e.id, c.name AS category, e.vendor, e.spent_on AS date, e.currency, e.notes, e.amount, e.tax, e.version
	FROM expenses e JOIN expense_categories c ON c.id = e.category_id WHERE e.owner_id = ?`

func scanExpense(r interface{ Scan(...any) error }) (e Expense, err error) {
	err = r.Scan(&e.ID, &e.Category, &e.Vendor, &e.Date, &e.Currency, &e.Notes, &e.Amount, &e.Tax, &e.Version)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return e, err
}

func (s *Service) Expense(ctx context.Context, id string) (Expense, error) {
	actor, err := auth.Authorize(ctx, auth.Read)
	if err != nil {
		return Expense{}, err
	}
	return scanExpense(s.db.QueryRowContext(ctx, expenseSelect+" AND e.id = ?", actor.OwnerID, id))
}

func (s *Service) Expenses(ctx context.Context, f Filter) (List[Expense], error) {
	actor, err := auth.Authorize(ctx, auth.Read)
	if err != nil {
		return List[Expense]{}, err
	}
	l := listQuery{base: expenseSelect, args: []any{actor.OwnerID}, tie: "date DESC, id", sorts: map[string]string{
		"vendor": "fi_lower(vendor)", "category": "category", "date": "date", "amount": "amount", "tax": "tax", "currency": "currency"}}
	l.common(f, "vendor", "category", "currency", "notes")
	l.dates(f, "date")
	if f.Category != "" {
		l.and("category = ?", f.Category)
	}
	return runList(ctx, s.db, l, f, func(r *sql.Rows) (Expense, error) { return scanExpense(r) })
}

func (s *Service) ExpenseCategories(ctx context.Context) ([]string, error) {
	actor, err := auth.Authorize(ctx, auth.Read)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, "SELECT name FROM expense_categories WHERE owner_id = ? ORDER BY position", actor.OwnerID)
	return collect(rows, err, func(r *sql.Rows) (v string, err error) { err = r.Scan(&v); return })
}

// SaveExpense creates an expense, or updates it when ID is set.
func (s *Service) SaveExpense(ctx context.Context, in ExpenseInput) (string, error) {
	id := in.ID
	err := s.write(ctx, auth.WriteExpenses, func(t *tx) error {
		e := &ValidationError{}
		var category string
		if err := t.scan("SELECT id FROM expense_categories WHERE owner_id = ? AND name = ?", []any{t.owner, in.Category}, &category); errors.Is(err, ErrNotFound) {
			e.add("category", "Choose a valid category.")
		} else if err != nil {
			return err
		}
		vendor := e.line("vendor", "Vendor", in.Vendor, 200, true)
		date := e.date("date", "Expense date", in.Date)
		currency := e.choice("currency", "currency", in.Currency, money.Currencies...)
		notes := e.text("notes", "Notes", in.Notes, 5000, false)
		amount, err := money.ParseMinor(in.Amount, currency)
		if err != nil {
			e.add("amount", "Total amount: %v.", err)
		} else if amount <= 0 {
			e.add("amount", "Enter an amount above zero.")
		}
		tax, err := money.ParseMinor(orZero(in.Tax), currency)
		if err != nil {
			e.add("tax", "Tax: %v.", err)
		} else if tax > amount {
			e.add("tax", "The included tax cannot exceed the total amount.")
		}
		if err := e.err(); err != nil {
			return err
		}
		if in.ID == "" {
			id = newID()
			if err := t.exec(`INSERT INTO expenses (id, owner_id, category_id, vendor, spent_on, currency, amount, tax, notes, created_at, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
				id, t.owner, category, vendor, date, currency, amount, tax, notes, t.stamp, t.stamp); err != nil {
				return err
			}
			return t.log("created", "expenses", id, "", vendor)
		}
		if _, err := scanExpense(t.QueryRowContext(t.ctx, expenseSelect+" AND e.id = ?", t.owner, in.ID)); err != nil {
			return err
		}
		if err := t.execOne(errStale, `UPDATE expenses SET category_id=?, vendor=?, spent_on=?, currency=?, amount=?, tax=?, notes=?, updated_at=?, version=version+1
			WHERE id=? AND owner_id=? AND version=?`, category, vendor, date, currency, amount, tax, notes, t.stamp, in.ID, t.owner, in.Version); err != nil {
			return err
		}
		return t.log("updated", "expenses", id, "", vendor)
	})
	return id, err
}
