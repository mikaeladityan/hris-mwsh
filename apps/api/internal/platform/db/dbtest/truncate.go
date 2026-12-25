package dbtest

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// TruncateCascade runs one TRUNCATE statement in a transaction that first sets "hris.ledger_maintenance" to 'on'
// (SET LOCAL). The leave ledger tables refuse every TRUNCATE without that setting (migration 00047), and a
// "TRUNCATE employees CASCADE" or "TRUNCATE accounts CASCADE" reaches them through their foreign keys.
// The setting lasts for this transaction only. Production code never sets it. Use this helper for every
// TRUNCATE in a test that can reach employees, accounts, or the leave tables.
func TruncateCascade(t testing.TB, pool *pgxpool.Pool, statement string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("dbtest truncate: begin: %v", err)
	}
	// After a successful Commit, Rollback returns pgx.ErrTxClosed, which this defer ignores.
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SET LOCAL hris.ledger_maintenance = 'on'`); err != nil {
		t.Fatalf("dbtest truncate: set maintenance: %v", err)
	}
	if _, err := tx.Exec(ctx, statement); err != nil {
		t.Fatalf("dbtest truncate: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("dbtest truncate: commit: %v", err)
	}
}
