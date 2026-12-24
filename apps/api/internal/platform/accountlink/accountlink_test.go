package accountlink_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountlink"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

var lifetimes = accountlink.Lifetimes{Activate: 7 * 24 * time.Hour, Reset: time.Hour}

// seed gives: "waiting" (flag on, nothing set: ACTIVATE), "active" (flag off: RESET), "suspended" (flag on, SUSPENDED),
// and the actor "hr".
func seed(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.Pool(t)
	dbtest.ResetAccessData(t, pool)
	rank := 10
	dbtest.SeedDivision(t, pool, "div", "")
	dbtest.SeedPosition(t, pool, "pos", &rank, false)
	dbtest.SeedRole(t, pool, "role", "div", "pos", []string{"a:read"})
	for _, id := range []string{"waiting", "active", "suspended", "hr", "waiting2", "active2"} {
		status := "ACTIVE"
		if id == "suspended" {
			status = "SUSPENDED"
		}
		dbtest.SeedAccount(t, pool, id, status, "role")
	}
	for _, id := range []string{"waiting", "waiting2", "suspended"} {
		// The CHECK needs the flag while activated_at is null; the trigger set activated_at at the insert.
		if _, err := pool.Exec(context.Background(),
			`UPDATE accounts SET must_change_password = true, activated_at = NULL WHERE id = $1`, id); err != nil {
			t.Fatal(err)
		}
	}
	return pool
}

// lockedTx runs fn in a transaction that holds the account session lock of accountID first, as every caller does (D14).
func lockedTx(t *testing.T, pool *pgxpool.Pool, accountID string, fn func(tx pgx.Tx) error) error {
	t.Helper()
	return db.InTx(context.Background(), pool, func(tx pgx.Tx) error {
		if err := accountadmin.LockSessions(context.Background(), tx, accountID); err != nil {
			return err
		}
		return fn(tx)
	})
}

func issue(t *testing.T, pool *pgxpool.Pool, links *accountlink.Links, accountID, replaceID string) (accountlink.Issued, error) {
	t.Helper()
	var out accountlink.Issued
	err := lockedTx(t, pool, accountID, func(tx pgx.Tx) (err error) {
		out, err = links.Issue(context.Background(), tx, accountlink.IssueInput{
			AccountID: accountID, ReplaceLinkID: replaceID, IssuedByAccountID: "hr", IssuedByName: "HR Admin", Lifetimes: lifetimes,
		})
		return err
	})
	return out, err
}

func mustIssue(t *testing.T, pool *pgxpool.Pool, links *accountlink.Links, accountID, replaceID string) accountlink.Issued {
	t.Helper()
	out, err := issue(t, pool, links, accountID, replaceID)
	if err != nil {
		t.Fatalf("issue for %s: %v", accountID, err)
	}
	return out
}

func redeem(t *testing.T, pool *pgxpool.Pool, links *accountlink.Links, accountID, token string) (accountlink.Redeemable, error) {
	t.Helper()
	var out accountlink.Redeemable
	err := lockedTx(t, pool, accountID, func(tx pgx.Tx) (err error) {
		out, err = links.Redeem(context.Background(), tx, token)
		return err
	})
	return out, err
}

type row struct {
	ID         string
	Purpose    string
	TokenHash  []byte
	CreatedAt  time.Time
	ExpiresAt  time.Time
	UsedAt     *time.Time
	VoidedAt   *time.Time
	VoidReason *string
	IssuerID   *string
	IssuerName string
}

