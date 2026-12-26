package settings_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// makerApprover is a maker that also holds the approver key, so a self-approval attempt reaches the service.
func (e *env) makerApprover() actor {
	return e.checker(rbac.SettingsRead, rbac.SettingsManage, rbac.SettingsApprove, rbac.CompanyAccessAll)
}

// ---- BR14: a sensitive value is a pending change (AC20) ------------------------------------------------

func TestASensitiveValueIsAPendingChangeAndTheOldValueStays(t *testing.T) { // AC20
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	key := e.rate()
	old := e.version(key, "global", "", "", "4.0", "2027-01-01", "")
	revision := e.revision()

	maker := e.maker()
	c := e.submitted(maker, key, e.versionBody("global", nil, 5.5, "2027-04-01", "Naikkan"))
	if c.Status != contract.SettingsChangeStatusPending || c.TargetKey != key || c.Maker.Id != maker.ID || c.StepCount != 1 || c.CurrentStep != 1 {
		t.Fatalf("change = %+v", c)
	}
	if n := e.versionCount(key); n != 1 {
		t.Fatalf("%d versions, want only the old one", n)
	}
	if v := e.versionRowByID(old); v.To != "" || v.Value != "4.0" {
		t.Fatalf("old version changed: %+v", v)
	}
	if got := e.revision(); got != revision {
		t.Fatalf("revision moved from %d to %d without a version write", revision, got)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM settings_history`); n != 0 {
		t.Fatalf("%d history rows before the approval, want 0", n)
	}
}

func TestASensitiveSubmitReplaysAndRefusesASecondOpenChange(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	key := e.rate()
	maker := e.maker()
	body := e.versionBody("global", nil, 5.5, "2027-04-01", "Naikkan")
	first := e.submitted(maker, key, body)
	again := e.submitted(maker, key, body)
	if again.Id != first.Id {
		t.Fatalf("replay returned change %s, want %s", again.Id, first.Id)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM settings_changes`); n != 1 {
		t.Fatalf("%d changes after a replay, want 1", n)
	}
	wantError(t, e.create(maker, key, e.versionBody("global", nil, 6, "2027-05-01", "Second")), http.StatusConflict, "CONFLICT")
	other := body
	other["value"] = 9
	wantError(t, e.create(maker, key, other), http.StatusConflict, "IDEMPOTENCY_KEY_REUSED")
}

// ---- BR15 to BR17: maker, password, one decision (AC21 to AC24) -----------------------------------------

func TestTheMakerCannotApproveOrRejectTheOwnChange(t *testing.T) { // AC21
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	key := e.rate()
	maker := e.makerApprover()
	c := e.submitted(maker, key, e.versionBody("global", nil, 5.5, "2027-04-01", "Naikkan"))

	wantError(t, e.approve(maker, c.Id, checkerPassword), http.StatusForbidden, "FORBIDDEN")
	wantError(t, e.reject(maker, c.Id, ""), http.StatusForbidden, "FORBIDDEN")
	if st := e.changeRowByID(c.Id).Status; st != "pending" {
		t.Fatalf("status = %s, want pending", st)
	}
}

