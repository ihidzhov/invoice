package mcpserver

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ihidzhov/invoice/internal/auth"
	"github.com/ihidzhov/invoice/internal/core"
	"github.com/ihidzhov/invoice/internal/database"
)

type fixture struct {
	*testing.T
	*core.Service
	ctx                      context.Context
	session                  *mcp.ClientSession
	client, invoice, product string
}

func setup(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	f := &fixture{T: t, Service: core.New(db)}
	if f.ctx, err = f.LocalContext(ctx, auth.Web); err != nil {
		t.Fatal(err)
	}
	f.check(f.SaveBusiness(f.ctx, core.Business{Name: "Harbor Studio", ReturnAddress: "SECRET-RETURN"}))
	f.check(f.SavePaymentSettings(f.ctx, []string{"Check"}, "SECRET-BANK", ""))
	f.client, err = f.SaveClient(f.ctx, core.Client{Type: "company", Name: "Cam Reed", Company: "Oak LLC", Currency: "USD", Terms: 30, Notes: "SECRET-NOTE"})
	f.check(err)
	f.product, err = f.SaveProduct(f.ctx, core.ProductInput{Type: "service", Name: "Consulting", Unit: "hour", Price: "100", Currency: "USD", Tax: "8.25"})
	f.check(err)
	in, err := f.NewInput(f.ctx, core.Invoices, f.client, "")
	f.check(err)
	in.Items = []core.ItemInput{{Description: "Work", Quantity: "1", Unit: "item", Price: "250", Discount: "0", Tax: "0"}}
	f.invoice, err = f.SaveDocument(f.ctx, core.Invoices, in, true)
	f.check(err)
	server, client := mcp.NewInMemoryTransports()
	_, err = New(f.Service).Connect(ctx, server, nil)
	f.check(err)
	f.session, err = mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, client, nil)
	f.check(err)
	t.Cleanup(func() { f.session.Close() })
	return f
}

func (f *fixture) check(err error) {
	f.Helper()
	if err != nil {
		f.Fatal(err)
	}
}

func (f *fixture) allow(p core.MCPPermissions) { f.Helper(); f.check(f.SaveMCPPermissions(f.ctx, p)) }

// call returns the structured result, or the message of a refused call.
func (f *fixture) call(tool string, arguments any) (map[string]any, string) {
	f.Helper()
	result, err := f.session.CallTool(f.ctx, &mcp.CallToolParams{Name: tool, Arguments: arguments})
	if err != nil {
		return nil, err.Error()
	}
	if result.IsError {
		return nil, result.Content[0].(*mcp.TextContent).Text
	}
	body, err := json.Marshal(result.StructuredContent)
	f.check(err)
	if strings.Contains(string(body), "SECRET") {
		f.Errorf("%s exposes private data: %s", tool, body)
	}
	var out map[string]any
	f.check(json.Unmarshal(body, &out))
	return out, ""
}

func TestToolsListMatchesTheDocumentedSet(t *testing.T) {
	f := setup(t)
	list, err := f.session.ListTools(f.ctx, nil)
	f.check(err)
	if len(list.Tools) != len(Tools()) {
		t.Errorf("%d tools served, %d described", len(list.Tools), len(Tools()))
	}
	for _, tool := range list.Tools {
		for _, forbidden := range []string{"sql", "shell", "read_file", "write_file", "delete", "void", "issue_", "record_payment", "restore"} {
			if strings.Contains(tool.Name, forbidden) {
				t.Errorf("unexpected tool %s", tool.Name)
			}
		}
	}
}

func TestDisabledByDefaultAndReadOnly(t *testing.T) {
	f := setup(t)
	if _, problem := f.call("list_clients", nil); !strings.Contains(problem, "turned off") {
		t.Errorf("default access: %q", problem)
	}
	f.allow(core.MCPPermissions{Enabled: true, Read: true, Confirm: true})
	if _, problem := f.call("create_client", map[string]any{"name": "Ann"}); !strings.Contains(problem, "write tools are turned off") {
		t.Errorf("write in read-only mode: %q", problem)
	}
	if _, problem := f.call("list_clients", nil); problem != "" {
		t.Error(problem)
	}
	// Turning access off works for a session that is already open.
	f.allow(core.MCPPermissions{Read: true, Confirm: true})
	if _, problem := f.call("list_clients", nil); !strings.Contains(problem, "turned off") {
		t.Errorf("after turning access off: %q", problem)
	}
}