func rowsOf(t *testing.T, pool *pgxpool.Pool, accountID string) []row {
	t.Helper()
	rs, err := pool.Query(context.Background(), `SELECT id, purpose, token_hash, created_at, expires_at, used_at, voided_at, void_reason,
		issued_by_account_id, issued_by_name FROM account_links WHERE account_id = $1 ORDER BY created_at, id`, accountID)
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	var out []row
	for rs.Next() {
		var r row
		if err := rs.Scan(&r.ID, &r.Purpose, &r.TokenHash, &r.CreatedAt, &r.ExpiresAt, &r.UsedAt, &r.VoidedAt, &r.VoidReason, &r.IssuerID, &r.IssuerName); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	if err := rs.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func rowByID(t *testing.T, pool *pgxpool.Pool, accountID, id string) row {
	t.Helper()
	for _, r := range rowsOf(t, pool, accountID) {
		if r.ID == id {
			return r
		}
	}
	t.Fatalf("no row %s for %s", id, accountID)
	return row{}
}

func liveCount(t *testing.T, pool *pgxpool.Pool, accountID string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM account_links WHERE account_id = $1 AND used_at IS NULL AND voided_at IS NULL`, accountID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// AA-AC2: the token is 43 characters, and the table holds only the SHA-256 of its raw bytes.
func TestIssueStoresOnlyTheHashOfA43CharacterToken(t *testing.T) {
	pool := seed(t)
	got := mustIssue(t, pool, accountlink.New(), "waiting", "")
	if len(got.Token) != 43 {
		t.Fatalf("token length = %d, want 43", len(got.Token))
	}
	rows := rowsOf(t, pool, "waiting")
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	raw, err := base64.RawURLEncoding.DecodeString(got.Token)
	if err != nil {
		t.Fatal(err)
	}
	want := sha256.Sum256(raw)
	if string(rows[0].TokenHash) != string(want[:]) {
		t.Fatalf("stored hash = %x, want %x", rows[0].TokenHash, want)
	}
	var leaks int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM account_links l WHERE l::text LIKE '%' || $1 || '%'`, got.Token).Scan(&leaks); err != nil || leaks != 0 {
		t.Fatalf("a row holds the plain token (%d rows, %v)", leaks, err)
	}
	if rows[0].IssuerName != "HR Admin" || rows[0].IssuerID == nil || *rows[0].IssuerID != "hr" || rows[0].ID != got.ID {
		t.Fatalf("row = %+v, want the issuer snapshot and the id of the answer", rows[0])
	}
}

// AA-AC3, AA-AC25: the purpose follows the flag at issue time, and the lifetime is fixed on the row.
func TestIssuePurposeFollowsTheFlagAndFixesTheLifetime(t *testing.T) {
	pool := seed(t)
	links := accountlink.New()

	a := mustIssue(t, pool, links, "waiting", "")
	if a.Purpose != accountlink.PurposeActivate {
		t.Fatalf("flagged account purpose = %s, want ACTIVATE", a.Purpose)
	}
	if got := a.ExpiresAt.Sub(a.CreatedAt); got != 7*24*time.Hour {
		t.Fatalf("ACTIVATE lifetime = %v, want 7 days", got)
	}

	r := mustIssue(t, pool, links, "active", "")
	if r.Purpose != accountlink.PurposeReset {
		t.Fatalf("unflagged account purpose = %s, want RESET", r.Purpose)
	}
	if got := r.ExpiresAt.Sub(r.CreatedAt); got != time.Hour {
		t.Fatalf("RESET lifetime = %v, want 1 hour", got)
	}
	if stored := rowByID(t, pool, "active", r.ID); stored.Purpose != "RESET" || !stored.ExpiresAt.Equal(r.ExpiresAt) {
		t.Fatalf("stored row = %+v, want RESET with the answered expiry", stored)
	}
}

func TestIssueForAnUnknownAccountIsNotFound(t *testing.T) {
	pool := seed(t)
	_, err := issue(t, pool, accountlink.New(), "nobody", "")
	if !errors.Is(err, accountlink.ErrAccountNotFound) {
		t.Fatalf("err = %v, want ErrAccountNotFound", err)
	}
}

// AA-AC36: an expired unused row is no live link. The issue voids it (REPLACED) and succeeds with no replace id.
func TestIssueVoidsAnExpiredUnusedRowWithoutAnId(t *testing.T) {
	pool := seed(t)
	old := mustIssue(t, pool, accountlink.NewWithFixedClock(time.Now().Add(-10*24*time.Hour)), "waiting", "")

	got := mustIssue(t, pool, accountlink.New(), "waiting", "")

	expired := rowByID(t, pool, "waiting", old.ID)
	if expired.VoidedAt == nil || expired.VoidReason == nil || *expired.VoidReason != "REPLACED" || expired.UsedAt != nil {
		t.Fatalf("expired row = %+v, want voided REPLACED and unused", expired)
	}
	if liveCount(t, pool, "waiting") != 1 || rowByID(t, pool, "waiting", got.ID).VoidedAt != nil {
		t.Fatal("the new link is not the one live row")
	}
}

// expireBeforeLiveRead is a transaction that lets a live link pass its expiry between the first void and the live read
// of Issue: it moves expires_at into the past just before the GetLiveLink statement. That is the real race of a link that
// expires while the issue runs, made deterministic.
type expireBeforeLiveRead struct {
	pgx.Tx
	t *testing.T
}

func (x expireBeforeLiveRead) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if strings.Contains(sql, "SELECT id, purpose, expires_at") {
		if _, err := x.Tx.Exec(ctx, `UPDATE account_links SET expires_at = clock_timestamp() - interval '1 second',
			created_at = created_at - interval '2 hours' WHERE used_at IS NULL AND voided_at IS NULL`); err != nil {
			x.t.Fatal(err)
		}
	}
	return x.Tx.QueryRow(ctx, sql, args...)
}

