package core

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	_ "image/jpeg" // logo formats
	_ "image/png"
	"slices"
	"strings"
	"time"

	_ "golang.org/x/image/webp"

	"github.com/ihidzhov/invoice/internal/auth"
	"github.com/ihidzhov/invoice/internal/format"
	"github.com/ihidzhov/invoice/internal/money"
)

// Business is the profile shown on documents. It is also the snapshot format
// stored with finalized documents.
type Business struct {
	Name          string  `json:"name"`
	Email         string  `json:"email"`
	Phone         string  `json:"phone"`
	Website       string  `json:"website"`
	Address       Address `json:"address"`
	ReturnAddress string  `json:"returnAddress"`
	TaxID         string  `json:"taxId"`
	DBA           string  `json:"dba"`
	SalesTaxID    string  `json:"salesTaxId"`
	// These control what appears on documents.
	ShowLegalName  bool   `json:"showLegalName"`
	ShowDBA        bool   `json:"showDba"`
	ShowTaxID      bool   `json:"showTaxId"`
	ShowSalesTaxID bool   `json:"showSalesTaxId"`
	LogoID         string `json:"logoId"`
}

// DisplayName is the name that heads a document.
func (b Business) DisplayName() string {
	if b.DBA != "" && b.ShowDBA {
		return b.DBA
	}
	return b.Name
}

// Preferences are stored one row per field in the settings table.
type Preferences struct {
	Currency        string `json:"currency"`
	Template        string `json:"template"`
	Paper           string `json:"paper"`
	Theme           string `json:"theme"`
	Locale          string `json:"locale"`
	DateFormat      string `json:"dateFormat"`
	Timezone        string `json:"timezone"`
	Accent          string `json:"accent"`
	DocumentAccent  string `json:"documentAccent"`
	TaxMode         string `json:"taxMode"`
	TaxLabel        string `json:"taxLabel"`
	ShippingTax     string `json:"shippingTax"` // default treatment, see TaxChoice
	Terms           int    `json:"terms"`
	Notes           string `json:"notes"`
	Conditions      string `json:"conditions"`
	Instructions    string `json:"instructions"`
	Bank            string `json:"bank"`
	NumberFormat    string `json:"numberFormat"`
	BackupFrequency string `json:"backupFrequency"`
	BackupRetention int    `json:"backupRetention"`
	SetupDone       bool   `json:"setupDone"`
}

type TaxRate struct {
	Name string        `json:"name"`
	Rate money.Decimal `json:"rate"`
}

type Sequence struct {
	Prefix string `json:"prefix"`
	Next   int64  `json:"next"`
}

type Settings struct {
	Preferences
	Business  Business
	Taxes     []TaxRate
	Methods   []string
	Sequences map[Kind]Sequence
}

var (
	Templates       = []string{"Classic", "Modern", "Minimal", "Corporate", "Compact"}
	Papers          = []string{"A4", "Letter"}
	Accents         = [][2]string{{"#2065df", "Blue"}, {"#065e77", "Teal"}, {"#5540a8", "Indigo"}, {"#3e5b7a", "Slate"}}
	DocumentAccents = [][2]string{{"#174d9b", "Blue"}, {"#146156", "Teal"}, {"#273343", "Charcoal"}, {"#71354b", "Burgundy"}}
)

func defaultPreferences() Preferences {
	zone := time.Local.String()
	if zone == "Local" {
		zone = "UTC"
	}
	return Preferences{Currency: "USD", Template: "Modern", Paper: "Letter", Theme: "light", Locale: "en-US", DateFormat: "mdy", Timezone: zone,
		Accent: "#2065df", DocumentAccent: "#174d9b", TaxMode: money.Exclusive, TaxLabel: "Sales Tax", Terms: 30, Notes: "Thank you for your business.",
		Instructions: "Please include the document number with your payment.", NumberFormat: "{prefix}-{number}",
		BackupFrequency: "manual", BackupRetention: 10}
}

func (p Preferences) Formatter() format.Formatter {
	return format.Formatter{Locale: p.Locale, DateStyle: p.DateFormat}
}

