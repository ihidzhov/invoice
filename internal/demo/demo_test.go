package demo

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/ihidzhov/invoice/internal/auth"
	"github.com/ihidzhov/invoice/internal/core"
	"github.com/ihidzhov/invoice/internal/database"
)

func TestSeedRunsOnce(t *testing.T) {
	db, err := database.Open(context.Background(), filepath.Join(t.TempDir(), "demo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := core.New(db)
	for range 2 {
		if err := Seed(context.Background(), s); err != nil {
			t.Fatal(err)
		}
		ctx, err := s.LocalContext(context.Background(), auth.Web)
		if err != nil {
			t.Fatal(err)
		}
		for kind, want := range map[core.Kind]int{core.Invoices: 50, core.Quotes: 15, core.Credits: 2} {
			if list, err := s.Documents(ctx, kind, core.Filter{}); err != nil || list.Total != want {
				t.Errorf("%d %s, %v", list.Total, kind, err)
			}
		}
	}
	if err := core.Verify(context.Background(), db); err != nil {
		t.Error(err)
	}
}
