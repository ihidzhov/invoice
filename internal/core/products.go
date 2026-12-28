package core

import (
	"context"
	"database/sql"
	"errors"

	"github.com/ihidzhov/invoice/internal/auth"
	"github.com/ihidzhov/invoice/internal/money"
)

// Product is a catalog item: a product or a service.
type Product struct {
	ID, Type, Name, SKU, Description, Unit, Currency string
	Price, Tax                                       money.Decimal
	TaxName                                          string // empty for non-taxable items
	Archived                                         bool
	Version                                          int
}

// ProductInput carries decimals as text, so that they are parsed exactly once.
type ProductInput struct {
	ID, Type, Name, SKU, Description, Unit, Currency, Price, Tax, TaxName string
	Version                                                               int
}

const productSelect = `SELECT id, type, name, sku, description, unit, currency, price_micro, tax_name, tax_micro, archived, version FROM catalog_items WHERE owner_id = ?`

func scanProduct(r interface{ Scan(...any) error }) (p Product, err error) {
	err = r.Scan(&p.ID, &p.Type, &p.Name, &p.SKU, &p.Description, &p.Unit, &p.Currency, &p.Price, &p.TaxName, &p.Tax, &p.Archived, &p.Version)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return p, err
}

func (s *Service) Product(ctx context.Context, id string) (Product, error) {
	actor, err := auth.Authorize(ctx, auth.Read)
	if err != nil {
		return Product{}, err
	}
	return scanProduct(s.db.QueryRowContext(ctx, productSelect+" AND id = ?", actor.OwnerID, id))
}

func (s *Service) Products(ctx context.Context, f Filter) (List[Product], error) {
	actor, err := auth.Authorize(ctx, auth.Read)
	if err != nil {
		return List[Product]{}, err
	}
	l := listQuery{base: productSelect, args: []any{actor.OwnerID}, tie: "fi_lower(name), id", sorts: map[string]string{
		"name": "fi_lower(name)", "sku": "fi_lower(sku)", "type": "type", "unit": "fi_lower(unit)", "price": "price_micro", "currency": "currency", "status": "archived"}}
	l.common(f, "name", "sku", "type", "unit", "currency")
	activityCondition(&l, f.Activity)
	if f.Kind != "" {
		l.and("type = ?", f.Kind)
	}
	return runList(ctx, s.db, l, f, func(r *sql.Rows) (Product, error) { return scanProduct(r) })
}

func (e *ValidationError) decimal(field, label, value string) money.Decimal {
	parsed, err := money.Parse(value)
	if err != nil {
		e.add(field, "%s: %v.", label, err)
	}
	return parsed
}

func (e *ValidationError) percent(field, label, value string) money.Decimal {
	parsed := e.decimal(field, label, value)
	if parsed > money.Hundred {
		e.add(field, "%s must be between 0 and 100.", label)
	}
	return parsed
}

// SaveProduct creates a catalog item, or updates it when ID is set.
func (s *Service) SaveProduct(ctx context.Context, in ProductInput) (string, error) {
	id := in.ID
	err := s.write(ctx, auth.WriteDrafts, func(t *tx) error {
		e := &ValidationError{}
		p := Product{ID: in.ID, Version: in.Version,
			Type: e.choice("type", "type", in.Type, "service", "product"), Name: e.line("name", "Name", in.Name, 200, true),
			SKU: e.line("sku", "SKU", in.SKU, 60, false), Description: e.text("description", "Description", in.Description, 5000, false),
			Unit: e.line("unit", "Unit", in.Unit, 30, true), Currency: e.choice("currency", "currency", in.Currency, money.Currencies...),
			Price: e.decimal("price", "Price", in.Price)}
		prefs, err := loadPreferences(t.ctx, t, t.owner)
		if err != nil {
			return err
		}
		p.TaxName, p.Tax = e.tax("tax", "Default tax rate", in.TaxName, in.Tax, prefs.TaxLabel)
		if p.SKU != "" {
			var other string
			if err := t.scan("SELECT id FROM catalog_items WHERE owner_id = ? AND sku = ? COLLATE NOCASE AND id <> ?", []any{t.owner, p.SKU, p.ID}, &other); err == nil {
				e.add("sku", "This SKU is already in use.")
			} else if !errors.Is(err, ErrNotFound) {
				return err
			}
		}
		if err := e.err(); err != nil {
			return err
		}
		if p.ID == "" {
			id = newID()
			if err := t.exec(`INSERT INTO catalog_items (id, owner_id, type, name, sku, description, unit, price_micro, currency, tax_micro, tax_name, created_at, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
				id, t.owner, p.Type, p.Name, p.SKU, p.Description, p.Unit, p.Price, p.Currency, p.Tax, p.TaxName, t.stamp, t.stamp); err != nil {
				return err
			}
			return t.log("created", "products", id, "", p.Name)
		}
		if _, err := scanProduct(t.QueryRowContext(t.ctx, productSelect+" AND id = ?", t.owner, p.ID)); err != nil {
			return err
		}
		if err := t.execOne(errStale, `UPDATE catalog_items SET type=?, name=?, sku=?, description=?, unit=?, price_micro=?, currency=?, tax_micro=?, tax_name=?, updated_at=?, version=version+1
			WHERE id=? AND owner_id=? AND version=?`, p.Type, p.Name, p.SKU, p.Description, p.Unit, p.Price, p.Currency, p.Tax, p.TaxName, t.stamp, p.ID, t.owner, p.Version); err != nil {
			return err
		}
		return t.log("updated", "products", id, "", p.Name)
	})
	return id, err
}

func (s *Service) ArchiveProduct(ctx context.Context, id string, archived bool) error {
	return s.write(ctx, auth.WriteDrafts, func(t *tx) error {
		p, err := scanProduct(t.QueryRowContext(t.ctx, productSelect+" AND id = ?", t.owner, id))
		if err != nil {
			return err
		}
		if err := t.exec("UPDATE catalog_items SET archived=?, updated_at=?, version=version+1 WHERE id=?", archived, t.stamp, id); err != nil {
			return err
		}
		return t.log(archiveAction(archived), "products", id, "", p.Name)
	})
}
