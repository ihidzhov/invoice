// Package backup creates, validates and restores copies of the workspace.
//
// A backup is a ZIP file with a manifest and a consistent SQLite snapshot made
// by VACUUM INTO. Logos live inside the database, so a snapshot is complete.
// Restore never swaps files: it replaces the rows in one transaction, which
// stays correct while an MCP process has the same database open.
package backup

import (
	"archive/zip"
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ihidzhov/invoice/internal/auth"
	"github.com/ihidzhov/invoice/internal/config"
	"github.com/ihidzhov/invoice/internal/core"
	"github.com/ihidzhov/invoice/internal/database"
)

const (
	formatVersion = 1
	backupFormat  = "fastinvoice-backup"
	dataFormat    = "fastinvoice-data"
	databaseEntry = "fastinvoice.db"
	manifestEntry = "manifest.json"

	// MaxUpload bounds uploaded files, maxDatabase bounds unpacked ones.
	MaxUpload   = 256 << 20
	maxDatabase = 1 << 30
)

// InvalidError explains to the user why a file cannot be restored.
type InvalidError struct{ Reason string }

func (e *InvalidError) Error() string { return e.Reason }

func invalid(format string, args ...any) error { return &InvalidError{fmt.Sprintf(format, args...)} }

type manifest struct {
	Format        string `json:"format"`
	FormatVersion int    `json:"formatVersion"`
	AppVersion    string `json:"appVersion"`
	SchemaVersion int    `json:"schemaVersion"`
	CreatedAt     string `json:"createdAt"`
	SHA256        string `json:"sha256"`
}

// Info describes one stored backup.
type Info struct {
	ID, FileName, Kind, CreatedAt string
	Size                          int64
	Records                       int
	Missing                       bool // the file was removed from the folder
}

// Candidate is a validated file that waits for confirmation.
type Candidate struct {
	ID, Source, Business, CreatedAt, AppVersion string
	Counts                                      []Count
	path                                        string
	expires                                     time.Time
}

type Count struct {
	Label string
	Rows  int
}

type Manager struct {
	service *core.Service
	dir     string
	now     func() time.Time

	mu        sync.Mutex
	candidate *Candidate // at most one restore is prepared at a time
}

func New(service *core.Service, dir string) *Manager {
	return &Manager{service: service, dir: dir, now: time.Now}
}

func (m *Manager) Dir() string { return m.dir }

// local tables describe this installation and are not replaced by a restore.
// Keeping mcp_permissions means a restored file can never grant AI access.
var local = []string{"backups", "mcp_permissions", "mcp_requests", "schema_migrations"}

var counted = [][2]string{{"clients", "Clients"}, {"catalog_items", "Products and services"}, {"invoices", "Invoices"}, {"quotes", "Quotes"},
	{"receipts", "Receipts"}, {"credit_notes", "Credit notes"}, {"payments", "Payments"}, {"expenses", "Expenses"}}

type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func countRows(ctx context.Context, q rowQuerier) (counts []Count, total int, err error) {
	for _, table := range counted {
		count := Count{Label: table[1]}
		if err := q.QueryRowContext(ctx, "SELECT count(*) FROM "+table[0]).Scan(&count.Rows); err != nil {
			return nil, 0, err
		}
		counts, total = append(counts, count), total+count.Rows
	}
	return counts, total, nil
}

// Create writes a backup into the backup folder and records it in the history.
func (m *Manager) Create(ctx context.Context, kind string) (Info, error) {
	actor, err := auth.Authorize(ctx, auth.ManageData)
	if err != nil {
		return Info{}, err
	}
	now := m.now().UTC()
	info := Info{ID: strings.ToLower(rand.Text()), Kind: kind, CreatedAt: now.Format(time.RFC3339)}
	info.FileName = fmt.Sprintf("fastinvoice-%s-%s-%s.zip", now.Format("20060102-150405"), kind, info.ID[:4])
	target := filepath.Join(m.dir, info.FileName)
	if info.Size, err = m.WriteFile(ctx, target); err != nil {
		return Info{}, err
	}
	db := m.service.DB()
	if _, info.Records, err = countRows(ctx, db); err == nil {
		_, err = db.ExecContext(ctx, "INSERT INTO backups VALUES (?,?,?,?,?,?,?)", info.ID, actor.OwnerID, info.FileName, info.Kind, info.Size, info.Records, info.CreatedAt)
	}
	if err != nil {
		os.Remove(target)
	}
	return info, err
}

