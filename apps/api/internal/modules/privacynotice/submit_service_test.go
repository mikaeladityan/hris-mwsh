package privacynotice_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/privacynotice"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// The clock of the submit tests. The service reads the business date from it; the SQL `now()` that sets `due_at`
// is the database clock.
var submitClock = time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)

const (
	secKey   = rbac.PrivacyNoticeReviewSecurity
	legalKey = rbac.PrivacyNoticeReviewLegal
	boardKey = rbac.PrivacyNoticeApprove

	lockNamespaceCounter     = 7_308_003
	lockNamespaceIdempotency = 7_308_004
)

// submitEnv extends env with what a submit needs: a workflow version of three steps, one controlled version of each
// notification template and each parameter, a River insert-only client, and the holders of the three keys.
//
// Holders (all ACTIVE, all in the access list of company A): sec1 and sec2 hold the security key, legal1 the legal
// key, board1 the approval key.
type submitEnv struct {
	*env
}

func newSubmitEnv(t *testing.T) *submitEnv {
	t.Helper()
	e := newEnv(t)
	pool := e.pool
	clean := func() {
		mustExec(t, pool, `DELETE FROM river_job WHERE kind LIKE 'privacy_notice_%'`)
		mustExec(t, pool, `DELETE FROM notifications`)
		mustExec(t, pool, `DELETE FROM template_versions WHERE template_key LIKE 'privacy_notice.%'`)
		mustExec(t, pool, `DELETE FROM settings_parameter_versions WHERE parameter_key LIKE 'privacy_notice.%'`)
		mustExec(t, pool, `UPDATE privacy_notice_counter SET last_no = 0`)
	}
	mustExec(t, pool, `TRUNCATE privacy_notice_versions CASCADE`)
	clean()
	t.Cleanup(func() {
		mustExec(t, pool, `TRUNCATE privacy_notice_versions CASCADE`)
		clean()
	})

	// One workflow version of three steps, effective long before the fixed clock. The seed of the catalog sync
	// starts on the day of the sync, so the test owns the version (the clock is fixed).
	mustExec(t, pool, `DELETE FROM workflow_versions WHERE process_key = 'privacy_notice.publication'`)
	e.workflow = queryString(t, pool, `INSERT INTO workflow_versions (process_key, effective_from, updated_at)
		VALUES ('privacy_notice.publication', '2026-01-01', now()) RETURNING id`)
	for order, key := range []string{secKey, legalKey, boardKey} {
		mustExec(t, pool, `INSERT INTO workflow_steps (version_id, step_order, approver_permission, escalation_permission, time_limit_hours)
			VALUES ($1, $2, $3, 'company:access:all', 72)`, e.workflow, order+1, key)
	}

	for _, tpl := range [][3]string{
		{"privacy_notice.submitted", "Peninjauan menunggu: {subject}", "{maker_name} mengajukan {subject}. Langkah {step_order} menunggu."},
		{"privacy_notice.step_decided", "Langkah diputuskan: {subject}", "{checker_name} memutuskan langkah {step_order}: {decision}."},
		{"privacy_notice.rejected", "Ditolak: {subject}", "{checker_name} menolak langkah {step_order}: {decision}."},
		{"privacy_notice.published", "Terbit: {subject}", "Aviso {subject} terbit."},
		{"privacy_notice.step_escalated", "Terlambat: {subject}", "Langkah {step_order} dari {maker_name} terlambat."},
	} {
		mustExec(t, pool, `INSERT INTO template_versions (template_key, title, body, effective_from, updated_at)
			VALUES ($1, $2, $3, '2026-01-01', now())`, tpl[0], tpl[1], tpl[2])
	}

	jobsClient, err := jobs.NewInsertOnlyClient(pool)
	if err != nil {
		t.Fatal(err)
	}
	e.svc = privacynotice.NewService(pool, slog.New(slog.NewTextHandler(io.Discard, nil))).
		WithClock(func() time.Time { return submitClock }, "Asia/Jakarta").
		WithJobs(jobsClient)

	s := &submitEnv{env: e}
	s.setMaterialCategories("NEW_PURPOSE", "NEW_RECIPIENT")
	s.holder("sec1", secKey)
	s.holder("sec2", secKey)
	s.holder("legal1", legalKey)
	s.holder("board1", boardKey)
	return s
}

