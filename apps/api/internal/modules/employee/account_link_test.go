package employee_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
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
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountlink"
	platformrbac "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The tests of the single issue and the void of an account link (plan T12; AA-AC3, AA-AC15, AA-AC16, AA-AC17,
// AA-AC35, AA-AC36, AA-AC37, AA-AC39; AA-BR3, AA-BR5, AA-BR10, AA-BR11).

func linkPath(id string) string { return createPath + "/" + id + "/account-link" }

func (h *httpEnv) issue(token, id string, body any) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.do(http.MethodPost, linkPath(id), token, body)
}

func (h *httpEnv) voidLink(token, id, linkID string) *httptest.ResponseRecorder {
	h.t.Helper()
	path := linkPath(id)
	if linkID != "" {
		path += "?link_id=" + linkID
	}
	return h.do(http.MethodDelete, path, token, nil)
}

// issued sends an issue that must succeed and returns its answer.
func (h *httpEnv) issued(token, id string, body any) contract.ResponseAccountLinkIssued {
	h.t.Helper()
	rec := h.issue(token, id, body)
	wantStatus(h.t, rec, http.StatusCreated)
	var out contract.ResponseAccountLinkIssued
	strictData(h.t, rec, &out)
	return out
}

// activated turns the account of the employee into an activated one (flag off, no period): the purpose is RESET.
func (h *httpEnv) activated(employeeID string) {
	h.t.Helper()
	mustExec(h.t, h.pool, `UPDATE accounts SET default_password_since = NULL, must_change_password = false, activated_at = now()
		WHERE id = $1`, h.accountOf(employeeID))
}

func (h *httpEnv) linkRows(employeeID string) int {
	h.t.Helper()
	return queryInt(h.t, h.pool, `SELECT count(*)::int FROM account_links WHERE account_id = $1`, h.accountOf(employeeID))
}

func (h *httpEnv) liveLinkID(employeeID string) string {
	h.t.Helper()
	return queryString(h.t, h.pool, `SELECT COALESCE((SELECT id FROM account_links WHERE account_id = $1
		AND used_at IS NULL AND voided_at IS NULL AND expires_at > clock_timestamp()), '')`, h.accountOf(employeeID))
}

// holdAccountLock takes the account session lock in a second transaction. The release function commits it. The
// request under test waits at step 4 behind it.
func (h *httpEnv) holdAccountLock(account string) (release func()) {
	h.t.Helper()
	tx, err := h.pool.Begin(context.Background())
	if err != nil {
		h.t.Fatal(err)
	}
	if err := accountadmin.LockSessions(context.Background(), tx, account); err != nil {
		h.t.Fatal(err)
	}
	return func() {
		if err := tx.Commit(context.Background()); err != nil {
			h.t.Fatal(err)
		}
	}
}

// waitForLockWait polls until one backend waits on a lock, so the change of the test lands during the wait.
func (h *httpEnv) waitForLockWait() {
	h.t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if queryInt(h.t, h.pool, `SELECT count(*)::int FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'`) > 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	h.t.Fatal("no request waits for a lock")
}

// asyncDo runs a request in a goroutine and returns a function that waits for its answer.
func (h *httpEnv) asyncDo(method, path, token string) func() *httptest.ResponseRecorder {
	var (
		wg  sync.WaitGroup
		rec *httptest.ResponseRecorder
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		rec = h.do(method, path, token, nil)
	}()
	return func() *httptest.ResponseRecorder {
		wg.Wait()
		return rec
	}
}

