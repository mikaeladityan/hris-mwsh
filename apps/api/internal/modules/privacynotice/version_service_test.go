package privacynotice_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/privacynotice"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// env is one test setup: a clean database and the service.
//
// Fixtures: companies A and B, the employee types Tetap and Kontrak, the active categories NEW_PURPOSE and
// WORDING_ONLY (seeded by 00017), one inactive category, and a workflow version for the versions that a test forces
// out of DRAFT. `hr` holds the all scope; `scopedA` has only company A in its access list.
type env struct {
	t    *testing.T
	pool *pgxpool.Pool
	svc  *privacynotice.Service

	companyA, companyB string
	typeFT, typePT     string
	catPurpose         string
	catWording         string
	catInactive        string
	workflow           string

	hr      auth.User
	scopedA auth.User
}

func mustExec(t testing.TB, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

func queryString(t testing.TB, pool *pgxpool.Pool, sql string, args ...any) string {
	t.Helper()
	var out string
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&out); err != nil {
		t.Fatalf("query %q: %v", sql, err)
	}
	return out
}

func queryInt(t testing.TB, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var out int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&out); err != nil {
		t.Fatalf("query %q: %v", sql, err)
	}
	return out
}

func newEnv(t *testing.T) *env {
	t.Helper()
	pool := dbtest.Pool(t)
	dbtest.ResetAccessData(t, pool)
	clean := func() {
		mustExec(t, pool, `TRUNCATE privacy_notice_versions CASCADE`)
		// account_companies restricts its company; the scoped account seeded below owns rows there.
		mustExec(t, pool, `DELETE FROM account_companies`)
		mustExec(t, pool, `DELETE FROM companies`)
	}
	clean()
	t.Cleanup(clean)

	mustExec(t, pool, `INSERT INTO reference_list_kinds (kind) VALUES ('employee_type'), ('privacy_change_category') ON CONFLICT DO NOTHING`)
	item := func(kind, code string, active bool) string {
		mustExec(t, pool, `INSERT INTO reference_list_items (kind, code, name, active, updated_at) VALUES ($1, $2, $2, $3, now())
			ON CONFLICT (kind, code) DO UPDATE SET active = $3`, kind, code, active)
		return queryString(t, pool, `SELECT id FROM reference_list_items WHERE kind = $1 AND code = $2`, kind, code)
	}
	e := &env{t: t, pool: pool}
	e.typeFT = item("employee_type", "PNV_FT", true)
	e.typePT = item("employee_type", "PNV_PT", true)
	e.catPurpose = item("privacy_change_category", "NEW_PURPOSE", true)
	e.catWording = item("privacy_change_category", "WORDING_ONLY", true)
	e.catInactive = item("privacy_change_category", "PNV_OFF", false)

	e.companyA = queryString(t, pool, `INSERT INTO companies (code, legal_name, updated_at) VALUES ('PNVA', 'PNVA', now()) RETURNING id`)
	e.companyB = queryString(t, pool, `INSERT INTO companies (code, legal_name, updated_at) VALUES ('PNVB', 'PNVB', now()) RETURNING id`)

	mustExec(t, pool, `INSERT INTO workflow_processes (key, name, approver_permissions, updated_at)
		VALUES ('privacy_notice.publication', 'Publikasi aviso privasi', '{privacy-notice:approve}', now()) ON CONFLICT (key) DO NOTHING`)
	// The versions of one process may not overlap (workflow_versions_no_overlap), and the catalog sync seeded one that
	// starts on the day of the sync. The test owns the process in its clone: it removes them all (no version row
	// refers to one after the truncate above) and adds its own.
	mustExec(t, pool, `DELETE FROM workflow_versions WHERE process_key = 'privacy_notice.publication'`)
	e.workflow = queryString(t, pool, `INSERT INTO workflow_versions (process_key, effective_from, updated_at)
		VALUES ('privacy_notice.publication', '2026-01-01', now()) RETURNING id`)

	rank := 5
	dbtest.SeedDivision(t, pool, "pnv-div", "")
	dbtest.SeedPosition(t, pool, "pnv-pos", &rank, false)
	dbtest.SeedRole(t, pool, "pnv-role", "pnv-div", "pnv-pos", nil)
	dbtest.SeedAccount(t, pool, "hr", "ACTIVE", "pnv-role")
	dbtest.SeedAccount(t, pool, "scoped-a", "ACTIVE", "pnv-role")
	mustExec(t, pool, `INSERT INTO account_companies (account_id, company_id) VALUES ('scoped-a', $1)`, e.companyA)
	e.hr = auth.User{ID: "hr", Email: "hr@example.test", Perms: []string{rbac.PrivacyNoticeRead, rbac.PrivacyNoticeManage, rbac.CompanyAccessAll}}
	e.scopedA = auth.User{ID: "scoped-a", Email: "scoped-a@example.test", Perms: []string{rbac.PrivacyNoticeRead, rbac.PrivacyNoticeManage}}

	e.svc = privacynotice.NewService(pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	return e
}

// as returns a context that carries the request user, as the authenticate middleware sets it.
func (e *env) as(user auth.User) context.Context {
	return auth.WithUser(context.Background(), user)
}

// draft creates a draft as `hr` for the companies, with the Tetap type and the NEW_PURPOSE category.
func (e *env) draft(title string, companies ...string) privacynotice.Version {
	e.t.Helper()
	v, err := e.svc.CreateVersion(e.as(e.hr), privacynotice.CreateVersionInput{
		Title: title, Body: "Isi " + title, CompanyIDs: companies, EmployeeTypeIDs: []string{e.typeFT}, CategoryIDs: []string{e.catPurpose},
	})
	if err != nil {
		e.t.Fatalf("create draft %q: %v", title, err)
	}
	return v
}

// activityLines counts the log lines of the activity that name the version. The log table outlives a test, so the
// count is scoped to the id of the version that the test made.
func (e *env) activityLines(activity, versionID string) int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE activity = $1::"LogActivities" AND description LIKE '%' || $2 || '%'`,
		activity, versionID)
}

// force moves a draft to the status as the submit and the last approval do, without their service code (T24, T25).
func (e *env) force(id, status string) {
	e.t.Helper()
	published := "NULL"
	if status == "PUBLISHED" {
		published = "now()"
	}
	mustExec(e.t, e.pool, `UPDATE privacy_notice_versions
		SET status = $2::privacy_notice_status, version_no = (SELECT COALESCE(max(version_no), 0) + 1 FROM privacy_notice_versions),
		    material = true, content_hash = repeat('a', 64), workflow_version_id = $3, submit_round = 1, submitted_at = now(),
		    published_at = `+published+`, updated_at = now()
		WHERE id = $1`, id, status, e.workflow)
}

// wantApp fails unless err is an *httpx.AppError with the status and code.
func wantApp(t *testing.T, err error, status int, code string) {
	t.Helper()
	var app *httpx.AppError
	if !errors.As(err, &app) {
		t.Fatalf("error = %v, want an AppError with status %d", err, status)
	}
	if app.Status != status || (code != "" && app.Code != code) {
		t.Fatalf("error = %d %s (%s), want %d %s", app.Status, app.Code, app.Message, status, code)
	}
}

func ptr[T any](v T) *T { return &v }

func ids(refs []privacynotice.Ref) []string {
	out := make([]string, len(refs))
	for i, r := range refs {
		out[i] = r.ID
	}
	return out
}

func sameSet(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	seen := map[string]bool{}
	for _, g := range got {
		seen[g] = true
	}
	for _, w := range want {
		if !seen[w] {
			return false
		}
	}
	return true
}

// P-AC1: a new version is a DRAFT with no number and no hash, and the audience and categories are stored.
func TestCreateVersionMakesADraftWithItsAudience_PAC1(t *testing.T) {
	e := newEnv(t)

	v, err := e.svc.CreateVersion(e.as(e.hr), privacynotice.CreateVersionInput{
		Title: "  Aviso Privasi  ", Body: "Isi aviso.", CompanyIDs: []string{e.companyA, e.companyB},
		EmployeeTypeIDs: []string{e.typeFT}, CategoryIDs: []string{e.catPurpose, e.catWording},
	})
	if err != nil {
		t.Fatal(err)
	}

	if v.Status != "DRAFT" || v.VersionNo != nil || v.ContentHash != nil || v.Material != nil || v.PublishedAt != nil {
		t.Fatalf("version = %+v, want a DRAFT with no number, hash, material flag, or published time", v)
	}
	if v.Title != "Aviso Privasi" || v.Body != "Isi aviso." || v.AuthorAccountID != "hr" {
		t.Fatalf("title %q body %q author %q, want the trimmed title, the body, and the author hr", v.Title, v.Body, v.AuthorAccountID)
	}
	if !sameSet(ids(v.Companies), []string{e.companyA, e.companyB}) || !sameSet(ids(v.EmployeeTypes), []string{e.typeFT}) ||
		!sameSet(ids(v.Categories), []string{e.catPurpose, e.catWording}) {
		t.Fatalf("audience = %v %v %v", ids(v.Companies), ids(v.EmployeeTypes), ids(v.Categories))
	}
	if n := e.activityLines("CREATE", v.ID); n != 1 {
		t.Fatalf("create activity lines = %d, want 1 (S02)", n)
	}
}

// P-AC1: a DRAFT is edited; the audience rows are replaced; a nil field stays.
func TestUpdateVersionEditsADraft_PAC1(t *testing.T) {
	e := newEnv(t)
	v := e.draft("Awal", e.companyA)

	got, err := e.svc.UpdateVersion(e.as(e.hr), v.ID, privacynotice.UpdateVersionInput{
		Body: ptr("Isi baru"), CompanyIDs: []string{e.companyA, e.companyB}, EmployeeTypeIDs: []string{e.typePT}, CategoryIDs: []string{},
	})
	if err != nil {
		t.Fatal(err)
	}

	if got.Title != "Awal" || got.Body != "Isi baru" {
		t.Fatalf("title %q body %q, want the old title and the new body", got.Title, got.Body)
	}
	if !sameSet(ids(got.Companies), []string{e.companyA, e.companyB}) || !sameSet(ids(got.EmployeeTypes), []string{e.typePT}) || len(got.Categories) != 0 {
		t.Fatalf("audience = %v %v %v, want A+B, Kontrak, and no category", ids(got.Companies), ids(got.EmployeeTypes), ids(got.Categories))
	}
	if n := e.activityLines("UPDATE", v.ID); n != 1 {
		t.Fatalf("update activity lines = %d, want 1 (S02)", n)
	}
}

// P-AC1: a version in review or published answers 409 NOT_DRAFT on an edit, and nothing changes (the text, the audience, the categories).
func TestUpdateVersionRefusesAVersionThatIsNotADraft_PAC1(t *testing.T) {
	for _, status := range []string{"IN_REVIEW", "PUBLISHED"} {
		t.Run(status, func(t *testing.T) {
			e := newEnv(t)
			v := e.draft("Tetap", e.companyA)
			e.force(v.ID, status)

			_, err := e.svc.UpdateVersion(e.as(e.hr), v.ID, privacynotice.UpdateVersionInput{
				Title: ptr("Ubah"), Body: ptr("Ubah"), CompanyIDs: []string{e.companyB}, EmployeeTypeIDs: []string{}, CategoryIDs: []string{e.catWording},
			})

			wantApp(t, err, 409, "NOT_DRAFT")
			got, err := e.svc.GetVersion(e.as(e.hr), v.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Title != "Tetap" || got.Body != "Isi Tetap" || !sameSet(ids(got.Companies), []string{e.companyA}) ||
				!sameSet(ids(got.EmployeeTypes), []string{e.typeFT}) || !sameSet(ids(got.Categories), []string{e.catPurpose}) {
				t.Fatalf("version changed after a refused edit: %+v", got)
			}
		})
	}
}

// P-AC1, D12: the edit is a conditional update. A submit that holds the row first wins: the edit waits for the row,
// then finds the status IN_REVIEW and answers 409. The text stays as the submit left it.
func TestUpdateVersionLosesToASubmitThatHoldsTheRow_PAC1(t *testing.T) {
	e := newEnv(t)
	v := e.draft("Balapan", e.companyA)

	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `UPDATE privacy_notice_versions
		SET status = 'IN_REVIEW', version_no = 1, material = true, content_hash = repeat('b', 64), workflow_version_id = $2,
		    submit_round = 1, submitted_at = now(), updated_at = now() WHERE id = $1`, v.ID, e.workflow); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	var updateErr error
	finished := make(chan struct{})
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, updateErr = e.svc.UpdateVersion(e.as(e.hr), v.ID, privacynotice.UpdateVersionInput{Body: ptr("Ubah saat submit")})
		close(finished)
	}()
	select {
	case <-finished:
		t.Fatal("the edit finished while the submit held the row: it is not a conditional update on the locked row")
	case <-time.After(300 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	wg.Wait()

	wantApp(t, updateErr, 409, "NOT_DRAFT")
	if body := queryString(t, e.pool, `SELECT body FROM privacy_notice_versions WHERE id = $1`, v.ID); body != "Isi Balapan" {
		t.Fatalf("body = %q, want the body before the edit", body)
	}
}

// D11: a draft that was never submitted is deleted with its audience rows.
func TestDeleteVersionRemovesANeverSubmittedDraft_PAC1(t *testing.T) {
	e := newEnv(t)
	v := e.draft("Hapus", e.companyA)

	if err := e.svc.DeleteVersion(e.as(e.hr), v.ID); err != nil {
		t.Fatal(err)
	}

	for _, table := range []string{"privacy_notice_versions", "privacy_notice_version_companies", "privacy_notice_version_employee_types", "privacy_notice_version_categories"} {
		if n := queryInt(t, e.pool, `SELECT count(*)::int FROM `+table); n != 0 {
			t.Fatalf("%s has %d rows after the delete, want 0", table, n)
		}
	}
	if n := e.activityLines("DELETE", v.ID); n != 1 {
		t.Fatalf("delete activity lines = %d, want 1 (S02)", n)
	}
	_, err := e.svc.GetVersion(e.as(e.hr), v.ID)
	wantApp(t, err, 404, "")
}

// D11, P-AC1: only a draft that was never submitted is deleted. A version in review or published answers 409
// NOT_DRAFT; a draft that went back from a reject (it has a number) or that has a step row answers 409
// ALREADY_SUBMITTED. The row stays in each case.
func TestDeleteVersionRefusesEverythingExceptANeverSubmittedDraft_PAC1(t *testing.T) {
	e := newEnv(t)
	inReview := e.draft("Dalam review", e.companyA)
	e.force(inReview.ID, "IN_REVIEW")
	published := e.draft("Terbit", e.companyA)
	e.force(published.ID, "PUBLISHED")
	rejected := e.draft("Ditolak", e.companyA)
	e.force(rejected.ID, "DRAFT")
	withStep := e.draft("Punya langkah", e.companyA)
	mustExec(t, e.pool, `INSERT INTO privacy_notice_steps (version_id, round, step_order, approver_permission, status, author_account_id, updated_at)
		VALUES ($1, 1, 1, 'privacy-notice:review:security', 'WAITING', 'hr', now())`, withStep.ID)

	for _, tc := range []struct {
		name string
		id   string
		code string
	}{
		{"IN_REVIEW", inReview.ID, "NOT_DRAFT"},
		{"PUBLISHED", published.ID, "NOT_DRAFT"},
		{"DRAFT with a number", rejected.ID, "ALREADY_SUBMITTED"},
		{"DRAFT with a step row", withStep.ID, "ALREADY_SUBMITTED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantApp(t, e.svc.DeleteVersion(e.as(e.hr), tc.id), 409, tc.code)
			if n := queryInt(t, e.pool, `SELECT count(*)::int FROM privacy_notice_versions WHERE id = $1`, tc.id); n != 1 {
				t.Fatalf("the refused delete removed the row (count %d)", n)
			}
		})
	}
}

// P-AC11: an actor whose access list lacks company B gets 404 on a create with company B (also with A and B), and
// no row is written.
func TestCreateVersionRefusesACompanyOutOfScope_PAC11(t *testing.T) {
	e := newEnv(t)

	for _, companies := range [][]string{{e.companyB}, {e.companyA, e.companyB}} {
		_, err := e.svc.CreateVersion(e.as(e.scopedA), privacynotice.CreateVersionInput{
			Title: "Luar lingkup", Body: "Isi", CompanyIDs: companies, CategoryIDs: []string{e.catPurpose},
		})
		wantApp(t, err, 404, "")
	}

	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM privacy_notice_versions`); n != 0 {
		t.Fatalf("versions = %d, want 0: a refused create wrote a row", n)
	}
	v, err := e.svc.CreateVersion(e.as(e.scopedA), privacynotice.CreateVersionInput{
		Title: "Dalam lingkup", Body: "Isi", CompanyIDs: []string{e.companyA}, CategoryIDs: []string{e.catPurpose},
	})
	if err != nil || v.ID == "" {
		t.Fatalf("a create inside the scope = %v, %v, want a version", v, err)
	}
}

