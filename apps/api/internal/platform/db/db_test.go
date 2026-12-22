package db_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "db"))
}

// Each test package owns one database cloned from the migrated template.
func TestPackageGetsItsOwnClone(t *testing.T) {
	pool := dbtest.Pool(t)

	var name string
	if err := pool.QueryRow(context.Background(), "SELECT current_database()").Scan(&name); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(name, "_test_db") {
		t.Fatalf("current database = %q, want a clone named <template>_db", name)
	}
}

// The clone carries the goose schema: tables, the trigger, and the extension.
func TestCloneHasMigratedSchema(t *testing.T) {
	pool := dbtest.Pool(t)

	var tables, triggers, trgm int
	err := pool.QueryRow(context.Background(), `
		SELECT
		  (SELECT count(*) FROM information_schema.tables
		     WHERE table_schema = 'public' AND table_name IN ('accounts','roles','refresh_tokens','logging_activities')),
		  (SELECT count(*) FROM pg_trigger WHERE tgname = 'accounts_sessions_revoked_at_monotonic'),
		  (SELECT count(*) FROM pg_extension WHERE extname = 'pg_trgm')`).Scan(&tables, &triggers, &trgm)
	if err != nil {
		t.Fatal(err)
	}
	if tables != 4 || triggers != 1 || trgm != 1 {
		t.Fatalf("tables=%d triggers=%d pg_trgm=%d", tables, triggers, trgm)
	}
}

// N2 / activity-log data.md: migration 00011 adds the nullable text column and 00012 builds the index
// (company_id, created_at DESC, id DESC) with CREATE INDEX CONCURRENTLY. An INVALID index (a failed build)
// would pass a name check, so the test reads indisvalid.
func TestLoggingActivitiesHasTheCompanyColumnAndAValidIndex(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()

	var dataType, nullable string
	err := pool.QueryRow(ctx, `
		SELECT data_type, is_nullable FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = 'logging_activities' AND column_name = 'company_id'`).
		Scan(&dataType, &nullable)
	if err != nil {
		t.Fatalf("column company_id: %v", err)
	}
	if dataType != "text" || nullable != "YES" {
		t.Fatalf("company_id = %s nullable=%s, want text nullable", dataType, nullable)
	}

	var valid, ready bool
	var def string
	err = pool.QueryRow(ctx, `
		SELECT i.indisvalid, i.indisready, pg_get_indexdef(i.indexrelid)
		FROM pg_index i JOIN pg_class c ON c.oid = i.indexrelid
		WHERE c.relname = 'logging_activities_company_created_idx'
		  AND i.indrelid = 'logging_activities'::regclass`).Scan(&valid, &ready, &def)
	if err != nil {
		t.Fatalf("index logging_activities_company_created_idx: %v", err)
	}
	if !valid || !ready {
		t.Fatalf("index indisvalid=%v indisready=%v, want both true (an INVALID index is a failed CONCURRENTLY build)", valid, ready)
	}
	for _, part := range []string{"company_id", "created_at DESC", "id DESC"} {
		if !strings.Contains(def, part) {
			t.Fatalf("index definition %q lacks %q", def, part)
		}
	}
}

func TestInTxCommitsOnNil(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	mustExec(t, pool, "CREATE TABLE IF NOT EXISTS intx_commit (v int)")

	err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO intx_commit VALUES (1)")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, "intx_commit"); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
}

func TestInTxRollsBackOnError(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	mustExec(t, pool, "CREATE TABLE IF NOT EXISTS intx_rollback (v int)")
	boom := errors.New("boom")

	err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "INSERT INTO intx_rollback VALUES (1)"); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	if n := count(t, pool, "intx_rollback"); n != 0 {
		t.Fatalf("rows = %d, want 0 after rollback", n)
	}
}

func TestInTxRollsBackOnPanicAndRepanics(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	mustExec(t, pool, "CREATE TABLE IF NOT EXISTS intx_panic (v int)")

	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("InTx swallowed the panic")
			}
		}()
		_ = db.InTx(ctx, pool, func(tx pgx.Tx) error {
			_, _ = tx.Exec(ctx, "INSERT INTO intx_panic VALUES (1)")
			panic("boom")
		})
	}()
	if n := count(t, pool, "intx_panic"); n != 0 {
		t.Fatalf("rows = %d, want 0 after panic", n)
	}
}

// The Prisma-style DATABASE_URL of the shared .env carries ?schema=public. pgx would send it
// to Postgres as a runtime parameter and fail, so the pool drops it.
func TestNormalizeURLDropsPrismaSchemaParam(t *testing.T) {
	got := db.NormalizeURL("postgresql://u@localhost:5432/d?schema=public&sslmode=disable")
	if got != "postgresql://u@localhost:5432/d?sslmode=disable" {
		t.Fatalf("got %q", got)
	}
	if got := db.NormalizeURL("postgresql://u@localhost:5432/d?schema=public"); got != "postgresql://u@localhost:5432/d" {
		t.Fatalf("got %q", got)
	}
	if got := db.NormalizeURL("postgresql://u@localhost/d"); got != "postgresql://u@localhost/d" {
		t.Fatalf("got %q", got)
	}
}

func TestNewPoolWorksWithPrismaStyleURL(t *testing.T) {
	url := dbtest.URL(t) + "?schema=public"
	pool, err := db.NewPool(context.Background(), url, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := pool.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestNewPoolRejectsBadURL(t *testing.T) {
	if _, err := db.NewPool(context.Background(), "not a url", 0); err == nil {
		t.Fatal("want an error")
	}
}

func mustExec(t *testing.T, pool *pgxpool.Pool, sql string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql); err != nil {
		t.Fatal(err)
	}
}

func count(t *testing.T, pool *pgxpool.Pool, table string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
