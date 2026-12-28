package auth

import (
	"context"
	"testing"
)

func TestAuthorize(t *testing.T) {
	all := []Permission{Read, WriteDrafts, Finalize, WritePayments, WriteExpenses, Configure, ManageData}
	for _, c := range []struct {
		actor   Actor
		allowed map[Permission]bool
	}{
		{Actor{}, nil},
		{Actor{OwnerID: "o", Channel: "unknown"}, map[Permission]bool{Read: true}},
		{Actor{OwnerID: "o", Channel: MCP}, map[Permission]bool{Read: true, WriteDrafts: true}},
		{Actor{OwnerID: "o", Channel: MCP, ReadOnly: true}, map[Permission]bool{Read: true}},
		{Actor{OwnerID: "o", Channel: Web}, map[Permission]bool{Read: true, WriteDrafts: true, Finalize: true, WritePayments: true, WriteExpenses: true, Configure: true, ManageData: true}},
	} {
		for _, permission := range all {
			_, err := Authorize(WithActor(context.Background(), c.actor), permission)
			if (err == nil) != c.allowed[permission] {
				t.Errorf("%+v %s: %v", c.actor, permission, err)
			}
		}
	}
	if _, err := Authorize(context.Background(), Read); err == nil {
		t.Error("a request without an actor was allowed")
	}
}