// P-AC11: a version whose audience holds a company outside the access list answers 404 on a read, an edit, and a
// delete, and the list leaves it out, also when the filter names the company.
func TestVersionOfACompanyOutOfScopeIsHidden_PAC11(t *testing.T) {
	e := newEnv(t)
	inScope := e.draft("Hanya A", e.companyA)
	both := e.draft("A dan B", e.companyA, e.companyB)
	onlyB := e.draft("Hanya B", e.companyB)

	for _, id := range []string{both.ID, onlyB.ID} {
		_, err := e.svc.GetVersion(e.as(e.scopedA), id)
		wantApp(t, err, 404, "")
		_, err = e.svc.UpdateVersion(e.as(e.scopedA), id, privacynotice.UpdateVersionInput{Title: ptr("Ubah")})
		wantApp(t, err, 404, "")
		wantApp(t, e.svc.DeleteVersion(e.as(e.scopedA), id), 404, "")
	}
	if got, err := e.svc.GetVersion(e.as(e.scopedA), inScope.ID); err != nil || got.Title != "Hanya A" {
		t.Fatalf("read inside the scope = %v, %v", got, err)
	}

	list, err := e.svc.ListVersions(e.as(e.scopedA), privacynotice.ListVersionsInput{})
	if err != nil {
		t.Fatal(err)
	}
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].ID != inScope.ID {
		t.Fatalf("scoped list = total %d, items %+v, want only the version of company A", list.Total, list.Items)
	}
	filtered, err := e.svc.ListVersions(e.as(e.scopedA), privacynotice.ListVersionsInput{CompanyID: &e.companyB})
	if err != nil {
		t.Fatal(err)
	}
	if filtered.Total != 0 || len(filtered.Items) != 0 {
		t.Fatalf("a filter on company B gave %d rows, want 0", filtered.Total)
	}
	all, err := e.svc.ListVersions(e.as(e.hr), privacynotice.ListVersionsInput{})
	if err != nil {
		t.Fatal(err)
	}
	if all.Total != 3 {
		t.Fatalf("the all scope lists %d versions, want 3", all.Total)
	}
}