func TestAWrongPasswordRefusesTheApproval(t *testing.T) { // AC22
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	key := e.rate()
	c := e.submitted(e.maker(), key, e.versionBody("global", nil, 5.5, "2027-04-01", "Naikkan"))
	checker := e.approver()

	wantError(t, e.approve(checker, c.Id, "wrong-password"), http.StatusUnauthorized, "PASSWORD_INCORRECT")
	if st := e.changeRowByID(c.Id).Status; st != "pending" {
		t.Fatalf("status = %s, want pending", st)
	}
	// A missing password is a validation error, not a decision.
	rec := e.do(http.MethodPost, changePath(c.Id)+"/approve", checker.Token, map[string]any{"idempotency_key": e.newKey()})
	wantError(t, rec, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
}

// SR-AC10: a wrong password on the approval answers 401 PASSWORD_INCORRECT, and the same token answers a later call.
func TestSRAC10_AWrongApprovalPasswordAnswersPasswordIncorrectAndKeepsTheSession(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	key := e.rate()
	c := e.submitted(e.maker(), key, e.versionBody("global", nil, 5.5, "2027-04-01", "Naikkan"))
	checker := e.approver()

	body := wantError(t, e.approve(checker, c.Id, "wrong-password"), http.StatusUnauthorized, "PASSWORD_INCORRECT")
	// SR-AB4: the message adds no information beyond the code.
	if body["message"] != "Kata sandi salah" {
		t.Fatalf("message = %v, want Kata sandi salah", body["message"])
	}

	wantStatus(t, e.do(http.MethodGet, changePath(c.Id), checker.Token, nil), http.StatusOK)
}

// SR-AC11: a token issued before the account stamp answers UNAUTHORIZED on the approval, with the right password.
func TestSRAC11_AStaleTokenOnTheApprovalAnswersUnauthorized(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	key := e.rate()
	c := e.submitted(e.maker(), key, e.versionBody("global", nil, 5.5, "2027-04-01", "Naikkan"))
	checker := e.approver()
	// The token is live (one minute old, live family): the read passes before the stamp, so only the stamp refuses it (CODE r1 D).
	wantStatus(t, e.do(http.MethodGet, changePath(c.Id), checker.Token, nil), http.StatusOK)
	mustExec(t, e.pool, `UPDATE accounts SET sessions_revoked_at = now() WHERE id = $1`, checker.ID)

	wantError(t, e.approve(checker, c.Id, checkerPassword), http.StatusUnauthorized, "UNAUTHORIZED")
}

func TestARightPasswordSchedulesTheVersionAndTheHistoryNamesBothAccounts(t *testing.T) { // AC23
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	key := e.rate()
	old := e.version(key, "global", "", "", "4.0", "2027-01-01", "")
	maker := e.maker()
	c := e.submitted(maker, key, e.versionBody("global", nil, 5.5, "2027-04-01", "Naikkan"))
	checker := e.approver()
	revision := e.revision()

	rec := e.approve(checker, c.Id, checkerPassword)
	wantStatus(t, rec, http.StatusOK)
	var detail contract.ResponseSettingsChangeDetail
	strictData(t, rec, &detail)
	if detail.Status != contract.SettingsChangeStatusApproved || detail.DecidedAt == nil {
		t.Fatalf("detail = %+v", detail)
	}

	if n := e.versionCount(key); n != 2 {
		t.Fatalf("%d versions, want 2", n)
	}
	if v := e.versionRowByID(old); v.To != "2027-04-01" {
		t.Fatalf("old version ends %q, want 2027-04-01", v.To)
	}
	if got := e.revision(); got <= revision {
		t.Fatalf("revision %d did not move past %d", got, revision)
	}
	var makerEmail, checkerEmail, changeID string
	err := e.pool.QueryRow(context.Background(), `SELECT maker_email, checker_email, change_id FROM settings_history WHERE target_key = $1`, key).
		Scan(&makerEmail, &checkerEmail, &changeID)
	if err != nil {
		t.Fatal(err)
	}
	if makerEmail != maker.Email || checkerEmail != checker.Email || changeID != c.Id {
		t.Fatalf("history = %s, %s, %s", makerEmail, checkerEmail, changeID)
	}
	// The maker hears about the decision (BR25).
	if n := e.notificationsOf(maker.ID); n != 1 {
		t.Fatalf("maker has %d notifications, want 1", n)
	}
}

func TestParallelApproveAndRejectGiveOneDecisionAndOneConflict(t *testing.T) { // AC24
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	key := e.rate()
	maker := e.maker()
	checkerA, checkerB := e.approver(), e.approver()

	for round, from := range []string{"2027-04-01", "2027-05-01", "2027-06-01"} {
		c := e.submitted(maker, key, e.versionBody("global", nil, 5+round, from, "Round"))
		var wg sync.WaitGroup
		start := make(chan struct{})
		recs := make([]*httptest.ResponseRecorder, 2)
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			recs[0] = e.approve(checkerA, c.Id, checkerPassword)
		}()
		go func() {
			defer wg.Done()
			<-start
			recs[1] = e.reject(checkerB, c.Id, "no")
		}()
		close(start)
		wg.Wait()

		ok, conflict := 0, 0
		for _, rec := range recs {
			switch rec.Code {
			case http.StatusOK:
				ok++
			case http.StatusConflict:
				conflict++
			default:
				t.Fatalf("round %d: status %d, body %s", round, rec.Code, rec.Body.String())
			}
		}
		if ok != 1 || conflict != 1 {
			t.Fatalf("round %d: %d ok and %d conflict, want 1 and 1", round, ok, conflict)
		}
		st := e.changeRowByID(c.Id).Status
		versions := e.versionCount(key)
		if (st == "approved") != (recs[0].Code == http.StatusOK) {
			t.Fatalf("round %d: status %s with approve answering %d", round, st, recs[0].Code)
		}
		if st == "rejected" && versions != 0 && round == 0 {
			t.Fatalf("a rejected change left %d versions", versions)
		}
	}
}

func TestASecondDecisionIsRefused(t *testing.T) { // BR17
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	key := e.rate()
	c := e.submitted(e.maker(), key, e.versionBody("global", nil, 5.5, "2027-04-01", "Naikkan"))
	checker := e.approver()
	wantStatus(t, e.reject(checker, c.Id, "tidak"), http.StatusOK)
	wantError(t, e.approve(checker, c.Id, checkerPassword), http.StatusConflict, "CONFLICT")
	wantError(t, e.reject(checker, c.Id, ""), http.StatusConflict, "CONFLICT")
	if st := e.changeRowByID(c.Id).Status; st != "rejected" {
		t.Fatalf("status = %s, want rejected", st)
	}
	if n := e.versionCount(key); n != 0 {
		t.Fatalf("a rejected change left %d versions", n)
	}
}

// ---- BR18: a start date that began expires the change (AC25) --------------------------------------------

func TestApprovalAfterTheStartDateExpiresTheChange(t *testing.T) { // AC25
	clock := newMovingClock(time.Date(2027, 1, 15, 10, 0, 0, 0, jakarta))
	e := newEnvAt(t, clock.now)
	e.defaultWorkflow()
	key := e.rate()
	maker := e.maker()
	c := e.submitted(maker, key, e.versionBody("global", nil, 5.5, "2027-02-01", "Naikkan"))

	clock.set(time.Date(2027, 2, 2, 10, 0, 0, 0, jakarta))
	checker := e.approver()
	wantError(t, e.approve(checker, c.Id, checkerPassword), http.StatusConflict, "CHANGE_EXPIRED")
	if st := e.changeRowByID(c.Id).Status; st != "expired" {
		t.Fatalf("status = %s, want expired", st)
	}
	if n := e.versionCount(key); n != 0 {
		t.Fatalf("an expired change left %d versions", n)
	}
	if n := e.notificationsOf(maker.ID); n != 1 {
		t.Fatalf("maker has %d notifications, want 1 for the expiry", n)
	}
}

