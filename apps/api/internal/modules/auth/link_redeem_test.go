package auth_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountlink"
	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
)

const (
	redeemPath = "/api/auth/link/redeem"
	newPass    = "BrandNew#Pw9"
)

var linkLifetimes = accountlink.Lifetimes{Activate: 7 * 24 * time.Hour, Reset: time.Hour}

// waiting seeds an account that waits for activation: flag on, no activation time, the unusable test password hash
// standing for an import password. status is ACTIVE, PENDING, or SUSPENDED.
func (e *env) waiting(id, status string) string {
	e.t.Helper()
	email := e.accountWithStatus(id, status)
	mustExec(e.t, e.pool, `UPDATE accounts SET must_change_password = true, activated_at = NULL WHERE id = $1`, id)
	if status == "ACTIVE" {
		mustExec(e.t, e.pool, `UPDATE accounts SET default_password_since = now() - interval '1 day' WHERE id = $1`, id)
	}
	return email
}

func (e *env) accountWithStatus(id, status string) string {
	e.t.Helper()
	dbtest.SeedAccount(e.t, e.pool, id, status, "staffrole")
	mustExec(e.t, e.pool, `UPDATE accounts SET password = $2 WHERE id = $1`, id, passwordHash(e.t))
	mustExec(e.t, e.pool, `INSERT INTO users (id, account_id, first_name, updated_at) VALUES ($1, $2, $3, now())`, "u-"+id, id, "First "+id)
	return id + "@example.test"
}

// issue makes a live link through the platform writer, as an issue route does.
func (e *env) issueLink(links *accountlink.Links, account string) accountlink.Issued {
	e.t.Helper()
	got, err := links.Issue(context.Background(), e.pool, accountlink.IssueInput{AccountID: account, IssuedByName: "HR Admin", Lifetimes: linkLifetimes})
	if err != nil {
		e.t.Fatal(err)
	}
	return got
}

// mount builds a second handler chain with a given account link writer and logger on the deps of the env.
func (e *env) mount(links *accountlink.Links, logger *slog.Logger) http.Handler {
	e.t.Helper()
	d := e.d
	if logger != nil {
		d.Logger = logger
	}
	mux := httpx.NewRouter()
	auth.RegisterWithLinks(mux, d, links)
	return dbtest.ValidateResponses(e.t, httpx.Base(httpx.Chain(mux, middleware.BFFCredential(testSecret), middleware.ClientIP())))
}

func (e *env) redeemOn(h http.Handler, token, pw, ip string) *httptest.ResponseRecorder {
	e.t.Helper()
	raw, err := json.Marshal(map[string]string{"token": token, "password": pw})
	if err != nil {
		e.t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, redeemPath, bytes.NewReader(raw))
	r.Header.Set("X-BFF-Secret", testSecret)
	r.Header.Set("X-Client-IP", ip)
	r.Header.Set("User-Agent", userAgent)
	r.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func (e *env) redeem(token, pw string) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.post(redeemPath, map[string]string{"token": token, "password": pw}, withIP("198.51.100.1"))
}

func (e *env) linkRow(id string) (usedAt, voidedAt *time.Time) {
	e.t.Helper()
	row := e.pool.QueryRow(context.Background(), `SELECT used_at, voided_at FROM account_links WHERE id = $1`, id)
	if err := row.Scan(&usedAt, &voidedAt); err != nil {
		e.t.Fatal(err)
	}
	return usedAt, voidedAt
}

func (e *env) liveSessions(account string) int {
	e.t.Helper()
	return scanOne[int](e.t, e.pool, `SELECT count(*)::int FROM auth_sessions WHERE account_id = $1 AND ended_at IS NULL`, account)
}

func (e *env) passwordWorks(account, plain string) bool {
	e.t.Helper()
	ok, err := platformauth.VerifyPassword(scanOne[string](e.t, e.pool, `SELECT password FROM accounts WHERE id = $1`, account), plain)
	if err != nil {
		e.t.Fatal(err)
	}
	return ok
}

func (e *env) loginStatus(email, pw string) int {
	e.t.Helper()
	return e.post("/api/auth/login", map[string]string{"email": email, "password": pw}, withIP("198.51.100.77")).Code
}

// bodyWithoutRequestID is the error body with the per-request id removed, so two answers compare by content.
func bodyWithoutRequestID(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	body := decode(t, rec)
	delete(body, "requestId")
	return body
}

func unknownToken(t *testing.T) string {
	t.Helper()
	token, _, err := accountlink.NewToken()
	if err != nil {
		t.Fatal(err)
	}
	return token
}

