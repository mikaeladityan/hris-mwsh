package calendar_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
)

const changesPath = "/api/app/calendar/changes"

func changePath(id string) string { return changesPath + "/" + id }

func dataChange(t *testing.T, rec *httptest.ResponseRecorder, status int) contract.ResponseCalendarChange {
	t.Helper()
	return data[contract.ResponseCalendarChange](t, rec, status)
}

func dataChangeList(t *testing.T, rec *httptest.ResponseRecorder, status int) contract.ResponseCalendarChangeList {
	t.Helper()
	return data[contract.ResponseCalendarChangeList](t, rec, status)
}

// createBody is the body of a submit with one ADD item.
func (f *fixture) createBody(key, day string) map[string]any {
	return map[string]any{
		"calendar_id": f.cal.ID, "reason": "Kebijakan baru", "idempotency_key": key,
		"items": []map[string]any{{"action": "ADD", "entry_date": day, "effect": "OFF", "day_type_id": f.dayType, "name": "Libur Uji"}},
	}
}

// tokens of the two approvers of the test flow. Step 2 is decided with calendar:manage; the route key of an approval
// is calendar:approve, so the holder of step 2 holds both.
func (e *httpEnv) approverTokens(f *fixture) (step1, step2 string) {
	e.t.Helper()
	f.approvers()
	return e.token("appr-1", "calendar:read", "calendar:approve"), e.token("appr-2", "calendar:read", "calendar:approve", "calendar:manage")
}

// S01, T02: every change route answers 401 without a token.
func TestEveryChangeRouteAnswers401WithoutAToken(t *testing.T) {
	e := newHTTPEnv(t)
	f := fixtureOf(t, e.env)
	change := f.mustSubmit(f.add("2027-03-11"))
	for _, tc := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, changesPath, nil},
		{http.MethodPost, changesPath, f.createBody(f.key(), "2027-03-12")},
		{http.MethodGet, changePath(change.ID), nil},
		{http.MethodPost, changePath(change.ID) + "/approve", nil},
		{http.MethodPost, changePath(change.ID) + "/reject", map[string]any{"reason": "x"}},
		{http.MethodPost, changePath(change.ID) + "/cancel", nil},
	} {
		wantError(t, e.do(tc.method, tc.path, "", tc.body), http.StatusUnauthorized, "")
	}
}

// C-AC27, S01: a token with calendar:read only cannot submit or cancel (403), and a token without calendar:approve
// cannot approve or reject (403). Nothing changes and no line is written.
func TestC_AC27_AReadOnlyTokenCannotSubmitAndNeedsTheApproveKeyToDecide(t *testing.T) {
	e := newHTTPEnv(t)
	f := fixtureOf(t, e.env)
	change := f.mustSubmit(f.add("2027-03-11"))
	lines, pending := e.activityLines(), f.countPending()
	readOnly := e.readOnlyToken()

	wantError(t, e.do(http.MethodPost, changesPath, readOnly, f.createBody(f.key(), "2027-03-12")), http.StatusForbidden, "")
	wantError(t, e.do(http.MethodPost, changePath(change.ID)+"/cancel", readOnly, nil), http.StatusForbidden, "")
	wantError(t, e.do(http.MethodPost, changePath(change.ID)+"/approve", e.hrToken(), nil), http.StatusForbidden, "")
	wantError(t, e.do(http.MethodPost, changePath(change.ID)+"/reject", e.hrToken(), map[string]any{"reason": "x"}), http.StatusForbidden, "")
	noKey := e.token("hr", "company:access:all")
	for _, path := range []string{changesPath, changePath(change.ID)} {
		wantError(t, e.do(http.MethodGet, path, noKey, nil), http.StatusForbidden, "")
	}

	if f.countPending() != pending || f.status(change.ID) != "PENDING" || e.activityLines() != lines {
		t.Fatal("a refused call changed the state or wrote a line")
	}
}