// AA-AC36 (aabe-r1-r1-s24-F1): a link that expires between the first void and the live read of Issue is no live link
// and must not block the insert. The issue voids it (REPLACED) and succeeds; it must not answer LINK_ALREADY_LIVE.
func TestIssueVoidsALinkThatExpiresBetweenTheVoidAndTheLiveRead(t *testing.T) {
	pool := seed(t)
	old := mustIssue(t, pool, accountlink.New(), "waiting", "")

	var got accountlink.Issued
	err := lockedTx(t, pool, "waiting", func(tx pgx.Tx) (err error) {
		got, err = accountlink.New().Issue(context.Background(), expireBeforeLiveRead{Tx: tx, t: t}, accountlink.IssueInput{
			AccountID: "waiting", IssuedByAccountID: "hr", IssuedByName: "HR Admin", Lifetimes: lifetimes,
		})
		return err
	})
	if err != nil {
		t.Fatalf("issue = %v, want success: the expired row is no live link", err)
	}
	expired := rowByID(t, pool, "waiting", old.ID)
	if expired.VoidedAt == nil || expired.VoidReason == nil || *expired.VoidReason != "REPLACED" || expired.UsedAt != nil {
		t.Fatalf("expired row = %+v, want voided REPLACED and unused", expired)
	}
	if liveCount(t, pool, "waiting") != 1 || rowByID(t, pool, "waiting", got.ID).VoidedAt != nil {
		t.Fatal("the new link is not the one live row")
	}
}

// AA-AC36, AA-AC39: the replace id is the id the caller saw. A live link and no id: LINK_ALREADY_LIVE. Another id, or an id
// of a link that is no longer live: LINK_CHANGED. The right id voids the old link and makes a new one.
func TestIssueReplaceLinkID(t *testing.T) {
	pool := seed(t)
	links := accountlink.New()
	l1 := mustIssue(t, pool, links, "waiting", "")

	_, err := issue(t, pool, links, "waiting", "")
	wantApp(t, err, 409, accountlink.CodeLinkAlreadyLive)
	_, err = issue(t, pool, links, "waiting", "not-the-live-id")
	wantApp(t, err, 409, accountlink.CodeLinkChanged)
	if rows := rowsOf(t, pool, "waiting"); len(rows) != 1 || rows[0].VoidedAt != nil {
		t.Fatalf("a refused issue changed the rows: %+v", rows)
	}

	l2 := mustIssue(t, pool, links, "waiting", l1.ID)
	if r := rowByID(t, pool, "waiting", l1.ID); r.VoidedAt == nil || *r.VoidReason != "REPLACED" {
		t.Fatalf("L1 = %+v, want voided REPLACED", r)
	}

	// HR A retries with the id of L1 after HR B made L2: LINK_CHANGED, and L2 stays live.
	_, err = issue(t, pool, links, "waiting", l1.ID)
	wantApp(t, err, 409, accountlink.CodeLinkChanged)
	if r := rowByID(t, pool, "waiting", l2.ID); r.VoidedAt != nil || r.UsedAt != nil {
		t.Fatalf("L2 = %+v, want live", r)
	}
	// A replace id with no live link at all is also LINK_CHANGED.
	_, err = issue(t, pool, accountlink.New(), "active", "some-id")
	wantApp(t, err, 409, accountlink.CodeLinkChanged)
}

