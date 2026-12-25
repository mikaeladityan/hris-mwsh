package app

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountlink"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// These tests need two modules at once (auth with me, auth with activitylog). A module test may not import another
// module (archtest counts test imports), so they run here on the real handler of cmd/api.

const (
	linkTestPassword = "Password1!"
	linkRedeemPath   = "/api/auth/link/redeem"
	linkMePassword   = "/api/app/me/password"
	linkActivityPath = "/api/app/activity-logs"
)

var linkTestLifetimes = accountlink.Lifetimes{Activate: 7 * 24 * time.Hour, Reset: time.Hour}

// linkRequest sends one request through the handler with the BFF credential. token and ip may be empty.
func linkRequest(t *testing.T, h http.Handler, method, path, token, ip string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var raw []byte
	if body != nil {
		var err error
		if raw, err = json.Marshal(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("X-BFF-Secret", testSecret)
	if ip != "" {
		req.Header.Set("X-Client-IP", ip)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func linkSQL(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := dbtest.Pool(t).Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

func linkScan[T any](t *testing.T, sql string, args ...any) T {
	t.Helper()
	var v T
	if err := dbtest.Pool(t).QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		t.Fatalf("query %q: %v", sql, err)
	}
	return v
}

// linkBase empties the access data and seeds the division, position, and role that the tests use.
func linkBase(t *testing.T) {
	t.Helper()
	pool := dbtest.Pool(t)
	dbtest.ResetAccessData(t, pool)
	linkSQL(t, `TRUNCATE logging_activities RESTART IDENTITY`)
	linkSQL(t, `TRUNCATE notifications, auth_sessions`)
	rank := 10
	dbtest.SeedDivision(t, pool, "unit", "")
	dbtest.SeedPosition(t, pool, "staff", &rank, false)
	dbtest.SeedRole(t, pool, "staffrole", "unit", "staff", nil)
}

// linkFlaggedAccount seeds an ACTIVE account that waits for activation: the flag on, no activation time, and the test
// password standing for an old import password. It also makes a profile row.
func linkFlaggedAccount(t *testing.T, id string) string {
	t.Helper()
	pool := dbtest.Pool(t)
	dbtest.SeedAccount(t, pool, id, "ACTIVE", "staffrole")
	hash, err := auth.HashPassword(linkTestPassword)
	if err != nil {
		t.Fatal(err)
	}
	linkSQL(t, `UPDATE accounts SET password = $2, must_change_password = true, activated_at = NULL WHERE id = $1`, id, hash)
	linkSQL(t, `INSERT INTO users (id, account_id, first_name, updated_at) VALUES ($1, $2, $3, now())`, "u-"+id, id, "First "+id)
	return id + "@example.test"
}

func linkIssue(t *testing.T, account string) accountlink.Issued {
	t.Helper()
	got, err := accountlink.New().Issue(context.Background(), dbtest.Pool(t), accountlink.IssueInput{
		AccountID: account, IssuedByName: "HR Admin", Lifetimes: linkTestLifetimes,
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func linkLogin(t *testing.T, h http.Handler, email, ip string) string {
	t.Helper()
	rec := linkRequest(t, h, http.MethodPost, "/api/auth/login", "", ip, map[string]string{"identifier": email, "password": linkTestPassword})
	if rec.Code != http.StatusOK {
		t.Fatalf("login %s = %d: %s", email, rec.Code, rec.Body.String())
	}
	data, _ := bodyOf(t, rec)["data"].(map[string]any)
	token, _ := data["accessToken"].(string)
	if token == "" {
		t.Fatalf("login gave no access token: %s", rec.Body.String())
	}
	return token
}

// holdSessionLock opens a transaction that holds the account session lock of the account, and returns it with its backend
// pid. The cleanup rolls the transaction back, so a failed test never leaves the lock held (aabe-r1-r1-s1-F2).
func holdSessionLock(t *testing.T, account string) (holder pgx.Tx, pid int) {
	t.Helper()
	ctx := context.Background()
	holder, err := dbtest.Pool(t).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = holder.Rollback(ctx) }) // a second rollback after the test released the lock is a no-op
	if err := accountadmin.LockSessions(ctx, holder, account); err != nil {
		t.Fatal(err)
	}
	if err := holder.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	return holder, pid
}

// waitForLockWaiters polls until n other sessions of this database wait for the very advisory lock that the holder session
// holds, so a test knows that its requests really queue on the lock of its account and not on a lock of another test. It
// fails after 5 s (aabe-r1-r1-s1-F1).
func waitForLockWaiters(t *testing.T, holderPID, n int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for linkScan[int](t, `SELECT count(*)::int FROM pg_locks w
		WHERE w.locktype = 'advisory' AND NOT w.granted AND w.pid <> $1
		  AND w.database = (SELECT oid FROM pg_database WHERE datname = current_database())
		  AND EXISTS (SELECT 1 FROM pg_locks h WHERE h.pid = $1 AND h.granted AND h.locktype = 'advisory'
		              AND h.database = w.database AND h.classid = w.classid AND h.objid = w.objid AND h.objsubid = w.objsubid)`, holderPID) < n {
		if time.Now().After(deadline) {
			t.Fatalf("fewer than %d requests wait for the lock of the holder", n)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// AA-AC30: `/me/password` and the ACTIVATE redeem of the same account race with two different passwords. Both requests queue
// on the account session lock, then run one after the other. Exactly one wins. The loser answers 401 (the `/me/password`
// call, whose current password or token is now stale) or 404 (the redeem, whose link is voided or no longer matches the
// flag). Only the password of the winner works, and the link is never left live.
//
// How a broken implementation fails this test (read from the control flow):
//   - if the redeem skipped the account lock or the atomic mark, both could pass their checks and both answer 200, so the
//     "exactly one 200" assertion fails;
//   - if `/me/password` did not void the ACTIVATE link (me/profile.go), a `/me/password` win would leave the link
//     unvoided, so the assertion "voided with PASSWORD_SET" fails;
//   - if the redeem did not end the sessions, a redeem win would leave the session of the other call usable, so a stale
//     `/me/password` answers 200 and the "exactly one 200" assertion fails.
func TestAC30_MePasswordAndRedeemRaceHasOneWinner(t *testing.T) {
	h := testHandler(t, nil)
	linkBase(t)
	ctx := context.Background()
	// Both orders of arrival run on purpose (aabe-r1-r1-s1-F3). The first request queues on the held lock and the test
	// confirms its wait; only then the second request queues. The lock queue is first in, first out, so the first request
	// wins. The redeem-first order checks the redeem win path (used link, PASSWORD set by the link, stale /me/password
	// answers 401). The me-first order checks the /me/password win path (link voided with PASSWORD_SET, redeem answers 404).
	for i, first := range []string{"me", "redeem", "me", "redeem"} {
		id := "race" + string(rune('a'+i))
		email := linkFlaggedAccount(t, id)
		token := linkLogin(t, h, email, "198.51.100.1")
		link := linkIssue(t, id)
		mePassword, redeemPassword := "FromMe#Pass"+string(rune('1'+i)), "FromLink#Pass"+string(rune('1'+i))

		// Cleanups run last in, first out. The wait is registered first, so it runs after the holder rollback: the
		// requests end only when the lock is free, also on a failed test.
		var wg sync.WaitGroup
		t.Cleanup(wg.Wait)
		holder, pid := holdSessionLock(t, id)
		var meRec, redeemRec *httptest.ResponseRecorder
		send := map[string]func(){
			"me": func() {
				wg.Add(1)
				go func() {
					defer wg.Done()
					meRec = linkRequest(t, h, http.MethodPatch, linkMePassword, token, "198.51.100.2",
						map[string]string{"current_password": linkTestPassword, "new_password": mePassword})
				}()
			},
			"redeem": func() {
				wg.Add(1)
				go func() {
					defer wg.Done()
					redeemRec = linkRequest(t, h, http.MethodPost, linkRedeemPath, "", "198.51.100.3",
						map[string]string{"token": link.Token, "password": redeemPassword})
				}()
			},
		}
		second := "redeem"
		if first == "redeem" {
			second = "me"
		}
		send[first]()
		waitForLockWaiters(t, pid, 1)
		send[second]()
		waitForLockWaiters(t, pid, 2)
		if err := holder.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
		wg.Wait()

		switch first {
		case "me":
			if meRec.Code != 200 || redeemRec.Code != 404 {
				t.Fatalf("round %d (me first): /me/password = %d (%s), redeem = %d (%s); want 200 and 404",
					i, meRec.Code, meRec.Body.String(), redeemRec.Code, redeemRec.Body.String())
			}
			if got := linkScan[string](t, `SELECT void_reason FROM account_links WHERE id = $1`, link.ID); got != "PASSWORD_SET" {
				t.Fatalf("round %d: the /me/password win left the link with void_reason %q, want PASSWORD_SET", i, got)
			}
			assertPasswordOf(t, id, mePassword, redeemPassword)
		case "redeem":
			if redeemRec.Code != 200 || meRec.Code != 401 {
				t.Fatalf("round %d (redeem first): redeem = %d (%s), /me/password = %d (%s); want 200 and 401",
					i, redeemRec.Code, redeemRec.Body.String(), meRec.Code, meRec.Body.String())
			}
			if got := linkScan[*time.Time](t, `SELECT used_at FROM account_links WHERE id = $1`, link.ID); got == nil {
				t.Fatalf("round %d: the redeem won but the link is not marked used", i)
			}
			assertPasswordOf(t, id, redeemPassword, mePassword)
		}
		if n := linkScan[int](t, `SELECT count(*)::int FROM account_links WHERE account_id = $1 AND used_at IS NULL AND voided_at IS NULL`, id); n != 0 {
			t.Fatalf("round %d: %d live links remain", i, n)
		}
	}
}

func assertPasswordOf(t *testing.T, account, works, fails string) {
	t.Helper()
	hash := linkScan[string](t, `SELECT password FROM accounts WHERE id = $1`, account)
	if ok, err := auth.VerifyPassword(hash, works); err != nil || !ok {
		t.Fatalf("%s: the winner's password does not work (%v)", account, err)
	}
	if ok, err := auth.VerifyPassword(hash, fails); err != nil || ok {
		t.Fatalf("%s: the loser's password works (%v)", account, err)
	}
}

// AA-AC17: a User-menu account with no employee and the companies A and B. The redeem writes two audit rows with the same
// link id, one tagged A and one tagged B. The activity list answers results and `total` of 1 for a reader of A, 1 for a
// reader of B, and 2 for a reader of A and B.
//
// How a broken implementation fails (read from the control flow): if the redeem wrote one untagged row (`LogAsTx` with no
// companies, or companies read from the employee row, which this account lacks), the A and B readers would see 0 rows
// and the A+B reader 0 as well; if it wrote the rows outside the company tag for one company only, one reader would see 0.
// If the two rows did not carry the link id, the final description check fails.
func TestAC17_RedeemRowsOfAMultiCompanyAccountShowInTheActivityListPerReader(t *testing.T) {
	h := testHandler(t, nil)
	linkBase(t)
	pool := dbtest.Pool(t)
	// The ids are GUIDs: the companies stay in the package database, and later route tests check their id against the spec.
	const lkaID, lkbID = "00000000-0000-4000-8000-0000000000a1", "00000000-0000-4000-8000-0000000000b1"
	for _, c := range []string{lkaID, lkbID} {
		linkSQL(t, `INSERT INTO companies (id, code, legal_name, updated_at) VALUES ($1::text, 'LK' || upper(right($1::text, 4)), $1::text, now()) ON CONFLICT (id) DO NOTHING`, c)
	}
	rank := 20
	dbtest.SeedPosition(t, pool, "pos-reader", &rank, false)
	dbtest.SeedRole(t, pool, "r-reader", "unit", "pos-reader", []string{rbac.ActivityLogRead})
	readers := map[string][]string{"read-a": {lkaID}, "read-b": {lkbID}, "read-ab": {lkaID, lkbID}}
	for id, companies := range readers {
		dbtest.SeedAccount(t, pool, id, "ACTIVE", "r-reader")
		dbtest.SeedRefreshToken(t, pool, "rt-"+id, id, "fam-"+id, time.Hour, false)
		for _, c := range companies {
			linkSQL(t, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, id, c)
		}
	}
	tokens, err := auth.NewTokens(testKeyHex, 15*time.Minute, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	readerToken := func(id string) string {
		tok, err := tokens.EncryptAccess(auth.AccessClaims{
			Sub: id, Role: "r", Email: id + "@example.test", Fid: "fam-" + id, Perms: []string{rbac.ActivityLogRead},
		}, auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute)})
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}

	// The account of the User menu: no employee row, companies A and B.
	linkFlaggedAccount(t, "m1")
	linkSQL(t, `INSERT INTO account_companies (account_id, company_id) VALUES ('m1', $1), ('m1', $2)`, lkaID, lkbID)
	link := linkIssue(t, "m1")
	rec := linkRequest(t, h, http.MethodPost, linkRedeemPath, "", "198.51.100.9", map[string]string{"token": link.Token, "password": "BrandNew#Pw9"})
	if rec.Code != http.StatusOK {
		t.Fatalf("redeem = %d: %s", rec.Code, rec.Body.String())
	}

	for reader, want := range map[string]int{"read-a": 1, "read-b": 1, "read-ab": 2} {
		list := linkRequest(t, h, http.MethodGet, linkActivityPath, readerToken(reader), "198.51.100.10", nil)
		if list.Code != http.StatusOK {
			t.Fatalf("%s: list = %d: %s", reader, list.Code, list.Body.String())
		}
		data, _ := bodyOf(t, list)["data"].(map[string]any)
		items, _ := data["items"].([]any)
		if data["total"] != float64(want) || len(items) != want {
			t.Fatalf("%s: total = %v with %d items, want %d", reader, data["total"], len(items), want)
		}
		for _, it := range items {
			if desc, _ := it.(map[string]any)["description"].(string); !strings.Contains(desc, link.ID) {
				t.Fatalf("%s: description %q lacks the link id %s", reader, desc, link.ID)
			}
		}
	}
}
