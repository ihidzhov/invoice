package httpui

import (
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/ihidzhov/invoice/internal/core"
	"github.com/ihidzhov/invoice/internal/document"
	"github.com/ihidzhov/invoice/internal/format"
	"github.com/ihidzhov/invoice/internal/money"
)

var sections = [][2]string{{"business", "Business profile"}, {"general", "General"}, {"documents", "Documents"}, {"taxes", "Taxes"}, {"methods", "Payment methods"}, {"appearance", "Appearance"}, {"about", "About"}}

type settingsView struct {
	Section, Title string
	Tabs           []tab
	Form           Form
	Paper          *document.Paper
	Version        string
}

func businessFields(b core.Business, minimal bool) []Field {
	fields := []Field{required(textField("name", "Business name", b.Name)), typed("email", textField("email", "Email", b.Email)), typed("tel", textField("phone", "Phone", b.Phone))}
	if !minimal {
		fields = append(fields, typed("url", textField("website", "Website", b.Website)))
	}
	fields = append(fields, wide(area("address", "Business address", b.Address)))
	if !minimal {
		fields = append(fields, wide(area("returnAddress", "Mailing address", b.ReturnAddress)))
	}
	fields = append(fields, textField("taxId", "Tax identification", b.TaxID),
		help("PNG, JPEG or WebP up to 400 KB.", attrs(typed("file", textField("logo", "Logo", "")), "accept", "image/png,image/jpeg,image/webp")))
	if b.LogoID != "" {
		fields = append(fields, checkbox("removeLogo", "Remove current logo", false))
	}
	return fields
}

func documentDefaults(s core.Settings) []Field {
	currency := currencyField(s.Currency)
	currency.Label = "Default currency"
	return []Field{currency, selectField("template", "Default template", s.Template, plain(core.Templates...)...), selectField("paper", "Paper size", s.Paper, paperOptions...),
		numberField("terms", "Default payment terms (days)", strconv.Itoa(s.Terms), "max", "365", "step", "1")}
}

func settingsFields(section string, s core.Settings) []Field {
	switch section {
	case "business":
		return businessFields(s.Business, false)
	case "general":
		currency := currencyField(s.Currency)
		currency.Label = "Default currency"
		var locales []Option
		for _, locale := range format.Locales {
			locales = append(locales, Option{locale.Code, locale.Label})
		}
		zones := []Option{{s.Timezone, s.Timezone}}
		if s.Timezone != "UTC" {
			zones = append(zones, Option{"UTC", "UTC"})
		}
		return []Field{selectField("language", "Interface language", "en", Option{"en", "English"}), selectField("locale", "Number format", s.Locale, locales...),
			selectField("dateFormat", "Date format", s.DateFormat, Option{"medium", "Month, day and year"}, Option{"short", "Numeric short date"}, Option{"iso", "ISO (YYYY-MM-DD)"}),
			attrs(selectField("timezone", "Business timezone", s.Timezone, zones...), "data-timezones", ""), currency,
			selectField("theme", "Theme", s.Theme, Option{"light", "Light"}, Option{"dark", "Dark"}, Option{"system", "Match device"})}
	case "documents":
		fields := append(documentDefaults(s), wide(help("Use {number} and optionally {prefix} and {year}.", attrs(required(textField("numberFormat", "Numbering format", s.NumberFormat)), "maxlength", "30"))))
		for _, kind := range core.Kinds {
			sequence := s.Sequences[kind]
			fields = append(fields, attrs(required(textField("prefix_"+string(kind), kind.Title()+" prefix", sequence.Prefix)), "maxlength", "12"),
				numberField("next_"+string(kind), "Next "+kind.Noun()+" number", strconv.FormatInt(sequence.Next, 10), "min", "1", "max", "999999999", "step", "1"))
		}
		return append(fields, wide(area("notes", "Default notes", s.Notes)), wide(area("conditions", "Default terms and conditions", s.Conditions)))
	case "taxes":
		var lines []string
		for _, tax := range s.Taxes {
			lines = append(lines, tax.Name+" | "+tax.Rate.String())
		}
		return []Field{selectField("taxMode", "Tax treatment", s.TaxMode, Option{money.Exclusive, "Exclusive (tax added)"}, Option{money.Inclusive, "Inclusive (tax included)"}),
			wide(help("Enter one tax per line as name | percentage. Example: Sales tax | 8.25", area("taxes", "Tax rates", strings.Join(lines, "\n"))))}
	case "methods":
		return []Field{wide(help("Enter one payment method per line.", area("methods", "Payment methods", strings.Join(s.Methods, "\n")))),
			wide(area("bank", "Bank accounts and details", s.Bank)), wide(area("instructions", "Payment instructions", s.Instructions))}
	case "appearance":
		return []Field{selectField("accent", "Workspace accent", s.Accent, labelledPairs(core.Accents)...), selectField("documentAccent", "Document accent", s.DocumentAccent, labelledPairs(core.DocumentAccents)...),
			selectField("template", "Default template", s.Template, plain(core.Templates...)...), selectField("paper", "Paper size", s.Paper, paperOptions...)}
	}
	return nil
}

