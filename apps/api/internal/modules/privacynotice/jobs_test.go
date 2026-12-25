package privacynotice_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/privacynotice"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// jobDeps is the process dependency set of the worker, with the fixed clock of the submit tests.
func (s *submitEnv) jobDeps() deps.Deps {
	return deps.Deps{
		Pool:   s.pool,
		Config: config.Config{BusinessTimeZone: "Asia/Jakarta"},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now:    func() time.Time { return submitClock },
	}
}

func (s *submitEnv) runPublishNotify(id string) error {
	s.t.Helper()
	w := privacynotice.NewPublishNotifyWorker(s.jobDeps())
	return w.Work(context.Background(), &river.Job[privacynotice.PublishNotifyArgs]{Args: privacynotice.PublishNotifyArgs{VersionID: id}})
}

func (s *submitEnv) runEscalation(id string, round, step int32) error {
	s.t.Helper()
	w := privacynotice.NewStepEscalationWorker(s.jobDeps())
	return w.Work(context.Background(), &river.Job[privacynotice.StepEscalationArgs]{
		Args: privacynotice.StepEscalationArgs{VersionID: id, Round: round, StepOrder: step},
	})
}

// publishedVersion inserts a PUBLISHED version for company A with no employee type, so every ACTIVE employee of the
// company is in the audience.
func (s *submitEnv) publishedVersion(title string) string {
	s.t.Helper()
	id := queryString(s.t, s.pool, `INSERT INTO privacy_notice_versions (version_no, title, body, status, submit_round, material, content_hash,
		author_account_id, submitted_at, published_at, workflow_version_id, updated_at)
		VALUES (1, $1, 'Isi', 'PUBLISHED', 1, true, repeat('c', 64), 'hr', now(), now(), $2, now()) RETURNING id`, title, s.workflow)
	mustExec(s.t, s.pool, `INSERT INTO privacy_notice_version_companies (version_id, company_id) VALUES ($1, $2)`, id, s.companyA)
	return id
}

// audience seeds `n` ACTIVE employees with accounts in company A, one SUSPENDED employee of company A, and one ACTIVE
// employee of company B. Only the first `n` belong to the audience.
func (s *submitEnv) audience(n int) {
	s.t.Helper()
	dbtest.TruncateCascade(s.t, s.pool, `TRUNCATE employees CASCADE`)
	s.t.Cleanup(func() { dbtest.TruncateCascade(s.t, s.pool, `TRUNCATE employees CASCADE`) })
	mustExec(s.t, s.pool, `INSERT INTO accounts (id, email, password, status, role_id, updated_at)
		SELECT 'aud-' || i, 'aud-' || i || '@example.test', 'x', 'ACTIVE'::"STATUS", 'pnv-role', now()
		FROM generate_series(1, $1::int + 2) AS i`, n)
	mustExec(s.t, s.pool, `INSERT INTO employees (employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		SELECT 'EMP20260101' || lpad(i::text, 4, '0'),
		       CASE WHEN i = $1::int + 2 THEN $3::text ELSE $2::text END,
		       'aud-' || i,
		       CASE WHEN i = $1::int + 1 THEN 'SUSPENDED' ELSE 'ACTIVE' END::employee_status,
		       'Karyawan Uji', '2026-01-01', now()
		FROM generate_series(1, $1::int + 2) AS i`, n, s.companyA, s.companyB)
}

func (s *submitEnv) publishNotices(title string) int {
	s.t.Helper()
	return queryInt(s.t, s.pool, `SELECT count(*)::int FROM notifications WHERE title = $1`, "Terbit: "+title)
}

