package announcement_test

import (
	"net/http"
	"sync"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// publisherToken holds every key of the module and the access to every company.
func (h *hEnv) publisherToken() string {
	return h.token(rbac.AnnouncementRead, rbac.AnnouncementManage, rbac.AnnouncementPublish, rbac.CompanyAccessAll)
}

func (h *hEnv) newKey() string { return queryString(h.t, h.pool, `SELECT gen_random_uuid()::text`) }

func versionPathOf(id string, number int, action string) string {
	return announcements + "/" + id + "/versions/" + string(rune('0'+number)) + "/" + action
}

// draftWithEmployees creates a draft through the route for company A, with n active employees in it.
func (h *hEnv) draftWithEmployees(n int) contract.ResponseAnnouncement {
	h.t.Helper()
	for i := 0; i < n; i++ {
		h.employeeIn(h.company)
	}
	return h.created()
}

func keyBody(key string) map[string]any { return map[string]any{"idempotency_key": key} }

// publishRoute publishes version 1 through the route and returns the answer.
func (h *hEnv) publishRoute(id, key string) contract.ResponseAnnouncementVersion {
	h.t.Helper()
	rec := h.do(http.MethodPost, versionPathOf(id, 1, "publish"), h.publisherToken(), keyBody(key))
	wantStatus(h.t, rec, http.StatusOK, "")
	var out contract.ResponseAnnouncementVersion
	data(h.t, rec, &out)
	return out
}

var transitionRoutes = []string{"publish", "schedule", "cancel-schedule", "expire", "archive"}

func transitionBody(h *hEnv, action string) any {
	switch action {
	case "cancel-schedule":
		return nil
	case "schedule":
		return map[string]any{"idempotency_key": h.newKey(), "publish_at": "2026-12-25T01:00:00.000Z"}
	}
	return keyBody(h.newKey())
}

// T02, S01, AC8: the five routes answer 401 without a token and 403 without `announcement:publish`, also with
// `announcement:manage` only; nothing changes.
func TestTransitionRoutesNeedThePublishKey(t *testing.T) {
	h := newHEnv(t, nil)
	ref := h.draftWithEmployees(1)
	manageOnly := h.token(rbac.AnnouncementRead, rbac.AnnouncementManage, rbac.CompanyAccessAll)
	for _, action := range transitionRoutes {
		path := versionPathOf(ref.Id, 1, action)
		wantStatus(t, h.do(http.MethodPost, path, "", transitionBody(h, action)), http.StatusUnauthorized, "")
		wantStatus(t, h.do(http.MethodPost, path, h.token(), transitionBody(h, action)), http.StatusForbidden, "")
		wantStatus(t, h.do(http.MethodPost, path, manageOnly, transitionBody(h, action)), http.StatusForbidden, "")
	}
	if h.status(ref.CurrentVersion.Id) != "DRAFT" || h.requestRows() != 0 || h.notifyJobs() != 0 {
		t.Fatal("a refused request left a trace")
	}
}

// AC3, AC7, BR8: publish answers 200 with the PUBLISHED version; one activity line; one notify job.
func TestPublishRouteAnswersThePublishedVersion(t *testing.T) {
	h := newHEnv(t, nil)
	ref := h.draftWithEmployees(2)
	before := h.activityLines(ref.Id)

	out := h.publishRoute(ref.Id, h.newKey())
	if out.Status != contract.AnnouncementVersionStatus("PUBLISHED") || out.RecipientCount != 2 || out.ContentHash == nil ||
		out.PublishedAt == nil || out.DisplayEndsAt == nil {
		t.Fatalf("version = %+v", out)
	}
	if n := h.activityLines(ref.Id); n != before+1 {
		t.Fatalf("activity lines = %d, want %d", n, before+1)
	}
	if h.notifyJobs() != 1 {
		t.Fatalf("notify jobs = %d, want 1", h.notifyJobs())
	}
}

// BR14, S11, AC23: the same key and body replay the answer; another announcement with that key answers 409
// IDEMPOTENCY_CONFLICT; a bad key shape answers 422.
func TestPublishRouteReplaysAndRefusesAKeyOfAnotherRequest(t *testing.T) {
	h := newHEnv(t, nil)
	ref := h.draftWithEmployees(1)
	key := h.newKey()
	first := h.publishRoute(ref.Id, key)
	again := h.publishRoute(ref.Id, key)
	if first.Id != again.Id || h.requestRows() != 1 || h.notifyJobs() != 1 {
		t.Fatalf("replay: ids %s and %s, requests %d, jobs %d", first.Id, again.Id, h.requestRows(), h.notifyJobs())
	}

	other := h.created()
	wantStatus(t, h.do(http.MethodPost, versionPathOf(other.Id, 1, "publish"), h.publisherToken(), keyBody(key)),
		http.StatusConflict, announcement.CodeIdempotencyConflict)
	wantStatus(t, h.do(http.MethodPost, versionPathOf(ref.Id, 1, "publish"), h.publisherToken(), keyBody("not-a-guid")),
		http.StatusUnprocessableEntity, "")
	wantStatus(t, h.do(http.MethodPost, versionPathOf(ref.Id, 1, "publish"), h.publisherToken(), map[string]any{}),
		http.StatusUnprocessableEntity, "")
	wantStatus(t, h.do(http.MethodPost, versionPathOf(ref.Id, 1, "publish"), h.publisherToken(),
		map[string]any{"idempotency_key": h.newKey(), "extra": 1}), http.StatusUnprocessableEntity, "")
}

// T08, AC23: parallel publishes with one key give one effect and the same answer.
func TestParallelPublishRoutesWithOneKeyHaveOneEffect(t *testing.T) {
	h := newHEnv(t, nil)
	ref := h.draftWithEmployees(2)
	key := h.newKey()
	token := h.publisherToken()

	const n = 5
	var wg sync.WaitGroup
	codes := make([]int, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = h.do(http.MethodPost, versionPathOf(ref.Id, 1, "publish"), token, keyBody(key)).Code
		}()
	}
	wg.Wait()
	for i, c := range codes {
		if c != http.StatusOK {
			t.Fatalf("call %d answered %d, want 200", i, c)
		}
	}
	if h.requestRows() != 1 || h.notifyJobs() != 1 || h.recipientRows(ref.Id) != 2 {
		t.Fatalf("requests = %d, jobs = %d, recipients = %d; want 1, 1, 2", h.requestRows(), h.notifyJobs(), h.recipientRows(ref.Id))
	}
}

