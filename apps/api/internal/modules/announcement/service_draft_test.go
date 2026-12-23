package announcement_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/app"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// sEnv is an env with the service, the Settings first values, and a second company outside most scopes.
type sEnv struct {
	*env
	svc      *announcement.Service
	ctx      context.Context // a user with the access to every company
	companyB string
}

// newSEnv syncs the real catalog (the first values), applies the overrides ({key: JSON value}), and builds a service
// with a fresh reader, so the overrides are read at the first resolve. The Settings versions of this module are removed
// at the end (the clone of the package keeps its rows). It also re-seeds the template versions of this module.
func newSEnv(t *testing.T, overrides map[string]string) *sEnv {
	t.Helper()
	e := newEnv(t)
	clean := func() {
		mustExec(t, e.pool, `DELETE FROM settings_parameter_versions WHERE parameter_key LIKE 'announcement.%'`)
		mustExec(t, e.pool, `DELETE FROM template_versions WHERE template_key LIKE 'announcement.%'`)
	}
	clean()
	t.Cleanup(clean)
	reg, err := app.NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.SyncCatalog(context.Background(), e.pool, reg, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	for key, value := range overrides {
		if value == "" {
			mustExec(t, e.pool, `DELETE FROM settings_parameter_versions WHERE parameter_key = $1`, key)
			continue
		}
		mustExec(t, e.pool, `UPDATE settings_parameter_versions SET value = $2::jsonb WHERE parameter_key = $1`, key, value)
	}
	clock := func() time.Time { return time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC) }
	return &sEnv{
		env:      e,
		svc:      announcement.NewService(e.pool, nil, clock, "Asia/Jakarta", settings.NewReader()),
		ctx:      auth.WithUser(context.Background(), auth.User{ID: "acc", Email: "acc@example.test", Perms: []string{rbac.CompanyAccessAll}}),
		companyB: queryString(t, e.pool, `INSERT INTO companies (code, legal_name, updated_at) VALUES ('ANB', 'ANB', now()) RETURNING id`),
	}
}

// The migrate date of the test template may be after the fixed clock, so newSEnv must seed the versions again.
func TestNewSEnvSeedsTheTemplateVersionsBeforeTheClock(t *testing.T) {
	e := newEnv(t)
	// Seed the versions as cmd/migrate does on 2026-12-24, so the test does not depend on the rows of an earlier test.
	mustExec(t, e.pool, `DELETE FROM template_versions WHERE template_key LIKE 'announcement.%'`)
	reg, err := app.NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.SyncCatalog(context.Background(), e.pool, reg, time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM template_versions WHERE template_key LIKE 'announcement.%' AND effective_from <= '2026-12-23'`); n != 0 {
		t.Fatalf("%d announcement template versions are effective on 2026-12-23 before newSEnv, want 0", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM template_versions WHERE template_key LIKE 'announcement.%'`); n != 3 {
		t.Fatalf("%d announcement template versions after the sync, want 3", n)
	}
	s := newSEnv(t, nil)
	onDate := pgtype.Date{Time: time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC), Valid: true}
	keys := []string{announcement.TemplatePublishedNotice, announcement.TemplateReminderNotice, announcement.TemplateScheduleCancelledNotice}
	for _, key := range keys {
		if _, err := store.New(s.pool).GetEffectiveTemplate(context.Background(), store.GetEffectiveTemplateParams{TemplateKey: key, OnDate: onDate}); err != nil {
			t.Errorf("template %s has no version on 2026-12-23: %v", key, err)
		}
	}
}