func (p Preferences) Location() *time.Location {
	if zone, err := time.LoadLocation(p.Timezone); err == nil {
		return zone
	}
	return time.UTC
}

func (p Preferences) today(now time.Time) string { return now.In(p.Location()).Format(time.DateOnly) }

func loadPreferences(ctx context.Context, q querier, owner string) (Preferences, error) {
	prefs := defaultPreferences()
	rows, err := q.QueryContext(ctx, "SELECT key, value FROM settings WHERE owner_id = ?", owner)
	if err != nil {
		return prefs, err
	}
	defer rows.Close()
	stored := map[string]json.RawMessage{}
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return prefs, err
		}
		stored[key] = json.RawMessage(value)
	}
	if err := rows.Err(); err != nil {
		return prefs, err
	}
	body, err := json.Marshal(stored)
	if err != nil {
		return prefs, err
	}
	return prefs, json.Unmarshal(body, &prefs)
}

func (t *tx) savePreferences(prefs Preferences) error {
	body, err := json.Marshal(prefs)
	if err != nil {
		return err
	}
	values := map[string]json.RawMessage{}
	if err := json.Unmarshal(body, &values); err != nil {
		return err
	}
	for key, value := range values {
		if err := t.exec("INSERT INTO settings VALUES (?, ?, ?) ON CONFLICT DO UPDATE SET value = excluded.value", t.owner, key, string(value)); err != nil {
			return err
		}
	}
	return nil
}

func loadBusiness(ctx context.Context, q querier, owner string) (b Business, err error) {
	err = q.QueryRowContext(ctx, "SELECT name, email, phone, website, return_address, tax_id, coalesce(logo_id, ''), dba, sales_tax_id, show_legal_name, show_dba, show_tax_id, show_sales_tax_id, "+addressColumns+" FROM business_profiles WHERE owner_id = ?", owner).
		Scan(append([]any{&b.Name, &b.Email, &b.Phone, &b.Website, &b.ReturnAddress, &b.TaxID, &b.LogoID, &b.DBA, &b.SalesTaxID, &b.ShowLegalName, &b.ShowDBA, &b.ShowTaxID, &b.ShowSalesTaxID}, b.Address.targets()...)...)
	return b, err
}

// Settings returns the complete configuration.
func (s *Service) Settings(ctx context.Context) (Settings, error) {
	actor, err := auth.Authorize(ctx, auth.Read)
	if err != nil {
		return Settings{}, err
	}
	return loadSettings(ctx, s.db, actor.OwnerID)
}

func loadSettings(ctx context.Context, q querier, owner string) (Settings, error) {
	var out Settings
	var err error
	if out.Preferences, err = loadPreferences(ctx, q, owner); err != nil {
		return out, err
	}
	if out.Business, err = loadBusiness(ctx, q, owner); err != nil {
		return out, err
	}
	rows, err := q.QueryContext(ctx, "SELECT name, rate_micro FROM tax_rates WHERE owner_id = ? ORDER BY position", owner)
	if out.Taxes, err = collect(rows, err, func(r *sql.Rows) (v TaxRate, err error) { err = r.Scan(&v.Name, &v.Rate); return }); err != nil {
		return out, err
	}
	rows, err = q.QueryContext(ctx, "SELECT name FROM payment_methods WHERE owner_id = ? ORDER BY position", owner)
	if out.Methods, err = collect(rows, err, func(r *sql.Rows) (v string, err error) { err = r.Scan(&v); return }); err != nil {
		return out, err
	}
	rows, err = q.QueryContext(ctx, "SELECT kind, prefix, next FROM document_sequences WHERE owner_id = ?", owner)
	type entry struct {
		kind Kind
		Sequence
	}
	entries, err := collect(rows, err, func(r *sql.Rows) (v entry, err error) { err = r.Scan(&v.kind, &v.Prefix, &v.Next); return })
	out.Sequences = map[Kind]Sequence{}
	for _, e := range entries {
		out.Sequences[e.kind] = e.Sequence
	}
	return out, err
}