// S02: the expiry on a decision writes one activity row that names the change id.
func TestExpiryOnDecideWritesOneActivityRow(t *testing.T) {
	clock := newMovingClock(time.Date(2027, 1, 15, 10, 0, 0, 0, jakarta))
	e := newEnvAt(t, clock.now)
	e.defaultWorkflow()
	key := e.rate()
	c := e.submitted(e.maker(), key, e.versionBody("global", nil, 5.5, "2027-02-01", "Naikkan"))
	before := len(e.activityLog())

	clock.set(time.Date(2027, 2, 2, 10, 0, 0, 0, jakarta))
	wantError(t, e.approve(e.approver(), c.Id, checkerPassword), http.StatusConflict, "CHANGE_EXPIRED")

	log := e.activityLog()
	if len(log) != before+1 || !strings.Contains(log[len(log)-1], c.Id) {
		t.Fatalf("activity log = %v, want one new row with change id %s", log, c.Id)
	}
}

// ---- BR21, BR22: workflow versions (AC28, AC47, AC48, AB5) --------------------------------------------

func TestAChangeKeepsTheStepsOfTheWorkflowVersionOfItsSubmitDate(t *testing.T) { // AC28
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.seedApproval()
	two := []stepSpec{{rbac.SettingsApprove, rbac.CompanyAccessAll, 24, ""}, {rbac.SettingsApprove, rbac.CompanyAccessAll, 24, ""}}
	e.workflow("", "2020-01-01", "2027-06-01", two...)
	e.workflow("", "2027-06-01", "", stepSpec{rbac.SettingsApprove, rbac.CompanyAccessAll, 24, ""})
	key := e.rate()
	c := e.submitted(e.maker(), key, e.versionBody("global", nil, 5.5, "2027-07-01", "Naikkan"))
	if c.StepCount != 2 {
		t.Fatalf("step count = %d, want 2", c.StepCount)
	}
	checker := e.approver()
	wantStatus(t, e.approve(checker, c.Id, checkerPassword), http.StatusOK)
	if r := e.changeRowByID(c.Id); r.Status != "pending" || r.CurrentStep != 2 {
		t.Fatalf("after step 1: %+v, want pending at step 2", r)
	}
	wantStatus(t, e.approve(checker, c.Id, checkerPassword), http.StatusOK)
	if st := e.changeRowByID(c.Id).Status; st != "approved" {
		t.Fatalf("status = %s, want approved after both steps", st)
	}
	if n := e.versionCount(key); n != 1 {
		t.Fatalf("%d versions, want 1", n)
	}
}

func TestAChangeFollowsTheWorkflowOfItsCompanyElseTheAllCompaniesOne(t *testing.T) { // AC47
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.seedApproval()
	companyX := e.company("X", "Company X", true)
	typeID := e.item("location_type", "OFC", "Office", true)
	loc := e.location(companyX, typeID, "L1", "Location 1", true)
	step := stepSpec{rbac.SettingsApprove, rbac.CompanyAccessAll, 24, ""}
	e.workflow("", "2020-01-01", "", step, step)
	e.workflow(companyX, "2020-01-01", "", step)
	key := e.sensitive("test.loc_rate", "location", "division")

	maker := e.maker()
	atLocation := e.submitted(maker, key, e.versionBody("location", loc, 5, "2027-04-01", "Lokasi"))
	if atLocation.StepCount != 1 {
		t.Fatalf("a location of company X has %d steps, want 1 (WX)", atLocation.StepCount)
	}
	division := e.division("div-x", "")
	atDivision := e.submitted(maker, key, e.versionBody("division", division, 5, "2027-04-01", "Divisi"))
	if atDivision.StepCount != 2 {
		t.Fatalf("a division has %d steps, want 2 (WA)", atDivision.StepCount)
	}
}