func TestAA_AC15_TheIssueAnswers401And403And404AndRefusesActAsAndTheOwnAccount(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	wantError(t, h.issue("", e.Id, nil), http.StatusUnauthorized, "")
	wantError(t, h.issue(h.token(platformrbac.EmployeeRead, platformrbac.CompanyAccessAll), e.Id, nil), http.StatusForbidden, "")
	wantError(t, h.issue(h.actAsToken(platformrbac.EmployeeManage, platformrbac.CompanyAccessAll), e.Id, nil), http.StatusForbidden, "ACT_AS_BLOCKED")
	wantError(t, h.voidLink("", e.Id, missingID), http.StatusUnauthorized, "")
	wantError(t, h.voidLink(h.token(platformrbac.EmployeeRead), e.Id, missingID), http.StatusForbidden, "")
	wantError(t, h.voidLink(h.actAsToken(platformrbac.EmployeeManage, platformrbac.CompanyAccessAll), e.Id, missingID), http.StatusForbidden, "ACT_AS_BLOCKED")

	// The actor is the employee account itself.
	own := h.tokenFor(h.accountOf(e.Id), platformrbac.EmployeeManage, platformrbac.CompanyAccessAll)
	wantError(t, h.issue(own, e.Id, nil), http.StatusForbidden, "")
	wantError(t, h.voidLink(own, e.Id, missingID), http.StatusForbidden, "")
	if got := h.linkRows(e.Id); got != 0 {
		t.Fatalf("link rows = %d after the refusals, want 0", got)
	}
}

func TestAA_AC15_AnOutOfScopeEmployeeAnswers404WithTheBodyOfAnUnknownId(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body()) // company MDL
	outside := h.scopedActor("scoped-flb", h.companyFLB)

	// aabe-r1-r1-s8-F2: for each method, the answer for the out-of-scope employee equals the answer for an unknown id
	// after the decode, except the requestId.
	sameBody := func(label string, scope, unknown *httptest.ResponseRecorder) {
		t.Helper()
		wantError(t, scope, http.StatusNotFound, "")
		wantError(t, unknown, http.StatusNotFound, "")
		strip := func(r *httptest.ResponseRecorder) map[string]any {
			var body map[string]any
			if err := json.Unmarshal(r.Body.Bytes(), &body); err != nil {
				t.Fatalf("%s: body is not JSON: %v", label, err)
			}
			delete(body, "requestId")
			return body
		}
		if !reflect.DeepEqual(strip(scope), strip(unknown)) {
			t.Fatalf("%s: outside reply %s differs from the unknown reply %s", label, scope.Body.String(), unknown.Body.String())
		}
	}
	sameBody("issue", h.issue(outside, e.Id, nil), h.issue(outside, missingID, nil))
	sameBody("void", h.voidLink(outside, e.Id, missingID), h.voidLink(outside, missingID, missingID))
	if got := h.linkRows(e.Id); got != 0 {
		t.Fatalf("link rows = %d, want 0", got)
	}
}

// AA-AC3 and AA-AC2: the purpose follows the flag, the expiry follows the lifetime, only the hash is stored.
func TestAA_AC3_ThePurposeFollowsTheFlagAndTheExpiryFollowsTheLifetime(t *testing.T) {
	h := newHTTPEnv(t)
	token := h.managerToken()

	waiting := h.created(h.body())
	mustExec(t, h.pool, `UPDATE accounts SET must_change_password = true, activated_at = NULL WHERE id = $1`, h.accountOf(waiting.Id))
	got := h.issued(token, waiting.Id, nil)
	if got.Purpose != contract.ACTIVATE {
		t.Fatalf("purpose = %s, want ACTIVATE", got.Purpose)
	}
	if len(got.Token) != 43 {
		t.Fatalf("token length = %d, want 43", len(got.Token))
	}
	days := time.Until(time.Time(got.ExpiresAt)).Hours() / 24
	if days < 6.99 || days > 7.01 {
		t.Fatalf("ACTIVATE lives %.3f days, want 7", days)
	}
	if queryInt(t, h.pool, `SELECT count(*)::int FROM account_links WHERE account_id = $1 AND token_hash IS NOT NULL
		AND octet_length(token_hash) = 32`, h.accountOf(waiting.Id)) != 1 {
		t.Fatal("the row holds no 32-byte hash")
	}
	// aabe-r1-r1-s8-F1: the 43 character token is raw URL Base64 of 32 bytes. The row holds the SHA-256 of those bytes and
	// not the bytes themselves.
	raw, err := base64.RawURLEncoding.DecodeString(got.Token)
	if err != nil || len(raw) != 32 {
		t.Fatalf("token decode = %d bytes, %v; want 32 bytes", len(raw), err)
	}
	digest := sha256.Sum256(raw)
	if queryInt(t, h.pool, `SELECT count(*)::int FROM account_links WHERE account_id = $1 AND token_hash = $2`, h.accountOf(waiting.Id), digest[:]) != 1 {
		t.Fatal("the row does not hold the SHA-256 of the token bytes")
	}
	if queryInt(t, h.pool, `SELECT count(*)::int FROM account_links WHERE token_hash = $1`, raw) != 0 {
		t.Fatal("the token bytes are stored in plain form")
	}

	reset := h.created(h.bodyOf("Siti", h.companyMDL, h.locMDL, "2026-01-05"))
	h.activated(reset.Id)
	got = h.issued(token, reset.Id, nil)
	if got.Purpose != contract.RESET {
		t.Fatalf("purpose = %s, want RESET", got.Purpose)
	}
	minutes := time.Until(time.Time(got.ExpiresAt)).Minutes()
	if minutes < 59.9 || minutes > 60.1 {
		t.Fatalf("RESET lives %.2f minutes, want 60", minutes)
	}
}

