package employee_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	platformrbac "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

func statusPath(id string) string  { return createPath + "/" + id + "/status" }
func historyPath(id string) string { return createPath + "/" + id + "/status-history" }

// statusToken is a token of "acc" that changes and reads states in every company.
func (h *httpEnv) statusToken() string {
	return h.token(platformrbac.EmployeeRead, platformrbac.EmployeeStatusChange, platformrbac.CompanyAccessAll)
}

// reason inserts an item of the list status_change_reason and returns its id.
func (h *httpEnv) reason(code string, active bool) string {
	h.t.Helper()
	mustExec(h.t, h.pool, `INSERT INTO reference_list_kinds (kind) VALUES ('status_change_reason') ON CONFLICT DO NOTHING`)
	return h.item("status_change_reason", code, active)
}

func (h *httpEnv) changeStatus(token, id, to, reasonID string, note ...string) *httptest.ResponseRecorder {
	h.t.Helper()
	body := map[string]any{"to_status": to, "reason_id": reasonID}
	if len(note) > 0 {
		body["note"] = note[0]
	}
	return h.do(http.MethodPost, statusPath(id), token, body)
}

func (h *httpEnv) moved(token, id, to, reasonID string) contract.ResponseEmployee {
	h.t.Helper()
	rec := h.changeStatus(token, id, to, reasonID)
	wantStatus(h.t, rec, http.StatusOK)
	var out contract.ResponseEmployee
	strictData(h.t, rec, &out)
	return out
}

func (h *httpEnv) employeeStatus(id string) string {
	h.t.Helper()
	return queryString(h.t, h.pool, `SELECT status::text FROM employees WHERE id = $1`, id)
}

func (h *httpEnv) accountStatus(employeeID string) string {
	h.t.Helper()
	return queryString(h.t, h.pool, `SELECT COALESCE((SELECT a.status::text FROM accounts a JOIN employees e ON e.account_id = a.id WHERE e.id = $1), 'NONE')`, employeeID)
}

// accountStatusOfAccount reads the status by account id, for an account with no employee row.
func (h *httpEnv) accountStatusOfAccount(accountID string) string {
	h.t.Helper()
	return queryString(h.t, h.pool, `SELECT COALESCE((SELECT status::text FROM accounts WHERE id = $1), 'NONE')`, accountID)
}

func (h *httpEnv) historyCount(id string) int {
	h.t.Helper()
	return queryInt(h.t, h.pool, `SELECT count(*)::int FROM employee_status_history WHERE employee_id = $1`, id)
}

func (h *httpEnv) accountOf(employeeID string) string {
	h.t.Helper()
	return queryString(h.t, h.pool, `SELECT account_id FROM employees WHERE id = $1`, employeeID)
}

// scopedActorWith is scopedActor with the given permissions.
func (h *httpEnv) scopedActorWith(id string, perms []string, companyIDs ...string) string {
	h.t.Helper()
	h.seedScoped(id, companyIDs...)
	return h.tokenFor(id, perms...)
}

// waitForBlocked waits until n sessions of this database wait on a lock of any kind.
func (h *httpEnv) waitForBlocked(n int) {
	h.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		got := queryInt(h.t, h.pool, `SELECT count(*)::int FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'`)
		if got >= n {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	h.t.Fatalf("fewer than %d sessions wait on a lock", n)
}

// holdTx opens a transaction, runs lock in it, and returns the function that commits it.
func (h *httpEnv) holdTx(lock func(ctx context.Context, tx pgx.Tx) error) (release func()) {
	h.t.Helper()
	ctx := context.Background()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		h.t.Fatal(err)
	}
	h.t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if err := lock(ctx, tx); err != nil {
		h.t.Fatal(err)
	}
	return func() {
		if err := tx.Commit(ctx); err != nil {
			h.t.Fatal(err)
		}
	}
}

