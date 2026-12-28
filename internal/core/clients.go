package core

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"

	"github.com/ihidzhov/invoice/internal/auth"
	"github.com/ihidzhov/invoice/internal/money"
)

// Client is a billing contact. It is also the snapshot format stored with
// finalized documents.
type Client struct {
	ID              string `json:"id"`
	Type            string `json:"type"`
	Name            string `json:"name"`
	Company         string `json:"company"`
	Email           string `json:"email"`
	Phone           string `json:"phone"`
	Website         string `json:"website"`
	BillingAddress  string `json:"billingAddress"`
	ShippingAddress string `json:"shippingAddress"`
	Country         string `json:"country"`
	TaxID           string `json:"taxId"`
	VAT             string `json:"vat"`
	Currency        string `json:"currency"`
	Terms           int    `json:"terms"`
	Notes           string `json:"-"` // private, never part of a snapshot
	Archived        bool   `json:"-"`
	Version         int    `json:"-"`
}

// DisplayName is the company when there is one, otherwise the contact.
func (c Client) DisplayName() string {
	if c.Company != "" {
		return c.Company
	}
	return c.Name
}

// Label identifies a client in the document editor.
func (c Client) Label() string {
	if c.Email != "" {
		return c.DisplayName() + " · " + c.Email
	}
	return c.DisplayName()
}

// Filter selects and orders list rows. Each list uses the fields it supports.
type Filter struct {
	Query, State, ClientID, From, To, Currency string
	Activity, Kind, Category, Method           string
	IDs                                        []string
	Sort                                       string
	Desc                                       bool
	Page, PerPage                              int // PerPage 0 returns every row
}

// List is one page of results.
type List[T any] struct {
	Rows               []T
	Total, Page, Pages int
	First              int // position of the first row, counted from 1
}

// listQuery assembles a filtered, sorted and paged query over a base SELECT.
// Only constants are concatenated; values are always bound.
type listQuery struct {
	base  string
	args  []any
	where []string
	conds []any
	sorts map[string]string
	tie   string
}

func (l *listQuery) and(condition string, args ...any) {
	l.where = append(l.where, condition)
	l.conds = append(l.conds, args...)
}

func (l *listQuery) common(f Filter, searchColumns ...string) {
	if query := strings.ToLower(strings.TrimSpace(f.Query)); query != "" {
		l.and("instr(fi_lower("+strings.Join(searchColumns, " || ' ' || ")+"), ?) > 0", query)
	}
	if len(f.IDs) > 0 {
		marks := make([]any, len(f.IDs))
		for i, id := range f.IDs {
			marks[i] = id
		}
		l.and("id IN (?"+strings.Repeat(",?", len(f.IDs)-1)+")", marks...)
	}
	if f.Currency != "" {
		l.and("currency = ?", f.Currency)
	}
}

func (l *listQuery) dates(f Filter, column string) {
	if f.From != "" {
		l.and(column+" >= ?", f.From)
	}
	if f.To != "" {
		l.and(column+" <= ?", f.To)
	}
}

func runList[T any](ctx context.Context, q querier, l listQuery, f Filter, scan func(*sql.Rows) (T, error)) (List[T], error) {
	var out List[T]
	body := " FROM (" + l.base + ")"
	if len(l.where) > 0 {
		body += " WHERE " + strings.Join(l.where, " AND ")
	}
	args := append(append([]any{}, l.args...), l.conds...)
	if err := q.QueryRowContext(ctx, "SELECT count(*)"+body, args...).Scan(&out.Total); err != nil {
		return out, err
	}
	order := l.tie
	if column, ok := l.sorts[f.Sort]; ok {
		direction := " ASC, "
		if f.Desc {
			direction = " DESC, "
		}
		order = column + direction + l.tie
	}
	body += " ORDER BY " + order
	out.Page, out.Pages, out.First = 1, 1, 1
	if f.PerPage > 0 {
		out.Pages = max(1, (out.Total+f.PerPage-1)/f.PerPage)
		out.Page = min(max(1, f.Page), out.Pages)
		out.First = (out.Page-1)*f.PerPage + 1
		body += " LIMIT " + strconv.Itoa(f.PerPage) + " OFFSET " + strconv.Itoa(out.First-1)
	}
	rows, err := q.QueryContext(ctx, "SELECT *"+body, args...)
	out.Rows, err = collect(rows, err, scan)
	return out, err
}