// BR18, P-AC11 (review qc06-F1): the scope check runs on the existing audience before the audience rows change, and
// the replacement audience is checked too. A narrow actor can neither take over a version of another company by
// replacing its audience nor move its own version into another company. Neither attempt changes a row.
func TestUpdateChecksTheExistingAndTheReplacementAudience_PAC11(t *testing.T) {
	e := newEnv(t)
	onlyB := e.draft("Hanya B", e.companyB)
	onlyA := e.draft("Hanya A", e.companyA)

	_, err := e.svc.UpdateVersion(e.as(e.scopedA), onlyB.ID, privacynotice.UpdateVersionInput{CompanyIDs: []string{e.companyA}, Title: ptr("Diambil")})
	wantApp(t, err, 404, "")
	_, err = e.svc.UpdateVersion(e.as(e.scopedA), onlyA.ID, privacynotice.UpdateVersionInput{CompanyIDs: []string{e.companyA, e.companyB}, Title: ptr("Dipindah")})
	wantApp(t, err, 404, "")

	if got := queryString(t, e.pool, `SELECT title FROM privacy_notice_versions WHERE id = $1`, onlyB.ID); got != "Hanya B" {
		t.Fatalf("title of the version of company B = %q, want it unchanged", got)
	}
	if got := queryString(t, e.pool, `SELECT string_agg(company_id, ',' ORDER BY company_id) FROM privacy_notice_version_companies WHERE version_id = $1`, onlyB.ID); got != e.companyB {
		t.Fatalf("audience of the version of company B = %q, want %q", got, e.companyB)
	}
	if got := queryString(t, e.pool, `SELECT title FROM privacy_notice_versions WHERE id = $1`, onlyA.ID); got != "Hanya A" {
		t.Fatalf("title of the version of company A = %q, want it unchanged", got)
	}
}