func (h *httpEnv) holdEmployeeRow(id string) func() {
	return h.holdTx(func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `SELECT 1 FROM employees WHERE id = $1 FOR UPDATE`, id)
		return err
	})
}

// async runs a request in a goroutine; the returned function waits for the answer.
func (h *httpEnv) async(token, id, to, reasonID string) func() *httptest.ResponseRecorder {
	var (
		wg  sync.WaitGroup
		rec *httptest.ResponseRecorder
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		rec = h.changeStatus(token, id, to, reasonID)
	}()
	return func() *httptest.ResponseRecorder { wg.Wait(); return rec }
}

func TestE_AC35_BothStatusRoutesAnswer401And403And404(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	reason := h.reason("T_REASON", true)
	wantError(t, h.do(http.MethodPost, statusPath(e.Id), "", map[string]any{"to_status": "SUSPENDED", "reason_id": reason}), http.StatusUnauthorized, "")
	wantError(t, h.do(http.MethodGet, historyPath(e.Id), "", nil), http.StatusUnauthorized, "")

	// employee:manage without employee:status:change cannot change a state (E-AC35).
	manager := h.token(platformrbac.EmployeeManage, platformrbac.EmployeeRead, platformrbac.CompanyAccessAll)
	wantError(t, h.changeStatus(manager, e.Id, "SUSPENDED", reason), http.StatusForbidden, "")
	if got := h.employeeStatus(e.Id); got != "ACTIVE" {
		t.Fatalf("status = %s, want ACTIVE after a refused change", got)
	}
	// The history needs employee:read.
	wantError(t, h.do(http.MethodGet, historyPath(e.Id), h.token(platformrbac.EmployeeStatusChange), nil), http.StatusForbidden, "")

	token := h.statusToken()
	wantError(t, h.changeStatus(token, missingID, "SUSPENDED", reason), http.StatusNotFound, "")
	wantError(t, h.do(http.MethodGet, historyPath(missingID), token, nil), http.StatusNotFound, "")
}

func TestE_AC9_AMoveWithAnActiveReasonWritesOneHistoryRowAndADeactivatedReasonAnswers422(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	token := h.statusToken()
	active, inactive := h.reason("T_ACTIVE", true), h.reason("T_OLD", false)
	before := h.historyCount(e.Id)

	wantError(t, h.changeStatus(token, e.Id, "SUSPENDED", inactive), http.StatusUnprocessableEntity, "")
	wantError(t, h.changeStatus(token, e.Id, "SUSPENDED", missingID), http.StatusUnprocessableEntity, "")
	// A reason of another list does not count.
	other := h.item("work_arrangement", "T_NOT_A_REASON", true)
	wantError(t, h.changeStatus(token, e.Id, "SUSPENDED", other), http.StatusUnprocessableEntity, "")
	if got, rows := h.employeeStatus(e.Id), h.historyCount(e.Id); got != "ACTIVE" || rows != before {
		t.Fatalf("after refused moves: status %s, history %d (was %d)", got, rows, before)
	}

	rec := h.changeStatus(token, e.Id, "SUSPENDED", active, "Cuti panjang tanpa upah")
	wantStatus(t, rec, http.StatusOK)
	var out contract.ResponseEmployee
	strictData(t, rec, &out)
	if out.Status != contract.EmployeeStatus("SUSPENDED") || out.Id != e.Id {
		t.Fatalf("response = %+v, want the employee in SUSPENDED", out)
	}
	if got := h.historyCount(e.Id); got != before+1 {
		t.Fatalf("history rows = %d, want %d", got, before+1)
	}
	line := h.lastActivity()
	for _, want := range []string{e.EmployeeNumber, e.Id, "ACTIVE", "SUSPENDED"} {
		if !strings.Contains(line, want) {
			t.Fatalf("activity line %q lacks %q", line, want)
		}
	}
	if strings.Contains(line, "Cuti panjang") {
		t.Fatalf("activity line %q holds the note", line)
	}
}

