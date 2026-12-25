package me

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// The two self-service routes of the privacy notice (api.md endpoints 9 and 10). The employee acts for itself only:
// the request has no employee id (BR12).

const (
	noticePath = "/api/app/me/privacy-notice"
	ackPath    = noticePath + "/acknowledgements"
	noticeBody = "Isi rahasia aviso"
)

// noticeFx is a company, a workflow version for the published fixtures, and the employees of the test.
type noticeFx struct {
	e        *env
	company  string
	workflow string
	seq      int
}

func newNoticeFx(e *env) *noticeFx {
	e.t.Helper()
	clean := func() {
		mustExec(e.t, e.pool, `TRUNCATE privacy_notice_versions CASCADE`)
		dbtest.TruncateCascade(e.t, e.pool, `TRUNCATE employees CASCADE`)
		mustExec(e.t, e.pool, `DELETE FROM companies`)
	}
	clean()
	e.t.Cleanup(clean)

	fx := &noticeFx{e: e}
	fx.company = scanOne[string](e.t, e.pool, `INSERT INTO companies (code, legal_name, updated_at) VALUES ('MEPN', 'MEPN', now()) RETURNING id`)
	mustExec(e.t, e.pool, `INSERT INTO workflow_processes (key, name, approver_permissions, updated_at)
		VALUES ('privacy_notice.publication', 'Publikasi aviso privasi', '{privacy-notice:approve}', now()) ON CONFLICT (key) DO NOTHING`)
	// The catalog sync seeded a version that starts on the day of the sync: the test owns the process in its clone.
	mustExec(e.t, e.pool, `DELETE FROM workflow_versions WHERE process_key = 'privacy_notice.publication'`)
	fx.workflow = scanOne[string](e.t, e.pool, `INSERT INTO workflow_versions (process_key, effective_from, updated_at)
		VALUES ('privacy_notice.publication', '2026-01-01', now()) RETURNING id`)
	return fx
}

// employee gives the account an ACTIVE employee of the company and returns its number.
func (fx *noticeFx) employee(accountID string) string {
	fx.e.t.Helper()
	fx.seq++
	number := fmt.Sprintf("EMP20260101%04d", fx.seq)
	mustExec(fx.e.t, fx.e.pool, `INSERT INTO employees (employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ($1, $2, $3, 'ACTIVE', 'Karyawan Uji', '2026-01-01', now())`, number, fx.company, accountID)
	return number
}

func hashOfNo(no int) string { return fmt.Sprintf("%064x", no) }

// publish inserts a PUBLISHED version for the company, published `daysAgo` days ago, and returns its id.
func (fx *noticeFx) publish(no int, material bool, daysAgo int) string {
	fx.e.t.Helper()
	id := scanOne[string](fx.e.t, fx.e.pool, `INSERT INTO privacy_notice_versions (version_no, title, body, status, submit_round, material, content_hash,
		author_account_id, submitted_at, published_at, workflow_version_id, updated_at)
		VALUES ($1, 'Aviso', $2, 'PUBLISHED', 1, $3, $4, 'author', now(), now() - make_interval(days => $5), $6, now()) RETURNING id`,
		no, noticeBody, material, hashOfNo(no), daysAgo, fx.workflow)
	mustExec(fx.e.t, fx.e.pool, `INSERT INTO privacy_notice_version_companies (version_id, company_id) VALUES ($1, $2)`, id, fx.company)
	return id
}

func ackBody(versionID string, no int) map[string]any {
	return map[string]any{"version_id": versionID, "content_hash": hashOfNo(no)}
}

func ackRows(t testing.TB, e *env) int {
	t.Helper()
	return scanOne[int](t, e.pool, `SELECT count(*)::int FROM privacy_notice_acknowledgements`)
}

func ackLogLines(t testing.TB, e *env) []string {
	t.Helper()
	var out []string
	for _, l := range e.activities() {
		if strings.HasPrefix(l.Description, "Privacy notice acknowledged") {
			out = append(out, l.Description)
		}
	}
	return out
}

// T02: both routes answer 401 with no token.
func TestPrivacyNoticeRoutesAnswer401WithoutAToken(t *testing.T) {
	e := newEnv(t)

	wantError(t, e.do(http.MethodGet, noticePath, nil), 401, "UnauthorizedError", "")
	wantError(t, e.do(http.MethodPost, ackPath, ackBody("00000000-0000-4000-8000-000000000000", 1)), 401, "UnauthorizedError", "")
}