// Endpoint 9, C-AC31: a submit answers 201 with the full detail and writes one activity line. The same key and body
// answer 201 with the first request and write no second line. Another body with the key answers 409. A bad body
// answers 422, and a calendar out of the scope answers 404.
func TestCreateChangeAnswers201ReplaysByKeyAndMapsItsErrors(t *testing.T) {
	e := newHTTPEnv(t)
	f := fixtureOf(t, e.env)
	hr := e.hrToken()
	key := f.key()
	lines := e.activityLines()

	first := dataChange(t, e.do(http.MethodPost, changesPath, hr, f.createBody(key, "2027-03-11")), http.StatusCreated)

	if first.Status != contract.CalendarChangeStatusPENDING || first.Origin != contract.CalendarChangeOriginMANUAL || first.Maker == nil || first.Maker.Id != e.hr.ID ||
		first.Proposer == nil || first.Proposer.Id != e.hr.ID || first.ItemCount != 1 || len(first.Items) != 1 || first.Items[0].Action != contract.CalendarChangeAction("ADD") ||
		len(first.Steps) != 2 || first.CurrentStep == nil || *first.CurrentStep != 1 || first.CanDecide || first.SourceRun != nil || first.Decider != nil || first.DecidedAt != nil {
		t.Fatalf("created change = %+v", first)
	}
	if first.Items[0].Result != nil || first.Items[0].Entry != nil || first.Items[0].DayType == nil || first.Items[0].DayType.Id != f.dayType || len(first.Items[0].EmployeeTypeIds) != 0 {
		t.Fatalf("item = %+v", first.Items[0])
	}
	if first.Steps[0].ApproverPermission != "calendar:approve" || first.Steps[0].Status != contract.CalendarStepStatus("WAITING") || first.Steps[0].DueAt == nil || first.Steps[1].DueAt != nil {
		t.Fatalf("steps = %+v", first.Steps)
	}
	if got := e.activityLines() - lines; got != 1 {
		t.Fatalf("C-AC31: activity lines = %d, want 1", got)
	}

	replay := dataChange(t, e.do(http.MethodPost, changesPath, hr, f.createBody(key, "2027-03-11")), http.StatusCreated)
	if replay.Id != first.Id || e.activityLines()-lines != 1 || f.countPending() != 1 {
		t.Fatalf("replay id = %s (want %s), lines = %d, pending = %d", replay.Id, first.Id, e.activityLines()-lines, f.countPending())
	}
	wantError(t, e.do(http.MethodPost, changesPath, hr, f.createBody(key, "2027-03-12")), http.StatusConflict, "IDEMPOTENCY_KEY_REUSED")
	wantError(t, e.do(http.MethodPost, changesPath, hr, map[string]any{"calendar_id": f.cal.ID, "reason": "x", "idempotency_key": f.key(), "items": []any{}}), http.StatusUnprocessableEntity, "")
	wantError(t, e.do(http.MethodPost, changesPath, hr, f.createBody(f.key(), "2026-12-23")), http.StatusUnprocessableEntity, "")

	calB := f.newCalendar(f.companyB, "Kalender B", true)
	body := f.createBody(f.key(), "2027-03-13")
	body["calendar_id"] = calB.ID
	wantError(t, e.do(http.MethodPost, changesPath, e.scopedToken(), body), http.StatusNotFound, "")
	if f.countPending() != 1 {
		t.Fatalf("pending = %d, want 1 after the refused submits", f.countPending())
	}
}

// C-AC26, S05: an actor whose access list lacks company B gets 404 for the detail and the three actions of a request
// of company B, and the worklist leaves it out.
func TestARequestOfAnotherCompanyAnswers404AndIsLeftOutOfTheWorklist(t *testing.T) {
	e := newHTTPEnv(t)
	f := fixtureOf(t, e.env)
	calB := f.newCalendar(f.companyB, "Kalender B", true)
	foreign, err := f.svc.SubmitChange(f.as(f.hr), calendar.SubmitChangeInput{
		CalendarID: calB.ID, Reason: "Kebijakan baru", IdempotencyKey: f.key(), Items: []calendar.ChangeItemInput{f.add("2027-03-11")},
	})
	if err != nil {
		t.Fatal(err)
	}
	scoped := e.token("scoped-a", "calendar:read", "calendar:manage", "calendar:approve")

	wantError(t, e.do(http.MethodGet, changePath(foreign.ID), scoped, nil), http.StatusNotFound, "")
	wantError(t, e.do(http.MethodPost, changePath(foreign.ID)+"/approve", scoped, nil), http.StatusNotFound, "")
	wantError(t, e.do(http.MethodPost, changePath(foreign.ID)+"/reject", scoped, map[string]any{}), http.StatusNotFound, "")
	wantError(t, e.do(http.MethodPost, changePath(foreign.ID)+"/cancel", scoped, nil), http.StatusNotFound, "")
	for _, scope := range []string{"waiting_me", "mine", "decided"} {
		list := dataChangeList(t, e.do(http.MethodGet, changesPath+"?scope="+scope, scoped, nil), http.StatusOK)
		if len(list.Items) != 0 || list.Counts.WaitingMe != 0 || list.Counts.Mine != 0 || list.Counts.Decided != 0 {
			t.Fatalf("scope %s of the actor outside company B = %+v", scope, list)
		}
	}
	if f.status(foreign.ID) != "PENDING" {
		t.Fatalf("status = %s, want PENDING", f.status(foreign.ID))
	}
}