// AA-AC39: the void names the link the caller confirmed.
func TestVoid(t *testing.T) {
	pool := seed(t)
	links := accountlink.New()
	void := func(accountID, linkID string) error {
		return lockedTx(t, pool, accountID, func(tx pgx.Tx) error { return links.Void(context.Background(), tx, accountID, linkID) })
	}

	// No link ever: LINK_NOT_LIVE.
	wantApp(t, void("waiting", "x"), 409, accountlink.CodeLinkNotLive)

	l1 := mustIssue(t, pool, links, "waiting", "")
	l2 := mustIssue(t, pool, links, "waiting", l1.ID)
	// L1 is voided and L2 is live: the id of L1 gives LINK_CHANGED, and L2 stays live.
	wantApp(t, void("waiting", l1.ID), 409, accountlink.CodeLinkChanged)
	if r := rowByID(t, pool, "waiting", l2.ID); r.VoidedAt != nil {
		t.Fatal("L2 was voided by a void that named L1")
	}
	if err := void("waiting", l2.ID); err != nil {
		t.Fatal(err)
	}
	if r := rowByID(t, pool, "waiting", l2.ID); r.VoidedAt == nil || *r.VoidReason != "CANCELLED" {
		t.Fatalf("L2 = %+v, want voided CANCELLED", r)
	}
	// Void again: nothing is live.
	wantApp(t, void("waiting", l2.ID), 409, accountlink.CodeLinkNotLive)

	// An expired link is not live: LINK_NOT_LIVE, and the row stays unvoided ("expired" in the state read).
	old := mustIssue(t, pool, accountlink.NewWithFixedClock(time.Now().Add(-10*24*time.Hour)), "waiting2", "")
	wantApp(t, void("waiting2", old.ID), 409, accountlink.CodeLinkNotLive)
	if r := rowByID(t, pool, "waiting2", old.ID); r.VoidedAt != nil {
		t.Fatal("the void changed an expired row")
	}
}

// AA-AC9 shape: 20 issues of one account at once, each under the account lock, give one live link. The others get LINK_ALREADY_LIVE.
func TestTwentyConcurrentIssuesLeaveOneLiveLink(t *testing.T) {
	pool := seed(t)
	links := accountlink.New()
	const n = 20
	var (
		wg        sync.WaitGroup
		mu        sync.Mutex
		succeeded int
		failures  []error
	)
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := issue(t, pool, links, "waiting", "")
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				succeeded++
			} else {
				failures = append(failures, err)
			}
		}()
	}
	wg.Wait()
	if succeeded != 1 {
		t.Fatalf("succeeded = %d, want 1 (failures: %v)", succeeded, failures)
	}
	for _, err := range failures {
		wantApp(t, err, 409, accountlink.CodeLinkAlreadyLive)
	}
	if got := liveCount(t, pool, "waiting"); got != 1 {
		t.Fatalf("live rows = %d, want 1", got)
	}
}