// BR2: a version that is not in the state of the transition answers 409 INVALID_TRANSITION and changes nothing.
func TestTransitionRoutesAnswer409ForAWrongState(t *testing.T) {
	h := newHEnv(t, nil)
	ref := h.draftWithEmployees(1)
	token := h.publisherToken()
	for _, action := range []string{"expire", "archive", "cancel-schedule"} {
		rec := h.do(http.MethodPost, versionPathOf(ref.Id, 1, action), token, transitionBody(h, action))
		wantStatus(t, rec, http.StatusConflict, announcement.CodeInvalidTransition)
	}
	h.publishRoute(ref.Id, h.newKey())
	for _, action := range []string{"publish", "archive", "cancel-schedule"} {
		rec := h.do(http.MethodPost, versionPathOf(ref.Id, 1, action), token, transitionBody(h, action))
		wantStatus(t, rec, http.StatusConflict, announcement.CodeInvalidTransition)
	}
	wantStatus(t, h.do(http.MethodPost, versionPathOf(ref.Id, 1, "schedule"), token, transitionBody(h, "schedule")),
		http.StatusConflict, announcement.CodeInvalidTransition)
	if h.status(ref.CurrentVersion.Id) != "PUBLISHED" {
		t.Fatal("a refused request changed the version")
	}
}

// BR8: an audience with no active employee answers 422 NO_RECIPIENTS; a count over the cap answers 422
// AUDIENCE_TOO_LARGE. A refused publish leaves no trace.
func TestPublishRouteAnswers422ForTheAudienceRules(t *testing.T) {
	h := newHEnv(t, map[string]string{"announcement.max_recipients": "300"})
	empty := h.created()
	wantStatus(t, h.do(http.MethodPost, versionPathOf(empty.Id, 1, "publish"), h.publisherToken(), keyBody(h.newKey())),
		http.StatusUnprocessableEntity, announcement.CodeNoRecipients)

	for i := 0; i < 301; i++ {
		h.employeeIn(h.company)
	}
	big := h.created()
	wantStatus(t, h.do(http.MethodPost, versionPathOf(big.Id, 1, "publish"), h.publisherToken(), keyBody(h.newKey())),
		http.StatusUnprocessableEntity, announcement.CodeAudienceTooLarge)
	if h.status(big.CurrentVersion.Id) != "DRAFT" || h.recipientsFixed(big.Id) || h.notifyJobs() != 0 {
		t.Fatal("a refused publish left a trace")
	}
}

