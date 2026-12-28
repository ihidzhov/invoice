package httpui

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/ihidzhov/invoice/internal/auth"
	"github.com/ihidzhov/invoice/internal/backup"
	"github.com/ihidzhov/invoice/internal/core"
	"github.com/ihidzhov/invoice/internal/database"
)

func TestPluginCommandPassesPathsLiterally(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX launcher test")
	}
	data := `directory with spaces; $(exit 4) and 'quotes'`
	command, args := pluginCommand("darwin", "/bin/echo", data)
	out, err := exec.Command(command, args...).Output()
	if err != nil || string(out) != "mcp --data-dir "+data+"\n" {
		t.Fatalf("launcher output %q, error %v", out, err)
	}
}

func TestWindowsPluginCommandEscapesPaths(t *testing.T) {
	command, args := pluginCommand("windows", `C:\Users\O'Brien\FastInvoice.exe`, `C:\Data & bills`)
	if command != "powershell.exe" || len(args) != 5 || args[3] != "-EncodedCommand" {
		t.Fatalf("unexpected Windows launcher: %s %q", command, args)
	}
	encoded, err := base64.StdEncoding.DecodeString(args[4])
	if err != nil || len(encoded)%2 != 0 {
		t.Fatalf("invalid encoded script: %v", err)
	}
	units := make([]uint16, len(encoded)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(encoded[i*2:])
	}
	want := `& 'C:\Users\O''Brien\FastInvoice.exe' 'mcp' '--data-dir' 'C:\Data & bills'; exit $LASTEXITCODE`
	if script := string(utf16.Decode(units)); script != want {
		t.Fatalf("unexpected script %q", script)
	}
}