func TestAA_AC18_TheAnswerCarriesTheWhatsAppDigitsOfThePhoneOrNull(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	token := h.managerToken()
	mustExec(t, h.pool, `UPDATE employees SET phone = '08123456789' WHERE id = $1`, e.Id)
	got := h.issued(token, e.Id, nil)
	if got.WhatsappNumber == nil || *got.WhatsappNumber != "628123456789" {
		t.Fatalf("whatsapp_number = %v, want 628123456789", got.WhatsappNumber)
	}
	mustExec(t, h.pool, `UPDATE employees SET phone = 'tidak ada' WHERE id = $1`, e.Id)
	got = h.issued(token, e.Id, map[string]string{"replace_link_id": h.liveLinkID(e.Id)})
	if got.WhatsappNumber != nil {
		t.Fatalf("whatsapp_number = %v, want null", *got.WhatsappNumber)
	}
}

// AA-AB8: the real answer of the issue route is never cached. The API has no request body logger (the redaction list of
// the plan has no code to extend), so the test also checks that no log line holds the token.
func TestAA_AB8_TheIssueAnswerIsNoStoreAndNoLogLineHoldsTheToken(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	rec := h.issue(h.managerToken(), e.Id, nil)
	wantStatus(t, rec, http.StatusCreated)
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	var out contract.ResponseAccountLinkIssued
	strictData(t, rec, &out)
	if strings.Contains(h.logs.String(), out.Token) {
		t.Fatal("a log line holds the token")
	}
	for _, text := range []string{
		queryString(t, h.pool, `SELECT COALESCE(string_agg(description, ' '), '') FROM logging_activities`),
		queryString(t, h.pool, `SELECT COALESCE(string_agg(title || ' ' || message, ' '), '') FROM notifications`),
	} {
		if strings.Contains(text, out.Token) {
			t.Fatal("the activity log or a notification holds the token")
		}
	}
}

func TestAA_AC16_ASuspendedAccountAndAnInactiveEmployeeAndAResignDateAnswer409AndMakeNoRow(t *testing.T) {
	h := newHTTPEnv(t)
	token := h.managerToken()

	suspended := h.created(h.body())
	mustExec(t, h.pool, `UPDATE accounts SET status = 'SUSPENDED', locked_for_default_password_at = now(), default_password_since = NULL
		WHERE id = $1`, h.accountOf(suspended.Id))
	wantError(t, h.issue(token, suspended.Id, nil), http.StatusConflict, "ACCOUNT_SUSPENDED")

	inactive := h.created(h.bodyOf("Andi", h.companyMDL, h.locMDL, "2026-01-05"))
	mustExec(t, h.pool, `UPDATE employees SET status = 'INACTIVE' WHERE id = $1`, inactive.Id)
	wantError(t, h.issue(token, inactive.Id, nil), http.StatusConflict, "EMPLOYEE_INACTIVE")

	resigned := h.created(h.bodyOf("Dewi", h.companyMDL, h.locMDL, "2026-01-05"))
	mustExec(t, h.pool, `UPDATE employees SET status = 'INACTIVE', resign_date = '2026-12-01' WHERE id = $1`, resigned.Id)
	wantError(t, h.issue(token, resigned.Id, nil), http.StatusConflict, "RESIGN_DATE_SET")

	for _, id := range []string{suspended.Id, inactive.Id, resigned.Id} {
		if got := h.linkRows(id); got != 0 {
			t.Fatalf("link rows of %s = %d, want 0", id, got)
		}
	}
}