// AA-AC7: the expiry is exclusive. With a fixed clock, a link redeems at `expires_at - 1 ms` and is refused exactly at
// `expires_at`. Each purpose has two independent cases (a fresh account and a fresh link each), so one case cannot hide the other.
func TestRedeemExpiryIsExclusive(t *testing.T) {
	for _, tc := range []struct {
		purpose  accountlink.Purpose
		accounts [2]string // one account for the success case, one for the refusal case
	}{
		{accountlink.PurposeActivate, [2]string{"waiting", "waiting2"}},
		{accountlink.PurposeReset, [2]string{"active", "active2"}},
	} {
		t.Run(string(tc.purpose), func(t *testing.T) {
			pool := seed(t)
			issued := [2]accountlink.Issued{}
			for i, id := range tc.accounts {
				issued[i] = mustIssue(t, pool, accountlink.NewWithFixedClock(time.Now().Add(-time.Minute).Truncate(time.Millisecond)), id, "")
				if issued[i].Purpose != tc.purpose {
					t.Fatalf("%s: purpose = %s, want %s", id, issued[i].Purpose, tc.purpose)
				}
			}

			justBefore := accountlink.NewWithFixedClock(issued[0].ExpiresAt.Add(-time.Millisecond))
			if _, err := justBefore.Peek(context.Background(), pool, issued[0].Token); err != nil {
				t.Fatalf("peek at expires_at - 1 ms: %v", err)
			}
			got, err := redeem(t, pool, justBefore, tc.accounts[0], issued[0].Token)
			if err != nil {
				t.Fatalf("redeem at expires_at - 1 ms: %v", err)
			}
			if got.ID != issued[0].ID || got.AccountID != tc.accounts[0] || got.Purpose != tc.purpose {
				t.Fatalf("redeemed = %+v, want link %s of %s (%s)", got, issued[0].ID, tc.accounts[0], tc.purpose)
			}
			if r := rowByID(t, pool, tc.accounts[0], issued[0].ID); r.UsedAt == nil || !r.UsedAt.Equal(issued[0].ExpiresAt.Add(-time.Millisecond)) {
				t.Fatalf("used_at = %v, want the clock of the statement", r.UsedAt)
			}

			atExpiry := accountlink.NewWithFixedClock(issued[1].ExpiresAt)
			if _, err := atExpiry.Peek(context.Background(), pool, issued[1].Token); !errors.Is(err, accountlink.ErrNotRedeemable) {
				t.Fatalf("peek at expires_at: err = %v, want ErrNotRedeemable", err)
			}
			if _, err := redeem(t, pool, atExpiry, tc.accounts[1], issued[1].Token); !errors.Is(err, accountlink.ErrNotRedeemable) {
				t.Fatalf("redeem at expires_at: err = %v, want ErrNotRedeemable", err)
			}
			if r := rowByID(t, pool, tc.accounts[1], issued[1].ID); r.UsedAt != nil {
				t.Fatal("the refused redeem marked the link used")
			}
		})
	}
}

// AA-AC34: a redeem that waits for the account lock past `expires_at` is refused. The decision time is read after the lock
// wait, so the start of the transaction (before `expires_at`) does not count.
func TestRedeemWaitingForTheLockPastExpiryIsRefused(t *testing.T) {
	pool := seed(t)
	ctx := context.Background()
	short := accountlink.Lifetimes{Activate: 1500 * time.Millisecond, Reset: time.Hour}
	var issued accountlink.Issued
	if err := lockedTx(t, pool, "waiting", func(tx pgx.Tx) (err error) {
		issued, err = accountlink.New().Issue(ctx, tx, accountlink.IssueInput{AccountID: "waiting", IssuedByName: "HR Admin", Lifetimes: short})
		return err
	}); err != nil {
		t.Fatal(err)
	}

	holder, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := accountadmin.LockSessions(ctx, holder, "waiting"); err != nil {
		t.Fatal(err)
	}

	started := make(chan struct{})
	result := make(chan error, 1)
	go func() {
		result <- db.InTx(ctx, pool, func(tx pgx.Tx) error {
			close(started) // the transaction has begun: its now() is before expires_at
			if err := accountadmin.LockSessions(ctx, tx, "waiting"); err != nil {
				return err
			}
			_, err := accountlink.New().Redeem(ctx, tx, issued.Token)
			return err
		})
	}()
	<-started
	time.Sleep(time.Until(issued.ExpiresAt) + 500*time.Millisecond)
	if err := holder.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-result; !errors.Is(err, accountlink.ErrNotRedeemable) {
		t.Fatalf("redeem after the wait: err = %v, want ErrNotRedeemable", err)
	}
	if r := rowByID(t, pool, "waiting", issued.ID); r.UsedAt != nil {
		t.Fatal("used_at is set after a wait past the expiry")
	}
}