// setMaterialCategories writes the Settings parameter of BR6 and gives the service a new reader, because a direct
// insert does not bump the settings revision of the reader cache.
func (s *submitEnv) setMaterialCategories(codes ...string) {
	s.t.Helper()
	quoted := make([]string, len(codes))
	for i, c := range codes {
		quoted[i] = `"` + c + `"`
	}
	mustExec(s.t, s.pool, `DELETE FROM settings_parameter_versions WHERE parameter_key = 'privacy_notice.material_categories'`)
	mustExec(s.t, s.pool, `INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
		VALUES ('privacy_notice.material_categories', 'global', $1::jsonb, '2026-01-01', now())`, `{"codes":[`+strings.Join(quoted, ",")+`]}`)
	s.svc.WithSettings(settings.NewReader())
}

// holder seeds an ACTIVE account whose role holds the key, with company A in its access list.
func (s *submitEnv) holder(id, key string) {
	s.t.Helper()
	// A role is unique per (division, position), so each holder gets its own position.
	// The slug of a role and of a position is at most 32 characters, so a GUID id gives its first 8 characters.
	tag := id
	if len(tag) > 20 {
		tag = tag[:8]
	}
	rank := 5
	dbtest.SeedPosition(s.t, s.pool, "pos-"+tag, &rank, false)
	dbtest.SeedRole(s.t, s.pool, "role-"+tag, "pnv-div", "pos-"+tag, []string{key})
	dbtest.SeedAccount(s.t, s.pool, id, "ACTIVE", "role-"+tag)
	mustExec(s.t, s.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, id, s.companyA)
}

// ready makes a draft for company A that can be submitted: one category and the Tetap type.
func (s *submitEnv) ready(title string) privacynotice.Version {
	s.t.Helper()
	return s.draft(title, s.companyA)
}

func (s *submitEnv) submit(id string) (privacynotice.Version, error) {
	return s.svc.SubmitVersion(s.as(s.hr), id, privacynotice.SubmitInput{IdempotencyKey: uuid.NewString()})
}

func (s *submitEnv) mustSubmit(id string) privacynotice.Version {
	s.t.Helper()
	v, err := s.submit(id)
	if err != nil {
		s.t.Fatalf("submit %s: %v", id, err)
	}
	return v
}

// publishedFor inserts a PUBLISHED version with the companies as its audience: the "earlier published version" of BR6.
func (s *submitEnv) publishedFor(no int, companies ...string) {
	s.t.Helper()
	id := queryString(s.t, s.pool, `INSERT INTO privacy_notice_versions (version_no, title, body, status, submit_round, material, content_hash,
		author_account_id, submitted_at, published_at, workflow_version_id, updated_at)
		VALUES ($1, 'Lama', 'Isi lama', 'PUBLISHED', 1, true, repeat('c', 64), 'author', now(), now(), $2, now()) RETURNING id`, no, s.workflow)
	for _, c := range companies {
		mustExec(s.t, s.pool, `INSERT INTO privacy_notice_version_companies (version_id, company_id) VALUES ($1, $2)`, id, c)
	}
}

// useCategories replaces the categories of a draft.
func (s *submitEnv) useCategories(id string, categories ...string) {
	s.t.Helper()
	if categories == nil {
		categories = []string{} // an empty list clears the categories; a nil list leaves them unchanged
	}
	if _, err := s.svc.UpdateVersion(s.as(s.hr), id, privacynotice.UpdateVersionInput{CategoryIDs: categories}); err != nil {
		s.t.Fatalf("set categories: %v", err)
	}
}

func hashOf(title, body string) string {
	sum := sha256.Sum256([]byte(title + "\x00" + body))
	return hex.EncodeToString(sum[:])
}

type stepRow struct {
	order      int
	permission string
	escalation string
	limit      int
	status     string
	hasDue     bool
	author     string
}