// P-AC13, P-AC20 (screen part): an account with no employee gets 200 with `applicable` false and nothing required.
func TestPrivacyNoticeOfAnAccountWithNoEmployeeIsNotApplicable_PAC13_PAC20(t *testing.T) {
	e := newEnv(t)
	fx := newNoticeFx(e)
	fx.publish(4, true, 1)
	e.account("admin")

	got := objectOf(t, e.as(e.token("admin"), http.MethodGet, noticePath, nil))

	if got["applicable"] != false || got["required"] != false || got["compliant"] != true ||
		got["required_version_id"] != nil || got["version"] != nil || got["acknowledged_at"] != nil {
		t.Fatalf("data = %v, want applicable false, nothing required, no version", got)
	}
}

// P-AC20: an account with no employee that acknowledges gets 404 and no row.
func TestAcknowledgeWithNoEmployeeIsNotFound_PAC20(t *testing.T) {
	e := newEnv(t)
	fx := newNoticeFx(e)
	v4 := fx.publish(4, true, 1)
	e.account("admin")

	wantError(t, e.as(e.token("admin"), http.MethodPost, ackPath, ackBody(v4, 4)), 404, "NotFoundError", "")

	if n := ackRows(t, e); n != 0 {
		t.Fatalf("acknowledgement rows = %d, want 0", n)
	}
}

// P-AC37, P-AC40, P-AC30: the page asks for the required version and shows it; the first acknowledgement answers 201
// with the row and writes one log line with the employee number and the version number only; the page then shows the
// time and the employee is compliant.
func TestAcknowledgeCreatesTheRowAndTheEmployeeBecomesCompliant_PAC37_PAC30_PAC40(t *testing.T) {
	e := newEnv(t)
	fx := newNoticeFx(e)
	v4 := fx.publish(4, true, 1)
	e.account("emp")
	number := fx.employee("emp")
	token := e.token("emp")

	before := objectOf(t, e.as(token, http.MethodGet, noticePath, nil))
	version := get[map[string]any](t, before, "version")
	if before["applicable"] != true || before["required"] != true || before["compliant"] != false ||
		before["required_version_id"] != v4 || before["acknowledged_at"] != nil {
		t.Fatalf("before = %v", before)
	}
	if version["id"] != v4 || version["version_no"] != float64(4) || version["title"] != "Aviso" ||
		version["body"] != noticeBody || version["content_hash"] != hashOfNo(4) || version["published_at"] == nil {
		t.Fatalf("version = %v", version)
	}

	rec := e.as(token, http.MethodPost, ackPath, ackBody(v4, 4))
	wantStatus(t, rec, http.StatusCreated)
	row := objectOf(t, rec)
	if row["version_id"] != v4 || row["content_hash"] != hashOfNo(4) || row["id"] == nil || row["acknowledged_at"] == nil {
		t.Fatalf("row = %v", row)
	}
	if n := ackRows(t, e); n != 1 {
		t.Fatalf("acknowledgement rows = %d, want 1", n)
	}
	want := fmt.Sprintf("Privacy notice acknowledged: employee %s, version 4", number)
	if lines := ackLogLines(t, e); len(lines) != 1 || lines[0] != want {
		t.Fatalf("log lines = %q, want exactly %q (no text of the notice)", lines, want)
	}
	for _, l := range e.activities() {
		if strings.Contains(l.Description, noticeBody) {
			t.Fatalf("a log line holds the text of the notice: %q", l.Description)
		}
	}

	after := objectOf(t, e.as(token, http.MethodGet, noticePath, nil))
	if after["compliant"] != true || after["required"] != true || after["acknowledged_at"] != row["acknowledged_at"] {
		t.Fatalf("after = %v, want compliant with the time of the row", after)
	}
}

