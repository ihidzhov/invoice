// Package httpui serves the local web interface. Handlers translate requests to
// core services and records to view models; they hold no business rules.
package httpui

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/ihidzhov/invoice/internal/auth"
	"github.com/ihidzhov/invoice/internal/backup"
	"github.com/ihidzhov/invoice/internal/config"
	"github.com/ihidzhov/invoice/internal/core"
	"github.com/ihidzhov/invoice/web"
)

const (
	maxForm       = 12 << 20
	launchTimeout = 15 * time.Minute
)

type Options struct {
	Service *core.Service
	Backups *backup.Manager
	Address string // host:port the listener is bound to
	Session string // persistent secret of this installation
	Demo    bool
	Stop    func() // asks the process to shut down
	// Executable is shown in the MCP connection instructions.
	Executable string
	DataDir    string // set when it differs from the default folder
}

type Server struct {
	Options
	port      string
	cookie    string
	csrf      string
	assets    string // versioned static prefix
	templates map[string]*template.Template
	origin    *http.CrossOriginProtection

	mu       sync.Mutex
	launches map[string]time.Time
}

func New(options Options) (*Server, error) {
	_, port, err := net.SplitHostPort(options.Address)
	if err != nil {
		return nil, err
	}
	if len(options.Session) < 32 {
		return nil, errors.New("the session secret is too short")
	}
	s := &Server{Options: options, port: port, launches: map[string]time.Time{}, origin: http.NewCrossOriginProtection()}
	// Cookies are shared between ports, so the port is part of the name.
	s.cookie = "fastinvoice_session_" + port
	s.csrf = sign(options.Session, "csrf")
	if s.assets, err = assetPrefix(); err != nil {
		return nil, err
	}
	s.templates, err = s.parseTemplates()
	return s, err
}

func sign(secret, message string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(message))
	return hex.EncodeToString(mac.Sum(nil))
}

func equal(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

// assetPrefix derives a path from the embedded content, so that browsers can
// cache assets forever and still load new ones after an update.
func assetPrefix() (string, error) {
	hash := sha256.New()
	err := fs.WalkDir(web.Files, "static", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		body, err := web.Files.ReadFile(name)
		hash.Write([]byte(name))
		hash.Write(body)
		return err
	})
	return "/static/" + hex.EncodeToString(hash.Sum(nil))[:12] + "/", err
}

func (s *Server) origin127() string { return "http://127.0.0.1:" + s.port }

// LaunchURL returns a single-use link that opens an authenticated session.
func (s *Server) LaunchURL() string {
	token := rand.Text()
	s.mu.Lock()
	defer s.mu.Unlock()
	for old, expires := range s.launches {
		if time.Now().After(expires) {
			delete(s.launches, old)
		}
	}
	s.launches[token] = time.Now().Add(launchTimeout)
	return s.origin127() + "/session?token=" + token
}

func (s *Server) redeem(token string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	expires, ok := s.launches[token]
	delete(s.launches, token)
	return ok && time.Now().Before(expires)
}

func (s *Server) Handler() http.Handler {
	pages := http.NewServeMux()
	s.routes(pages)
	root := http.NewServeMux()
	root.HandleFunc("GET "+s.assets, s.static)
	root.HandleFunc("GET /session", s.session)
	root.HandleFunc("POST /-/control/{action}", s.control)
	root.Handle("/", s.authenticate(pages))
	return s.guard(root)
}