// Endpoint 8, C-AC28: the three scopes and their counts. waiting_me lists the requests whose current step key the
// account holds, never its own; mine lists the requests of the maker; decided lists the requests where the account
// decided a step. A page has the window of the query, and the query is echoed.
func TestTheWorklistScopesCountsAndPaging(t *testing.T) {
	e := newHTTPEnv(t)
	f := fixtureOf(t, e.env)
	step1, step2 := e.approverTokens(f)
	r1 := f.mustSubmit(f.add("2027-03-11"))
	r2 := f.mustSubmit(f.add("2027-03-12"))
	hr := e.hrToken()

	list := dataChangeList(t, e.do(http.MethodGet, changesPath+"?scope=waiting_me", step1, nil), http.StatusOK)
	if len(list.Items) != 2 || list.Total != 2 || list.Counts.WaitingMe != 2 || list.Counts.Mine != 0 || list.Counts.Decided != 0 {
		t.Fatalf("step 1 holder, waiting_me = %+v", list)
	}
	for _, item := range list.Items {
		if item.Maker == nil || item.Maker.Id != e.hr.ID || item.CurrentStep == nil || *item.CurrentStep != 1 || item.ItemCount != 1 || item.Calendar.Id != f.cal.ID || item.Status != contract.CalendarChangeStatusPENDING {
			t.Fatalf("row = %+v", item)
		}
	}
	own := dataChangeList(t, e.do(http.MethodGet, changesPath+"?scope=waiting_me", hr, nil), http.StatusOK)
	if len(own.Items) != 0 || own.Counts.WaitingMe != 0 || own.Counts.Mine != 2 {
		t.Fatalf("maker, waiting_me = %+v, want none of its own", own)
	}

	dataChange(t, e.do(http.MethodPost, changePath(r1.ID)+"/approve", step1, nil), http.StatusOK)

	after := dataChangeList(t, e.do(http.MethodGet, changesPath+"?scope=waiting_me", step1, nil), http.StatusOK)
	if len(after.Items) != 1 || string(after.Items[0].Id) != r2.ID || after.Counts.WaitingMe != 1 || after.Counts.Decided != 1 {
		t.Fatalf("step 1 holder after one approval = %+v", after)
	}
	decided := dataChangeList(t, e.do(http.MethodGet, changesPath+"?scope=decided", step1, nil), http.StatusOK)
	if len(decided.Items) != 1 || string(decided.Items[0].Id) != r1.ID || *decided.Items[0].CurrentStep != 2 {
		t.Fatalf("decided = %+v", decided)
	}
	second := dataChangeList(t, e.do(http.MethodGet, changesPath+"?scope=waiting_me", step2, nil), http.StatusOK)
	// The step 2 holder also holds the step 1 key (the route key of an approval), so R2 waits for it too.
	if len(second.Items) != 2 || second.Counts.WaitingMe != 2 {
		t.Fatalf("step 2 holder = %+v, want R1 at step 2 and R2 at step 1", second)
	}

	page := dataChangeList(t, e.do(http.MethodGet, changesPath+"?scope=mine&page=2&take=1", hr, nil), http.StatusOK)
	if len(page.Items) != 1 || page.Total != 2 || page.Page != 2 || page.Take != 1 || page.Query["scope"] != "mine" {
		t.Fatalf("page 2 = %+v", page)
	}
	if def := dataChangeList(t, e.do(http.MethodGet, changesPath, hr, nil), http.StatusOK); len(def.Items) != 2 || def.Take != 25 {
		t.Fatalf("default scope = %+v, want mine with take 25", def)
	}
	wantError(t, e.do(http.MethodGet, changesPath+"?scope=bogus", hr, nil), http.StatusUnprocessableEntity, "")
}

