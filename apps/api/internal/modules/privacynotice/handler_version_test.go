package privacynotice_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// routeCase is one route of the module with a body that passes the request validator, so an auth failure is the
// only reason for a 401 or a 403.
type routeCase struct {
	name, method string
	path         func(id string) string
	body         any
	key          string // the key that opens the route; the step routes take any of the three review keys
}

func routeCases() []routeCase {
	return []routeCase{
		{"list", http.MethodGet, func(string) string { return versionsPath }, nil, rbac.PrivacyNoticeRead},
		{"create", http.MethodPost, func(string) string { return versionsPath }, map[string]any{
			"title": "t", "body": "b", "company_ids": []string{uuid.NewString()}, "employee_type_ids": []string{}, "category_ids": []string{},
		}, rbac.PrivacyNoticeManage},
		{"get", http.MethodGet, versionPath, nil, rbac.PrivacyNoticeRead},
		{"update", http.MethodPatch, versionPath, map[string]any{"title": "t"}, rbac.PrivacyNoticeManage},
		{"delete", http.MethodDelete, versionPath, nil, rbac.PrivacyNoticeManage},
		{"submit", http.MethodPost, submitPath, newKeyBody(), rbac.PrivacyNoticeManage},
		{"approve", http.MethodPost, approvePath, nil, rbac.PrivacyNoticeReviewLegal},
		{"reject", http.MethodPost, rejectPath, map[string]any{"reason": "no"}, rbac.PrivacyNoticeReviewLegal},
	}
}

// T02: every route answers 401 with no token, before any other check.
func TestEveryRouteAnswers401WithoutAToken_T02(t *testing.T) {
	e := newHTTPEnv(t)
	for _, c := range routeCases() {
		t.Run(c.name, func(t *testing.T) {
			wantError(t, e.do(c.method, c.path(uuid.NewString()), "", c.body), http.StatusUnauthorized, "")
		})
	}
}

// T02, P-AC29: a token with no privacy-notice key answers 403 on every route, and a token with the read key only
// answers 403 on every write route (a read-only actor cannot submit).
func TestEveryRouteAnswers403WithoutItsKey_PAC29(t *testing.T) {
	e := newHTTPEnv(t)
	noKeys := e.token(e.authorID, rbac.CompanyAccessAll)
	readOnly := e.readOnlyToken()
	for _, c := range routeCases() {
		t.Run(c.name+" without keys", func(t *testing.T) {
			wantError(t, e.do(c.method, c.path(uuid.NewString()), noKeys, c.body), http.StatusForbidden, "")
		})
		if c.key == rbac.PrivacyNoticeRead {
			continue
		}
		t.Run(c.name+" read only", func(t *testing.T) {
			wantError(t, e.do(c.method, c.path(uuid.NewString()), readOnly, c.body), http.StatusForbidden, "")
		})
	}
}

// P-AC29 on a real draft: the read-only actor is refused and the draft stays a draft.
func TestReadOnlyActorCannotSubmitADraft_PAC29(t *testing.T) {
	e := newHTTPEnv(t)
	id := e.createVia("Tinjauan")

	wantError(t, e.do(http.MethodPost, submitPath(id), e.readOnlyToken(), newKeyBody()), http.StatusForbidden, "")

	got := dataVersion(t, e.do(http.MethodGet, versionPath(id), e.readOnlyToken(), nil), http.StatusOK)
	if got.Status != contract.PrivacyNoticeStatusDRAFT || got.VersionNo != nil {
		t.Fatalf("status = %s, version_no = %v; want a draft with no number", got.Status, got.VersionNo)
	}
}

