package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ihidzhov/invoice/internal/auth"
	"github.com/ihidzhov/invoice/internal/core"
	"github.com/ihidzhov/invoice/internal/database"
)

type workspace struct {
	*core.Service
	*Manager
	ctx context.Context
	db  *sql.DB
}

func open(t *testing.T) *workspace {
	t.Helper()
	dir := t.TempDir()
	db, err := database.Open(context.Background(), filepath.Join(dir, "fastinvoice.db"))
	check(t, err)
	service := core.New(db)
	ctx, err := service.LocalContext(context.Background(), auth.Web)
	check(t, err)
	folder := filepath.Join(dir, "backups")
	check(t, os.Mkdir(folder, 0o700))
	w := &workspace{service, New(service, folder), ctx, db}
	t.Cleanup(func() { w.Manager.Close(); db.Close() })
	return w
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// fill creates one issued, partially paid invoice with a receipt and a logo.
func (w *workspace) fill(t *testing.T, company string) {
	t.Helper()
	var logo bytes.Buffer
	check(t, png.Encode(&logo, image.NewGray(image.Rect(0, 0, 9, 9))))
	logoID, err := w.SaveLogo(w.ctx, logo.Bytes())
	check(t, err)
	check(t, w.SaveBusiness(w.ctx, core.Business{Name: company + " seller", LogoID: logoID}))
	client, err := w.SaveClient(w.ctx, core.Client{Type: "company", Name: "Ann", Company: company, Currency: "EUR", Terms: 14, BillingAddress: core.Address{Line1: "ул. Граф Игнатиев 1"}})
	check(t, err)
	in, err := w.NewInput(w.ctx, core.Invoices, client, "")
	check(t, err)
	in.Items = []core.ItemInput{{Description: "Work", Quantity: "1.5", Unit: "hour", Price: "99.99", DiscountKind: "percent", Discount: "10", Tax: "20"}}
	invoice, err := w.SaveDocument(w.ctx, core.Invoices, in, true)
	check(t, err)
	payment, err := w.RecordPayment(w.ctx, core.PaymentInput{InvoiceID: invoice, Amount: "50", Method: "Credit Card", Date: in.Date})
	check(t, err)
	_, err = w.CreateReceipt(w.ctx, core.ReceiptInput{PaymentID: payment, Template: "Modern", Paper: "A4"})
	check(t, err)
}

func (w *workspace) companies(t *testing.T) string {
	t.Helper()
	ctx, err := w.LocalContext(context.Background(), auth.Web)
	check(t, err)
	list, err := w.Clients(ctx, core.Filter{Activity: "all"})
	check(t, err)
	var names []string
	for _, c := range list.Rows {
		names = append(names, c.Company)
	}
	return strings.Join(names, ",")
}

func (w *workspace) file(t *testing.T) []byte {
	t.Helper()
	info, err := w.Create(w.ctx, "manual")
	check(t, err)
	_, path, err := w.File(w.ctx, info.ID)
	check(t, err)
	data, err := os.ReadFile(path)
	check(t, err)
	return data
}

func TestBackupRoundTripIntoAnotherWorkspace(t *testing.T) {
	source, target := open(t), open(t)
	source.fill(t, "Източник")
	target.fill(t, "Target")
	check(t, target.SaveMCPPermissions(target.ctx, core.MCPPermissions{Enabled: true, Read: true}))

	var exported bytes.Buffer
	check(t, source.Export(source.ctx, &exported))
	for name, data := range map[string][]byte{"backup": source.file(t), "export": exported.Bytes()} {
		candidate, err := target.Inspect(target.ctx, name, bytes.NewReader(data))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if candidate.Business != "Източник seller" || candidate.Counts[2] != (Count{"Invoices", 1}) {
			t.Errorf("%s: candidate %+v", name, candidate)
		}
		ctx, err := target.LocalContext(context.Background(), auth.Web)
		check(t, err)
		safety, err := target.Restore(ctx, candidate.ID)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := target.companies(t); got != "Източник" {
			t.Errorf("%s: restored clients %q", name, got)
		}
		ctx, err = target.LocalContext(context.Background(), auth.Web)
		check(t, err)
		if list, err := target.History(ctx); err != nil || list[0].ID != safety.ID || list[0].Kind != "safety" {
			t.Errorf("%s: history %+v, %v", name, list, err)
		}
		if p, err := target.MCPPermissions(ctx); err != nil || p != (core.MCPPermissions{Enabled: true, Read: true}) {
			t.Errorf("%s: permissions changed to %+v, %v", name, p, err)
		}
		check(t, core.Verify(ctx, target.db))
		if _, err := target.db.Exec("DELETE FROM invoices"); err == nil {
			t.Errorf("%s: the immutability triggers are gone", name)
		}
		if _, err := target.Restore(ctx, candidate.ID); err == nil {
			t.Errorf("%s: the same candidate was restored twice", name)
		}
		// Undo with the safety backup, which must hold the previous data.
		_, path, err := target.File(ctx, safety.ID)
		check(t, err)
		file, err := os.Open(path)
		check(t, err)
		candidate, err = target.Inspect(ctx, "safety", file)
		file.Close()
		check(t, err)
		_, err = target.Restore(ctx, candidate.ID)
		check(t, err)
		if got := target.companies(t); got != "Target" {
			t.Errorf("%s: undo gave %q", name, got)
		}
	}
	if leftovers, _ := filepath.Glob(filepath.Join(target.Dir(), ".staging-*")); len(leftovers) != 0 {
		t.Errorf("staging folders left behind: %v", leftovers)
	}
}

// repack rebuilds a backup with a changed database and a matching checksum.
func repack(t *testing.T, data []byte, change func(db *sql.DB), edit func(*manifest)) []byte {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	check(t, err)
	dir := t.TempDir()
	path := filepath.Join(dir, "x.db")
	var info manifest
	for _, file := range reader.File {
		in, err := file.Open()
		check(t, err)
		body, err := io.ReadAll(in)
		check(t, err)
		if file.Name == manifestEntry {
			check(t, json.Unmarshal(body, &info))
		} else {
			check(t, os.WriteFile(path, body, 0o600))
		}
	}
	if change != nil {
		db, err := database.OpenScratch(path)
		check(t, err)
		change(db)
		_, err = db.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
		check(t, err)
		db.Close()
	}
	info.SHA256, err = hashFile(path)
	check(t, err)
	if edit != nil {
		edit(&info)
	}
	out := filepath.Join(dir, "out.zip")
	check(t, pack(out, path, info))
	result, err := os.ReadFile(out)
	check(t, err)
	return result
}

func TestRejectsUnusableFiles(t *testing.T) {
	w := open(t)
	w.fill(t, "Acme")
	good := w.file(t)
	exec := func(statement string) func(*sql.DB) {
		return func(db *sql.DB) {
			if _, err := db.Exec(statement); err != nil {
				t.Fatalf("%s: %v", statement, err)
			}
		}
	}
	withEntry := func(name string) []byte {
		var out bytes.Buffer
		archive := zip.NewWriter(&out)
		entry, err := archive.Create(name)
		check(t, err)
		entry.Write([]byte("x"))
		check(t, archive.Close())
		return out.Bytes()
	}
	var exported bytes.Buffer
	check(t, w.Export(w.ctx, &exported))
	truncated := append([]byte{}, good[:len(good)/2]...)
	for name, c := range map[string]struct {
		data []byte
		want string
	}{
		"empty":              {nil, "not a FastInvoice"},
		"text":               {[]byte("hello"), "not a FastInvoice"},
		"other json":         {[]byte(`{"version":1}`), "not a FastInvoice"},
		"truncated":          {truncated, "damaged"},
		"path traversal":     {withEntry("../../evil.db"), "not a FastInvoice backup"},
		"checksum":           {repack(t, good, nil, func(m *manifest) { m.SHA256 = "00" }), "checksum"},
		"newer format":       {repack(t, good, nil, func(m *manifest) { m.FormatVersion = 99 }), "newer version"},
		"newer schema":       {repack(t, good, nil, func(m *manifest) { m.SchemaVersion = 99 }), "newer version"},
		"extra trigger":      {repack(t, good, exec("CREATE TRIGGER x AFTER INSERT ON clients BEGIN DELETE FROM clients; END"), nil), "unexpected structure"},
		"extra table":        {repack(t, good, exec("CREATE TABLE x (y)"), nil), "unexpected structure"},
		"changed totals":     {repack(t, good, exec("PRAGMA ignore_check_constraints=1; UPDATE quotes SET total = 1; UPDATE document_sequences SET next = 5; INSERT INTO owners VALUES ('x','x','x')"), nil), "one workspace"},
		"broken reference":   {repack(t, good, exec("PRAGMA foreign_keys=0; UPDATE clients SET owner_id = 'nobody'"), nil), "missing data"},
		"export bad total":   {bytes.Replace(exported.Bytes(), []byte(`"subtotal": 14999`), []byte(`"subtotal": 14998`), 1), "do not match"},
		"export bad section": {bytes.Replace(exported.Bytes(), []byte(`"clients": [`), []byte(`"sqlite_schema": [`), 1), "unknown section"},
		"export bad type":    {bytes.Replace(exported.Bytes(), []byte(`"terms": 14`), []byte(`"terms": "x"`), 1), "not valid"},
	} {
		_, err := w.Inspect(w.ctx, name, bytes.NewReader(c.data))
		var invalid *InvalidError
		if !errors.As(err, &invalid) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", name, err, c.want)
		}
	}
	if got := w.companies(t); got != "Acme" {
		t.Errorf("the workspace changed to %q", got)
	}
}