// Endpoint 10, C-AC37, C-AC41: the detail of an approved MOVE has the proposer, the decider, the time, the result of
// the item, the current state of the entry with its source value, and every step with its decider.
func TestTheDetailOfAnApprovedMoveShowsTheProposerTheDeciderAndTheSourceValue(t *testing.T) {
	e := newHTTPEnv(t)
	f := fixtureOf(t, e.env)
	old := f.sourceEntry("2027-03-11", "Libur Nasional", f.typeFT)
	change := f.approved(move(old, "2027-03-12"))

	got := dataChange(t, e.do(http.MethodGet, changePath(change.ID), e.readOnlyToken(), nil), http.StatusOK)

	if got.Status != contract.CalendarChangeStatusAPPROVED || got.Maker == nil || got.Maker.Id != e.hr.ID || got.Proposer == nil || got.Proposer.Id != e.hr.ID ||
		got.Decider == nil || got.Decider.Id != acct("appr-2") || got.Decider.Name != "appr-2@example.test" || got.DecidedAt == nil || got.CurrentStep != nil || got.CanDecide {
		t.Fatalf("header = %+v", got)
	}
	if len(got.Items) != 1 {
		t.Fatalf("items = %+v", got.Items)
	}
	item := got.Items[0]
	if item.Action != contract.CalendarChangeAction("MOVE") || item.EntryId == nil || *item.EntryId != old || item.EntryDate == nil || item.EntryDate.Format("2006-01-02") != "2027-03-12" ||
		item.Result == nil || *item.Result != "APPLIED" || item.Entry == nil {
		t.Fatalf("item = %+v", item)
	}
	entry := item.Entry
	if entry.Status != contract.CalendarEntryStatus("CANCELLED") || entry.Origin != contract.CalendarEntryOrigin("SOURCE") || entry.DayType.Id != f.dayType ||
		entry.Source == nil || entry.Source.Name != "Libur Nasional" || entry.Source.DayKind != contract.CalendarSourceDayKind("NATIONAL_HOLIDAY") ||
		entry.Source.Date.Format("2006-01-02") != "2027-03-11" {
		t.Fatalf("entry = %+v", entry)
	}
	if len(got.Steps) != 2 || got.Steps[0].DecidedBy == nil || got.Steps[0].DecidedBy.Id != acct("appr-1") || got.Steps[1].DecidedBy == nil || got.Steps[1].DecidedBy.Id != acct("appr-2") ||
		got.Steps[0].DecidedAt == nil || got.Steps[0].Status != contract.CalendarStepStatus("APPROVED") {
		t.Fatalf("steps = %+v", got.Steps)
	}
}

// Endpoint 10, C-AC60: a SYNC request has no maker and no proposer, names its source run, and any holder of the
// current step key can decide it. The cancel answers 409 NOT_CANCELLABLE for HR. The worklist shows it with no maker.
func TestASyncRequestShowsItsSourceRunAndNoMakerAndCannotBeCancelled(t *testing.T) {
	e := newHTTPEnv(t)
	f := fixtureOf(t, e.env)
	step1, _ := e.approverTokens(f)
	entryID := f.sourceEntry("2027-03-11", "Libur Nasional", "*")
	id := f.seedSync(syncItem{action: "REMOVE", entryID: entryID})

	got := dataChange(t, e.do(http.MethodGet, changePath(id), step1, nil), http.StatusOK)
	if got.Origin != contract.CalendarChangeOriginSYNC || got.Maker != nil || got.Proposer != nil || got.SourceRun == nil || got.SourceRun.Id == "" ||
		got.SourceRun.FinishedAt == nil || !got.CanDecide || got.CurrentStep == nil || *got.CurrentStep != 1 {
		t.Fatalf("SYNC detail = %+v", got)
	}
	if hr := dataChange(t, e.do(http.MethodGet, changePath(id), e.hrToken(), nil), http.StatusOK); hr.CanDecide {
		t.Fatal("an account without the step key can decide")
	}
	list := dataChangeList(t, e.do(http.MethodGet, changesPath+"?scope=waiting_me", step1, nil), http.StatusOK)
	if len(list.Items) != 1 || list.Items[0].Maker != nil || list.Items[0].Origin != contract.CalendarChangeOriginSYNC {
		t.Fatalf("worklist = %+v", list)
	}

	wantError(t, e.do(http.MethodPost, changePath(id)+"/cancel", e.hrToken(), nil), http.StatusConflict, "NOT_CANCELLABLE")
	if f.status(id) != "PENDING" {
		t.Fatalf("status = %s after a refused cancel", f.status(id))
	}
}