// P-AC1, P-AC11: create answers 201 with the full detail of a draft, and writes one activity log line.
func TestCreateVersionAnswers201WithTheDraftDetail_PAC1(t *testing.T) {
	e := newHTTPEnv(t)

	rec := e.do(http.MethodPost, versionsPath, e.hrToken(), e.createBody("Aviso baru"))
	got := dataVersion(t, rec, http.StatusCreated)

	if got.Status != contract.PrivacyNoticeStatusDRAFT || got.VersionNo != nil || got.Material != nil || got.ContentHash != nil {
		t.Fatalf("draft = %+v; want DRAFT with no number, material, or hash", got)
	}
	if got.Title != "Aviso baru" || got.Body != "Isi Aviso baru" {
		t.Fatalf("title/body = %q/%q", got.Title, got.Body)
	}
	if len(got.Companies) != 1 || got.Companies[0].Id != e.companyA || len(got.EmployeeTypes) != 1 || len(got.Categories) != 1 {
		t.Fatalf("audience = %+v %+v %+v", got.Companies, got.EmployeeTypes, got.Categories)
	}
	if got.Author == nil || got.Author.Id != e.authorID {
		t.Fatalf("author = %+v, want the account %s", got.Author, e.authorID)
	}
	if got.Ack != nil || got.AudienceCount != nil || got.CanDecide || len(got.Steps) != 0 || len(got.History) != 0 {
		t.Fatalf("a draft holds no ack, audience, steps, or history: %+v", got)
	}
	if got.ApprovalFlow == nil || len(got.ApprovalFlow.Steps) != 3 || len(got.ApprovalFlow.Warnings) != 0 {
		t.Fatalf("approval_flow = %+v, want the 3 steps of the workflow and no warning", got.ApprovalFlow)
	}
	if n := e.logLines(got.Id); n != 1 {
		t.Fatalf("activity lines for the new draft = %d, want 1", n)
	}
}