// setGraceDays gives the parameter `privacy_notice.ack_grace_days` one global version of D days in this test database.
func setGraceDays(t testing.TB, e *env, days int) {
	t.Helper()
	key := "privacy_notice.ack_grace_days"
	mustExec(t, e.pool, `INSERT INTO settings_parameters (key, owner_module, name, value_type, value_schema, sensitive, scope_levels, updated_at)
		VALUES ($1, 'privacy-notice', $1, 'integer', '{"type":"integer"}'::jsonb, false, '{global}'::settings_scope_level[], now())
		ON CONFLICT (key) DO NOTHING`, key)
	mustExec(t, e.pool, `DELETE FROM settings_parameter_versions WHERE parameter_key = $1`, key)
	mustExec(t, e.pool, `INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
		VALUES ($1, 'global', to_jsonb($2::int), '2026-01-01', now())`, key, days)
	// A direct insert does not raise the counter that the settings reader cache follows.
	mustExec(t, e.pool, `UPDATE settings_revision SET revision = revision + 1 WHERE id = 1`)
	t.Cleanup(func() {
		mustExec(t, e.pool, `DELETE FROM settings_parameter_versions WHERE parameter_key = $1`, key)
		mustExec(t, e.pool, `DELETE FROM settings_parameters WHERE key = $1`, key)
		mustExec(t, e.pool, `UPDATE settings_revision SET revision = revision + 1 WHERE id = 1`)
	})
}

// P-AC16, P-AC38 (screen part): inside the grace the page names the first date with compliant false, the published
// business date plus D. With D = 0, after the acknowledgement, and for an account with no employee the field is null.
func TestPageNamesTheGraceEndOnlyInsideTheGrace_PAC16_PAC38_PAC39(t *testing.T) {
	e := newEnv(t)
	fx := newNoticeFx(e)
	v2 := fx.publish(2, true, 20)
	v4 := fx.publish(4, true, 1)
	e.account("emp")
	fx.employee("emp")
	token := e.token("emp")
	mustExec(t, e.pool, `INSERT INTO privacy_notice_acknowledgements (employee_id, version_id, content_hash, account_id)
		SELECT e.id, $1, $2, 'emp' FROM employees e WHERE e.account_id = 'emp'`, v2, hashOfNo(2))
	wantEnd := scanOne[string](t, e.pool, `SELECT to_char((published_at AT TIME ZONE 'Asia/Jakarta')::date + 7, 'YYYY-MM-DD')
		FROM privacy_notice_versions WHERE id = $1`, v4)

	setGraceDays(t, e, 0)
	page := objectOf(t, e.as(token, http.MethodGet, noticePath, nil))
	if v, ok := page["grace_ends_on"]; !ok || v != nil || page["compliant"] != false {
		t.Fatalf("D = 0: page = %v, want grace_ends_on null and not compliant", page)
	}

	setGraceDays(t, e, 7)
	page = objectOf(t, e.as(token, http.MethodGet, noticePath, nil))
	if page["compliant"] != true || page["grace_ends_on"] != wantEnd {
		t.Fatalf("D = 7: page = %v, want compliant with grace_ends_on %s", page, wantEnd)
	}

	wantStatus(t, e.as(token, http.MethodPost, ackPath, ackBody(v4, 4)), http.StatusCreated)
	page = objectOf(t, e.as(token, http.MethodGet, noticePath, nil))
	if v, ok := page["grace_ends_on"]; !ok || v != nil {
		t.Fatalf("acknowledged: page = %v, want grace_ends_on null", page)
	}
}

// P-AC23: the same request again answers 200 with the same row; the row count stays 1 and no second log line.
func TestAcknowledgeAgainReturnsTheSameRow_PAC23(t *testing.T) {
	e := newEnv(t)
	fx := newNoticeFx(e)
	v4 := fx.publish(4, true, 1)
	e.account("emp")
	fx.employee("emp")
	token := e.token("emp")

	first := objectOf(t, e.as(token, http.MethodPost, ackPath, ackBody(v4, 4)))
	rec := e.as(token, http.MethodPost, ackPath, ackBody(v4, 4))
	wantStatus(t, rec, http.StatusOK)
	again := objectOf(t, rec)

	if again["id"] != first["id"] || again["acknowledged_at"] != first["acknowledged_at"] {
		t.Fatalf("again = %v, first = %v; want the same row", again, first)
	}
	if n := ackRows(t, e); n != 1 {
		t.Fatalf("acknowledgement rows = %d, want 1", n)
	}
	if lines := ackLogLines(t, e); len(lines) != 1 {
		t.Fatalf("log lines = %q, want 1", lines)
	}
}