// WriteFile writes a complete backup to a new file at path.
func (m *Manager) WriteFile(ctx context.Context, path string) (int64, error) {
	if _, err := auth.Authorize(ctx, auth.ManageData); err != nil {
		return 0, err
	}
	if _, err := os.Lstat(path); err == nil {
		return 0, fmt.Errorf("%s already exists", path)
	}
	staging, err := os.MkdirTemp(m.dir, ".staging-*")
	if err != nil {
		return 0, fmt.Errorf("prepare the backup: %w", err)
	}
	defer os.RemoveAll(staging)
	snapshot := filepath.Join(staging, databaseEntry)
	if _, err := m.service.DB().ExecContext(ctx, "VACUUM INTO ?", snapshot); err != nil {
		return 0, fmt.Errorf("copy the database: %w", err)
	}
	hash, err := hashFile(snapshot)
	if err != nil {
		return 0, err
	}
	archive := filepath.Join(staging, "backup.zip")
	if err := pack(archive, snapshot, manifest{backupFormat, formatVersion, config.Version, database.LatestVersion(), m.now().UTC().Format(time.RFC3339), hash}); err != nil {
		return 0, err
	}
	if err := move(archive, path); err != nil {
		return 0, err
	}
	stat, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return stat.Size(), nil
}

func hashFile(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	_, err = io.Copy(hash, file)
	return hex.EncodeToString(hash.Sum(nil)), err
}

func pack(target, snapshot string, m manifest) (err error) {
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, out.Close()) }()
	archive := zip.NewWriter(out)
	entry, err := archive.Create(manifestEntry)
	if err != nil {
		return err
	}
	if err := json.NewEncoder(entry).Encode(m); err != nil {
		return err
	}
	if entry, err = archive.Create(databaseEntry); err != nil {
		return err
	}
	in, err := os.Open(snapshot)
	if err != nil {
		return err
	}
	defer in.Close()
	if _, err := io.Copy(entry, in); err != nil {
		return err
	}
	if err := archive.Close(); err != nil {
		return err
	}
	return out.Sync()
}