// P-AC31: the validator answers 422 for a body of 20,001 characters, an empty title, no company, and an unknown field.
func TestCreateVersionRefusesABadBody_PAC31(t *testing.T) {
	e := newHTTPEnv(t)
	cases := map[string]func(m map[string]any){
		"body of 20001 characters": func(m map[string]any) { m["body"] = strings.Repeat("a", 20001) },
		"empty title":              func(m map[string]any) { m["title"] = "" },
		"no company":               func(m map[string]any) { m["company_ids"] = []string{} },
		"unknown field":            func(m map[string]any) { m["author_account_id"] = "hr" },
		"company id not a guid":    func(m map[string]any) { m["company_ids"] = []string{"nope"} },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			body := e.createBody("Aviso")
			mutate(body)
			wantError(t, e.do(http.MethodPost, versionsPath, e.hrToken(), body), http.StatusUnprocessableEntity, "")
		})
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM privacy_notice_versions`); n != 0 {
		t.Fatalf("versions = %d, want 0 after refused creates", n)
	}
}

// P-AC31: the body is stored as sent, and a script tag is not changed (the screen escapes it).
func TestCreateVersionStoresAScriptTagAsText_PAC31(t *testing.T) {
	e := newHTTPEnv(t)
	body := e.createBody("Aviso")
	body["body"] = "<script>alert(1)</script>"

	got := dataVersion(t, e.do(http.MethodPost, versionsPath, e.hrToken(), body), http.StatusCreated)

	if got.Body != "<script>alert(1)</script>" {
		t.Fatalf("body = %q, want the text as sent", got.Body)
	}
}

// P-AC11: an actor whose access list lacks company B gets 404 when it creates a version with company B, and a
// version of company B is 404 on get, patch, delete, submit, and absent from the list.
func TestVersionOfACompanyOutOfScopeIsNotFound_PAC11(t *testing.T) {
	e := newHTTPEnv(t)
	scoped := e.token("scoped-a", rbac.PrivacyNoticeRead, rbac.PrivacyNoticeManage)

	body := e.createBody("Aviso B")
	body["company_ids"] = []string{e.companyA, e.companyB}
	wantError(t, e.do(http.MethodPost, versionsPath, scoped, body), http.StatusNotFound, "")

	id := dataVersion(t, e.do(http.MethodPost, versionsPath, e.hrToken(), body), http.StatusCreated).Id
	wantError(t, e.do(http.MethodGet, versionPath(id), scoped, nil), http.StatusNotFound, "")
	wantError(t, e.do(http.MethodPatch, versionPath(id), scoped, map[string]any{"title": "x"}), http.StatusNotFound, "")
	wantError(t, e.do(http.MethodDelete, versionPath(id), scoped, nil), http.StatusNotFound, "")
	wantError(t, e.do(http.MethodPost, submitPath(id), scoped, newKeyBody()), http.StatusNotFound, "")

	for _, item := range dataVersionList(t, e.do(http.MethodGet, versionsPath, scoped, nil), http.StatusOK).Items {
		if item.Id == id {
			t.Fatalf("the list of the scoped actor holds the version of company B")
		}
	}
	if got := dataVersion(t, e.do(http.MethodGet, versionPath(id), e.hrToken(), nil), http.StatusOK); got.Title != "Aviso B" {
		t.Fatalf("the all-scope actor reads %q", got.Title)
	}
}

// P-AC1: patch changes a draft and answers 200 with the detail; an empty patch is 422; a status other than DRAFT is
// 409 NOT_DRAFT; one activity line per change.
func TestPatchVersionEditsADraftAndRefusesTheRest_PAC1(t *testing.T) {
	e := newHTTPEnv(t)
	id := e.createVia("Draf")

	got := dataVersion(t, e.do(http.MethodPatch, versionPath(id), e.hrToken(), map[string]any{"title": "Draf dua", "category_ids": []string{}}), http.StatusOK)
	if got.Title != "Draf dua" || len(got.Categories) != 0 || got.Body != "Isi Draf" {
		t.Fatalf("patched = %q, categories %d, body %q", got.Title, len(got.Categories), got.Body)
	}
	if n := e.logLines(id); n != 2 {
		t.Fatalf("activity lines = %d, want 2 (create and update)", n)
	}

	wantError(t, e.do(http.MethodPatch, versionPath(id), e.hrToken(), map[string]any{}), http.StatusUnprocessableEntity, "")

	e.force(id, "IN_REVIEW")
	wantError(t, e.do(http.MethodPatch, versionPath(id), e.hrToken(), map[string]any{"title": "x"}), http.StatusConflict, "NOT_DRAFT")
	e.force(id, "PUBLISHED")
	wantError(t, e.do(http.MethodPatch, versionPath(id), e.hrToken(), map[string]any{"body": "x"}), http.StatusConflict, "NOT_DRAFT")
	if body := queryString(t, e.pool, `SELECT body FROM privacy_notice_versions WHERE id = $1`, id); body != "Isi Draf" {
		t.Fatalf("body after refused edits = %q", body)
	}
}

// P-AC1: delete answers 204 for a never-submitted draft and the version is gone; a submitted or published version is
// 409 and stays.
func TestDeleteVersionAnswers204OnlyForANeverSubmittedDraft_PAC1(t *testing.T) {
	e := newHTTPEnv(t)
	id := e.createVia("Hapus")

	rec := e.do(http.MethodDelete, versionPath(id), e.hrToken(), nil)
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Fatalf("delete = %d %q, want 204 with no body", rec.Code, rec.Body.String())
	}
	wantError(t, e.do(http.MethodGet, versionPath(id), e.hrToken(), nil), http.StatusNotFound, "")
	if n := e.logLines(id); n != 2 {
		t.Fatalf("activity lines = %d, want 2 (create and delete)", n)
	}

	submitted := e.createVia("Terkirim")
	e.submitVia(submitted)
	wantError(t, e.do(http.MethodDelete, versionPath(submitted), e.hrToken(), nil), http.StatusConflict, "NOT_DRAFT")

	rejected := e.createVia("Ditolak")
	e.submitVia(rejected)
	dataVersion(t, e.do(http.MethodPost, rejectPath(rejected), e.sec1Token(), map[string]any{"reason": "Tidak jelas"}), http.StatusOK)
	wantError(t, e.do(http.MethodDelete, versionPath(rejected), e.hrToken(), nil), http.StatusConflict, "ALREADY_SUBMITTED")
}

// P-AC2: submit answers 200 with the version in review: a number, the hash of the text, material, the three waiting
// steps, current_step 1, and one activity line. A replay of the same key answers 200 with the same version.
func TestSubmitAnswers200WithTheVersionInReview_PAC2(t *testing.T) {
	e := newHTTPEnv(t)
	id := e.createVia("Peninjauan")
	key := uuid.NewString()

	got := dataVersion(t, e.do(http.MethodPost, submitPath(id), e.hrToken(), map[string]any{"idempotency_key": key}), http.StatusOK)

	if got.Status != contract.PrivacyNoticeStatusINREVIEW || got.VersionNo == nil || *got.VersionNo != 1 {
		t.Fatalf("status = %s, version_no = %v; want IN_REVIEW number 1", got.Status, got.VersionNo)
	}
	if got.ContentHash == nil || *got.ContentHash != hashOf("Peninjauan", "Isi Peninjauan") {
		t.Fatalf("content_hash = %v", got.ContentHash)
	}
	if got.Material == nil || !*got.Material || got.SubmittedAt == nil {
		t.Fatalf("material = %v, submitted_at = %v", got.Material, got.SubmittedAt)
	}
	if len(got.Steps) != 3 || got.CurrentStep == nil || *got.CurrentStep != 1 {
		t.Fatalf("steps = %d, current_step = %v; want 3 and 1", len(got.Steps), got.CurrentStep)
	}
	for i, st := range got.Steps {
		if st.Status != contract.PrivacyNoticeStepStatusWAITING || st.StepOrder != i+1 || st.Round != 1 {
			t.Fatalf("step %d = %+v, want WAITING in round 1", i+1, st)
		}
	}
	if got.ApprovalFlow != nil || got.CanDecide {
		t.Fatalf("a version in review shows no flow preview, and its author cannot decide: %+v %v", got.ApprovalFlow, got.CanDecide)
	}
	if n := e.logLines(id); n != 2 {
		t.Fatalf("activity lines = %d, want 2 (create and submit)", n)
	}

	again := dataVersion(t, e.do(http.MethodPost, submitPath(id), e.hrToken(), map[string]any{"idempotency_key": key}), http.StatusOK)
	if again.Id != id || again.VersionNo == nil || *again.VersionNo != 1 || len(again.Steps) != 3 {
		t.Fatalf("replay = %+v", again)
	}
	if n := e.logLines(id); n != 2 {
		t.Fatalf("a replay wrote a line: %d", n)
	}
}

// P-AC6: a step with no holder answers 422 WORKFLOW_STEP_NO_APPROVER and names the step; the draft stays a draft.
func TestSubmitNamesTheStepThatHasNoHolder_PAC6(t *testing.T) {
	e := newHTTPEnv(t)
	e.suspendHolders(legalKey)
	id := e.createVia("Tanpa hukum")

	rec := e.do(http.MethodPost, submitPath(id), e.hrToken(), newKeyBody())

	wantError(t, rec, http.StatusUnprocessableEntity, "WORKFLOW_STEP_NO_APPROVER")
	if !strings.Contains(rec.Body.String(), `"step_order":2`) {
		t.Fatalf("body = %s, want step_order 2", rec.Body.String())
	}
	if got := dataVersion(t, e.do(http.MethodGet, versionPath(id), e.hrToken(), nil), http.StatusOK); got.Status != contract.PrivacyNoticeStatusDRAFT {
		t.Fatalf("status = %s, want DRAFT", got.Status)
	}
}

// P-AC6: the preview of a draft warns about a step that no active account holds.
func TestDraftDetailWarnsAboutAStepWithNoHolder_PAC6(t *testing.T) {
	e := newHTTPEnv(t)
	e.suspendHolders(boardKey)
	id := e.createVia("Peringatan")

	got := dataVersion(t, e.do(http.MethodGet, versionPath(id), e.hrToken(), nil), http.StatusOK)

	if got.ApprovalFlow == nil || len(got.ApprovalFlow.Steps) != 3 {
		t.Fatalf("approval_flow = %+v", got.ApprovalFlow)
	}
	if len(got.ApprovalFlow.Warnings) != 1 || got.ApprovalFlow.Warnings[0].Code != contract.PrivacyNoticeApprovalWarningCodeNOACTIVEHOLDER ||
		got.ApprovalFlow.Warnings[0].StepOrder != 3 {
		t.Fatalf("warnings = %+v, want NO_ACTIVE_HOLDER on step 3", got.ApprovalFlow.Warnings)
	}
}

// P-AC9: a draft with no category answers 422 on submit.
func TestRouteSubmitRefusesADraftWithNoCategory_PAC9(t *testing.T) {
	e := newHTTPEnv(t)
	body := e.createBody("Tanpa kategori")
	body["category_ids"] = []string{}
	id := dataVersion(t, e.do(http.MethodPost, versionsPath, e.hrToken(), body), http.StatusCreated).Id

	wantError(t, e.do(http.MethodPost, submitPath(id), e.hrToken(), newKeyBody()), http.StatusUnprocessableEntity, "")
	wantError(t, e.do(http.MethodPost, submitPath(id), e.hrToken(), map[string]any{"idempotency_key": "not-a-uuid"}), http.StatusUnprocessableEntity, "")
}

// P-AC1: a version in review is 409 NOT_DRAFT on a second submit with a new key.
func TestSubmitOfAVersionInReviewIsConflict_PAC2(t *testing.T) {
	e := newHTTPEnv(t)
	id := e.createVia("Dua kali")
	e.submitVia(id)

	wantError(t, e.do(http.MethodPost, submitPath(id), e.hrToken(), newKeyBody()), http.StatusConflict, "NOT_DRAFT")
}

// P-AC1: the list answers page 1 with the query echo, the figures of each row, and the waiting_me count; the status
// and search filters narrow it.
func TestListVersionsAnswersTheFiguresAndTheEcho_PAC1(t *testing.T) {
	e := newHTTPEnv(t)
	draft := e.createVia("Alfa draf")
	review := e.createVia("Beta tinjau")
	e.submitVia(review)
	// The list sorts by creation time: give the two versions distinct times instead of relying on the clock.
	mustExec(t, e.pool, `UPDATE privacy_notice_versions SET created_at = now() - interval '1 hour' WHERE id = $1`, draft)

	rec := e.do(http.MethodGet, versionsPath+"?status=IN_REVIEW&search=tinjau&page=1&take=20", e.hrToken(), nil)
	list := dataVersionList(t, rec, http.StatusOK)

	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].Id != review || list.Page != 1 || list.Take != 20 {
		t.Fatalf("list = %+v", list)
	}
	row := list.Items[0]
	if row.CurrentStep == nil || *row.CurrentStep != 1 || row.AckCount != 0 || row.AudienceCount != nil ||
		row.VersionNo == nil || len(row.Companies) != 1 {
		t.Fatalf("row = %+v", row)
	}
	if list.Query["status"] != "IN_REVIEW" || list.Query["search"] != "tinjau" || list.Query["take"] != float64(20) {
		t.Fatalf("query = %v", list.Query)
	}

	all := dataVersionList(t, e.do(http.MethodGet, versionsPath, e.hrToken(), nil), http.StatusOK)
	if all.Total != 2 || all.Take != 25 || all.Items[0].Id != review || all.Items[1].Id != draft {
		t.Fatalf("all = %+v, want the two versions, the newest first, with the default take 25", all)
	}
	wantError(t, e.do(http.MethodGet, versionsPath+"?take=501", e.hrToken(), nil), http.StatusUnprocessableEntity, "")
	wantError(t, e.do(http.MethodGet, versionsPath+"?status=NOPE", e.hrToken(), nil), http.StatusUnprocessableEntity, "")
}

// P-AC1: a published version shows ack_count and audience_count in the list, and the detail adds
// not_acknowledged_count. The audience is the ACTIVE employees of its companies (README A1).
func TestPublishedVersionShowsTheAcknowledgementFigures_PAC1(t *testing.T) {
	e := newHTTPEnv(t)
	t.Cleanup(func() {
		mustExec(t, e.pool, `TRUNCATE privacy_notice_versions CASCADE`)
		dbtest.TruncateCascade(t, e.pool, `TRUNCATE employees CASCADE`)
	})
	var employees []string
	for i := 0; i < 3; i++ {
		account := fmt.Sprintf("aud-%d", i)
		dbtest.SeedAccount(t, e.pool, account, "ACTIVE", "pnv-role")
		status := "ACTIVE"
		if i == 2 {
			status = "SUSPENDED" // a suspended employee is outside the audience
		}
		employees = append(employees, queryString(t, e.pool, `INSERT INTO employees (employee_number, company_id, account_id, status, full_name, join_date, updated_at)
			VALUES ($1, $2, $3, $4::employee_status, 'Anggota', '2026-01-01', now()) RETURNING id`,
			fmt.Sprintf("EMP20260101%04d", i+1), e.companyA, account, status))
	}
	id := e.createVia("Terbit")
	// A version with employee types counts only the employees whose effective assignment has one of them (the rule is
	// tested with the reader in platform/privacynotice). The fixture has no assignment rows, so the version lists no
	// type: the audience is every ACTIVE employee of the company.
	mustExec(t, e.pool, `DELETE FROM privacy_notice_version_employee_types WHERE version_id = $1`, id)
	e.force(id, "PUBLISHED")
	mustExec(t, e.pool, `INSERT INTO privacy_notice_acknowledgements (employee_id, version_id, content_hash, account_id)
		SELECT $1, v.id, v.content_hash, 'acc' FROM privacy_notice_versions v WHERE v.id = $2`, employees[0], id)

	row := dataVersionList(t, e.do(http.MethodGet, versionsPath+"?status=PUBLISHED", e.hrToken(), nil), http.StatusOK).Items[0]
	if row.AckCount != 1 || row.AudienceCount == nil || *row.AudienceCount != 2 {
		t.Fatalf("row ack_count = %d, audience_count = %v; want 1 and 2", row.AckCount, row.AudienceCount)
	}
	got := dataVersion(t, e.do(http.MethodGet, versionPath(id), e.hrToken(), nil), http.StatusOK)
	if got.Ack == nil || got.Ack.AckCount != 1 || got.Ack.AudienceCount != 2 || got.Ack.NotAcknowledgedCount != 1 {
		t.Fatalf("ack = %+v, want 1 acknowledged of 2, 1 not acknowledged", got.Ack)
	}
	if got.ApprovalFlow != nil || got.PublishedAt == nil {
		t.Fatalf("a published version has no flow preview and has a published time: %+v", got)
	}
}