func TestScheduleAndRetention(t *testing.T) {
	w := open(t)
	now := time.Now()
	w.now = func() time.Time { return now }
	count := func(kind string) (n int) {
		list, err := w.History(w.ctx)
		check(t, err)
		for _, info := range list {
			if info.Kind == kind && !info.Missing {
				n++
			}
		}
		return n
	}
	check(t, w.RunScheduled(w.ctx))
	if count("automatic") != 0 {
		t.Error("a backup ran although the schedule is manual")
	}
	check(t, w.UpdatePreferences(w.ctx, func(p *core.Preferences) { p.BackupFrequency, p.BackupRetention = "daily", 2 }))
	_, err := w.Create(w.ctx, "manual")
	check(t, err)
	for _, step := range []struct {
		after time.Duration
		want  int
	}{{0, 1}, {time.Hour, 1}, {24 * time.Hour, 2}, {24 * time.Hour, 2}, {24 * time.Hour, 2}} {
		now = now.Add(step.after)
		check(t, w.RunScheduled(w.ctx))
		if got := count("automatic"); got != step.want {
			t.Errorf("after %s: %d automatic backups, want %d", step.after, got, step.want)
		}
	}
	files, _ := os.ReadDir(w.Dir())
	if len(files) != 3 || count("manual") != 1 {
		t.Errorf("%d files, %d manual", len(files), count("manual"))
	}
}

