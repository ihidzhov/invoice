package core

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/ihidzhov/invoice/internal/auth"
)

// MCPPermissions control the built-in MCP server. Everything is off by default.
type MCPPermissions struct{ Enabled, Read, Write, Confirm bool }

func (s *Service) MCPPermissions(ctx context.Context) (p MCPPermissions, err error) {
	actor, err := auth.Authorize(ctx, auth.Read)
	if err != nil {
		return p, err
	}
	err = s.db.QueryRowContext(ctx, "SELECT enabled, allow_read, allow_write, confirm_writes FROM mcp_permissions WHERE owner_id = ?", actor.OwnerID).
		Scan(&p.Enabled, &p.Read, &p.Write, &p.Confirm)
	return p, err
}

func (s *Service) SaveMCPPermissions(ctx context.Context, p MCPPermissions) error {
	return s.write(ctx, auth.Configure, func(t *tx) error {
		if err := t.exec("UPDATE mcp_permissions SET enabled=?, allow_read=?, allow_write=?, confirm_writes=? WHERE owner_id=?", p.Enabled, p.Read, p.Write, p.Confirm, t.owner); err != nil {
			return err
		}
		return t.log("updated", "mcp", "", "", "MCP permissions")
	})
}

// LogMCP records that a tool ran and how it ended, without its arguments.
func (s *Service) LogMCP(ctx context.Context, tool, outcome string) error {
	return s.write(ctx, auth.Read, func(t *tx) error { return t.log(outcome, "mcp_tool", "", "", tool) })
}

// MCPActivity returns recent tool calls and connections.
func (s *Service) MCPActivity(ctx context.Context, limit int) ([]Event, error) {
	actor, err := auth.Authorize(ctx, auth.Read)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT at, channel, action, entity_type, entity_id, label FROM activity
		WHERE owner_id = ? AND channel = 'mcp' AND entity_type = 'mcp_tool' ORDER BY id DESC LIMIT ?`, actor.OwnerID, limit)
	return collect(rows, err, scanEvent)
}

// ChangeRequest is a write that an AI client asked for. It takes effect only
// when the owner approves it in the application.
type ChangeRequest struct {
	ID, Tool, Summary, State, ResultID, CreatedAt string
	Arguments                                     json.RawMessage
}

const requestSelect = "SELECT id, tool, summary, state, result_id, created_at, arguments FROM mcp_requests WHERE owner_id = ?"

func scanRequest(r interface{ Scan(...any) error }) (c ChangeRequest, err error) {
	var arguments string
	err = r.Scan(&c.ID, &c.Tool, &c.Summary, &c.State, &c.ResultID, &c.CreatedAt, &arguments)
	c.Arguments = json.RawMessage(arguments)
	if err == sql.ErrNoRows {
		err = ErrNotFound
	}
	return c, err
}

const maxPendingRequests = 50

func (s *Service) AddChangeRequest(ctx context.Context, tool, summary string, arguments any) (string, error) {
	body, err := json.Marshal(arguments)
	if err != nil {
		return "", err
	}
	id := newID()
	return id, s.write(ctx, auth.WriteDrafts, func(t *tx) error {
		var pending int
		if err := t.scan("SELECT count(*) FROM mcp_requests WHERE owner_id = ? AND state = 'pending'", []any{t.owner}, &pending); err != nil {
			return err
		}
		if pending >= maxPendingRequests {
			return conflict("Too many changes are waiting for approval. Review them in FastInvoice under AI & MCP first.")
		}
		return t.exec("INSERT INTO mcp_requests (id, owner_id, tool, arguments, summary, state, created_at) VALUES (?,?,?,?,?,'pending',?)", id, t.owner, tool, string(body), summary, t.stamp)
	})
}

func (s *Service) ChangeRequest(ctx context.Context, id string) (ChangeRequest, error) {
	actor, err := auth.Authorize(ctx, auth.Read)
	if err != nil {
		return ChangeRequest{}, err
	}
	return scanRequest(s.db.QueryRowContext(ctx, requestSelect+" AND id = ?", actor.OwnerID, id))
}

func (s *Service) PendingRequests(ctx context.Context) ([]ChangeRequest, error) {
	actor, err := auth.Authorize(ctx, auth.Read)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, requestSelect+" AND state = 'pending' ORDER BY created_at", actor.OwnerID)
	return collect(rows, err, func(r *sql.Rows) (ChangeRequest, error) { return scanRequest(r) })
}

// DecideRequest closes a pending request. Claiming it first makes sure that a
// request approved twice, for example in two windows, runs only once.
func (s *Service) DecideRequest(ctx context.Context, id string, approve bool) error {
	return s.write(ctx, auth.Configure, func(t *tx) error {
		state := "rejected"
		if approve {
			state = "approved"
		}
		if err := t.execOne(conflict("This request has already been decided."), "UPDATE mcp_requests SET state = ?, decided_at = ? WHERE id = ? AND owner_id = ? AND state = 'pending'",
			state, t.stamp, id, t.owner); err != nil {
			return err
		}
		return t.log(state, "mcp_request", id, "", "Change request")
	})
}

// FinishRequest stores the created record, or reopens the request on failure.
func (s *Service) FinishRequest(ctx context.Context, id, resultID string) error {
	return s.write(ctx, auth.Configure, func(t *tx) error {
		if resultID == "" {
			return t.exec("UPDATE mcp_requests SET state = 'pending', decided_at = '' WHERE id = ? AND owner_id = ?", id, t.owner)
		}
		return t.exec("UPDATE mcp_requests SET result_id = ? WHERE id = ? AND owner_id = ?", resultID, id, t.owner)
	})
}