// Every dead token gets the one answer ErrNotRedeemable: unknown, malformed, used, voided, a suspended account, a purpose
// that no longer matches the flag.
func TestRedeemDeadTokens(t *testing.T) {
	pool := seed(t)
	links := accountlink.New()
	ctx := context.Background()

	unknown, _, err := accountlink.NewToken()
	if err != nil {
		t.Fatal(err)
	}
	for name, token := range map[string]string{"unknown": unknown, "malformed": "short", "empty": ""} {
		if _, err := redeem(t, pool, links, "waiting", token); !errors.Is(err, accountlink.ErrNotRedeemable) {
			t.Errorf("%s: err = %v, want ErrNotRedeemable", name, err)
		}
		if _, err := links.Peek(ctx, pool, token); !errors.Is(err, accountlink.ErrNotRedeemable) {
			t.Errorf("%s peek: err = %v, want ErrNotRedeemable", name, err)
		}
	}

	// Used: the first redeem wins, the second is dead.
	used := mustIssue(t, pool, links, "waiting", "")
	if _, err := redeem(t, pool, links, "waiting", used.Token); err != nil {
		t.Fatal(err)
	}
	if _, err := redeem(t, pool, links, "waiting", used.Token); !errors.Is(err, accountlink.ErrNotRedeemable) {
		t.Errorf("used: err = %v, want ErrNotRedeemable", err)
	}

	// Voided.
	voided := mustIssue(t, pool, links, "waiting2", "")
	if err := lockedTx(t, pool, "waiting2", func(tx pgx.Tx) error { return links.Void(ctx, tx, "waiting2", voided.ID) }); err != nil {
		t.Fatal(err)
	}
	if _, err := redeem(t, pool, links, "waiting2", voided.Token); !errors.Is(err, accountlink.ErrNotRedeemable) {
		t.Errorf("voided: err = %v, want ErrNotRedeemable", err)
	}

	// Suspended account: the link exists and stays unused.
	susp := mustIssue(t, pool, links, "suspended", "")
	if _, err := links.Peek(ctx, pool, susp.Token); !errors.Is(err, accountlink.ErrNotRedeemable) {
		t.Errorf("suspended peek: err = %v, want ErrNotRedeemable", err)
	}
	if _, err := redeem(t, pool, links, "suspended", susp.Token); !errors.Is(err, accountlink.ErrNotRedeemable) {
		t.Errorf("suspended: err = %v, want ErrNotRedeemable", err)
	}
	if r := rowByID(t, pool, "suspended", susp.ID); r.UsedAt != nil {
		t.Error("a suspended account's link was marked used")
	}
	// After the account is enabled again, the same link works (it is not expired).
	if _, err := pool.Exec(ctx, `UPDATE accounts SET status = 'ACTIVE' WHERE id = 'suspended'`); err != nil {
		t.Fatal(err)
	}
	if _, err := redeem(t, pool, links, "suspended", susp.Token); err != nil {
		t.Errorf("after enabling: %v", err)
	}

	// Purpose no longer matches the flag: an ACTIVATE link of an account that is no longer flagged, and a RESET link of an
	// account that is flagged again.
	activate := mustIssue(t, pool, links, "waiting2", "")
	if _, err := pool.Exec(ctx, `UPDATE accounts SET must_change_password = false WHERE id = 'waiting2'`); err != nil {
		t.Fatal(err)
	}
	if _, err := redeem(t, pool, links, "waiting2", activate.Token); !errors.Is(err, accountlink.ErrNotRedeemable) {
		t.Errorf("ACTIVATE after the flag cleared: err = %v, want ErrNotRedeemable", err)
	}
	reset := mustIssue(t, pool, links, "active", "")
	if _, err := pool.Exec(ctx, `UPDATE accounts SET must_change_password = true, activated_at = NULL WHERE id = 'active'`); err != nil {
		t.Fatal(err)
	}
	if _, err := links.Peek(ctx, pool, reset.Token); !errors.Is(err, accountlink.ErrNotRedeemable) {
		t.Errorf("RESET with the flag on, peek: err = %v, want ErrNotRedeemable", err)
	}
	if _, err := redeem(t, pool, links, "active", reset.Token); !errors.Is(err, accountlink.ErrNotRedeemable) {
		t.Errorf("RESET with the flag on: err = %v, want ErrNotRedeemable", err)
	}
}