// P-AC27: the publish job notifies each audience account once. 340 active employees of the audience get one
// notification each; a suspended employee and an employee of another company get none; a rerun sends none.
func TestPublishJobNotifiesEachAudienceAccountOnceAndARerunSendsNone_PAC27(t *testing.T) {
	s := newSubmitEnv(t)
	s.audience(340)
	id := s.publishedVersion("Kebijakan Baru")

	if err := s.runPublishNotify(id); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if n := s.publishNotices("Kebijakan Baru"); n != 340 {
		t.Fatalf("notifications after the first run = %d, want 340", n)
	}
	if n := queryInt(t, s.pool, `SELECT count(*)::int FROM privacy_notice_notices WHERE version_id = $1`, id); n != 340 {
		t.Fatalf("dedupe rows = %d, want 340", n)
	}
	if n := queryInt(t, s.pool, `SELECT count(DISTINCT account_id)::int FROM notifications WHERE title = 'Terbit: Kebijakan Baru'`); n != 340 {
		t.Fatalf("accounts notified = %d, want 340 (one each)", n)
	}
	for _, out := range []string{"aud-341", "aud-342"} {
		if titles, _, _ := s.noticesOf(out); len(titles) != 0 {
			t.Fatalf("%s got %d notifications, want none (not in the audience)", out, len(titles))
		}
	}
	if _, _, links := s.noticesOf("aud-1"); len(links) != 1 || links[0] != "/privacy-notice/"+id {
		t.Fatalf("aud-1 links = %v, want the version link", links)
	}

	if err := s.runPublishNotify(id); err != nil {
		t.Fatalf("rerun: %v", err)
	}
	if n := s.publishNotices("Kebijakan Baru"); n != 340 {
		t.Fatalf("notifications after the rerun = %d, want 340 (none new)", n)
	}
}

// P-AC27: a failed chunk rolls back its notices and its dedupe rows, the job returns the error so River retries,
// and the publication stays. The retry notifies the whole audience once.
func TestPublishJobFailureRetriesTheChunkAndKeepsThePublication_PAC27(t *testing.T) {
	s := newSubmitEnv(t)
	s.audience(5)
	id := s.publishedVersion("Gagal Dulu")
	mustExec(t, s.pool, `DELETE FROM template_versions WHERE template_key = 'privacy_notice.published'`)

	if err := s.runPublishNotify(id); err == nil {
		t.Fatal("run without a template = nil, want an error so that River retries")
	}

	if status := queryString(t, s.pool, `SELECT status::text FROM privacy_notice_versions WHERE id = $1`, id); status != "PUBLISHED" {
		t.Fatalf("status after the failed job = %s, want PUBLISHED (the publication never rolls back)", status)
	}
	if n := queryInt(t, s.pool, `SELECT count(*)::int FROM privacy_notice_notices WHERE version_id = $1`, id); n != 0 {
		t.Fatalf("dedupe rows after the failed chunk = %d, want 0 (rolled back with the chunk)", n)
	}
	if n := queryInt(t, s.pool, `SELECT count(*)::int FROM notifications`); n != 0 {
		t.Fatalf("notifications after the failed chunk = %d, want 0", n)
	}

	mustExec(t, s.pool, `INSERT INTO template_versions (template_key, title, body, effective_from, updated_at)
		VALUES ('privacy_notice.published', 'Terbit: {subject}', 'Aviso {subject} terbit.', '2026-01-01', now())`)
	if err := s.runPublishNotify(id); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if n := s.publishNotices("Gagal Dulu"); n != 5 {
		t.Fatalf("notifications after the retry = %d, want 5", n)
	}
}

// The job ends with no notification for a version that is not PUBLISHED or does not exist.
func TestPublishJobIgnoresAVersionThatIsNotPublished_PAC27(t *testing.T) {
	s := newSubmitEnv(t)
	s.audience(3)
	draft := s.ready("Masih Draf").ID

	if err := s.runPublishNotify(draft); err != nil {
		t.Fatalf("draft: %v", err)
	}
	if err := s.runPublishNotify("no-such-version"); err != nil {
		t.Fatalf("missing version: %v", err)
	}
	if n := queryInt(t, s.pool, `SELECT count(*)::int FROM notifications`); n != 0 {
		t.Fatalf("notifications = %d, want none", n)
	}
}

