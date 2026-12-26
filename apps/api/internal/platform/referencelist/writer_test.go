package referencelist_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/referencelist"
)

const actor = "hr@example.test"

// seedKinds registers the kinds of the test. The catalog sync registers them in production.
func seedKinds(t *testing.T, pool *pgxpool.Pool, kinds ...string) {
	t.Helper()
	for _, kind := range kinds {
		if _, err := pool.Exec(context.Background(),
			`INSERT INTO reference_list_kinds (kind) VALUES ($1) ON CONFLICT DO NOTHING`, kind); err != nil {
			t.Fatalf("seed kind %s: %v", kind, err)
		}
	}
}

func uniqueCode(prefix string) string {
	return fmt.Sprintf("%s%d", prefix, time.Now().UnixNano()%1_000_000_000_000)
}

// cleanup removes the rows of the test. A scoped delete keeps other tests of the package safe.
func cleanup(t *testing.T, pool *pgxpool.Pool, ids ...*string) {
	t.Helper()
	t.Cleanup(func() {
		for _, id := range ids {
			if *id == "" {
				continue
			}
			if _, err := pool.Exec(context.Background(), `DELETE FROM reference_list_items WHERE id = $1`, *id); err != nil {
				t.Errorf("cleanup %s: %v", *id, err)
			}
		}
	})
}

// s10-F1: a repeat of Deactivate or Activate in a later transaction by another actor succeeds and keeps the
// updated_at and updated_by of the call that changed the state (S10).
func TestReferenceListWriterRepeatKeepsTheAudit(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	seedKinds(t, pool, "leave_type")

	var id string
	cleanup(t, pool, &id)
	err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
		created, err := referencelist.Create(ctx, tx, referencelist.NewItem{Kind: "leave_type", Code: uniqueCode("RP"), Name: "Repeat"}, actor)
		id = created.ID
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, op := range []struct {
		name string
		call func(tx pgx.Tx, by string) (referencelist.Item, error)
	}{
		{"Deactivate", func(tx pgx.Tx, by string) (referencelist.Item, error) {
			return referencelist.Deactivate(ctx, tx, "leave_type", id, by)
		}},
		{"Activate", func(tx pgx.Tx, by string) (referencelist.Item, error) {
			return referencelist.Activate(ctx, tx, "leave_type", id, by)
		}},
	} {
		audit := func() (at time.Time, by string) {
			t.Helper()
			if err := pool.QueryRow(ctx, `SELECT updated_at, updated_by FROM reference_list_items WHERE id = $1`, id).Scan(&at, &by); err != nil {
				t.Fatal(err)
			}
			return
		}
		if err := db.InTx(ctx, pool, func(tx pgx.Tx) error { _, err := op.call(tx, "a@example.test"); return err }); err != nil {
			t.Fatalf("%s first: %v", op.name, err)
		}
		firstAt, firstBy := audit()
		if err := db.InTx(ctx, pool, func(tx pgx.Tx) error { _, err := op.call(tx, "b@example.test"); return err }); err != nil {
			t.Fatalf("%s repeat: %v", op.name, err)
		}
		if at, by := audit(); !at.Equal(firstAt) || by != firstBy || by != "a@example.test" {
			t.Errorf("%s repeat changed the audit: first (%v, %s), repeat (%v, %s)", op.name, firstAt, firstBy, at, by)
		}
	}
}