// The system void (PASSWORD_SET, ACCOUNT_ENDED): only the live row, of the purpose asked, and never an expired row.
func TestVoidLive(t *testing.T) {
	pool := seed(t)
	links := accountlink.New()
	ctx := context.Background()
	voidLive := func(accountID string, reason accountlink.VoidReason, purpose accountlink.Purpose) int64 {
		var n int64
		if err := lockedTx(t, pool, accountID, func(tx pgx.Tx) (err error) {
			n, err = links.VoidLive(ctx, tx, accountID, reason, purpose)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return n
	}

	if n := voidLive("waiting", accountlink.VoidPasswordSet, accountlink.PurposeActivate); n != 0 {
		t.Fatalf("void with no link = %d, want 0", n)
	}
	act := mustIssue(t, pool, links, "waiting", "")
	if n := voidLive("waiting", accountlink.VoidPasswordSet, accountlink.PurposeReset); n != 0 {
		t.Fatalf("void of the other purpose = %d, want 0", n)
	}
	if n := voidLive("waiting", accountlink.VoidPasswordSet, accountlink.PurposeActivate); n != 1 {
		t.Fatalf("void ACTIVATE = %d, want 1", n)
	}
	if r := rowByID(t, pool, "waiting", act.ID); r.VoidReason == nil || *r.VoidReason != "PASSWORD_SET" {
		t.Fatalf("row = %+v, want PASSWORD_SET", r)
	}
	// Any purpose.
	reset := mustIssue(t, pool, links, "active", "")
	if n := voidLive("active", accountlink.VoidAccountEnded, ""); n != 1 {
		t.Fatalf("void any purpose = %d, want 1", n)
	}
	if r := rowByID(t, pool, "active", reset.ID); *r.VoidReason != "ACCOUNT_ENDED" {
		t.Fatalf("row = %+v, want ACCOUNT_ENDED", r)
	}
	// An expired row stays as it is.
	old := mustIssue(t, pool, accountlink.NewWithFixedClock(time.Now().Add(-10*24*time.Hour)), "waiting2", "")
	if n := voidLive("waiting2", accountlink.VoidAccountEnded, ""); n != 0 {
		t.Fatalf("void of an expired row = %d, want 0", n)
	}
	if r := rowByID(t, pool, "waiting2", old.ID); r.VoidedAt != nil {
		t.Fatal("an expired row was voided")
	}
}

// AA-BR18: the state read follows the latest row of the account.
func TestReadState(t *testing.T) {
	pool := seed(t)
	links := accountlink.New()
	ctx := context.Background()
	state := func(accountID string) accountlink.LinkState {
		got, err := accountlink.ReadState(ctx, pool, accountID)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	if got := state("waiting"); got.State != accountlink.StateNone || got.LinkID != "" {
		t.Fatalf("no row: %+v, want NONE", got)
	}
	live := mustIssue(t, pool, links, "waiting", "")
	got := state("waiting")
	if got.State != accountlink.StateLive || got.LinkID != live.ID || got.Purpose != accountlink.PurposeActivate || !got.ExpiresAt.Equal(live.ExpiresAt) {
		t.Fatalf("live: %+v, want LIVE with the id, purpose, and expiry", got)
	}
	if err := lockedTx(t, pool, "waiting", func(tx pgx.Tx) error { return links.Void(ctx, tx, "waiting", live.ID) }); err != nil {
		t.Fatal(err)
	}
	if got := state("waiting"); got.State != accountlink.StateNone {
		t.Fatalf("voided latest: %+v, want NONE", got)
	}

	old := mustIssue(t, pool, accountlink.NewWithFixedClock(time.Now().Add(-10*24*time.Hour)), "waiting2", "")
	got = state("waiting2")
	if got.State != accountlink.StateExpired || got.LinkID != "" || got.Purpose != accountlink.PurposeActivate || !got.ExpiresAt.Equal(old.ExpiresAt) {
		t.Fatalf("expired: %+v, want EXPIRED with no id", got)
	}

	used := mustIssue(t, pool, links, "active", "")
	if _, err := redeem(t, pool, links, "active", used.Token); err != nil {
		t.Fatal(err)
	}
	if got := state("active"); got.State != accountlink.StateNone {
		t.Fatalf("used latest: %+v, want NONE", got)
	}
}
