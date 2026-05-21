// Package migrate applies the database schema on startup. The schema is
// idempotent (CREATE ... IF NOT EXISTS), so applying it every boot is safe and
// removes a manual deploy step.
package migrate

import (
	"context"
	_ "embed"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed schema.sql
var schema string

// Apply runs the embedded schema against the pool.
func Apply(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, schema)
	return err
}
