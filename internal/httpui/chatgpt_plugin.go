package httpui

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
)

// chatGPTPlugin packages the executable and workspace paths of this installation.
func (s *Server) chatGPTPlugin(w http.ResponseWriter, r *http.Request) error {
	if s.Executable == "" {
		return fmt.Errorf("FastInvoice executable path is unavailable")
	}
	args := []string{"mcp"}
	if s.DataDir != "" {
		args = append(args, "--data-dir", s.DataDir)
	}
	server := map[string]any{"type": "stdio", "command": s.Executable, "args": args}
	interfaceInfo := map[string]any{
		"displayName": "FastInvoice", "shortDescription": "Ask about your invoices",
		"longDescription": "Connect to FastInvoice on this computer to read records and prepare drafts.",
		"developerName":   "FastInvoice", "category": "Productivity",
		"capabilities":  []string{"Read FastInvoice records", "Prepare drafts"},
		"defaultPrompt": "Which invoices are overdue in FastInvoice?",
	}
	manifest := map[string]any{
		"$schema": "https://agent-plugins.org/schemas/1.0.0/plugin.schema.json",
		"name":    "fastinvoice", "version": "0.1.0", "description": "Connect to FastInvoice on this computer.",
		"author": map[string]string{"name": "FastInvoice"}, "license": "MIT",
		"extensions": map[string]any{"com.openai": map[string]any{"interface": interfaceInfo}},
	}
	legacy := map[string]any{"name": "fastinvoice", "version": "0.1.0", "description": "Connect to FastInvoice on this computer.", "author": map[string]string{"name": "FastInvoice"}, "license": "MIT", "mcpServers": "./.mcp.json", "interface": interfaceInfo}
	files := []struct {
		name string
		data any
	}{
		{"plugin.json", manifest},
		{"mcp.json", map[string]any{"$schema": "https://agent-plugins.org/schemas/1.0.0/mcp.schema.json", "mcpServers": map[string]any{"fastinvoice": server}}},
		{".codex-plugin/plugin.json", legacy},
		{".mcp.json", map[string]any{"mcpServers": map[string]any{"fastinvoice": server}}},
	}
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for _, file := range files {
		f, err := z.Create(file.name)
		if err != nil {
			return err
		}
		if err := json.NewEncoder(f).Encode(file.data); err != nil {
			return err
		}
	}
	if err := z.Close(); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="FastInvoice-ChatGPT.zip"`)
	w.Header().Set("Cache-Control", "no-store")
	_, err := w.Write(out.Bytes())
	return err
}