// AA-AC10: unknown, malformed-but-shaped, used, expired, voided, purpose-mismatch, and suspended links get one status, one
// code, and one body.
func TestRedeemDeadLinksAnswerOneUniform404(t *testing.T) {
	e := newEnv(t)
	links := accountlink.New()
	e.waiting("used", "ACTIVE")
	e.waiting("expired", "ACTIVE")
	e.waiting("voided", "ACTIVE")
	e.waiting("mismatch", "ACTIVE")
	e.waiting("suspended", "SUSPENDED")

	used := e.issueLink(links, "used")
	if rec := e.redeem(used.Token, newPass); rec.Code != 200 {
		t.Fatalf("first redeem: %d %s", rec.Code, rec.Body.String())
	}
	expired := e.issueLink(accountlink.NewWithFixedClock(time.Now().Add(-10*24*time.Hour)), "expired")
	voided := e.issueLink(links, "voided")
	if _, err := e.pool.Exec(context.Background(), `UPDATE account_links SET voided_at = now(), void_reason = 'CANCELLED' WHERE id = $1`, voided.ID); err != nil {
		t.Fatal(err)
	}
	mismatch := e.issueLink(links, "mismatch") // ACTIVATE
	mustExec(t, e.pool, `UPDATE accounts SET default_password_since = NULL WHERE id = 'mismatch'`)
	mustExec(t, e.pool, `UPDATE accounts SET must_change_password = false WHERE id = 'mismatch'`)
	suspended := e.issueLink(links, "suspended")

	var want map[string]any
	for name, token := range map[string]string{
		"unknown": unknownToken(t), "used": used.Token, "expired": expired.Token, "voided": voided.Token,
		"purpose mismatch": mismatch.Token, "suspended": suspended.Token,
	} {
		rec := e.redeem(token, newPass)
		wantError(t, rec, 404, "NotFoundError", "LINK_INVALID", "")
		body := bodyWithoutRequestID(t, rec)
		if want == nil {
			want = body
		} else if !equalMaps(want, body) {
			t.Fatalf("%s: body = %v, want the same as the others %v", name, body, want)
		}
	}
}

func equalMaps(a, b map[string]any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}

// AA-AC33, AA-AC40: a suspended account and a purpose mismatch answer 404 before the password policy, so a weak password
// shows no 422. The link stays unused. After the account is enabled, the same link works.
func TestRedeemAnswers404Before422(t *testing.T) {
	e := newEnv(t)
	links := accountlink.New()
	e.waiting("susp", "SUSPENDED")
	e.waiting("mism", "ACTIVE")
	susp := e.issueLink(links, "susp")
	mism := e.issueLink(links, "mism")
	mustExec(t, e.pool, `UPDATE accounts SET default_password_since = NULL, must_change_password = false WHERE id = 'mism'`)

	tooLong := strings.Repeat("Aa1!", 32) + "A" // 129 characters, one over the policy maximum of 128
	for name, token := range map[string]string{"suspended": susp.Token, "mismatch": mism.Token, "unknown": strings.Repeat("A", 43)} {
		t.Run(name, func(t *testing.T) {
			wantError(t, e.redeem(token, "weak"), 404, "NotFoundError", "LINK_INVALID", "")         // short password
			wantError(t, e.redeem(token, "alllowercase"), 404, "NotFoundError", "LINK_INVALID", "") // policy failure
			wantError(t, e.redeem(token, tooLong), 404, "NotFoundError", "LINK_INVALID", "")        // long password (s0-F1)
			wantError(t, e.redeem(token, newPass), 404, "NotFoundError", "LINK_INVALID", "")        // strong password (s0-F2)
		})
	}
	if used, _ := e.linkRow(susp.ID); used != nil {
		t.Fatal("a suspended account's link was marked used")
	}
	mustExec(t, e.pool, `UPDATE accounts SET status = 'ACTIVE' WHERE id = 'susp'`)
	if rec := e.redeem(susp.Token, newPass); rec.Code != 200 {
		t.Fatalf("after enabling: %d %s", rec.Code, rec.Body.String())
	}
}

// AA-AC12: a policy failure answers 422 and keeps the link; the same link then works with a good password.
func TestRedeemPolicyFailureKeepsTheLink(t *testing.T) {
	e := newEnv(t)
	e.waiting("w1", "ACTIVE")
	link := e.issueLink(accountlink.New(), "w1")
	hashBefore := scanOne[string](t, e.pool, `SELECT password FROM accounts WHERE id = 'w1'`)

	rec := e.redeem(link.Token, "alllowercase")
	wantError(t, rec, 422, "ValidationError", "VALIDATION_ERROR", "")
	if used, voided := e.linkRow(link.ID); used != nil || voided != nil {
		t.Fatal("the 422 changed the link")
	}
	// s0-F1: a 129-character password on a live link is a policy failure (422) after the link check, and keeps the link.
	wantError(t, e.redeem(link.Token, strings.Repeat("Aa1!", 32)+"A"), 422, "ValidationError", "VALIDATION_ERROR", "")
	if used, voided := e.linkRow(link.ID); used != nil || voided != nil {
		t.Fatal("the 422 for a long password changed the link")
	}
	// aabe-r1-r1-s3-F2: the stored hash is the same right after the 422, before any retry can hide a change.
	if got := scanOne[string](t, e.pool, `SELECT password FROM accounts WHERE id = 'w1'`); got != hashBefore {
		t.Fatal("the 422 changed the stored password hash")
	}
	if rec := e.redeem(link.Token, newPass); rec.Code != 200 {
		t.Fatalf("retry: %d %s", rec.Code, rec.Body.String())
	}
}