func TestBackupNeedsPermission(t *testing.T) {
	w := open(t)
	ctx, err := w.LocalContext(context.Background(), auth.MCP)
	check(t, err)
	if _, err := w.Create(ctx, "manual"); !errors.Is(err, auth.ErrForbidden) {
		t.Errorf("create through MCP: %v", err)
	}
	if err := w.Export(ctx, io.Discard); !errors.Is(err, auth.ErrForbidden) {
		t.Errorf("export through MCP: %v", err)
	}
	if _, err := w.Inspect(ctx, "", strings.NewReader("")); !errors.Is(err, auth.ErrForbidden) {
		t.Errorf("restore through MCP: %v", err)
	}
}

func TestRestoresBackupOfVersion1(t *testing.T) {
	w, dir := open(t), t.TempDir()
	snapshot, archive := filepath.Join(dir, "old.db"), filepath.Join(dir, "old.zip")
	old, err := database.OpenScratch(snapshot)
	check(t, err)
	check(t, database.Migrate(w.ctx, old, 1))
	for _, statement := range []string{
		"INSERT INTO owners VALUES ('o', 'Local', '2026-01-01T00:00:00Z')",
		"INSERT INTO business_profiles (owner_id, name, address, updated_at) VALUES ('o', 'Old Studio', 'Street 1', '2026-01-01T00:00:00Z')",
		"INSERT INTO clients (id, owner_id, type, name, country, currency, terms, created_at, updated_at) VALUES ('c', 'o', 'individual', 'Ann', 'Canada', 'CAD', 14, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')",
		"PRAGMA wal_checkpoint(TRUNCATE)",
	} {
		_, err := old.Exec(statement)
		check(t, err)
	}
	check(t, old.Close())
	hash, err := hashFile(snapshot)
	check(t, err)
	check(t, pack(archive, snapshot, manifest{backupFormat, formatVersion, "0.2.0", 1, "2026-01-01T00:00:00Z", hash}))
	file, err := os.Open(archive)
	check(t, err)
	defer file.Close()
	candidate, err := w.Inspect(w.ctx, "old.zip", file)
	check(t, err)
	_, err = w.Restore(w.ctx, candidate.ID)
	check(t, err)
	ctx, err := w.LocalContext(context.Background(), auth.Web)
	check(t, err)
	list, err := w.Clients(ctx, core.Filter{})
	check(t, err)
	settings, err := w.Settings(ctx)
	check(t, err)
	if list.Total != 1 || list.Rows[0].BillingAddress.Country != "Canada" || settings.Business.Address.Line1 != "Street 1" || settings.Paper != "A4" {
		t.Errorf("restored %+v, %+v", list.Rows, settings.Business)
	}
}