func TestChatGPTPluginDownload(t *testing.T) {
	a := newApp(t)
	a.do(httptest.NewRequest("GET", "/settings/mcp/chatgpt-plugin.zip", nil), http.StatusForbidden)
	a.signIn()
	a.setup()
	a.server.Executable = `C:\Program Files\FastInvoice\fastinvoice.exe`
	a.server.DataDir = `C:\Users\Test User\Invoices`
	a.contains("/settings/mcp", "Download ChatGPT plugin")
	w := a.do(httptest.NewRequest("GET", "/settings/mcp/chatgpt-plugin.zip", nil), http.StatusOK)
	if got := w.Header().Get("Content-Type"); got != "application/zip" {
		t.Fatalf("content type = %q", got)
	}
	z, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, entry := range z.File {
		f, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		files[entry.Name], err = io.ReadAll(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"plugin.json", ".codex-plugin/plugin.json", "mcp.json", ".mcp.json"} {
		if !json.Valid(files[name]) {
			t.Fatalf("missing or invalid %s", name)
		}
	}
	for _, name := range []string{"mcp.json", ".mcp.json"} {
		var config struct {
			Servers map[string]struct {
				Command string   `json:"command"`
				Args    []string `json:"args"`
			} `json:"mcpServers"`
		}
		if err := json.Unmarshal(files[name], &config); err != nil {
			t.Fatal(err)
		}
		server := config.Servers["fastinvoice"]
		command, args := pluginCommand(runtime.GOOS, a.server.Executable, a.server.DataDir)
		if server.Command != command || !slices.Equal(server.Args, args) {
			t.Fatalf("%s has incorrect server configuration: %+v", name, server)
		}
	}
	a.server.DataDir = ""
	w = a.do(httptest.NewRequest("GET", "/settings/mcp/chatgpt-plugin.zip", nil), http.StatusOK)
	z, err = zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range z.File {
		if entry.Name == "mcp.json" {
			f, err := entry.Open()
			if err != nil {
				t.Fatal(err)
			}
			var config struct {
				Servers map[string]struct {
					Args []string `json:"args"`
				} `json:"mcpServers"`
			}
			err = json.NewDecoder(f).Decode(&config)
			f.Close()
			_, args := pluginCommand(runtime.GOOS, a.server.Executable, "")
			if err != nil || !slices.Equal(config.Servers["fastinvoice"].Args, args) {
				t.Fatalf("default data folder arguments: %+v, %v", config, err)
			}
		}
	}
}

const testSecret = "0123456789012345678901234567890123456789"

type app struct {
	*testing.T
	server  *Server
	service *core.Service
	http    http.Handler
	cookies map[string]string
	stopped bool
}

func newApp(t *testing.T) *app {
	t.Helper()
	dir := t.TempDir()
	db, err := database.Open(context.Background(), filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	service := core.New(db)
	a := &app{T: t, service: service, cookies: map[string]string{}}
	backups := backup.New(service, dir)
	t.Cleanup(func() { backups.Close(); db.Close() })
	a.server, err = New(Options{Service: service, Backups: backups, Address: "127.0.0.1:8740", Session: testSecret, Stop: func() { a.stopped = true }, Executable: "/opt/fast invoice/fastinvoice"})
	if err != nil {
		t.Fatal(err)
	}
	a.http = a.server.Handler()
	return a
}

func (a *app) signIn() *app {
	a.Helper()
	a.do(httptest.NewRequest("GET", a.server.LaunchURL(), nil), 303)
	return a
}

func (a *app) do(r *http.Request, want int) *httptest.ResponseRecorder {
	a.Helper()
	if r.Host == "example.com" {
		r.Host = "127.0.0.1:8740"
	}
	for name, value := range a.cookies {
		r.AddCookie(&http.Cookie{Name: name, Value: value})
	}
	w := httptest.NewRecorder()
	a.http.ServeHTTP(w, r)
	for _, cookie := range w.Result().Cookies() {
		a.cookies[cookie.Name] = cookie.Value
		if cookie.MaxAge < 0 {
			delete(a.cookies, cookie.Name)
		}
	}
	if w.Code != want {
		a.Fatalf("%s %s = %d, want %d\n%s", r.Method, r.URL, w.Code, want, text(w.Body.String()))
	}
	return w
}

func text(html string) string {
	if i := strings.Index(html, "<main"); i >= 0 {
		html = html[i:]
	}
	out := strings.Join(strings.Fields(regexp.MustCompile(`<[^>]*>`).ReplaceAllString(html, " ")), " ")
	return out[:min(len(out), 1500)]
}

func (a *app) get(path string) string {
	a.Helper()
	return a.do(httptest.NewRequest("GET", path, nil), 200).Body.String()
}

func (a *app) form(path string, values url.Values, want int) *httptest.ResponseRecorder {
	a.Helper()
	if !values.Has("csrf") {
		values.Set("csrf", a.server.csrf)
	}
	r := httptest.NewRequest("POST", path, strings.NewReader(values.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return a.do(r, want)
}

// post submits a form that has to succeed and returns the redirect target.
func (a *app) post(path string, pairs ...string) string {
	a.Helper()
	location := a.form(path, values(pairs...), 303).Header().Get("Location")
	if raw, ok := a.cookies["fastinvoice_flash_8740"]; ok {
		r := httptest.NewRequest("GET", "/", nil)
		r.AddCookie(&http.Cookie{Name: "fastinvoice_flash_8740", Value: raw})
		if f := a.server.takeFlash(httptest.NewRecorder(), r); f != nil && f.Error {
			a.Fatalf("POST %s was refused: %s", path, f.Message)
		}
	}
	return location
}

func values(pairs ...string) url.Values {
	v := url.Values{}
	for i := 0; i+1 < len(pairs); i += 2 {
		v.Set(pairs[i], pairs[i+1])
	}
	return v
}

func (a *app) contains(path string, wants ...string) string {
	a.Helper()
	body := a.get(path)
	for _, want := range wants {
		if !strings.Contains(body, want) {
			a.Errorf("%s does not contain %q\n%s", path, want, text(body))
		}
	}
	return body
}

func (a *app) context() context.Context {
	ctx, err := a.service.LocalContext(context.Background(), auth.Web)
	if err != nil {
		a.Fatal(err)
	}
	return ctx
}

func today() string { return time.Now().UTC().Format(time.DateOnly) }

// seeded holds the records that most tests need.
type seeded struct{ client, product, invoice, payment string }

func (a *app) setup() {
	a.Helper()
	if to := a.post("/setup", "name", "Harbor Studio", "email", "hello@harbor.example", "currency", "USD", "template", "Modern", "paper", "Letter", "terms", "30", "timezone", "UTC"); to != "/" {
		a.Fatalf("setup leads to %s", to)
	}
}

func (a *app) seed() seeded {
	a.Helper()
	a.setup()
	var r seeded
	r.client = strings.TrimPrefix(a.post("/clients", "type", "company", "name", "Cam Reed", "company", "Oak <b>& Field", "email", "cam@oak.example", "currency", "USD", "terms", "30"), "/clients/")
	r.product = strings.TrimPrefix(a.post("/products", "type", "service", "name", "Consulting", "sku", "C-1", "unit", "hour", "price", "100", "currency", "USD", "tax", "10"), "/products/")
	r.invoice = strings.TrimPrefix(a.post("/invoices", a.invoiceForm("intent", "issue")...), "/invoices/")
	r.payment = strings.TrimPrefix(a.post("/payments", "invoiceId", r.invoice, "amount", "100", "method", "Cash", "date", today(), "reference", "R-1"), "/payments/")
	return r
}

func (a *app) invoiceForm(extra ...string) []string {
	due := time.Now().UTC().AddDate(0, 0, 14).Format(time.DateOnly)
	return append([]string{"clientSearch", "Oak <b>& Field · cam@oak.example", "date", today(), "due", due, "terms", "14", "currency", "USD", "template", "Modern", "paper", "Letter", "taxMode", "exclusive",
		"shipping", "0", "item_0_productId", "", "item_0_description", "Design work", "item_0_quantity", "2", "item_0_unit", "hour", "item_0_price", "100", "item_0_discountKind", "percent", "item_0_discount", "0", "item_0_tax", "10"}, extra...)
}

func TestEveryPageRenders(t *testing.T) {
	a := newApp(t).signIn()
	for _, path := range []string{"/", "/setup", "/invoices", "/reports", "/backup", "/settings/mcp"} {
		a.get(path) // an empty workspace
	}
	r := a.seed()
	receipt := a.post("/receipts", "paymentId", r.payment, "template", "Modern", "paper", "Letter")
	expense := a.post("/expenses", "vendor", "Host Co", "category", "Software", "date", today(), "currency", "USD", "amount", "20", "tax", "2")
	quote := a.post("/quotes", a.invoiceForm("intent", "draft")...)
	invoice, client, product, payment := "/invoices/"+r.invoice, "/clients/"+r.client, "/products/"+r.product, "/payments/"+r.payment
	credit := a.post("/credit-notes", "invoiceId", r.invoice, "date", today(), "template", "Modern", "paper", "Letter", "shipping", "0", "item_0_description", "Discount", "item_0_quantity", "1", "item_0_unit", "item", "item_0_price", "10", "item_0_discount", "0", "item_0_tax", "0", "intent", "draft")
	paths := []string{"/?range=1", "/?range=custom&from=2025-01-01&to=2026-01-01", "/invoices?q=oak&state=partial&sort=total.asc&page=3", "/invoices/new", "/invoices/new?client=" + r.client, "/quotes", "/quotes/new", "/receipts", "/receipts/new",
		"/credit-notes", "/credit-notes/new?invoice=" + r.invoice, "/clients", "/clients/new", "/products", "/products/new", "/payments", "/payments/new", "/payments/new?invoice=" + r.invoice, "/expenses", "/expenses/new",
		invoice, invoice + "/preview", invoice + "/print?template=Compact&paper=A4", invoice + "/pdf", quote, quote + "/edit", quote + "/preview", quote + "/pdf", credit, credit + "/edit", receipt, receipt + "/preview", receipt + "/pdf",
		client, client + "/edit", client + "?view=invoices", client + "?view=quotes", client + "?view=payments", client + "?view=balances", client + "?view=activity", product, product + "/edit", payment, expense, expense + "/edit",
		"/settings/business", "/settings/general", "/settings/documents", "/settings/taxes", "/settings/methods", "/settings/appearance", "/settings/about", "/settings/mcp", "/backup", "/setup",
		"/invoices/export.csv", "/quotes/export.csv", "/receipts/export.csv", "/credit-notes/export.csv", "/clients/export.csv", "/products/export.csv", "/payments/export.csv", "/expenses/export.csv", "/data/export", "/search?q=oak"}
	for _, report := range core.ReportNames {
		paths = append(paths, "/reports?report="+report[0], "/reports.csv?report="+report[0])
	}
	for _, path := range paths {
		body := a.get(path)
		if body == "" || strings.Contains(body, "ZgotmplZ") || strings.Contains(body, "<no value>") {
			t.Errorf("%s is empty or has a template problem", path)
		}
		if !strings.Contains(path, ".csv") && !strings.HasPrefix(path, "/data") && !strings.HasPrefix(path, "/search") && strings.Contains(body, "Oak <b>") {
			t.Errorf("%s does not escape a client name", path)
		}
	}
	a.do(httptest.NewRequest("GET", "/invoices/missing", nil), 404)
	a.do(httptest.NewRequest("GET", "/nothing", nil), 404)
	a.do(httptest.NewRequest("GET", "/reports?from=2026-02-01&to=2026-01-01", nil), 422)
}

func TestInvoiceWorkflow(t *testing.T) {
	a := newApp(t).signIn()
	r := a.seed()
	invoice := "/invoices/" + r.invoice
	a.contains(invoice, "INV-0001", "Partially paid", "$220.00", "$120.00", "Cash")
	a.contains("/", "$120.00")
	if body := a.get(invoice + "/pdf"); !strings.HasPrefix(body, "%PDF-") {
		t.Error("the PDF download is not a PDF")
	}
	// Too much money is refused next to the form, and nothing is stored.
	w := a.form("/payments", values("invoiceId", r.invoice, "amount", "120.01", "method", "Cash", "date", today()), 422)
	if !strings.Contains(w.Body.String(), `value="120.01"`) {
		t.Error("the submitted amount is lost after an error")
	}
	a.post("/payments", "invoiceId", r.invoice, "amount", "120", "method", "Check", "date", today())
	a.contains(invoice, "status-green\">Paid")
	receipt := a.post("/receipts", "paymentId", r.payment, "template", "Classic", "paper", "A4")
	a.contains(receipt, "$100.00", "Issued")
	a.post("/payments/"+r.payment+"/reverse", "reason", "Entered twice")
	a.contains("/payments/"+r.payment, "Reversed", "Entered twice")
	a.contains(receipt, "Void")
	a.contains(invoice, "Partially paid")

	quote := a.post("/quotes", a.invoiceForm("intent", "issue")...)
	a.post(quote+"/accept", "version", "0")
	edit := a.post(quote+"/convert", "version", "0")
	a.contains(edit, "Design work", "Edit invoice")
	a.contains(quote, "Converted", "Open converted invoice")
	a.contains("/payments/export.csv", "R-1", "100.00", "Reversed")
}

func TestLivePreviewMatchesSavedDocument(t *testing.T) {
	a := newApp(t).signIn()
	a.setup()
	a.post("/clients", "type", "company", "name", "Cam Reed", "company", "Oak <b>& Field", "email", "cam@oak.example", "currency", "USD", "terms", "30")
	form := values(a.invoiceForm("item_0_price", "19.99", "item_0_quantity", "3", "item_0_discount", "10", "item_0_tax", "8.875")...)
	r := httptest.NewRequest("POST", "/invoices/live", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Accept", "application/json")
	r.Header.Set("X-CSRF-Token", a.server.csrf)
	var live struct {
		Summary, Paper, Error string
		Lines                 []string
	}
	if err := json.Unmarshal(a.do(r, 200).Body.Bytes(), &live); err != nil {
		t.Fatal(err)
	}
	if live.Error != "" || len(live.Lines) != 1 || !strings.Contains(live.Summary, live.Lines[0]) || !strings.Contains(live.Paper, live.Lines[0]) {
		t.Fatalf("unexpected preview %+v", live)
	}
	a.contains(a.post("/invoices", a.invoiceForm("item_0_price", "19.99", "item_0_quantity", "3", "item_0_discount", "10", "item_0_tax", "8.875", "intent", "draft")...), live.Lines[0])
	// A rejected document keeps what was typed.
	w := a.form("/invoices", values(a.invoiceForm("clientSearch", "Nobody", "item_0_description", "Keep me", "intent", "issue")...), 422)
	if body := w.Body.String(); !strings.Contains(body, "Keep me") || !strings.Contains(body, `value="Nobody"`) {
		t.Error("the editor lost the submitted values")
	}
}

func TestSettings(t *testing.T) {
	a := newApp(t).signIn()
	a.setup()
	a.post("/settings/general", "locale", "de-DE", "dateFormat", "iso", "timezone", "Europe/Berlin", "currency", "EUR", "theme", "dark")
	a.contains("/", `data-bs-theme="dark"`)
	a.form("/settings/general", values("locale", "xx", "dateFormat", "iso", "timezone", "Nowhere/City", "currency", "EUR", "theme", "dark"), 422)
	a.form("/settings/taxes", values("taxMode", "exclusive", "taxes", "Broken"), 422)
	a.contains("/invoices/new", "EUR")

	var body bytes.Buffer
	upload := multipart.NewWriter(&body)
	upload.WriteField("csrf", a.server.csrf)
	upload.WriteField("name", "Harbor Studio")
	part, _ := upload.CreateFormFile("logo", "logo.svg")
	io.WriteString(part, `<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`)
	upload.Close()
	r := httptest.NewRequest("POST", "/settings/business", &body)
	r.Header.Set("Content-Type", upload.FormDataContentType())
	a.do(r, 422) // only raster images are accepted
}

func TestBackupAndRestore(t *testing.T) {
	a := newApp(t).signIn()
	r := a.seed()
	a.post("/backups")
	history, err := a.server.Backups.History(a.context())
	if err != nil || len(history) != 1 {
		t.Fatalf("history = %v, %v", history, err)
	}
	a.post("/clients", "type", "individual", "name", "Added later", "currency", "USD", "terms", "0")
	body := a.form("/backup/inspect", values("backup", history[0].ID), 200).Body.String()
	candidate := regexp.MustCompile(`name="candidate" value="([^"]+)"`).FindStringSubmatch(body)
	if candidate == nil {
		t.Fatal("the review page has no candidate")
	}
	a.contains("/clients", "Added later") // inspecting changes nothing
	a.post("/backup/restore", "candidate", candidate[1])
	if strings.Contains(a.get("/clients"), "Added later") {
		t.Error("the restore did not replace the clients")
	}
	a.contains("/invoices/"+r.invoice, "INV-0001")
	a.contains("/backup", "Before a restore")
	if w := a.do(httptest.NewRequest("GET", "/backups/"+history[0].ID+"/download", nil), 200); !strings.HasPrefix(w.Body.String(), "PK") {
		t.Error("the backup download is not a ZIP file")
	}
	a.do(httptest.NewRequest("GET", "/backups/..%2f..%2fetc%2fpasswd/download", nil), 404)
}

func TestMCPApproval(t *testing.T) {
	a := newApp(t).signIn()
	a.setup()
	a.contains("/settings/mcp", "Disabled", "&#39;/opt/fast invoice/fastinvoice&#39; mcp")
	request := func() string {
		ctx, _ := a.service.LocalContext(context.Background(), auth.MCP)
		id, err := a.service.AddChangeRequest(ctx, "create_client", "New client: Ada", map[string]any{"name": "Ada", "currency": "USD", "paymentTermsDays": 30})
		if err != nil {
			t.Fatal(err)
		}
		return "/settings/mcp/requests/" + id
	}
	first := request()
	a.contains("/settings/mcp", "New client: Ada", "1 pending")
	a.contains(a.post(first+"/approve"), "Ada")
	a.form(first+"/approve", url.Values{}, 303) // deciding twice changes nothing
	if list, _ := a.service.Clients(a.context(), core.Filter{}); list.Total != 1 {
		t.Errorf("%d clients after a double approval", list.Total)
	}
	a.post(request() + "/reject")
	if list, _ := a.service.Clients(a.context(), core.Filter{}); list.Total != 1 {
		t.Error("a rejected change was saved")
	}
}

func TestSessionIsRequired(t *testing.T) {
	a := newApp(t)
	for _, path := range []string{"/", "/invoices", "/data/export", "/assets/x", "/search?q=a"} {
		if body := a.do(httptest.NewRequest("GET", path, nil), 403).Body.String(); strings.Contains(body, a.server.csrf) {
			t.Errorf("%s reveals the CSRF token", path)
		}
	}
	a.form("/clients", values("name", "x"), 403)
	a.do(httptest.NewRequest("GET", "/session?token=guess", nil), 403)
	launch := a.server.LaunchURL()
	a.do(httptest.NewRequest("GET", launch, nil), 303)
	a.get("/")
	a.cookies = map[string]string{}
	a.do(httptest.NewRequest("GET", launch, nil), 403) // links work once
	a.cookies[a.server.cookie] = "forged"
	a.do(httptest.NewRequest("GET", "/", nil), 403)
}

func TestRequestForgeryIsBlocked(t *testing.T) {
	a := newApp(t).signIn()
	a.setup()
	client := values("type", "individual", "name", "Forged", "currency", "USD", "terms", "0")
	client.Set("csrf", "wrong")
	a.form("/clients", client, 403)
	for header, value := range map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"} {
		client.Set("csrf", a.server.csrf)
		r := httptest.NewRequest("POST", "/clients", strings.NewReader(client.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set(header, value)
		a.do(r, 403)
	}
	if list, _ := a.service.Clients(a.context(), core.Filter{}); list.Total != 0 {
		t.Error("a forged request created a client")
	}
	// GET never changes state.
	a.do(httptest.NewRequest("GET", "/backups", nil), 404)
	a.do(httptest.NewRequest("GET", "/quit", nil), 404)
	if a.stopped {
		t.Error("GET stopped the application")
	}
}

func TestHostAndHeaders(t *testing.T) {
	a := newApp(t).signIn()
	for _, host := range []string{"evil.example", "evil.example:8740", "127.0.0.1", "127.0.0.1:9999", "192.168.1.5:8740"} {
		r := httptest.NewRequest("GET", "/", nil)
		r.Host = host
		a.do(r, 421)
	}
	r := httptest.NewRequest("GET", "/invoices?q=1", nil)
	r.Host = "localhost:8740"
	if to := a.do(r, 307).Header().Get("Location"); to != "http://127.0.0.1:8740/invoices?q=1" {
		t.Errorf("localhost leads to %s", to)
	}
	h := a.do(httptest.NewRequest("GET", "/", nil), 200).Header()
	if h.Get("Access-Control-Allow-Origin") != "" || h.Get("Cache-Control") != "no-store" || h.Get("X-Content-Type-Options") != "nosniff" ||
		!strings.Contains(h.Get("Content-Security-Policy"), "script-src 'self';") || !strings.Contains(h.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Errorf("unexpected headers %v", h)
	}
}

func TestPagesHaveNoInlineScriptsOrForeignResources(t *testing.T) {
	a := newApp(t).signIn()
	a.seed()
	resource := regexp.MustCompile(`(?i)<(?:script|img|link|iframe)[^>]*(?:src|href)="(?:https?:)?//|<script(?:>|[^>]*>[^<\s])|\son[a-z]+="`)
	for _, path := range []string{"/", "/invoices", "/settings/about", "/settings/mcp", "/backup", "/setup", "/reports"} {
		if found := resource.FindString(a.get(path)); found != "" {
			t.Errorf("%s contains %q", path, found)
		}
	}
}

func TestControlRequests(t *testing.T) {
	a := newApp(t)
	send := func(action, stamp, token string, want int) string {
		r := httptest.NewRequest("POST", "/-/control/"+action, nil)
		r.Header.Set("X-FastInvoice-Time", stamp)
		r.Header.Set("X-FastInvoice-Auth", token)
		return a.do(r, want).Body.String()
	}
	now, old := time.Now().UTC().Format(time.RFC3339Nano), time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano)
	send("stop", now, ControlToken("another secret", "stop", now), 403)
	send("stop", now, ControlToken(testSecret, "launch", now), 403)
	send("stop", old, ControlToken(testSecret, "stop", old), 403)
	if a.stopped {
		t.Fatal("an unauthorized request stopped the application")
	}
	if link := send("launch", now, ControlToken(testSecret, "launch", now), 200); !strings.HasPrefix(link, "http://127.0.0.1:8740/session?token=") {
		t.Errorf("launch link %q", link)
	}
	send("stop", now, ControlToken(testSecret, "stop", now), 200)
	if !a.stopped {
		t.Error("the application did not stop")
	}
}

func TestCSVKeepsFormulasAsText(t *testing.T) {
	a := newApp(t).signIn()
	a.setup()
	a.post("/clients", "type", "individual", "name", "=HYPERLINK(1)", "currency", "USD", "terms", "0")
	a.contains("/clients/export.csv", "'=HYPERLINK(1)")
}