// AA-AC4, AA-AC25: ACTIVATE success. The flag and the period are cleared, activated_at is set, the new password logs in, and
// the answer holds no token and sets no cookie.
func TestRedeemActivateSetsThePasswordAndOpensNoSession(t *testing.T) {
	e := newEnv(t)
	email := e.waiting("w1", "ACTIVE")
	link := e.issueLink(accountlink.New(), "w1")
	if got := scanOne[*time.Time](t, e.pool, `SELECT default_password_since FROM accounts WHERE id = 'w1'`); got == nil {
		t.Fatal("precondition: the period must run before the redeem")
	}

	rec := e.redeem(link.Token, newPass)
	if rec.Code != 200 {
		t.Fatalf("redeem: %d %s", rec.Code, rec.Body.String())
	}
	data := dataOf(t, rec)
	if data["purpose"] != "ACTIVATE" || data["account_active"] != true || len(data) != 2 {
		t.Fatalf("data = %v, want exactly purpose ACTIVATE and account_active true", data)
	}
	if len(rec.Result().Cookies()) != 0 || rec.Header().Get("Set-Cookie") != "" {
		t.Fatal("the redeem set a cookie")
	}
	if strings.Contains(rec.Body.String(), link.Token) || strings.Contains(rec.Body.String(), "accessToken") {
		t.Fatalf("the answer holds a token: %s", rec.Body.String())
	}
	if scanOne[bool](t, e.pool, `SELECT must_change_password FROM accounts WHERE id = 'w1'`) {
		t.Fatal("the flag is still on")
	}
	if got := scanOne[*time.Time](t, e.pool, `SELECT default_password_since FROM accounts WHERE id = 'w1'`); got != nil {
		t.Fatal("the password period is not cleared")
	}
	if got := scanOne[*time.Time](t, e.pool, `SELECT activated_at FROM accounts WHERE id = 'w1'`); got == nil {
		t.Fatal("activated_at is not set")
	}
	if used, _ := e.linkRow(link.ID); used == nil {
		t.Fatal("the link is not marked used")
	}
	if e.loginStatus(email, newPass) != 200 {
		t.Fatal("login with the new password fails")
	}
}

// AA-AC5: a PENDING account stays PENDING; the answer says the account is not active yet.
func TestRedeemKeepsAPendingAccountPending(t *testing.T) {
	e := newEnv(t)
	e.waiting("p1", "PENDING")
	link := e.issueLink(accountlink.New(), "p1")

	rec := e.redeem(link.Token, newPass)
	if rec.Code != 200 {
		t.Fatalf("redeem: %d %s", rec.Code, rec.Body.String())
	}
	if data := dataOf(t, rec); data["account_active"] != false || data["purpose"] != "ACTIVATE" {
		t.Fatalf("data = %v, want account_active false", data)
	}
	if got := scanOne[string](t, e.pool, `SELECT status::text FROM accounts WHERE id = 'p1'`); got != "PENDING" {
		t.Fatalf("status = %s, want PENDING", got)
	}
}