const clientSelect = `SELECT c.id, c.type, c.name, c.company, c.email, c.phone, c.website,
	coalesce((SELECT address FROM client_addresses WHERE client_id = c.id AND kind = 'billing'), '') AS billing,
	coalesce((SELECT address FROM client_addresses WHERE client_id = c.id AND kind = 'shipping'), '') AS shipping,
	c.country, c.tax_id, c.vat, c.currency, c.terms, c.notes, c.archived, c.version,
	coalesce(nullif(c.company, ''), c.name) AS display
	FROM clients c WHERE c.owner_id = ?`

func scanClient(r interface{ Scan(...any) error }) (c Client, err error) {
	var display string
	err = r.Scan(&c.ID, &c.Type, &c.Name, &c.Company, &c.Email, &c.Phone, &c.Website, &c.BillingAddress, &c.ShippingAddress,
		&c.Country, &c.TaxID, &c.VAT, &c.Currency, &c.Terms, &c.Notes, &c.Archived, &c.Version, &display)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return c, err
}

func loadClient(ctx context.Context, q querier, owner, id string) (Client, error) {
	return scanClient(q.QueryRowContext(ctx, clientSelect+" AND c.id = ?", owner, id))
}

func (s *Service) Client(ctx context.Context, id string) (Client, error) {
	actor, err := auth.Authorize(ctx, auth.Read)
	if err != nil {
		return Client{}, err
	}
	return loadClient(ctx, s.db, actor.OwnerID, id)
}

func activityCondition(l *listQuery, activity string) {
	switch activity {
	case "archived":
		l.and("archived = 1")
	case "all":
	default:
		l.and("archived = 0")
	}
}

func (s *Service) Clients(ctx context.Context, f Filter) (List[Client], error) {
	actor, err := auth.Authorize(ctx, auth.Read)
	if err != nil {
		return List[Client]{}, err
	}
	l := listQuery{base: clientSelect, args: []any{actor.OwnerID}, tie: "fi_lower(display), id", sorts: map[string]string{
		"company": "fi_lower(display)", "name": "fi_lower(name)", "email": "fi_lower(email)", "country": "fi_lower(country)", "currency": "currency", "status": "archived"}}
	l.common(f, "display", "name", "email", "country", "currency")
	activityCondition(&l, f.Activity)
	if f.Kind != "" {
		l.and("type = ?", f.Kind)
	}
	return runList(ctx, s.db, l, f, func(r *sql.Rows) (Client, error) { return scanClient(r) })
}

func (c *Client) clean() error {
	e := &ValidationError{}
	c.Type = e.choice("type", "client type", c.Type, "company", "individual")
	c.Name = e.line("name", "Contact name", c.Name, 200, true)
	c.Company = e.line("company", "Company name", c.Company, 200, c.Type == "company")
	if c.Type == "individual" {
		c.Company = ""
	}
	c.Email = e.email("email", c.Email)
	c.Phone = e.line("phone", "Phone", c.Phone, 60, false)
	c.Website = e.website("website", c.Website)
	c.Country = e.line("country", "Country", c.Country, 100, false)
	c.TaxID = e.line("taxId", "Tax identification number", c.TaxID, 60, false)
	c.VAT = e.line("vat", "VAT number", c.VAT, 60, false)
	c.Currency = e.choice("currency", "currency", c.Currency, money.Currencies...)
	c.Terms = e.days("terms", "Payment terms", c.Terms)
	c.BillingAddress = e.text("billingAddress", "Billing address", c.BillingAddress, 1000, false)
	c.ShippingAddress = e.text("shippingAddress", "Shipping address", c.ShippingAddress, 1000, false)
	c.Notes = e.text("notes", "Notes", c.Notes, 5000, false)
	return e.err()
}