// AA-AC36 and AA-AC39: an expired unused row is voided without an id, LINK_CHANGED and LINK_NOT_LIVE.
func TestAA_AC39_TheReplaceIdDecidesTheVoidOfALiveLink(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	token := h.managerToken()

	// A replace id with no live link: the caller saw an old state.
	wantError(t, h.issue(token, e.Id, map[string]string{"replace_link_id": missingID}), http.StatusConflict, "LINK_CHANGED")
	if h.linkRows(e.Id) != 0 {
		t.Fatal("a refused issue made a row")
	}

	first := h.issued(token, e.Id, nil)
	live := h.liveLinkID(e.Id)
	// A live link and no replace id.
	wantError(t, h.issue(token, e.Id, nil), http.StatusConflict, "LINK_ALREADY_LIVE")
	// A live link and another id.
	wantError(t, h.issue(token, e.Id, map[string]string{"replace_link_id": missingID}), http.StatusConflict, "LINK_CHANGED")
	if h.liveLinkID(e.Id) != live {
		t.Fatal("a refused replace changed the live link")
	}

	// The right id replaces the link in one transaction: the old row is voided REPLACED.
	second := h.issued(token, e.Id, map[string]string{"replace_link_id": live})
	if second.Token == first.Token {
		t.Fatal("the replacement holds the old token")
	}
	if got := queryString(t, h.pool, `SELECT void_reason FROM account_links WHERE id = $1`, live); got != "REPLACED" {
		t.Fatalf("void reason = %q, want REPLACED", got)
	}
	if h.liveLinkID(e.Id) == live || h.liveLinkID(e.Id) == "" {
		t.Fatal("the new link is not the one live link")
	}

	// AA-AC36: an expired unused row is voided with no replace id, and the new link is made.
	mustExec(t, h.pool, `UPDATE account_links SET expires_at = clock_timestamp() - interval '1 second', created_at = created_at - interval '2 hours'
		WHERE account_id = $1 AND used_at IS NULL AND voided_at IS NULL`, h.accountOf(e.Id))
	expired := queryString(t, h.pool, `SELECT id FROM account_links WHERE account_id = $1 AND used_at IS NULL AND voided_at IS NULL`, h.accountOf(e.Id))
	h.issued(token, e.Id, nil)
	if got := queryString(t, h.pool, `SELECT void_reason FROM account_links WHERE id = $1`, expired); got != "REPLACED" {
		t.Fatalf("expired row void reason = %q, want REPLACED", got)
	}
	if got := queryInt(t, h.pool, `SELECT count(*)::int FROM account_links WHERE account_id = $1 AND used_at IS NULL AND voided_at IS NULL`, h.accountOf(e.Id)); got != 1 {
		t.Fatalf("unused unvoided rows = %d, want 1", got)
	}

	// The void: the right id works, another id gives LINK_CHANGED, none or an expired row gives LINK_NOT_LIVE.
	live = h.liveLinkID(e.Id)
	wantError(t, h.voidLink(token, e.Id, missingID), http.StatusConflict, "LINK_CHANGED")
	wantError(t, h.voidLink(token, e.Id, ""), http.StatusUnprocessableEntity, "")
	if h.liveLinkID(e.Id) != live {
		t.Fatal("a refused void changed the live link")
	}
	wantStatus(t, h.voidLink(token, e.Id, live), http.StatusOK)
	if got := queryString(t, h.pool, `SELECT void_reason FROM account_links WHERE id = $1`, live); got != "CANCELLED" {
		t.Fatalf("void reason = %q, want CANCELLED", got)
	}
	wantError(t, h.voidLink(token, e.Id, live), http.StatusConflict, "LINK_NOT_LIVE")
	h.issued(token, e.Id, nil)
	live = h.liveLinkID(e.Id)
	mustExec(t, h.pool, `UPDATE account_links SET expires_at = clock_timestamp() - interval '1 second', created_at = created_at - interval '2 hours' WHERE id = $1`, live)
	wantError(t, h.voidLink(token, e.Id, live), http.StatusConflict, "LINK_NOT_LIVE")
}

