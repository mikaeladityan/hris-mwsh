package settings_test

import (
	"net/http"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/authsettings"
)

// SP-BR3, SP-AC5 (plan T8b): the two session keys are checked against each other, at the save and again at the approval.
// The idle limit must not exceed the absolute limit in force from the day of the new version, and the absolute limit must
// not go below the idle limit. Equal values are allowed. The catalog gives each key only its own range (idle 1 to 90,
// absolute 7 to 90), so a value of one key may pass its own schema and still break the pair.
//
// The real catalog keys are used: the template database holds them, and a test deletes only its own versions.

var (
	idleKey     = authsettings.KeySessionIdleDays.String()
	absoluteKey = authsettings.KeySessionAbsoluteDays.String()
)

// wantPairIssue checks a 422 whose first issue has the given code and points at `value`.
func wantPairIssue(t *testing.T, body map[string]any, code string) {
	t.Helper()
	details, _ := body["details"].([]any)
	if len(details) != 1 {
		t.Fatalf("details = %v, want one issue", body["details"])
	}
	issue := details[0].(map[string]any)
	path, _ := issue["path"].([]any)
	if issue["code"] != code || len(path) != 1 || path[0] != "value" {
		t.Fatalf("issue = %v, want code %s at path [value]", issue, code)
	}
}

// AC5: given absolute 30, an idle value of 45 is refused with 422 and no change is made.
func TestSPAC5_SaveOfAnIdleValueAboveTheAbsoluteValueIsRefused(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	e.version(absoluteKey, "global", "", "", "30", "2027-01-01", "")

	rec := e.create(e.maker(), idleKey, e.versionBody("global", nil, 45, "2027-04-01", "Perpanjang"))

	wantPairIssue(t, wantError(t, rec, http.StatusUnprocessableEntity, "VALIDATION_ERROR"), "session_idle_exceeds_absolute")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM settings_changes`); n != 0 {
		t.Fatalf("%d changes after a refused save, want 0", n)
	}
}

// AC5: given idle 45, an absolute value of 30 is refused with 422.
func TestSPAC5_SaveOfAnAbsoluteValueBelowTheIdleValueIsRefused(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	e.version(idleKey, "global", "", "", "45", "2027-01-01", "")

	rec := e.create(e.maker(), absoluteKey, e.versionBody("global", nil, 30, "2027-04-01", "Perpendek"))

	wantPairIssue(t, wantError(t, rec, http.StatusUnprocessableEntity, "VALIDATION_ERROR"), "session_absolute_below_idle")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM settings_changes`); n != 0 {
		t.Fatalf("%d changes after a refused save, want 0", n)
	}
}

// AC5: absolute 90 with idle 7 is accepted, and so is the equal case (idle 30 with absolute 30, absolute 7 with idle 7).
func TestSPAC5_ACompatiblePairIsAcceptedAndTheEqualCaseToo(t *testing.T) {
	// No version of the other key: the code defaults count (idle 7, absolute 90). One open change for each key and scope
	// is the rule of the module, so each case has its own environment.
	for name, value := range map[string]int{"absolute 90 with idle 7": 90, "absolute 7 equal to idle 7": 7} {
		t.Run(name, func(t *testing.T) {
			e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
			e.defaultWorkflow()
			e.submitted(e.maker(), absoluteKey, e.versionBody("global", nil, value, "2027-04-01", "Pasangan sesuai"))
		})
	}
}

func TestSPAC5_AnIdleValueEqualToTheAbsoluteValueIsAccepted(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	e.version(absoluteKey, "global", "", "", "30", "2027-01-01", "")

	e.submitted(e.maker(), idleKey, e.versionBody("global", nil, 30, "2027-04-01", "Sama"))
}

// The pair is read on the day the new version starts: an absolute value that starts later counts from its own day.
func TestSPAC5_TheOtherValueIsReadOnTheStartDayOfTheNewVersion(t *testing.T) {
	setup := func(t *testing.T) *env {
		e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
		e.defaultWorkflow()
		e.version(absoluteKey, "global", "", "", "90", "2027-01-01", "2027-06-01")
		e.version(absoluteKey, "global", "", "", "30", "2027-06-01", "")
		return e
	}
	t.Run("before the shortening: accepted", func(t *testing.T) {
		// 45 days idle from 2027-04-01 is below the absolute value of that day (90).
		e := setup(t)
		e.submitted(e.maker(), idleKey, e.versionBody("global", nil, 45, "2027-04-01", "Sebelum pemendekan"))
	})
	t.Run("after the shortening: refused", func(t *testing.T) {
		// From 2027-06-01 the absolute value is 30.
		e := setup(t)
		rec := e.create(e.maker(), idleKey, e.versionBody("global", nil, 45, "2027-06-01", "Setelah pemendekan"))
		wantPairIssue(t, wantError(t, rec, http.StatusUnprocessableEntity, "VALIDATION_ERROR"), "session_idle_exceeds_absolute")
	})
}

// AC5, correct path: the correction of a pending future version is checked too.
func TestSPAC5_ACorrectionIsCheckedAtTheSave(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	e.version(absoluteKey, "global", "", "", "30", "2027-01-01", "")
	future := e.version(idleKey, "global", "", "", "10", "2027-04-01", "")

	rec := e.do(http.MethodPut, versionsPath(idleKey)+"/"+future, e.maker().Token, e.versionBody("global", nil, 45, "2027-04-01", "Naik"))

	wantPairIssue(t, wantError(t, rec, http.StatusUnprocessableEntity, "VALIDATION_ERROR"), "session_idle_exceeds_absolute")
}

// AC5, approval: a change that passed at the save is checked again when it is approved. Between the two, another change
// lowered the absolute value, so the approval answers 422, the change stays pending, and no version is written.
func TestSPAC5_AnApprovalIsCheckedAgainAndRefusedWhenThePairBroke(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	maker := e.maker()
	change := e.submitted(maker, idleKey, e.versionBody("global", nil, 45, "2027-04-01", "Perpanjang"))
	// The pending idle value passed against absolute 90. Now the absolute value in force from 2027-02-01 is 30.
	e.version(absoluteKey, "global", "", "", "30", "2027-02-01", "")
	before := e.versionCount(idleKey)

	rec := e.approve(e.approver(), change.Id, checkerPassword)

	wantPairIssue(t, wantError(t, rec, http.StatusUnprocessableEntity, "VALIDATION_ERROR"), "session_idle_exceeds_absolute")
	if st := e.changeRowByID(change.Id).Status; st != "pending" {
		t.Fatalf("status = %s, want pending: the refused approval decides nothing", st)
	}
	if n := e.versionCount(idleKey); n != before {
		t.Fatalf("%d idle versions, want %d: the refused approval wrote one", n, before)
	}
}

// AC5, approval: with a compatible pair the approval writes the version.
func TestSPAC5_AnApprovalOfACompatiblePairWritesTheVersion(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	change := e.submitted(e.maker(), idleKey, e.versionBody("global", nil, 45, "2027-04-01", "Perpanjang"))

	wantStatus(t, e.approve(e.approver(), change.Id, checkerPassword), http.StatusOK)

	if n := e.versionCount(idleKey); n != 1 {
		t.Fatalf("%d idle versions, want 1", n)
	}
}

// The rule is for the two session keys only: another sensitive key keeps its own schema rule.
func TestSPAC5_AnotherKeyIsNotChecked(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	key := e.rate()
	e.version(absoluteKey, "global", "", "", "7", "2027-01-01", "")

	e.submitted(e.maker(), key, e.versionBody("global", nil, 50, "2027-04-01", "Lain"))
}
