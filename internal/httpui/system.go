package httpui

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ihidzhov/invoice/internal/backup"
	"github.com/ihidzhov/invoice/internal/core"
	"github.com/ihidzhov/invoice/internal/format"
	"github.com/ihidzhov/invoice/internal/mcpserver"
)

type backupRow struct {
	Info                  backup.Info
	Created, Kind, Detail string
}

type backupView struct {
	History  []backupRow
	Folder   string
	Schedule []Field
}

func (s *Server) backupRender(w http.ResponseWriter, r *http.Request, problem error) error {
	settings, f, err := s.preferences(r)
	if err != nil {
		return err
	}
	history, err := s.Backups.History(r.Context())
	if err != nil {
		return err
	}
	view := backupView{Folder: s.Backups.Dir(), Schedule: []Field{
		selectField("frequency", "Automatic backup", settings.BackupFrequency, Option{"manual", "Manual only"}, Option{"daily", "Daily"}, Option{"weekly", "Weekly"}),
		numberField("retention", "Automatic backups to keep", strconv.Itoa(settings.BackupRetention), "min", "1", "max", "365", "step", "1")}}
	kinds := map[string]string{"manual": "Manual", "automatic": "Automatic", "safety": "Before a restore"}
	for _, info := range history {
		view.History = append(view.History, backupRow{info, f.Time(info.CreatedAt, settings.Location()), kinds[info.Kind], format.Bytes(info.Size)})
	}
	status := http.StatusOK
	if problem != nil {
		status = http.StatusUnprocessableEntity
		for i := range view.Schedule {
			view.Schedule[i].Value = r.PostFormValue(view.Schedule[i].Name)
		}
		applyErrors(view.Schedule, problem)
	}
	return s.render(w, r, status, "backup", &View{Active: "backup", Data: view, Heading: Heading{Title: "Backup & restore", Description: "Save copies of your workspace and restore them when needed."}})
}

func (s *Server) backupPage(w http.ResponseWriter, r *http.Request) error {
	return s.backupRender(w, r, nil)
}

func (s *Server) backupCreate(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.Backups.Create(r.Context(), "manual"); err != nil {
		return err
	}
	return s.done(w, r, "/backup", "Backup created. Download it and keep a copy on another device.")
}