// Endpoint 10: can_decide is true for the holder of the current step key and false for the maker and for an
// account without the key.
func TestCanDecideIsTrueOnlyForAHolderOfTheCurrentStepWhoIsNotTheMaker(t *testing.T) {
	e := newHTTPEnv(t)
	f := fixtureOf(t, e.env)
	step1, _ := e.approverTokens(f)
	manageOnly := e.token("appr-2", "calendar:read", "calendar:manage")
	change := f.mustSubmit(f.add("2027-03-11"))

	for token, want := range map[string]bool{step1: true, manageOnly: false, e.hrToken(): false} {
		if got := dataChange(t, e.do(http.MethodGet, changePath(change.ID), token, nil), http.StatusOK).CanDecide; got != want {
			t.Fatalf("can_decide = %v, want %v", got, want)
		}
	}
}

// Endpoints 11 to 13 (C-AC10, C-AC12, C-AC31): an approve answers 200 with the detail and one line; the holder of
// another step key answers 403; a reject with and without a body ends the request; the maker cancels; a decision on
// a request that is not pending answers 409.
func TestTheDecisionRoutesAnswerWithTheDetailAndMapTheirErrors(t *testing.T) {
	e := newHTTPEnv(t)
	f := fixtureOf(t, e.env)
	step1, step2 := e.approverTokens(f)
	r1 := f.mustSubmit(f.add("2027-03-11"))
	r2 := f.mustSubmit(f.add("2027-03-12"))
	r3 := f.mustSubmit(f.add("2027-03-13"))
	lines := e.activityLines()

	approved := dataChange(t, e.do(http.MethodPost, changePath(r1.ID)+"/approve", step1, nil), http.StatusOK)
	if approved.Status != contract.CalendarChangeStatusPENDING || approved.Steps[0].Status != contract.CalendarStepStatus("APPROVED") || approved.CurrentStep == nil || *approved.CurrentStep != 2 ||
		approved.Steps[1].DueAt == nil {
		t.Fatalf("approved step 1 = %+v", approved)
	}
	if e.activityLines()-lines != 1 {
		t.Fatalf("C-AC31: activity lines = %d, want 1", e.activityLines()-lines)
	}
	// Step 2 needs calendar:manage, which the step 1 holder lacks: the route lets it in and the service answers 403.
	wantError(t, e.do(http.MethodPost, changePath(r1.ID)+"/approve", step1, nil), http.StatusForbidden, "")
	final := dataChange(t, e.do(http.MethodPost, changePath(r1.ID)+"/approve", step2, nil), http.StatusOK)
	if final.Status != contract.CalendarChangeStatusAPPROVED || final.Decider == nil || final.Decider.Id != acct("appr-2") || final.Items[0].Result == nil || *final.Items[0].Result != "APPLIED" {
		t.Fatalf("final approval = %+v", final)
	}
	if f.liveOn("2027-03-11") != 1 {
		t.Fatal("C-AC4: the approved ADD is not live")
	}
	wantError(t, e.do(http.MethodPost, changePath(r1.ID)+"/approve", step2, nil), http.StatusConflict, "NOT_PENDING")

	rejected := dataChange(t, e.do(http.MethodPost, changePath(r2.ID)+"/reject", step1, map[string]any{"reason": "Tidak sesuai"}), http.StatusOK)
	if rejected.Status != contract.CalendarChangeStatusREJECTED || rejected.Steps[0].Reason == nil || *rejected.Steps[0].Reason != "Tidak sesuai" || rejected.Steps[1].Status != contract.CalendarStepStatus("SKIPPED") {
		t.Fatalf("C-AC12: rejected = %+v", rejected)
	}
	if f.liveOn("2027-03-12") != 0 {
		t.Fatal("C-AC12: a rejected ADD is live")
	}
	wantError(t, e.do(http.MethodPost, changePath(r2.ID)+"/reject", step1, map[string]any{}), http.StatusConflict, "NOT_PENDING")

	// The spec requires a body, so a call with none answers 422; an empty object is a reject with no reason.
	wantError(t, e.do(http.MethodPost, changePath(r3.ID)+"/reject", step1, nil), http.StatusUnprocessableEntity, "")
	noBody := dataChange(t, e.do(http.MethodPost, changePath(r3.ID)+"/reject", step1, map[string]any{}), http.StatusOK)
	if noBody.Status != contract.CalendarChangeStatusREJECTED || noBody.Steps[0].Reason != nil {
		t.Fatalf("reject with an empty body = %+v", noBody)
	}

	r4 := f.mustSubmit(f.add("2027-03-14"))
	wantError(t, e.do(http.MethodPost, changePath(r4.ID)+"/cancel", step2, nil), http.StatusForbidden, "")
	cancelled := dataChange(t, e.do(http.MethodPost, changePath(r4.ID)+"/cancel", e.hrToken(), nil), http.StatusOK)
	if cancelled.Status != contract.CalendarChangeStatusCANCELLED || cancelled.Steps[0].Status != contract.CalendarStepStatus("SKIPPED") {
		t.Fatalf("cancelled = %+v", cancelled)
	}
	wantError(t, e.do(http.MethodPost, changePath(r4.ID)+"/cancel", e.hrToken(), nil), http.StatusConflict, "NOT_PENDING")
	wantError(t, e.do(http.MethodPost, changePath(unknownID)+"/approve", step1, nil), http.StatusNotFound, "")
}