func TestE_AC7_TheServerRefusesEveryTransitionOfTheTableOfBR5WithA422(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	token := h.statusToken()
	reason := h.reason("T_REASON", true)
	allowed := map[string][]string{
		"DRAFT": {"PRE_ONBOARDING", "CANCELLED"}, "PRE_ONBOARDING": {"ACTIVE", "CANCELLED"},
		"ACTIVE": {"SUSPENDED", "OFFBOARDING"}, "SUSPENDED": {"ACTIVE", "OFFBOARDING"}, "OFFBOARDING": {"INACTIVE"},
	}
	states := []string{"DRAFT", "PRE_ONBOARDING", "ACTIVE", "SUSPENDED", "OFFBOARDING", "INACTIVE", "CANCELLED"}
	history := h.historyCount(e.Id)
	for _, from := range states {
		for _, to := range states {
			if slices.Contains(allowed[from], to) {
				continue
			}
			mustExec(t, h.pool, `UPDATE employees SET status = $2::employee_status WHERE id = $1`, e.Id, from)
			rec := h.changeStatus(token, e.Id, to, reason)
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("%s to %s = %d, want 422; body %s", from, to, rec.Code, rec.Body.String())
			}
			if got := h.employeeStatus(e.Id); got != from {
				t.Fatalf("%s to %s left the status %s", from, to, got)
			}
		}
	}
	if got := h.historyCount(e.Id); got != history {
		t.Fatalf("history rows = %d, want %d: a refused move writes none", got, history)
	}
}

func TestE_AC8_TwoMovesOfTheSameEmployeeAtTheSameTimeLeaveOneWinnerAndOneHistoryRow(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	token := h.statusToken()
	reason := h.reason("T_REASON", true)
	before := h.historyCount(e.Id)

	// Both requests read ACTIVE, then wait on the row that this test holds. The first one that gets the row wins.
	release := h.holdEmployeeRow(e.Id)
	suspend := h.async(token, e.Id, "SUSPENDED", reason)
	offboard := h.async(token, e.Id, "OFFBOARDING", reason)
	h.waitForBlocked(2)
	release()
	a, b := suspend(), offboard()

	codes := []int{a.Code, b.Code}
	slices.Sort(codes)
	if !slices.Equal(codes, []int{http.StatusOK, http.StatusConflict}) {
		t.Fatalf("answers = %d and %d, want one 200 and one 409; bodies %s | %s", a.Code, b.Code, a.Body.String(), b.Body.String())
	}
	if got := h.historyCount(e.Id); got != before+1 {
		t.Fatalf("history rows = %d, want %d: one winner writes one row", got, before+1)
	}
}

func TestE_AC1_ASuspendedAccountLeavesTheEmployeeWithItsNumberAndItsOneAccount(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	account := h.accountOf(e.Id)
	h.moved(h.statusToken(), e.Id, "SUSPENDED", h.reason("T_REASON", true))

	if got := queryString(t, h.pool, `SELECT employee_number FROM employees WHERE id = $1`, e.Id); got != e.EmployeeNumber {
		t.Fatalf("number = %s, want %s", got, e.EmployeeNumber)
	}
	if got := queryInt(t, h.pool, `SELECT count(*)::int FROM employees WHERE account_id = $1`, account); got != 1 {
		t.Fatalf("employees on the account = %d, want 1", got)
	}
	if got := h.accountStatus(e.Id); got != "SUSPENDED" {
		t.Fatalf("account status = %s, want SUSPENDED", got)
	}
}

func TestE_AC19_ASuspendedEmployeeLosesTheSessionsOfItsAccount(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	account := h.accountOf(e.Id)
	dbtestSession(t, h, account)

	h.moved(h.statusToken(), e.Id, "SUSPENDED", h.reason("T_REASON", true))

	if got := h.accountStatus(e.Id); got != "SUSPENDED" {
		t.Fatalf("account status = %s, want SUSPENDED", got)
	}
	if got := queryInt(t, h.pool, `SELECT count(*)::int FROM refresh_tokens WHERE account_id = $1 AND revoked_at IS NULL`, account); got != 0 {
		t.Fatalf("%d live refresh tokens remain, want 0", got)
	}
	if got := queryInt(t, h.pool, `SELECT count(*)::int FROM accounts WHERE id = $1 AND sessions_revoked_at IS NOT NULL`, account); got != 1 {
		t.Fatal("the revocation time of the account is not stamped")
	}
}