// AA-AC25, AA-AC40: an old account holds an import password and two live sessions. Before the redeem the import password logs
// in. After the ACTIVATE redeem both sessions end with ADMIN_RESET, the import password gives 401, the new one logs in.
func TestRedeemActivateEndsTheSessionsOfAnOldAccount(t *testing.T) {
	e := newEnv(t)
	email := e.waiting("old", "ACTIVE")
	e.login(email, withIP("198.51.100.20"))
	e.login(email, withIP("198.51.100.21"))
	if n := e.liveSessions("old"); n != 2 {
		t.Fatalf("sessions before = %d, want 2 (the import password logs in)", n)
	}
	link := e.issueLink(accountlink.New(), "old")

	if rec := e.redeem(link.Token, newPass); rec.Code != 200 {
		t.Fatalf("redeem: %d %s", rec.Code, rec.Body.String())
	}
	if n := e.liveSessions("old"); n != 0 {
		t.Fatalf("live sessions after = %d, want 0", n)
	}
	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM auth_sessions WHERE account_id = 'old' AND end_reason = 'ADMIN_RESET'`); n != 2 {
		t.Fatalf("sessions ended with ADMIN_RESET = %d, want 2", n)
	}
	if n := countTokens(t, e.pool, `account_id = 'old' AND revoked_at IS NULL`); n != 0 {
		t.Fatalf("live refresh rows = %d, want 0", n)
	}
	if e.loginStatus(email, password) != 401 {
		t.Fatal("the import password still logs in")
	}
	if e.loginStatus(email, newPass) != 200 {
		t.Fatal("the new password does not log in")
	}
}

// AA-AC9: two redeems of one token at once: one wins and the other gets the uniform 404.
func TestRedeemRaceHasOneWinner(t *testing.T) {
	e := newEnv(t)
	e.waiting("w1", "ACTIVE")
	link := e.issueLink(accountlink.New(), "w1")

	var wg sync.WaitGroup
	passwords := []string{newPass + "a", newPass + "b"}
	recs := make([]*httptest.ResponseRecorder, 2)
	for i := range recs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			recs[i] = e.redeem(link.Token, passwords[i])
		}()
	}
	wg.Wait()
	winner := -1
	for i, rec := range recs {
		switch rec.Code {
		case 200:
			if winner != -1 {
				t.Fatalf("both redeems answered 200")
			}
			winner = i
		case 404:
			wantError(t, rec, 404, "NotFoundError", "LINK_INVALID", "") // aabe-r1-r1-s3-F1: the loser gets the uniform 404
		default:
			t.Fatalf("redeem %d = %d %s, want 200 or 404", i, rec.Code, rec.Body.String())
		}
	}
	if winner == -1 {
		t.Fatal("no redeem answered 200")
	}
	// Only the password of the winner is stored: the loser must not overwrite it.
	if !e.passwordWorks("w1", passwords[winner]) || e.passwordWorks("w1", passwords[1-winner]) {
		t.Fatalf("the stored password is not the one of the winner (redeem %d)", winner)
	}
}

// AA-AC7: the exclusive boundary at the route. With a fixed clock, a link redeems at expires_at - 1 ms and answers 404 at
// expires_at, for both purposes, each in its own account.
func TestRedeemExpiryBoundaryAtTheRoute(t *testing.T) {
	e := newEnv(t)
	live := accountlink.New()
	for _, id := range []string{"act1", "act2"} {
		e.waiting(id, "ACTIVE")
	}
	for _, id := range []string{"rst1", "rst2"} {
		e.accountWithStatus(id, "ACTIVE") // flag off: RESET
	}
	for _, tc := range []struct{ success, refusal string }{{"act1", "act2"}, {"rst1", "rst2"}} {
		ok := e.issueLink(live, tc.success)
		refused := e.issueLink(live, tc.refusal)

		before := e.mount(accountlink.NewWithFixedClock(ok.ExpiresAt.Add(-time.Millisecond)), nil)
		if rec := e.redeemOn(before, ok.Token, newPass, "198.51.100.30"); rec.Code != 200 {
			t.Fatalf("%s at expires_at - 1 ms: %d %s", tc.success, rec.Code, rec.Body.String())
		}
		at := e.mount(accountlink.NewWithFixedClock(refused.ExpiresAt), nil)
		wantError(t, e.redeemOn(at, refused.Token, newPass, "198.51.100.31"), 404, "NotFoundError", "LINK_INVALID", "")
		if used, _ := e.linkRow(refused.ID); used != nil {
			t.Fatalf("%s: the refused redeem marked the link used", tc.refusal)
		}
	}
}

// AA-AC34: a redeem that waits for the account lock past expires_at answers 404 and leaves the link unused.
func TestRedeemWaitingForTheLockPastExpiryAnswers404(t *testing.T) {
	e := newEnv(t)
	e.waiting("w1", "ACTIVE")
	short := accountlink.Lifetimes{Activate: 4 * time.Second, Reset: time.Hour}
	link, err := accountlink.New().Issue(context.Background(), e.pool, accountlink.IssueInput{AccountID: "w1", IssuedByName: "HR Admin", Lifetimes: short})
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	holder, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := accountadmin.LockSessions(ctx, holder, "w1"); err != nil {
		_ = holder.Rollback(ctx)
		t.Fatal(err)
	}
	var holderPID int
	if err := holder.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&holderPID); err != nil {
		_ = holder.Rollback(ctx)
		t.Fatal(err)
	}
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- e.redeem(link.Token, newPass) }()

	// aabe-r1-r1-s4-F4: wait until a session is blocked by the holder itself, not by any advisory waiter of the cluster.
	// The link must still be live when that wait is confirmed, so the 404 comes from the expiry during the wait.
	deadline := time.Now().Add(3 * time.Second)
	for scanOne[int](t, e.pool, `SELECT count(*)::int FROM pg_stat_activity WHERE $1 = ANY(pg_blocking_pids(pid))`, holderPID) == 0 {
		if time.Now().After(deadline) {
			_ = holder.Rollback(ctx)
			t.Fatal("the redeem did not reach the account lock before the link expired")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !time.Now().Before(link.ExpiresAt) {
		_ = holder.Rollback(ctx)
		t.Fatal("the link expired before the wait was confirmed: the test would not prove the wait")
	}
	time.Sleep(time.Until(link.ExpiresAt) + 400*time.Millisecond)
	if err := holder.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	wantError(t, <-done, 404, "NotFoundError", "LINK_INVALID", "")
	if used, _ := e.linkRow(link.ID); used != nil {
		t.Fatal("used_at is set after a wait past the expiry")
	}
}

// failNotifications makes every insert into notifications fail until the test ends or clear is called: the fault of AA-AC39.
func (e *env) failNotifications() (clear func()) {
	e.t.Helper()
	mustExec(e.t, e.pool, `CREATE OR REPLACE FUNCTION link_test_fail() RETURNS trigger AS $$ BEGIN RAISE EXCEPTION 'injected fault'; END; $$ LANGUAGE plpgsql`)
	mustExec(e.t, e.pool, `DROP TRIGGER IF EXISTS link_test_fail ON notifications`)
	mustExec(e.t, e.pool, `CREATE TRIGGER link_test_fail BEFORE INSERT ON notifications FOR EACH ROW EXECUTE FUNCTION link_test_fail()`)
	clear = func() { mustExec(e.t, e.pool, `DROP TRIGGER IF EXISTS link_test_fail ON notifications`) }
	e.t.Cleanup(clear)
	return clear
}

// AA-AC13, AA-AC14, AA-AC39: RESET. After the issue the old password works and both sessions are live. A redeem that fails at
// the notification insert rolls everything back, and the same link redeems after the fault clears. A successful redeem
// sets the new password, ends both sessions with ADMIN_RESET, and writes one notice.
func TestRedeemResetRollsBackAsOneAndThenSucceeds(t *testing.T) {
	e := newEnv(t)
	email := e.account("r1")
	e.login(email, withIP("198.51.100.40"))
	e.login(email, withIP("198.51.100.41"))
	link := e.issueLink(accountlink.New(), "r1")
	if link.Purpose != accountlink.PurposeReset {
		t.Fatalf("purpose = %s, want RESET", link.Purpose)
	}
	hashBefore := scanOne[string](t, e.pool, `SELECT password FROM accounts WHERE id = 'r1'`)
	activitiesBefore := scanOne[int](t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE activity = 'UPDATE'`)
	noticesBefore := scanOne[int](t, e.pool, `SELECT count(*)::int FROM notifications`)
	if !e.passwordWorks("r1", password) || e.liveSessions("r1") != 2 {
		t.Fatal("after the issue the old password and both sessions must be live")
	}

	clear := e.failNotifications()
	wantStatus500(t, e.redeem(link.Token, newPass))

	if got := scanOne[string](t, e.pool, `SELECT password FROM accounts WHERE id = 'r1'`); got != hashBefore {
		t.Fatal("the rolled-back redeem changed the password hash")
	}
	if e.liveSessions("r1") != 2 || countTokens(t, e.pool, `account_id = 'r1' AND revoked_at IS NULL`) != 2 {
		t.Fatal("the rolled-back redeem ended a session or revoked a refresh row")
	}
	if got := scanOne[int](t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE activity = 'UPDATE'`); got != activitiesBefore {
		t.Fatalf("audit rows = %d, want %d", got, activitiesBefore)
	}
	if got := scanOne[int](t, e.pool, `SELECT count(*)::int FROM notifications`); got != noticesBefore {
		t.Fatalf("notices = %d, want %d", got, noticesBefore)
	}
	if used, voided := e.linkRow(link.ID); used != nil || voided != nil {
		t.Fatal("the link changed after the rollback")
	}

	clear()
	rec := e.redeem(link.Token, newPass)
	if rec.Code != 200 {
		t.Fatalf("retry after the fault: %d %s", rec.Code, rec.Body.String())
	}
	if data := dataOf(t, rec); data["purpose"] != "RESET" || data["account_active"] != true {
		t.Fatalf("data = %v, want RESET and active", data)
	}
	if !e.passwordWorks("r1", newPass) || e.passwordWorks("r1", password) {
		t.Fatal("the new password must work and the old one must not")
	}
	if e.loginStatus(email, password) != 401 || e.loginStatus(email, newPass) != 200 {
		t.Fatal("login: the old password must give 401 and the new one 200")
	}
	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM auth_sessions WHERE account_id = 'r1' AND end_reason = 'ADMIN_RESET'`); n != 2 {
		t.Fatalf("sessions ended with ADMIN_RESET = %d, want 2", n)
	}
	if got := scanOne[int](t, e.pool, `SELECT count(*)::int FROM notifications`); got != noticesBefore+1 {
		t.Fatalf("notices = %d, want %d (one at the redeem)", got, noticesBefore+1)
	}
	if got := scanOne[int](t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE activity = 'UPDATE'`); got != activitiesBefore+1 {
		t.Fatalf("audit rows = %d, want %d", got, activitiesBefore+1)
	}
}

func wantStatus500(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != 500 {
		t.Fatalf("status = %d (%s), want 500", rec.Code, rec.Body.String())
	}
}

// An ACTIVATE redeem writes no notice (AA-BR11: the notice is for RESET only).
func TestRedeemActivateWritesNoNotice(t *testing.T) {
	e := newEnv(t)
	e.waiting("w1", "ACTIVE")
	link := e.issueLink(accountlink.New(), "w1")
	if rec := e.redeem(link.Token, newPass); rec.Code != 200 {
		t.Fatalf("redeem: %d %s", rec.Code, rec.Body.String())
	}
	if got := scanOne[int](t, e.pool, `SELECT count(*)::int FROM notifications`); got != 0 {
		t.Fatalf("notices = %d, want 0", got)
	}
}

// AA-AC17: a User-menu account with no employee and the companies A and B gets two audit rows for the redeem, one per
// company, with the same link id. This test checks the stored company tags with SQL. The view of a reader of A, of B, and
// of both, with the real activity list and its `total`, is the test TestAC17_RedeemRowsOfAMultiCompanyAccountShowInTheActivityListPerReader
// in apps/api/internal/app/account_link_test.go: a module test may not import the activitylog module (aabe-r1-r1-s4-F2).
func TestRedeemWritesOneAuditRowPerCompanyWithTheSameLinkID(t *testing.T) {
	e := newEnv(t)
	mustExec(t, e.pool, `DELETE FROM companies WHERE id IN ('LNKA', 'LNKB')`)
	mustExec(t, e.pool, `INSERT INTO companies (id, code, legal_name, updated_at) VALUES ('LNKA', 'LNKA', 'LNKA', now()), ('LNKB', 'LNKB', 'LNKB', now())`)
	t.Cleanup(func() { mustExec(t, e.pool, `DELETE FROM account_companies WHERE company_id IN ('LNKA', 'LNKB')`) })
	email := e.waiting("m1", "ACTIVE")
	mustExec(t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ('m1', 'LNKA'), ('m1', 'LNKB')`)
	link := e.issueLink(accountlink.New(), "m1")

	if rec := e.redeem(link.Token, newPass); rec.Code != 200 {
		t.Fatalf("redeem: %d %s", rec.Code, rec.Body.String())
	}
	count := func(where string, args ...any) int {
		return scanOne[int](t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE email = $1 AND description LIKE '%'||$2||'%' AND `+where,
			append([]any{email, link.ID}, args...)...)
	}
	if a, b, both := count(`company_id = 'LNKA'`), count(`company_id = 'LNKB'`), count(`company_id IN ('LNKA', 'LNKB')`); a != 1 || b != 1 || both != 2 {
		t.Fatalf("rows for reader A, B, A+B = %d, %d, %d; want 1, 1, 2", a, b, both)
	}
	if got := count(`true`); got != 2 {
		t.Fatalf("rows with the link id = %d, want 2", got)
	}
	// AA-AC17 (aabe-r1-r1-s2-F1): every row holds the link expiry; an account with no employee names no employee number.
	expires := link.ExpiresAt.UTC().Format("2006-01-02T15:04:05Z")
	if got := count(`description LIKE '%expires ' || $3 || '%' AND description NOT LIKE '%employee%'`, expires); got != 2 {
		t.Fatalf("rows with the expiry %s and no employee number = %d, want 2", expires, got)
	}
}

// AA-AC17 (aabe-r1-r1-s2-F1): the audit line of an account that an employee owns holds the employee number too.
func TestRedeemAuditLineHoldsTheLinkExpiryAndTheEmployeeNumber(t *testing.T) {
	e := newEnv(t)
	dbtest.TruncateCascade(t, e.pool, `TRUNCATE employees CASCADE`)
	mustExec(t, e.pool, `DELETE FROM companies WHERE code = 'AUTHEMP'`)
	email := e.waiting("emp1", "ACTIVE")
	company := scanOne[string](t, e.pool, `INSERT INTO companies (code, legal_name, updated_at) VALUES ('AUTHEMP', 'AUTHEMP', now()) RETURNING id`)
	t.Cleanup(func() {
		dbtest.TruncateCascade(t, e.pool, `TRUNCATE employees CASCADE`)
		mustExec(t, e.pool, `DELETE FROM account_companies WHERE company_id = $1`, company)
		mustExec(t, e.pool, `DELETE FROM companies WHERE id = $1`, company)
	})
	mustExec(t, e.pool, `INSERT INTO employees (employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ('EMP202601010077', $1, 'emp1', 'ACTIVE', 'Pegawai Tujuh', '2026-01-01', now())`, company)
	mustExec(t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ('emp1', $1)`, company)
	link := e.issueLink(accountlink.New(), "emp1")

	if rec := e.redeem(link.Token, newPass); rec.Code != 200 {
		t.Fatalf("redeem: %d %s", rec.Code, rec.Body.String())
	}
	line := scanOne[string](t, e.pool, `SELECT description FROM logging_activities WHERE email = $1 AND description LIKE '%'||$2||'%'`, email, link.ID)
	for _, want := range []string{link.ID, "expires " + link.ExpiresAt.UTC().Format("2006-01-02T15:04:05Z"), "employee EMP202601010077"} {
		if !strings.Contains(line, want) {
			// s1-F1: the attribute only. The line is not printed, because a failing line may hold a secret.
			t.Fatalf("the audit line lacks %q", want)
		}
	}
	if strings.Contains(line, link.Token) {
		t.Fatal("the audit line holds the link token")
	}
	if strings.Contains(line, newPass) {
		t.Fatal("the audit line holds the new password")
	}
}

// AA-AC11, AA-AC31: 20 redeems per client IP in 900 s pass; the 21st answers 429. With Redis down the route answers 503 and the
// link stays usable.
func TestRedeemLimiterAnswers429And503(t *testing.T) {
	e := newEnv(t)
	for i := 1; i <= 20; i++ {
		rec := e.redeemOn(e.h, unknownToken(t), newPass, "198.51.100.50")
		wantError(t, rec, 404, "NotFoundError", "LINK_INVALID", "")
	}
	wantError(t, e.redeemOn(e.h, unknownToken(t), newPass, "198.51.100.50"), 429, "TooManyRequestsError", "", "")
	wantError(t, e.redeemOn(e.h, unknownToken(t), newPass, "198.51.100.51"), 404, "NotFoundError", "LINK_INVALID", "")

	e.waiting("w1", "ACTIVE")
	link := e.issueLink(accountlink.New(), "w1")
	dead := e.d
	dead.Redis = dbtest.Redis(t, redisSlot) // the slot of this package; the client closes at once
	_ = dead.Redis.Close()
	mux := httpx.NewRouter()
	auth.RegisterWithLinks(mux, dead, accountlink.New())
	h := dbtest.ValidateResponses(t, httpx.Base(httpx.Chain(mux, middleware.BFFCredential(testSecret), middleware.ClientIP())))
	wantError(t, e.redeemOn(h, link.Token, newPass, "198.51.100.52"), 503, "ServiceUnavailableError", "SERVICE_UNAVAILABLE", "")
	if used, _ := e.linkRow(link.ID); used != nil {
		t.Fatal("the 503 marked the link used")
	}
	if rec := e.redeem(link.Token, newPass); rec.Code != 200 {
		t.Fatalf("after Redis is back: %d %s", rec.Code, rec.Body.String())
	}
}

// AA-AB15, AA-BR9: no token and no password in any log line, any activity line, or any notice, on the success path, the 404,
// the 422, and a 500.
func TestRedeemWritesNoTokenOrPasswordAnywhere(t *testing.T) {
	e := newEnv(t)
	var logs bytes.Buffer
	var mu sync.Mutex
	logger := slog.New(slog.NewJSONHandler(syncWriter{&mu, &logs}, &slog.HandlerOptions{Level: slog.LevelDebug}))
	prev := slog.Default()
	slog.SetDefault(logger)
	t.Cleanup(func() { slog.SetDefault(prev) })
	h := e.mount(accountlink.New(), logger)

	e.account("r1")
	e.waiting("w1", "ACTIVE")
	reset := e.issueLink(accountlink.New(), "r1")
	activate := e.issueLink(accountlink.New(), "w1")
	const secret = "Sup3r#SecretPw"

	// aabe-r1-r1-s4-F3: the unknown token joins the leak check, and each answer must be the status of its path.
	unknown := unknownToken(t)
	clear := func() {}
	for i, step := range []struct {
		label string
		want  int
		send  func() *httptest.ResponseRecorder
	}{
		{"unknown token", 404, func() *httptest.ResponseRecorder { return e.redeemOn(h, unknown, secret, "198.51.100.60") }},
		{"weak password", 422, func() *httptest.ResponseRecorder {
			return e.redeemOn(h, activate.Token, "alllowercase", "198.51.100.60")
		}},
		{"failed notice", 500, func() *httptest.ResponseRecorder {
			clear = e.failNotifications()
			return e.redeemOn(h, reset.Token, secret, "198.51.100.60")
		}},
		{"RESET", 200, func() *httptest.ResponseRecorder {
			clear()
			return e.redeemOn(h, reset.Token, secret, "198.51.100.60")
		}},
		{"ACTIVATE", 200, func() *httptest.ResponseRecorder { return e.redeemOn(h, activate.Token, secret, "198.51.100.60") }},
	} {
		if rec := step.send(); rec.Code != step.want {
			t.Fatalf("step %d (%s) = %d %s, want %d", i+1, step.label, rec.Code, rec.Body.String(), step.want)
		}
	}

	mu.Lock()
	logged := logs.String()
	mu.Unlock()
	rows := scanOne[string](t, e.pool, `SELECT COALESCE(string_agg(description, ' '), '') FROM logging_activities`) + " " +
		scanOne[string](t, e.pool, `SELECT COALESCE(string_agg(title || ' ' || message, ' '), '') FROM notifications`)
	for name, text := range map[string]string{"log": logged, "activity and notices": rows} {
		for _, leak := range []string{reset.Token, activate.Token, unknown, secret, "alllowercase"} {
			if strings.Contains(text, leak) {
				t.Errorf("%s holds a secret: %q", name, leak)
			}
		}
	}
}

type syncWriter struct {
	mu *sync.Mutex
	w  io.Writer
}

func (s syncWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}

// AA-AC27: the cleanup deletes an ended link 30 days and 1 s after it ended, keeps one at 29 days, and never deletes a live link.
func TestCleanupDeletesEndedAccountLinksAfter30Days(t *testing.T) {
	e := newEnv(t)
	e.waiting("c1", "ACTIVE")
	e.waiting("c2", "ACTIVE")
	now := time.Now().UTC().Truncate(time.Millisecond)
	// aabe-r1-r1-s4-F1: the unique index holds one unused, unvoided row per account, an expired one included. The expired
	// row is on c1 and the live row on c2, so both inserts pass and the cleanup runs.
	insert := func(account, id string, used, voided *time.Time, created, expires time.Time) {
		reason := any(nil)
		if voided != nil {
			reason = "CANCELLED"
		}
		hash, err := func() ([]byte, error) { _, h, err := accountlink.NewToken(); return h, err }()
		if err != nil {
			t.Fatal(err)
		}
		mustExec(t, e.pool, `INSERT INTO account_links (id, account_id, purpose, token_hash, created_at, expires_at, used_at, voided_at, void_reason, issued_by_name)
			VALUES ($1, $8, 'ACTIVATE', $2, $3, $4, $5, $6, $7, 'HR Admin')`, id, hash, created, expires, used, voided, reason, account)
	}
	day := 24 * time.Hour
	usedOld := now.Add(-30*day - time.Second)
	usedNear := now.Add(-29 * day)
	voidedOld := now.Add(-31 * day)
	expiredOld := now.Add(-40 * day)
	insert("c1", "used-old", &usedOld, nil, now.Add(-45*day), now.Add(-38*day))
	insert("c1", "used-near", &usedNear, nil, now.Add(-40*day), now.Add(-33*day))
	insert("c1", "voided-old", nil, &voidedOld, now.Add(-45*day), now.Add(-38*day))
	insert("c1", "expired-old", nil, nil, now.Add(-50*day), expiredOld)
	insert("c2", "live", nil, nil, now.Add(-time.Hour), now.Add(7*day))

	res, err := auth.Cleanup(context.Background(), e.pool, now, 30)
	if err != nil {
		t.Fatal(err)
	}
	if res.LinksDeleted != 3 {
		t.Fatalf("links deleted = %d, want 3 (used-old, voided-old, expired-old)", res.LinksDeleted)
	}
	left := scanOne[string](t, e.pool, `SELECT string_agg(id, ',' ORDER BY id) FROM account_links WHERE account_id IN ('c1', 'c2')`)
	if left != "live,used-near" {
		t.Fatalf("rows left = %q, want live and used-near", left)
	}
	if got := scanOne[string](t, e.pool, `SELECT string_agg(id, ',' ORDER BY id) FROM account_links WHERE account_id = 'c1'`); got != "used-near" {
		t.Fatalf("rows left on c1 = %q, want used-near", got)
	}
	if got := scanOne[string](t, e.pool, `SELECT string_agg(id, ',' ORDER BY id) FROM account_links WHERE account_id = 'c2'`); got != "live" {
		t.Fatalf("rows left on c2 = %q, want live", got)
	}
}
