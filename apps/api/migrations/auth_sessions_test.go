package migrations_test

// Tests of 00034_auth_sessions.sql on the database clone of this package (dbtest): the Up step is re-runnable, the
// backfill and the reconcile statement do what data.md says, the Down step refuses while sessions exist, and the
// fixed security-rollback SQL of data.md → Rollback revokes what it must and leaves the rest. The clone is already
// at the head, so the first Up run here is a re-run; the statements are idempotent by design.

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/migrations"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "migrations"))
}

const migrationFile = "00034_auth_sessions.sql"

// steps returns the Up and the Down section of the migration file.
func steps(t *testing.T) (up, down string) {
	t.Helper()
	raw, err := migrations.FS.ReadFile(migrationFile)
	if err != nil {
		t.Fatal(err)
	}
	before, after, ok := strings.Cut(string(raw), "-- +goose Down")
	if !ok {
		t.Fatal("no Down section")
	}
	return strings.TrimPrefix(before, "-- +goose Up"), after
}

func run(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := pool.Exec(ctx, sql, args...); err != nil {
		t.Fatalf("%v\n%s", err, sql)
	}
}

// fails runs a statement that must be refused and returns the error text.
func fails(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_, err := pool.Exec(ctx, sql, args...)
	if err == nil {
		t.Fatalf("want an error, got none:\n%s", sql)
	}
	return err.Error()
}

func count(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var n int
	if err := pool.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
		t.Fatalf("%v\n%s", err, sql)
	}
	return n
}

// token inserts one refresh token. createdAgo, expiresIn, and revokedAgo are Postgres intervals; revokedAgo "" means live.
func token(t *testing.T, pool *pgxpool.Pool, id, account, family, createdAgo, expiresIn, revokedAgo, userAgent, ip string) {
	t.Helper()
	run(t, pool, `INSERT INTO refresh_tokens (id, jti, family_id, account_id, expires_at, revoked_at, user_agent, ip, created_at)
		VALUES ($1::text, $1::text, $2::text, $3::text,
		        (now() AT TIME ZONE 'UTC') + $5::interval,
		        CASE WHEN $6::text = '' THEN NULL ELSE (now() AT TIME ZONE 'UTC') - $6::text::interval END,
		        $7::text, $8::text, (now() AT TIME ZONE 'UTC') - $4::interval)`,
		id, family, account, createdAgo, expiresIn, revokedAgo, userAgent, ip)
}

// reset empties the access data and seeds the accounts "acc" and "acc2". TRUNCATE ... CASCADE empties auth_sessions too.
func reset(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	dbtest.ResetAccessData(t, pool)
	dbtest.SeedBase(t, pool, nil)
	dbtest.SeedAccount(t, pool, "acc2", "ACTIVE", "role")
}