func TestAStepWhoseConditionIsFalseIsSkippedAndAChangeKeepsOneStep(t *testing.T) { // BR21
	restore := settings.SetChangeCondition("never", func(string) bool { return false })
	defer restore()
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.seedApproval()
	step := stepSpec{rbac.SettingsApprove, rbac.CompanyAccessAll, 24, ""}
	skipped := stepSpec{rbac.SettingsApprove, rbac.CompanyAccessAll, 24, "never"}
	key := e.rate()
	maker := e.maker()

	workflowID := e.workflow("", "2020-01-01", "", skipped, step)
	c := e.submitted(maker, key, e.versionBody("global", nil, 5.5, "2027-04-01", "Naikkan"))
	if c.StepCount != 1 || c.CurrentStep != 2 {
		t.Fatalf("step count %d at step %d, want 1 live step at step 2", c.StepCount, c.CurrentStep)
	}
	wantStatus(t, e.approve(e.approver(), c.Id, checkerPassword), http.StatusOK)
	if st := e.changeRowByID(c.Id).Status; st != "approved" {
		t.Fatalf("status = %s, want approved after the one live step", st)
	}

	mustExec(t, e.pool, `DELETE FROM workflow_steps WHERE version_id = $1`, workflowID)
	mustExec(t, e.pool, `INSERT INTO workflow_steps (version_id, step_order, approver_permission, escalation_permission, condition, time_limit_hours)
		VALUES ($1, 1, 'settings:approve', 'company:access:all', 'never', 24)`, workflowID)
	wantError(t, e.create(maker, key, e.versionBody("global", nil, 6, "2027-05-01", "Semua dilewati")), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
}

func TestAWorkflowVersionForAllCompaniesNeedsTheAllCompaniesKey(t *testing.T) { // AC48
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	companyX := e.company("X", "Company X", true)
	actor := e.companyMaker(companyX)
	body := func(company any) map[string]any {
		return map[string]any{
			"company_id": company, "effective_from": "2027-04-01", "reason": "Ubah alur", "idempotency_key": e.newKey(),
			"steps": []map[string]any{{"approver_permission": rbac.SettingsApprove, "escalation_permission": rbac.CompanyAccessAll, "condition": nil, "time_limit_hours": 24}},
		}
	}
	path := "/api/app/settings/workflows/" + processKey + "/versions"
	wantError(t, e.do(http.MethodPost, path, actor.Token, body(nil)), http.StatusForbidden, "FORBIDDEN")
	rec := e.do(http.MethodPost, path, actor.Token, body(companyX))
	wantStatus(t, rec, http.StatusAccepted)
	var c contract.ResponseSettingsChange
	strictData(t, rec, &c)
	if c.TargetType != contract.Workflow || c.Status != contract.SettingsChangeStatusPending {
		t.Fatalf("change = %+v", c)
	}
	// A company outside the access list is not found.
	other := e.company("Y", "Company Y", true)
	wantError(t, e.do(http.MethodPost, path, actor.Token, body(other)), http.StatusNotFound, "NOT_FOUND")
}

func TestAWorkflowChangeIsPendingAndTheMakerCannotApproveIt(t *testing.T) { // AB5
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	maker := e.makerApprover()
	path := "/api/app/settings/workflows/" + processKey + "/versions"
	weaker := map[string]any{
		"company_id": nil, "effective_from": "2027-04-01", "reason": "Satu langkah", "idempotency_key": e.newKey(),
		"steps": []map[string]any{{"approver_permission": rbac.SettingsApprove, "escalation_permission": rbac.CompanyAccessAll, "condition": nil, "time_limit_hours": 1}},
	}
	rec := e.do(http.MethodPost, path, maker.Token, weaker)
	wantStatus(t, rec, http.StatusAccepted)
	var c contract.ResponseSettingsChange
	strictData(t, rec, &c)
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM workflow_versions`); n != 1 {
		t.Fatalf("%d workflow versions before the approval, want 1", n)
	}
	wantError(t, e.approve(maker, c.Id, checkerPassword), http.StatusForbidden, "FORBIDDEN")

	checker := e.approver()
	wantStatus(t, e.approve(checker, c.Id, checkerPassword), http.StatusOK)
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM workflow_versions`); n != 2 {
		t.Fatalf("%d workflow versions after the approval, want 2", n)
	}
	var hours int
	if err := e.pool.QueryRow(context.Background(), `SELECT s.time_limit_hours FROM workflow_steps s
		JOIN workflow_versions v ON v.id = s.version_id WHERE v.effective_from = '2027-04-01'`).Scan(&hours); err != nil || hours != 1 {
		t.Fatalf("new version step hours = %d, err = %v", hours, err)
	}
	if to := queryString(t, e.pool, `SELECT effective_to::text FROM workflow_versions WHERE effective_from = '2020-01-01'`); to != "2027-04-01" {
		t.Fatalf("old workflow version ends %s, want 2027-04-01", to)
	}
}

func TestAWorkflowVersionRefusesAnUnknownApproverKey(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	body := map[string]any{
		"company_id": nil, "effective_from": "2027-04-01", "reason": "Ubah", "idempotency_key": e.newKey(),
		"steps": []map[string]any{{"approver_permission": "user:delete", "escalation_permission": rbac.CompanyAccessAll, "condition": nil, "time_limit_hours": 24}},
	}
	rec := e.do(http.MethodPost, "/api/app/settings/workflows/"+processKey+"/versions", e.maker().Token, body)
	wantError(t, rec, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
}

// ---- BR25: notifications (AC31) ------------------------------------------------------------------------

func TestANewChangeNotifiesTheCheckersOfStepOneAndNotTheMaker(t *testing.T) { // AC31
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	key := e.rate()
	maker := e.makerApprover()
	b, c := e.approver(), e.approver()
	outsider := e.checker(rbac.SettingsRead)

	e.submitted(maker, key, e.versionBody("global", nil, 5.5, "2027-04-01", "Naikkan"))
	for name, a := range map[string]actor{"B": b, "C": c} {
		if n := e.notificationsOf(a.ID); n != 1 {
			t.Fatalf("checker %s has %d notifications, want 1", name, n)
		}
	}
	if n := e.notificationsOf(maker.ID); n != 0 {
		t.Fatalf("maker has %d notifications, want 0", n)
	}
	if n := e.notificationsOf(outsider.ID); n != 0 {
		t.Fatalf("an account without the key has %d notifications, want 0", n)
	}
	var title string
	if err := e.pool.QueryRow(context.Background(), `SELECT title FROM notifications WHERE account_id = $1`, b.ID).Scan(&title); err != nil {
		t.Fatal(err)
	}
	if title != "Menunggu: Fixture "+key {
		t.Fatalf("title = %q, want the rendered template", title)
	}
}

// pushOn gives the env a pusher and the Settings list that makes GENERAL push, as the API process has
// them with the VAPID keys set. The fixture rows go with the test (the env reset keeps the key).
func (e *env) pushOn() {
	e.t.Helper()
	cleanup := func() {
		for _, stmt := range []string{
			`DELETE FROM settings_parameter_versions WHERE parameter_key = 'notification.push_types'`,
			`DELETE FROM settings_parameters WHERE key = 'notification.push_types'`,
			`DELETE FROM river_job WHERE kind IN ('notification_push_fanout', 'notification_push_send')`,
		} {
			mustExec(e.t, e.pool, stmt)
		}
	}
	cleanup()
	e.t.Cleanup(cleanup)
	mustExec(e.t, e.pool, `INSERT INTO settings_parameters (key, owner_module, name, value_type, value_schema, scope_levels, updated_at)
		VALUES ('notification.push_types', 'notification', 'Types that push', 'object', '{"type":"object"}'::jsonb, ARRAY['global']::settings_scope_level[], now())`)
	mustExec(e.t, e.pool, `INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
		VALUES ('notification.push_types', 'global', '{"types":["GENERAL"]}'::jsonb, '2026-01-01', now())`)

	d := e.deps
	d.Pusher = &notify.Pusher{Jobs: d.Jobs, Reader: platformsettings.NewReader(), Enabled: true}
	mux := httpx.NewRouter()
	settings.Register(mux, d)
	e.handler = dbtest.ValidateResponses(e.t, httpx.Base(mux))
}

func (e *env) fanoutJobs() int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM river_job WHERE kind = 'notification_push_fanout'`)
}

// BR33, BR34, AC49 (enqueue part): the change writes its notifications through InsertAndPush, so the
// same commit inserts one fan-out job that names the rows of the checkers.
func TestANewChangeInsertsOnePushFanoutJobWithItsNotifications(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	key := e.rate()
	maker := e.makerApprover()
	b, c := e.approver(), e.approver()
	e.pushOn()

	e.submitted(maker, key, e.versionBody("global", nil, 5.5, "2027-04-01", "Naikkan"))

	if n := e.fanoutJobs(); n != 1 {
		t.Fatalf("fan-out jobs = %d, want 1 for the one submit", n)
	}
	var raw []byte
	if err := e.pool.QueryRow(context.Background(), `SELECT args FROM river_job WHERE kind = 'notification_push_fanout'`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var args notify.FanoutArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		t.Fatal(err)
	}
	var rows int
	if err := e.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM notifications WHERE id = ANY($1) AND account_id = ANY($2)`, args.NotificationIDs, []string{b.ID, c.ID}).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if len(args.NotificationIDs) != 2 || rows != 2 {
		t.Fatalf("job ids = %v, rows of the two checkers = %d, want the two notification rows", args.NotificationIDs, rows)
	}
}

