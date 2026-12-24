package user_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The tests of the User-menu account link (plan T18; UA-AC3 to UA-AC6, UA-AC8; AA-AC17, AA-AC39, AA-AB8; UA-BR2 to
// UA-BR5). The scope world has the administrators hr-a {CA}, hr-ab {CA, CB} and group (all companies), and the
// accounts u-a {CA}, u-b {CB}, u-ab {CA, CB}.

func linkURL(id string) string { return base + "/" + id + "/access-link" }

func voidURL(id, linkID string) string {
	if linkID == "" {
		return linkURL(id)
	}
	return linkURL(id) + "?link_id=" + linkID
}

// issued sends an issue that must succeed and returns its answer, decoded with the strict contract type.
func (e *env) issued(token, id string, body any) contract.ResponseAccountLinkIssued {
	e.t.Helper()
	rec := e.do(http.MethodPost, linkURL(id), token, body)
	wantStatus(e.t, rec, http.StatusCreated)
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		e.t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(envelope.Data))
	dec.DisallowUnknownFields()
	var out contract.ResponseAccountLinkIssued
	if err := dec.Decode(&out); err != nil {
		// The error text only: the data of a 201 holds the plain token, and a CI log must never show it (s21-F3, S03).
		e.t.Fatalf("data does not match the contract: %v", err)
	}
	return out
}

func (e *env) liveLinkID(account string) string {
	e.t.Helper()
	return queryOne[string](e, `SELECT COALESCE((SELECT id FROM account_links WHERE account_id = $1
		AND used_at IS NULL AND voided_at IS NULL AND expires_at > clock_timestamp()), '')`, account)
}

func (e *env) linkRows(account string) int {
	e.t.Helper()
	return queryOne[int](e, `SELECT count(*)::int FROM account_links WHERE account_id = $1`, account)
}

// holdAccountLock takes the account session lock in a second transaction. The release function commits it.
func (e *env) holdAccountLock(account string) (release func()) {
	e.t.Helper()
	tx, err := e.pool.Begin(context.Background())
	if err != nil {
		e.t.Fatal(err)
	}
	if err := accountadmin.LockSessions(context.Background(), tx, account); err != nil {
		e.t.Fatal(err)
	}
	return func() {
		if err := tx.Commit(context.Background()); err != nil {
			e.t.Fatal(err)
		}
	}
}

// waitForLockWait polls until one backend waits on a lock, so the change of the test lands during the wait.
func (e *env) waitForLockWait() {
	e.t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if queryOne[int](e, `SELECT count(*)::int FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'`) > 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	e.t.Fatal("no request waits for a lock")
}

// asyncDo runs a request in a goroutine and returns a function that waits for its answer.
func (e *env) asyncDo(method, path, token string) func() *httptest.ResponseRecorder {
	var (
		wg  sync.WaitGroup
		rec *httptest.ResponseRecorder
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		rec = e.do(method, path, token, nil)
	}()
	return func() *httptest.ResponseRecorder {
		wg.Wait()
		return rec
	}
}

// UA-BR8, D14 (aabe-r1-r1-s20-F1, aabe-r2-r2-s4-F1): the issue and the void take RBAC_GRANT after the account session lock. A holder
// transaction takes RBAC_GRANT and moves the Role of the target to a protected Position. It leaves the account row free. The call must wait for the lock, read the Role
// again, and refuse with 403. Without the lock the call would answer at once and make or void a link.
func TestUA_BR8_TheIssueAndTheVoidWaitForTheGrantLockAndReadTheRoleAgain(t *testing.T) {
	const waitFor = 300 * time.Millisecond
	cases := []struct {
		name, method string
		live         bool // a live link exists before the call, so the void has a target
	}{
		{"issue", http.MethodPost, false},
		{"void", http.MethodDelete, true},
	}
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.seedWorld()
			acc := e.account(i+1, "ACTIVE", roleRegular, "Race")
			path := linkURL(acc)
			if c.live {
				e.issued(e.superToken(), acc, nil)
				path = voidURL(acc, e.liveLinkID(acc))
			}
			links := e.linkRows(acc)
			live := e.liveLinkID(acc)

			ctx := context.Background()
			tx, err := e.pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			if err := accountadmin.LockRbacGrant(ctx, tx); err != nil {
				t.Fatal(err)
			}
			// s4-F1: the holder changes the Role, not the account row. Only the RBAC_GRANT lock can make the call wait: with
			// the lock call removed, the call reads the old Role at once, answers 201 or 200, and the select below fails.
			// The Role moves to the system Position, so the target is protected after the commit.
			if _, err := tx.Exec(ctx, `UPDATE roles SET position_id = $1 WHERE id = $2`, posSys, roleRegular); err != nil {
				t.Fatal(err)
			}
			done := make(chan int, 1)
			go func() { done <- e.do(c.method, path, e.superToken(), nil).Code }()
			select {
			case code := <-done:
				t.Fatalf("the call answered %d while the RBAC_GRANT lock was held", code)
			case <-time.After(waitFor):
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			if code := <-done; code != http.StatusForbidden {
				t.Fatalf("status = %d, want 403 for a target that became protected", code)
			}
			if got := e.linkRows(acc); got != links {
				t.Fatalf("link rows = %d, want %d: a refused call changed the links", got, links)
			}
			if got := e.liveLinkID(acc); got != live {
				t.Fatalf("live link = %q, want %q", got, live)
			}
		})
	}
}