// dbtestSession gives the account one live refresh token.
func dbtestSession(t *testing.T, h *httpEnv, accountID string) {
	t.Helper()
	mustExec(t, h.pool, `INSERT INTO refresh_tokens (id, jti, family_id, account_id, expires_at)
		VALUES ('rt-emp-'||$1::text, 'rt-emp-'||$1::text, left(replace($1::text, '-', ''), 32), $1::text, (now() AT TIME ZONE 'UTC') + interval '1 hour')`, accountID)
}

func TestE_AC20_ASuspendedEmployeeThatReturnsToActiveKeepsThePasswordHash(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	token := h.statusToken()
	reason := h.reason("T_REASON", true)
	account := h.accountOf(e.Id)
	hash := queryString(t, h.pool, `SELECT password FROM accounts WHERE id = $1`, account)

	h.moved(token, e.Id, "SUSPENDED", reason)
	out := h.moved(token, e.Id, "ACTIVE", reason)

	if h.accountStatus(e.Id) != "ACTIVE" || out.Account == nil || out.Account.Status != contract.Status("ACTIVE") {
		t.Fatalf("account = %+v (%s), want ACTIVE", out.Account, h.accountStatus(e.Id))
	}
	if got := queryString(t, h.pool, `SELECT password FROM accounts WHERE id = $1`, account); got != hash {
		t.Fatal("the password hash changed")
	}
}

func TestE_AC21_AnEmployeeThatBecomesInactiveKeepsASuspendedAccount(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	token := h.statusToken()
	reason := h.reason("T_REASON", true)

	h.moved(token, e.Id, "OFFBOARDING", reason)
	if got := h.accountStatus(e.Id); got != "SUSPENDED" {
		t.Fatalf("account status in OFFBOARDING = %s, want SUSPENDED", got)
	}
	h.moved(token, e.Id, "INACTIVE", reason)
	if got := h.accountStatus(e.Id); got != "SUSPENDED" {
		t.Fatalf("account status in INACTIVE = %s, want SUSPENDED", got)
	}
	// INACTIVE is final (BR7).
	wantError(t, h.changeStatus(token, e.Id, "ACTIVE", reason), http.StatusUnprocessableEntity, "")
}

// AC20 and the period (BR37): a SUSPENDED employee has no running period; the move back to ACTIVE starts one.
func TestE_AC20_TheMoveToSuspendedEndsThePasswordPeriodAndTheMoveBackStartsIt(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	token := h.statusToken()
	reason := h.reason("T_REASON", true)

	if since, _ := h.periodOf(e.Id); since == nil {
		t.Fatal("the new ACTIVE account has no period")
	}
	h.moved(token, e.Id, "SUSPENDED", reason)
	if since, _ := h.periodOf(e.Id); since != nil {
		t.Fatalf("period while SUSPENDED = %v, want none", since)
	}
	h.moved(token, e.Id, "ACTIVE", reason)
	if since, locked := h.periodOf(e.Id); since == nil || locked {
		t.Fatalf("period after the move back = %v locked %v, want a new period", since, locked)
	}
}