// BR8, BR18, P-AC11: an empty audience is not "all companies". A version with no audience row (a defect state: BR8
// needs one company) is hidden from an actor with a narrow scope on read, write, delete, and in the list. Only the
// all scope sees it.
func TestVersionWithNoAudienceIsHiddenFromANarrowScope_PAC11(t *testing.T) {
	e := newEnv(t)
	orphan := e.draft("Tanpa audiens", e.companyA)
	inScope := e.draft("Hanya A", e.companyA)
	mustExec(t, e.pool, `DELETE FROM privacy_notice_version_companies WHERE version_id = $1`, orphan.ID)

	_, err := e.svc.GetVersion(e.as(e.scopedA), orphan.ID)
	wantApp(t, err, 404, "")
	_, err = e.svc.UpdateVersion(e.as(e.scopedA), orphan.ID, privacynotice.UpdateVersionInput{Title: ptr("Ubah")})
	wantApp(t, err, 404, "")
	wantApp(t, e.svc.DeleteVersion(e.as(e.scopedA), orphan.ID), 404, "")

	list, err := e.svc.ListVersions(e.as(e.scopedA), privacynotice.ListVersionsInput{})
	if err != nil {
		t.Fatal(err)
	}
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].ID != inScope.ID {
		t.Fatalf("scoped list = total %d, items %+v, want only the version of company A", list.Total, list.Items)
	}

	if got, err := e.svc.GetVersion(e.as(e.hr), orphan.ID); err != nil || got.Title != "Tanpa audiens" {
		t.Fatalf("all scope reads the version with no audience = %v, %v, want it", got, err)
	}
	all, err := e.svc.ListVersions(e.as(e.hr), privacynotice.ListVersionsInput{})
	if err != nil {
		t.Fatal(err)
	}
	if all.Total != 2 {
		t.Fatalf("the all scope lists %d versions, want 2", all.Total)
	}
}

