package privacynotice_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The three step holders and the author, as tokens. newSubmitEnv seeded the accounts with company A in their lists.
func (e *httpEnv) sec1Token() string {
	return e.reviewerToken(e.secID, rbac.PrivacyNoticeReviewSecurity)
}
func (e *httpEnv) legal1Token() string {
	return e.reviewerToken(e.legalID, rbac.PrivacyNoticeReviewLegal)
}
func (e *httpEnv) board1Token() string { return e.reviewerToken(e.boardID, rbac.PrivacyNoticeApprove) }

// inReviewVia makes a draft and submits it through the routes. HR is the author.
func (e *httpEnv) inReviewVia(title string) string {
	e.t.Helper()
	id := e.createVia(title)
	e.submitVia(id)
	return id
}

// P-AC2, P-AC4: the three holders approve in order through the routes. The detail after each decision moves
// current_step on, shows who decided, and tells each holder whether it may decide now (`can_decide`). The last
// approval publishes the version: the history holds three rows and the activity log one line per decision.
func TestApproveChainPublishesTheVersion_PAC2_PAC10(t *testing.T) {
	e := newHTTPEnv(t)
	id := e.inReviewVia("Rantai")

	atStart := dataVersion(t, e.do(http.MethodGet, versionPath(id), e.legal1Token(), nil), http.StatusOK)
	if atStart.CanDecide {
		t.Fatalf("legal1 can_decide = true at step 1, want false (step 1 is the security step)")
	}
	if !dataVersion(t, e.do(http.MethodGet, versionPath(id), e.sec1Token(), nil), http.StatusOK).CanDecide {
		t.Fatalf("sec1 can_decide = false at step 1, want true")
	}
	if dataVersion(t, e.do(http.MethodGet, versionPath(id), e.hrToken(), nil), http.StatusOK).CanDecide {
		t.Fatalf("the author can_decide = true, want false")
	}

	afterOne := dataVersion(t, e.do(http.MethodPost, approvePath(id), e.sec1Token(), nil), http.StatusOK)
	if afterOne.Status != contract.PrivacyNoticeStatusINREVIEW || afterOne.CurrentStep == nil || *afterOne.CurrentStep != 2 {
		t.Fatalf("after step 1: status %s, current_step %v; want IN_REVIEW and 2", afterOne.Status, afterOne.CurrentStep)
	}
	first := afterOne.Steps[0]
	if first.Status != contract.PrivacyNoticeStepStatusAPPROVED || first.DecidedBy == nil || first.DecidedBy.Id != e.secID || first.DecidedAt == nil {
		t.Fatalf("step 1 = %+v, want APPROVED by sec1", first)
	}
	if afterOne.CanDecide {
		t.Fatalf("sec1 can_decide = true after its own step, want false")
	}
	if dataVersion(t, e.do(http.MethodGet, versionPath(id), e.legal1Token(), nil), http.StatusOK).CanDecide != true {
		t.Fatalf("legal1 can_decide = false at step 2, want true")
	}

	dataVersion(t, e.do(http.MethodPost, approvePath(id), e.legal1Token(), nil), http.StatusOK)
	done := dataVersion(t, e.do(http.MethodPost, approvePath(id), e.board1Token(), nil), http.StatusOK)

	if done.Status != contract.PrivacyNoticeStatusPUBLISHED || done.PublishedAt == nil || done.CurrentStep != nil {
		t.Fatalf("final: status %s, published_at %v, current_step %v", done.Status, done.PublishedAt, done.CurrentStep)
	}
	if done.Ack == nil || done.AudienceCount == nil {
		t.Fatalf("a published version has the ack summary and the audience count: %+v", done)
	}
	if len(done.History) != 3 {
		t.Fatalf("history = %d rows, want 3", len(done.History))
	}
	for i, h := range done.History {
		if h.Decision != contract.PrivacyNoticeDecisionKindAPPROVED || h.StepOrder != i+1 || h.Round != 1 || h.Actor == nil || h.Reason != nil {
			t.Fatalf("history %d = %+v", i, h)
		}
	}
	if n := e.logLines(id); n != 5 {
		t.Fatalf("activity lines = %d, want 5 (create, submit, three decisions)", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM river_job WHERE kind = 'privacy_notice_publish_notify' AND args->>'version_id' = $1`, id); n != 1 {
		t.Fatalf("publish jobs = %d, want 1", n)
	}
}

// P-AC4: the author gets 403 SELF_APPROVAL on approve and on reject, even when it holds a review key. Nothing changes.
func TestRouteAuthorCannotDecideItsOwnVersion_PAC4(t *testing.T) {
	e := newHTTPEnv(t)
	id := e.inReviewVia("Sendiri")
	author := e.token(e.authorID, rbac.PrivacyNoticeRead, rbac.PrivacyNoticeManage, rbac.PrivacyNoticeReviewSecurity, rbac.CompanyAccessAll)

	wantError(t, e.do(http.MethodPost, approvePath(id), author, nil), http.StatusForbidden, "SELF_APPROVAL")
	wantError(t, e.do(http.MethodPost, rejectPath(id), author, map[string]any{"reason": "saya"}), http.StatusForbidden, "SELF_APPROVAL")

	if got := e.stepStatuses(id, 1); !sameList(got, []string{"WAITING", "WAITING", "WAITING"}) {
		t.Fatalf("steps = %v, want all WAITING", got)
	}
	if rows := e.decisions(id); len(rows) != 0 {
		t.Fatalf("decisions = %v, want none", rows)
	}
}

// P-AC4: a holder of another step's key gets 403 and changes nothing; so does a token with the read key only.
func TestRouteOnlyTheHolderOfTheCurrentStepKeyDecides_PAC4(t *testing.T) {
	e := newHTTPEnv(t)
	id := e.inReviewVia("Kunci")

	wantError(t, e.do(http.MethodPost, approvePath(id), e.legal1Token(), nil), http.StatusForbidden, "")
	wantError(t, e.do(http.MethodPost, approvePath(id), e.board1Token(), nil), http.StatusForbidden, "")
	wantError(t, e.do(http.MethodPost, rejectPath(id), e.legal1Token(), map[string]any{"reason": "bukan giliran"}), http.StatusForbidden, "")
	wantError(t, e.do(http.MethodPost, approvePath(id), e.token(e.secID, rbac.PrivacyNoticeRead), nil), http.StatusForbidden, "")

	if got := e.stepStatuses(id, 1); !sameList(got, []string{"WAITING", "WAITING", "WAITING"}) {
		t.Fatalf("steps = %v, want all WAITING", got)
	}
}

// P-AC3: reject answers 200 with the version back in DRAFT, the reason in the history, and step 2 REJECTED and step 3
// SKIPPED. A new submit starts round 2 at step 1 and keeps the history of round 1.
func TestRejectReturnsTheVersionToDraftWithTheReason_PAC3(t *testing.T) {
	e := newHTTPEnv(t)
	id := e.inReviewVia("Tolak")
	dataVersion(t, e.do(http.MethodPost, approvePath(id), e.sec1Token(), nil), http.StatusOK)

	got := dataVersion(t, e.do(http.MethodPost, rejectPath(id), e.legal1Token(), map[string]any{"reason": "Dasar hukum belum ada"}), http.StatusOK)

	if got.Status != contract.PrivacyNoticeStatusDRAFT || got.CurrentStep != nil {
		t.Fatalf("status = %s, current_step = %v; want DRAFT and none", got.Status, got.CurrentStep)
	}
	want := []contract.PrivacyNoticeStepStatus{
		contract.PrivacyNoticeStepStatusAPPROVED, contract.PrivacyNoticeStepStatusREJECTED, contract.PrivacyNoticeStepStatusSKIPPED,
	}
	for i, st := range got.Steps {
		if st.Status != want[i] {
			t.Fatalf("step %d = %s, want %s", i+1, st.Status, want[i])
		}
	}
	if len(got.History) != 2 || got.History[1].Decision != contract.PrivacyNoticeDecisionKindREJECTED ||
		got.History[1].Reason == nil || *got.History[1].Reason != "Dasar hukum belum ada" {
		t.Fatalf("history = %+v", got.History)
	}
	if got.ApprovalFlow == nil {
		t.Fatalf("a draft shows the flow preview again")
	}

	again := e.submitVia(id)
	if again.CurrentStep == nil || *again.CurrentStep != 1 || again.VersionNo == nil || *again.VersionNo != 1 {
		t.Fatalf("resubmit: current_step %v, version_no %v; want step 1 and the same number 1", again.CurrentStep, again.VersionNo)
	}
	for _, st := range again.Steps {
		if st.Round != 2 || st.Status != contract.PrivacyNoticeStepStatusWAITING {
			t.Fatalf("step of round 2 = %+v", st)
		}
	}
	if len(again.History) != 2 {
		t.Fatalf("history after resubmit = %d rows, want the 2 of round 1", len(again.History))
	}
}

// P-AC3: a reject with an empty reason, a blank reason, a reason of 501 characters, and an unknown field answer 422.
func TestRouteRejectNeedsAReason_PAC3(t *testing.T) {
	e := newHTTPEnv(t)
	id := e.inReviewVia("Alasan")
	cases := map[string]any{
		"empty reason": map[string]any{"reason": ""},
		"blank reason": map[string]any{"reason": "   "},
		"too long":     map[string]any{"reason": strings.Repeat("a", 501)},
		"unknown":      map[string]any{"reason": "x", "step": 2},
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			wantError(t, e.do(http.MethodPost, rejectPath(id), e.sec1Token(), body), http.StatusUnprocessableEntity, "")
		})
	}
	if got := e.stepStatuses(id, 1); !sameList(got, []string{"WAITING", "WAITING", "WAITING"}) {
		t.Fatalf("steps = %v, want all WAITING", got)
	}
}

// P-AC5: a decision on a version that is a draft, or that is published, answers 409 STEP_NOT_CURRENT. An unknown
// version is 404, and a version of a company out of scope is 404 for the reviewer.
func TestDecisionOnAVersionThatIsNotInReview_PAC5(t *testing.T) {
	e := newHTTPEnv(t)
	draft := e.createVia("Draf")
	wantError(t, e.do(http.MethodPost, approvePath(draft), e.sec1Token(), nil), http.StatusConflict, "STEP_NOT_CURRENT")
	wantError(t, e.do(http.MethodPost, rejectPath(draft), e.sec1Token(), map[string]any{"reason": "x"}), http.StatusConflict, "STEP_NOT_CURRENT")

	published := e.inReviewVia("Terbit")
	for _, token := range []string{e.sec1Token(), e.legal1Token(), e.board1Token()} {
		dataVersion(t, e.do(http.MethodPost, approvePath(published), token, nil), http.StatusOK)
	}
	wantError(t, e.do(http.MethodPost, approvePath(published), e.board1Token(), nil), http.StatusConflict, "STEP_NOT_CURRENT")

	wantError(t, e.do(http.MethodPost, approvePath("00000000-0000-4000-8000-000000000000"), e.sec1Token(), nil), http.StatusNotFound, "")
}

// P-AC11: a reviewer whose list lacks one company of the audience gets 404 on both step routes.
func TestRouteDecisionOnAVersionOutOfScopeIsNotFound_PAC11(t *testing.T) {
	e := newHTTPEnv(t)
	id := e.inReviewVia("Dua perusahaan")
	// The audience of a version in review cannot change through the routes: add company B with SQL, as a restore would.
	mustExec(t, e.pool, `INSERT INTO privacy_notice_version_companies (version_id, company_id) VALUES ($1, $2)`, id, e.companyB)

	wantError(t, e.do(http.MethodPost, approvePath(id), e.sec1Token(), nil), http.StatusNotFound, "")
	wantError(t, e.do(http.MethodPost, rejectPath(id), e.sec1Token(), map[string]any{"reason": "x"}), http.StatusNotFound, "")
}

// P-AC1: scope=waiting_me lists only the versions whose current step the account may decide, and counts.waiting_me
// holds their number whatever the filter. The author, a holder of another step, and the read-only actor see none.
func TestWaitingMeListsTheVersionsOfMyStep_PAC1(t *testing.T) {
	e := newHTTPEnv(t)
	first := e.inReviewVia("Langkah satu")
	second := e.inReviewVia("Langkah dua")
	dataVersion(t, e.do(http.MethodPost, approvePath(second), e.sec1Token(), nil), http.StatusOK)
	e.createVia("Masih draf")

	ids := func(token string) (items []string, waiting int) {
		list := dataVersionList(t, e.do(http.MethodGet, versionsPath+"?scope=waiting_me", token, nil), http.StatusOK)
		for _, it := range list.Items {
			items = append(items, it.Id)
		}
		if list.Total != len(list.Items) {
			t.Fatalf("total = %d with %d items", list.Total, len(list.Items))
		}
		return items, list.Counts.WaitingMe
	}

	if got, n := ids(e.sec1Token()); len(got) != 1 || got[0] != first || n != 1 {
		t.Fatalf("sec1 waiting = %v (%d), want only %s", got, n, first)
	}
	if got, n := ids(e.legal1Token()); len(got) != 1 || got[0] != second || n != 1 {
		t.Fatalf("legal1 waiting = %v (%d), want only %s", got, n, second)
	}
	if got, n := ids(e.board1Token()); len(got) != 0 || n != 0 {
		t.Fatalf("board1 waiting = %v (%d), want none", got, n)
	}
	if got, n := ids(e.token(e.authorID, rbac.PrivacyNoticeRead, rbac.PrivacyNoticeReviewSecurity, rbac.CompanyAccessAll)); len(got) != 0 || n != 0 {
		t.Fatalf("author waiting = %v (%d), want none: the author never decides its own version", got, n)
	}
	if got, n := ids(e.readOnlyToken()); len(got) != 0 || n != 0 {
		t.Fatalf("read-only waiting = %v (%d), want none", got, n)
	}

	all := dataVersionList(t, e.do(http.MethodGet, versionsPath, e.sec1Token(), nil), http.StatusOK)
	if all.Total != 3 || all.Counts.WaitingMe != 1 {
		t.Fatalf("all: total %d, waiting_me %d; want 3 and 1 (the count ignores the tab)", all.Total, all.Counts.WaitingMe)
	}
}

// P-AC4: after the due time of a step, a holder of the escalation key of the step sees the version in waiting_me.
// The fixture workflow gives each step the escalation key `company:access:all` and a limit of 72 hours.
func TestEscalationKeyHolderSeesTheVersionAfterTheDueTime_PAC4(t *testing.T) {
	e := newHTTPEnv(t)
	id := e.inReviewVia("Terlambat")
	escalation := e.token(e.boardID, rbac.PrivacyNoticeRead, rbac.CompanyAccessAll)
	waiting := func() int {
		return dataVersionList(t, e.do(http.MethodGet, versionsPath+"?scope=waiting_me", escalation, nil), http.StatusOK).Counts.WaitingMe
	}

	if n := waiting(); n != 0 {
		t.Fatalf("waiting_me before the due time = %d, want 0", n)
	}
	mustExec(t, e.pool, `UPDATE privacy_notice_steps SET due_at = now() - interval '1 minute' WHERE version_id = $1 AND step_order = 1`, id)

	if n := waiting(); n != 1 {
		t.Fatalf("waiting_me after the due time = %d, want 1", n)
	}
}