func TestAA_AC17_OneAuditRowPerCompanyWithTheSameLinkIdAndNoTokenAndOneNoticeForAReset(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	h.activated(e.Id)
	account := h.accountOf(e.Id)
	mustExec(t, h.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, account, h.companyFLB)
	mustExec(t, h.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, account, h.companyMDL)
	before := h.rows().activity
	notices := queryInt(t, h.pool, `SELECT count(*)::int FROM notifications`)

	token := h.managerToken()
	out := h.issued(token, e.Id, nil)
	linkID := h.liveLinkID(e.Id)
	if got := h.rows().activity - before; got != 2 {
		t.Fatalf("activity rows after the issue = %d, want 2 (companies MDL and FLB)", got)
	}
	if got := queryInt(t, h.pool, `SELECT count(DISTINCT company_id)::int FROM logging_activities WHERE description LIKE '%' || $1 || '%'`, linkID); got != 2 {
		t.Fatalf("rows with the link id name %d companies, want 2", got)
	}
	line := h.lastActivity()
	if !strings.Contains(line, "RESET") || !strings.Contains(line, e.EmployeeNumber) || !strings.Contains(line, linkID) || strings.Contains(line, out.Token) {
		t.Fatalf("activity line = %q, want purpose, number, link id, and no token", line)
	}
	if got := queryInt(t, h.pool, `SELECT count(*)::int FROM notifications`) - notices; got != 1 {
		t.Fatalf("notices after a RESET issue = %d, want 1", got)
	}
	if got := queryString(t, h.pool, `SELECT string_agg(account_id, ',') FROM notifications`); got != account {
		t.Fatalf("notice goes to %q, want the owner %q", got, account)
	}

	// The void: one row per company again, with the same link id.
	before = h.rows().activity
	wantStatus(t, h.voidLink(token, e.Id, linkID), http.StatusOK)
	if got := h.rows().activity - before; got != 2 {
		t.Fatalf("activity rows after the void = %d, want 2", got)
	}
	// aabe-r1-r1-s8-F3: MDL and FLB each hold exactly one void row, and it names the voided link id.
	for _, company := range []string{h.companyMDL, h.companyFLB} {
		if got := queryInt(t, h.pool, `SELECT count(*)::int FROM logging_activities WHERE activity = 'DELETE'
			AND company_id = $1 AND description LIKE '%' || $2 || '%'`, company, linkID); got != 1 {
			t.Fatalf("void rows of company %s with link id %s = %d, want 1", company, linkID, got)
		}
	}

	// An ACTIVATE issue sends no notice (the owner never had a password).
	waiting := h.created(h.bodyOf("Rina", h.companyMDL, h.locMDL, "2026-01-05"))
	mustExec(t, h.pool, `UPDATE accounts SET must_change_password = true, activated_at = NULL WHERE id = $1`, h.accountOf(waiting.Id))
	notices = queryInt(t, h.pool, `SELECT count(*)::int FROM notifications`)
	h.issued(token, waiting.Id, nil)
	if got := queryInt(t, h.pool, `SELECT count(*)::int FROM notifications`) - notices; got != 0 {
		t.Fatalf("notices after an ACTIVATE issue = %d, want 0", got)
	}
}

