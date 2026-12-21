package seed_test

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/seed"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/seed/store"
)

// This package needs Postgres only (no Redis), so it takes no Redis slot (list in dbtest.go).

const testURL = "postgresql://user:pw@localhost:5432/hris_test?schema=public"

func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "seed"))
}

func ctx(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	return c
}

// rollback runs fn on a transaction that always rolls back, so a test that changes rows leaves none.
func rollback(t *testing.T, fn func(q *store.Queries, tx pgx.Tx)) {
	t.Helper()
	c := ctx(t)
	tx, err := dbtest.Pool(t).Begin(c)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(c)) }()
	fn(store.New(tx), tx)
}

func mustExec(t *testing.T, tx pgx.Tx, sql string, args ...any) {
	t.Helper()
	if _, err := tx.Exec(ctx(t), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func fresh(t *testing.T) {
	t.Helper()
	dbtest.ResetAccessData(t, dbtest.Pool(t))
}

// --- the guard (ported from src/test/lib/seed-guard.test.ts) ---

func TestAssertTargetReturnsTheDatabaseWhenTheConfirmationMatches(t *testing.T) {
	got, err := seed.AssertTarget(testURL, "hris_test")
	if err != nil || got != "hris_test" {
		t.Fatalf("AssertTarget = %q, %v; want hris_test", got, err)
	}
}

func TestAssertTargetRefusesWithoutConfirmationAndNamesTheTarget(t *testing.T) {
	for _, confirmed := range []string{""} {
		_, err := seed.AssertTarget(testURL, confirmed)
		if err == nil || !strings.Contains(err.Error(), "SEED_TARGET_DB=hris_test") {
			t.Fatalf("AssertTarget(%q) error = %v; want a refusal that names SEED_TARGET_DB=hris_test", confirmed, err)
		}
	}
}

func TestAssertTargetRefusesAnotherDatabase(t *testing.T) {
	_, err := seed.AssertTarget(testURL, "mandalika")
	want := `Seed refused: SEED_TARGET_DB is "mandalika" but DATABASE_URL points at "hris_test".`
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v; want %q", err, want)
	}
}

func TestAssertTargetRefusesAMissingDatabaseURL(t *testing.T) {
	for _, raw := range []string{"", "postgresql://localhost:5432/"} {
		_, err := seed.AssertTarget(raw, "x")
		if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
			t.Fatalf("AssertTarget(%q) error = %v; want a DATABASE_URL refusal", raw, err)
		}
	}
}

// --- the Super Admin password rule ---