// P-AC18: the body has no employee id. A body with one answers 422, so does a body with no hash, and no row exists.
func TestAcknowledgeTakesNoEmployeeId_PAC18(t *testing.T) {
	e := newEnv(t)
	fx := newNoticeFx(e)
	v4 := fx.publish(4, true, 1)
	e.account("emp")
	fx.employee("emp")
	e.account("other")
	other := fx.employee("other")
	otherID := scanOne[string](t, e.pool, `SELECT id FROM employees WHERE employee_number = $1`, other)
	token := e.token("emp")

	withEmployee := ackBody(v4, 4)
	withEmployee["employee_id"] = otherID
	wantError(t, e.as(token, http.MethodPost, ackPath, withEmployee), 422, "ValidationError", "")
	wantError(t, e.as(token, http.MethodPost, ackPath, map[string]any{"version_id": v4}), 422, "ValidationError", "")
	wantError(t, e.as(token, http.MethodPost, ackPath, map[string]any{"version_id": "nope", "content_hash": hashOfNo(4)}), 422, "ValidationError", "")

	if n := ackRows(t, e); n != 0 {
		t.Fatalf("acknowledgement rows = %d, want 0", n)
	}
}

// P-AC18: the row always belongs to the employee of the token, whoever else exists.
func TestAcknowledgeRecordsTheEmployeeOfTheToken_PAC18(t *testing.T) {
	e := newEnv(t)
	fx := newNoticeFx(e)
	v4 := fx.publish(4, true, 1)
	e.account("emp")
	fx.employee("emp")
	e.account("other")
	fx.employee("other")

	wantStatus(t, e.as(e.token("emp"), http.MethodPost, ackPath, ackBody(v4, 4)), http.StatusCreated)

	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM privacy_notice_acknowledgements a JOIN employees e ON e.id = a.employee_id
		WHERE e.account_id = 'emp' AND a.account_id = 'emp'`); n != 1 {
		t.Fatalf("rows of the token employee = %d, want 1", n)
	}
	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM privacy_notice_acknowledgements a JOIN employees e ON e.id = a.employee_id
		WHERE e.account_id = 'other'`); n != 0 {
		t.Fatalf("rows of the other employee = %d, want 0", n)
	}
}

// P-AC19: an act-as session of an account with an employee answers 403 ACT_AS_BLOCKED and writes no row. The read stays.
func TestAcknowledgeRefusesAnActAsSession_PAC19(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)
	fx := newNoticeFx(e)
	v4 := fx.publish(4, true, 1)
	fx.employee(aid("sari"))
	token := actAsTokenOf(t, e.startAs("budi", "sari"))

	wantError(t, e.as(token, http.MethodPost, ackPath, ackBody(v4, 4)), 403, "ForbiddenError", "ACT_AS_BLOCKED")
	wantStatus(t, e.as(token, http.MethodGet, noticePath, nil), http.StatusOK)

	if n := ackRows(t, e); n != 0 {
		t.Fatalf("acknowledgement rows = %d, want 0", n)
	}
}

// P-AC21: the current version is 4 and the employee never acknowledged version 3: 409 VERSION_NOT_CURRENT, and the
// body names version 4. P-AC22: the right id with a wrong hash is 409 too. No row.
func TestAcknowledgeRefusesAStaleVersionAndAWrongHash_PAC21_PAC22(t *testing.T) {
	e := newEnv(t)
	fx := newNoticeFx(e)
	v3 := fx.publish(3, true, 5)
	v4 := fx.publish(4, true, 1)
	e.account("emp")
	fx.employee("emp")
	token := e.token("emp")

	rec := e.as(token, http.MethodPost, ackPath, ackBody(v3, 3))
	wantError(t, rec, 409, "ConflictError", "VERSION_NOT_CURRENT")
	details := get[map[string]any](t, decode(t, rec), "details")
	if details["current_version_id"] != v4 || details["current_version_no"] != float64(4) {
		t.Fatalf("details = %v, want version 4", details)
	}

	wrongHash := ackBody(v4, 4)
	wrongHash["content_hash"] = hashOfNo(9)
	wantError(t, e.as(token, http.MethodPost, ackPath, wrongHash), 409, "ConflictError", "VERSION_NOT_CURRENT")

	if n := ackRows(t, e); n != 0 {
		t.Fatalf("acknowledgement rows = %d, want 0", n)
	}
}

