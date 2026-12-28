// Package core holds the business services of FastInvoice. Web handlers, MCP
// tools and the command line all go through Service, so validation,
// authorization, calculations and document lifecycle rules exist only here.
package core

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ihidzhov/invoice/internal/auth"
)

var ErrNotFound = errors.New("the record could not be found")

// ConflictError reports that the current state does not permit an operation.
type ConflictError struct{ Message string }

func (e *ConflictError) Error() string { return e.Message }

func conflict(format string, args ...any) error {
	return &ConflictError{fmt.Sprintf(format, args...)}
}

var errStale = &ConflictError{"This record was changed in another window. Reload the page and try again."}

type FieldError struct{ Field, Message string }

// ValidationError lists every problem found in submitted input.
type ValidationError struct{ Problems []FieldError }

func (e *ValidationError) Error() string {
	messages := make([]string, len(e.Problems))
	for i, problem := range e.Problems {
		messages[i] = problem.Message
	}
	return strings.Join(messages, " ")
}

func (e *ValidationError) add(field, format string, args ...any) {
	e.Problems = append(e.Problems, FieldError{field, fmt.Sprintf(format, args...)})
}

func (e *ValidationError) err() error {
	if len(e.Problems) == 0 {
		return nil
	}
	return e
}

func invalid(field, format string, args ...any) error {
	e := &ValidationError{}
	e.add(field, format, args...)
	return e
}

type Service struct {
	db  *sql.DB
	now func() time.Time
}

func New(db *sql.DB) *Service { return &Service{db: db, now: time.Now} }

// DB exposes the handle for the backup service, which works on whole files.
func (s *Service) DB() *sql.DB { return s.db }

type querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// tx is one authorized write. All queries inside it must use the transaction.
type tx struct {
	*sql.Tx
	ctx   context.Context
	actor auth.Actor
	owner string
	stamp string
	now   time.Time
}

type dryRunKey struct{}

// DryRun makes writes validate completely and then roll back.
func DryRun(ctx context.Context) context.Context { return context.WithValue(ctx, dryRunKey{}, true) }

func (s *Service) write(ctx context.Context, permission auth.Permission, change func(t *tx) error) error {
	actor, err := auth.Authorize(ctx, permission)
	if err != nil {
		return err
	}
	sqlTx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer sqlTx.Rollback()
	now := s.now()
	if err := change(&tx{sqlTx, ctx, actor, actor.OwnerID, now.UTC().Format(time.RFC3339), now}); err != nil {
		return err
	}
	if ctx.Value(dryRunKey{}) != nil {
		return nil
	}
	return sqlTx.Commit()
}

func (t *tx) exec(query string, args ...any) error {
	_, err := t.ExecContext(t.ctx, query, args...)
	return err
}

// execOne runs an update that must match exactly one row.
func (t *tx) execOne(missing error, query string, args ...any) error {
	result, err := t.ExecContext(t.ctx, query, args...)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return errors.Join(err, missing)
	}
	return nil
}