// Today is the current calendar date in the business timezone.
func (s *Service) Today(ctx context.Context) (string, error) {
	actor, err := auth.Authorize(ctx, auth.Read)
	if err != nil {
		return "", err
	}
	prefs, err := loadPreferences(ctx, s.db, actor.OwnerID)
	return prefs.today(s.now()), err
}

// Asset is a stored image.
type Asset struct {
	MIME string
	Data []byte
}

const MaxLogoBytes = 400_000

// SaveLogo validates an uploaded image by decoding it and stores it once per
// distinct content. Stored assets never change, so documents can refer to them.
func (s *Service) SaveLogo(ctx context.Context, data []byte) (string, error) {
	if len(data) > MaxLogoBytes {
		return "", invalid("logo", "Choose a PNG, JPEG or WebP logo up to 400 KB.")
	}
	config, kind, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", invalid("logo", "Choose a PNG, JPEG or WebP logo up to 400 KB.")
	}
	if config.Width < 1 || config.Height < 1 || config.Width > 4000 || config.Height > 4000 {
		return "", invalid("logo", "The logo can be at most 4000 pixels wide and high.")
	}
	if _, _, err := image.Decode(bytes.NewReader(data)); err != nil {
		return "", invalid("logo", "The logo file is damaged. Choose another image.")
	}
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	var id string
	err = s.write(ctx, auth.WriteDrafts, func(t *tx) error {
		err := t.scan("SELECT id FROM assets WHERE owner_id = ? AND sha256 = ?", []any{t.owner, hash}, &id)
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		id = newID()
		return t.exec("INSERT INTO assets VALUES (?,?,?,?,?,?,?,?)", id, t.owner, hash, "image/"+kind, config.Width, config.Height, data, t.stamp)
	})
	return id, err
}

func (s *Service) Asset(ctx context.Context, id string) (a Asset, err error) {
	actor, err := auth.Authorize(ctx, auth.Read)
	if err != nil {
		return a, err
	}
	err = s.db.QueryRowContext(ctx, "SELECT mime, data FROM assets WHERE id = ? AND owner_id = ?", id, actor.OwnerID).Scan(&a.MIME, &a.Data)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return a, err
}

func cleanBusiness(b Business) (Business, error) {
	e := &ValidationError{}
	b.Name = e.line("name", "Legal business name", b.Name, 200, true)
	b.DBA = e.line("dba", "DBA name", b.DBA, 200, false)
	b.Email = e.email("email", b.Email)
	b.Phone = e.line("phone", "Phone", b.Phone, 60, false)
	b.Website = e.website("website", b.Website)
	b.Address = e.address("", b.Address)
	b.ReturnAddress = e.text("returnAddress", "Mailing address", b.ReturnAddress, 1000, false)
	b.TaxID = e.identifier("taxId", "EIN / Business Tax ID", b.TaxID)
	b.SalesTaxID = e.identifier("salesTaxId", "Sales tax registration number", b.SalesTaxID)
	return b, e.err()
}

func (t *tx) saveBusiness(b Business) error {
	b, err := cleanBusiness(b)
	if err != nil {
		return err
	}
	if err := t.checkAsset(b.LogoID); err != nil {
		return err
	}
	if err := t.exec(`UPDATE business_profiles SET name=?, email=?, phone=?, website=?, return_address=?, tax_id=?, logo_id=nullif(?,''), updated_at=?,
		dba=?, sales_tax_id=?, show_legal_name=?, show_dba=?, show_tax_id=?, show_sales_tax_id=?, line1=?, line2=?, city=?, state=?, postal_code=?, country=? WHERE owner_id=?`,
		append(append([]any{b.Name, b.Email, b.Phone, b.Website, b.ReturnAddress, b.TaxID, b.LogoID, t.stamp, b.DBA, b.SalesTaxID, b.ShowLegalName, b.ShowDBA, b.ShowTaxID, b.ShowSalesTaxID},
			b.Address.values()...), t.owner)...); err != nil {
		return err
	}
	return t.log("updated", "business", "", "", "Business profile")
}