// AC80: an account marked by BR37 stays disabled when the employee moves to SUSPENDED and back to ACTIVE. HR must
// use the reactivation action. The mark stays and no period starts.
func TestE_AC80_AMoveBackToActiveDoesNotClearTheMarkOfTheDeadline(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	token := h.statusToken()
	reason := h.reason("T_REASON", true)
	account := h.accountOf(e.Id)
	mustExec(t, h.pool, `UPDATE accounts SET status = 'SUSPENDED', locked_for_default_password_at = now(), default_password_since = NULL WHERE id = $1`, account)

	h.moved(token, e.Id, "SUSPENDED", reason)
	out := h.moved(token, e.Id, "ACTIVE", reason)

	if got := h.employeeStatus(e.Id); got != "ACTIVE" {
		t.Fatalf("employee status = %s, want ACTIVE", got)
	}
	since, locked := h.periodOf(e.Id)
	if got := h.accountStatus(e.Id); got != "SUSPENDED" || !locked || since != nil {
		t.Fatalf("account = %s locked %v period %v, want SUSPENDED, marked, no period", got, locked, since)
	}
	if out.Account == nil || out.Account.LockedForDefaultPassword == nil || !*out.Account.LockedForDefaultPassword {
		t.Fatalf("the reply account = %+v, want locked_for_default_password true", out.Account)
	}
}

// The move to INACTIVE keeps the resign date valid (the CHECK of data.md): a move that leaves OFFBOARDING never
// clears it.
func TestE_AC21_TheMoveToInactiveKeepsTheResignDate(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	token := h.statusToken()
	reason := h.reason("T_REASON", true)

	h.moved(token, e.Id, "OFFBOARDING", reason)
	mustExec(t, h.pool, `UPDATE employees SET resign_date = join_date WHERE id = $1`, e.Id)
	h.moved(token, e.Id, "INACTIVE", reason)

	if got := queryString(t, h.pool, `SELECT resign_date::text FROM employees WHERE id = $1`, e.Id); got != e.JoinDate.Format(time.DateOnly) {
		t.Fatalf("resign_date = %s, want %s", got, e.JoinDate.Format(time.DateOnly))
	}
	if got := h.employeeStatus(e.Id); got != "INACTIVE" {
		t.Fatalf("status = %s, want INACTIVE", got)
	}
}

func TestE_AC22_ACancelledEmployeeThatWasNeverActiveLosesItsAccount(t *testing.T) {
	h := newHTTPEnv(t)
	in := h.bodyOf("Budi Santoso", h.companyMDL, h.locMDL, "2027-01-05")
	e := h.created(in)
	if e.Status != contract.EmployeeStatus("PRE_ONBOARDING") {
		t.Fatalf("status = %s, want PRE_ONBOARDING", e.Status)
	}
	account := h.accountOf(e.Id)

	out := h.moved(h.statusToken(), e.Id, "CANCELLED", h.reason("T_REASON", true))

	if out.Status != contract.EmployeeStatus("CANCELLED") || out.Account != nil {
		t.Fatalf("response = status %s account %+v, want CANCELLED and no account", out.Status, out.Account)
	}
	if got := queryInt(t, h.pool, `SELECT count(*)::int FROM employees WHERE id = $1 AND account_id IS NULL`, e.Id); got != 1 {
		t.Fatal("employees.account_id is not null")
	}
	if got := queryInt(t, h.pool, `SELECT count(*)::int FROM accounts WHERE id = $1`, account); got != 0 {
		t.Fatal("the account still exists")
	}
	if got := queryInt(t, h.pool, `SELECT count(*)::int FROM users WHERE account_id = $1`, account); got != 0 {
		t.Fatal("the profile of the account still exists")
	}
}