// P-AC35, P-AC36: the employee acknowledged version 4 and version 5 (minor) came later. The retry for version 4 with
// the right hash answers 200 with the existing row. Version 4 with a wrong hash answers 409 naming version 5.
func TestRetryComesBeforeTheNotCurrentCheck_PAC35_PAC36(t *testing.T) {
	e := newEnv(t)
	fx := newNoticeFx(e)
	v4 := fx.publish(4, true, 3)
	e.account("emp")
	fx.employee("emp")
	token := e.token("emp")
	first := objectOf(t, e.as(token, http.MethodPost, ackPath, ackBody(v4, 4)))
	v5 := fx.publish(5, false, 1)

	rec := e.as(token, http.MethodPost, ackPath, ackBody(v4, 4))
	wantStatus(t, rec, http.StatusOK)
	if got := objectOf(t, rec); got["id"] != first["id"] {
		t.Fatalf("retry = %v, want the first row %v", got, first["id"])
	}

	wrongHash := ackBody(v4, 4)
	wrongHash["content_hash"] = hashOfNo(9)
	rec = e.as(token, http.MethodPost, ackPath, wrongHash)
	wantError(t, rec, 409, "ConflictError", "VERSION_NOT_CURRENT")
	if details := get[map[string]any](t, decode(t, rec), "details"); details["current_version_id"] != v5 {
		t.Fatalf("details = %v, want version 5", details)
	}
	if n := ackRows(t, e); n != 1 {
		t.Fatalf("acknowledgement rows = %d, want 1", n)
	}
}

// P-AC37: version 4 is material and required, version 5 (minor) is the latest published version, and the employee
// acknowledged version 2. The page names 4 as required and shows 5; acknowledging 5 answers 201 and the page then
// shows the employee as compliant.
func TestPageShowsTheLatestVersionAndAcknowledgingItMeetsTheRequirement_PAC37(t *testing.T) {
	e := newEnv(t)
	fx := newNoticeFx(e)
	v2 := fx.publish(2, true, 20)
	v4 := fx.publish(4, true, 3)
	v5 := fx.publish(5, false, 1)
	e.account("emp")
	fx.employee("emp")
	token := e.token("emp")
	wantStatus(t, e.as(token, http.MethodPost, ackPath, ackBody(v2, 2)), http.StatusConflict) // 2 is not current

	mustExec(t, e.pool, `INSERT INTO privacy_notice_acknowledgements (employee_id, version_id, content_hash, account_id)
		SELECT e.id, $1, $2, 'emp' FROM employees e WHERE e.account_id = 'emp'`, v2, hashOfNo(2))
	page := objectOf(t, e.as(token, http.MethodGet, noticePath, nil))
	if page["required_version_id"] != v4 || page["compliant"] != false || get[map[string]any](t, page, "version")["id"] != v5 {
		t.Fatalf("page = %v, want required 4, version 5, not compliant", page)
	}

	wantStatus(t, e.as(token, http.MethodPost, ackPath, ackBody(v5, 5)), http.StatusCreated)

	page = objectOf(t, e.as(token, http.MethodGet, noticePath, nil))
	if page["compliant"] != true || page["required_version_id"] != v4 || page["acknowledged_at"] == nil {
		t.Fatalf("page = %v, want compliant", page)
	}
}

// D14, AB9: parallel identical requests give one row: one answers 201, the others 200 with the same row.
func TestParallelAcknowledgementsGiveOneRow_AB9(t *testing.T) {
	e := newEnv(t)
	fx := newNoticeFx(e)
	v4 := fx.publish(4, true, 1)
	e.account("emp")
	fx.employee("emp")
	token := e.token("emp")

	const n = 5
	var wg sync.WaitGroup
	codes := make([]int, n)
	ids := make([]any, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := e.as(token, http.MethodPost, ackPath, ackBody(v4, 4))
			codes[i] = rec.Code
			ids[i] = decode(t, rec)["data"].(map[string]any)["id"]
		}()
	}
	wg.Wait()

	created := 0
	for i, code := range codes {
		switch code {
		case http.StatusCreated:
			created++
		case http.StatusOK:
		default:
			t.Fatalf("request %d answered %d", i, code)
		}
		if ids[i] != ids[0] {
			t.Fatalf("request %d returned row %v, want %v", i, ids[i], ids[0])
		}
	}
	if created != 1 || ackRows(t, e) != 1 {
		t.Fatalf("created = %d, rows = %d; want one of each", created, ackRows(t, e))
	}
	if lines := ackLogLines(t, e); len(lines) != 1 {
		t.Fatalf("log lines = %q, want 1", lines)
	}
}
