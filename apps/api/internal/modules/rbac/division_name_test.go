package rbac_test

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// BR8: a Division name is unique among the Divisions with the same parent, case-insensitive.
// The index divisions_sibling_name_key is the last guard. The service check cannot see an
// uncommitted sibling, so the API write waits on the index and then fails with 23505.

const siblingNameMessage = "Nama divisi sudah digunakan di induk yang sama"

func wantUniqueViolation(t *testing.T, err error, constraint string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("error = %v, want a Postgres error", err)
	}
	if pgErr.Code != "23505" || pgErr.ConstraintName != constraint {
		t.Fatalf("error = %s on %q, want 23505 on %q", pgErr.Code, pgErr.ConstraintName, constraint)
	}
}

func insertRawDivision(e *env, name, slug string) error {
	_, err := e.pool.Exec(context.Background(), `INSERT INTO divisions (id, name, slug, updated_at)
		VALUES (gen_random_uuid()::text, $1, $2, now() AT TIME ZONE 'UTC')`, name, slug)
	return err
}

func TestSiblingNameIndexBlocksRootDuplicateInOtherCase(t *testing.T) {
	e := newEnv(t)
	e.division("Keuangan", "keuangan", "", false)
	wantUniqueViolation(t, insertRawDivision(e, "KEUANGAN", "keuangan-2"), "divisions_sibling_name_key")
}

func TestSiblingNameIndexCountsAHiddenSibling(t *testing.T) {
	e := newEnv(t)
	e.division("Arsip", "arsip", "", true)
	wantUniqueViolation(t, insertRawDivision(e, "arsip", "arsip-2"), "divisions_sibling_name_key")
}

// insertUncommittedRoot inserts a root Division in an open transaction without the advisory lock.
// The row is invisible to other transactions until commit, but its index entry blocks a second insert.
func insertUncommittedRoot(t *testing.T, e *env, name, slug string) (commit func()) {
	t.Helper()
	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO divisions (id, name, slug, updated_at)
		VALUES (gen_random_uuid()::text, $1, $2, now() AT TIME ZONE 'UTC')`, name, slug); err != nil {
		_ = tx.Rollback(ctx)
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	return func() {
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
}

// waitForDivisionLock waits until a backend waits on a lock for a statement that starts with prefix.
// A sqlc statement begins with a "-- name:" comment line; the pattern skips comment lines.
func waitForDivisionLock(t *testing.T, e *env, prefix string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		n := queryInt(t, e.pool, `SELECT count(*)::int FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock' AND query ~* $1`,
			`^\s*(--[^\n]*\n\s*)*`+prefix)
		if n > 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no request waited on a lock for %q", prefix)
}

// raceSibling starts the request, waits until its write waits on the index, then commits the sibling.
func raceSibling(t *testing.T, commit func(), e *env, prefix string, send func() <-chan *httptest.ResponseRecorder) *httptest.ResponseRecorder {
	t.Helper()
	pending := send()
	waitForDivisionLock(t, e, prefix)
	commit()
	return await(t, pending)
}

func TestSiblingNameClashWithAnUncommittedSiblingOnCreateIs409(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemDivisionManage)
	commit := insertUncommittedRoot(t, e, "Pemasaran", "pemasaran-lain")

	rec := raceSibling(t, commit, e, "INSERT INTO divisions", func() <-chan *httptest.ResponseRecorder {
		return e.sendAsync("POST", divBase, manager, map[string]any{"name": "pemasaran"})
	})

	body := wantError(t, rec, 409, "ConflictError", "CONFLICT")
	wantMessageContains(t, body, siblingNameMessage)
}

func TestSiblingNameClashWithAnUncommittedSiblingOnUpdateIs409(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemDivisionManage)
	target := e.division("Keuangan", "keuangan", "", false)
	commit := insertUncommittedRoot(t, e, "Produksi", "produksi")

	rec := raceSibling(t, commit, e, "UPDATE divisions", func() <-chan *httptest.ResponseRecorder {
		return e.sendAsync("PATCH", divBase+"/"+target, manager, map[string]any{"name": "produksi"})
	})

	body := wantError(t, rec, 409, "ConflictError", "CONFLICT")
	wantMessageContains(t, body, siblingNameMessage)
	if got := queryString(t, e.pool, `SELECT name FROM divisions WHERE id = $1`, target); got != "Keuangan" {
		t.Fatalf("name after the failed update = %q", got)
	}
}

func TestSiblingNameSlugClashKeepsTheSlugMessage(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemDivisionManage)
	// The uncommitted row holds the slug "toko". The API computes the same slug for a different name,
	// so the slug index fires, not the sibling name index.
	commit := insertUncommittedRoot(t, e, "Toko Lama", "toko")

	rec := raceSibling(t, commit, e, "INSERT INTO divisions", func() <-chan *httptest.ResponseRecorder {
		return e.sendAsync("POST", divBase, manager, map[string]any{"name": "Toko"})
	})

	body := wantError(t, rec, 409, "ConflictError", "CONFLICT")
	wantMessageContains(t, body, "Slug divisi sudah digunakan")
}