func TestEveryReadTool(t *testing.T) {
	f := setup(t)
	f.allow(core.MCPPermissions{Enabled: true, Read: true, Confirm: true})
	arguments := map[string]map[string]any{"search_clients": {"query": "oak"}, "get_client": {"id": f.client}, "get_client_history": {"id": f.client}, "get_invoice": {"id": f.invoice}}
	for _, tool := range Tools() {
		if tool.Access != "Read" {
			continue
		}
		if _, problem := f.call(tool.Name, arguments[tool.Name]); problem != "" {
			t.Errorf("%s: %s", tool.Name, problem)
		}
	}
	out, _ := f.call("get_invoice", map[string]any{"id": f.invoice})
	if out["total"] != "250.00" || out["number"] != "INV-0001" {
		t.Errorf("invoice %v", out)
	}
	if _, problem := f.call("get_invoice", map[string]any{"id": "' OR 1=1"}); !strings.Contains(problem, "no record") {
		t.Errorf("unknown ID: %q", problem)
	}
}

func (f *fixture) draftArguments() map[string]any {
	return map[string]any{"clientId": f.client, "items": []any{map[string]any{"productId": f.product, "quantity": "2"}}}
}

func TestWritesWaitForApproval(t *testing.T) {
	f := setup(t)
	f.allow(core.MCPPermissions{Enabled: true, Read: true, Write: true, Confirm: true})
	for _, call := range []struct {
		tool      string
		arguments map[string]any
	}{
		{"create_client", map[string]any{"name": "Ann", "billingAddress": map[string]any{"city": "Austin", "state": "Texas", "postalCode": "78701", "country": "US"}}},
		{"create_product", map[string]any{"name": "Audit", "price": "80"}}, {"create_invoice_draft", f.draftArguments()}, {"create_quote_draft", f.draftArguments()},
	} {
		out, problem := f.call(call.tool, call.arguments)
		if problem != "" || out["status"] != "pending_approval" || out["id"] != nil {
			t.Fatalf("%s: %v %s", call.tool, out, problem)
		}
		request, err := f.ChangeRequest(f.ctx, out["requestId"].(string))
		f.check(err)
		id, err := Apply(f.ctx, f.Service, request.Tool, json.RawMessage(request.Arguments))
		f.check(err)
		if kind := RecordKind(call.tool); kind == "invoices" || kind == "quotes" {
			d, err := f.Document(f.ctx, core.Kind(kind), id)
			f.check(err)
			if d.State != "draft" || d.Number != "" || d.Totals.Total != 21650 || d.Items[0].TaxName != "Sales Tax" {
				t.Errorf("%s created %s %q %d", call.tool, d.State, d.Number, d.Totals.Total)
			}
		}
	}
	list, err := f.Clients(f.ctx, core.Filter{Query: "Ann"})
	f.check(err)
	if list.Total != 1 || list.Rows[0].BillingAddress.State != "TX" {
		t.Errorf("clients %+v", list.Rows)
	}
	_, problem := f.call("create_client", map[string]any{"name": "Bob", "taxId": "123-45-6789"})
	if !strings.Contains(problem, "Social Security Number") {
		t.Errorf("invalid request: %q", problem)
	}
}

func TestDirectWritesAndIssuedInvoices(t *testing.T) {
	f := setup(t)
	f.allow(core.MCPPermissions{Enabled: true, Read: true, Write: true})
	out, problem := f.call("create_invoice_draft", f.draftArguments())
	if problem != "" || out["status"] != "saved" {
		t.Fatalf("%v %s", out, problem)
	}
	id := out["id"].(string)
	if _, problem = f.call("update_invoice_draft", map[string]any{"id": id, "taxExempt": true, "shipping": "10"}); problem != "" {
		t.Fatal(problem)
	}
	if d, err := f.Document(f.ctx, core.Invoices, id); err != nil || d.Totals.Total != 21000 || !d.TaxExempt {
		t.Errorf("updated draft %+v, %v", d.Totals, err)
	}
	if _, problem = f.call("update_invoice_draft", map[string]any{"id": id, "version": 1, "notes": "stale"}); problem == "" {
		t.Error("a stale version was accepted")
	}
	if _, problem = f.call("update_invoice_draft", map[string]any{"id": f.invoice, "notes": "x"}); problem == "" {
		t.Error("an issued invoice was changed")
	}
}