func (s *Server) settingsRender(w http.ResponseWriter, r *http.Request, section string, problem error) error {
	settings, _, err := s.preferences(r)
	if err != nil {
		return err
	}
	view := settingsView{Section: section, Version: appVersion()}
	for _, entry := range sections {
		view.Tabs = append(view.Tabs, tab{entry[1], "/settings/" + entry[0], entry[0] == section})
		if entry[0] == section {
			view.Title = entry[1]
		}
	}
	if view.Title == "" {
		return core.ErrNotFound
	}
	view.Form = Form{Action: "/settings/" + section, Panel: view.Title, Submit: "Save settings", Class: "directory-form", Fields: settingsFields(section, settings)}
	status := http.StatusOK
	if problem != nil {
		for i := range view.Form.Fields {
			if values, ok := r.PostForm[view.Form.Fields[i].Name]; ok && view.Form.Fields[i].Type != "checkbox" {
				view.Form.Fields[i].Value = values[0]
			}
		}
		status, view.Form.Error = http.StatusUnprocessableEntity, applyErrors(view.Form.Fields, problem)
	}
	if section == "appearance" {
		view.Form.Script = "appearance"
		paper, err := s.samplePaper(settings)
		if err != nil {
			return err
		}
		view.Paper = &paper
	}
	return s.render(w, r, status, "settings", &View{Active: "settings", Data: view, Heading: Heading{Title: "Settings", Description: "Manage your local workspace and document defaults."}})
}

// samplePaper shows the chosen design with fixed example content.
func (s *Server) samplePaper(settings core.Settings) (document.Paper, error) {
	line := money.Line{Quantity: money.Int(3), Price: money.Int(180), Discount: money.Int(5), DiscountKind: money.Percent, TaxRate: money.MustParse("8.25")}
	totals, err := money.Calculate(settings.Currency, settings.TaxMode, []money.Line{line}, 0)
	if err != nil {
		return document.Paper{}, err
	}
	business := settings.Business
	if business.Name == "" {
		business.Name = "My business"
	}
	date := "2026-01-15"
	return document.FromDocument(core.Document{Kind: core.Invoices, Number: "INV-0001", State: "issued", Date: date, Due: core.AddDays(date, settings.Terms), Currency: settings.Currency, Template: settings.Template,
		Paper: settings.Paper, Accent: settings.DocumentAccent, TaxMode: settings.TaxMode, Notes: settings.Notes, Conditions: settings.Conditions, Instructions: settings.Instructions, Bank: settings.Bank,
		Business: business, Client: core.Client{Name: "Cameron Reed", Company: "Oak & Field Co.", BillingAddress: "128 Market Street"},
		Items: []core.Item{{Description: "Design consultation", Unit: "hour", Line: line, Totals: totals.Lines[0]}}, Totals: totals, Balance: totals.Total}, settings.Formatter()), nil
}

func (s *Server) appearancePreview(w http.ResponseWriter, r *http.Request) error {
	settings, _, err := s.preferences(r)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	if slices.Contains(core.Templates, q.Get("template")) {
		settings.Template = q.Get("template")
	}
	if slices.Contains(core.Papers, q.Get("paper")) {
		settings.Paper = q.Get("paper")
	}
	for _, accent := range core.DocumentAccents {
		if accent[0] == q.Get("documentAccent") {
			settings.DocumentAccent = accent[0]
		}
	}
	paper, err := s.samplePaper(settings)
	if err != nil {
		return err
	}
	body, err := s.fragment("paper", paper)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]string{"paper": body})
	return nil
}

func (s *Server) settingsPage(w http.ResponseWriter, r *http.Request) error {
	return s.settingsRender(w, r, r.PathValue("section"), nil)
}

// readBusiness merges submitted fields into the stored profile.
func (s *Server) readBusiness(r *http.Request, current core.Business) (core.Business, error) {
	set := func(name string, target *string) {
		if values, ok := r.PostForm[name]; ok {
			*target = values[0]
		}
	}
	set("name", &current.Name)
	set("email", &current.Email)
	set("phone", &current.Phone)
	set("website", &current.Website)
	set("address", &current.Address)
	set("returnAddress", &current.ReturnAddress)
	set("taxId", &current.TaxID)
	if r.PostFormValue("removeLogo") != "" {
		current.LogoID = ""
	}
	id, err := s.storeLogo(r, current.LogoID)
	current.LogoID = id
	return current, err
}