// The Up step backfills one session per live family, is safe to run twice, and its reconcile statement ends a session whose
// family has no live refresh row and adds a session for a live family that has none (data.md → Migration, Rollback).
func TestUpBackfillsAndReconcilesAndRunsTwice(t *testing.T) {
	pool := dbtest.Pool(t)
	up, _ := steps(t)
	reset(t, pool)

	token(t, pool, "a1", "acc", "famA", "10 days", "20 days", "", "ua-A", "10.0.0.1")
	token(t, pool, "b1", "acc", "famB", "10 days", "20 days", "1 day", "ua-B", "10.0.0.2") // revoked: no session
	token(t, pool, "c1", "acc", "famC", "40 days", "-1 day", "", "ua-C", "10.0.0.3")       // expired: no session
	token(t, pool, "d1", "acc", "famD", "100 days", "20 days", "", "ua-D", "10.0.0.4")     // older than the absolute limit
	token(t, pool, "e1", "acc", "famE", "5 days", "20 days", "1 day", "ua-E1", "10.0.0.5") // rotated
	token(t, pool, "e2", "acc", "famE", "1 day", "20 days", "", "ua-E2", "10.0.0.6")       // the live row of famE

	run(t, pool, up)
	if n := count(t, pool, `SELECT count(*) FROM auth_sessions`); n != 3 {
		t.Fatalf("sessions after the first run = %d, want 3 (famA, famD, famE)", n)
	}
	for _, fam := range []string{"famB", "famC"} {
		if n := count(t, pool, `SELECT count(*) FROM auth_sessions WHERE family_id = $1`, fam); n != 0 {
			t.Fatalf("%s has a session, want none (no live refresh row)", fam)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM auth_sessions WHERE family_id = 'famA' AND absolute_expires_at - started_at = interval '90 days'
		AND ended_at IS NULL AND end_reason IS NULL AND reauth_at IS NULL AND device_label = 'Perangkat tidak dikenal'
		AND user_agent = 'ua-A' AND ip = '10.0.0.1' AND last_ip = '10.0.0.1' AND account_id = 'acc'`); n != 1 {
		t.Fatal("famA: want a live session with a 90-day absolute end, the stored user agent and ip, and the unknown label")
	}
	if n := count(t, pool, `SELECT count(*) FROM auth_sessions WHERE family_id = 'famD' AND absolute_expires_at < now() AND ended_at IS NULL`); n != 1 {
		t.Fatal("famD: want an absolute end in the past and no end mark (it ends at its next refresh)")
	}
	// famE: started_at is the earliest row, last_seen_at the latest row, and the user agent and ip come from the latest row.
	if n := count(t, pool, `SELECT count(*) FROM auth_sessions WHERE family_id = 'famE' AND user_agent = 'ua-E2' AND ip = '10.0.0.6'
		AND started_at < now() - interval '4 days' AND last_seen_at > now() - interval '2 days'`); n != 1 {
		t.Fatal("famE: want started_at of the first row, last_seen_at of the last row, and the user agent of the last row")
	}

	// A second run changes nothing: no error, no duplicate.
	run(t, pool, up)
	if n := count(t, pool, `SELECT count(*) FROM auth_sessions`); n != 3 {
		t.Fatalf("sessions after the second run = %d, want 3", n)
	}

	// Reconcile: famA ends while the new build is away (the old API revokes it), and famF is a new live family.
	run(t, pool, `UPDATE refresh_tokens SET revoked_at = (now() AT TIME ZONE 'UTC') WHERE family_id = 'famA'`)
	token(t, pool, "f1", "acc2", "famF", "1 day", "20 days", "", "ua-F", "10.0.0.7")
	run(t, pool, up)
	// R1 s23-F1: a revoked row does not say why the family ended, so the reason is UNKNOWN, never a guessed LOGOUT.
	if n := count(t, pool, `SELECT count(*) FROM auth_sessions WHERE family_id = 'famA' AND ended_at IS NOT NULL AND end_reason = 'UNKNOWN'`); n != 1 {
		t.Fatal("famA: want the session ended with UNKNOWN by the reconcile statement")
	}
	if n := count(t, pool, `SELECT count(*) FROM auth_sessions WHERE family_id = 'famF' AND account_id = 'acc2' AND ended_at IS NULL`); n != 1 {
		t.Fatal("famF: want a new live session from the backfill that follows a roll-forward")
	}
	if n := count(t, pool, `SELECT count(*) FROM auth_sessions WHERE family_id IN ('famD', 'famE') AND ended_at IS NULL`); n != 2 {
		t.Fatal("famD and famE: want both left untouched (their families are still live)")
	}
	if n := count(t, pool, `SELECT count(*) FROM auth_sessions`); n != 4 {
		t.Fatalf("sessions after the reconcile run = %d, want 4", n)
	}

	// R1 s23-F1: a family whose rows all expired and none was revoked ended by the idle limit: the reason is known.
	token(t, pool, "g1", "acc2", "famG", "5 days", "20 days", "", "ua-G", "10.0.0.8")
	run(t, pool, up)
	run(t, pool, `UPDATE refresh_tokens SET expires_at = (now() AT TIME ZONE 'UTC') - interval '1 day' WHERE family_id = 'famG'`)
	run(t, pool, up)
	if n := count(t, pool, `SELECT count(*) FROM auth_sessions WHERE family_id = 'famG' AND ended_at IS NOT NULL AND end_reason = 'IDLE'`); n != 1 {
		t.Fatal("famG: want the session ended with IDLE (every row expired, none revoked)")
	}
}

// The CHECK constraints refuse a bad end reason (ROLE_CHANGED is not one), a half-set end, a bad attempt hash, and an absolute
// end that does not follow the start.
func TestConstraints(t *testing.T) {
	pool := dbtest.Pool(t)
	reset(t, pool)
	insert := `INSERT INTO auth_sessions (id, account_id, family_id, started_at, last_seen_at, absolute_expires_at, device_label, ended_at, end_reason)
		VALUES ($1, 'acc', $1, now(), now(), now() + $2::interval, 'x', $3::timestamptz, $4::text)`

	run(t, pool, insert, "ok1", "1 day", nil, nil)
	run(t, pool, insert, "ok2", "1 day", time.Now(), "REMOTE")
	for _, reason := range []string{"LOGOUT", "IDLE", "ABSOLUTE", "REUSE", "PASSWORD_CHANGED", "ACCOUNT_INACTIVE", "ADMIN_RESET", "REMOTE", "UNKNOWN"} {
		run(t, pool, insert, "r-"+reason, "1 day", time.Now(), reason)
	}
	if msg := fails(t, pool, insert, "bad1", "1 day", time.Now(), "ROLE_CHANGED"); !strings.Contains(msg, "auth_sessions_end_reason_check") {
		t.Fatalf("ROLE_CHANGED: %s", msg)
	}
	if msg := fails(t, pool, insert, "bad2", "1 day", time.Now(), nil); !strings.Contains(msg, "auth_sessions_ended_pair_check") {
		t.Fatalf("ended_at without a reason: %s", msg)
	}
	if msg := fails(t, pool, insert, "bad3", "1 day", nil, "LOGOUT"); !strings.Contains(msg, "auth_sessions_ended_pair_check") {
		t.Fatalf("a reason without ended_at: %s", msg)
	}
	if msg := fails(t, pool, insert, "bad4", "0 seconds", nil, nil); !strings.Contains(msg, "auth_sessions_absolute_after_start_check") {
		t.Fatalf("absolute end equal to the start: %s", msg)
	}
	if msg := fails(t, pool, `INSERT INTO auth_sessions (id, account_id, family_id, started_at, last_seen_at, absolute_expires_at, device_label)
		VALUES ('ok1', 'acc', 'other', now(), now(), now() + interval '1 day', 'x')`); !strings.Contains(msg, "auth_sessions_pkey") {
		t.Fatalf("duplicate id: %s", msg)
	}
	if msg := fails(t, pool, `INSERT INTO auth_sessions (id, account_id, family_id, started_at, last_seen_at, absolute_expires_at, device_label)
		VALUES ('other', 'acc', 'ok1', now(), now(), now() + interval '1 day', 'x')`); !strings.Contains(msg, "auth_sessions_family_id_key") {
		t.Fatalf("duplicate family: %s", msg)
	}
	if msg := fails(t, pool, `INSERT INTO auth_sessions (id, account_id, family_id, started_at, last_seen_at, absolute_expires_at, device_label)
		VALUES ('long', 'acc', 'long', now(), now(), now() + interval '1 day', $1)`, strings.Repeat("x", 81)); !strings.Contains(msg, "auth_sessions_device_label_len_check") {
		t.Fatalf("device label over 80: %s", msg)
	}

	token(t, pool, "h1", "acc", "famH", "1 day", "1 day", "", "", "")
	hash := strings.Repeat("a1", 32)
	run(t, pool, `UPDATE refresh_tokens SET rotation_attempt_hash = $1 WHERE id = 'h1'`, hash)
	for _, bad := range []string{"abc", strings.Repeat("A1", 32), strings.Repeat("a1", 33)} {
		if msg := fails(t, pool, `UPDATE refresh_tokens SET rotation_attempt_hash = $1 WHERE id = 'h1'`, bad); !strings.Contains(msg, "refresh_tokens_rotation_attempt_hash_check") {
			t.Fatalf("hash %q: %s", bad, msg)
		}
	}

	// An account delete removes its sessions (ON DELETE CASCADE).
	run(t, pool, `DELETE FROM accounts WHERE id = 'acc'`)
	if n := count(t, pool, `SELECT count(*) FROM auth_sessions WHERE account_id = 'acc'`); n != 0 {
		t.Fatalf("sessions left after the account delete = %d, want 0", n)
	}
}

// The Down step refuses while auth_sessions holds a row. With an empty table it drops the table and the column, and the
// Up step then brings both back (a roll-forward after a rollback). The test leaves the clone at the head.
func TestDownRefusesWhileSessionsExistAndRollsBackWhenEmpty(t *testing.T) {
	pool := dbtest.Pool(t)
	up, down := steps(t)
	reset(t, pool)
	token(t, pool, "a1", "acc", "famA", "1 day", "20 days", "", "ua", "10.0.0.1")
	run(t, pool, up)
	if n := count(t, pool, `SELECT count(*) FROM auth_sessions`); n != 1 {
		t.Fatalf("sessions = %d, want 1", n)
	}

	if msg := fails(t, pool, down); !strings.Contains(msg, "auth_sessions still holds rows") {
		t.Fatalf("Down with a session: %s", msg)
	}
	if n := count(t, pool, `SELECT count(*) FROM information_schema.columns WHERE table_name = 'refresh_tokens' AND column_name = 'rotation_attempt_hash'`); n != 1 {
		t.Fatal("a refused Down must keep the column")
	}
	if n := count(t, pool, `SELECT count(*) FROM auth_sessions`); n != 1 {
		t.Fatal("a refused Down must keep the rows")
	}

	run(t, pool, `DELETE FROM auth_sessions`)
	run(t, pool, down)
	if n := count(t, pool, `SELECT count(*) FROM information_schema.tables WHERE table_name = 'auth_sessions'`); n != 0 {
		t.Fatal("Down must drop the table when it is empty")
	}
	if n := count(t, pool, `SELECT count(*) FROM information_schema.columns WHERE table_name = 'refresh_tokens' AND column_name = 'rotation_attempt_hash'`); n != 0 {
		t.Fatal("Down must drop the column when the table is empty")
	}
	run(t, pool, down) // a second Down on the rolled-back schema is a no-op, not an error

	run(t, pool, up) // roll-forward: table, column, and backfill return
	if n := count(t, pool, `SELECT count(*) FROM auth_sessions WHERE family_id = 'famA'`); n != 1 {
		t.Fatal("roll-forward: want the backfill to give famA its session again")
	}
	if n := count(t, pool, `SELECT count(*) FROM information_schema.columns WHERE table_name = 'refresh_tokens' AND column_name = 'rotation_attempt_hash'`); n != 1 {
		t.Fatal("roll-forward: want the column back")
	}
}

// The fixed security-rollback SQL of data.md → Rollback, run with no API instance running. It revokes every family that the
// new build created or rotated since the release, stamps those accounts, passes the two zero-count checks, leaves a family
// that the new build never touched, and is idempotent.
func TestSecurityRollbackSQL(t *testing.T) {
	pool := dbtest.Pool(t)
	reset(t, pool)
	release := time.Now().UTC().Add(-time.Hour)

	// acc: famPre is older than the release and untouched; famNew was created after; famRot was rotated after (its old row is
	// older than the release and revoked, its new row is newer and live). acc2 has only famPre2, older than the release.
	token(t, pool, "p1", "acc", "famPre", "3 days", "20 days", "", "", "")
	token(t, pool, "n1", "acc", "famNew", "10 minutes", "20 days", "", "", "")
	token(t, pool, "r1", "acc", "famRot", "2 days", "20 days", "30 minutes", "", "")
	token(t, pool, "r2", "acc", "famRot", "10 minutes", "20 days", "", "", "")
	token(t, pool, "q1", "acc2", "famPre2", "3 days", "20 days", "", "", "")
	// acc3 is a second target account: it gets the future stamp below. acc keeps a NULL stamp (CODE r2 K).
	dbtest.SeedAccount(t, pool, "acc3", "ACTIVE", "role")
	token(t, pool, "n3", "acc3", "famNew3", "10 minutes", "20 days", "", "", "")

	// The runbook writes the release time with an explicit +00 offset. A bare literal reads in the session time zone.
	revoke := `UPDATE refresh_tokens SET revoked_at = (now() AT TIME ZONE 'UTC') WHERE revoked_at IS NULL AND created_at >= $1::timestamp`
	// The same formula as the runbook (data.md → Rollback, SR-BR1): at least the previous stamp + 1 ms. The old form
	// GREATEST(sessions_revoked_at, clock_timestamp()) can keep a token whose `iat` equals the stamp + 1 ms (CODE r1 K).
	stamp := `UPDATE accounts SET sessions_revoked_at = GREATEST(sessions_revoked_at + interval '1 millisecond', clock_timestamp())
		WHERE id IN (SELECT DISTINCT account_id FROM refresh_tokens WHERE created_at >= $1::timestamp)`
	checkTokens := `SELECT count(*) FROM refresh_tokens WHERE revoked_at IS NULL AND created_at >= $1::timestamp`
	checkAccounts := `SELECT count(*) FROM accounts a WHERE EXISTS (SELECT 1 FROM refresh_tokens r WHERE r.account_id = a.id AND r.created_at >= $1::timestamp)
		AND (a.sessions_revoked_at IS NULL OR a.sessions_revoked_at < $1::timestamp AT TIME ZONE 'UTC')`

	if n := count(t, pool, checkTokens, release); n != 3 {
		t.Fatalf("before the SQL: %d live families since the release, want 3 (famNew, famRot, famNew3)", n)
	}
	if n := count(t, pool, checkAccounts, release); n != 2 {
		t.Fatalf("before the SQL: %d unstamped accounts, want 2 (acc and acc3)", n)
	}

	// acc keeps a NULL stamp: pass 1 must give it the clock time, so a SQL that skips a NULL stamp fails here (CODE r2 K).
	// acc3 starts with a stamp R one minute ahead of the clock, so only the + 1 ms term can move it. A repeat of the SQL moves
	// the stamp by 1 ms again: the SQL is idempotent in effect (zero live rows, zero unstamped accounts), not in value.
	var r, clockBefore time.Time
	if err := pool.QueryRow(context.Background(),
		`UPDATE accounts SET sessions_revoked_at = clock_timestamp() + interval '1 minute' WHERE id = 'acc3' RETURNING sessions_revoked_at`).Scan(&r); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(context.Background(), `SELECT clock_timestamp()::timestamptz(3)`).Scan(&clockBefore); err != nil {
		t.Fatal(err)
	}
	var accPass1 time.Time
	for pass := 1; pass <= 2; pass++ {
		run(t, pool, revoke, release)
		run(t, pool, stamp, release)
		var got time.Time
		if err := pool.QueryRow(context.Background(), `SELECT sessions_revoked_at FROM accounts WHERE id = 'acc3'`).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if want := r.Add(time.Duration(pass) * time.Millisecond); !got.Equal(want) {
			t.Fatalf("pass %d: stamp = %s, want %s (R + %d ms)", pass, got.UTC().Format(time.RFC3339Nano), want.UTC().Format(time.RFC3339Nano), pass)
		}
		var accStamp *time.Time
		if err := pool.QueryRow(context.Background(), `SELECT sessions_revoked_at FROM accounts WHERE id = 'acc'`).Scan(&accStamp); err != nil {
			t.Fatal(err)
		}
		if accStamp == nil || accStamp.Before(clockBefore) {
			t.Fatalf("pass %d: the stamp of acc (NULL before) = %v, want the clock time (not before %s)", pass, accStamp, clockBefore.UTC().Format(time.RFC3339Nano))
		}
		if pass == 1 {
			accPass1 = *accStamp
		} else if !accStamp.After(accPass1) {
			t.Fatalf("pass 2: the stamp of acc = %s, want after the pass 1 stamp %s", accStamp.UTC().Format(time.RFC3339Nano), accPass1.UTC().Format(time.RFC3339Nano))
		}
		if n := count(t, pool, checkTokens, release); n != 0 {
			t.Fatalf("pass %d: live refresh rows since the release = %d, want 0", pass, n)
		}
		if n := count(t, pool, checkAccounts, release); n != 0 {
			t.Fatalf("pass %d: unstamped accounts since the release = %d, want 0", pass, n)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM refresh_tokens WHERE family_id IN ('famPre', 'famPre2') AND revoked_at IS NULL`); n != 2 {
		t.Fatal("families that the new build never touched must stay live")
	}
	if n := count(t, pool, `SELECT count(*) FROM accounts WHERE id = 'acc2' AND sessions_revoked_at IS NULL`); n != 1 {
		t.Fatal("an account with no family since the release must not be stamped")
	}
	if n := count(t, pool, `SELECT count(*) FROM accounts WHERE id IN ('acc', 'acc3') AND sessions_revoked_at > $1::timestamp AT TIME ZONE 'UTC'`, release); n != 2 {
		t.Fatal("acc and acc3 must carry a stamp after the release time")
	}
}