func (t *tx) checkAsset(id string) error {
	if id == "" {
		return nil
	}
	var n int
	if err := t.scan("SELECT 1 FROM assets WHERE id = ? AND owner_id = ?", []any{id, t.owner}, &n); err != nil {
		return invalid("logo", "The logo is no longer available. Upload it again.")
	}
	return nil
}

func (s *Service) SaveBusiness(ctx context.Context, b Business) error {
	return s.write(ctx, auth.Configure, func(t *tx) error { return t.saveBusiness(b) })
}

func accentValues(options [][2]string) (values []string) {
	for _, option := range options {
		values = append(values, option[0])
	}
	return values
}

func validatePreferences(p *Preferences) error {
	e := &ValidationError{}
	p.Currency = e.choice("currency", "currency", p.Currency, money.Currencies...)
	p.Template = e.choice("template", "template", p.Template, Templates...)
	p.Paper = e.choice("paper", "paper size", p.Paper, Papers...)
	p.Theme = e.choice("theme", "theme", p.Theme, "light", "dark", "system")
	p.DateFormat = e.choice("dateFormat", "date format", p.DateFormat, "mdy", "dmy", "medium", "short", "iso")
	p.TaxMode = e.choice("taxMode", "tax treatment", p.TaxMode, money.Exclusive, money.Inclusive)
	if p.TaxLabel = e.line("taxLabel", "Tax label", p.TaxLabel, 30, true); strings.Contains(p.TaxLabel, "|") {
		e.add("taxLabel", "The tax label cannot contain a vertical bar.")
	}
	if name, rate := SplitTax(p.ShippingTax); p.ShippingTax != "" {
		clean, parsed := e.tax("shippingTax", "Shipping tax", name, rate, p.TaxLabel)
		p.ShippingTax = TaxChoice(clean, parsed)
	}
	p.Accent = e.choice("accent", "workspace accent", p.Accent, accentValues(Accents)...)
	p.DocumentAccent = e.choice("documentAccent", "document accent", p.DocumentAccent, accentValues(DocumentAccents)...)
	p.BackupFrequency = e.choice("frequency", "backup schedule", p.BackupFrequency, "manual", "daily", "weekly")
	if !format.ValidLocale(p.Locale) {
		e.add("locale", "Choose a valid number format.")
	}
	if _, err := time.LoadLocation(p.Timezone); err != nil || p.Timezone == "" || p.Timezone == "Local" {
		e.add("timezone", "Choose a valid timezone.")
	}
	if p.BackupRetention < 1 || p.BackupRetention > 365 {
		e.add("retention", "Keep between 1 and 365 automatic backups.")
	}
	p.Terms = e.days("terms", "Payment terms", p.Terms)
	p.Notes = e.text("notes", "Default notes", p.Notes, 5000, false)
	p.Conditions = e.text("conditions", "Default terms and conditions", p.Conditions, 10000, false)
	p.Instructions = e.text("instructions", "Payment instructions", p.Instructions, 5000, false)
	p.Bank = e.text("bank", "Bank details", p.Bank, 5000, false)
	p.NumberFormat = e.line("numberFormat", "Numbering format", p.NumberFormat, 30, true)
	rest := strings.NewReplacer("{number}", "", "{prefix}", "", "{year}", "").Replace(p.NumberFormat)
	if !strings.Contains(p.NumberFormat, "{number}") || strings.ContainsAny(rest, "{}") {
		e.add("numberFormat", "Use {number} and only the supported numbering tokens.")
	}
	return e.err()
}

// UpdatePreferences changes preferences through a callback, so that a form can
// submit only its own fields.
func (s *Service) UpdatePreferences(ctx context.Context, change func(*Preferences)) error {
	return s.write(ctx, auth.Configure, func(t *tx) error { return t.updatePreferences(change) })
}

func (t *tx) updatePreferences(change func(*Preferences)) error {
	prefs, err := loadPreferences(t.ctx, t, t.owner)
	if err != nil {
		return err
	}
	before := prefs
	change(&prefs)
	if err := validatePreferences(&prefs); err != nil {
		return err
	}
	if before == prefs {
		return nil
	}
	if err := t.savePreferences(prefs); err != nil {
		return err
	}
	before.Theme = prefs.Theme
	if before == prefs { // switching the theme is not a business event
		return nil
	}
	return t.log("updated", "settings", "", "", "Settings")
}