// BR20, P-AC31 (server part): a body of 20,000 characters is stored, one of 20,001 answers 422. A body with a script
// tag is stored as sent: the server does not rewrite it (the web output escapes it).
func TestCreateVersionLimitsAndStoresPlainTextAsSent_PAC31(t *testing.T) {
	e := newEnv(t)
	in := func(title, body string) privacynotice.CreateVersionInput {
		return privacynotice.CreateVersionInput{Title: title, Body: body, CompanyIDs: []string{e.companyA}, CategoryIDs: []string{e.catPurpose}}
	}

	_, err := e.svc.CreateVersion(e.as(e.hr), in("Panjang", strings.Repeat("a", 20001)))
	wantApp(t, err, 422, "")
	_, err = e.svc.CreateVersion(e.as(e.hr), in(strings.Repeat("t", 201), "Isi"))
	wantApp(t, err, 422, "")
	_, err = e.svc.CreateVersion(e.as(e.hr), in("Kosong", "   \n\t "))
	wantApp(t, err, 422, "")
	_, err = e.svc.CreateVersion(e.as(e.hr), in("Kosong", ""))
	wantApp(t, err, 422, "")
	_, err = e.svc.CreateVersion(e.as(e.hr), in("   ", "Isi"))
	wantApp(t, err, 422, "")
	_, err = e.svc.CreateVersion(e.as(e.hr), in("NUL", "a\x00b"))
	wantApp(t, err, 422, "")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM privacy_notice_versions`); n != 0 {
		t.Fatalf("versions = %d, want 0 after the refused creates", n)
	}

	max, err := e.svc.CreateVersion(e.as(e.hr), in(strings.Repeat("t", 200), strings.Repeat("é", 20000)))
	if err != nil {
		t.Fatalf("a body of 20,000 characters (multibyte) and a title of 200 = %v, want success", err)
	}
	if n := len([]rune(max.Body)); n != 20000 {
		t.Fatalf("stored body has %d characters, want 20000", n)
	}

	script := "  <script>alert(1)</script> & \"quote\"\n"
	v, err := e.svc.CreateVersion(e.as(e.hr), in("XSS", script))
	if err != nil {
		t.Fatal(err)
	}
	if v.Body != script {
		t.Fatalf("body = %q, want it stored as sent %q", v.Body, script)
	}
	if stored := queryString(t, e.pool, `SELECT body FROM privacy_notice_versions WHERE id = $1`, v.ID); stored != script {
		t.Fatalf("stored body = %q, want %q", stored, script)
	}

	_, err = e.svc.UpdateVersion(e.as(e.hr), v.ID, privacynotice.UpdateVersionInput{Body: ptr(strings.Repeat("a", 20001))})
	wantApp(t, err, 422, "")
	if stored := queryString(t, e.pool, `SELECT body FROM privacy_notice_versions WHERE id = $1`, v.ID); stored != script {
		t.Fatalf("a refused edit changed the body to %q", stored)
	}
}

// BR8: a version needs at least one company, and every reference must exist and be active: an unknown company is
// 404, an unknown or inactive employee type or category is 422. Nothing is written.
func TestCreateVersionChecksTheAudienceAndTheCategories_PAC11(t *testing.T) {
	e := newEnv(t)
	base := func() privacynotice.CreateVersionInput {
		return privacynotice.CreateVersionInput{Title: "Cek", Body: "Isi", CompanyIDs: []string{e.companyA}, CategoryIDs: []string{e.catPurpose}}
	}

	none := base()
	none.CompanyIDs = nil
	_, err := e.svc.CreateVersion(e.as(e.hr), none)
	wantApp(t, err, 422, "")

	unknownCompany := base()
	unknownCompany.CompanyIDs = []string{e.companyA, "no-such-company"}
	_, err = e.svc.CreateVersion(e.as(e.hr), unknownCompany)
	wantApp(t, err, 404, "")

	badType := base()
	badType.EmployeeTypeIDs = []string{"no-such-type"}
	_, err = e.svc.CreateVersion(e.as(e.hr), badType)
	wantApp(t, err, 422, "")

	wrongKind := base()
	wrongKind.EmployeeTypeIDs = []string{e.catPurpose} // a category id is not an employee type
	_, err = e.svc.CreateVersion(e.as(e.hr), wrongKind)
	wantApp(t, err, 422, "")

	inactive := base()
	inactive.CategoryIDs = []string{e.catInactive}
	_, err = e.svc.CreateVersion(e.as(e.hr), inactive)
	wantApp(t, err, 422, "")

	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM privacy_notice_versions`); n != 0 {
		t.Fatalf("versions = %d, want 0 after the refused creates", n)
	}

	dup := base()
	dup.CompanyIDs = []string{e.companyA, e.companyA}
	v, err := e.svc.CreateVersion(e.as(e.hr), dup)
	if err != nil || len(v.Companies) != 1 {
		t.Fatalf("a repeated company id = %+v, %v, want one audience row", v.Companies, err)
	}
}