func (s *Server) backupDownload(w http.ResponseWriter, r *http.Request) error {
	info, path, err := s.Backups.File(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", contentDisposition("attachment", info.FileName))
	stat, err := file.Stat()
	if err != nil {
		return err
	}
	http.ServeContent(w, r, "", stat.ModTime(), file)
	return nil
}

func (s *Server) dataExport(w http.ResponseWriter, r *http.Request) error {
	today, err := s.Service.Today(r.Context())
	if err != nil {
		return err
	}
	var body bytes.Buffer
	if err := s.Backups.Export(r.Context(), &body); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", contentDisposition("attachment", "fastinvoice-data-"+today+".json"))
	_, err = body.WriteTo(w)
	return err
}

type restoreView struct {
	Candidate backup.Candidate
	Created   string
}

// backupInspect validates a chosen file and shows what a restore would replace.
func (s *Server) backupInspect(w http.ResponseWriter, r *http.Request) error {
	var source string
	var in io.ReadCloser
	if id := r.PostFormValue("backup"); id != "" {
		info, path, err := s.Backups.File(r.Context(), id)
		if err != nil {
			return err
		}
		if in, err = os.Open(path); err != nil {
			return err
		}
		source = info.FileName
	} else {
		file, header, err := r.FormFile("workspace")
		if errors.Is(err, http.ErrMissingFile) || errors.Is(err, http.ErrNotMultipart) {
			return s.refuse(w, r, "/backup", &httpError{http.StatusUnprocessableEntity, "Choose a FastInvoice backup or data file."})
		} else if err != nil {
			return err
		}
		in, source = file, filepath.Base(header.Filename)
	}
	defer in.Close()
	candidate, err := s.Backups.Inspect(r.Context(), source, in)
	if err != nil {
		return s.refuse(w, r, "/backup", err)
	}
	settings, f, err := s.preferences(r)
	if err != nil {
		return err
	}
	view := restoreView{Candidate: candidate, Created: f.Time(candidate.CreatedAt, settings.Location())}
	return s.render(w, r, http.StatusOK, "restore", &View{Active: "backup", Data: view,
		Heading: Heading{Title: "Review replacement", Description: "The file is valid. Nothing has been changed yet.", Back: &Button{Text: "Backup & restore", Href: "/backup"}}})
}

func (s *Server) backupRestore(w http.ResponseWriter, r *http.Request) error {
	safety, err := s.Backups.Restore(r.Context(), r.PostFormValue("candidate"))
	if err != nil {
		return s.refuse(w, r, "/backup", err)
	}
	return s.done(w, r, "/backup", "Workspace restored. The previous data was saved as "+safety.FileName+".")
}

func (s *Server) backupSchedule(w http.ResponseWriter, r *http.Request) error {
	retention, _ := strconv.Atoi(r.PostFormValue("retention"))
	err := s.Service.UpdatePreferences(r.Context(), func(p *core.Preferences) {
		p.BackupFrequency, p.BackupRetention = r.PostFormValue("frequency"), retention
	})
	if status, _ := describe(err); err != nil && status < http.StatusInternalServerError {
		return s.backupRender(w, r, err)
	} else if err != nil {
		return err
	}
	return s.done(w, r, "/backup", "Backup schedule saved.")
}

type mcpClient struct{ Name, Detail, Code, Docs, Download string }

type mcpTool struct {
	mcpserver.Tool
	Allowed bool
}

type mcpRequest struct{ ID, Tool, Summary, Created, Arguments string }

type mcpEvent struct{ Tool, Outcome, At string }

type mcpView struct {
	Permissions core.MCPPermissions
	Fields      []Field
	Details     []Detail
	Tools       []mcpTool
	Clients     []mcpClient
	Requests    []mcpRequest
	Activity    []mcpEvent
}

// quote prepares a path for a POSIX shell.
func quote(path string) string {
	if strings.IndexFunc(path, func(r rune) bool {
		return !strings.ContainsRune("/._-+:", r) && (r < '0' || r > '9') && (r < 'A' || r > 'Z') && (r < 'a' || r > 'z')
	}) < 0 {
		return path
	}
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}

func (s *Server) mcpClients() []mcpClient {
	type entry struct {
		Command string   `json:"command"`
		Args    []string `json:"args"`
	}
	args := []string{"mcp"}
	if s.DataDir != "" {
		args = append(args, "--data-dir", s.DataDir)
	}
	var config bytes.Buffer
	encoder := json.NewEncoder(&config)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	encoder.Encode(map[string]any{"mcpServers": map[string]entry{"fastinvoice": {s.Executable, args}}})
	command := quote(s.Executable)
	for _, arg := range args {
		command += " " + quote(arg)
	}
	return []mcpClient{
		{"Claude Desktop", "Open Settings → Developer → Edit Config, add this entry, then quit and restart Claude Desktop. Keep other servers that are already listed.", strings.TrimSpace(config.String()), "https://modelcontextprotocol.io/docs/develop/connect-local-servers", ""},
		{"Claude Code", "Run this command in a terminal. Add --scope user before the name to use FastInvoice in every project.", "claude mcp add --transport stdio fastinvoice -- " + command, "https://code.claude.com/docs/en/mcp", ""},
		{"ChatGPT Desktop", "Experimental: this plugin may not work with every ChatGPT account or chat mode. Download the plugin ZIP for this computer. In ChatGPT on the web, open Plugins and choose Add ZIP file if available. Then open ChatGPT Desktop and use FastInvoice in a new conversation. The ZIP contains the program and data folder paths for this installation; regenerate it if they change. ZIP import depends on your ChatGPT account.", "", "https://help.openai.com/en/articles/20001256-plugins-in-chatgpt", "/settings/mcp/chatgpt-plugin.zip"},
		{"Other MCP clients", "For a client that starts local stdio servers, use this command. The client must run on this computer.", command, "https://modelcontextprotocol.io/clients", ""},
	}
}

func (s *Server) mcpPage(w http.ResponseWriter, r *http.Request) error {
	settings, f, err := s.preferences(r)
	if err != nil {
		return err
	}
	p, err := s.Service.MCPPermissions(r.Context())
	if err != nil {
		return err
	}
	pending, err := s.Service.PendingRequests(r.Context())
	if err != nil {
		return err
	}
	events, err := s.Service.MCPActivity(r.Context(), 10)
	if err != nil {
		return err
	}
	view := mcpView{Permissions: p, Clients: s.mcpClients(), Fields: []Field{checkbox("enabled", "Enable MCP access", p.Enabled), checkbox("read", "Allow read-only tools", p.Read),
		checkbox("write", "Allow write tools", p.Write), checkbox("confirm", "Require confirmation for write operations", p.Confirm)}}
	for _, tool := range mcpserver.Tools() {
		view.Tools = append(view.Tools, mcpTool{tool, p.Enabled && (tool.Access == "Read" && p.Read || tool.Access == "Write" && p.Write)})
	}
	for _, request := range pending {
		var arguments bytes.Buffer
		json.Indent(&arguments, request.Arguments, "", "  ")
		view.Requests = append(view.Requests, mcpRequest{request.ID, request.Tool, request.Summary, f.Time(request.CreatedAt, settings.Location()), arguments.String()})
	}
	last := "No tool calls yet"
	for i, event := range events {
		at := f.Time(event.At, settings.Location())
		if i == 0 {
			last = at
		}
		view.Activity = append(view.Activity, mcpEvent{event.Label, capitalize(event.Action), at})
	}
	view.Details = []Detail{{"MCP access", map[bool]string{true: "Enabled", false: "Disabled"}[p.Enabled], ""}, {"Server", "Started by the AI client", ""}, {"Last tool call", last, ""}, {"Transport", "Stdio on this computer", ""}}
	return s.render(w, r, http.StatusOK, "mcp", &View{Active: "mcp", Data: view, Heading: Heading{Title: "AI & MCP", Description: "Connect a local AI client and choose what it can do."}})
}

func (s *Server) mcpSave(w http.ResponseWriter, r *http.Request) error {
	has := func(name string) bool { return r.PostFormValue(name) != "" }
	if err := s.Service.SaveMCPPermissions(r.Context(), core.MCPPermissions{Enabled: has("enabled"), Read: has("read"), Write: has("write"), Confirm: has("confirm")}); err != nil {
		return err
	}
	return s.done(w, r, "/settings/mcp", "MCP permissions saved.")
}

func (s *Server) mcpDecide(w http.ResponseWriter, r *http.Request) error {
	const back = "/settings/mcp"
	ctx, id, decision := r.Context(), r.PathValue("id"), r.PathValue("decision")
	if decision != "approve" && decision != "reject" {
		return core.ErrNotFound
	}
	request, err := s.Service.ChangeRequest(ctx, id)
	if err != nil {
		return err
	}
	if err := s.Service.DecideRequest(ctx, id, decision == "approve"); err != nil {
		return s.refuse(w, r, back, err)
	}
	if decision == "reject" {
		return s.done(w, r, back, "Change rejected.")
	}
	saved, err := mcpserver.Apply(ctx, s.Service, request.Tool, request.Arguments)
	if err != nil {
		if reopenErr := s.Service.FinishRequest(ctx, id, ""); reopenErr != nil {
			return reopenErr
		}
		return s.refuse(w, r, back, err)
	}
	if err := s.Service.FinishRequest(ctx, id, saved); err != nil {
		return err
	}
	return s.done(w, r, recordURL(mcpserver.RecordKind(request.Tool), saved), "Change approved and saved.")
}