// move renames a finished file, or copies it when path is on another volume.
func move(from, to string) error {
	if os.Rename(from, to) == nil {
		return nil
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err = errors.Join(err, out.Sync(), out.Close()); err != nil {
		os.Remove(to)
	}
	return err
}

// History lists backups, newest first.
func (m *Manager) History(ctx context.Context) ([]Info, error) {
	actor, err := auth.Authorize(ctx, auth.ManageData)
	if err != nil {
		return nil, err
	}
	rows, err := m.service.DB().QueryContext(ctx, "SELECT id, file_name, kind, size, records, created_at FROM backups WHERE owner_id = ? ORDER BY created_at DESC, rowid DESC", actor.OwnerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Info
	for rows.Next() {
		var info Info
		if err := rows.Scan(&info.ID, &info.FileName, &info.Kind, &info.Size, &info.Records, &info.CreatedAt); err != nil {
			return nil, err
		}
		_, err := os.Stat(m.path(info))
		info.Missing = err != nil
		list = append(list, info)
	}
	return list, rows.Err()
}

// path never leaves the backup folder, whatever the stored name contains.
func (m *Manager) path(info Info) string { return filepath.Join(m.dir, filepath.Base(info.FileName)) }

// File returns the location of a stored backup.
func (m *Manager) File(ctx context.Context, id string) (Info, string, error) {
	list, err := m.History(ctx)
	if err != nil {
		return Info{}, "", err
	}
	for _, info := range list {
		if info.ID == id && !info.Missing {
			return info, m.path(info), nil
		}
	}
	return Info{}, "", core.ErrNotFound
}

// RunScheduled creates an automatic backup when one is due and removes the
// oldest automatic backups beyond the retention setting. Manual and safety
// backups are never removed.
func (m *Manager) RunScheduled(ctx context.Context) error {
	settings, err := m.service.Settings(ctx)
	if err != nil {
		return err
	}
	interval := map[string]time.Duration{"daily": 24 * time.Hour, "weekly": 7 * 24 * time.Hour}[settings.BackupFrequency]
	if interval == 0 {
		return nil
	}
	list, err := m.History(ctx)
	if err != nil {
		return err
	}
	automatic := slices.DeleteFunc(list, func(info Info) bool { return info.Kind != "automatic" })
	if len(automatic) > 0 {
		if last, err := time.Parse(time.RFC3339, automatic[0].CreatedAt); err == nil && m.now().Sub(last) < interval {
			return nil
		}
	}
	info, err := m.Create(ctx, "automatic")
	if err != nil {
		return err
	}
	automatic = append([]Info{info}, automatic...)
	for _, old := range automatic[min(settings.BackupRetention, len(automatic)):] {
		if err := os.Remove(m.path(old)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if _, err := m.service.DB().ExecContext(ctx, "DELETE FROM backups WHERE id = ?", old.ID); err != nil {
			return err
		}
	}
	return nil
}

// Inspect validates an uploaded or stored file completely and keeps a private
// copy for Restore. Nothing in the workspace changes.
func (m *Manager) Inspect(ctx context.Context, source string, in io.Reader) (Candidate, error) {
	if _, err := auth.Authorize(ctx, auth.ManageData); err != nil {
		return Candidate{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.discard()
	staging, err := os.MkdirTemp(m.dir, ".staging-*")
	if err != nil {
		return Candidate{}, err
	}
	c := &Candidate{ID: strings.ToLower(rand.Text()), Source: source, path: filepath.Join(staging, "incoming.db"), expires: m.now().Add(30 * time.Minute)}
	if err := m.inspect(ctx, c, staging, in); err != nil {
		os.RemoveAll(staging)
		return Candidate{}, err
	}
	m.candidate = c
	return *c, nil
}

func (m *Manager) discard() {
	if m.candidate != nil {
		os.RemoveAll(filepath.Dir(m.candidate.path))
		m.candidate = nil
	}
}

// Close removes leftovers of an unconfirmed restore.
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.discard()
}

func (m *Manager) inspect(ctx context.Context, c *Candidate, staging string, in io.Reader) error {
	limited := &io.LimitedReader{R: in, N: MaxUpload + 1}
	reader := bufio.NewReader(limited)
	head, _ := reader.Peek(2)
	var err error
	if string(head) == "PK" {
		upload := filepath.Join(staging, "upload.zip")
		if err := save(upload, reader, MaxUpload); err != nil {
			return err
		}
		err = c.unpack(ctx, upload, staging)
	} else {
		err = c.build(ctx, reader, staging)
	}
	if err != nil {
		return err
	}
	return c.validate(ctx)
}

func save(path string, in io.Reader, limit int64) error {
	out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(in, limit+1))
	if err = errors.Join(err, out.Close()); err != nil {
		return err
	}
	if n > limit {
		return invalid("This file is too large to be a FastInvoice backup.")
	}
	return nil
}

func checkVersions(format, wantFormat string, version, schema int) error {
	if format != wantFormat {
		return invalid("This is not a FastInvoice backup or data export.")
	}
	if version > formatVersion || schema > database.LatestVersion() {
		return invalid("This file was created by a newer version of FastInvoice. Update the application, then try again.")
	}
	if version < 1 || schema < 1 {
		return invalid("This file has an unknown format version.")
	}
	return nil
}

// unpack reads the two known entries by name. Archive paths are never used to
// create files, so entries cannot escape the staging folder.
func (c *Candidate) unpack(ctx context.Context, upload, staging string) error {
	archive, err := zip.OpenReader(upload)
	if err != nil {
		return invalid("This ZIP file is damaged.")
	}
	defer archive.Close()
	entries := map[string]*zip.File{}
	for _, file := range archive.File {
		if (file.Name != manifestEntry && file.Name != databaseEntry) || entries[file.Name] != nil {
			return invalid("This ZIP file is not a FastInvoice backup.")
		}
		entries[file.Name] = file
	}
	if len(entries) != 2 {
		return invalid("This ZIP file is not a FastInvoice backup.")
	}
	reader, err := entries[manifestEntry].Open()
	if err != nil {
		return invalid("This ZIP file is damaged.")
	}
	var info manifest
	err = json.NewDecoder(io.LimitReader(reader, 1<<16)).Decode(&info)
	reader.Close()
	if err != nil {
		return invalid("The backup description is damaged.")
	}
	if err := checkVersions(info.Format, backupFormat, info.FormatVersion, info.SchemaVersion); err != nil {
		return err
	}
	c.CreatedAt, c.AppVersion = info.CreatedAt, info.AppVersion
	if reader, err = entries[databaseEntry].Open(); err != nil {
		return invalid("This ZIP file is damaged.")
	}
	err = save(c.path, reader, maxDatabase)
	reader.Close()
	if err != nil {
		if errors.Is(err, zip.ErrChecksum) || errors.Is(err, io.ErrUnexpectedEOF) {
			return invalid("This backup is damaged.")
		}
		return err
	}
	if hash, err := hashFile(c.path); err != nil {
		return err
	} else if hash != info.SHA256 {
		return invalid("This backup is damaged: its checksum does not match.")
	}
	return c.checkDatabase(ctx, info.SchemaVersion, staging)
}

// checkDatabase treats the unpacked file as hostile. Its schema must be exactly
// what this application creates, which rules out foreign tables, views and
// triggers before any other statement runs.
func (c *Candidate) checkDatabase(ctx context.Context, version int, staging string) error {
	db, err := database.OpenReadOnly(c.path)
	if err != nil {
		return err
	}
	defer db.Close()
	found, err := database.Schema(ctx, db)
	if err != nil {
		return invalid("The database inside this backup is damaged.")
	}
	reference, err := database.OpenScratch(filepath.Join(staging, "reference.db"))
	if err != nil {
		return err
	}
	defer reference.Close()
	if err := database.Migrate(ctx, reference, version); err != nil {
		return err
	}
	expected, err := database.Schema(ctx, reference)
	if err != nil {
		return err
	}
	same := len(found) == len(expected)
	for name, body := range expected {
		same = same && found[name] == body
	}
	if !same {
		return invalid("The database inside this backup has an unexpected structure.")
	}
	var result string
	if err := db.QueryRowContext(ctx, "PRAGMA integrity_check(1)").Scan(&result); err != nil || result != "ok" {
		return invalid("The database inside this backup is damaged.")
	}
	return nil
}

// validate upgrades the private copy and checks its business content.
func (c *Candidate) validate(ctx context.Context) error {
	db, err := database.OpenScratch(c.path)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, database.LatestVersion()); err != nil {
		return fmt.Errorf("upgrade the backup: %w", err)
	}
	rows, err := db.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return err
	}
	broken := rows.Next()
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	if broken {
		return invalid("This file has records that refer to missing data.")
	}
	if err := core.Verify(ctx, db); err != nil {
		return invalid("This file failed the consistency check: %v.", err)
	}
	if err := db.QueryRowContext(ctx, "SELECT name FROM business_profiles").Scan(&c.Business); err != nil {
		return invalid("This file has no business profile.")
	}
	if c.Counts, _, err = countRows(ctx, db); err != nil {
		return err
	}
	// Move everything out of the write-ahead log, so that one file is complete.
	_, err = db.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
	return err
}

// Restore replaces the workspace with a candidate returned by Inspect. A safety
// backup is written first; without it nothing is replaced.
func (m *Manager) Restore(ctx context.Context, id string) (Info, error) {
	if _, err := auth.Authorize(ctx, auth.ManageData); err != nil {
		return Info{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.candidate == nil || m.candidate.ID != id || m.now().After(m.candidate.expires) {
		m.discard()
		return Info{}, invalid("This restore is no longer prepared. Choose the file again.")
	}
	safety, err := m.Create(ctx, "safety")
	if err != nil {
		return Info{}, fmt.Errorf("create a safety backup: %w", err)
	}
	if err := replace(ctx, m.service.DB(), m.candidate.path); err != nil {
		return safety, fmt.Errorf("restore: %w", err)
	}
	m.discard()
	return safety, nil
}

func replace(ctx context.Context, db *sql.DB, path string) (err error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "ATTACH DATABASE ? AS incoming", path); err != nil {
		return err
	}
	defer func() {
		_, detachErr := conn.ExecContext(context.WithoutCancel(ctx), "DETACH DATABASE incoming")
		err = errors.Join(err, detachErr)
	}()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	err = withoutTriggers(ctx, tx, func(tables map[string][]string) error {
		for table := range tables {
			if slices.Contains(local, table) {
				continue
			}
			if _, err := tx.ExecContext(ctx, "DELETE FROM main."+table); err != nil {
				return err
			}
		}
		for table, columns := range tables {
			if slices.Contains(local, table) {
				continue
			}
			list := strings.Join(columns, ", ")
			if _, err := tx.ExecContext(ctx, fmt.Sprintf("INSERT INTO main.%s (%s) SELECT %s FROM incoming.%s", table, list, list, table)); err != nil {
				return fmt.Errorf("%s: %w", table, err)
			}
		}
		// The local tables now belong to the owner that came with the data.
		for _, statement := range []string{"DELETE FROM main.mcp_requests", "UPDATE main.backups SET owner_id = (SELECT id FROM main.owners)", "UPDATE main.mcp_permissions SET owner_id = (SELECT id FROM main.owners)"} {
			if _, err := tx.ExecContext(ctx, statement); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return tx.Commit()
}

// withoutTriggers runs a bulk change with the immutability triggers removed and
// puts them back inside the same transaction. SQLite rolls back both.
func withoutTriggers(ctx context.Context, tx *sql.Tx, change func(tables map[string][]string) error) error {
	if _, err := tx.ExecContext(ctx, "PRAGMA defer_foreign_keys = ON"); err != nil {
		return err
	}
	triggers, err := pairs(ctx, tx, "SELECT name, sql FROM main.sqlite_schema WHERE type = 'trigger'")
	if err != nil {
		return err
	}
	for _, trigger := range triggers {
		if _, err := tx.ExecContext(ctx, "DROP TRIGGER main."+trigger[0]); err != nil {
			return err
		}
	}
	columns, err := pairs(ctx, tx, `SELECT m.name, c.name FROM main.sqlite_schema m JOIN pragma_table_info(m.name, 'main') c WHERE m.type = 'table' AND m.name NOT LIKE 'sqlite_%' ORDER BY m.name, c.cid`)
	if err != nil {
		return err
	}
	tables := map[string][]string{}
	for _, column := range columns {
		tables[column[0]] = append(tables[column[0]], column[1])
	}
	if err := change(tables); err != nil {
		return err
	}
	for _, trigger := range triggers {
		if _, err := tx.ExecContext(ctx, trigger[1]); err != nil {
			return err
		}
	}
	return nil
}

func pairs(ctx context.Context, tx *sql.Tx, query string) ([][2]string, error) {
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out [][2]string
	for rows.Next() {
		var pair [2]string
		if err := rows.Scan(&pair[0], &pair[1]); err != nil {
			return nil, err
		}
		out = append(out, pair)
	}
	return out, rows.Err()
}

type export struct {
	Format        string                      `json:"format"`
	FormatVersion int                         `json:"formatVersion"`
	AppVersion    string                      `json:"appVersion"`
	SchemaVersion int                         `json:"schemaVersion"`
	ExportedAt    string                      `json:"exportedAt"`
	Tables        map[string][]map[string]any `json:"tables"`
}

// Export writes every business record as readable JSON. Amounts are in minor
// units and *_micro values are scaled by one million, as in the database.
func (m *Manager) Export(ctx context.Context, out io.Writer) error {
	if _, err := auth.Authorize(ctx, auth.ManageData); err != nil {
		return err
	}
	tx, err := m.service.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	names, err := pairs(ctx, tx, "SELECT name, '' FROM sqlite_schema WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name")
	if err != nil {
		return err
	}
	data := export{dataFormat, formatVersion, config.Version, database.LatestVersion(), m.now().UTC().Format(time.RFC3339), map[string][]map[string]any{}}
	for _, name := range names {
		if slices.Contains(local, name[0]) {
			continue
		}
		if data.Tables[name[0]], err = dump(ctx, tx, name[0]); err != nil {
			return err
		}
	}
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", " ")
	return encoder.Encode(data)
}

func dump(ctx context.Context, tx *sql.Tx, table string) ([]map[string]any, error) {
	rows, err := tx.QueryContext(ctx, "SELECT * FROM "+table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for rows.Next() {
		values, targets := make([]any, len(columns)), make([]any, len(columns))
		for i := range values {
			targets[i] = &values[i]
		}
		if err := rows.Scan(targets...); err != nil {
			return nil, err
		}
		row := map[string]any{}
		for i, column := range columns {
			row[column] = values[i] // []byte becomes base64
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// build creates a database from a JSON export. The real schema validates every
// value through its strict types and check constraints.
func (c *Candidate) build(ctx context.Context, in io.Reader, staging string) error {
	var data export
	decoder := json.NewDecoder(in)
	decoder.UseNumber()
	if err := decoder.Decode(&data); err != nil {
		return invalid("This file is not a FastInvoice backup or data export.")
	}
	if err := checkVersions(data.Format, dataFormat, data.FormatVersion, data.SchemaVersion); err != nil {
		return err
	}
	c.CreatedAt, c.AppVersion = data.ExportedAt, data.AppVersion
	db, err := database.OpenScratch(c.path)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, data.SchemaVersion); err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	err = withoutTriggers(ctx, tx, func(tables map[string][]string) error {
		for table, rows := range data.Tables {
			columns, known := tables[table]
			if !known || slices.Contains(local, table) {
				return invalid("The export contains the unknown section %q.", table)
			}
			for number, row := range rows {
				if err := insert(ctx, tx, table, columns, row); err != nil {
					return invalid("Record %d in %q is not valid: %v.", number+1, table, err)
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return invalid("This file has records that refer to missing data.")
	}
	return nil
}

func insert(ctx context.Context, tx *sql.Tx, table string, columns []string, row map[string]any) error {
	var names []string
	var values []any
	for name, value := range row {
		if !slices.Contains(columns, name) {
			return fmt.Errorf("unknown field %q", name)
		}
		switch v := value.(type) {
		case json.Number:
			n, err := v.Int64()
			if err != nil {
				return fmt.Errorf("%s must be a whole number", name)
			}
			value = n
		case string:
			if table == "assets" && name == "data" {
				image, err := base64.StdEncoding.DecodeString(v)
				if err != nil {
					return errors.New("the image is damaged")
				}
				value = image
			}
		case nil:
		default:
			return fmt.Errorf("%s has an unexpected type", name)
		}
		names, values = append(names, name), append(values, value)
	}
	if len(names) == 0 {
		return errors.New("the record is empty")
	}
	_, err := tx.ExecContext(ctx, "INSERT INTO "+table+" ("+strings.Join(names, ", ")+") VALUES (?"+strings.Repeat(",?", len(names)-1)+")", values...)
	return err
}