// scopedCtx is a user whose access list holds the companies only (no `company:access:all`).
func (s *sEnv) scopedCtx(companies ...string) context.Context {
	s.t.Helper()
	mustExec(s.t, s.pool, `DELETE FROM account_companies WHERE account_id = 'acc'`)
	for _, c := range companies {
		mustExec(s.t, s.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ('acc', $1)`, c)
	}
	return auth.WithUser(context.Background(), auth.User{ID: "acc", Email: "acc@example.test"})
}

// employeeIn inserts an ACTIVE employee of the company.
func (s *sEnv) employeeIn(company string) string {
	s.t.Helper()
	s.seq++
	account := fmt.Sprintf("acc-s%d", s.seq)
	mustExec(s.t, s.pool, `INSERT INTO accounts (id, email, password, status, role_id, updated_at) VALUES ($1::text, $1::text || '@example.test', 'x', 'ACTIVE', 'role', now())`, account)
	code := queryString(s.t, s.pool, `SELECT code FROM companies WHERE id = $1`, company)
	return queryString(s.t, s.pool, `INSERT INTO employees (employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ($1, $2, $3, 'ACTIVE', 'Karyawan Uji', '2026-01-01', now()) RETURNING id`,
		fmt.Sprintf("%s20260101%04d", code, s.seq), company, account)
}

// input is a valid first draft for company A.
func (s *sEnv) input() announcement.CreateInput {
	return announcement.CreateInput{
		Audience: announcement.Audience{Mode: store.AnnouncementAudienceModeFilters, CompanyIDs: []string{s.company}},
		DraftText: announcement.DraftText{
			Title: "Judul", Body: "Isi **tebal** pengumuman", AckRequired: true,
		},
	}
}

func (s *sEnv) mustCreate(in announcement.CreateInput) announcement.DraftRef {
	s.t.Helper()
	ref, err := s.svc.Create(s.ctx, in)
	if err != nil {
		s.t.Fatalf("Create: %v", err)
	}
	return ref
}

// publishDirect publishes a version with the SQL of flow.md, to build the state of a published announcement.
func (s *sEnv) publishDirect(ref announcement.DraftRef) {
	s.t.Helper()
	mustExec(s.t, s.pool, publishSQL, ref.VersionID)
}

// wantApp fails unless err is an *httpx.AppError with the status and code (code "" skips the code). It returns
// a copy: a value is not an error, so a caller that ignores the result does not trip errcheck.
func wantApp(t *testing.T, err error, status int, code string) httpx.AppError {
	t.Helper()
	var app *httpx.AppError
	if !errors.As(err, &app) {
		t.Fatalf("error = %v, want an AppError with status %d", err, status)
	}
	if app.Status != status || (code != "" && app.Code != code) {
		t.Fatalf("error = %d %s (%s), want %d %s", app.Status, app.Code, app.Message, status, code)
	}
	return *app
}

// wantBodyIssue fails unless err is a 422 with one issue on the field.
func wantFieldIssue(t *testing.T, err error, field string) {
	t.Helper()
	app := wantApp(t, err, 422, "VALIDATION_ERROR")
	issues, ok := app.Details.([]httpx.Issue)
	if !ok || len(issues) != 1 || len(issues[0].Path) != 1 || issues[0].Path[0] != field {
		t.Fatalf("details = %#v, want one issue on %s", app.Details, field)
	}
}

func (s *sEnv) activityLines(announcementID string) int {
	s.t.Helper()
	return queryInt(s.t, s.pool, `SELECT count(*)::int FROM logging_activities WHERE description LIKE '%' || $1 || '%'`, announcementID)
}

func (s *sEnv) versionText(versionID string) (title, body string) {
	s.t.Helper()
	title = queryString(s.t, s.pool, `SELECT title FROM announcement_versions WHERE id = $1`, versionID)
	body = queryString(s.t, s.pool, `SELECT body FROM announcement_versions WHERE id = $1`, versionID)
	return title, body
}

// BR8, AC44: a create writes the announcement, its audience, and version 1 as a DRAFT; one activity line holds the
// id and the version number and no text.
func TestCreateStoresTheAnnouncementAndAFirstDraft(t *testing.T) {
	s := newSEnv(t, nil)
	in := s.input()
	in.Title = "Rahasia judul unik"
	in.Body = "Rahasia isi unik"

	ref := s.mustCreate(in)

	if ref.Number != 1 {
		t.Fatalf("number = %d, want 1", ref.Number)
	}
	if got := queryString(t, s.pool, `SELECT status::text FROM announcement_versions WHERE id = $1`, ref.VersionID); got != "DRAFT" {
		t.Fatalf("status = %s, want DRAFT", got)
	}
	if got := queryInt(t, s.pool, `SELECT count(*)::int FROM announcement_audience_companies WHERE announcement_id = $1 AND company_id = $2`, ref.AnnouncementID, s.company); got != 1 {
		t.Fatalf("company rows = %d, want 1", got)
	}
	if got := queryInt(t, s.pool, `SELECT count(*)::int FROM announcement_recipients WHERE announcement_id = $1`, ref.AnnouncementID); got != 0 {
		t.Fatalf("recipients = %d, want 0 before the first publish", got)
	}
	if got := s.activityLines(ref.AnnouncementID); got != 1 {
		t.Fatalf("activity lines = %d, want 1", got)
	}
	if got := queryInt(t, s.pool, `SELECT count(*)::int FROM logging_activities WHERE description LIKE '%Rahasia%'`); got != 0 {
		t.Fatalf("an activity line holds the title or the body text")
	}
}

// AC1: a DRAFT edit saves; a SCHEDULED or PUBLISHED edit answers 409 NOT_DRAFT and leaves the text.
func TestUpdateEditsADraftAndRefusesAnyOtherStatus(t *testing.T) {
	s := newSEnv(t, nil)
	ref := s.mustCreate(s.input())

	body := "Isi baru"
	if _, err := s.svc.Update(s.ctx, ref.AnnouncementID, 1, announcement.UpdateInput{Body: &body}); err != nil {
		t.Fatalf("edit of a DRAFT: %v", err)
	}
	if _, got := s.versionText(ref.VersionID); got != body {
		t.Fatalf("body = %q, want %q", got, body)
	}

	mustExec(t, s.pool, `UPDATE announcement_versions SET status = 'SCHEDULED', publish_at = now() + interval '1 day' WHERE id = $1`, ref.VersionID)
	other := "Isi ditolak"
	_, err := s.svc.Update(s.ctx, ref.AnnouncementID, 1, announcement.UpdateInput{Body: &other})
	wantApp(t, err, 409, announcement.CodeNotDraft)
	if _, got := s.versionText(ref.VersionID); got != body {
		t.Fatalf("a SCHEDULED edit changed the text to %q", got)
	}

	mustExec(t, s.pool, `UPDATE announcement_versions SET status = 'DRAFT', publish_at = NULL WHERE id = $1`, ref.VersionID)
	s.publishDirect(ref)
	_, err = s.svc.Update(s.ctx, ref.AnnouncementID, 1, announcement.UpdateInput{Body: &other})
	wantApp(t, err, 409, announcement.CodeNotDraft)
	if _, got := s.versionText(ref.VersionID); got != body {
		t.Fatalf("a PUBLISHED edit changed the text to %q", got)
	}
}

// AC1: the due date and the display end clear with null and stay with a missing key.
func TestUpdateClearsANullableFieldOnlyWhenItIsSent(t *testing.T) {
	s := newSEnv(t, nil)
	in := s.input()
	due := time.Date(2027, 3, 15, 0, 0, 0, 0, time.UTC)
	in.DueDate = &due
	ref := s.mustCreate(in)

	title := "Judul baru"
	if _, err := s.svc.Update(s.ctx, ref.AnnouncementID, 1, announcement.UpdateInput{Title: &title}); err != nil {
		t.Fatal(err)
	}
	if got := queryString(t, s.pool, `SELECT coalesce(due_date::text, 'null') FROM announcement_versions WHERE id = $1`, ref.VersionID); got != "2027-03-15" {
		t.Fatalf("due_date = %s after an edit that did not send it, want 2027-03-15", got)
	}
	if _, err := s.svc.Update(s.ctx, ref.AnnouncementID, 1, announcement.UpdateInput{DueDate: announcement.NullableTime{Set: true}}); err != nil {
		t.Fatal(err)
	}
	if got := queryString(t, s.pool, `SELECT coalesce(due_date::text, 'null') FROM announcement_versions WHERE id = $1`, ref.VersionID); got != "null" {
		t.Fatalf("due_date = %s after null, want null", got)
	}
}

// BR1: a due date needs the flag.
func TestDueDateNeedsTheAcknowledgementFlag(t *testing.T) {
	s := newSEnv(t, nil)
	in := s.input()
	in.AckRequired = false
	due := time.Date(2027, 3, 15, 0, 0, 0, 0, time.UTC)
	in.DueDate = &due

	_, err := s.svc.Create(s.ctx, in)

	wantFieldIssue(t, err, "due_date")
}

// AC2: a title of 201 characters or a body of 20,001 is refused; the limits themselves are accepted.
func TestTextLimits(t *testing.T) {
	s := newSEnv(t, nil)
	cases := []struct {
		name         string
		title, body  string
		field        string
		wantAccepted bool
	}{
		{"title 200", strings.Repeat("a", 200), "isi", "", true},
		{"title 201", strings.Repeat("a", 201), "isi", "title", false},
		{"title empty", "", "isi", "title", false},
		{"body 20000", "judul", strings.Repeat("b", 20000), "", true},
		{"body 20001", "judul", strings.Repeat("b", 20001), "body", false},
		{"body empty", "judul", "", "body", false},
		{"multi-byte title counts characters", strings.Repeat("é", 200), "isi", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := s.input()
			in.Title, in.Body = tc.title, tc.body
			_, err := s.svc.Create(s.ctx, in)
			if tc.wantAccepted {
				if err != nil {
					t.Fatalf("Create: %v", err)
				}
				return
			}
			wantFieldIssue(t, err, tc.field)
		})
	}
}

// AC52: a body with an invalid link is refused at the save, on Create and on Update; literal HTML is saved.
func TestSaveRefusesAnInvalidLinkAndKeepsLiteralHTML(t *testing.T) {
	s := newSEnv(t, nil)
	for _, body := range []string{"[a](http://x.id)", "[a](javascript:alert(1))", "![i](https://x.id/i.png)", "[a](https://x.id/a b)"} {
		in := s.input()
		in.Body = body
		_, err := s.svc.Create(s.ctx, in)
		wantFieldIssue(t, err, "body")
	}
	in := s.input()
	in.Body = "<b>x</b> dan # judul dan [situs](https://x.id/p?q=1)"
	ref := s.mustCreate(in)

	bad := "[a](mailto:a@x.id)"
	_, err := s.svc.Update(s.ctx, ref.AnnouncementID, 1, announcement.UpdateInput{Body: &bad})
	wantFieldIssue(t, err, "body")
	if _, got := s.versionText(ref.VersionID); got != in.Body {
		t.Fatalf("a refused edit changed the body to %q", got)
	}
}

// AC5, AC6: a correction is a new DRAFT with the text of the published version and the same audience; a second one
// answers 409 DRAFT_EXISTS; with no published version it answers 409 NO_PUBLISHED_VERSION.
func TestCorrectionIsANewDraftWithTheSameAudience(t *testing.T) {
	s := newSEnv(t, nil)

	first := s.mustCreate(s.input())
	_, err := s.svc.CreateCorrection(s.ctx, first.AnnouncementID)
	wantApp(t, err, 409, announcement.CodeNoPublishedVersion)

	s.publishDirect(first)
	correction, err := s.svc.CreateCorrection(s.ctx, first.AnnouncementID)
	if err != nil {
		t.Fatalf("CreateCorrection: %v", err)
	}
	if correction.Number != 2 {
		t.Fatalf("number = %d, want 2", correction.Number)
	}
	if got := queryString(t, s.pool, `SELECT status::text FROM announcement_versions WHERE id = $1`, correction.VersionID); got != "DRAFT" {
		t.Fatalf("status = %s, want DRAFT", got)
	}
	title, body := s.versionText(first.VersionID)
	gotTitle, gotBody := s.versionText(correction.VersionID)
	if gotTitle != title || gotBody != body {
		t.Fatalf("the correction text = %q %q, want the published text %q %q", gotTitle, gotBody, title, body)
	}
	if got := queryInt(t, s.pool, `SELECT count(*)::int FROM announcement_audience_companies WHERE announcement_id = $1`, first.AnnouncementID); got != 1 {
		t.Fatalf("company rows = %d, want the one audience row of the announcement", got)
	}

	_, err = s.svc.CreateCorrection(s.ctx, first.AnnouncementID)
	wantApp(t, err, 409, announcement.CodeDraftExists)
}

// BR10: the audience changes only before the first publish; the text of a correction still changes.
func TestAudienceIsLockedAfterTheFirstPublish(t *testing.T) {
	s := newSEnv(t, nil)
	ref := s.mustCreate(s.input())
	s.publishDirect(ref)
	mustExec(t, s.pool, `UPDATE announcements SET recipients_fixed_at = now(), recipients_fixed_date = '2026-12-23' WHERE id = $1`, ref.AnnouncementID)
	correction, err := s.svc.CreateCorrection(s.ctx, ref.AnnouncementID)
	if err != nil {
		t.Fatal(err)
	}

	all := true
	_, err = s.svc.Update(s.ctx, ref.AnnouncementID, correction.Number, announcement.UpdateInput{
		Audience: announcement.AudiencePatch{AllCompanies: &all},
	})
	wantApp(t, err, 409, announcement.CodeAudienceLocked)

	body := "Koreksi isi"
	if _, err := s.svc.Update(s.ctx, ref.AnnouncementID, correction.Number, announcement.UpdateInput{Body: &body}); err != nil {
		t.Fatalf("a text edit of a correction must work: %v", err)
	}
}

// D11: the delete of a first-version DRAFT removes the announcement and its audience; the delete of a correction
// removes only the version; any other status answers 409 NOT_DRAFT.
func TestDeleteRemovesAFirstDraftWithItsAnnouncement(t *testing.T) {
	s := newSEnv(t, nil)
	draft := s.mustCreate(s.input())
	if err := s.svc.Delete(s.ctx, draft.AnnouncementID, 1); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	for _, table := range []string{"announcements", "announcement_versions", "announcement_audience_companies"} {
		if got := queryInt(t, s.pool, `SELECT count(*)::int FROM `+table); got != 0 {
			t.Fatalf("%s rows = %d, want 0", table, got)
		}
	}

	published := s.mustCreate(s.input())
	s.publishDirect(published)
	wantApp(t, s.svc.Delete(s.ctx, published.AnnouncementID, 1), 409, announcement.CodeNotDraft)

	correction, err := s.svc.CreateCorrection(s.ctx, published.AnnouncementID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.svc.Delete(s.ctx, published.AnnouncementID, correction.Number); err != nil {
		t.Fatalf("delete of a correction: %v", err)
	}
	if got := queryInt(t, s.pool, `SELECT count(*)::int FROM announcements WHERE id = $1`, published.AnnouncementID); got != 1 {
		t.Fatalf("the announcement was removed with its correction")
	}
	wantApp(t, s.svc.Delete(s.ctx, published.AnnouncementID, 9), 404, "")
}

// AC12: a company outside the access list answers 404 on create, on edit, and on every read of the announcement.
func TestCompanyScopeAnswers404(t *testing.T) {
	s := newSEnv(t, nil)
	scoped := s.scopedCtx(s.company) // access to A only

	in := s.input()
	in.Audience.CompanyIDs = []string{s.companyB}
	_, err := s.svc.Create(scoped, in)
	wantApp(t, err, 404, "")

	in.Audience = announcement.Audience{Mode: store.AnnouncementAudienceModeFilters, AllCompanies: true}
	_, err = s.svc.Create(scoped, in)
	wantApp(t, err, 404, "") // every company needs company:access:all

	in.Audience = announcement.Audience{Mode: store.AnnouncementAudienceModeFilters, CompanyIDs: []string{s.companyB}}
	ofB := s.mustCreate(in)
	title := "x"
	_, err = s.svc.Update(scoped, ofB.AnnouncementID, 1, announcement.UpdateInput{Title: &title})
	wantApp(t, err, 404, "")
	wantApp(t, s.svc.Delete(scoped, ofB.AnnouncementID, 1), 404, "")
	_, err = s.svc.CreateCorrection(scoped, ofB.AnnouncementID)
	wantApp(t, err, 404, "")

	unknown := fmt.Sprintf("%s-missing", ofB.AnnouncementID)
	_, errUnknown := s.svc.Update(scoped, unknown, 1, announcement.UpdateInput{Title: &title})
	_, errOutOfScope := s.svc.Update(scoped, ofB.AnnouncementID, 1, announcement.UpdateInput{Title: &title})
	if wantApp(t, errUnknown, 404, "").Message != wantApp(t, errOutOfScope, 404, "").Message {
		t.Fatal("an unknown id and an out-of-scope id must answer the same body")
	}

	// An announcement of A, with access to A, works.
	okRef := s.mustCreate(s.input())
	if _, err := s.svc.Update(scoped, okRef.AnnouncementID, 1, announcement.UpdateInput{Title: &title}); err != nil {
		t.Fatalf("in-scope edit: %v", err)
	}
}

// AC11: a list of employees and a filter at the same time answers 422, in both directions.
func TestTheTwoAudienceModesAreNotMixed(t *testing.T) {
	s := newSEnv(t, nil)
	emp := s.employeeIn(s.company)

	in := s.input()
	in.Audience = announcement.Audience{
		Mode: store.AnnouncementAudienceModeEmployees, EmployeeIDs: []string{emp}, EmployeeTypeIDs: []string{"any"},
	}
	_, err := s.svc.Create(s.ctx, in)
	wantApp(t, err, 422, "VALIDATION_ERROR")

	in.Audience = announcement.Audience{
		Mode: store.AnnouncementAudienceModeFilters, CompanyIDs: []string{s.company}, EmployeeIDs: []string{emp},
	}
	_, err = s.svc.Create(s.ctx, in)
	wantApp(t, err, 422, "VALIDATION_ERROR")

	in.Audience = announcement.Audience{Mode: store.AnnouncementAudienceModeFilters}
	_, err = s.svc.Create(s.ctx, in)
	wantFieldIssue(t, err, "company_ids")
}

// AC46, AC55: an out-of-scope id and an unknown id answer the same 404; a list over the Settings cap answers 422
// AUDIENCE_TOO_LARGE; a missing Settings version answers 422 that names the key.
func TestListedEmployeesAreCheckedAgainstTheScopeAndTheCap(t *testing.T) {
	s := newSEnv(t, map[string]string{"announcement.max_listed_employees": "2"})
	inA1, inA2 := s.employeeIn(s.company), s.employeeIn(s.company)
	inB := s.employeeIn(s.companyB)
	scoped := s.scopedCtx(s.company)

	create := func(ctx context.Context, ids ...string) error {
		in := s.input()
		in.Audience = announcement.Audience{Mode: store.AnnouncementAudienceModeEmployees, EmployeeIDs: ids}
		_, err := s.svc.Create(ctx, in)
		return err
	}

	errOutOfScope := create(scoped, inA1, inB)
	errUnknown := create(scoped, inA1, "unknown-employee")
	a, b := wantApp(t, errOutOfScope, 404, ""), wantApp(t, errUnknown, 404, "")
	if a.Code != b.Code || a.Message != b.Message {
		t.Fatalf("out-of-scope = %q, unknown = %q; want the same body", a.Message, b.Message)
	}

	wantApp(t, create(s.ctx, inA1, inA2, inB), 422, announcement.CodeAudienceTooLarge) // 3 ids, cap 2
	if err := create(s.ctx, inA1, inA2); err != nil {
		t.Fatalf("two ids under a cap of 2: %v", err)
	}
	// The stored companies of the mode are derived from the listed employees.
	if got := queryInt(t, s.pool, `SELECT count(*)::int FROM announcement_audience_companies`); got != 1 {
		t.Fatalf("derived company rows = %d, want 1", got)
	}
	// Repeated ids count once.
	if err := create(s.ctx, inA1, inA1, inA1); err != nil {
		t.Fatalf("one id repeated: %v", err)
	}

	missing := newSEnv(t, map[string]string{"announcement.max_listed_employees": ""})
	in := missing.input()
	in.Audience = announcement.Audience{Mode: store.AnnouncementAudienceModeEmployees, EmployeeIDs: []string{missing.employeeIn(missing.company)}}
	_, err := missing.svc.Create(missing.ctx, in)
	app := wantApp(t, err, 422, "SETTING_NOT_SET")
	if !strings.Contains(app.Message, "announcement.max_listed_employees") {
		t.Fatalf("message = %q, want the key name", app.Message)
	}
}

// AC44: each mutation writes exactly one activity line in its transaction; a refused request writes none.
func TestEachMutationWritesOneActivityLine(t *testing.T) {
	s := newSEnv(t, nil)
	ref := s.mustCreate(s.input())
	steps := []struct {
		name string
		run  func() error
	}{
		{"update", func() error {
			b := "baru"
			_, err := s.svc.Update(s.ctx, ref.AnnouncementID, 1, announcement.UpdateInput{Body: &b})
			return err
		}},
	}
	want := 1 // the create
	for _, step := range steps {
		if err := step.run(); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		want++
		if got := s.activityLines(ref.AnnouncementID); got != want {
			t.Fatalf("after %s: activity lines = %d, want %d", step.name, got, want)
		}
	}

	bad := "[a](http://x.id)"
	_, _ = s.svc.Update(s.ctx, ref.AnnouncementID, 1, announcement.UpdateInput{Body: &bad})
	if got := s.activityLines(ref.AnnouncementID); got != want {
		t.Fatalf("a refused edit wrote a line: %d, want %d", got, want)
	}

	s.publishDirect(ref)
	correction, err := s.svc.CreateCorrection(s.ctx, ref.AnnouncementID)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.activityLines(ref.AnnouncementID); got != want+1 {
		t.Fatalf("after the correction: %d lines, want %d", got, want+1)
	}
	if err := s.svc.Delete(s.ctx, ref.AnnouncementID, correction.Number); err != nil {
		t.Fatal(err)
	}
	if got := s.activityLines(ref.AnnouncementID); got != want+2 {
		t.Fatalf("after the delete: %d lines, want %d", got, want+2)
	}
}

// T07: parallel creates all succeed with their own ids.
func TestParallelCreatesMakeSeparateAnnouncements(t *testing.T) {
	s := newSEnv(t, nil)
	const n = 8
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = s.svc.Create(s.ctx, s.input())
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("create %d: %v", i, err)
		}
	}
	if got := queryInt(t, s.pool, `SELECT count(*)::int FROM announcements`); got != n {
		t.Fatalf("announcements = %d, want %d", got, n)
	}
}

// T07: parallel corrections of one announcement make one version 2; the others answer 409 DRAFT_EXISTS.
func TestParallelCorrectionsMakeOneDraft(t *testing.T) {
	s := newSEnv(t, nil)
	ref := s.mustCreate(s.input())
	s.publishDirect(ref)

	const n = 6
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = s.svc.CreateCorrection(s.ctx, ref.AnnouncementID)
		}()
	}
	wg.Wait()

	succeeded := 0
	for _, err := range errs {
		if err == nil {
			succeeded++
			continue
		}
		wantApp(t, err, 409, announcement.CodeDraftExists)
	}
	if succeeded != 1 {
		t.Fatalf("successful corrections = %d, want 1", succeeded)
	}
	if got := queryInt(t, s.pool, `SELECT count(*)::int FROM announcement_versions WHERE announcement_id = $1`, ref.AnnouncementID); got != 2 {
		t.Fatalf("versions = %d, want 2", got)
	}
}