// BR42, AC47: a process without a pusher (VAPID keys not set) writes the notification rows and no job.
func TestANewChangeInsertsNoPushJobWithoutAPusher(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	key := e.rate()
	maker := e.makerApprover()
	checker := e.approver()
	mustExec(t, e.pool, `DELETE FROM river_job WHERE kind = 'notification_push_fanout'`)

	e.submitted(maker, key, e.versionBody("global", nil, 5.5, "2027-04-01", "Naikkan"))

	if n := e.notificationsOf(checker.ID); n != 1 {
		t.Fatalf("checker has %d notifications, want 1: the row exists without a pusher", n)
	}
	if n := e.fanoutJobs(); n != 0 {
		t.Fatalf("fan-out jobs = %d, want 0 without a pusher", n)
	}
}

// ---- BR26: company scope (AC46) ------------------------------------------------------------------------

func TestAChangeOutsideTheCompanyScopeIsLeftOutAndAnswers404(t *testing.T) { // AC46
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	companyX := e.company("X", "Company X", true)
	companyY := e.company("Y", "Company Y", true)
	typeID := e.item("location_type", "OFC", "Office", true)
	locY := e.location(companyY, typeID, "LY", "Location Y", true)
	key := e.sensitive("test.loc_rate", "location")

	makerY := e.companyMaker(companyY)
	c := e.submitted(makerY, key, e.versionBody("location", locY, 5, "2027-04-01", "Lokasi Y"))

	readerX := e.staff(rbac.SettingsRead)
	e.grantCompanies(readerX.ID, companyX)
	list := e.do(http.MethodGet, "/api/app/settings/changes?status=pending", readerX.Token, nil)
	wantStatus(t, list, http.StatusOK)
	var page contract.ResponseSettingsChangeList
	strictData(t, list, &page)
	if len(page.Items) != 0 || page.Total != 0 {
		t.Fatalf("reader of company X sees %d changes (total %d), want 0", len(page.Items), page.Total)
	}
	wantError(t, e.do(http.MethodGet, changePath(c.Id), readerX.Token, nil), http.StatusNotFound, "NOT_FOUND")

	readerY := e.staff(rbac.SettingsRead)
	e.grantCompanies(readerY.ID, companyY)
	list = e.do(http.MethodGet, "/api/app/settings/changes?status=pending", readerY.Token, nil)
	strictData(t, list, &page)
	if len(page.Items) != 1 || page.Items[0].Id != c.Id {
		t.Fatalf("reader of company Y sees %+v", page.Items)
	}
}

func TestAnApproverWithoutTheAllCompaniesKeyCannotDecideAGlobalChange(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	companyX := e.company("X", "Company X", true)
	key := e.rate()
	c := e.submitted(e.maker(), key, e.versionBody("global", nil, 5.5, "2027-04-01", "Naikkan"))
	limited := e.checker(rbac.SettingsRead, rbac.SettingsApprove)
	e.grantCompanies(limited.ID, companyX)
	wantError(t, e.approve(limited, c.Id, checkerPassword), http.StatusForbidden, "FORBIDDEN")
	wantError(t, e.reject(limited, c.Id, ""), http.StatusForbidden, "FORBIDDEN")
	if st := e.changeRowByID(c.Id).Status; st != "pending" {
		t.Fatalf("status = %s, want pending", st)
	}
}

// ---- BR37: act-as (AC50) -------------------------------------------------------------------------------

