package attendance_test

import (
	"net/http"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
)

// S01 (A13): every self-service route answers 401 with no token, and 403 for an account with no employee. A route with a
// body takes the key only and refuses any other field (BR46, AC59).
func TestSelfServiceRoutesAnswer401(t *testing.T) {
	e := newEnv(t)
	routes := []struct{ method, path string }{
		{"GET", "/me/today"}, {"GET", "/me/history"}, {"GET", "/me/punches/" + unknownID + "/evidence"},
		{"POST", "/me/breaks/start"}, {"POST", "/me/breaks/end"},
	}
	for _, r := range routes {
		wantStatus(t, e.do(r.method, apiBase+r.path, "", map[string]any{"idempotency_key": newKey(1)}), http.StatusUnauthorized, "")
	}
	// An account with no employee record reads nothing and writes nothing.
	account := "acc-noemp-routes"
	dbtestSeed(t, e, account)
	tok := e.tokenOf(account)
	for _, r := range routes {
		wantStatus(t, e.do(r.method, apiBase+r.path, tok, bodyFor(r.method)), http.StatusForbidden, "")
	}
}

// S20, security review T20: a refresh token is no Bearer for the self-service routes, and a token that is not a PASETO
// token gives 401 too.
func TestRefreshTokenAndGarbageAreNoBearer(t *testing.T) {
	e := newEnv(t)
	w := e.office()
	refresh, err := e.tokens.EncryptRefresh(auth.RefreshClaims{Sub: w.acc, JTI: "jti-1", FID: "fam-x"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tok := range []string{refresh, "not-a-token", "v4.local.AAAA"} {
		for _, r := range []struct{ method, path string }{
			{"GET", "/me/today"}, {"POST", "/me/challenges"}, {"POST", "/me/breaks/start"}, {"GET", "/records"}, {"POST", "/geofence-exceptions"},
		} {
			wantStatus(t, e.do(r.method, apiBase+r.path, tok, bodyFor(r.method)), http.StatusUnauthorized, "")
		}
	}
}

func bodyFor(method string) any {
	if method == http.MethodPost {
		return map[string]any{"idempotency_key": newKey(2)}
	}
	return nil
}

func dbtestSeed(t *testing.T, e *env, account string) {
	t.Helper()
	mustExec(t, e.pool, `INSERT INTO accounts (id, email, password, status, role_id, updated_at) VALUES ($1::text, $1::text || '@example.test', 'x', 'ACTIVE', 'role', now())`, account)
}

// AC18, AB2: the break routes. The key goes in the body, the answer is 201 for a start and 200 for an end, and a replay of
// the key answers the first result.
func TestBreakRoutes(t *testing.T) {
	e := newEnv(t)
	w := e.office()
	startPath, endPath := apiBase+"/me/breaks/start", apiBase+"/me/breaks/end"
	wantStatus(t, e.do(http.MethodPost, startPath, w.token, map[string]any{"idempotency_key": newKey(11)}), http.StatusUnprocessableEntity, "NOT_CLOCKED_IN")
	e.mustIn(withNote(e.newPunch(w)))

	e.setNow(local(t, "2027-01-05 12:00:00"))
	rec := e.do(http.MethodPost, startPath, w.token, map[string]any{"idempotency_key": newKey(12)})
	wantStatus(t, rec, http.StatusCreated, "")
	var started contract.ResponseAttendanceBreak
	data(t, rec, &started)
	replay := e.do(http.MethodPost, startPath, w.token, map[string]any{"idempotency_key": newKey(12)})
	wantStatus(t, replay, http.StatusCreated, "")
	var again contract.ResponseAttendanceBreak
	data(t, replay, &again)
	if started.BreakId == nil || again.BreakId == nil || *started.BreakId != *again.BreakId {
		t.Fatalf("the replay gave another break: %+v and %+v", started, again)
	}
	wantStatus(t, e.do(http.MethodPost, startPath, w.token, map[string]any{"idempotency_key": newKey(13)}), http.StatusConflict, "BREAK_ALREADY_OPEN")

	// BR46: a field other than the key is refused, and a missing key is refused.
	wantStatus(t, e.do(http.MethodPost, endPath, w.token, map[string]any{"idempotency_key": newKey(14), "time": "12:30"}), http.StatusUnprocessableEntity, "")
	wantStatus(t, e.do(http.MethodPost, endPath, w.token, map[string]any{"employee_id": unknownID}), http.StatusUnprocessableEntity, "")

	e.setNow(local(t, "2027-01-05 12:30:00"))
	rec = e.do(http.MethodPost, endPath, w.token, map[string]any{"idempotency_key": newKey(15)})
	wantStatus(t, rec, http.StatusOK, "")
	var ended contract.ResponseAttendanceBreak
	data(t, rec, &ended)
	if ended.BreakMinutes != 30 || ended.Kind != contract.AttendancePunchKindBREAKEND {
		t.Fatalf("end = %+v", ended)
	}
	wantStatus(t, e.do(http.MethodPost, endPath, w.token, map[string]any{"idempotency_key": newKey(16)}), http.StatusUnprocessableEntity, "NO_OPEN_BREAK")
	// The key of the start does not replay as an end (S11).
	wantStatus(t, e.do(http.MethodPost, endPath, w.token, map[string]any{"idempotency_key": newKey(12)}), http.StatusConflict, "IDEMPOTENCY_CONFLICT")
}

// BR35, S05: the card and the history read the token employee only.
func TestTodayAndHistoryRoutes(t *testing.T) {
	e := newEnv(t)
	reffy := e.office()
	ragel := e.worker()
	e.mustIn(withNote(e.newPunch(reffy)))

	rec := e.do(http.MethodGet, apiBase+"/me/today", reffy.token, nil)
	wantStatus(t, rec, http.StatusOK, "")
	var today contract.ResponseAttendanceToday
	data(t, rec, &today)
	if len(today.Periods) != 1 || today.NextAction.Kind != contract.AttendanceNextActionKindCLOCKOUT {
		t.Fatalf("today = %+v", today)
	}
	rec = e.do(http.MethodGet, apiBase+"/me/today", ragel.token, nil)
	wantStatus(t, rec, http.StatusOK, "")
	data(t, rec, &today)
	if today.Periods[0].RecordId != nil || today.NextAction.Kind != contract.AttendanceNextActionKindCLOCKIN {
		t.Fatalf("Ragel sees the record of Reffy: %+v", today)
	}

	var h contract.ResponseAttendanceMyHistory
	rec = e.do(http.MethodGet, apiBase+"/me/history?month=2027-01", reffy.token, nil)
	wantStatus(t, rec, http.StatusOK, "")
	data(t, rec, &h)
	if len(h.Days) != 1 {
		t.Fatalf("history = %+v", h)
	}
	rec = e.do(http.MethodGet, apiBase+"/me/history", ragel.token, nil) // the month of the clock: January 2027
	wantStatus(t, rec, http.StatusOK, "")
	data(t, rec, &h)
	if len(h.Days) != 0 || h.Month != "2027-01" {
		t.Fatalf("Ragel history = %+v, want an empty current month", h)
	}
	wantStatus(t, e.do(http.MethodGet, apiBase+"/me/history?month=2027-13", reffy.token, nil), http.StatusUnprocessableEntity, "")
	wantStatus(t, e.do(http.MethodGet, apiBase+"/me/history?month=January", reffy.token, nil), http.StatusUnprocessableEntity, "")
}

// AC38, AC60, BR27, AB (IDOR): the own selfie opens with a 60 second URL and no activity line. A punch of another
// employee, a missing punch, and a bad id: the first two give one 404 body, the bad id is a 422.
func TestOwnEvidenceRoute(t *testing.T) {
	e := newEnv(t)
	reffy := e.office()
	ragel := e.worker()
	mine := e.mustIn(withNote(e.newPunch(reffy)))
	theirs := e.mustIn(withNote(e.newPunch(ragel)))
	before := queryInt(t, e.pool, `SELECT count(*)::int FROM logging_activities`)

	rec := e.do(http.MethodGet, apiBase+"/me/punches/"+mine.PunchID+"/evidence", reffy.token, nil)
	wantStatus(t, rec, http.StatusOK, "")
	var ev contract.ResponseAttendanceEvidence
	data(t, rec, &ev)
	if len(ev.Items) != 1 || ev.Removed || ev.Items[0].PunchId != mine.PunchID {
		t.Fatalf("evidence = %+v", ev)
	}
	if after := queryInt(t, e.pool, `SELECT count(*)::int FROM logging_activities`); after != before {
		t.Fatalf("the own opening wrote %d activity lines", after-before)
	}
	foreign := e.do(http.MethodGet, apiBase+"/me/punches/"+theirs.PunchID+"/evidence", reffy.token, nil)
	missing := e.do(http.MethodGet, apiBase+"/me/punches/"+unknownID+"/evidence", reffy.token, nil)
	wantStatus(t, foreign, http.StatusNotFound, "NOT_FOUND")
	wantStatus(t, missing, http.StatusNotFound, "NOT_FOUND")
	if stripRequestID(foreign.Body.String()) != stripRequestID(missing.Body.String()) {
		t.Fatalf("404 bodies differ: %s | %s", foreign.Body.String(), missing.Body.String())
	}
	wantStatus(t, e.do(http.MethodGet, apiBase+"/me/punches/not-a-guid/evidence", reffy.token, nil), http.StatusUnprocessableEntity, "")
}