func TestReferenceListWriterLeaveType(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	seedKinds(t, pool, "leave_type", "employee_type")

	var id, otherID string
	cleanup(t, pool, &id, &otherID)

	err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
		created, err := referencelist.Create(ctx, tx, referencelist.NewItem{
			Kind: "leave_type", Code: uniqueCode("LT"), Name: "  Cuti Tahunan  ", SortOrder: 10,
		}, actor)
		if err != nil {
			return err
		}
		id = created.ID
		if created.Kind != "leave_type" || created.Name != "Cuti Tahunan" || created.SortOrder != 10 || !created.Active {
			t.Errorf("created item = %+v", created)
		}

		name, order := "Cuti Tahunan Karyawan", 20
		updated, err := referencelist.Update(ctx, tx, "leave_type", id, referencelist.Change{Name: &name, SortOrder: &order}, actor)
		if err != nil {
			return err
		}
		if updated.Name != name || updated.SortOrder != 20 || updated.Code != created.Code || !updated.Active {
			t.Errorf("updated item = %+v", updated)
		}

		kept, err := referencelist.Update(ctx, tx, "leave_type", id, referencelist.Change{}, actor)
		if err != nil {
			return err
		}
		if kept.Name != name || kept.SortOrder != 20 {
			t.Errorf("an empty change must keep the stored values: %+v", kept)
		}

		off, err := referencelist.Deactivate(ctx, tx, "leave_type", id, actor)
		if err != nil {
			return err
		}
		if off.Active {
			t.Error("deactivate left the item active")
		}
		// s11-F1: Activate under another kind finds nothing, and the item stays inactive.
		if _, err := referencelist.Activate(ctx, tx, "employee_type", id, actor); !errors.Is(err, referencelist.ErrNotFound) {
			t.Errorf("activate under another kind: got %v, want ErrNotFound", err)
		}
		var stillActive bool
		if err := tx.QueryRow(ctx, `SELECT active FROM reference_list_items WHERE kind = 'leave_type' AND id = $1`, id).Scan(&stillActive); err != nil {
			return err
		}
		if stillActive {
			t.Error("a cross-kind Activate changed the item")
		}

		on, err := referencelist.Activate(ctx, tx, "leave_type", id, actor)
		if err != nil {
			return err
		}
		if !on.Active {
			t.Error("activate left the item inactive")
		}

		// Composite key: the id of a leave_type item never matches under another kind.
		if _, err := referencelist.Update(ctx, tx, "employee_type", id, referencelist.Change{Name: &name}, actor); !errors.Is(err, referencelist.ErrNotFound) {
			t.Errorf("update under another kind: got %v, want ErrNotFound", err)
		}
		if _, err := referencelist.Deactivate(ctx, tx, "employee_type", id, actor); !errors.Is(err, referencelist.ErrNotFound) {
			t.Errorf("deactivate under another kind: got %v, want ErrNotFound", err)
		}
		if _, err := referencelist.Activate(ctx, tx, "leave_type", "no-such-id", actor); !errors.Is(err, referencelist.ErrNotFound) {
			t.Errorf("activate unknown id: got %v, want ErrNotFound", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// The item of the other kind stayed untouched by the cross-kind calls above.
	var active bool
	if err := pool.QueryRow(ctx, `SELECT active FROM reference_list_items WHERE kind = 'leave_type' AND id = $1`, id).Scan(&active); err != nil {
		t.Fatal(err)
	}
	if !active {
		t.Error("the item must be active after the last Activate")
	}

	// An unknown kind answers ErrUnknownKind.
	err = db.InTx(ctx, pool, func(tx pgx.Tx) error {
		_, err := referencelist.Create(ctx, tx, referencelist.NewItem{Kind: "no_such_kind", Code: "X", Name: "X"}, actor)
		return err
	})
	if !errors.Is(err, referencelist.ErrUnknownKind) {
		t.Fatalf("unknown kind: got %v, want ErrUnknownKind", err)
	}
}

func TestReferenceListWriterDuplicateCode(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	seedKinds(t, pool, "leave_type", "employee_type")

	var first, other string
	cleanup(t, pool, &first, &other)
	code := uniqueCode("DUP")

	err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
		created, err := referencelist.Create(ctx, tx, referencelist.NewItem{Kind: "leave_type", Code: code, Name: "Satu"}, actor)
		if err != nil {
			return err
		}
		first = created.ID

		if _, err := referencelist.Create(ctx, tx, referencelist.NewItem{Kind: "leave_type", Code: code, Name: "Dua"}, actor); !errors.Is(err, referencelist.ErrDuplicateCode) {
			t.Errorf("same kind and code: got %v, want ErrDuplicateCode", err)
		}

		// The duplicate must not abort the caller's transaction (D03): the same code in another kind works.
		sibling, err := referencelist.Create(ctx, tx, referencelist.NewItem{Kind: "employee_type", Code: code, Name: "Tiga"}, actor)
		if err != nil {
			t.Errorf("same code in another kind: %v", err)
			return nil
		}
		other = sibling.ID
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM reference_list_items WHERE code = $1`, code).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("rows with the code = %d, want 2 (one per kind)", n)
	}
}
