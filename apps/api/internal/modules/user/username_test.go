package user_test

import (
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// T42, AC130, AB36, AB37 (employee BR58, BR59): the HR change of a username.

func usernamePath(id string) string { return base + "/" + id + "/username" }

func (e *env) addUsername(accountID, username string) {
	e.t.Helper()
	e.exec(`INSERT INTO login_identifiers (identifier, kind, account_id) VALUES ($1, 'USERNAME', $2)`, username, accountID)
}

func (e *env) activeUsername(accountID string) string {
	e.t.Helper()
	return queryOne[string](e, `SELECT COALESCE((SELECT identifier FROM login_identifiers WHERE account_id = $1 AND kind = 'USERNAME' AND retired_at IS NULL), '')`, accountID)
}

// AC130: HR sets a username. No interval applies, username_changed_at does not move, the old row is retired, the
// sessions of the account end, and one activity line exists that holds no name.
func TestAC130_HRChangesAUsernameWithNoLimit(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	acc := e.account(1, "ACTIVE", roleRegular, "Budi")
	e.addUsername(acc, "budi")
	e.refreshToken(acc, "fam-b")
	e.exec(`UPDATE accounts SET username_changed_at = now() - interval '1 hour' WHERE id = $1`, acc)
	before := queryOne[string](e, `SELECT username_changed_at::text FROM accounts WHERE id = $1`, acc)

	d := data(t, e.do(http.MethodPost, usernamePath(acc), e.superToken(), map[string]any{"username": " Budi01 "}), 200)
	if d["success"] != true || len(d) != 1 {
		t.Fatalf("data = %v, want only success:true", d)
	}
	// A second change at once is allowed: HR has no interval.
	wantStatus(t, e.do(http.MethodPost, usernamePath(acc), e.superToken(), map[string]any{"username": "budi02"}), 200)

	if e.activeUsername(acc) != "budi02" {
		t.Fatalf("active username = %q, want budi02", e.activeUsername(acc))
	}
	if got := queryOne[int](e, `SELECT count(*)::int FROM login_identifiers WHERE account_id = $1 AND kind = 'USERNAME' AND retired_at IS NOT NULL`, acc); got != 2 {
		t.Fatalf("retired rows = %d, want 2 (budi and budi01)", got)
	}
	if after := queryOne[string](e, `SELECT username_changed_at::text FROM accounts WHERE id = $1`, acc); after != before {
		t.Fatalf("username_changed_at moved from %s to %s", before, after)
	}
	if e.liveTokens(acc) != 0 {
		t.Fatal("the sessions of the account stay live")
	}
	rows := e.activityRows()
	if len(rows) != 2 || rows[0] != email(accSuper)+"|UPDATE|User username changed (hr): "+acc {
		t.Fatalf("activity = %q", rows)
	}
	if strings.Contains(strings.Join(rows, " "), "budi0") {
		t.Fatal("the activity log holds a username")
	}
}

// BR59 item 3: the same value as the current one is 200 and changes nothing.
func TestAC130_TheSameValueChangesNothing(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	acc := e.account(1, "ACTIVE", roleRegular, "Budi")
	e.addUsername(acc, "budi")
	e.refreshToken(acc, "fam-b")
	wantStatus(t, e.do(http.MethodPost, usernamePath(acc), e.superToken(), map[string]any{"username": "BUDI"}), 200)
	if len(e.activityRows()) != 0 || e.liveTokens(acc) != 1 {
		t.Fatal("an unchanged name wrote a line or revoked a session")
	}
}

// d11b-F1, AC133 last sentence: an account with no active username (left out by the backfill) gets its first one.
func TestAC130_AnAccountWithNoUsernameGetsItsFirstOne(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	acc := e.account(1, "ACTIVE", roleRegular, "Budi")
	wantStatus(t, e.do(http.MethodPost, usernamePath(acc), e.superToken(), map[string]any{"username": "budi"}), 200)
	if e.activeUsername(acc) != "budi" {
		t.Fatalf("active username = %q, want budi", e.activeUsername(acc))
	}
}

// AC130: the own account answers 403, an act-as token answers 403, and a missing account answers 404.
func TestAC130_OwnAccountActAsAndUnknownAccount(t *testing.T) {
	e := newEnv(t)
	tok := e.actAsWorld()
	other := e.account(1, "ACTIVE", roleRegular, "Other")
	e.addUsername(other, "other")

	wantError(t, e.do(http.MethodPost, usernamePath(accSuper), e.superToken(), map[string]any{"username": "abc01"}), 403, "ForbiddenError", "FORBIDDEN", "Tidak dapat mengelola akun sendiri")
	wantError(t, e.do(http.MethodPost, usernamePath(other), tok, map[string]any{"username": "other01"}), 403, "ForbiddenError", "ACT_AS_BLOCKED", "")
	if e.activeUsername(other) != "other" {
		t.Fatal("an act-as token changed the username")
	}
	wantError(t, e.do(http.MethodPost, usernamePath(missing), e.superToken(), map[string]any{"username": "abc01"}), 404, "NotFoundError", "NOT_FOUND", "")
}

// AC130, AB36: a name that another account holds or retired, in any case, answers 409; a wrong format answers 422.
func TestAC130_TakenRetiredAndWrongFormat(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	acc := e.account(1, "ACTIVE", roleRegular, "Budi")
	other := e.account(2, "ACTIVE", roleRegular, "Andi")
	e.addUsername(acc, "budi")
	e.addUsername(other, "andi")
	e.exec(`INSERT INTO login_identifiers (identifier, kind, account_id, retired_at) VALUES ('oldandi', 'USERNAME', $1, now())`, other)

	for _, name := range []string{"andi", "ANDI", "OldAndi"} {
		wantError(t, e.do(http.MethodPost, usernamePath(acc), e.superToken(), map[string]any{"username": name}), 409, "ConflictError", "USERNAME_TAKEN", "")
	}
	for _, bad := range []string{"a@b", "ab", "9abc", "abc def", "a-b-c", strings.Repeat("a", 31)} {
		wantError(t, e.do(http.MethodPost, usernamePath(acc), e.superToken(), map[string]any{"username": bad}), 422, "ValidationError", "VALIDATION_ERROR", "")
	}
	if e.activeUsername(acc) != "budi" || len(e.activityRows()) != 0 {
		t.Fatal("a refused change left a trace")
	}
}

// AC127: a name with the shape of a generated employee number is refused with 422.
func TestAC127_AGeneratedNumberShapeIsRefused(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	e.exec(`INSERT INTO companies (id, code, legal_name, updated_at) VALUES ('co-shape', 'MDL', 'Company', now()) ON CONFLICT (id) DO NOTHING`)
	acc := e.account(1, "ACTIVE", roleRegular, "Budi")
	e.addUsername(acc, "budi")
	for _, name := range []string{"mdl202612220001", "MDL202612220001"} {
		wantError(t, e.do(http.MethodPost, usernamePath(acc), e.superToken(), map[string]any{"username": name}), 422, "ValidationError", "VALIDATION_ERROR", "")
	}
	if e.activeUsername(acc) != "budi" {
		t.Fatal("a refused change moved the username")
	}
}

// BR59 company scope (ADR 0035): an account outside the company access list of the actor answers 404. An account
// with an empty list is outside the scope of every actor without the all scope. An actor with the all scope
// changes both.
func TestAC130_CompanyScopeAnswers404(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	for id, code := range map[string]string{"co-managed": "CM", "co-other": "CX"} {
		e.exec(`INSERT INTO companies (id, code, legal_name, updated_at) VALUES ($1::text, $2::text, 'Company', now()) ON CONFLICT (id) DO NOTHING`, id, code)
	}
	linked := e.account(1, "ACTIVE", roleRegular, "Linked")
	e.addUsername(linked, "linked")
	free := e.account(2, "ACTIVE", roleRegular, "Free")
	e.addUsername(free, "free")
	e.exec(`INSERT INTO account_companies (account_id, company_id) VALUES ($1, 'co-other')`, linked)
	e.exec(`INSERT INTO account_companies (account_id, company_id) VALUES ($1, 'co-managed')`, accActor)
	scoped := e.scopedToken(accActor, false, rbac.UserRead, rbac.UserCreate, rbac.UserUpdate)

	wantError(t, e.do(http.MethodPost, usernamePath(linked), scoped, map[string]any{"username": "linked01"}), 404, "NotFoundError", "NOT_FOUND", "")
	wantError(t, e.do(http.MethodPost, usernamePath(free), scoped, map[string]any{"username": "free01"}), 404, "NotFoundError", "NOT_FOUND", "")
	if e.activeUsername(linked) != "linked" || e.activeUsername(free) != "free" {
		t.Fatal("an out-of-scope change moved the username")
	}
	e.exec(`INSERT INTO account_companies (account_id, company_id) VALUES ($1, 'co-managed')`, linked)
	wantStatus(t, e.do(http.MethodPost, usernamePath(linked), scoped, map[string]any{"username": "linked01"}), 200)
	wantStatus(t, e.do(http.MethodPost, usernamePath(free), e.superToken(), map[string]any{"username": "free01"}), 200)
}

// AB37: two accounts get one name at once from HR. One call answers 200, the other 409, and one row exists.
func TestAB37_TwoParallelChangesOfOneNameGiveOneWinner(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	first := e.account(1, "ACTIVE", roleRegular, "Budi")
	second := e.account(2, "ACTIVE", roleRegular, "Andi")
	e.addUsername(first, "budi")
	e.addUsername(second, "andi")

	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for _, id := range []string{first, second} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- e.do(http.MethodPost, usernamePath(id), e.superToken(), map[string]any{"username": "samename"}).Code
		}()
	}
	wg.Wait()
	close(codes)
	var ok, conflict int
	for code := range codes {
		switch code {
		case http.StatusOK:
			ok++
		case http.StatusConflict:
			conflict++
		default:
			t.Fatalf("status = %d, want 200 or 409", code)
		}
	}
	if ok != 1 || conflict != 1 {
		t.Fatalf("200s = %d, 409s = %d, want one of each", ok, conflict)
	}
	if got := queryOne[int](e, `SELECT count(*)::int FROM login_identifiers WHERE identifier = 'samename'`); got != 1 {
		t.Fatalf("rows of the name = %d, want 1", got)
	}
}

// BR58: the detail and the list reply hold the active username.
func TestAC130_TheRepliesHoldTheUsername(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	acc := e.account(1, "ACTIVE", roleRegular, "Budi")
	e.addUsername(acc, "budi")
	d := data(t, e.do(http.MethodGet, base+"/"+acc, e.superToken(), nil), 200)
	if d["username"] != "budi" {
		t.Fatalf("detail username = %v, want budi", d["username"])
	}
	list := data(t, e.do(http.MethodGet, base+"?search=Budi", e.superToken(), nil), 200)
	items, _ := list["items"].([]any)
	if len(items) == 0 {
		t.Fatalf("list = %v", list)
	}
	if first, _ := items[0].(map[string]any); first["username"] != "budi" {
		t.Fatalf("list username = %v, want budi", first["username"])
	}
}
