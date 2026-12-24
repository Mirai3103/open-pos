package testdb

import (
	"context"
	"database/sql"
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

// QueryCounter counts the statements a pool sends to PostgreSQL, transaction
// control included. Tests compare two counts, so constant overhead cancels out.
type QueryCounter struct{ n atomic.Int64 }

// TraceQueryStart implements pgx.QueryTracer.
func (c *QueryCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.n.Add(1)
	return ctx
}

// TraceQueryEnd implements pgx.QueryTracer.
func (c *QueryCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// During returns how many statements fn sent through the counted pool.
func (c *QueryCounter) During(fn func()) int64 {
	before := c.n.Load()
	fn()
	return c.n.Load() - before
}

// OpenCounted opens a second pool on db's database whose statements are
// counted. It traces at the driver, so it also sees queries issued inside
// transactions a handler begins itself, which a sqlc DBTX wrapper would miss.
func OpenCounted(t testing.TB, db *sql.DB) (*sql.DB, *QueryCounter) {
	t.Helper()

	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatalf("reserve connection to copy its configuration: %v", err)
	}
	defer func() { _ = conn.Close() }()

	var cfg *pgx.ConnConfig
	if err := conn.Raw(func(driverConn any) error {
		pgxConn, ok := driverConn.(*stdlib.Conn)
		if !ok {
			return fmt.Errorf("unexpected driver connection %T", driverConn)
		}
		cfg = pgxConn.Conn().Config()
		return nil
	}); err != nil {
		t.Fatalf("copy connection configuration: %v", err)
	}

	counter := &QueryCounter{}
	cfg.Tracer = counter
	counted := stdlib.OpenDB(*cfg)
	t.Cleanup(func() { _ = counted.Close() })
	return counted, counter
}