func TestDuringActAsApproveAndRejectAnswer403AndTheChangeStaysPending(t *testing.T) { // AC50
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	key := e.rate()
	c := e.submitted(e.maker(), key, e.versionBody("global", nil, 5.5, "2027-04-01", "Naikkan"))
	realActor := e.staff(rbac.SettingsRead)
	token, _, _ := e.actAsToken(realActor, "actas-checker", rbac.SettingsRead, rbac.SettingsApprove, rbac.CompanyAccessAll)

	approve := e.do(http.MethodPost, changePath(c.Id)+"/approve", token, map[string]any{"password": checkerPassword, "idempotency_key": e.newKey()})
	wantError(t, approve, http.StatusForbidden, "ACT_AS_BLOCKED")
	reject := e.do(http.MethodPost, changePath(c.Id)+"/reject", token, map[string]any{"idempotency_key": e.newKey()})
	wantError(t, reject, http.StatusForbidden, "ACT_AS_BLOCKED")
	if st := e.changeRowByID(c.Id).Status; st != "pending" {
		t.Fatalf("status = %s, want pending", st)
	}
	// A workflow version also starts an approval, so act-as refuses it.
	maker, _, _ := e.actAsToken(realActor, "actas-maker", rbac.SettingsRead, rbac.SettingsManage, rbac.CompanyAccessAll)
	body := map[string]any{
		"company_id": nil, "effective_from": "2027-04-01", "reason": "Ubah", "idempotency_key": e.newKey(),
		"steps": []map[string]any{{"approver_permission": rbac.SettingsApprove, "escalation_permission": rbac.CompanyAccessAll, "condition": nil, "time_limit_hours": 24}},
	}
	wantError(t, e.do(http.MethodPost, "/api/app/settings/workflows/"+processKey+"/versions", maker, body), http.StatusForbidden, "ACT_AS_BLOCKED")
}

// ---- AB9: password guessing ----------------------------------------------------------------------------

func TestTheApprovalPasswordCheckIsRateLimited(t *testing.T) { // AB9
	e := newEnvConfig(t, clockAt(2027, 3, 1, 10, 0), config.Config{SettingsApproveRateMax: 3, SettingsApproveRateWindowSec: 60})
	e.defaultWorkflow()
	key := e.rate()
	c := e.submitted(e.maker(), key, e.versionBody("global", nil, 5.5, "2027-04-01", "Naikkan"))
	checker := e.approver()
	for i := 0; i < 3; i++ {
		wantError(t, e.approve(checker, c.Id, "guess"), http.StatusUnauthorized, "")
	}
	rec := e.approve(checker, c.Id, checkerPassword)
	wantStatus(t, rec, http.StatusTooManyRequests)
	if st := e.changeRowByID(c.Id).Status; st != "pending" {
		t.Fatalf("status = %s, want pending after the limit", st)
	}
	// The limit is per account: another checker still passes.
	other := e.approver()
	wantStatus(t, e.approve(other, c.Id, checkerPassword), http.StatusOK)
}

// ---- Lock order and idempotency (flow.md → Lock order) ----------------------------------------------------

func TestApproveWaitsOnTheScopeLockAndThenApplies(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	key := e.rate()
	c := e.submitted(e.maker(), key, e.versionBody("global", nil, 5.5, "2027-04-01", "Naikkan"))
	checker := e.approver()

	release := e.holdScopeLock(key + "|global")
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- e.approve(checker, c.Id, checkerPassword) }()
	e.waitForLockWaiter()
	select {
	case rec := <-done:
		t.Fatalf("approve finished while the scope lock was held: %d %s", rec.Code, rec.Body.String())
	case <-time.After(150 * time.Millisecond):
	}
	release()
	wantStatus(t, <-done, http.StatusOK)
	if n := e.versionCount(key); n != 1 {
		t.Fatalf("%d versions, want 1", n)
	}
}