func (s *submitEnv) steps(versionID string, round int) []stepRow {
	s.t.Helper()
	rows, err := s.pool.Query(context.Background(), `SELECT step_order, approver_permission, COALESCE(escalation_permission, ''),
		COALESCE(time_limit_hours, 0), status::text, due_at IS NOT NULL, author_account_id
		FROM privacy_notice_steps WHERE version_id = $1 AND round = $2 ORDER BY step_order`, versionID, round)
	if err != nil {
		s.t.Fatal(err)
	}
	defer rows.Close()
	var out []stepRow
	for rows.Next() {
		var r stepRow
		if err := rows.Scan(&r.order, &r.permission, &r.escalation, &r.limit, &r.status, &r.hasDue, &r.author); err != nil {
			s.t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

func (s *submitEnv) noticesOf(account string) (titles, messages, links []string) {
	s.t.Helper()
	rows, err := s.pool.Query(context.Background(), `SELECT title, message, COALESCE(link, '') FROM notifications WHERE account_id = $1 ORDER BY created_at`, account)
	if err != nil {
		s.t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var title, message, link string
		if err := rows.Scan(&title, &message, &link); err != nil {
			s.t.Fatal(err)
		}
		titles, messages, links = append(titles, title), append(messages, message), append(links, link)
	}
	return titles, messages, links
}

func appDetails(t *testing.T, err error) map[string]any {
	t.Helper()
	var app *httpx.AppError
	if !errors.As(err, &app) {
		t.Fatalf("error = %v, want an AppError", err)
	}
	details, _ := app.Details.(map[string]any)
	return details
}

// P-AC2: a submit moves the DRAFT to IN_REVIEW and copies the three steps of the effective workflow version, all
// WAITING, each with its key, escalation key, time limit, and the author. Only step 1 has a due time. The hash is
// the SHA-256 of the title and the body; the number is 1 at the first submit.
func TestSubmitCopiesTheThreeStepsAndFixesTheHash_PAC2(t *testing.T) {
	s := newSubmitEnv(t)
	v := s.ready("Aviso Privasi")

	got := s.mustSubmit(v.ID)

	if got.Status != "IN_REVIEW" || got.VersionNo == nil || *got.VersionNo != 1 || got.SubmitRound != 1 {
		t.Fatalf("version = %s no %v round %d, want IN_REVIEW number 1 round 1", got.Status, got.VersionNo, got.SubmitRound)
	}
	if got.ContentHash == nil || *got.ContentHash != hashOf("Aviso Privasi", "Isi Aviso Privasi") {
		t.Fatalf("content hash = %v, want sha256 of title NUL body %s", got.ContentHash, hashOf("Aviso Privasi", "Isi Aviso Privasi"))
	}
	if got.Material == nil || got.SubmittedAt == nil {
		t.Fatalf("material %v submitted_at %v, want both set", got.Material, got.SubmittedAt)
	}
	if wf := queryString(t, s.pool, `SELECT workflow_version_id FROM privacy_notice_versions WHERE id = $1`, v.ID); wf != s.workflow {
		t.Fatalf("workflow version = %s, want %s", wf, s.workflow)
	}
	want := []stepRow{
		{1, secKey, "company:access:all", 72, "WAITING", true, "hr"},
		{2, legalKey, "company:access:all", 72, "WAITING", false, "hr"},
		{3, boardKey, "company:access:all", 72, "WAITING", false, "hr"},
	}
	steps := s.steps(v.ID, 1)
	if len(steps) != 3 {
		t.Fatalf("steps = %+v, want 3", steps)
	}
	for i := range want {
		if steps[i] != want[i] {
			t.Fatalf("step %d = %+v, want %+v", i+1, steps[i], want[i])
		}
	}
	// due_at of step 1 is the database time plus the limit of 72 hours.
	if n := queryInt(t, s.pool, `SELECT count(*)::int FROM privacy_notice_steps WHERE version_id = $1 AND step_order = 1
		AND due_at BETWEEN now() + interval '71 hours' AND now() + interval '72 hours 1 minute'`, v.ID); n != 1 {
		t.Fatal("step 1 due_at is not about 72 hours ahead")
	}
	if n := s.activityLines("UPDATE", v.ID); n != 1 {
		t.Fatalf("submit activity lines = %d, want 1 (S02)", n)
	}
}

// P-AC6: a step with no active holder answers 422 WORKFLOW_STEP_NO_APPROVER and names the step. The version stays a
// DRAFT with no number, no steps, no request row, and no job; the counter does not move. The author never counts as
// the holder of a step (P-AC4 would block its decision).
func TestSubmitRefusesAStepWithNoHolder_PAC6(t *testing.T) {
	s := newSubmitEnv(t)
	mustExec(t, s.pool, `UPDATE accounts SET status = 'SUSPENDED' WHERE id = 'legal1'`)
	v := s.ready("Tanpa legal")

	_, err := s.submit(v.ID)

	wantApp(t, err, 422, "WORKFLOW_STEP_NO_APPROVER")
	if d := appDetails(t, err); d["step_order"] != 2 {
		t.Fatalf("details = %v, want step_order 2 (Legal)", d)
	}
	assertStillDraft(t, s, v.ID)

	// The author alone holds the legal key: still no holder.
	mustExec(t, s.pool, `UPDATE accounts SET status = 'ACTIVE' WHERE id = 'legal1'`)
	mustExec(t, s.pool, `DELETE FROM account_companies WHERE account_id = 'legal1'`)
	mustExec(t, s.pool, `UPDATE roles SET permissions = '{}' WHERE id = 'role-legal1'`)
	mustExec(t, s.pool, `UPDATE roles SET permissions = permissions || ARRAY[$1]::text[] WHERE id = 'pnv-role'`, legalKey)
	// scoped-a shares the role pnv-role and has company A in its list: it would be a holder, so it must not be ACTIVE.
	mustExec(t, s.pool, `UPDATE accounts SET status = 'SUSPENDED' WHERE id = 'scoped-a'`)
	_, err = s.submit(v.ID)
	wantApp(t, err, 422, "WORKFLOW_STEP_NO_APPROVER")
	assertStillDraft(t, s, v.ID)
}

func assertStillDraft(t *testing.T, s *submitEnv, id string) {
	t.Helper()
	var status string
	var no *int
	if err := s.pool.QueryRow(context.Background(), `SELECT status::text, version_no FROM privacy_notice_versions WHERE id = $1`, id).Scan(&status, &no); err != nil {
		t.Fatal(err)
	}
	if status != "DRAFT" || no != nil {
		t.Fatalf("version = %s number %v, want DRAFT with no number", status, no)
	}
	for table, want := range map[string]int{"privacy_notice_steps": 0, "privacy_notice_requests": 0} {
		if n := queryInt(t, s.pool, `SELECT count(*)::int FROM `+table); n != want {
			t.Fatalf("%s has %d rows, want %d after a refused submit", table, n, want)
		}
	}
	if n := queryInt(t, s.pool, `SELECT count(*)::int FROM river_job WHERE kind LIKE 'privacy_notice_%'`); n != 0 {
		t.Fatalf("jobs = %d, want 0 after a refused submit", n)
	}
	if n := queryInt(t, s.pool, `SELECT last_no FROM privacy_notice_counter`); n != 0 {
		t.Fatalf("counter = %d, want 0 after a refused submit", n)
	}
}

// P-AC7: with the material categories NEW_PURPOSE and NEW_RECIPIENT and an earlier published version for the company,
// a version with WORDING_ONLY is not material and one with NEW_PURPOSE is.
func TestSubmitMaterialFollowsTheCategoriesWhenAnEarlierVersionExists_PAC7(t *testing.T) {
	s := newSubmitEnv(t)
	s.publishedFor(900, s.companyA)

	minor := s.ready("Kecil")
	s.useCategories(minor.ID, s.catWording)
	material := s.ready("Besar")
	s.useCategories(material.ID, s.catPurpose, s.catWording)

	if got := s.mustSubmit(minor.ID); got.Material == nil || *got.Material {
		t.Fatalf("WORDING_ONLY version material = %v, want false", got.Material)
	}
	if got := s.mustSubmit(material.ID); got.Material == nil || !*got.Material {
		t.Fatalf("NEW_PURPOSE version material = %v, want true", got.Material)
	}
}

// P-AC8: with no published version for the companies of the audience, the version is material, also with only
// WORDING_ONLY. A published version of another company does not count.
func TestSubmitFirstVersionOfTheAudienceIsAlwaysMaterial_PAC8(t *testing.T) {
	s := newSubmitEnv(t)
	s.publishedFor(900, s.companyB)
	v := s.ready("Pertama")
	s.useCategories(v.ID, s.catWording)

	got := s.mustSubmit(v.ID)

	if got.Material == nil || !*got.Material {
		t.Fatalf("material = %v, want true: no earlier published version for company A", got.Material)
	}
}

// P-AC8 (control): when the setting lists no material code, only the first-version rule can make a version material.
func TestSubmitMaterialNeedsAListedCategory_PAC7(t *testing.T) {
	s := newSubmitEnv(t)
	s.publishedFor(900, s.companyA)
	s.setMaterialCategories("LONGER_RETENTION")
	v := s.ready("Tidak terdaftar") // category NEW_PURPOSE is not listed now

	got := s.mustSubmit(v.ID)

	if got.Material == nil || *got.Material {
		t.Fatalf("material = %v, want false: NEW_PURPOSE is not in the setting", got.Material)
	}
}

// P-AC9: a draft with no category answers 422 and stays a DRAFT with nothing written.
func TestSubmitRefusesADraftWithNoCategory_PAC9(t *testing.T) {
	s := newSubmitEnv(t)
	v := s.ready("Tanpa kategori")
	s.useCategories(v.ID)

	_, err := s.submit(v.ID)

	wantApp(t, err, 422, "")
	assertStillDraft(t, s, v.ID)
}

// A key that is not a UUID answers 422 before any lock or write.
func TestSubmitRefusesABadIdempotencyKey_PAC34(t *testing.T) {
	s := newSubmitEnv(t)
	v := s.ready("Kunci")

	// uuid.Parse also accepts the braces form, the urn form, and 32 hex digits; cleanKey keeps the 36-character form only
	// (review qc05-F1).
	canonical := uuid.NewString()
	for _, key := range []string{"", "not-a-uuid", strings.Repeat("a", 65), "{" + canonical + "}", "urn:uuid:" + canonical,
		strings.ReplaceAll(canonical, "-", "")} {
		_, err := s.svc.SubmitVersion(s.as(s.hr), v.ID, privacynotice.SubmitInput{IdempotencyKey: key})
		wantApp(t, err, 422, "")
	}
	assertStillDraft(t, s, v.ID)
}

// BR1: the number is assigned at the first submit and grows by one with no gap. A draft that is deleted before its
// submit never used a number. A draft that came back from a reject keeps its number and starts round 2 at step 1.
func TestSubmitAssignsNumbersWithoutGapAndKeepsItAfterAReject_PAC2(t *testing.T) {
	s := newSubmitEnv(t)
	first := s.ready("Satu")
	dropped := s.ready("Dibuang")
	if err := s.svc.DeleteVersion(s.as(s.hr), dropped.ID); err != nil {
		t.Fatal(err)
	}
	second := s.ready("Dua")

	if no := *s.mustSubmit(first.ID).VersionNo; no != 1 {
		t.Fatalf("first number = %d, want 1", no)
	}
	if no := *s.mustSubmit(second.ID).VersionNo; no != 2 {
		t.Fatalf("second number = %d, want 2 (a deleted draft takes none)", no)
	}

	// Simulate the reject of T25: step 1 rejected, the rest skipped, the version back to DRAFT.
	mustExec(t, s.pool, `UPDATE privacy_notice_steps SET status = 'REJECTED', decided_by = 'sec1', decided_at = now(), updated_at = now()
		WHERE version_id = $1 AND step_order = 1`, first.ID)
	mustExec(t, s.pool, `UPDATE privacy_notice_steps SET status = 'SKIPPED', updated_at = now() WHERE version_id = $1 AND step_order > 1`, first.ID)
	mustExec(t, s.pool, `UPDATE privacy_notice_versions SET status = 'DRAFT', updated_at = now() WHERE id = $1`, first.ID)

	again := s.mustSubmit(first.ID)

	if *again.VersionNo != 1 || again.SubmitRound != 2 || again.Status != "IN_REVIEW" {
		t.Fatalf("resubmit = number %d round %d %s, want number 1 round 2 IN_REVIEW", *again.VersionNo, again.SubmitRound, again.Status)
	}
	round2 := s.steps(first.ID, 2)
	if len(round2) != 3 || round2[0].status != "WAITING" || !round2[0].hasDue || round2[1].hasDue {
		t.Fatalf("round 2 steps = %+v, want 3 WAITING steps and a due time on step 1 only", round2)
	}
	if n := len(s.steps(first.ID, 1)); n != 3 {
		t.Fatalf("round 1 steps = %d, want the 3 old rows kept", n)
	}
	third := s.ready("Tiga")
	if no := *s.mustSubmit(third.ID).VersionNo; no != 3 {
		t.Fatalf("third number = %d, want 3: a resubmit takes no new number", no)
	}
}

// A version that is not a DRAFT answers 409 NOT_DRAFT with a new key, and the counter does not move.
func TestSubmitRefusesAVersionThatIsNotADraft_PAC2(t *testing.T) {
	s := newSubmitEnv(t)
	v := s.ready("Sudah diajukan")
	s.mustSubmit(v.ID)

	_, err := s.submit(v.ID)

	wantApp(t, err, 409, "NOT_DRAFT")
	if n := queryInt(t, s.pool, `SELECT last_no FROM privacy_notice_counter`); n != 1 {
		t.Fatalf("counter = %d, want 1", n)
	}
	if n := len(s.steps(v.ID, 2)); n != 0 {
		t.Fatalf("round 2 has %d steps after a refused submit, want 0", n)
	}
}

// BR18: a version whose audience holds a company outside the access list answers 404 on a submit.
func TestSubmitOfAVersionOutOfScopeIsNotFound_PAC11(t *testing.T) {
	s := newSubmitEnv(t)
	v := s.draft("Dua perusahaan", s.companyA, s.companyB)

	_, err := s.svc.SubmitVersion(s.as(s.scopedA), v.ID, privacynotice.SubmitInput{IdempotencyKey: uuid.NewString()})

	wantApp(t, err, 404, "")
	assertStillDraft(t, s, v.ID)
}

// P-AC34: the same key and the same version make one transition and return the same version; the second call
// changes nothing. The same key for another version is a reuse and answers 409 IDEMPOTENCY_KEY_REUSED.
func TestSubmitIsIdempotentPerKey_PAC34(t *testing.T) {
	s := newSubmitEnv(t)
	v := s.ready("Idempoten")
	other := s.ready("Lain")
	key := uuid.NewString()

	first, err := s.svc.SubmitVersion(s.as(s.hr), v.ID, privacynotice.SubmitInput{IdempotencyKey: key})
	if err != nil {
		t.Fatal(err)
	}
	replay, err := s.svc.SubmitVersion(s.as(s.hr), v.ID, privacynotice.SubmitInput{IdempotencyKey: strings.ToUpper(key)})
	if err != nil {
		t.Fatalf("replay = %v, want success", err)
	}

	if replay.ID != first.ID || *replay.VersionNo != *first.VersionNo || replay.SubmitRound != 1 {
		t.Fatalf("replay = %+v, want the first result (round 1)", replay)
	}
	if n := len(s.steps(v.ID, 1)); n != 3 || len(s.steps(v.ID, 2)) != 0 {
		t.Fatalf("steps after the replay: round 1 %d, round 2 %d, want 3 and 0", n, len(s.steps(v.ID, 2)))
	}
	if n := queryInt(t, s.pool, `SELECT count(*)::int FROM privacy_notice_requests`); n != 1 {
		t.Fatalf("request rows = %d, want 1", n)
	}
	if n := queryInt(t, s.pool, `SELECT count(*)::int FROM river_job WHERE kind = 'privacy_notice_step_escalation'`); n != 1 {
		t.Fatalf("escalation jobs = %d, want 1", n)
	}
	titles, _, _ := s.noticesOf("sec1")
	if len(titles) != 1 {
		t.Fatalf("notifications of sec1 = %d, want 1 (the replay sends none)", len(titles))
	}

	_, err = s.svc.SubmitVersion(s.as(s.hr), other.ID, privacynotice.SubmitInput{IdempotencyKey: key})
	wantApp(t, err, 409, "IDEMPOTENCY_KEY_REUSED")
	if status := queryString(t, s.pool, `SELECT status::text FROM privacy_notice_versions WHERE id = $1`, other.ID); status != "DRAFT" {
		t.Fatalf("other version = %s, want it untouched", status)
	}
}

// P-AC34 and D13/D14: two parallel submits with one key make one transition; both calls return the version. Two
// parallel submits with different keys have one winner; the other answers 409 NOT_DRAFT.
func TestSubmitParallelCallsHaveOneEffect_PAC34(t *testing.T) {
	s := newSubmitEnv(t)

	same := s.ready("Paralel sama")
	key := uuid.NewString()
	results := runParallel(2, func() error {
		_, err := s.svc.SubmitVersion(s.as(s.hr), same.ID, privacynotice.SubmitInput{IdempotencyKey: key})
		return err
	})
	for _, err := range results {
		if err != nil {
			t.Fatalf("parallel submit with one key = %v, want both calls to succeed", err)
		}
	}
	if n := len(s.steps(same.ID, 1)); n != 3 || queryInt(t, s.pool, `SELECT submit_round FROM privacy_notice_versions WHERE id = $1`, same.ID) != 1 {
		t.Fatalf("one key made %d steps and a wrong round, want 3 and round 1", n)
	}

	diff := s.ready("Paralel beda")
	results = runParallel(2, func() error {
		_, err := s.submit(diff.ID)
		return err
	})
	var failed, won int
	for _, err := range results {
		switch {
		case err == nil:
			won++
		default:
			wantApp(t, err, 409, "NOT_DRAFT")
			failed++
		}
	}
	if won != 1 || failed != 1 {
		t.Fatalf("two keys: %d won, %d failed, want 1 and 1", won, failed)
	}
	if n := len(s.steps(diff.ID, 1)); n != 3 || len(s.steps(diff.ID, 2)) != 0 {
		t.Fatalf("two keys made a wrong step set: round 1 %d", n)
	}
}

func runParallel(n int, fn func() error) []error {
	errs := make([]error, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = fn()
		}()
	}
	close(start)
	wg.Wait()
	return errs
}

// P-AC28: a submit notifies the holders of step 1 once each, from the effective template, with a link to the
// version, in the same transaction. The author and the holders of other steps get none. The escalation job is
// inserted with the submit and scheduled at the due time of step 1.
func TestSubmitNotifiesTheHoldersOfStepOneAndSchedulesTheEscalation_PAC28(t *testing.T) {
	s := newSubmitEnv(t)
	v := s.ready("Kebijakan Baru")

	s.mustSubmit(v.ID)

	for _, holder := range []string{"sec1", "sec2"} {
		titles, messages, links := s.noticesOf(holder)
		if len(titles) != 1 {
			t.Fatalf("%s got %d notifications, want 1", holder, len(titles))
		}
		if titles[0] != "Peninjauan menunggu: Kebijakan Baru" || messages[0] != "hr@example.test mengajukan Kebijakan Baru. Langkah 1 menunggu." ||
			links[0] != "/privacy-notice/"+v.ID {
			t.Fatalf("%s notification = %q %q %q", holder, titles[0], messages[0], links[0])
		}
	}
	for _, other := range []string{"legal1", "board1", "hr"} {
		if titles, _, _ := s.noticesOf(other); len(titles) != 0 {
			t.Fatalf("%s got %d notifications, want none", other, len(titles))
		}
	}
	var scheduleOK bool
	var round, order int
	err := s.pool.QueryRow(context.Background(), `SELECT j.scheduled_at = st.due_at, (j.args->>'round')::int, (j.args->>'step_order')::int
		FROM river_job j JOIN privacy_notice_steps st ON st.version_id = j.args->>'version_id'
		 AND st.round = (j.args->>'round')::int AND st.step_order = (j.args->>'step_order')::int
		WHERE j.kind = 'privacy_notice_step_escalation' AND j.args->>'version_id' = $1`, v.ID).Scan(&scheduleOK, &round, &order)
	if err != nil {
		t.Fatalf("escalation job: %v", err)
	}
	if !scheduleOK || round != 1 || order != 1 {
		t.Fatalf("escalation job: scheduled at due %t, round %d, step %d, want true, 1, 1", scheduleOK, round, order)
	}
}

// A notification failure of the transaction rolls the submit back: the job and the rows are written with the
// version or not at all (J02). A template with no effective version makes the submit fail and leaves a DRAFT.
func TestSubmitRollsBackWhenTheTemplateIsMissing_PAC28(t *testing.T) {
	s := newSubmitEnv(t)
	mustExec(t, s.pool, `DELETE FROM template_versions WHERE template_key = 'privacy_notice.submitted'`)
	v := s.ready("Tanpa templat")

	_, err := s.submit(v.ID)

	if err == nil {
		t.Fatal("submit with no template = nil, want an error")
	}
	assertStillDraft(t, s, v.ID)
	if n := queryInt(t, s.pool, `SELECT count(*)::int FROM notifications`); n != 0 {
		t.Fatalf("notifications = %d, want 0 after the rollback", n)
	}
}

// L381: the first submit takes the counter lock (namespace 7_308_003). A transaction that holds it blocks the
// submit until it ends; then the submit assigns the number 1. A resubmit takes no counter lock.
func TestSubmitWaitsForTheCounterLock_PAC2(t *testing.T) {
	s := newSubmitEnv(t)
	v := s.ready("Kunci penghitung")
	holdLock(t, s, fmt.Sprintf(`SELECT pg_advisory_xact_lock(%d, 0)`, lockNamespaceCounter), func() <-chan error {
		return goSubmit(s, v.ID)
	}, func(err error) {
		if err != nil {
			t.Fatalf("submit after the counter lock ended = %v", err)
		}
		if no := queryInt(t, s.pool, `SELECT version_no FROM privacy_notice_versions WHERE id = $1`, v.ID); no != 1 {
			t.Fatalf("number = %d, want 1", no)
		}
	})

	// A resubmit keeps its number and must not wait for the counter.
	mustExec(t, s.pool, `UPDATE privacy_notice_versions SET status = 'DRAFT' WHERE id = $1`, v.ID)
	tx, err := s.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(context.Background(), fmt.Sprintf(`SELECT pg_advisory_xact_lock(%d, 0)`, lockNamespaceCounter)); err != nil {
		t.Fatal(err)
	}
	done := goSubmit(s, v.ID)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("resubmit while the counter lock is held = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a resubmit waited for the counter lock")
	}
}

// L475: the submit takes the idempotency lock (namespace 7_308_004, key "<account id>:<key>", key in lower case)
// before it reads the request row. A transaction that holds the lock blocks the submit until it ends.
func TestSubmitWaitsForTheIdempotencyLock_PAC34(t *testing.T) {
	s := newSubmitEnv(t)
	v := s.ready("Kunci idempotensi")
	key := uuid.NewString()
	holdLock(t, s, fmt.Sprintf(`SELECT pg_advisory_xact_lock(%d, hashtext('hr:%s'))`, lockNamespaceIdempotency, key), func() <-chan error {
		done := make(chan error, 1)
		go func() {
			_, err := s.svc.SubmitVersion(s.as(s.hr), v.ID, privacynotice.SubmitInput{IdempotencyKey: strings.ToUpper(key)})
			done <- err
		}()
		return done
	}, func(err error) {
		if err != nil {
			t.Fatalf("submit after the idempotency lock ended = %v", err)
		}
	})
}

func goSubmit(s *submitEnv, id string) <-chan error {
	done := make(chan error, 1)
	go func() {
		_, err := s.submit(id)
		done <- err
	}()
	return done
}

// holdLock runs lockSQL in a transaction, starts the call, checks that it does not finish while the lock is held,
// commits, and passes the result to check.
func holdLock(t *testing.T, s *submitEnv, lockSQL string, start func() <-chan error, check func(error)) {
	t.Helper()
	ctx := context.Background()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, lockSQL); err != nil {
		t.Fatal(err)
	}
	done := start()
	select {
	case err := <-done:
		t.Fatalf("the submit finished (%v) while the lock was held: it does not take this lock", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		check(err)
	case <-time.After(10 * time.Second):
		t.Fatal("the submit did not finish after the lock was released")
	}
}
