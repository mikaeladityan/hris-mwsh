package accountadmin_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// fixture: Division "div" (and "hidden", soft-deleted), Positions "pos" (plain), "syspos" (system), Roles with
// known keys, and accounts "actor" (plain Role "wide"), "sysactor" (system Role), "target" (Role "narrow").
func seed(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.Pool(t)
	dbtest.ResetAccessData(t, pool)
	rank := 10
	dbtest.SeedDivision(t, pool, "div", "")
	dbtest.SeedDivision(t, pool, "hidden", "")
	if _, err := pool.Exec(context.Background(), `UPDATE divisions SET deleted_at = now() WHERE id = 'hidden'`); err != nil {
		t.Fatal(err)
	}
	dbtest.SeedPosition(t, pool, "pos", &rank, false)
	dbtest.SeedPosition(t, pool, "pos2", &rank, false)
	dbtest.SeedPosition(t, pool, "syspos", nil, true)
	dbtest.SeedRole(t, pool, "narrow", "div", "pos", []string{"a:read"})
	dbtest.SeedRole(t, pool, "wide", "div", "pos2", []string{"a:read", "b:read"})
	dbtest.SeedRole(t, pool, "hiddenrole", "hidden", "pos", []string{"a:read"})
	dbtest.SeedRole(t, pool, "sysrole", "div", "syspos", nil)
	dbtest.SeedAccount(t, pool, "actor", "ACTIVE", "wide")
	dbtest.SeedAccount(t, pool, "sysactor", "ACTIVE", "sysrole")
	dbtest.SeedAccount(t, pool, "target", "ACTIVE", "narrow")
	return pool
}

func wantApp(t *testing.T, err error, status int, code string) {
	t.Helper()
	var app *httpx.AppError
	if !errors.As(err, &app) {
		t.Fatalf("want *httpx.AppError status %d code %q, got %v", status, code, err)
	}
	if app.Status != status || app.Code != code {
		t.Fatalf("got status %d code %q (%s), want status %d code %q", app.Status, app.Code, app.Message, status, code)
	}
}

func inTx(t *testing.T, pool *pgxpool.Pool, fn func(tx pgx.Tx) error) error {
	t.Helper()
	return db.InTx(context.Background(), pool, fn)
}