// SaveDocumentSettings stores document defaults and numbering sequences.
func (s *Service) SaveDocumentSettings(ctx context.Context, change func(*Preferences), sequences map[Kind]Sequence) error {
	return s.write(ctx, auth.Configure, func(t *tx) error {
		if err := t.updatePreferences(change); err != nil {
			return err
		}
		e := &ValidationError{}
		for _, kind := range Kinds {
			sequence, ok := sequences[kind]
			if !ok {
				continue
			}
			sequence.Prefix = e.line("prefix_"+string(kind), kind.Title()+" prefix", sequence.Prefix, 12, true)
			if strings.ContainsAny(sequence.Prefix, "{}") {
				e.add("prefix_"+string(kind), "A prefix cannot contain braces.")
			}
			if sequence.Next < 1 || sequence.Next > 999_999_999 {
				e.add("next_"+string(kind), "The next %s number must be between 1 and 999999999.", kind.Noun())
			}
			if len(e.Problems) > 0 {
				continue
			}
			if err := t.exec("UPDATE document_sequences SET prefix = ?, next = ? WHERE owner_id = ? AND kind = ?", sequence.Prefix, sequence.Next, t.owner, kind); err != nil {
				return err
			}
		}
		return e.err()
	})
}

// SaveTaxes replaces the list of suggested tax rates. Documents store their own
// rate, so this never changes existing records.
func (s *Service) SaveTaxes(ctx context.Context, change func(*Preferences), taxes []TaxRate) error {
	return s.write(ctx, auth.Configure, func(t *tx) error {
		if err := t.updatePreferences(change); err != nil {
			return err
		}
		if err := t.exec("DELETE FROM tax_rates WHERE owner_id = ?", t.owner); err != nil {
			return err
		}
		e := &ValidationError{}
		if len(taxes) > 50 {
			e.add("taxes", "Enter at most 50 tax rates.")
		}
		for i, tax := range taxes {
			name := e.line("taxes", "Tax name", tax.Name, 60, true)
			if strings.Contains(name, "|") {
				e.add("taxes", "A tax name cannot contain a vertical bar.")
			}
			if tax.Rate < 0 || tax.Rate > money.Hundred {
				e.add("taxes", "Each tax must have a percentage from 0 to 100.")
			}
			if len(e.Problems) > 0 {
				return e
			}
			if err := t.exec("INSERT INTO tax_rates VALUES (?,?,?,?)", t.owner, i, name, tax.Rate); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) SavePaymentSettings(ctx context.Context, methods []string, bank, instructions string) error {
	return s.write(ctx, auth.Configure, func(t *tx) error {
		if err := t.updatePreferences(func(p *Preferences) { p.Bank, p.Instructions = bank, instructions }); err != nil {
			return err
		}
		e := &ValidationError{}
		var clean []string
		for _, method := range methods {
			if method = e.line("methods", "Payment method", method, 60, false); method != "" && !slices.Contains(clean, method) {
				clean = append(clean, method)
			}
		}
		if len(clean) == 0 || len(clean) > 50 {
			e.add("methods", "Enter between 1 and 50 payment methods.")
		}
		if err := e.err(); err != nil {
			return err
		}
		if err := t.exec("DELETE FROM payment_methods WHERE owner_id = ?", t.owner); err != nil {
			return err
		}
		for i, method := range clean {
			if err := t.exec("INSERT INTO payment_methods VALUES (?,?,?)", t.owner, i, method); err != nil {
				return err
			}
		}
		return nil
	})
}

// CompleteSetup stores the onboarding answers in one transaction.
func (s *Service) CompleteSetup(ctx context.Context, b Business, change func(*Preferences)) error {
	return s.write(ctx, auth.Configure, func(t *tx) error {
		if err := t.saveBusiness(b); err != nil {
			return err
		}
		return t.updatePreferences(func(p *Preferences) { change(p); p.SetupDone = true })
	})
}
