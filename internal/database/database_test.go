package database

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
)

func TestOpenCreatesAndReopens(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "folder with spaces #1.db")
	for range 2 {
		db, err := Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		version, err := Version(ctx, db)
		if err != nil || version != LatestVersion() {
			t.Fatalf("version %d, %v", version, err)
		}
		var mode string
		var foreignKeys int
		if err := db.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
			t.Errorf("journal mode %q, %v", mode, err)
		}
		if err := db.QueryRow("PRAGMA foreign_keys").Scan(&foreignKeys); err != nil || foreignKeys != 1 {
			t.Errorf("foreign keys %d, %v", foreignKeys, err)
		}
		db.Close()
	}
}

func TestConcurrentFirstStart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fastinvoice.db")
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			db, err := Open(context.Background(), path)
			if err != nil {
				t.Error(err)
				return
			}
			db.Close()
		})
	}
	wg.Wait()
}

func TestRejectsNewerSchema(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "fastinvoice.db")
	db, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO schema_migrations VALUES (9999, 'future', '')"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if _, err := Open(ctx, path); !errors.Is(err, ErrNewer) {
		t.Errorf("got %v", err)
	}
}

func TestConstraints(t *testing.T) {
	db, err := Open(context.Background(), filepath.Join(t.TempDir(), "fastinvoice.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("INSERT INTO owners VALUES ('o', 'Owner', '')"); err != nil {
		t.Fatal(err)
	}
	client := `INSERT INTO clients (id, owner_id, type, name, company, currency, terms, created_at, updated_at) VALUES `
	if _, err := db.Exec(client + "('c', 'o', 'individual', 'Ann', '', 'EUR', 30, '', '')"); err != nil {
		t.Fatal(err)
	}
	for name, statement := range map[string]string{
		"unknown owner":            client + "('x', 'missing', 'individual', 'Ann', '', 'EUR', 30, '', '')",
		"company without a name":   client + "('x', 'o', 'company', 'Ann', '', 'EUR', 30, '', '')",
		"invalid terms":            client + "('x', 'o', 'individual', 'Ann', '', 'EUR', 999, '', '')",
		"tax above expense amount": "INSERT INTO expense_categories VALUES ('k','o','Office',0); INSERT INTO expenses VALUES ('e','o','k','Shop','2026-01-01','EUR',100,101,'',1,'','')",
		"payment for no invoice":   "INSERT INTO payments (id, owner_id, invoice_id, client_id, currency, amount, paid_on, method, created_at) VALUES ('p','o','none','c','EUR',1,'2026-01-01','Cash','')",
		"wrong column type":        client + "('x', 'o', 'individual', 'Ann', '', 'EUR', 'soon', '', '')",
	} {
		if _, err := db.Exec(statement); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