func TestCreate(t *testing.T) {
	ctx := context.Background()
	pool := seed(t)

	t.Run("stores the hash, status, role, and the must-change flag", func(t *testing.T) {
		var id string
		err := inTx(t, pool, func(tx pgx.Tx) (err error) {
			id, err = accountadmin.Create(ctx, tx, accountadmin.CreateInput{
				Email: "new@example.test", PasswordHash: "hash-1", RoleID: "narrow", Status: accountadmin.StatusPending, MustChangePassword: true,
			})
			return err
		})
		if err != nil || id == "" {
			t.Fatalf("Create = %q, %v", id, err)
		}
		var email, password, status, role string
		var must bool
		if err := pool.QueryRow(ctx, `SELECT email, password, status::text, role_id, must_change_password FROM accounts WHERE id = $1`, id).Scan(&email, &password, &status, &role, &must); err != nil {
			t.Fatal(err)
		}
		if email != "new@example.test" || password != "hash-1" || status != "PENDING" || role != "narrow" || !must {
			t.Fatalf("row = %q %q %q %q %v", email, password, status, role, must)
		}
	})

	t.Run("an ACTIVE account without the flag", func(t *testing.T) {
		err := inTx(t, pool, func(tx pgx.Tx) error {
			_, err := accountadmin.Create(ctx, tx, accountadmin.CreateInput{Email: "plain@example.test", PasswordHash: "h", RoleID: "narrow", Status: accountadmin.StatusActive})
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		var status string
		var must bool
		if err := pool.QueryRow(ctx, `SELECT status::text, must_change_password FROM accounts WHERE email = 'plain@example.test'`).Scan(&status, &must); err != nil {
			t.Fatal(err)
		}
		if status != "ACTIVE" || must {
			t.Fatalf("status %q must_change_password %v", status, must)
		}
	})

	// BR74 (name tidy-up): the function takes a tidy name from its caller and never reads Settings. With no
	// `name_tidy.rules` version in the database, a loader call would fail; this create succeeds. The package
	// The delete and the create run in one transaction that rolls back, so the delete never reaches the package
	// database (ntbe-r1-s9-F3).
	t.Run("creates an account with a full name and reads no Settings", func(t *testing.T) {
		errRollback := errors.New("rollback after the checks")
		err := inTx(t, pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `DELETE FROM settings_parameter_versions WHERE parameter_key = 'name_tidy.rules'`); err != nil {
				return err
			}
			if _, err := accountadmin.Create(ctx, tx, accountadmin.CreateInput{
				Email: "named@example.test", PasswordHash: "h", RoleID: "narrow", Status: accountadmin.StatusActive,
				FullName: "Budi Santoso", EmployeeNumber: "N-NAMED",
			}); err != nil {
				return err
			}
			return errRollback
		})
		if !errors.Is(err, errRollback) {
			t.Fatalf("Create with no name_tidy.rules value: %v", err)
		}
	})

	t.Run("a taken email answers 409 and leaves one row", func(t *testing.T) {
		err := inTx(t, pool, func(tx pgx.Tx) error {
			_, err := accountadmin.Create(ctx, tx, accountadmin.CreateInput{Email: "new@example.test", PasswordHash: "h", RoleID: "narrow", Status: accountadmin.StatusActive})
			return err
		})
		wantApp(t, err, 409, "CONFLICT")
		if !strings.Contains(err.Error(), "Email sudah digunakan") {
			t.Fatalf("message = %v", err)
		}
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM accounts WHERE email = 'new@example.test'`).Scan(&n); err != nil || n != 1 {
			t.Fatalf("count = %d, %v", n, err)
		}
	})
}

func TestAssertRoleAssignable(t *testing.T) {
	ctx := context.Background()
	pool := seed(t)
	check := func(actor, target, role string) error {
		return inTx(t, pool, func(tx pgx.Tx) error {
			return accountadmin.AssertRoleAssignable(ctx, tx, actor, target, role)
		})
	}

	t.Run("an actor holding every key may assign a new account", func(t *testing.T) {
		if err := check("actor", "", "narrow"); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("an actor may change another account", func(t *testing.T) {
		if err := check("actor", "target", "wide"); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("rule 1: no change to the own account", func(t *testing.T) {
		wantApp(t, check("actor", "actor", "narrow"), 403, "FORBIDDEN")
	})
	t.Run("an unknown Role answers 404", func(t *testing.T) {
		wantApp(t, check("actor", "", "nope"), 404, "NOT_FOUND")
	})
	t.Run("an unknown target answers 404", func(t *testing.T) {
		wantApp(t, check("actor", "nope", "narrow"), 404, "NOT_FOUND")
	})
	t.Run("a hidden Division answers 409 ROLE_DIVISION_HIDDEN", func(t *testing.T) {
		wantApp(t, check("actor", "", "hiddenrole"), 409, "ROLE_DIVISION_HIDDEN")
	})
	t.Run("rule 5: a system Role is never assigned", func(t *testing.T) {
		wantApp(t, check("sysactor", "", "sysrole"), 403, "FORBIDDEN")
	})
	t.Run("rule 3: a protected target stays protected", func(t *testing.T) {
		wantApp(t, check("sysactor", "sysactor2", "narrow"), 404, "NOT_FOUND")
		dbtest.SeedAccount(t, pool, "sysactor2", "ACTIVE", "sysrole")
		wantApp(t, check("sysactor", "sysactor2", "narrow"), 403, "FORBIDDEN")
	})
	t.Run("S2-F2: a plain actor missing a key of the destination Role", func(t *testing.T) {
		dbtest.SeedAccount(t, pool, "narrowactor", "ACTIVE", "narrow")
		err := check("narrowactor", "", "wide")
		wantApp(t, err, 403, "FORBIDDEN")
		if !strings.Contains(err.Error(), "b:read") {
			t.Fatalf("message must name the missing key: %v", err)
		}
	})
	t.Run("S2-F2: a plain actor missing a key of the target account", func(t *testing.T) {
		dbtest.SeedAccount(t, pool, "widetarget", "ACTIVE", "wide")
		dbtest.SeedAccount(t, pool, "narrowactor2", "ACTIVE", "narrow")
		wantApp(t, check("narrowactor2", "widetarget", "narrow"), 403, "FORBIDDEN")
	})
	t.Run("an inactive actor answers 403", func(t *testing.T) {
		dbtest.SeedAccount(t, pool, "suspended", "SUSPENDED", "wide")
		wantApp(t, check("suspended", "", "narrow"), 403, "FORBIDDEN")
	})
}

// heldElsewhere reports whether another session cannot take the advisory lock now (D14).
func lockTaken(t *testing.T, pool *pgxpool.Pool, query string, args ...any) bool {
	t.Helper()
	var got bool
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&got); err != nil {
		t.Fatal(err)
	}
	return !got
}

func TestLocks(t *testing.T) {
	ctx := context.Background()
	pool := seed(t)

	t.Run("LockRbacGrant holds RBAC_GRANT until COMMIT", func(t *testing.T) {
		const try = `SELECT pg_try_advisory_xact_lock(7301003::bigint)`
		err := inTx(t, pool, func(tx pgx.Tx) error {
			if err := accountadmin.LockRbacGrant(ctx, tx); err != nil {
				return err
			}
			if !lockTaken(t, pool, try) {
				t.Error("RBAC_GRANT is free inside the transaction")
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if lockTaken(t, pool, try) {
			t.Fatal("RBAC_GRANT stays held after COMMIT")
		}
	})

	t.Run("LockSessions holds the session lock of that account only", func(t *testing.T) {
		const try = `SELECT pg_try_advisory_xact_lock(7302001::int, hashtext($1::text))`
		err := inTx(t, pool, func(tx pgx.Tx) error {
			if err := accountadmin.LockSessions(ctx, tx, "target"); err != nil {
				return err
			}
			if !lockTaken(t, pool, try, "target") {
				t.Error("the session lock of target is free inside the transaction")
			}
			if lockTaken(t, pool, try, "actor") {
				t.Error("the session lock of another account is held")
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if lockTaken(t, pool, try, "target") {
			t.Fatal("the session lock stays held after COMMIT")
		}
	})
}

func TestRevokeSessions(t *testing.T) {
	ctx := context.Background()
	pool := seed(t)
	dbtest.SeedRefreshToken(t, pool, "rt1", "target", "fam", time.Hour, false)
	dbtest.SeedRefreshToken(t, pool, "rt2", "actor", "fam2", time.Hour, false)

	err := inTx(t, pool, func(tx pgx.Tx) error {
		if err := accountadmin.LockSessions(ctx, tx, "target"); err != nil {
			return err
		}
		return accountadmin.RevokeSessions(ctx, tx, "target")
	})
	if err != nil {
		t.Fatal(err)
	}
	var revoked bool
	if err := pool.QueryRow(ctx, `SELECT revoked_at IS NOT NULL FROM refresh_tokens WHERE id = 'rt1'`).Scan(&revoked); err != nil || !revoked {
		t.Fatalf("target token revoked = %v, %v", revoked, err)
	}
	var stamped bool
	if err := pool.QueryRow(ctx, `SELECT sessions_revoked_at IS NOT NULL FROM accounts WHERE id = 'target'`).Scan(&stamped); err != nil || !stamped {
		t.Fatalf("target sessions_revoked_at set = %v, %v", stamped, err)
	}
	var other bool
	if err := pool.QueryRow(ctx, `SELECT revoked_at IS NOT NULL FROM refresh_tokens WHERE id = 'rt2'`).Scan(&other); err != nil || other {
		t.Fatalf("another account's token revoked = %v, %v", other, err)
	}
	if err := pool.QueryRow(ctx, `SELECT sessions_revoked_at IS NOT NULL FROM accounts WHERE id = 'actor'`).Scan(&other); err != nil || other {
		t.Fatalf("another account stamped = %v, %v", other, err)
	}

	err = inTx(t, pool, func(tx pgx.Tx) error { return accountadmin.RevokeSessions(ctx, tx, "nope") })
	if !errors.Is(err, accountadmin.ErrNotFound) {
		t.Fatalf("unknown account: %v, want ErrNotFound", err)
	}
}

// seedDeviceSession gives the account one live refresh row and its auth_sessions row.
func seedDeviceSession(t *testing.T, pool *pgxpool.Pool, account, family string) {
	t.Helper()
	dbtest.SeedRefreshToken(t, pool, "rt-"+family, account, family, time.Hour, false)
	if _, err := pool.Exec(context.Background(), `INSERT INTO auth_sessions (id, account_id, family_id, started_at, last_seen_at, absolute_expires_at, device_label)
		VALUES ('s-' || $2::text, $1, $2, now(), now(), now() + interval '90 days', 'Perangkat uji')`, account, family); err != nil {
		t.Fatal(err)
	}
}

// SP-BR11: each revoke site writes the reason of its event on the session row, in the same transaction as the revoke.
func TestSessionEndReasons(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name   string
		call   func(context.Context, accountadmin.DBTX, string) error
		reason string
	}{
		{"an inactive account", accountadmin.RevokeSessions, "ACCOUNT_INACTIVE"},
		{"an administrator password reset", accountadmin.ResetSessions, "ADMIN_RESET"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			pool := seed(t)
			seedDeviceSession(t, pool, "target", "fam-t")
			seedDeviceSession(t, pool, "actor", "fam-a")
			if err := inTx(t, pool, func(tx pgx.Tx) error { return c.call(ctx, tx, "target") }); err != nil {
				t.Fatal(err)
			}
			var reason *string
			if err := pool.QueryRow(ctx, `SELECT end_reason FROM auth_sessions WHERE family_id = 'fam-t'`).Scan(&reason); err != nil || reason == nil || *reason != c.reason {
				t.Fatalf("end_reason = %v, %v, want %s", reason, err, c.reason)
			}
			var other *string
			if err := pool.QueryRow(ctx, `SELECT end_reason FROM auth_sessions WHERE family_id = 'fam-a'`).Scan(&other); err != nil || other != nil {
				t.Fatalf("another account's session ended: %v, %v", other, err)
			}
		})
	}
}

// SP-BR12: a Role change stamps the account and ends nothing. The refresh row and the session row stay live.
func TestStampSessionsKeepsTheSession(t *testing.T) {
	ctx := context.Background()
	pool := seed(t)
	seedDeviceSession(t, pool, "target", "fam-t")

	if err := inTx(t, pool, func(tx pgx.Tx) error { return accountadmin.StampSessions(ctx, tx, "target") }); err != nil {
		t.Fatal(err)
	}

	var stamped bool
	if err := pool.QueryRow(ctx, `SELECT sessions_revoked_at IS NOT NULL FROM accounts WHERE id = 'target'`).Scan(&stamped); err != nil || !stamped {
		t.Fatalf("stamped = %v, %v", stamped, err)
	}
	var live int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM refresh_tokens WHERE family_id = 'fam-t' AND revoked_at IS NULL)
		+ (SELECT count(*) FROM auth_sessions WHERE family_id = 'fam-t' AND ended_at IS NULL)`).Scan(&live); err != nil || live != 2 {
		t.Fatalf("live rows = %d, %v, want 2 (the refresh row and the session row)", live, err)
	}
	err := inTx(t, pool, func(tx pgx.Tx) error { return accountadmin.StampSessions(ctx, tx, "nope") })
	if !errors.Is(err, accountadmin.ErrNotFound) {
		t.Fatalf("unknown account: %v, want ErrNotFound", err)
	}
}

func TestSetStatus(t *testing.T) {
	ctx := context.Background()
	pool := seed(t)
	read := func(id string) string {
		var s string
		if err := pool.QueryRow(ctx, `SELECT status::text FROM accounts WHERE id = $1`, id).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	for _, to := range []accountadmin.Status{accountadmin.StatusSuspended, accountadmin.StatusActive, accountadmin.StatusPending} {
		if err := inTx(t, pool, func(tx pgx.Tx) error { return accountadmin.SetStatus(ctx, tx, "target", to) }); err != nil {
			t.Fatalf("SetStatus %s: %v", to, err)
		}
		if got := read("target"); got != string(to) {
			t.Fatalf("status = %s, want %s", got, to)
		}
	}
	if got := read("actor"); got != "ACTIVE" {
		t.Fatalf("another account changed to %s", got)
	}
	err := inTx(t, pool, func(tx pgx.Tx) error { return accountadmin.SetStatus(ctx, tx, "nope", accountadmin.StatusActive) })
	if !errors.Is(err, accountadmin.ErrNotFound) {
		t.Fatalf("unknown account: %v, want ErrNotFound", err)
	}
}

func TestDelete(t *testing.T) {
	ctx := context.Background()
	pool := seed(t)
	exists := func(id string) bool {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM accounts WHERE id = $1`, id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n == 1
	}
	dbtest.SeedAccount(t, pool, "pending", "PENDING", "narrow")
	dbtest.SeedAccount(t, pool, "susp", "SUSPENDED", "narrow")

	t.Run("deletes an account in an allowed status", func(t *testing.T) {
		if err := inTx(t, pool, func(tx pgx.Tx) error { return accountadmin.Delete(ctx, tx, "susp", accountadmin.StatusSuspended) }); err != nil {
			t.Fatal(err)
		}
		if exists("susp") {
			t.Fatal("the SUSPENDED account is still there")
		}
		if err := inTx(t, pool, func(tx pgx.Tx) error {
			return accountadmin.Delete(ctx, tx, "pending", accountadmin.StatusPending, accountadmin.StatusSuspended)
		}); err != nil {
			t.Fatal(err)
		}
		if exists("pending") {
			t.Fatal("the PENDING account is still there")
		}
	})
	t.Run("keeps an account whose status is not allowed (TOCTOU guard)", func(t *testing.T) {
		err := inTx(t, pool, func(tx pgx.Tx) error { return accountadmin.Delete(ctx, tx, "target", accountadmin.StatusSuspended) })
		if !errors.Is(err, accountadmin.ErrNotFound) {
			t.Fatalf("got %v, want ErrNotFound", err)
		}
		if !exists("target") {
			t.Fatal("an ACTIVE account was deleted")
		}
	})
	t.Run("an unknown account answers ErrNotFound", func(t *testing.T) {
		err := inTx(t, pool, func(tx pgx.Tx) error { return accountadmin.Delete(ctx, tx, "nope", accountadmin.StatusSuspended) })
		if !errors.Is(err, accountadmin.ErrNotFound) {
			t.Fatalf("got %v, want ErrNotFound", err)
		}
	})
	t.Run("no allowed status deletes nothing", func(t *testing.T) {
		err := inTx(t, pool, func(tx pgx.Tx) error { return accountadmin.Delete(ctx, tx, "target") })
		if !errors.Is(err, accountadmin.ErrNotFound) || !exists("target") {
			t.Fatalf("got %v, target exists %v", err, exists("target"))
		}
	})
}