// BR7, S05, AC13: an announcement outside the scope answers the same 404 as an unknown one on every transition
// route; an announcement with no company filter answers 404 without `company:access:all` and 200 with it.
func TestTransitionRoutesRespectTheCompanyScope(t *testing.T) {
	h := newHEnv(t, nil)
	h.employeeIn(h.company)
	inB := h.createBody()
	inB["company_ids"] = []string{h.companyB}
	rec := h.do(http.MethodPost, announcements, h.managerToken(), inB)
	wantStatus(t, rec, http.StatusCreated, "")
	var b contract.ResponseAnnouncement
	data(t, rec, &b)

	allBody := h.createBody()
	delete(allBody, "company_ids")
	allBody["all_companies"] = true
	rec = h.do(http.MethodPost, announcements, h.managerToken(), allBody)
	wantStatus(t, rec, http.StatusCreated, "")
	var all contract.ResponseAnnouncement
	data(t, rec, &all)

	h.scopedCtx(h.company)
	scoped := h.token(rbac.AnnouncementRead, rbac.AnnouncementManage, rbac.AnnouncementPublish)
	for _, action := range transitionRoutes {
		known := h.do(http.MethodPost, versionPathOf(b.Id, 1, action), scoped, transitionBody(h, action))
		unknown := h.do(http.MethodPost, versionPathOf(unknownID, 1, action), scoped, transitionBody(h, action))
		wantStatus(t, known, http.StatusNotFound, "")
		if a, c := withoutRequestID(known.Body.String()), withoutRequestID(unknown.Body.String()); a != c {
			t.Fatalf("%s: out-of-scope body %s, unknown body %s", action, a, c)
		}
		wantStatus(t, h.do(http.MethodPost, versionPathOf(all.Id, 1, action), scoped, transitionBody(h, action)), http.StatusNotFound, "")
	}
	if h.status(b.CurrentVersion.Id) != "DRAFT" || h.status(all.CurrentVersion.Id) != "DRAFT" || h.requestRows() != 0 {
		t.Fatal("a refused request changed a row")
	}

	rec = h.do(http.MethodPost, versionPathOf(all.Id, 1, "publish"), h.publisherToken(), keyBody(h.newKey()))
	wantStatus(t, rec, http.StatusOK, "")
}

// AC15: a schedule time that is not in the future answers 422 on `publish_at`; a future time answers 200 with the
// SCHEDULED version; the cancel returns it to DRAFT.
func TestScheduleAndCancelRoutes(t *testing.T) {
	h := newHEnv(t, nil)
	ref := h.draftWithEmployees(1)
	token := h.publisherToken()
	path := versionPathOf(ref.Id, 1, "schedule")

	wantStatus(t, h.do(http.MethodPost, path, token, map[string]any{"idempotency_key": h.newKey(), "publish_at": "2026-12-23T10:00:00.000Z"}),
		http.StatusUnprocessableEntity, "")
	wantStatus(t, h.do(http.MethodPost, path, token, map[string]any{"idempotency_key": h.newKey(), "publish_at": "tomorrow"}),
		http.StatusUnprocessableEntity, "")
	wantStatus(t, h.do(http.MethodPost, path, token, keyBody(h.newKey())), http.StatusUnprocessableEntity, "")

	rec := h.do(http.MethodPost, path, token, map[string]any{"idempotency_key": h.newKey(), "publish_at": "2026-12-25T01:00:00.000Z"})
	wantStatus(t, rec, http.StatusOK, "")
	var v contract.ResponseAnnouncementVersion
	data(t, rec, &v)
	if v.Status != contract.AnnouncementVersionStatus("SCHEDULED") || v.PublishAt == nil {
		t.Fatalf("version = %+v", v)
	}

	rec = h.do(http.MethodPost, versionPathOf(ref.Id, 1, "cancel-schedule"), token, nil)
	wantStatus(t, rec, http.StatusOK, "")
	data(t, rec, &v)
	if v.Status != contract.AnnouncementVersionStatus("DRAFT") || v.PublishAt != nil {
		t.Fatalf("after cancel: %+v", v)
	}
}

// AC22, AC23: expire then archive over the route; archive of a PUBLISHED version answers 409; a replay of expire
// answers 200 with the same version.
func TestExpireAndArchiveRoutes(t *testing.T) {
	h := newHEnv(t, nil)
	ref := h.draftWithEmployees(1)
	token := h.publisherToken()
	before := h.activityLines(ref.Id)
	h.publishRoute(ref.Id, h.newKey())

	wantStatus(t, h.do(http.MethodPost, versionPathOf(ref.Id, 1, "archive"), token, keyBody(h.newKey())),
		http.StatusConflict, announcement.CodeInvalidTransition)

	key := h.newKey()
	rec := h.do(http.MethodPost, versionPathOf(ref.Id, 1, "expire"), token, keyBody(key))
	wantStatus(t, rec, http.StatusOK, "")
	var v contract.ResponseAnnouncementVersion
	data(t, rec, &v)
	if v.Status != contract.AnnouncementVersionStatus("EXPIRED") || v.EndedAt == nil {
		t.Fatalf("expired = %+v", v)
	}
	wantStatus(t, h.do(http.MethodPost, versionPathOf(ref.Id, 1, "expire"), token, keyBody(key)), http.StatusOK, "")

	rec = h.do(http.MethodPost, versionPathOf(ref.Id, 1, "archive"), token, keyBody(h.newKey()))
	wantStatus(t, rec, http.StatusOK, "")
	data(t, rec, &v)
	if v.Status != contract.AnnouncementVersionStatus("ARCHIVED") {
		t.Fatalf("archived = %+v", v)
	}
	// HR still reads the history of an archived version.
	wantStatus(t, h.do(http.MethodGet, announcements+"/"+ref.Id+"/versions/1/recipients", h.publisherToken(), nil), http.StatusOK, "")
	if n := h.activityLines(ref.Id); n != before+3 { // publish, expire, archive; the replay of expire adds none
		t.Fatalf("activity lines = %d, want %d", n, before+3)
	}
}