// Attendance plan N11 (data.md → Account deletion policy): an account with an attendance device row is never deleted.
// The cancel answers 409 ACCOUNT_HAS_HISTORY and rolls back: the status, the link, and the account stay.
func TestACancelOfAnEmployeeWhoseAccountHasAttendanceHistoryAnswers409AndChangesNothing(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.bodyOf("Budi Santoso", h.companyMDL, h.locMDL, "2027-01-05"))
	account := h.accountOf(e.Id)
	mustExec(t, h.pool, `INSERT INTO attendance_devices (account_id, device_hash) VALUES ($1, decode(repeat('cd', 32), 'hex'))`, account)

	wantError(t, h.changeStatus(h.statusToken(), e.Id, "CANCELLED", h.reason("T_REASON", true)), http.StatusConflict, "ACCOUNT_HAS_HISTORY")

	if got := h.employeeStatus(e.Id); got != "PRE_ONBOARDING" {
		t.Fatalf("status = %s, want PRE_ONBOARDING after the refused cancel", got)
	}
	if got := queryInt(t, h.pool, `SELECT count(*)::int FROM employees WHERE id = $1 AND account_id = $2`, e.Id, account); got != 1 {
		t.Fatal("the employee lost the link to the account")
	}
	if got := queryInt(t, h.pool, `SELECT count(*)::int FROM accounts WHERE id = $1`, account); got != 1 {
		t.Fatal("the account was deleted")
	}
	if got := queryInt(t, h.pool, `SELECT count(*)::int FROM employee_status_history WHERE employee_id = $1 AND to_status = 'CANCELLED'`, e.Id); got != 0 {
		t.Fatal("a refused cancel wrote a history row")
	}
}