func (t *tx) scan(query string, args []any, targets ...any) error {
	err := t.QueryRowContext(t.ctx, query, args...).Scan(targets...)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// log records a business event. Labels hold document numbers or names only,
// never amounts, notes or contact details.
func (t *tx) log(action, entityType, entityID, clientID, label string) error {
	return t.exec("INSERT INTO activity (owner_id, at, channel, action, entity_type, entity_id, client_id, label) VALUES (?,?,?,?,?,?,nullif(?,''),?)",
		t.owner, t.stamp, t.actor.Channel, action, entityType, entityID, clientID, label)
}

func newID() string { return strings.ToLower(rand.Text()) }

// OwnerID returns the internal owner, creating it with defaults on first use.
func (s *Service) OwnerID(ctx context.Context) (string, error) {
	var id string
	err := s.db.QueryRowContext(ctx, "SELECT id FROM owners ORDER BY created_at LIMIT 1").Scan(&id)
	if err == nil || !errors.Is(err, sql.ErrNoRows) {
		return id, err
	}
	sqlTx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer sqlTx.Rollback()
	// Another process may have created the owner while this one waited.
	if err := sqlTx.QueryRowContext(ctx, "SELECT id FROM owners LIMIT 1").Scan(&id); err == nil {
		return id, nil
	}
	id = newID()
	stamp := s.now().UTC().Format(time.RFC3339)
	run := func(query string, args ...any) {
		if err == nil || errors.Is(err, sql.ErrNoRows) {
			_, err = sqlTx.ExecContext(ctx, query, args...)
		}
	}
	err = nil
	run("INSERT INTO owners VALUES (?, 'Local owner', ?)", id, stamp)
	run("INSERT INTO business_profiles (owner_id, country, updated_at) VALUES (?, ?, ?)", id, UnitedStates, stamp)
	run("INSERT INTO mcp_permissions (owner_id) VALUES (?)", id)
	for i, name := range []string{"Cash", "Check", "ACH", "Wire Transfer", "Credit Card", "Debit Card", "PayPal", "Venmo", "Zelle", "Other"} {
		run("INSERT INTO payment_methods VALUES (?, ?, ?)", id, i, name)
	}
	for i, name := range []string{"Software", "Office", "Travel", "Contractors", "Marketing", "Other"} {
		run("INSERT INTO expense_categories VALUES (?, ?, ?, ?)", newID(), id, name, i)
	}
	for _, sequence := range [][2]string{{"invoices", "INV"}, {"quotes", "QUO"}, {"receipts", "REC"}, {"credits", "CN"}} {
		run("INSERT INTO document_sequences VALUES (?, ?, ?, 1)", id, sequence[0], sequence[1])
	}
	if err != nil {
		return "", err
	}
	return id, sqlTx.Commit()
}

// LocalContext attaches the internal owner of Local Mode to a context.
func (s *Service) LocalContext(ctx context.Context, channel auth.Channel) (context.Context, error) {
	owner, err := s.OwnerID(ctx)
	if err != nil {
		return nil, err
	}
	return auth.WithActor(ctx, auth.Actor{OwnerID: owner, Channel: channel}), nil
}

// Input helpers. Each records a problem and returns a cleaned value.

func (e *ValidationError) text(field, label, value string, max int, required bool) string {
	value = strings.TrimSpace(strings.ReplaceAll(value, "\r\n", "\n"))
	if !utf8.ValidString(value) || strings.ContainsFunc(value, func(r rune) bool { return r < ' ' && r != '\n' && r != '\t' || r == 0x7f }) {
		e.add(field, "%s contains characters that cannot be used.", label)
		return ""
	}
	if required && value == "" {
		e.add(field, "%s is required.", label)
	}
	if utf8.RuneCountInString(value) > max {
		e.add(field, "%s can have at most %d characters.", label, max)
	}
	return value
}

func (e *ValidationError) line(field, label, value string, max int, required bool) string {
	return e.text(field, label, strings.Join(strings.Fields(value), " "), max, required)
}

func (e *ValidationError) email(field, value string) string {
	value = e.line(field, "Email", value, 254, false)
	if value != "" {
		if address, err := mail.ParseAddress(value); err != nil || address.Address != value {
			e.add(field, "Enter a valid email address.")
		}
	}
	return value
}

func (e *ValidationError) website(field, value string) string {
	value = e.line(field, "Website", value, 300, false)
	if value != "" {
		if u, err := url.Parse(value); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			e.add(field, "Enter a website address that starts with https://.")
		}
	}
	return value
}

func (e *ValidationError) choice(field, label, value string, options ...string) string {
	for _, option := range options {
		if value == option {
			return value
		}
	}
	e.add(field, "Choose a valid %s.", strings.ToLower(label))
	return options[0]
}

func validDate(value string) bool {
	date, err := time.Parse(time.DateOnly, value)
	return err == nil && date.Year() >= 1900 && date.Year() <= 9999
}

func (e *ValidationError) date(field, label, value string) string {
	value = strings.TrimSpace(value)
	if !validDate(value) {
		e.add(field, "Enter a valid %s.", strings.ToLower(label))
	}
	return value
}

func (e *ValidationError) days(field, label string, value int) int {
	if value < 0 || value > 365 {
		e.add(field, "%s must be between 0 and 365 days.", label)
	}
	return value
}

// AddDays shifts a calendar date.
func AddDays(date string, days int) string {
	parsed, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return date
	}
	return parsed.AddDate(0, 0, days).Format(time.DateOnly)
}

func collect[T any](rows *sql.Rows, err error, scan func(*sql.Rows) (T, error)) ([]T, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []T{}
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}
