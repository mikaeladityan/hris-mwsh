package rbacadmin_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbacadmin"
)

func statusOf(t *testing.T, err error) int {
	t.Helper()
	var app *httpx.AppError
	if !errors.As(err, &app) {
		t.Fatalf("error = %v, want *httpx.AppError", err)
	}
	return app.Status
}

func seedDivision(t *testing.T, pool *pgxpool.Pool, slug string) string {
	t.Helper()
	var id string
	err := pool.QueryRow(context.Background(), `
		INSERT INTO divisions (id, name, slug, created_at, updated_at)
		VALUES (gen_random_uuid()::text, $1, $1, now(), now()) RETURNING id`, slug).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

type positionRow struct {
	Name          string
	Slug          string
	Rank          int
	CrossDivision bool
}

func readPosition(t *testing.T, pool *pgxpool.Pool, id string) positionRow {
	t.Helper()
	var r positionRow
	err := pool.QueryRow(context.Background(), `SELECT name, slug, rank, is_cross_division FROM positions WHERE id = $1`, id).
		Scan(&r.Name, &r.Slug, &r.Rank, &r.CrossDivision)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func createPosition(t *testing.T, pool *pgxpool.Pool, name string, cross bool) (string, error) {
	t.Helper()
	var id string
	err := db.InTx(context.Background(), pool, func(tx pgx.Tx) error {
		if err := rbacadmin.LockPositionOrder(context.Background(), tx); err != nil {
			return err
		}
		var err error
		id, err = rbacadmin.CreatePosition(context.Background(), tx, name, cross)
		return err
	})
	return id, err
}

// AC122: a new Position is not cross-division and takes the last rank.
func TestCreatePositionIsNotCrossDivisionAndTakesTheLastRank(t *testing.T) {
	pool := dbtest.Pool(t)
	first, err := createPosition(t, pool, "Rbacadmin Satu", false)
	if err != nil {
		t.Fatal(err)
	}
	second, err := createPosition(t, pool, "Rbacadmin Dua", false)
	if err != nil {
		t.Fatal(err)
	}
	a, b := readPosition(t, pool, first), readPosition(t, pool, second)
	if a.CrossDivision || b.CrossDivision {
		t.Fatalf("is_cross_division = %v, %v; want false", a.CrossDivision, b.CrossDivision)
	}
	if b.Rank != a.Rank+1 {
		t.Fatalf("ranks = %d, %d; the second must be the first + 1", a.Rank, b.Rank)
	}
	if a.Slug != "rbacadmin-satu" || b.Slug != "rbacadmin-dua" {
		t.Fatalf("slugs = %q, %q", a.Slug, b.Slug)
	}
}

func TestCreatePositionKeepsTheCrossDivisionFlagThatTheCallerSets(t *testing.T) {
	pool := dbtest.Pool(t)
	id, err := createPosition(t, pool, "Rbacadmin Lintas", true)
	if err != nil {
		t.Fatal(err)
	}
	if !readPosition(t, pool, id).CrossDivision {
		t.Fatal("is_cross_division = false, want true")
	}
}

func TestCreatePositionRefusesATakenNameWith409(t *testing.T) {
	pool := dbtest.Pool(t)
	if _, err := createPosition(t, pool, "Rbacadmin Kembar", false); err != nil {
		t.Fatal(err)
	}
	_, err := createPosition(t, pool, "Rbacadmin Kembar", false)
	if got := statusOf(t, err); got != http.StatusConflict {
		t.Fatalf("status = %d, want 409", got)
	}
}

// AC182 (BR74): a stored name keeps its spacing, so SQL lower misses the pair; the match key finds it.
func TestCreatePositionRefusesATidyNameThatAStoredNameWithTwoSpacesTakes(t *testing.T) {
	pool := dbtest.Pool(t)
	if _, err := pool.Exec(context.Background(), `INSERT INTO positions (id, name, slug, rank, is_system, updated_at)
		VALUES (gen_random_uuid()::text, 'Rbacadmin  Spasi', 'rbacadmin-spasi', 900, false, now() AT TIME ZONE 'UTC')`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM positions WHERE slug = 'rbacadmin-spasi'`) })

	_, err := createPosition(t, pool, "Rbacadmin Spasi", false)

	if got := statusOf(t, err); got != http.StatusConflict {
		t.Fatalf("status = %d, want 409", got)
	}
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*)::int FROM positions WHERE name = 'Rbacadmin Spasi'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("rows = %d, err = %v, want 0", n, err)
	}
}

// AC122: a new Jabatan has no permission key.
func TestCreateRoleHasNoPermissionKey(t *testing.T) {
	pool := dbtest.Pool(t)
	division := seedDivision(t, pool, "rbacadmin-div-a")
	position, err := createPosition(t, pool, "Rbacadmin Staf", false)
	if err != nil {
		t.Fatal(err)
	}
	var roleID string
	err = db.InTx(context.Background(), pool, func(tx pgx.Tx) error {
		ctx := context.Background()
		if err := rbacadmin.LockDivisionTree(ctx, tx); err != nil {
			return err
		}
		if err := rbacadmin.LockPositionOrder(ctx, tx); err != nil {
			return err
		}
		var err error
		roleID, err = rbacadmin.CreateRole(ctx, tx, division, position)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	var slug string
	var keys int
	err = pool.QueryRow(context.Background(), `SELECT slug, COALESCE(cardinality(permissions), 0) FROM roles WHERE id = $1`, roleID).Scan(&slug, &keys)
	if err != nil {
		t.Fatal(err)
	}
	if keys != 0 {
		t.Fatalf("permission keys = %d, want 0", keys)
	}
	if slug != "rbacadmin-div-a-rbacadmin-staf" {
		t.Fatalf("slug = %q", slug)
	}
}

func TestCreateRoleErrors(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	division := seedDivision(t, pool, "rbacadmin-div-b")
	position, err := createPosition(t, pool, "Rbacadmin Lead", false)
	if err != nil {
		t.Fatal(err)
	}
	create := func(d, p string) error {
		return db.InTx(ctx, pool, func(tx pgx.Tx) error {
			_, err := rbacadmin.CreateRole(ctx, tx, d, p)
			return err
		})
	}
	if err := create(division, position); err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		division, position string
		status             int
	}{
		"pair exists":      {division, position, http.StatusConflict},
		"unknown division": {"missing-division", position, http.StatusNotFound},
		"unknown position": {division, "missing-position", http.StatusNotFound},
	}
	for name, c := range cases {
		if got := statusOf(t, create(c.division, c.position)); got != c.status {
			t.Fatalf("%s: status = %d, want %d", name, got, c.status)
		}
	}
	var systemID string
	if err := pool.QueryRow(ctx, `SELECT id FROM positions WHERE is_system LIMIT 1`).Scan(&systemID); err == nil {
		if got := statusOf(t, create(division, systemID)); got != http.StatusForbidden {
			t.Fatalf("system position: status = %d, want 403", got)
		}
	}
}

func TestNextAvailableSlugAddsTheFirstFreeSuffix(t *testing.T) {
	got := rbacadmin.NextAvailableSlug("staf", []string{"staf", "staf-2"}, rbacadmin.PositionSlugMax)
	if got != "staf-3" {
		t.Fatalf("slug = %q, want staf-3", got)
	}
}