func TestE_AC15_AMoveToActiveChecksTheRequiredFieldsAgain(t *testing.T) {
	h := newHTTPEnv(t)
	token := h.statusToken()
	reason := h.reason("T_REASON", true)

	// The create runs with an empty list, so an employee with no phone exists. Then the list gains the phone.
	h.setSetting("employee.required_fields", `{"fields":[]}`)
	in := h.bodyOf("Budi Santoso", h.companyMDL, h.locMDL, "2027-01-05")
	in.Phone = nil
	e := h.created(in)
	h.setSetting("employee.required_fields", `{"fields":["phone"]}`)

	rec := h.changeStatus(token, e.Id, "ACTIVE", reason)
	wantError(t, rec, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	if got := issueFields(t, rec); !slices.Equal(got, []string{"phone"}) {
		t.Fatalf("issue fields = %v, want [phone]", got)
	}
	if got := h.employeeStatus(e.Id); got != "PRE_ONBOARDING" {
		t.Fatalf("status = %s, want PRE_ONBOARDING", got)
	}

	wantStatus(t, h.patch(h.managerToken(), e.Id, `{"phone":"081234567890"}`), http.StatusOK)
	out := h.moved(token, e.Id, "ACTIVE", reason)
	if out.Status != contract.EmployeeStatus("ACTIVE") || h.accountStatus(e.Id) != "ACTIVE" {
		t.Fatalf("status = %s, account = %s, want ACTIVE for both", out.Status, h.accountStatus(e.Id))
	}
}

func TestE_AC27_AnActorCannotChangeTheStateOfTheEmployeeThatOwnsItsAccount(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	account := h.accountOf(e.Id)
	// The create started the password period (BR37); the password change ends it with the flag (the CHECK of 00035).
	mustExec(t, h.pool, `UPDATE accounts SET must_change_password = false, default_password_since = NULL WHERE id = $1`, account)
	token := h.tokenFor(account, platformrbac.EmployeeRead, platformrbac.EmployeeStatusChange, platformrbac.CompanyAccessAll)

	wantError(t, h.changeStatus(token, e.Id, "SUSPENDED", h.reason("T_REASON", true)), http.StatusForbidden, "")
	if got := h.employeeStatus(e.Id); got != "ACTIVE" {
		t.Fatalf("status = %s, want ACTIVE", got)
	}
}

func TestE_AC24_AMoveAndTheHistoryOfAnEmployeeOutsideTheCompanyListAnswer404(t *testing.T) {
	h := newHTTPEnv(t)
	other := h.created(h.bodyOf("Citra", h.companyFLB, h.locFLB, "2026-12-22"))
	token := h.scopedActorWith("scoped", []string{platformrbac.EmployeeRead, platformrbac.EmployeeStatusChange}, h.companyMDL)
	before := h.historyCount(other.Id)

	wantError(t, h.changeStatus(token, other.Id, "SUSPENDED", h.reason("T_REASON", true)), http.StatusNotFound, "")
	wantError(t, h.do(http.MethodGet, historyPath(other.Id), token, nil), http.StatusNotFound, "")
	if got, rows := h.employeeStatus(other.Id), h.historyCount(other.Id); got != "ACTIVE" || rows != before {
		t.Fatalf("status %s, history %d, want ACTIVE and %d", got, rows, before)
	}
}

func TestE_AC_ADuringActAsAMoveAnswers403ActAsBlockedAndChangesNothing(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	reason := h.reason("T_REASON", true)

	div := queryString(t, h.pool, `INSERT INTO divisions (id, name, slug, updated_at) VALUES (gen_random_uuid()::text, 'Actas Div', 'actas-div', now()) RETURNING id`)
	pos := queryString(t, h.pool, `INSERT INTO positions (id, name, slug, rank, is_system, updated_at) VALUES (gen_random_uuid()::text, 'Actas Pos', 'actas-pos', 20, false, now()) RETURNING id`)
	perms := []string{platformrbac.EmployeeRead, platformrbac.EmployeeStatusChange, platformrbac.CompanyAccessAll}
	role := queryString(t, h.pool, `INSERT INTO roles (id, slug, division_id, position_id, permissions, updated_at)
		VALUES (gen_random_uuid()::text, 'actas-role', $1, $2, $3::text[], now()) RETURNING id`, div, pos, perms)
	target := queryString(t, h.pool, `INSERT INTO accounts (id, email, password, status, role_id, updated_at)
		VALUES (gen_random_uuid()::text, 'actas-target@test.local', 'x', 'ACTIVE'::"STATUS", $1, now()) RETURNING id`, role)
	mustExec(t, h.pool, `INSERT INTO users (id, account_id, first_name, updated_at) VALUES (gen_random_uuid()::text, $1, 'Target', now())`, target)

	// A system Jabatan may act as any account (BR4); the reset of the next test seeds the position again.
	mustExec(t, h.pool, `UPDATE positions SET is_system = true WHERE id = 'pos'`)
	// The access token of an act-as session carries the refresh family of the real actor ("acc").
	dbtest.SeedRefreshToken(t, h.pool, "rt-actas", "acc", "accfamily", time.Hour, false)
	session, _, err := h.actAs.Start(context.Background(), "acc", target, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	tok, err := h.tokens.EncryptAccess(auth.AccessClaims{
		Sub: target, Role: "r", Perms: perms, Email: "actas-target@test.local", Fid: "accfamily",
		Act: &auth.ActClaim{Sub: "acc", Email: "acc@example.test", SID: session.SID},
	}, auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute), ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}

	history := h.historyCount(e.Id)
	wantError(t, h.changeStatus(tok, e.Id, "SUSPENDED", reason), http.StatusForbidden, "ACT_AS_BLOCKED")
	if got, rows := h.employeeStatus(e.Id), h.historyCount(e.Id); got != "ACTIVE" || rows != history {
		t.Fatalf("status %s, history %d, want ACTIVE and %d", got, rows, history)
	}
}

func TestE_AC_TheStatusBodyIsValidatedByTheContract(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	token := h.statusToken()
	reason := h.reason("T_REASON", true)
	for name, body := range map[string]map[string]any{
		"no reason":      {"to_status": "SUSPENDED"},
		"no target":      {"reason_id": reason},
		"unknown state":  {"to_status": "FIRED", "reason_id": reason},
		"reason not id":  {"to_status": "SUSPENDED", "reason_id": "x"},
		"long note":      {"to_status": "SUSPENDED", "reason_id": reason, "note": strings.Repeat("a", 501)},
		"extra key":      {"to_status": "SUSPENDED", "reason_id": reason, "account_status": "ACTIVE"},
		"employee field": {"to_status": "SUSPENDED", "reason_id": reason, "employee_number": "X"},
	} {
		rec := h.do(http.MethodPost, statusPath(e.Id), token, body)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%s: status = %d, want 422; body %s", name, rec.Code, rec.Body.String())
		}
	}
	if got := h.employeeStatus(e.Id); got != "ACTIVE" {
		t.Fatalf("status = %s, want ACTIVE", got)
	}
}