// AA-AC37: 60 calls in one window, then 429; Redis down gives 503 and no row.
func TestAA_AC37_TheActorLimitGives429AfterSixtyCallsAnd503WhenRedisIsDown(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	token := h.managerToken()
	// The counter stands at the limit, so the next call is the 61st.
	if err := h.redis.Set(context.Background(), "link_issue:acct:acc", accountlink.IssueLimit, time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	wantError(t, h.issue(token, e.Id, nil), http.StatusTooManyRequests, "")
	wantError(t, h.voidLink(token, e.Id, missingID), http.StatusTooManyRequests, "")
	if h.linkRows(e.Id) != 0 {
		t.Fatal("a limited call made a row")
	}
}

func TestAA_AC37_ADeadRedisFailsClosedWith503AndMakesNoRow(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	token := h.managerToken()
	if err := h.redis.Close(); err != nil {
		t.Fatal(err)
	}
	wantError(t, h.issue(token, e.Id, nil), http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE")
	if h.linkRows(e.Id) != 0 {
		t.Fatal("a call with a dead limiter made a row")
	}
}

// AA-AC35: the scope is revoked while the issue waits for the account lock: 404 and no row.
func TestAA_AC35_AScopeRevokedDuringTheWaitForTheAccountLockGives404AndNoRow(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	actor := h.scopedActor("scoped-mdl", h.companyMDL)

	release := h.holdAccountLock(h.accountOf(e.Id))
	wait := h.asyncDo(http.MethodPost, linkPath(e.Id), actor)
	h.waitForLockWait()
	mustExec(t, h.pool, `DELETE FROM account_companies WHERE account_id = 'scoped-mdl'`)
	release()
	wantError(t, wait(), http.StatusNotFound, "")
	if h.linkRows(e.Id) != 0 {
		t.Fatal("an issue after a revoked scope made a row")
	}
}

// AA-AC35: the employee is made inactive while the issue waits for the employee row lock: 409 and no row.
func TestAA_AC35_AnEmployeeMadeInactiveDuringTheWaitForTheEmployeeLockGives409AndNoRow(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	token := h.managerToken()

	tx, err := h.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// aabe-r1-r1-s9-F2: a failed Exec must not leave the transaction open. The rollback after a commit is a no-op.
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(context.Background(), `SELECT id FROM employees WHERE id = $1 FOR UPDATE`, e.Id); err != nil {
		t.Fatal(err)
	}
	wait := h.asyncDo(http.MethodPost, linkPath(e.Id), token)
	h.waitForLockWait()
	// aabe-r1-r1-s9-F1: only the status changes, so 409 EMPLOYEE_INACTIVE proves that the status is read again under the lock.
	// The resign date stays empty: a reader of the resign date alone would let the issue pass.
	if _, err := tx.Exec(context.Background(), `UPDATE employees SET status = 'INACTIVE' WHERE id = $1`, e.Id); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}
	wantError(t, wait(), http.StatusConflict, "EMPLOYEE_INACTIVE")
	if h.linkRows(e.Id) != 0 {
		t.Fatal("an issue after the status change made a row")
	}
}

// AA-AC35 (aap1-s1-F6): DELETE with the right link id while the account lock is held and the scope is revoked.
func TestAA_AC35_AVoidWithTheRightIdAndARevokedScopeDuringTheWaitGives404AndTheLinkStaysLive(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	h.issued(h.managerToken(), e.Id, nil)
	live := h.liveLinkID(e.Id)
	actor := h.scopedActor("scoped-mdl", h.companyMDL)

	release := h.holdAccountLock(h.accountOf(e.Id))
	wait := h.asyncDo(http.MethodDelete, linkPath(e.Id)+"?link_id="+live, actor)
	h.waitForLockWait()
	mustExec(t, h.pool, `DELETE FROM account_companies WHERE account_id = 'scoped-mdl'`)
	release()
	wantError(t, wait(), http.StatusNotFound, "")
	if h.liveLinkID(e.Id) != live {
		t.Fatal("the link is no longer live after a refused void")
	}
}

// AA-BR5: twenty issues at once leave one live link; the others answer 409.
func TestAA_BR5_TwentyConcurrentIssuesLeaveOneLiveLink(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	token := h.managerToken()
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		created int
		refused int
	)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := h.issue(token, e.Id, nil)
			mu.Lock()
			defer mu.Unlock()
			switch rec.Code {
			case http.StatusCreated:
				created++
			case http.StatusConflict:
				refused++
			default:
				t.Errorf("status = %d, body %s", rec.Code, rec.Body.String())
			}
		}()
	}
	wg.Wait()
	if created != 1 || refused != 19 {
		t.Fatalf("created %d refused %d, want 1 and 19", created, refused)
	}
	if got := queryInt(t, h.pool, `SELECT count(*)::int FROM account_links WHERE account_id = $1 AND used_at IS NULL AND voided_at IS NULL`, h.accountOf(e.Id)); got != 1 {
		t.Fatalf("live rows = %d, want 1", got)
	}
}