// guard applies the checks and headers that every response needs.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), geolocation=(), microphone=()")
		// A foreign host name means DNS rebinding: some website resolved its own
		// domain to this computer.
		if r.Host == "localhost:"+s.port && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			http.Redirect(w, r, s.origin127()+r.URL.RequestURI(), http.StatusTemporaryRedirect)
			return
		}
		if r.Host != "127.0.0.1:"+s.port {
			http.Error(w, "Unknown host. Open FastInvoice at "+s.origin127(), http.StatusMisdirectedRequest)
			return
		}
		defer func() {
			if problem := recover(); problem != nil && problem != http.ErrAbortHandler {
				slog.Error("request failed", "method", r.Method, "route", r.Pattern, "problem", problem)
				http.Error(w, "Something went wrong. Restart FastInvoice and try again.", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) static(w http.ResponseWriter, r *http.Request) {
	name := path.Join("static", strings.TrimPrefix(r.URL.Path, s.assets))
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	if strings.Contains(name, "/LICENSE") {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	}
	if info, err := fs.Stat(web.Files, name); err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	http.ServeFileFS(w, r, web.Files, name)
}

// session exchanges a launch token for the session cookie.
func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !s.redeem(r.URL.Query().Get("token")) && !s.signedIn(r) {
		s.locked(w, r, "/")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: s.cookie, Value: sign(s.Session, "cookie"), Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 365 * 24 * 3600})
	target := "/"
	if ctx, err := s.Service.LocalContext(r.Context(), auth.Web); err == nil {
		if settings, err := s.Service.Settings(ctx); err == nil && !settings.SetupDone {
			target = "/setup"
		}
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (s *Server) signedIn(r *http.Request) bool {
	cookie, err := r.Cookie(s.cookie)
	return err == nil && equal(cookie.Value, sign(s.Session, "cookie"))
}

func (s *Server) locked(w http.ResponseWriter, r *http.Request, target string) {
	w.WriteHeader(http.StatusForbidden)
	s.templates["locked"].ExecuteTemplate(w, "locked", map[string]any{"Assets": s.assets, "Target": target})
}

// authenticate resolves the local owner for requests that carry the session
// cookie, and rejects forged writes.
func (s *Server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !s.signedIn(r) {
			target := "/"
			if r.Method == http.MethodGet {
				target = r.URL.RequestURI()
			}
			s.locked(w, r, target)
			return
		}
		ctx, err := s.Service.LocalContext(r.Context(), auth.Web)
		if err != nil {
			slog.Error("open the workspace", "error", err)
			http.Error(w, "The workspace database cannot be opened: "+err.Error(), http.StatusInternalServerError)
			return
		}
		r = r.WithContext(ctx)
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			limit := int64(maxForm)
			if r.URL.Path == "/backup/inspect" {
				limit = backup.MaxUpload + 1<<20
			}
			r.Body = http.MaxBytesReader(w, r.Body, limit)
			if err := s.origin.Check(r); err != nil {
				s.fail(w, r, &httpError{http.StatusForbidden, "This request came from another website and was blocked."})
				return
			}
			if err := r.ParseMultipartForm(8 << 20); err != nil && !errors.Is(err, http.ErrNotMultipart) {
				var tooLarge *http.MaxBytesError
				if errors.As(err, &tooLarge) {
					s.fail(w, r, &httpError{http.StatusRequestEntityTooLarge, "The submitted data is too large."})
				} else {
					s.fail(w, r, &httpError{http.StatusBadRequest, "The submitted form could not be read."})
				}
				return
			}
			token := r.Header.Get("X-CSRF-Token")
			if token == "" {
				token = r.PostFormValue("csrf")
			}
			if !equal(token, s.csrf) {
				s.fail(w, r, &httpError{http.StatusForbidden, "This form has expired. Reload the page and try again."})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// control lets a second start of the application talk to the running one. The
// caller proves that it can read the private data folder.
func (s *Server) control(w http.ResponseWriter, r *http.Request) {
	action, stamp := r.PathValue("action"), r.Header.Get("X-FastInvoice-Time")
	at, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil || time.Since(at).Abs() > 30*time.Second || !equal(r.Header.Get("X-FastInvoice-Auth"), ControlToken(s.Session, action, stamp)) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	switch action {
	case "launch":
		fmt.Fprint(w, s.LaunchURL())
	case "stop":
		fmt.Fprint(w, "stopping")
		s.Stop()
	default:
		http.NotFound(w, r)
	}
}

// ControlToken authenticates one control request. The secret is never sent.
func ControlToken(secret, action, stamp string) string {
	return sign(secret, "control|"+action+"|"+stamp)
}

type httpError struct {
	status  int
	message string
}

func (e *httpError) Error() string { return e.message }

type handler func(w http.ResponseWriter, r *http.Request) error

// page adapts a handler that returns errors.
func (s *Server) page(h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := h(w, r); err != nil {
			s.fail(w, r, err)
		}
	}
}

// describe maps an error to a status and a message that is safe to show.
func describe(err error) (int, string) {
	var (
		web        *httpError
		validation *core.ValidationError
		conflict   *core.ConflictError
		file       *backup.InvalidError
	)
	switch {
	case errors.As(err, &web):
		return web.status, web.message
	case errors.As(err, &validation):
		return http.StatusUnprocessableEntity, validation.Error()
	case errors.As(err, &conflict):
		return http.StatusConflict, conflict.Message
	case errors.As(err, &file):
		return http.StatusUnprocessableEntity, file.Reason
	case errors.Is(err, core.ErrNotFound):
		return http.StatusNotFound, "This record could not be found."
	case errors.Is(err, auth.ErrForbidden):
		return http.StatusForbidden, "This operation is not allowed."
	}
	return http.StatusInternalServerError, ""
}

func wantsJSON(r *http.Request) bool { return r.Header.Get("Accept") == "application/json" }

func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	status, message := describe(err)
	if message == "" {
		if errors.Is(err, context.Canceled) {
			return
		}
		slog.Error("request failed", "method", r.Method, "route", r.Pattern, "error", err)
		message = "FastInvoice could not complete this operation. Your saved data was not changed."
	}
	if wantsJSON(r) {
		writeJSON(w, status, map[string]string{"error": message})
		return
	}
	title := "Something went wrong"
	switch status {
	case http.StatusNotFound:
		title = "Record unavailable"
	case http.StatusForbidden:
		title = "Request blocked"
	}
	view := &View{Title: title, Heading: Heading{Title: title, Actions: []Button{{Text: "Back to dashboard", Href: "/"}}}, Data: message}
	if renderErr := s.render(w, r, status, "error", view); renderErr != nil {
		http.Error(w, message, status)
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}

type flash struct {
	Message string `json:"m"`
	Error   bool   `json:"e"`
}

func (s *Server) setFlash(w http.ResponseWriter, message string, isError bool) {
	body, _ := json.Marshal(flash{message, isError})
	http.SetCookie(w, &http.Cookie{Name: "fastinvoice_flash_" + s.port, Value: base64.RawURLEncoding.EncodeToString(body), Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 60})
}

func (s *Server) takeFlash(w http.ResponseWriter, r *http.Request) *flash {
	cookie, err := r.Cookie("fastinvoice_flash_" + s.port)
	if err != nil {
		return nil
	}
	http.SetCookie(w, &http.Cookie{Name: cookie.Name, Path: "/", MaxAge: -1})
	body, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	var f flash
	if err != nil || json.Unmarshal(body, &f) != nil || f.Message == "" {
		return nil
	}
	return &f
}

// done finishes a successful write with a redirect and a one-time message.
func (s *Server) done(w http.ResponseWriter, r *http.Request, target, message string) error {
	s.setFlash(w, message, false)
	http.Redirect(w, r, target, http.StatusSeeOther)
	return nil
}

// refuse returns to a page with the reason why an action was not possible.
func (s *Server) refuse(w http.ResponseWriter, r *http.Request, target string, err error) error {
	status, message := describe(err)
	if status == http.StatusInternalServerError || status == http.StatusNotFound {
		return err
	}
	s.setFlash(w, message, true)
	http.Redirect(w, r, target, http.StatusSeeOther)
	return nil
}

// render executes a page into a buffer first, so that a template error cannot
// leave a half-written page.
func (s *Server) render(w http.ResponseWriter, r *http.Request, status int, name string, view *View) error {
	settings, err := s.Service.Settings(r.Context())
	if err != nil {
		return err
	}
	view.finish(s, r, settings)
	view.Flash = s.takeFlash(w, r)
	var body bytes.Buffer
	if err := s.templates[name].ExecuteTemplate(&body, "layout", view); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, err = body.WriteTo(w)
	return err
}

// fragment renders one named partial for asynchronous updates.
func (s *Server) fragment(name string, data any) (string, error) {
	var body strings.Builder
	err := s.templates["error"].ExecuteTemplate(&body, name, data)
	return body.String(), err
}

func (s *Server) quit(w http.ResponseWriter, r *http.Request) error {
	err := s.templates["locked"].ExecuteTemplate(w, "stopped", map[string]any{"Assets": s.assets})
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}
	s.Stop()
	return err
}

func (s *Server) asset(w http.ResponseWriter, r *http.Request) error {
	asset, err := s.Service.Asset(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", asset.MIME)
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	_, err = w.Write(asset.Data)
	return err
}

func (s *Server) routes(mux *http.ServeMux) {
	get := func(pattern string, h handler) { mux.HandleFunc("GET "+pattern, s.page(h)) }
	post := func(pattern string, h handler) { mux.HandleFunc("POST "+pattern, s.page(h)) }

	get("/{$}", s.dashboard)
	get("/reports", s.reports)
	get("/reports.csv", s.reportCSV)
	get("/search", s.search)
	get("/assets/{id}", s.asset)
	post("/logos", s.uploadLogo)
	post("/theme", s.setTheme)
	post("/quit", s.quit)

	for _, kind := range core.Kinds {
		base := "/" + kindPath(kind)
		get(base, s.documentList(kind))
		get(base+"/export.csv", s.documentCSV(kind))
		get(base+"/{id}", s.documentDetail(kind))
		get(base+"/{id}/preview", s.documentPreview(kind, false))
		get(base+"/{id}/print", s.documentPreview(kind, true))
		get(base+"/{id}/pdf", s.documentPDF(kind))
		if kind == core.Receipts {
			get(base+"/new", s.receiptForm)
			post(base, s.receiptCreate)
			continue
		}
		get(base+"/new", s.documentNew(kind))
		post(base, s.documentSave(kind))
		post(base+"/live", s.documentLive(kind))
		get(base+"/{id}/edit", s.documentEdit(kind))
		post(base+"/{id}", s.documentSave(kind))
		post(base+"/{id}/{action}", s.documentAction(kind))
	}
	get("/credit-notes/lines", s.creditLines)

	for _, d := range s.directories() {
		base := "/" + d.path
		get(base, s.directoryList(d))
		get(base+"/export.csv", s.directoryCSV(d))
		get(base+"/new", s.directoryForm(d))
		post(base, s.directorySave(d))
		get(base+"/{id}", d.detail)
		if d.path != "payments" {
			get(base+"/{id}/edit", s.directoryForm(d))
			post(base+"/{id}", s.directorySave(d))
		}
	}
	post("/clients/{id}/{action}", s.archive("clients", s.Service.ArchiveClient))
	post("/products/{id}/{action}", s.archive("products", s.Service.ArchiveProduct))
	post("/payments/{id}/reverse", s.paymentReverse)

	mux.Handle("GET /settings", http.RedirectHandler("/settings/business", http.StatusSeeOther))
	get("/settings/{section}", s.settingsPage)
	post("/settings/{section}", s.settingsSave)
	get("/settings/appearance/preview", s.appearancePreview)
	get("/setup", s.setupPage)
	post("/setup", s.setupSave)

	get("/backup", s.backupPage)
	post("/backups", s.backupCreate)
	get("/backups/{id}/download", s.backupDownload)
	get("/data/export", s.dataExport)
	post("/backup/inspect", s.backupInspect)
	post("/backup/restore", s.backupRestore)
	post("/backup/schedule", s.backupSchedule)

	get("/settings/mcp", s.mcpPage)
	get("/settings/mcp/chatgpt-plugin.zip", s.chatGPTPlugin)
	post("/settings/mcp", s.mcpSave)
	post("/settings/mcp/requests/{id}/{decision}", s.mcpDecide)

	// Bookmarks from the static preview keep working.
	for _, name := range []string{"index", "invoices", "quotes", "receipts", "credits", "clients", "products", "payments", "expenses", "reports", "settings", "backup", "mcp", "setup"} {
		target := map[string]string{"index": "/", "credits": "/credit-notes", "mcp": "/settings/mcp"}[name]
		if target == "" {
			target = "/" + name
		}
		mux.Handle("GET /"+name+".html", http.RedirectHandler(target, http.StatusMovedPermanently))
	}
	mux.HandleFunc("/", s.page(func(http.ResponseWriter, *http.Request) error {
		return &httpError{http.StatusNotFound, "This page does not exist."}
	}))
}

func kindPath(kind core.Kind) string {
	if kind == core.Credits {
		return "credit-notes"
	}
	return string(kind)
}

func recordURL(kind, id string) string {
	if kind == string(core.Credits) {
		kind = "credit-notes"
	}
	return "/" + kind + "/" + url.PathEscape(id)
}

func appVersion() string { return config.Version }