// L381: the move takes the employee row (step 3) and the account session lock (step 4) and waits for each.
func TestL381_AMoveWaitsForTheEmployeeRowAndForTheSessionLockOfTheAccountAndThenFinishes(t *testing.T) {
	for name, hold := range map[string]func(h *httpEnv, id string) func(){
		"the employee row": func(h *httpEnv, id string) func() { return h.holdEmployeeRow(id) },
		"the session lock": func(h *httpEnv, id string) func() {
			account := h.accountOf(id)
			return h.holdTx(func(ctx context.Context, tx pgx.Tx) error { return accountadmin.LockSessions(ctx, tx, account) })
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHTTPEnv(t)
			e := h.created(h.body())
			token := h.statusToken()
			reason := h.reason("T_REASON", true)

			release := hold(h, e.Id)
			answer := h.async(token, e.Id, "SUSPENDED", reason)
			h.waitForBlocked(1)
			time.Sleep(200 * time.Millisecond)
			if got := h.employeeStatus(e.Id); got != "ACTIVE" {
				t.Fatalf("status = %s while %s is held, want ACTIVE", got, name)
			}
			release()
			rec := answer()
			wantStatus(t, rec, http.StatusOK)
			if got := h.employeeStatus(e.Id); got != "SUSPENDED" {
				t.Fatalf("status = %s after the release, want SUSPENDED", got)
			}
		})
	}
}

func TestE_AC_TheStatusHistoryListsEveryMoveNewestFirstWithReasonNoteAndActor(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	token := h.statusToken()
	reason := h.reason("T_REASON", true)
	wantStatus(t, h.changeStatus(token, e.Id, "SUSPENDED", reason, "Cuti panjang"), http.StatusOK)

	rec := h.do(http.MethodGet, historyPath(e.Id), token, nil)
	wantStatus(t, rec, http.StatusOK)
	var out contract.ResponseEmployeeStatusHistory
	strictData(t, rec, &out)
	if len(out.Items) != 2 {
		t.Fatalf("items = %d, want 2 (create and move)", len(out.Items))
	}
	newest, oldest := out.Items[0], out.Items[1]
	if newest.FromStatus != "ACTIVE" || newest.ToStatus != "SUSPENDED" || newest.Reason.Id != reason || newest.Reason.Name != "T_REASON" ||
		newest.Note == nil || *newest.Note != "Cuti panjang" || newest.ActorName == "" ||
		newest.ActorName != queryString(t, h.pool, `SELECT email FROM accounts WHERE id = 'acc'`) {
		t.Fatalf("newest = %+v, want ACTIVE to SUSPENDED with the reason, the note, and the actor", newest)
	}
	if oldest.FromStatus != "DRAFT" || oldest.ToStatus != "ACTIVE" || oldest.Reason.Name != "Karyawan dibuat" {
		t.Fatalf("oldest = %+v, want the create row DRAFT to ACTIVE", oldest)
	}
}

func TestS17_TheStatusHistoryRefusesUpdateAndDelete(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	ctx := context.Background()
	for _, sql := range []string{
		`UPDATE employee_status_history SET note = 'x' WHERE employee_id = $1`,
		`DELETE FROM employee_status_history WHERE employee_id = $1`,
	} {
		_, err := h.pool.Exec(ctx, sql, e.Id)
		if err == nil || !strings.Contains(err.Error(), "append-only") {
			t.Fatalf("%q: err = %v, want the append-only refusal", sql, err)
		}
	}
	if got := h.historyCount(e.Id); got != 1 {
		t.Fatalf("history rows = %d, want 1", got)
	}
}