func TestRejectWaitsOnTheChangeRowAndAnswers409WhenAnotherDecisionWon(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	key := e.rate()
	c := e.submitted(e.maker(), key, e.versionBody("global", nil, 5.5, "2027-04-01", "Naikkan"))
	rejecter, winner := e.approver(), e.approver()

	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if _, err := tx.Exec(ctx, `SELECT 1 FROM settings_change_steps WHERE change_id = $1 FOR UPDATE`, c.Id); err != nil {
		t.Fatal(err)
	}
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- e.reject(rejecter, c.Id, "") }()
	e.waitForRowWaiter()
	select {
	case rec := <-done:
		t.Fatalf("reject finished while the step row was locked: %d", rec.Code)
	case <-time.After(150 * time.Millisecond):
	}
	if _, err := tx.Exec(ctx, `UPDATE settings_change_steps SET status = 'approved', decided_by = $2, decided_at = now() WHERE change_id = $1`, c.Id, winner.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE settings_changes SET status = 'approved', decided_at = now() WHERE id = $1`, c.Id); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	wantError(t, <-done, http.StatusConflict, "CONFLICT")
}

func TestApproveWaitsOnTheIdempotencyRequestLock(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	key := e.rate()
	c := e.submitted(e.maker(), key, e.versionBody("global", nil, 5.5, "2027-04-01", "Naikkan"))
	checker := e.approver()
	request := e.newKey()

	release := e.holdRequestLock(checker.ID, request)
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		done <- e.do(http.MethodPost, changePath(c.Id)+"/approve", checker.Token, map[string]any{"password": checkerPassword, "idempotency_key": request})
	}()
	e.waitForLockWaiter()
	select {
	case rec := <-done:
		t.Fatalf("approve finished while the request lock was held: %d", rec.Code)
	case <-time.After(150 * time.Millisecond):
	}
	release()
	wantStatus(t, <-done, http.StatusOK)
}

func TestAnApproveReplayReturnsTheFirstResult(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	key := e.rate()
	c := e.submitted(e.maker(), key, e.versionBody("global", nil, 5.5, "2027-04-01", "Naikkan"))
	checker := e.approver()
	body := map[string]any{"password": checkerPassword, "idempotency_key": e.newKey(), "note": "ok"}
	wantStatus(t, e.do(http.MethodPost, changePath(c.Id)+"/approve", checker.Token, body), http.StatusOK)
	wantStatus(t, e.do(http.MethodPost, changePath(c.Id)+"/approve", checker.Token, body), http.StatusOK)
	if n := e.versionCount(key); n != 1 {
		t.Fatalf("%d versions after a replay, want 1", n)
	}
	body["note"] = "another"
	wantError(t, e.do(http.MethodPost, changePath(c.Id)+"/approve", checker.Token, body), http.StatusConflict, "IDEMPOTENCY_KEY_REUSED")
}

// ---- Correct and cancel through a pending change -------------------------------------------------------

func TestASensitiveCorrectAndCancelArePendingChangesThatApplyOnApproval(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	key := e.rate()
	versionID := e.version(key, "global", "", "", "4.0", "2027-06-01", "")
	maker := e.maker()
	checker := e.approver()

	put := e.do(http.MethodPut, versionsPath(key)+"/"+versionID, maker.Token, e.versionBody("global", nil, 6.5, "2027-06-01", "Koreksi"))
	wantStatus(t, put, http.StatusAccepted)
	var corrected contract.ResponseSettingsChange
	strictData(t, put, &corrected)
	if corrected.Action != contract.Correct {
		t.Fatalf("action = %s", corrected.Action)
	}
	// The versions list names the open change; a second write on the version is refused.
	list := e.do(http.MethodGet, versionsPath(key), maker.Token, nil)
	var versions contract.ResponseSettingsVersionList
	strictData(t, list, &versions)
	if len(versions.Items) != 1 || versions.Items[0].PendingChangeId == nil || *versions.Items[0].PendingChangeId != corrected.Id {
		t.Fatalf("versions = %+v", versions.Items)
	}
	cancel := e.do(http.MethodPost, versionsPath(key)+"/"+versionID+"/cancel", maker.Token, map[string]any{"reason": "Batal", "idempotency_key": e.newKey()})
	wantError(t, cancel, http.StatusConflict, "CONFLICT")

	wantStatus(t, e.approve(checker, corrected.Id, checkerPassword), http.StatusOK)
	if v := e.versionRowByID(versionID); v.Value != "6.5" {
		t.Fatalf("value = %s, want 6.5", v.Value)
	}

	cancel = e.do(http.MethodPost, versionsPath(key)+"/"+versionID+"/cancel", maker.Token, map[string]any{"reason": "Batal", "idempotency_key": e.newKey()})
	wantStatus(t, cancel, http.StatusAccepted)
	var cancelled contract.ResponseSettingsChange
	strictData(t, cancel, &cancelled)
	if v := e.versionRowByID(versionID); v.Cancelled {
		t.Fatal("the version was cancelled before the approval")
	}
	wantStatus(t, e.approve(checker, cancelled.Id, checkerPassword), http.StatusOK)
	if v := e.versionRowByID(versionID); !v.Cancelled {
		t.Fatal("the version is not cancelled after the approval")
	}
}

// ---- Reads ---------------------------------------------------------------------------------------------

func TestTheWorklistAndTheDetailShowWhoMayDecide(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	key := e.rate()
	maker := e.makerApprover()
	c := e.submitted(maker, key, e.versionBody("global", nil, 5.5, "2027-04-01", "Naikkan"))
	checker := e.approver()

	var page contract.ResponseSettingsChangeList
	rec := e.do(http.MethodGet, "/api/app/settings/changes?status=pending&assigned_to_me=true", checker.Token, nil)
	wantStatus(t, rec, http.StatusOK)
	strictData(t, rec, &page)
	if len(page.Items) != 1 || page.Items[0].Id != c.Id {
		t.Fatalf("assigned list = %+v", page.Items)
	}
	rec = e.do(http.MethodGet, "/api/app/settings/changes?status=pending&assigned_to_me=true", maker.Token, nil)
	strictData(t, rec, &page)
	if len(page.Items) != 0 {
		t.Fatalf("the maker is assigned %d changes, want 0", len(page.Items))
	}
	rec = e.do(http.MethodGet, "/api/app/settings/changes?made_by_me=true", maker.Token, nil)
	strictData(t, rec, &page)
	if len(page.Items) != 1 {
		t.Fatalf("made-by-me list has %d items, want 1", len(page.Items))
	}
	// `made_by_me` needs the manage key, `assigned_to_me` the approve key.
	wantError(t, e.do(http.MethodGet, "/api/app/settings/changes?made_by_me=true", checker.Token, nil), http.StatusForbidden, "FORBIDDEN")
	readOnly := e.staff(rbac.SettingsRead)
	wantError(t, e.do(http.MethodGet, "/api/app/settings/changes?assigned_to_me=true", readOnly.Token, nil), http.StatusForbidden, "FORBIDDEN")

	var detail contract.ResponseSettingsChangeDetail
	rec = e.do(http.MethodGet, changePath(c.Id), checker.Token, nil)
	wantStatus(t, rec, http.StatusOK)
	strictData(t, rec, &detail)
	if !detail.CanDecide || len(detail.Steps) != 1 || detail.Steps[0].Status != contract.SettingsStepStatusWaiting {
		t.Fatalf("detail for the checker = %+v", detail)
	}
	rec = e.do(http.MethodGet, changePath(c.Id), maker.Token, nil)
	strictData(t, rec, &detail)
	if detail.CanDecide {
		t.Fatal("the maker can decide the own change")
	}
	wantError(t, e.do(http.MethodGet, changePath(missingID), checker.Token, nil), http.StatusNotFound, "NOT_FOUND")
}

func TestTheWorkflowEndpointsReadProcessesAndVersions(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	defaultID := e.defaultWorkflow()
	companyX := e.company("X", "Company X", true)
	companyY := e.company("Y", "Company Y", true)
	step := stepSpec{rbac.SettingsApprove, rbac.CompanyAccessAll, 24, ""}
	e.workflow(companyX, "2020-01-01", "", step)
	versionY := e.workflow(companyY, "2020-01-01", "", step, step)
	reader := e.staff(rbac.SettingsRead)
	e.grantCompanies(reader.ID, companyX)

	var list contract.ResponseSettingsWorkflowList
	rec := e.do(http.MethodGet, "/api/app/settings/workflows", reader.Token, nil)
	wantStatus(t, rec, http.StatusOK)
	strictData(t, rec, &list)
	// Other modules add their processes, so the process of this module is found by key.
	found := false
	for _, item := range list.Items {
		if item.Key == processKey {
			found = true
			if item.CurrentVersion == nil || item.CurrentVersion.StepCount != 1 {
				t.Fatalf("workflow %s = %+v", processKey, item)
			}
		}
	}
	if !found {
		t.Fatalf("workflows = %+v, want one with the key %s", list.Items, processKey)
	}
	var detail contract.ResponseSettingsWorkflowDetail
	rec = e.do(http.MethodGet, "/api/app/settings/workflows/"+processKey, reader.Token, nil)
	wantStatus(t, rec, http.StatusOK)
	strictData(t, rec, &detail)
	if detail.Key != processKey || len(detail.ApproverPermissions) == 0 {
		t.Fatalf("detail = %+v", detail)
	}
	wantError(t, e.do(http.MethodGet, "/api/app/settings/workflows/unknown.process", reader.Token, nil), http.StatusNotFound, "NOT_FOUND")

	var versions contract.ResponseSettingsWorkflowVersionList
	rec = e.do(http.MethodGet, "/api/app/settings/workflows/"+processKey+"/versions", reader.Token, nil)
	wantStatus(t, rec, http.StatusOK)
	strictData(t, rec, &versions)
	if len(versions.Items) != 2 {
		t.Fatalf("reader of X sees %d versions, want the all-companies one and X", len(versions.Items))
	}
	var one contract.ResponseSettingsWorkflowVersionDetail
	rec = e.do(http.MethodGet, "/api/app/settings/workflows/"+processKey+"/versions/"+defaultID, reader.Token, nil)
	wantStatus(t, rec, http.StatusOK)
	strictData(t, rec, &one)
	if len(one.Steps) != 1 || one.Steps[0].Order != 1 || one.Company != nil {
		t.Fatalf("version = %+v", one)
	}
	wantError(t, e.do(http.MethodGet, "/api/app/settings/workflows/"+processKey+"/versions/"+versionY, reader.Token, nil), http.StatusNotFound, "NOT_FOUND")
}

// TestWorkflowResponsePermissionShapeUnchanged_H06: approver_permission became nullable in T10. A PERMISSION
// step still answers the old field with a non-null string, so an old client keeps reading it (H06).
func TestWorkflowResponsePermissionShapeUnchanged_H06(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	versionID := e.defaultWorkflow()
	reader := e.staff(rbac.SettingsRead)

	var one contract.ResponseSettingsWorkflowVersionDetail
	rec := e.do(http.MethodGet, "/api/app/settings/workflows/"+processKey+"/versions/"+versionID, reader.Token, nil)
	wantStatus(t, rec, http.StatusOK)
	strictData(t, rec, &one)

	if len(one.Steps) != 1 {
		t.Fatalf("steps = %+v, want one", one.Steps)
	}
	got := one.Steps[0].ApproverPermission
	if got == nil || *got != rbac.SettingsApprove {
		t.Fatalf("approver_permission = %v, want %q", got, rbac.SettingsApprove)
	}

	// The wire key is a literal here, not the generated DTO tag: a rename of the tag in the server and in the DTO
	// together would pass the check above and still break an old client (tolock-r1-r1-s0-F1).
	var raw struct {
		Data struct {
			Steps []map[string]any `json:"steps"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if len(raw.Data.Steps) != 1 {
		t.Fatalf("raw steps = %+v, want one", raw.Data.Steps)
	}
	value, present := raw.Data.Steps[0]["approver_permission"]
	if !present {
		t.Fatalf("the step has no approver_permission key: %+v", raw.Data.Steps[0])
	}
	if text, ok := value.(string); !ok || text != rbac.SettingsApprove {
		t.Fatalf("approver_permission = %#v, want the string %q", value, rbac.SettingsApprove)
	}
}

// ---- Route chain (S01) ---------------------------------------------------------------------------------

func TestTheChangeAndWorkflowRoutesAnswer401And403(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	nobody := e.staff()
	routes := []struct{ method, path string }{
		{http.MethodGet, "/api/app/settings/changes"},
		{http.MethodGet, changePath(missingID)},
		{http.MethodPost, changePath(missingID) + "/approve"},
		{http.MethodPost, changePath(missingID) + "/reject"},
		{http.MethodGet, "/api/app/settings/workflows"},
		{http.MethodGet, "/api/app/settings/workflows/" + processKey},
		{http.MethodGet, "/api/app/settings/workflows/" + processKey + "/versions"},
		{http.MethodGet, "/api/app/settings/workflows/" + processKey + "/versions/" + missingID},
		{http.MethodPost, "/api/app/settings/workflows/" + processKey + "/versions"},
	}
	for _, r := range routes {
		wantError(t, e.do(r.method, r.path, "", nil), http.StatusUnauthorized, "")
		wantError(t, e.do(r.method, r.path, nobody.Token, nil), http.StatusForbidden, "")
	}
}