// J06: a payload that no retry can fix is cancelled, not retried.
func TestJobsCancelAPayloadThatNoRetryCanFix_PAC27_PAC28(t *testing.T) {
	s := newSubmitEnv(t)
	var cancel *rivertype.JobCancelError

	if err := s.runPublishNotify(""); !errors.As(err, &cancel) {
		t.Fatalf("publish notify with no version id = %v, want a cancel error", err)
	}
	for _, args := range []privacynotice.StepEscalationArgs{
		{VersionID: "", Round: 1, StepOrder: 1},
		{VersionID: "v", Round: 0, StepOrder: 1},
		{VersionID: "v", Round: 1, StepOrder: 0},
		{VersionID: "v", Round: 1, StepOrder: 11},
	} {
		if err := s.runEscalation(args.VersionID, args.Round, args.StepOrder); !errors.As(err, &cancel) {
			t.Fatalf("escalation %+v = %v, want a cancel error", args, err)
		}
	}
}

// pastDue moves the due time of a step into the past.
func (s *submitEnv) pastDue(id string, step int) {
	s.t.Helper()
	mustExec(s.t, s.pool, `UPDATE privacy_notice_steps SET due_at = now() - interval '1 hour' WHERE version_id = $1 AND round = 1 AND step_order = $2`, id, step)
}

// P-AC28: after the time limit the holders of the escalation key get one notification, whatever the number of runs.
// Before the limit, and after a decision, the job notifies nobody.
func TestEscalationNotifiesTheEscalationKeyOnceAfterTheLimit_PAC28(t *testing.T) {
	s := newSubmitEnv(t)
	s.holder("esc1", rbac.CompanyAccessAll)
	id := s.inReview("Terlambat")

	if err := s.runEscalation(id, 1, 1); err != nil {
		t.Fatalf("run before the limit: %v", err)
	}
	if titles, _, _ := s.noticesOf("esc1"); len(titles) != 0 {
		t.Fatalf("esc1 notices before the limit = %d, want none", len(titles))
	}

	s.pastDue(id, 1)
	for run := 1; run <= 2; run++ {
		if err := s.runEscalation(id, 1, 1); err != nil {
			t.Fatalf("run %d after the limit: %v", run, err)
		}
	}

	titles, messages, links := s.noticesOf("esc1")
	if len(titles) != 1 || titles[0] != "Terlambat: Terlambat" || messages[0] != "Langkah 1 dari hr@example.test terlambat." || links[0] != "/privacy-notice/"+id {
		t.Fatalf("esc1 notices = %q %q %q, want exactly one escalation notice", titles, messages, links)
	}
	if titles, _, _ := s.noticesOf("hr"); len(titles) != 0 {
		t.Fatalf("the author got %d escalation notices, want none", len(titles))
	}
	if n := queryInt(t, s.pool, `SELECT count(*)::int FROM privacy_notice_steps WHERE version_id = $1 AND escalated_at IS NOT NULL`, id); n != 1 {
		t.Fatalf("escalated steps = %d, want 1", n)
	}
}

// P-AC28: a step that a reviewer already decided does not escalate, even when its time limit has passed.
func TestEscalationIgnoresADecidedStep_PAC28(t *testing.T) {
	s := newSubmitEnv(t)
	s.holder("esc1", rbac.CompanyAccessAll)
	id := s.inReview("Sudah Diputuskan")
	s.pastDue(id, 1)
	s.mustApprove(sec1, id)

	if err := s.runEscalation(id, 1, 1); err != nil {
		t.Fatal(err)
	}
	if titles, _, _ := s.noticesOf("esc1"); len(titles) != 0 {
		t.Fatalf("esc1 notices for a decided step = %d, want none", len(titles))
	}
	if n := queryInt(t, s.pool, `SELECT count(*)::int FROM privacy_notice_steps WHERE version_id = $1 AND escalated_at IS NOT NULL`, id); n != 0 {
		t.Fatalf("escalated steps = %d, want 0", n)
	}
}

// P-AC28: a later step is not current while an earlier step waits, so it does not escalate.
func TestEscalationIgnoresAStepThatIsNotCurrent_PAC28(t *testing.T) {
	s := newSubmitEnv(t)
	s.holder("esc1", rbac.CompanyAccessAll)
	id := s.inReview("Belum Giliran")
	s.pastDue(id, 2)

	if err := s.runEscalation(id, 1, 2); err != nil {
		t.Fatal(err)
	}
	if titles, _, _ := s.noticesOf("esc1"); len(titles) != 0 {
		t.Fatalf("esc1 notices for a step that is not current = %d, want none", len(titles))
	}
}