// SaveClient creates a client, or updates it when ID is set.
func (s *Service) SaveClient(ctx context.Context, c Client) (string, error) {
	err := s.write(ctx, auth.WriteDrafts, func(t *tx) error {
		if err := c.clean(); err != nil {
			return err
		}
		action := "updated"
		if c.ID == "" {
			action, c.ID = "created", newID()
			if err := t.exec(`INSERT INTO clients (id, owner_id, type, name, company, email, phone, website, country, tax_id, vat, currency, terms, notes, created_at, updated_at)
				VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, c.ID, t.owner, c.Type, c.Name, c.Company, c.Email, c.Phone, c.Website, c.Country, c.TaxID, c.VAT,
				c.Currency, c.Terms, c.Notes, t.stamp, t.stamp); err != nil {
				return err
			}
		} else {
			if _, err := loadClient(t.ctx, t, t.owner, c.ID); err != nil {
				return err
			}
			if err := t.execOne(errStale, `UPDATE clients SET type=?, name=?, company=?, email=?, phone=?, website=?, country=?, tax_id=?, vat=?, currency=?, terms=?, notes=?,
				updated_at=?, version=version+1 WHERE id=? AND owner_id=? AND version=?`, c.Type, c.Name, c.Company, c.Email, c.Phone, c.Website, c.Country, c.TaxID, c.VAT,
				c.Currency, c.Terms, c.Notes, t.stamp, c.ID, t.owner, c.Version); err != nil {
				return err
			}
		}
		for kind, address := range map[string]string{"billing": c.BillingAddress, "shipping": c.ShippingAddress} {
			if err := t.exec("DELETE FROM client_addresses WHERE client_id = ? AND kind = ?", c.ID, kind); err != nil {
				return err
			}
			if address != "" {
				if err := t.exec("INSERT INTO client_addresses VALUES (?,?,?)", c.ID, kind, address); err != nil {
					return err
				}
			}
		}
		return t.log(action, "clients", c.ID, c.ID, c.DisplayName())
	})
	return c.ID, err
}

func archiveAction(archived bool) string {
	if archived {
		return "archived"
	}
	return "restored"
}

// ArchiveClient hides or restores a client. Clients are never deleted, because
// historical documents refer to them.
func (s *Service) ArchiveClient(ctx context.Context, id string, archived bool) error {
	return s.write(ctx, auth.WriteDrafts, func(t *tx) error {
		c, err := loadClient(t.ctx, t, t.owner, id)
		if err != nil {
			return err
		}
		if err := t.exec("UPDATE clients SET archived=?, updated_at=?, version=version+1 WHERE id=?", archived, t.stamp, id); err != nil {
			return err
		}
		return t.log(archiveAction(archived), "clients", id, id, c.DisplayName())
	})
}

// Amount is money in one currency. Currencies are never added together.
type Amount struct {
	Currency string
	Minor    int64
}

// ClientBalances returns the open balance per currency.
func (s *Service) ClientBalances(ctx context.Context, clientID string) ([]Amount, error) {
	actor, err := auth.Authorize(ctx, auth.Read)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT i.currency, sum(b.balance) FROM invoices i JOIN invoice_balances b USING (id)
		WHERE i.owner_id = ? AND (? = '' OR i.client_id = ?) AND i.state IN ('issued','sent') AND b.balance > 0 GROUP BY i.currency ORDER BY i.currency`, actor.OwnerID, clientID, clientID)
	return collect(rows, err, func(r *sql.Rows) (a Amount, err error) { err = r.Scan(&a.Currency, &a.Minor); return })
}

// Event is one entry of the activity history.
type Event struct {
	At, Channel, Action, EntityType, EntityID, Label string
}

func scanEvent(r *sql.Rows) (e Event, err error) {
	err = r.Scan(&e.At, &e.Channel, &e.Action, &e.EntityType, &e.EntityID, &e.Label)
	return e, err
}

func (s *Service) ClientActivity(ctx context.Context, clientID string, limit int) ([]Event, error) {
	actor, err := auth.Authorize(ctx, auth.Read)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT at, channel, action, entity_type, entity_id, label FROM activity
		WHERE owner_id = ? AND client_id = ? ORDER BY id DESC LIMIT ?`, actor.OwnerID, clientID, limit)
	return collect(rows, err, scanEvent)
}
