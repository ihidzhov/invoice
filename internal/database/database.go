// Package database opens the SQLite file and applies versioned migrations.
package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"modernc.org/sqlite"
)

//go:embed migrations/*.sql
var files embed.FS

// applicationID marks the file as a FastInvoice database ("FInv").
const applicationID = 0x46496e76

// ErrNewer is returned for a database written by a newer application version.
var ErrNewer = errors.New("this data was created by a newer version of FastInvoice; update the application to open it")

func init() {
	// SQLite's own lower() only folds ASCII, which breaks search in Cyrillic,
	// Greek and accented text.
	sqlite.MustRegisterDeterministicScalarFunction("fi_lower", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		text, _ := args[0].(string)
		return strings.ToLower(text), nil
	})
}

type migration struct {
	version int
	name    string
	sql     string
}

func migrations() ([]migration, error) {
	entries, err := fs.ReadDir(files, "migrations")
	if err != nil {
		return nil, err
	}
	var list []migration
	for _, entry := range entries {
		prefix, _, _ := strings.Cut(entry.Name(), "_")
		version, err := strconv.Atoi(prefix)
		if err != nil {
			return nil, fmt.Errorf("migration %s: %w", entry.Name(), err)
		}
		body, err := files.ReadFile("migrations/" + entry.Name())
		if err != nil {
			return nil, err
		}
		list = append(list, migration{version, strings.TrimSuffix(entry.Name(), ".sql"), string(body)})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].version < list[j].version })
	return list, nil
}

// LatestVersion is the schema version this build expects.
func LatestVersion() int {
	list, err := migrations()
	if err != nil || len(list) == 0 {
		return 0
	}
	return list[len(list)-1].version
}

func dsn(path string, readOnly bool) string {
	query := url.Values{"_txlock": {"immediate"}, "_pragma": {"busy_timeout(8000)", "foreign_keys(1)", "trusted_schema(0)"}}
	if readOnly {
		query.Set("mode", "ro")
	} else {
		query.Add("_pragma", "journal_mode(WAL)")
		query.Add("_pragma", "synchronous(FULL)")
	}
	slashed := filepath.ToSlash(path)
	if !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed
	}
	return (&url.URL{Scheme: "file", Path: slashed, RawQuery: query.Encode()}).String()
}

// Open opens the database, creating and migrating it when necessary. An
// existing database is copied into its backups folder before an upgrade.
func Open(ctx context.Context, path string) (*sql.DB, error) {
	// Create the file first so that it is never readable by other accounts.
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open the database: %w", err)
	}
	file.Close()
	db, err := sql.Open("sqlite", dsn(path, false))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	if err := prepare(ctx, db, path); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func prepare(ctx context.Context, db *sql.DB, path string) error {
	version, err := Version(ctx, db)
	// Two processes that create the file together compete for the switch to
	// WAL, where SQLite reports a lock at once instead of waiting.
	for deadline := time.Now().Add(8 * time.Second); busy(err) && time.Now().Before(deadline); version, err = Version(ctx, db) {
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		return fmt.Errorf("read the database: %w", err)
	}
	if version > LatestVersion() {
		return ErrNewer
	}
	if version > 0 && version < LatestVersion() {
		folder := filepath.Join(filepath.Dir(path), "backups")
		if err := os.MkdirAll(folder, 0o700); err != nil {
			return err
		}
		target := filepath.Join(folder, fmt.Sprintf("before-upgrade-v%d-%s.db", version, time.Now().UTC().Format("20060102-150405.000000")))
		if _, err := db.ExecContext(ctx, "VACUUM INTO ?", target); err != nil {
			return fmt.Errorf("back up before upgrading: %w", err)
		}
	}
	return Migrate(ctx, db, LatestVersion())
}

func busy(err error) bool {
	var failure *sqlite.Error
	return errors.As(err, &failure) && failure.Code()&0xff == 5 // SQLITE_BUSY
}

// OpenReadOnly opens an untrusted file, such as an uploaded backup.
func OpenReadOnly(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", dsn(path, true))
	if err == nil {
		db.SetMaxOpenConns(1)
	}
	return db, err
}

// OpenScratch opens a temporary database that is discarded after use.
func OpenScratch(path string) (*sql.DB, error) {
	return sql.Open("sqlite", dsn(path, false))
}

// Version returns the applied schema version, or 0 for an empty database.
func Version(ctx context.Context, db *sql.DB) (int, error) {
	var tables, version int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_schema WHERE type='table' AND name='schema_migrations'").Scan(&tables); err != nil || tables == 0 {
		return 0, err
	}
	err := db.QueryRowContext(ctx, "SELECT coalesce(max(version), 0) FROM schema_migrations").Scan(&version)
	return version, err
}

// Migrate applies pending migrations up to target in one transaction, so no
// other process ever sees a schema between two versions. The version is read
// inside the write lock because the web and MCP processes can start together.
func Migrate(ctx context.Context, db *sql.DB, target int) error {
	list, err := migrations()
	if err != nil {
		return err
	}
	if current, err := Version(ctx, db); err != nil || current >= target {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at TEXT NOT NULL) STRICT`); err != nil {
		return err
	}
	var current int
	if err := tx.QueryRowContext(ctx, "SELECT coalesce(max(version), 0) FROM schema_migrations").Scan(&current); err != nil {
		return err
	}
	for _, m := range list {
		if m.version <= current || m.version > target {
			continue
		}
		if _, err := tx.ExecContext(ctx, m.sql); err != nil {
			return fmt.Errorf("apply migration %s: %w", m.name, err)
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO schema_migrations VALUES (?, ?, ?)", m.version, m.name, time.Now().UTC().Format(time.RFC3339)); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA application_id = %d", applicationID)); err != nil {
		return err
	}
	return tx.Commit()
}

// Schema returns every schema object by name, for comparing a backup with the
// schema this application would have created.
func Schema(ctx context.Context, db *sql.DB) (map[string]string, error) {
	rows, err := db.QueryContext(ctx, "SELECT type || ' ' || name, coalesce(sql, '') FROM sqlite_schema WHERE name NOT LIKE 'sqlite_%'")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	objects := map[string]string{}
	for rows.Next() {
		var name, body string
		if err := rows.Scan(&name, &body); err != nil {
			return nil, err
		}
		objects[name] = body
	}
	return objects, rows.Err()
}