// The list filters by status and title and pages. A draft with no number sorts by creation time.
func TestListVersionsFiltersAndPages_PAC1(t *testing.T) {
	e := newEnv(t)
	e.draft("Kebijakan A", e.companyA)
	review := e.draft("Kebijakan B", e.companyA)
	e.force(review.ID, "IN_REVIEW")
	e.draft("Lain", e.companyA)

	byStatus, err := e.svc.ListVersions(e.as(e.hr), privacynotice.ListVersionsInput{Status: ptr("IN_REVIEW")})
	if err != nil {
		t.Fatal(err)
	}
	if byStatus.Total != 1 || byStatus.Items[0].ID != review.ID || byStatus.Items[0].VersionNo == nil {
		t.Fatalf("status filter = %+v", byStatus)
	}
	bySearch, err := e.svc.ListVersions(e.as(e.hr), privacynotice.ListVersionsInput{Search: "kebijakan"})
	if err != nil {
		t.Fatal(err)
	}
	if bySearch.Total != 2 {
		t.Fatalf("search filter total = %d, want 2", bySearch.Total)
	}
	literal, err := e.svc.ListVersions(e.as(e.hr), privacynotice.ListVersionsInput{Search: "%"})
	if err != nil {
		t.Fatal(err)
	}
	if literal.Total != 0 {
		t.Fatalf("a search for %% matched %d rows, want 0 (it is a literal)", literal.Total)
	}
	page, err := e.svc.ListVersions(e.as(e.hr), privacynotice.ListVersionsInput{Page: 2, Take: 2})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 3 || len(page.Items) != 1 || page.Page != 2 || page.Take != 2 {
		t.Fatalf("page 2 of take 2 = %+v, want 1 item of 3", page)
	}
	if len(byStatus.Items[0].Companies) != 1 {
		t.Fatalf("a list row carries %d companies, want 1", len(byStatus.Items[0].Companies))
	}
}

// S01: a service call without a request user answers 401. The anonymous route test belongs to T26.
func TestServiceRefusesACallWithoutARequestUser(t *testing.T) {
	e := newEnv(t)

	_, err := e.svc.CreateVersion(context.Background(), privacynotice.CreateVersionInput{})
	wantApp(t, err, 401, "")
	_, err = e.svc.ListVersions(context.Background(), privacynotice.ListVersionsInput{})
	wantApp(t, err, 401, "")
}
