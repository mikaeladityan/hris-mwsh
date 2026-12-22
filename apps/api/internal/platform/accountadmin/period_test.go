package accountadmin_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
)

// T18 (employee BR37 to BR39, BR46, AC77, AC79, AC95): the password period has one writer, accountadmin.

type periodRow struct {
	status    string
	flag      bool
	hasPeriod bool
	hasMark   bool
}

func periodOf(t *testing.T, pool *pgxpool.Pool, id string) periodRow {
	t.Helper()
	var r periodRow
	err := pool.QueryRow(context.Background(),
		`SELECT status::text, must_change_password, default_password_since IS NOT NULL, locked_for_default_password_at IS NOT NULL FROM accounts WHERE id = $1`, id).
		Scan(&r.status, &r.flag, &r.hasPeriod, &r.hasMark)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func periodAccount(t *testing.T, pool *pgxpool.Pool, email string, status accountadmin.Status, flag bool) string {
	t.Helper()
	var id string
	err := inTx(t, pool, func(tx pgx.Tx) (err error) {
		id, err = accountadmin.Create(context.Background(), tx, accountadmin.CreateInput{
			Email: email, PasswordHash: "hash", RoleID: "narrow", Status: status, MustChangePassword: flag,
		})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

// AC77, AC95: the period starts when an account is created ACTIVE with the flag, and never for a PENDING account,
// an account with no flag, or a SUSPENDED account (the resign row).
func TestT18_CreateStartsThePeriodOnlyForAnActiveFlaggedAccount(t *testing.T) {
	pool := seed(t)
	for i, c := range []struct {
		name   string
		status accountadmin.Status
		flag   bool
		want   bool
	}{
		{"active and flagged", accountadmin.StatusActive, true, true},
		{"active and not flagged", accountadmin.StatusActive, false, false},
		{"pending and flagged", accountadmin.StatusPending, true, false},
		{"suspended and flagged (a resign row)", accountadmin.StatusSuspended, true, false},
	} {
		id := periodAccount(t, pool, "case"+string(rune('a'+i))+"@example.test", c.status, c.flag)
		if got := periodOf(t, pool, id); got.hasPeriod != c.want || got.hasMark {
			t.Errorf("%s: period = %v, mark = %v; want period %v and no mark", c.name, got.hasPeriod, got.hasMark, c.want)
		}
	}
}

// The two CHECKs of data.md hold: a period needs the flag and ACTIVE; a mark needs SUSPENDED, the flag, and no period.
func TestT18_TheAccountChecksHold(t *testing.T) {
	pool := seed(t)
	ctx := context.Background()
	plain := periodAccount(t, pool, "plain@example.test", accountadmin.StatusActive, false)
	flagged := periodAccount(t, pool, "flagged@example.test", accountadmin.StatusActive, true)
	for _, c := range []struct{ name, sql, id string }{
		{"a period without the flag", `UPDATE accounts SET default_password_since = now() WHERE id = $1`, plain},
		{"a mark on an active account", `UPDATE accounts SET locked_for_default_password_at = now(), default_password_since = NULL WHERE id = $1`, flagged},
		{"a mark with a running period", `UPDATE accounts SET status = 'SUSPENDED', locked_for_default_password_at = now() WHERE id = $1`, flagged},
	} {
		if _, err := pool.Exec(ctx, c.sql, c.id); db.ErrorCode(err) != "23514" {
			t.Errorf("%s: error = %v, want check violation 23514", c.name, err)
		}
	}
}

// SetStatus keeps the period valid: it starts on ACTIVE with the flag, stays on a repeated ACTIVE, ends on leaving
// ACTIVE, and a marked account stays SUSPENDED (BR39: a move back to ACTIVE does not clear the mark).
func TestT18_SetStatusKeepsThePeriodValid(t *testing.T) {
	ctx := context.Background()
	pool := seed(t)
	id := periodAccount(t, pool, "pend@example.test", accountadmin.StatusPending, true)

	setStatus := func(s accountadmin.Status) {
		t.Helper()
		if err := inTx(t, pool, func(tx pgx.Tx) error { return accountadmin.SetStatus(ctx, tx, id, s) }); err != nil {
			t.Fatal(err)
		}
	}
	setStatus(accountadmin.StatusActive)
	if got := periodOf(t, pool, id); got.status != "ACTIVE" || !got.hasPeriod {
		t.Fatalf("after ACTIVE: %+v, want ACTIVE with a period", got)
	}
	var first time.Time
	if err := pool.QueryRow(ctx, `SELECT default_password_since FROM accounts WHERE id = $1`, id).Scan(&first); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	setStatus(accountadmin.StatusActive)
	var again time.Time
	if err := pool.QueryRow(ctx, `SELECT default_password_since FROM accounts WHERE id = $1`, id).Scan(&again); err != nil {
		t.Fatal(err)
	}
	if !again.Equal(first) {
		t.Fatalf("a repeated ACTIVE moved the period from %v to %v", first, again)
	}
	setStatus(accountadmin.StatusSuspended)
	if got := periodOf(t, pool, id); got.status != "SUSPENDED" || got.hasPeriod || got.hasMark {
		t.Fatalf("after SUSPENDED: %+v, want SUSPENDED, no period, no mark", got)
	}

	// A marked account stays SUSPENDED on ACTIVE and keeps its mark.
	exec(t, pool, `UPDATE accounts SET locked_for_default_password_at = now() WHERE id = $1`, id)
	setStatus(accountadmin.StatusActive)
	if got := periodOf(t, pool, id); got.status != "SUSPENDED" || !got.hasMark || got.hasPeriod {
		t.Fatalf("a marked account on ACTIVE: %+v, want SUSPENDED with the mark and no period", got)
	}
	// Leaving SUSPENDED for PENDING clears the mark: the CHECK allows a mark only on SUSPENDED.
	setStatus(accountadmin.StatusPending)
	if got := periodOf(t, pool, id); got.status != "PENDING" || got.hasMark {
		t.Fatalf("after PENDING: %+v, want PENDING and no mark", got)
	}
	// The unknown account is ErrNotFound as before.
	err := inTx(t, pool, func(tx pgx.Tx) error { return accountadmin.SetStatus(ctx, tx, "missing", accountadmin.StatusActive) })
	if !errors.Is(err, accountadmin.ErrNotFound) {
		t.Fatalf("SetStatus of an unknown account = %v, want ErrNotFound", err)
	}
}

// AC77 password part: ClearPeriod ends the period, and the flag can clear after it. Without the order the CHECK fails.
func TestT18_ClearPeriodComesBeforeTheFlag(t *testing.T) {
	ctx := context.Background()
	pool := seed(t)
	id := periodAccount(t, pool, "chg@example.test", accountadmin.StatusActive, true)
	if _, err := pool.Exec(ctx, `UPDATE accounts SET must_change_password = false WHERE id = $1`, id); db.ErrorCode(err) != "23514" {
		t.Fatalf("clearing the flag with a running period = %v, want 23514", err)
	}
	err := inTx(t, pool, func(tx pgx.Tx) error {
		if err := accountadmin.ClearPeriod(ctx, tx, id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE accounts SET must_change_password = false WHERE id = $1`, id)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := periodOf(t, pool, id); got.hasPeriod || got.flag {
		t.Fatalf("after the change: %+v, want no period and no flag", got)
	}
	// A second call is a no-op.
	if err := inTx(t, pool, func(tx pgx.Tx) error { return accountadmin.ClearPeriod(ctx, tx, id) }); err != nil {
		t.Fatal(err)
	}
}

// BR37, D12: LockForDeadline locks only an ACTIVE flagged account whose period is at or before the cutoff.
func TestT18_LockForDeadlineIsAConditionalUpdate(t *testing.T) {
	ctx := context.Background()
	pool := seed(t)
	now := time.Now()
	lock := func(id string, cutoff time.Time) bool {
		t.Helper()
		var ok bool
		err := inTx(t, pool, func(tx pgx.Tx) (err error) {
			ok, err = accountadmin.LockForDeadline(ctx, tx, id, cutoff)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	id := periodAccount(t, pool, "old@example.test", accountadmin.StatusActive, true)
	exec(t, pool, `UPDATE accounts SET default_password_since = now() - interval '31 days' WHERE id = $1`, id)

	if lock(id, now.AddDate(0, 0, -40)) {
		t.Fatal("the period is newer than the cutoff, and the account was locked")
	}
	if got := periodOf(t, pool, id); got.status != "ACTIVE" || !got.hasPeriod {
		t.Fatalf("a skipped lock changed the row: %+v", got)
	}
	if !lock(id, now.AddDate(0, 0, -30)) {
		t.Fatal("the period is past the cutoff, and the account was not locked")
	}
	if got := periodOf(t, pool, id); got.status != "SUSPENDED" || !got.hasMark || got.hasPeriod || !got.flag {
		t.Fatalf("after the lock: %+v, want SUSPENDED, mark, no period, flag kept", got)
	}
	if lock(id, now) {
		t.Fatal("a second lock matched a row")
	}

	// An account that changed its password (no flag, no period) is not locked.
	free := periodAccount(t, pool, "free@example.test", accountadmin.StatusActive, false)
	if lock(free, now) {
		t.Fatal("an account with no flag was locked")
	}
	// A PENDING account has no period and is not locked.
	pending := periodAccount(t, pool, "pending@example.test", accountadmin.StatusPending, true)
	if lock(pending, now) {
		t.Fatal("a PENDING account was locked")
	}
}

// AC79 service half: Reactivate sets a locked account ACTIVE, keeps the flag, starts a new period, and clears the mark.
// With 0 rows it returns ErrNotLocked: a second call, an account suspended by a state change, or an unknown account.
func TestT18_ReactivateReturnsATypedErrorWhenNothingIsLocked(t *testing.T) {
	ctx := context.Background()
	pool := seed(t)
	reactivate := func(id string) error {
		return inTx(t, pool, func(tx pgx.Tx) error { return accountadmin.Reactivate(ctx, tx, id) })
	}
	id := periodAccount(t, pool, "lock@example.test", accountadmin.StatusActive, true)
	exec(t, pool, `UPDATE accounts SET status = 'SUSPENDED', locked_for_default_password_at = now(), default_password_since = NULL WHERE id = $1`, id)

	if err := reactivate(id); err != nil {
		t.Fatal(err)
	}
	if got := periodOf(t, pool, id); got.status != "ACTIVE" || !got.flag || !got.hasPeriod || got.hasMark {
		t.Fatalf("after Reactivate: %+v, want ACTIVE, flag kept, a new period, no mark", got)
	}
	if err := reactivate(id); !errors.Is(err, accountadmin.ErrNotLocked) {
		t.Fatalf("second Reactivate = %v, want ErrNotLocked", err)
	}
	suspended := periodAccount(t, pool, "state@example.test", accountadmin.StatusSuspended, true)
	if err := reactivate(suspended); !errors.Is(err, accountadmin.ErrNotLocked) {
		t.Fatalf("Reactivate of an account suspended by a state change = %v, want ErrNotLocked", err)
	}
	if got := periodOf(t, pool, suspended); got.status != "SUSPENDED" || got.hasPeriod {
		t.Fatalf("a refused Reactivate changed the row: %+v", got)
	}
	if err := reactivate("missing"); !errors.Is(err, accountadmin.ErrNotLocked) {
		t.Fatalf("Reactivate of an unknown account = %v, want ErrNotLocked", err)
	}
}

// L381: a lock that runs while the account row is held by the password change waits, then sees the cleared flag and
// skips. The deadline job and the password change cannot both win.
func TestT18_LockForDeadlineWaitsForAHeldAccountRow(t *testing.T) {
	ctx := context.Background()
	pool := seed(t)
	id := periodAccount(t, pool, "race@example.test", accountadmin.StatusActive, true)
	exec(t, pool, `UPDATE accounts SET default_password_since = now() - interval '40 days' WHERE id = $1`, id)

	holder, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback(ctx) }()
	if err := accountadmin.ClearPeriod(ctx, holder, id); err != nil {
		t.Fatal(err)
	}
	if _, err := holder.Exec(ctx, `UPDATE accounts SET must_change_password = false WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}

	type result struct {
		ok  bool
		err error
	}
	done := make(chan result, 1)
	go func() {
		var r result
		r.err = db.InTx(ctx, pool, func(tx pgx.Tx) (err error) {
			r.ok, err = accountadmin.LockForDeadline(ctx, tx, id, time.Now().AddDate(0, 0, -30))
			return err
		})
		done <- r
	}()
	select {
	case r := <-done:
		t.Fatalf("the lock finished (%v, %v) while the password change held the row", r.ok, r.err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := holder.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case r := <-done:
		if r.err != nil || r.ok {
			t.Fatalf("the lock = %v, %v after the change committed; want false and no error", r.ok, r.err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the lock never finished")
	}
	if got := periodOf(t, pool, id); got.status != "ACTIVE" || got.flag || got.hasMark {
		t.Fatalf("after the race: %+v, want ACTIVE with no flag and no mark", got)
	}
}