// C-AC10: the maker holds the approve key and approves its own request through the route. 403, and the step waits.
func TestTheMakerCannotApproveItsOwnRequestThroughTheRoute(t *testing.T) {
	e := newHTTPEnv(t)
	f := fixtureOf(t, e.env)
	change := f.mustSubmit(f.add("2027-03-11"))
	maker := e.token("hr", "calendar:read", "calendar:manage", "calendar:approve", "company:access:all")

	wantError(t, e.do(http.MethodPost, changePath(change.ID)+"/approve", maker, nil), http.StatusForbidden, "")

	if f.steps(change.ID) != "1:WAITING:-,2:WAITING:-" {
		t.Fatalf("steps = %s, want both waiting", f.steps(change.ID))
	}
}

// S15, API4: the submit route takes at most 20 calls per account in the window. The 21st answers 429, another
// account is not limited, and the limiter counts a call that the validator refuses.
func TestTheSubmitRouteIsRateLimitedPerAccount(t *testing.T) {
	e := newHTTPEnvWith(t, func(d *deps.Deps) {
		d.Redis = dbtest.Redis(t, redisSlot)
		d.Config.Env = "development"
	})
	hr, scoped := e.hrToken(), e.scopedToken()

	for i := 1; i <= 20; i++ {
		rec := e.do(http.MethodPost, changesPath, hr, map[string]any{})
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("call %d: status = %d, want 422; body %s", i, rec.Code, rec.Body.String())
		}
	}
	limited := e.do(http.MethodPost, changesPath, hr, map[string]any{})
	wantError(t, limited, http.StatusTooManyRequests, "")
	if limited.Header().Get("Retry-After") == "" {
		t.Fatalf("no Retry-After on the 429; headers %v", limited.Header())
	}
	other := e.do(http.MethodPost, changesPath, scoped, map[string]any{})
	if other.Code != http.StatusUnprocessableEntity {
		t.Fatalf("another account: status = %d, want 422", other.Code)
	}
}
