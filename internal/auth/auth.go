// Package auth identifies who performs an operation and holds the single
// authorization decision used by every business service.
//
// Local Mode always resolves the internal owner of the database. A later
// Server Mode can resolve actors from accounts instead, without changes to the
// services that call Authorize.
package auth

import (
	"context"
	"errors"
	"fmt"
)

// Channel tells how a request reached the application.
type Channel string

const (
	Web    Channel = "web"
	MCP    Channel = "mcp"
	CLI    Channel = "cli"
	System Channel = "system"
)

// Permission names one capability of the business services.
type Permission string

const (
	Read          Permission = "read"
	WriteDrafts   Permission = "drafts:write"       // create and change drafts, clients and catalog items
	Finalize      Permission = "documents:finalize" // issue, void, delete, convert
	WritePayments Permission = "payments:write"
	WriteExpenses Permission = "expenses:write"
	Configure     Permission = "settings:write"
	ManageData    Permission = "data:manage" // backups, restore, import, export
)

// Actor is the authenticated subject of a request.
type Actor struct {
	OwnerID string // owner of the data the actor works with
	Channel Channel
	// ReadOnly removes every write permission, whatever the channel.
	ReadOnly bool
}

var ErrForbidden = errors.New("this operation is not allowed")

type key struct{}

func WithActor(ctx context.Context, actor Actor) context.Context {
	return context.WithValue(ctx, key{}, actor)
}

// Authorize returns the current actor when it holds the permission.
func Authorize(ctx context.Context, permission Permission) (Actor, error) {
	actor, ok := ctx.Value(key{}).(Actor)
	if !ok || actor.OwnerID == "" {
		return Actor{}, fmt.Errorf("%w: no actor", ErrForbidden)
	}
	if !allowed(actor, permission) {
		return Actor{}, ErrForbidden
	}
	return actor, nil
}

func allowed(actor Actor, permission Permission) bool {
	if permission == Read {
		return true
	}
	if actor.ReadOnly {
		return false
	}
	switch actor.Channel {
	case Web, CLI, System:
		return true
	case MCP:
		// AI clients can prepare drafts. They can never finalize documents,
		// record payments, change settings or touch backups.
		return permission == WriteDrafts
	}
	return false
}