// UA-AC5: 201 with a token, the purpose by the flag, expires_at, and the old password still works. A body with a
// password field is a 422.
func TestUA_AC5_TheIssueAnswers201WithTheTokenAndKeepsThePasswordAndRefusesAPasswordField(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-a", "u-a")
	token := e.adminToken(ids, "hr-a")
	account := ids["u-a"]

	// s21-F1: the account holds a real argon2id hash of a known password and the login state of an active account. The
	// issue must leave all of it, so the old password logs in before and after (the login needs ACTIVE, the matching
	// hash, and no session revocation).
	const oldPassword = "Old-Passw0rd!x"
	hash, err := auth.HashPassword(oldPassword)
	if err != nil {
		t.Fatal(err)
	}
	e.exec(`UPDATE accounts SET must_change_password = true, password = $2 WHERE id = $1`, account, hash)
	canLogin := func(stage string) {
		t.Helper()
		stored := queryOne[string](e, `SELECT password FROM accounts WHERE id = $1`, account)
		ok, err := auth.VerifyPassword(stored, oldPassword)
		if err != nil || !ok {
			t.Fatalf("%s: the old password does not verify (%v, %v)", stage, ok, err)
		}
		if status := queryOne[string](e, `SELECT status::text FROM accounts WHERE id = $1`, account); status != "ACTIVE" {
			t.Fatalf("%s: status = %s, want ACTIVE", stage, status)
		}
		if revoked := queryOne[int](e, `SELECT count(*)::int FROM accounts WHERE id = $1 AND sessions_revoked_at IS NOT NULL`, account); revoked != 0 {
			t.Fatalf("%s: the issue revoked the sessions", stage)
		}
	}
	canLogin("before the issue")
	rec := e.do(http.MethodPost, linkURL(account), token, nil) // an empty body is valid
	wantStatus(t, rec, http.StatusCreated)
	if got := rec.Header().Get("Cache-Control"); got != "no-store" { // AA-AB8: the real header of the real reply
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	d := data(t, rec, http.StatusCreated)
	if d["token"] == "" || d["token"] == nil || d["purpose"] != "ACTIVATE" || d["expires_at"] == nil {
		t.Fatalf("answer: token = %t, purpose = %v, expires_at = %v, want a token, purpose ACTIVATE, and expires_at (the token is not printed)",
			d["token"] != nil && d["token"] != "", d["purpose"], d["expires_at"])
	}
	canLogin("after the issue")
	if got := queryOne[string](e, `SELECT password FROM accounts WHERE id = $1`, account); got != hash {
		t.Fatal("the issue changed the stored password")
	}

	// The same account with the flag off gets a RESET link (the purpose follows the flag, AA-BR3).
	e.exec(`UPDATE account_links SET voided_at = now(), void_reason = 'CANCELLED' WHERE account_id = $1`, account)
	e.exec(`UPDATE accounts SET must_change_password = false, activated_at = now() WHERE id = $1`, account)
	if got := e.issued(token, account, nil).Purpose; got != contract.AccountLinkPurpose("RESET") {
		t.Fatalf("purpose = %q, want RESET", got)
	}

	// A body with a password field is a 422 and makes no link (UA-BR2).
	before := e.linkRows(account)
	e.exec(`UPDATE account_links SET voided_at = now(), void_reason = 'CANCELLED' WHERE account_id = $1`, account)
	wantError(t, e.do(http.MethodPost, linkURL(account), token, map[string]any{"password": "Aa1!aaaa"}), http.StatusUnprocessableEntity, "ValidationError", "VALIDATION_ERROR", "")
	wantError(t, e.do(http.MethodPost, linkURL(account), token, map[string]any{"replace_link_id": missing, "password": "Aa1!aaaa"}), http.StatusUnprocessableEntity, "ValidationError", "VALIDATION_ERROR", "")
	if got := e.linkRows(account); got != before {
		t.Fatalf("link rows = %d after the refusals, want %d", got, before)
	}
}

// UA-AC3: an account that belongs to an employee answers 409 ACCOUNT_MANAGED_BY_EMPLOYEE on the issue and on the void.
func TestUA_AC3_AnEmployeeAccountAnswers409AndMakesNoLink(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-a", "u-a")
	token := e.adminToken(ids, "hr-a")
	e.linkEmployee(ids["u-a"], "CO202601050001")

	wantError(t, e.do(http.MethodPost, linkURL(ids["u-a"]), token, nil), http.StatusConflict, "ConflictError", "ACCOUNT_MANAGED_BY_EMPLOYEE", "")
	wantError(t, e.do(http.MethodDelete, voidURL(ids["u-a"], missing), token, nil), http.StatusConflict, "ConflictError", "ACCOUNT_MANAGED_BY_EMPLOYEE", "")
	if got := e.linkRows(ids["u-a"]); got != 0 {
		t.Fatalf("link rows = %d, want 0", got)
	}
}

// T02 set and UA-BR5: 401, 403 with `user:create` only, the own account, a protected target, and act-as.
func TestUA_BR5_TheRoutesAnswer401And403AndRefuseTheOwnAccountAndAProtectedTarget(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-a", "u-a", "sys")
	create := e.scopedToken(ids["hr-a"], false, rbac.UserCreate, rbac.UserRead, rbac.CompanyAccessAll)
	group := e.adminToken(ids, "group")

	wantError(t, e.do(http.MethodPost, linkURL(ids["u-a"]), "", nil), http.StatusUnauthorized, "UnauthorizedError", "UNAUTHORIZED", "")
	wantError(t, e.do(http.MethodDelete, voidURL(ids["u-a"], missing), "", nil), http.StatusUnauthorized, "UnauthorizedError", "UNAUTHORIZED", "")
	wantError(t, e.do(http.MethodPost, linkURL(ids["u-a"]), create, nil), http.StatusForbidden, "ForbiddenError", "FORBIDDEN", "")
	wantError(t, e.do(http.MethodDelete, voidURL(ids["u-a"], missing), create, nil), http.StatusForbidden, "ForbiddenError", "FORBIDDEN", "")

	// The own account (the group administrator reads its own row: the scope is all).
	wantError(t, e.do(http.MethodPost, linkURL(ids["group"]), group, nil), http.StatusForbidden, "ForbiddenError", "FORBIDDEN", "")
	wantError(t, e.do(http.MethodDelete, voidURL(ids["group"], missing), group, nil), http.StatusForbidden, "ForbiddenError", "FORBIDDEN", "")

	// A protected target: a system Position.
	wantError(t, e.do(http.MethodPost, linkURL(ids["sys"]), group, nil), http.StatusForbidden, "ForbiddenError", "FORBIDDEN", "")
	wantError(t, e.do(http.MethodDelete, voidURL(ids["sys"], missing), group, nil), http.StatusForbidden, "ForbiddenError", "FORBIDDEN", "")
	for _, key := range []string{"group", "sys"} {
		if got := e.linkRows(ids[key]); got != 0 {
			t.Fatalf("link rows of %s = %d after the refusals, want 0", key, got)
		}
	}
}

func TestUA_BR2_ActAsAnswers403ActAsBlockedOnTheIssueAndTheVoid(t *testing.T) {
	e := newEnv(t)
	tok := e.actAsWorld()
	wantError(t, e.do(http.MethodPost, linkURL(accStaff), tok, nil), http.StatusForbidden, "ForbiddenError", "ACT_AS_BLOCKED", "")
	wantError(t, e.do(http.MethodDelete, voidURL(accStaff, missing), tok, nil), http.StatusForbidden, "ForbiddenError", "ACT_AS_BLOCKED", "")
	if got := e.linkRows(accStaff); got != 0 {
		t.Fatalf("link rows = %d, want 0", got)
	}
}

// UA-AC4: an administrator of company A makes or voids a link for an account of company B: 404 with the body of an
// id that does not exist.
func TestUA_AC4_AnOutOfScopeAccountAnswers404WithTheBodyOfAnUnknownId(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-a", "u-a", "u-b")
	token := e.adminToken(ids, "hr-a")

	unknownPost := e.do(http.MethodPost, linkURL(missing), token, nil)
	unknownDelete := e.do(http.MethodDelete, voidURL(missing, missing), token, nil)
	wantError(t, unknownPost, http.StatusNotFound, "NotFoundError", "NOT_FOUND", "")
	wantError(t, unknownDelete, http.StatusNotFound, "NotFoundError", "NOT_FOUND", "")

	outPost := e.do(http.MethodPost, linkURL(ids["u-b"]), token, nil)
	outDelete := e.do(http.MethodDelete, voidURL(ids["u-b"], missing), token, nil)
	wantError(t, outPost, http.StatusNotFound, "NotFoundError", "NOT_FOUND", "")
	wantError(t, outDelete, http.StatusNotFound, "NotFoundError", "NOT_FOUND", "")
	// The request id is unique per request, so the compare leaves it out.
	withoutRequestID := func(rec *httptest.ResponseRecorder) map[string]any {
		body := decodeMap(t, rec)
		delete(body, "requestId")
		return body
	}
	if !reflect.DeepEqual(withoutRequestID(outPost), withoutRequestID(unknownPost)) {
		t.Fatalf("POST body differs: %s versus %s", outPost.Body.String(), unknownPost.Body.String())
	}
	if !reflect.DeepEqual(withoutRequestID(outDelete), withoutRequestID(unknownDelete)) {
		t.Fatalf("DELETE body differs: %s versus %s", outDelete.Body.String(), unknownDelete.Body.String())
	}
	if got := e.linkRows(ids["u-b"]); got != 0 {
		t.Fatalf("link rows = %d, want 0", got)
	}
}

// A suspended account answers 409 ACCOUNT_SUSPENDED and makes no link (AA-BR10).
func TestUA_BR2_ASuspendedAccountAnswers409AndMakesNoLink(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-a", "u-a")
	e.exec(`UPDATE accounts SET status = 'SUSPENDED' WHERE id = $1`, ids["u-a"])
	wantError(t, e.do(http.MethodPost, linkURL(ids["u-a"]), e.adminToken(ids, "hr-a"), nil), http.StatusConflict, "ConflictError", "ACCOUNT_SUSPENDED", "")
	if got := e.linkRows(ids["u-a"]); got != 0 {
		t.Fatalf("link rows = %d, want 0", got)
	}
}

// AA-AC39: the replace id and the void id decide.
func TestAA_AC39_TheLinkIdDecidesTheReplaceAndTheVoid(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-a", "u-a")
	token := e.adminToken(ids, "hr-a")
	account := ids["u-a"]

	wantError(t, e.do(http.MethodPost, linkURL(account), token, map[string]string{"replace_link_id": missing}), http.StatusConflict, "ConflictError", "LINK_CHANGED", "")
	e.issued(token, account, nil)
	live := e.liveLinkID(account)
	wantError(t, e.do(http.MethodPost, linkURL(account), token, nil), http.StatusConflict, "ConflictError", "LINK_ALREADY_LIVE", "")
	wantError(t, e.do(http.MethodPost, linkURL(account), token, map[string]string{"replace_link_id": missing}), http.StatusConflict, "ConflictError", "LINK_CHANGED", "")
	if e.liveLinkID(account) != live {
		t.Fatal("a refused replace changed the live link")
	}
	e.issued(token, account, map[string]string{"replace_link_id": live})
	if got := queryOne[string](e, `SELECT void_reason FROM account_links WHERE id = $1`, live); got != "REPLACED" {
		t.Fatalf("void reason = %q, want REPLACED", got)
	}

	live = e.liveLinkID(account)
	wantError(t, e.do(http.MethodDelete, voidURL(account, missing), token, nil), http.StatusConflict, "ConflictError", "LINK_CHANGED", "")
	wantError(t, e.do(http.MethodDelete, voidURL(account, ""), token, nil), http.StatusUnprocessableEntity, "ValidationError", "VALIDATION_ERROR", "")
	if e.liveLinkID(account) != live {
		t.Fatal("a refused void changed the live link")
	}
	wantStatus(t, e.do(http.MethodDelete, voidURL(account, live), token, nil), http.StatusOK)
	if got := queryOne[string](e, `SELECT void_reason FROM account_links WHERE id = $1`, live); got != "CANCELLED" {
		t.Fatalf("void reason = %q, want CANCELLED", got)
	}
	wantError(t, e.do(http.MethodDelete, voidURL(account, live), token, nil), http.StatusConflict, "ConflictError", "LINK_NOT_LIVE", "")

	// An expired link gives LINK_NOT_LIVE, also with its own id.
	e.issued(token, account, nil)
	live = e.liveLinkID(account)
	e.exec(`UPDATE account_links SET expires_at = clock_timestamp() - interval '1 second', created_at = created_at - interval '2 hours' WHERE id = $1`, live)
	wantError(t, e.do(http.MethodDelete, voidURL(account, live), token, nil), http.StatusConflict, "ConflictError", "LINK_NOT_LIVE", "")
}

// UA-AC6: the detail carries the link fields; the list item carries `link_state` and `activated_at`.
func TestUA_AC6_TheDetailAndTheListCarryTheLinkFields(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-a", "u-a", "u-ab")
	token := e.adminToken(ids, "hr-a")
	never, live := ids["u-a"], ids["u-ab"]

	detail := func(id string) map[string]any {
		return data(t, e.do(http.MethodGet, base+"/"+id, token, nil), http.StatusOK)
	}

	// Never activated, no link. The activated_at guard of the accounts table fills the column unless the flag is on.
	e.exec(`UPDATE accounts SET must_change_password = true, activated_at = NULL WHERE id = $1`, never)
	d := detail(never)
	if d["link_state"] != "NONE" || d["link_id"] != nil || d["link_purpose"] != nil || d["link_expires_at"] != nil || d["activated_at"] != nil {
		t.Fatalf("never activated detail = %v", d)
	}

	// A live link: the id, the purpose, and the expiry show on a later visit.
	e.exec(`UPDATE accounts SET must_change_password = true, activated_at = NULL WHERE id = $1`, live)
	answer := e.issued(token, live, nil)
	d = detail(live)
	if d["link_state"] != "LIVE" || d["link_id"] != e.liveLinkID(live) || d["link_purpose"] != "ACTIVATE" || d["link_expires_at"] == nil {
		t.Fatalf("live detail = %v", d)
	}
	// s21-F2: the expiry of the detail is the expires_at of the issue answer, not another time such as created_at.
	shown, err := time.Parse(time.RFC3339Nano, d["link_expires_at"].(string))
	if err != nil {
		t.Fatalf("link_expires_at = %v: %v", d["link_expires_at"], err)
	}
	if want := time.Time(answer.ExpiresAt); !shown.Equal(want) {
		t.Fatalf("link_expires_at = %v, want the issue answer %v", shown, want)
	}

	// An expired link: the state shows, the id, the purpose, and the expiry are null.
	e.exec(`UPDATE account_links SET expires_at = clock_timestamp() - interval '1 second', created_at = created_at - interval '2 hours' WHERE account_id = $1`, live)
	d = detail(live)
	if d["link_state"] != "EXPIRED" || d["link_id"] != nil || d["link_purpose"] != nil || d["link_expires_at"] != nil {
		t.Fatalf("expired detail = %v", d)
	}

	// An activated account: `activated_at` is set.
	e.exec(`UPDATE accounts SET activated_at = now() WHERE id = $1`, never)
	if d = detail(never); d["activated_at"] == nil {
		t.Fatalf("activated detail = %v, want activated_at", d)
	}

	// The list item carries the state and the activation time, from one statement per page (D09).
	list := data(t, e.do(http.MethodGet, base+"?take=100", token, nil), http.StatusOK)
	states := map[string]string{}
	activatedAt := map[string]any{}
	for _, row := range itemsOf(t, list) {
		id := row["id"].(string)
		states[id], _ = row["link_state"].(string)
		activatedAt[id] = row["activated_at"]
	}
	if states[live] != "EXPIRED" || states[never] != "NONE" {
		t.Fatalf("list states = %v, want %s EXPIRED and %s NONE", states, live, never)
	}
	if activatedAt[never] == nil || activatedAt[live] != nil {
		t.Fatalf("list activated_at = %v", activatedAt)
	}
}

// AA-AC17: one audit row per company of the account access list, all with the same link id and no token; the
// void writes one row per company again. A reader of company A, of B, or of A and B sees the same link id.
func TestAA_AC17_OneAuditRowPerCompanyWithTheSameLinkIdAndNoToken(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-ab", "u-ab")
	token := e.adminToken(ids, "hr-ab")
	account := ids["u-ab"]
	e.exec(`TRUNCATE logging_activities`)
	e.exec(`DELETE FROM notifications`)

	out := e.issued(token, account, nil)
	linkID := e.liveLinkID(account)
	perCompany := func() map[string]int {
		e.t.Helper()
		ctx, cancel := contextTimeout()
		defer cancel()
		rows, err := e.pool.Query(ctx, `SELECT COALESCE(company_id, ''), count(*)::int FROM logging_activities
			WHERE description LIKE '%' || $1 || '%' GROUP BY 1`, linkID)
		if err != nil {
			e.t.Fatal(err)
		}
		defer rows.Close()
		got := map[string]int{}
		for rows.Next() {
			var company string
			var n int
			if err := rows.Scan(&company, &n); err != nil {
				e.t.Fatal(err)
			}
			got[company] = n
		}
		return got
	}
	want := map[string]int{scopeCompanyA: 1, scopeCompanyB: 1}
	if got := perCompany(); !reflect.DeepEqual(got, want) {
		t.Fatalf("rows per company after the issue = %v, want %v (readers A, B, and A+B see the same link id)", got, want)
	}
	for _, line := range e.activityRows() {
		if strings.Contains(line, out.Token) {
			t.Fatalf("an activity line holds the token: %q", line)
		}
		if !strings.Contains(line, linkID) || !strings.Contains(line, "ACTIVATE") && !strings.Contains(line, "RESET") {
			t.Fatalf("activity line = %q, want the purpose and the link id", line)
		}
	}
	if n := queryOne[int](e, `SELECT count(*)::int FROM notifications WHERE message LIKE '%' || $1 || '%' OR title LIKE '%' || $1 || '%'`, out.Token); n != 0 {
		t.Fatal("a notification holds the token")
	}

	wantStatus(t, e.do(http.MethodDelete, voidURL(account, linkID), token, nil), http.StatusOK)
	want = map[string]int{scopeCompanyA: 2, scopeCompanyB: 2}
	if got := perCompany(); !reflect.DeepEqual(got, want) {
		t.Fatalf("rows per company after the void = %v, want %v", got, want)
	}
}

// UA-AC8 and D03: the scope of the actor is revoked and committed while the request waits for the account session
// lock. POST answers 404 and makes no link. DELETE answers 404 and voids no link. A check before the lock only would
// pass these requests wrongly.
func TestUA_AC8_AScopeRevokedDuringTheWaitForTheAccountLockGives404ForThePostAndTheDelete(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-a", "u-a")
	token := e.adminToken(ids, "hr-a")
	group := e.adminToken(ids, "group")
	account := ids["u-a"]

	// POST
	release := e.holdAccountLock(account)
	wait := e.asyncDo(http.MethodPost, linkURL(account), token)
	e.waitForLockWait()
	e.exec(`DELETE FROM account_companies WHERE account_id = $1`, ids["hr-a"])
	release()
	wantError(t, wait(), http.StatusNotFound, "NotFoundError", "NOT_FOUND", "")
	if got := e.linkRows(account); got != 0 {
		t.Fatalf("link rows = %d after the refused POST, want 0", got)
	}

	// DELETE with the right link id: the link stays live.
	e.exec(`INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, ids["hr-a"], scopeCompanyA)
	e.issued(group, account, nil)
	live := e.liveLinkID(account)
	release = e.holdAccountLock(account)
	wait = e.asyncDo(http.MethodDelete, voidURL(account, live), token)
	e.waitForLockWait()
	e.exec(`DELETE FROM account_companies WHERE account_id = $1`, ids["hr-a"])
	release()
	wantError(t, wait(), http.StatusNotFound, "NotFoundError", "NOT_FOUND", "")
	if e.liveLinkID(account) != live {
		t.Fatal("the refused DELETE voided the link")
	}
}

// AA-AB8: the real issue reply is `no-store` and no log or stored text holds the token. The Go API has no request
// body logger (an accepted deviation of the plan), so the check reads what the API stores.
func TestAA_AB8_TheIssueAnswerIsNoStoreAndNoStoredTextHoldsTheToken(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-a", "u-a")
	rec := e.do(http.MethodPost, linkURL(ids["u-a"]), e.adminToken(ids, "hr-a"), nil)
	wantStatus(t, rec, http.StatusCreated)
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	token := data(t, rec, http.StatusCreated)["token"].(string)
	stored := queryOne[string](e, `SELECT COALESCE(string_agg(description, ' '), '') FROM logging_activities`) +
		queryOne[string](e, `SELECT COALESCE(string_agg(title || ' ' || message, ' '), '') FROM notifications`)
	if strings.Contains(stored, token) {
		t.Fatal("the activity log or a notification holds the token")
	}
}
