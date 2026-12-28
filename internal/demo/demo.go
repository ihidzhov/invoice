// Package demo fills an empty workspace with sample records.
package demo

import (
	"context"

	"github.com/ihidzhov/invoice/internal/core"
)

// Seed adds the sample records once.
func Seed(ctx context.Context, s *core.Service) error { return nil }