func TestPasswordRule(t *testing.T) {
	cases := []struct {
		name, env, configured, want string
		wantErr                     bool
	}{
		{"configured value wins in development", "development", "Own-Pass-1", "Own-Pass-1", false},
		{"configured value wins in production", "production", "Own-Pass-1", "Own-Pass-1", false},
		{"development falls back to the dev value", "development", "", "ChangeMe123!", false},
		{"test falls back to the dev value", "test", "", "ChangeMe123!", false},
		// S1-F4: the public dev password never reaches a target that is not development or test.
		{"an empty environment is refused", "", "", "", true},
		{"staging without a password is refused", "staging", "", "", true},
		{"a mixed-case development is refused", "Development", "", "", true},
		{"production without a password is refused", "production", "", "", true},
		{"an empty environment accepts a configured value", "", "Own-Pass-1", "Own-Pass-1", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := seed.SuperadminPassword(tc.env, tc.configured)
			if tc.wantErr {
				if err == nil || !strings.HasPrefix(err.Error(), "Seed refused: set SEED_SUPERADMIN_PASSWORD") {
					t.Fatalf("error = %v; want the refusal", err)
				}
				if tc.env == "production" && err.Error() != "Seed refused: set SEED_SUPERADMIN_PASSWORD for a production target." {
					t.Fatalf("production error = %v", err)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("got %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}

// S1-F4: a configured password follows the password rule of the API (length 8 to 128 and the four classes).
func TestPasswordRuleChecksAConfiguredPassword(t *testing.T) {
	for name, weak := range map[string]string{
		"no upper-case": "own-pass-1!", "no lower-case": "OWN-PASS-1!", "no digit": "Own-Pass-x!",
		"no special": "OwnPass123", "too short": "Aa1!", "too long": "Aa1!" + strings.Repeat("x", 125),
	} {
		t.Run(name, func(t *testing.T) {
			got, err := seed.SuperadminPassword("development", weak)
			if err == nil || got != "" || !strings.HasPrefix(err.Error(), "Seed refused: SEED_SUPERADMIN_PASSWORD") {
				t.Fatalf("got %q, %v; want the refusal", got, err)
			}
		})
	}
}

// S1-F4: login lower-cases the email, so the seed stores it lower-case.
func TestRunStoresTheEmailInLowerCase(t *testing.T) {
	fresh(t)
	pool := dbtest.Pool(t)
	opts := options(false, "First-Pass-1")
	opts.Email = " Root@HRIS.Test "

	if err := seed.Run(ctx(t), pool, &bytes.Buffer{}, opts); err != nil {
		t.Fatal(err)
	}

	var email string
	if err := pool.QueryRow(ctx(t), `SELECT email FROM accounts`).Scan(&email); err != nil {
		t.Fatal(err)
	}
	if email != "root@hris.test" {
		t.Fatalf("email = %q, want root@hris.test", email)
	}
}

// --- the RBAC base (ported from src/test/rbac/seed-rbac.test.ts) ---

type position struct {
	slug          string
	isSystem      bool
	isCrossDivion bool
	rank          *int
}

func positions(t *testing.T, q pgx.Tx) map[string]position {
	t.Helper()
	rows, err := q.Query(ctx(t), `SELECT slug, is_system, is_cross_division, rank FROM positions`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]position{}
	for rows.Next() {
		var p position
		if err := rows.Scan(&p.slug, &p.isSystem, &p.isCrossDivion, &p.rank); err != nil {
			t.Fatal(err)
		}
		out[p.slug] = p
	}
	return out
}

func TestRbacHoldsTheGenericBase(t *testing.T) {
	fresh(t)
	rollback(t, func(q *store.Queries, tx pgx.Tx) {
		got, err := seed.Rbac(ctx(t), q)
		if err != nil {
			t.Fatal(err)
		}
		if got != (seed.Result{Divisions: 1, Positions: 6, Roles: 2}) {
			t.Fatalf("result = %+v; want 1 division, 6 positions, 2 roles", got)
		}

		var name string
		var divisionID string
		if err := tx.QueryRow(ctx(t), `SELECT id, name FROM divisions WHERE slug = 'system'`).Scan(&divisionID, &name); err != nil || name != "System" {
			t.Fatalf("System Division = %q, %v", name, err)
		}

		pos := positions(t, tx)
		for _, slug := range []string{"superadmin", "developer"} {
			p, ok := pos[slug]
			if !ok || !p.isSystem || p.rank != nil || p.isCrossDivion {
				t.Fatalf("system Position %s = %+v; want system, no rank, not cross-division", slug, p)
			}
		}
		for _, slug := range []string{"c-level", "manager", "kepala-unit", "staff"} {
			p, ok := pos[slug]
			if !ok || p.isSystem || p.rank == nil || p.isCrossDivion != (slug == "c-level") {
				t.Fatalf("level Position %s = %+v; want non-system, ranked, cross-division only for c-level", slug, p)
			}
		}
		// The level Positions rank in list order, one after the other.
		for i, slug := range []string{"c-level", "manager", "kepala-unit", "staff"} {
			if *pos[slug].rank != i+1 {
				t.Fatalf("rank of %s = %d; want %d", slug, *pos[slug].rank, i+1)
			}
		}

		rows, err := tx.Query(ctx(t), `SELECT slug, division_id, permissions FROM roles ORDER BY slug`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var slugs []string
		for rows.Next() {
			var slug, div string
			var perms []string
			if err := rows.Scan(&slug, &div, &perms); err != nil {
				t.Fatal(err)
			}
			if div != divisionID || len(perms) != 0 {
				t.Fatalf("role %s: division %s, permissions %v; want the System Division and no keys", slug, div, perms)
			}
			slugs = append(slugs, slug)
		}
		if strings.Join(slugs, ",") != "developer,superadmin" {
			t.Fatalf("roles = %v; want developer and superadmin", slugs)
		}
	})
}

func TestRbacSecondRunCreatesNothingAndChangesNothing(t *testing.T) {
	fresh(t)
	rollback(t, func(q *store.Queries, tx pgx.Tx) {
		if _, err := seed.Rbac(ctx(t), q); err != nil {
			t.Fatal(err)
		}
		snapshot := func() string {
			var s string
			err := tx.QueryRow(ctx(t), `SELECT
				(SELECT coalesce(jsonb_agg(to_jsonb(d) ORDER BY id), '[]') FROM divisions d)::text ||
				(SELECT coalesce(jsonb_agg(to_jsonb(p) ORDER BY id), '[]') FROM positions p)::text ||
				(SELECT coalesce(jsonb_agg(to_jsonb(r) ORDER BY id), '[]') FROM roles r)::text`).Scan(&s)
			if err != nil {
				t.Fatal(err)
			}
			return s
		}
		before := snapshot()

		got, err := seed.Rbac(ctx(t), q)

		if err != nil || got != (seed.Result{}) {
			t.Fatalf("second run = %+v, %v; want all zero", got, err)
		}
		if snapshot() != before {
			t.Fatal("the second run changed a row")
		}
	})
}

func TestRbacSkipsAPositionWhoseNameExistsUnderAnotherSlugAndRanksAfterTheLargest(t *testing.T) {
	fresh(t)
	rollback(t, func(q *store.Queries, tx pgx.Tx) {
		mustExec(t, tx, `INSERT INTO positions (id, name, slug, rank, updated_at) VALUES ('p1', 'KEPALA UNIT', 'head-of-unit', 900, now())`)

		got, err := seed.Rbac(ctx(t), q)
		if err != nil {
			t.Fatal(err)
		}

		// c-level, manager, staff are new (kepala-unit is skipped); the system Positions add two more.
		if got != (seed.Result{Divisions: 1, Positions: 5, Roles: 2}) {
			t.Fatalf("result = %+v; want 1 division, 5 positions, 2 roles", got)
		}
		pos := positions(t, tx)
		if _, exists := pos["kepala-unit"]; exists {
			t.Fatal("kepala-unit was created although its name exists as head-of-unit")
		}
		if *pos["c-level"].rank != 901 || *pos["manager"].rank != 902 || *pos["staff"].rank != 903 {
			t.Fatalf("ranks = %d, %d, %d; want 901, 902, 903", *pos["c-level"].rank, *pos["manager"].rank, *pos["staff"].rank)
		}
	})
}

func TestRbacRefusesADivisionNamedSystemUnderAnotherSlug(t *testing.T) {
	fresh(t)
	rollback(t, func(q *store.Queries, tx pgx.Tx) {
		mustExec(t, tx, `INSERT INTO divisions (id, name, slug, updated_at) VALUES ('d1', 'system', 'system-old', now())`)

		_, err := seed.Rbac(ctx(t), q)

		want := `RBAC seed conflict: Division "System" exists with slug "system-old"; expected "system"`
		if err == nil || err.Error() != want {
			t.Fatalf("error = %v; want %q", err, want)
		}
	})
}

func TestRbacRefusesANonSystemPositionFoundBySlug(t *testing.T) {
	fresh(t)
	rollback(t, func(q *store.Queries, tx pgx.Tx) {
		mustExec(t, tx, `INSERT INTO positions (id, name, slug, rank, is_system, updated_at) VALUES ('p1', 'Anything', 'superadmin', 1, false, now())`)

		_, err := seed.Rbac(ctx(t), q)

		want := `RBAC seed conflict: Position "Super Admin" matches "superadmin", which is not a system Position`
		if err == nil || err.Error() != want {
			t.Fatalf("error = %v; want %q", err, want)
		}
	})
}

func TestRbacRefusesANonSystemPositionFoundByName(t *testing.T) {
	fresh(t)
	rollback(t, func(q *store.Queries, tx pgx.Tx) {
		mustExec(t, tx, `INSERT INTO positions (id, name, slug, rank, is_system, updated_at) VALUES ('p1', 'DEVELOPER', 'developer-old', 1, false, now())`)

		_, err := seed.Rbac(ctx(t), q)

		want := `RBAC seed conflict: Position "Developer" matches "developer-old", which is not a system Position`
		if err == nil || err.Error() != want {
			t.Fatalf("error = %v; want %q", err, want)
		}
	})
}

// --- Run: the two modes ---

func options(rbacOnly bool, password string) seed.Options {
	return seed.Options{Target: "hris_test", RBACOnly: rbacOnly, Email: "root@hris.test", Password: password}
}

func TestRunSeedsTheBaseAndTheSuperAdmin(t *testing.T) {
	fresh(t)
	pool := dbtest.Pool(t)
	var out bytes.Buffer

	if err := seed.Run(ctx(t), pool, &out, options(false, "First-Pass-1")); err != nil {
		t.Fatal(err)
	}

	var hash, status, roleSlug, firstName string
	err := pool.QueryRow(ctx(t), `SELECT a.password, a.status::text, r.slug, u.first_name
		FROM accounts a JOIN roles r ON r.id = a.role_id JOIN users u ON u.account_id = a.id
		WHERE a.email = 'root@hris.test'`).Scan(&hash, &status, &roleSlug, &firstName)
	if err != nil {
		t.Fatal(err)
	}
	if status != "ACTIVE" || roleSlug != "superadmin" || firstName != "Super Admin" {
		t.Fatalf("account = %s, %s, %s; want ACTIVE, superadmin, Super Admin", status, roleSlug, firstName)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=65536,t=2,p=1$") {
		t.Fatalf("hash %q is not the argon2id format of the TypeScript API", hash)
	}
	if ok, err := platformauth.VerifyPassword(hash, "First-Pass-1"); err != nil || !ok {
		t.Fatalf("the seeded hash does not verify: %v, %v", ok, err)
	}
	wantLog := "Seeding database hris_test...\nSeeding RBAC base...\n  divisions +1, positions +6, roles +2\nSeeding Super Admin account...\nSeed complete.\n"
	if out.String() != wantLog {
		t.Fatalf("log = %q; want %q", out.String(), wantLog)
	}
}

func TestRunTwiceKeepsOneAccountAndOneProfileAndUpdatesThePassword(t *testing.T) {
	fresh(t)
	pool := dbtest.Pool(t)
	var out bytes.Buffer
	if err := seed.Run(ctx(t), pool, &out, options(false, "First-Pass-1")); err != nil {
		t.Fatal(err)
	}
	// An operator suspends the account; the next run restores it (the upsert sets ACTIVE).
	if _, err := pool.Exec(ctx(t), `UPDATE accounts SET status = 'SUSPENDED'`); err != nil {
		t.Fatal(err)
	}
	out.Reset()

	if err := seed.Run(ctx(t), pool, &out, options(false, "Second-Pass-2")); err != nil {
		t.Fatal(err)
	}

	var accounts, users, roles int
	var hash, status string
	err := pool.QueryRow(ctx(t), `SELECT (SELECT count(*) FROM accounts), (SELECT count(*) FROM users), (SELECT count(*) FROM roles),
		(SELECT password FROM accounts), (SELECT status::text FROM accounts)`).Scan(&accounts, &users, &roles, &hash, &status)
	if err != nil {
		t.Fatal(err)
	}
	if accounts != 1 || users != 1 || roles != 2 || status != "ACTIVE" {
		t.Fatalf("accounts %d, users %d, roles %d, status %s; want 1, 1, 2, ACTIVE", accounts, users, roles, status)
	}
	if ok, _ := platformauth.VerifyPassword(hash, "Second-Pass-2"); !ok {
		t.Fatal("the second run did not store the new password")
	}
	if !strings.Contains(out.String(), "  divisions +0, positions +0, roles +0\n") {
		t.Fatalf("log of the second run = %q; want the RBAC counts to be zero", out.String())
	}
}

func TestRunRBACOnlyTouchesNoAccount(t *testing.T) {
	fresh(t)
	pool := dbtest.Pool(t)
	var out bytes.Buffer

	if err := seed.Run(ctx(t), pool, &out, options(true, "")); err != nil {
		t.Fatal(err)
	}

	var accounts, users, roles int
	if err := pool.QueryRow(ctx(t), `SELECT (SELECT count(*) FROM accounts), (SELECT count(*) FROM users), (SELECT count(*) FROM roles)`).Scan(&accounts, &users, &roles); err != nil {
		t.Fatal(err)
	}
	if accounts != 0 || users != 0 || roles != 2 {
		t.Fatalf("accounts %d, users %d, roles %d; want 0, 0, 2", accounts, users, roles)
	}
	want := "RBAC seed on hris_test: divisions +1, positions +6, roles +2.\n"
	if out.String() != want {
		t.Fatalf("log = %q; want %q", out.String(), want)
	}
}

func TestRunRollsBackTheBaseWhenAConflictStopsIt(t *testing.T) {
	fresh(t)
	pool := dbtest.Pool(t)
	if _, err := pool.Exec(ctx(t), `INSERT INTO positions (id, name, slug, rank, is_system, updated_at) VALUES ('p1', 'Developer', 'developer', 1, false, now())`); err != nil {
		t.Fatal(err)
	}

	err := seed.Run(ctx(t), pool, &bytes.Buffer{}, options(false, "First-Pass-1"))

	if err == nil || !strings.Contains(err.Error(), "which is not a system Position") {
		t.Fatalf("error = %v; want the system Position conflict", err)
	}
	var divisions int
	if err := pool.QueryRow(ctx(t), `SELECT count(*) FROM divisions`).Scan(&divisions); err != nil || divisions != 0 {
		t.Fatalf("divisions = %d, %v; want 0: the run is one transaction", divisions, err)
	}
}