func splitLines(text string) (lines []string) {
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func parseTaxes(text string) ([]core.TaxRate, error) {
	var taxes []core.TaxRate
	for _, line := range splitLines(text) {
		name, rate, ok := strings.Cut(line, "|")
		value, err := money.Parse(rate)
		if !ok || strings.TrimSpace(name) == "" || err != nil || value > money.Hundred {
			return nil, &core.ValidationError{Problems: []core.FieldError{{Field: "taxes", Message: "Each tax must have a name and a percentage from 0 to 100."}}}
		}
		taxes = append(taxes, core.TaxRate{Name: name, Rate: value})
	}
	return taxes, nil
}

func (s *Server) settingsSave(w http.ResponseWriter, r *http.Request) error {
	ctx, v, section := r.Context(), r.PostFormValue, r.PathValue("section")
	terms, termsErr := strconv.Atoi(v("terms"))
	if termsErr != nil {
		terms = -1
	}
	var err error
	switch section {
	case "business":
		settings, loadErr := s.Service.Settings(ctx)
		if loadErr != nil {
			return loadErr
		}
		business, readErr := s.readBusiness(r, settings.Business)
		if err = readErr; err == nil {
			err = s.Service.SaveBusiness(ctx, business)
		}
	case "general":
		err = s.Service.UpdatePreferences(ctx, func(p *core.Preferences) {
			p.Locale, p.DateFormat, p.Timezone, p.Currency, p.Theme = v("locale"), v("dateFormat"), v("timezone"), v("currency"), v("theme")
		})
	case "documents":
		sequences := map[core.Kind]core.Sequence{}
		for _, kind := range core.Kinds {
			next, _ := strconv.ParseInt(v("next_"+string(kind)), 10, 64)
			sequences[kind] = core.Sequence{Prefix: v("prefix_" + string(kind)), Next: next}
		}
		err = s.Service.SaveDocumentSettings(ctx, func(p *core.Preferences) {
			p.Currency, p.Template, p.Paper, p.Terms, p.NumberFormat, p.Notes, p.Conditions = v("currency"), v("template"), v("paper"), terms, v("numberFormat"), v("notes"), v("conditions")
		}, sequences)
	case "taxes":
		taxes, parseErr := parseTaxes(v("taxes"))
		if err = parseErr; err == nil {
			err = s.Service.SaveTaxes(ctx, v("taxMode"), taxes)
		}
	case "methods":
		err = s.Service.SavePaymentSettings(ctx, splitLines(v("methods")), v("bank"), v("instructions"))
	case "appearance":
		err = s.Service.UpdatePreferences(ctx, func(p *core.Preferences) {
			p.Accent, p.DocumentAccent, p.Template, p.Paper = v("accent"), v("documentAccent"), v("template"), v("paper")
		})
	default:
		return core.ErrNotFound
	}
	if status, _ := describe(err); err != nil && status < http.StatusInternalServerError {
		return s.settingsRender(w, r, section, err)
	} else if err != nil {
		return err
	}
	return s.done(w, r, "/settings/"+section, "Settings saved.")
}

func (s *Server) setTheme(w http.ResponseWriter, r *http.Request) error {
	if err := s.Service.UpdatePreferences(r.Context(), func(p *core.Preferences) { p.Theme = r.PostFormValue("theme") }); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

type setupView struct {
	Business, Defaults []Field
	Error              string
	Step               int
	Done               bool
}

func (s *Server) setupRender(w http.ResponseWriter, r *http.Request, problem error) error {
	settings, _, err := s.preferences(r)
	if err != nil {
		return err
	}
	view := setupView{Business: businessFields(settings.Business, true), Defaults: documentDefaults(settings), Done: settings.SetupDone}
	status := http.StatusOK
	if problem != nil {
		status, view.Step = http.StatusUnprocessableEntity, 2
		for _, group := range [][]Field{view.Business, view.Defaults} {
			for i := range group {
				if values, ok := r.PostForm[group[i].Name]; ok && group[i].Type != "checkbox" {
					group[i].Value = values[0]
				}
			}
		}
		applyErrors(view.Defaults, problem)
		view.Error = applyErrors(view.Business, problem)
		for _, field := range view.Business {
			if field.Error != "" {
				view.Step = 1
			}
		}
	}
	return s.render(w, r, status, "setup", &View{Title: "First-run setup", MainClass: "setup-page", Data: view,
		Heading: Heading{Title: "First-run setup", Description: "Configure your local business workspace.", Actions: []Button{{Text: "Back to dashboard", Href: "/"}}}})
}

func (s *Server) setupPage(w http.ResponseWriter, r *http.Request) error {
	return s.setupRender(w, r, nil)
}

func (s *Server) setupSave(w http.ResponseWriter, r *http.Request) error {
	settings, err := s.Service.Settings(r.Context())
	if err != nil {
		return err
	}
	business, err := s.readBusiness(r, settings.Business)
	if err == nil {
		v := r.PostFormValue
		terms, termsErr := strconv.Atoi(v("terms"))
		if termsErr != nil {
			terms = -1
		}
		err = s.Service.CompleteSetup(r.Context(), business, func(p *core.Preferences) {
			p.Currency, p.Template, p.Paper, p.Terms = v("currency"), v("template"), v("paper"), terms
			// The browser knows the timezone on systems where Go does not.
			if zone := v("timezone"); zone != "" && !settings.SetupDone {
				p.Timezone = zone
			}
		})
	}
	if status, _ := describe(err); err != nil && status < http.StatusInternalServerError {
		return s.setupRender(w, r, err)
	} else if err != nil {
		return err
	}
	return s.done(w, r, "/", "Workspace setup complete.")
}
