package settings_test

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// T08, S11: a replay with the same key returns the first result and writes no second row.
func TestReplayOfACompanyCreateReturnsTheFirstResultWithOneRow(t *testing.T) {
	e := newEnv(t)
	admin := e.staff(rbac.MasterDataManage, rbac.CompanyAccessAll)
	body := e.companyBody("T01", "Test Co")

	first := e.do("POST", base+"/companies", admin.Token, body)
	second := e.do("POST", base+"/companies", admin.Token, body)

	wantStatus(t, first, http.StatusCreated)
	wantStatus(t, second, http.StatusCreated)
	if data(t, first)["id"] != data(t, second)["id"] {
		t.Fatalf("replay id = %v, want %v", data(t, second)["id"], data(t, first)["id"])
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM companies`); n != 1 {
		t.Fatalf("companies = %d, want 1", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM settings_requests WHERE account_id = $1`, admin.ID); n != 1 {
		t.Fatalf("settings_requests = %d, want 1", n)
	}
	if log := e.activityLog(); len(log) != 1 {
		t.Fatalf("activity log = %v, want one entry for the first run only", log)
	}
}

func TestTheSameKeyWithAnotherBodyAnswers409(t *testing.T) {
	e := newEnv(t)
	admin := e.staff(rbac.MasterDataManage, rbac.CompanyAccessAll)
	body := e.companyBody("T01", "Test Co")
	wantStatus(t, e.do("POST", base+"/companies", admin.Token, body), http.StatusCreated)

	body["legal_name"] = "Another Name"
	rec := e.do("POST", base+"/companies", admin.Token, body)

	wantError(t, rec, http.StatusConflict, "IDEMPOTENCY_KEY_REUSED")
	if name := queryString(t, e.pool, `SELECT legal_name FROM companies WHERE code = 'T01'`); name != "Test Co" {
		t.Fatalf("legal_name = %q, the first result stays", name)
	}
}

func TestTheSameKeyOnAnotherOperationAnswers409(t *testing.T) {
	e := newEnv(t)
	admin := e.staff(rbac.MasterDataManage, rbac.CompanyAccessAll)
	key := e.newKey()
	wantStatus(t, e.do("POST", base+"/companies", admin.Token, map[string]any{
		"code": "T01", "legal_name": "Test Co", "idempotency_key": key,
	}), http.StatusCreated)

	rec := e.do("POST", base+"/reference-lists/employee_type/items", admin.Token, map[string]any{
		"code": "T01", "name": "Test Co", "sort_order": 1, "idempotency_key": key,
	})

	wantError(t, rec, http.StatusConflict, "IDEMPOTENCY_KEY_REUSED")
}

// The key is per actor: another account with the same key runs its own request.
func TestTheSameKeyOfAnotherActorIsAnotherRequest(t *testing.T) {
	e := newEnv(t)
	one := e.staff(rbac.MasterDataManage, rbac.CompanyAccessAll)
	two := e.staff(rbac.MasterDataManage, rbac.CompanyAccessAll)
	key := e.newKey()
	body := func(code string) map[string]any {
		return map[string]any{"code": code, "legal_name": "Test Co", "idempotency_key": key}
	}

	wantStatus(t, e.do("POST", base+"/companies", one.Token, body("T01")), http.StatusCreated)
	wantStatus(t, e.do("POST", base+"/companies", two.Token, body("T02")), http.StatusCreated)

	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM companies`); n != 2 {
		t.Fatalf("companies = %d, want 2", n)
	}
}

func TestKeysThatDifferInCaseAreTheSameKey(t *testing.T) {
	e := newEnv(t)
	admin := e.staff(rbac.MasterDataManage, rbac.CompanyAccessAll)
	body := e.companyBody("T01", "Test Co")
	first := e.do("POST", base+"/companies", admin.Token, body)
	wantStatus(t, first, http.StatusCreated)

	upper := map[string]any{}
	for k, v := range body {
		upper[k] = v
	}
	upper["idempotency_key"] = upperASCII(body["idempotency_key"].(string))
	second := e.do("POST", base+"/companies", admin.Token, upper)

	wantStatus(t, second, http.StatusCreated)
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM companies`); n != 1 {
		t.Fatalf("companies = %d, want 1", n)
	}
}

func upperASCII(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			b[i] = c - 'a' + 'A'
		}
	}
	return string(b)
}

// A failed first request stores no key, so a retry with the same key runs again.
func TestAFailedRequestLeavesTheKeyFree(t *testing.T) {
	e := newEnv(t)
	admin := e.staff(rbac.MasterDataManage, rbac.CompanyAccessAll)
	e.company("T01", "Existing", true)
	body := e.companyBody("T01", "Duplicate")

	wantError(t, e.do("POST", base+"/companies", admin.Token, body), http.StatusConflict, "")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM settings_requests`); n != 0 {
		t.Fatalf("settings_requests = %d, want 0 after a failed request", n)
	}
}

// T08: the same key sent in parallel writes one row. The lock serializes them; the others replay.
func TestParallelRequestsWithTheSameKeyWriteOneRow(t *testing.T) {
	e := newEnv(t)
	admin := e.staff(rbac.MasterDataManage, rbac.CompanyAccessAll)
	body := e.companyBody("T01", "Test Co")

	const callers = 16
	recs := make([]*httptest.ResponseRecorder, callers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range recs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			recs[i] = doOn(t, e.handler, "POST", base+"/companies", admin.Token, body)
		}()
	}
	close(start)
	wg.Wait()

	var id any
	for i, rec := range recs {
		wantStatus(t, rec, http.StatusCreated)
		if i == 0 {
			id = data(t, rec)["id"]
		} else if data(t, rec)["id"] != id {
			t.Fatalf("caller %d got id %v, want %v", i, data(t, rec)["id"], id)
		}
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM companies`); n != 1 {
		t.Fatalf("companies = %d, want 1", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM settings_requests`); n != 1 {
		t.Fatalf("settings_requests = %d, want 1", n)
	}
}

// Held lock (L381): a second request with the same key waits on the request lock, then replays.
func TestASecondRequestWaitsOnTheKeyLockAndThenReplays(t *testing.T) {
	e := newEnv(t)
	admin := e.staff(rbac.MasterDataManage, rbac.CompanyAccessAll)
	body := e.companyBody("T01", "Test Co")
	first := e.do("POST", base+"/companies", admin.Token, body)
	wantStatus(t, first, http.StatusCreated)

	// Hold the same lock that the service takes, in another transaction.
	release := e.holdRequestLock(admin.ID, body["idempotency_key"].(string))
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- doOn(t, e.handler, "POST", base+"/companies", admin.Token, body) }()

	e.waitForLockWaiter()
	select {
	case rec := <-done:
		t.Fatalf("the request returned %d while the lock is held", rec.Code)
	default:
	}
	release()

	rec := <-done
	wantStatus(t, rec, http.StatusCreated)
	if data(t, rec)["id"] != data(t, first)["id"] {
		t.Fatalf("replay id differs")
	}
}
