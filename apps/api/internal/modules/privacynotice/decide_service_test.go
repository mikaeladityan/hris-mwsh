package privacynotice_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/privacynotice"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// reviewer is the request user of an account that holds the keys.
func reviewer(id string, perms ...string) auth.User {
	return auth.User{ID: id, Email: id + "@example.test", Perms: append([]string{rbac.PrivacyNoticeRead}, perms...)}
}

func (s *submitEnv) approve(user auth.User, id string) (privacynotice.Version, error) {
	return s.svc.ApproveStep(s.as(user), id)
}

func (s *submitEnv) reject(user auth.User, id, reason string) (privacynotice.Version, error) {
	return s.svc.RejectStep(s.as(user), id, reason)
}

func (s *submitEnv) mustApprove(user auth.User, id string) privacynotice.Version {
	s.t.Helper()
	v, err := s.approve(user, id)
	if err != nil {
		s.t.Fatalf("approve %s as %s: %v", id, user.ID, err)
	}
	return v
}

// inReview makes a draft for company A, submits it as `hr`, and returns its id.
func (s *submitEnv) inReview(title string) string {
	s.t.Helper()
	return s.mustSubmit(s.ready(title).ID).ID
}

func (s *submitEnv) stepStatuses(id string, round int) []string {
	s.t.Helper()
	var out []string
	for _, st := range s.steps(id, round) {
		out = append(out, st.status)
	}
	return out
}

func (s *submitEnv) decisions(id string) (rows []string) {
	s.t.Helper()
	res, err := s.pool.Query(context.Background(), `SELECT round || ':' || step_order || ':' || actor_account_id || ':' || decision::text || ':' || COALESCE(reason, '')
		FROM privacy_notice_decisions WHERE version_id = $1 ORDER BY decided_at, step_order`, id)
	if err != nil {
		s.t.Fatal(err)
	}
	defer res.Close()
	for res.Next() {
		var row string
		if err := res.Scan(&row); err != nil {
			s.t.Fatal(err)
		}
		rows = append(rows, row)
	}
	return rows
}

func sameList(got, want []string) bool { return strings.Join(got, ",") == strings.Join(want, ",") }

var (
	sec1   = reviewer("sec1", rbac.PrivacyNoticeReviewSecurity)
	sec2   = reviewer("sec2", rbac.PrivacyNoticeReviewSecurity)
	legal1 = reviewer("legal1", rbac.PrivacyNoticeReviewLegal)
	board1 = reviewer("board1", rbac.PrivacyNoticeApprove)
)

// P-AC3: Legal rejects with a reason after Security approved. The version is a DRAFT, step 2 is REJECTED and step 3
// SKIPPED, the reason is stored, HR can edit, and a new submit starts a new round at step 1 with the same number.
func TestRejectReturnsTheVersionToDraftAndANewSubmitStartsAtStepOne_PAC3(t *testing.T) {
	s := newSubmitEnv(t)
	id := s.inReview("Ditolak legal")
	s.mustApprove(sec1, id)

	got, err := s.reject(legal1, id, "  Pasal 3 kurang jelas  ")
	if err != nil {
		t.Fatal(err)
	}

	if got.Status != "DRAFT" || got.VersionNo == nil || *got.VersionNo != 1 {
		t.Fatalf("version = %s number %v, want DRAFT keeping number 1", got.Status, got.VersionNo)
	}
	if st := s.stepStatuses(id, 1); !sameList(st, []string{"APPROVED", "REJECTED", "SKIPPED"}) {
		t.Fatalf("round 1 steps = %v, want APPROVED, REJECTED, SKIPPED", st)
	}
	want := []string{"1:1:sec1:APPROVED:", "1:2:legal1:REJECTED:Pasal 3 kurang jelas"}
	if rows := s.decisions(id); !sameList(rows, want) {
		t.Fatalf("decisions = %v, want %v", rows, want)
	}
	if _, err := s.svc.UpdateVersion(s.as(s.hr), id, privacynotice.UpdateVersionInput{Body: ptr("Isi diperbaiki")}); err != nil {
		t.Fatalf("edit after a reject = %v, want success (it is a draft again)", err)
	}

	again := s.mustSubmit(id)

	if again.SubmitRound != 2 || *again.VersionNo != 1 {
		t.Fatalf("resubmit = round %d number %d, want round 2 number 1", again.SubmitRound, *again.VersionNo)
	}
	if st := s.stepStatuses(id, 2); !sameList(st, []string{"WAITING", "WAITING", "WAITING"}) {
		t.Fatalf("round 2 steps = %v, want three WAITING steps (step 1 is current again)", st)
	}
	// Step 3 of round 1 is skipped, never approved: the board cannot decide round 2 before steps 1 and 2.
	if _, err := s.approve(board1, id); err == nil {
		t.Fatal("the board approved step 3 of round 2 before steps 1 and 2")
	}
}

// A reject needs a reason: an empty or blank reason answers 422, one of 501 characters too. Nothing changes.
func TestRejectNeedsAReason_PAC3(t *testing.T) {
	s := newSubmitEnv(t)
	id := s.inReview("Tanpa alasan")

	for _, reason := range []string{"", "   ", strings.Repeat("a", 501), "a\x00b"} {
		_, err := s.reject(sec1, id, reason)
		wantApp(t, err, 422, "")
	}

	if st := s.stepStatuses(id, 1); !sameList(st, []string{"WAITING", "WAITING", "WAITING"}) {
		t.Fatalf("steps = %v, want all WAITING after the refused rejects", st)
	}
	if rows := s.decisions(id); len(rows) != 0 {
		t.Fatalf("decisions = %v, want none", rows)
	}
}

// P-AC4: the author holds the key of step 1 and decides it: 403 SELF_APPROVAL, for an approve and a reject. The step
// stays WAITING and no decision row exists.
func TestAuthorCannotDecideItsOwnVersion_PAC4(t *testing.T) {
	s := newSubmitEnv(t)
	id := s.inReview("Sendiri")
	// The author sees every company (the all scope), so the 404 of the scope check does not hide the version.
	author := reviewer("hr", rbac.PrivacyNoticeReviewSecurity, rbac.CompanyAccessAll)

	_, err := s.approve(author, id)
	wantApp(t, err, 403, "SELF_APPROVAL")
	_, err = s.reject(author, id, "alasan")
	wantApp(t, err, 403, "SELF_APPROVAL")

	if st := s.stepStatuses(id, 1); !sameList(st, []string{"WAITING", "WAITING", "WAITING"}) {
		t.Fatalf("steps = %v, want all WAITING", st)
	}
	if rows := s.decisions(id); len(rows) != 0 {
		t.Fatalf("decisions = %v, want none", rows)
	}
}

// BR4: an account that holds no key of the current step answers 403, also when it holds the key of a later step. The
// holder of the escalation key decides only after the due time.
func TestOnlyTheHolderOfTheCurrentStepKeyDecides_PAC4(t *testing.T) {
	s := newSubmitEnv(t)
	id := s.inReview("Pemegang kunci")

	_, err := s.approve(board1, id) // holds the key of step 3, not step 1
	wantApp(t, err, 403, "")
	_, err = s.approve(legal1, id)
	wantApp(t, err, 403, "")
	s.holder("nobody", rbac.PrivacyNoticeRead) // an account in scope with no review key
	_, err = s.approve(reviewer("nobody"), id)
	wantApp(t, err, 403, "")

	s.holder("esc1", rbac.CompanyAccessAll)
	escalation := reviewer("esc1", rbac.CompanyAccessAll)
	mustExec(t, s.pool, `UPDATE privacy_notice_steps SET due_at = '2027-01-01' WHERE version_id = $1 AND step_order = 1`, id)
	_, err = s.approve(escalation, id)
	wantApp(t, err, 403, "") // the clock is 2026-12-23: the step is not past due

	mustExec(t, s.pool, `UPDATE privacy_notice_steps SET due_at = '2026-12-22' WHERE version_id = $1 AND step_order = 1`, id)
	if _, err := s.approve(escalation, id); err != nil {
		t.Fatalf("the escalation holder after the due time = %v, want success", err)
	}
	if rows := s.decisions(id); !sameList(rows, []string{"1:1:esc1:APPROVED:"}) {
		t.Fatalf("decisions = %v, want the escalation holder's approval", rows)
	}
}

// P-AC5: two holders approve and reject the same step in parallel. One wins; the other answers 409 STEP_NOT_CURRENT.
// Exactly one decision row exists and the state matches the winner.
func TestParallelApproveAndRejectHaveOneWinner_PAC5(t *testing.T) {
	s := newSubmitEnv(t)
	id := s.inReview("Balapan keputusan")

	var approved, rejected bool
	results := make([]error, 2)
	done := make(chan struct{}, 2)
	start := make(chan struct{})
	go func() {
		<-start
		_, err := s.approve(sec1, id)
		results[0], approved = err, err == nil
		done <- struct{}{}
	}()
	go func() {
		<-start
		_, err := s.reject(sec2, id, "tidak setuju")
		results[1], rejected = err, err == nil
		done <- struct{}{}
	}()
	close(start)
	<-done
	<-done

	if approved == rejected {
		t.Fatalf("approve %v and reject %v: want exactly one winner", results[0], results[1])
	}
	loser := results[0]
	if approved {
		loser = results[1]
	}
	wantApp(t, loser, 409, "STEP_NOT_CURRENT")
	rows := s.decisions(id)
	if len(rows) != 1 {
		t.Fatalf("decisions = %v, want exactly one", rows)
	}
	status := queryString(t, s.pool, `SELECT status::text FROM privacy_notice_versions WHERE id = $1`, id)
	if approved && (status != "IN_REVIEW" || !sameList(s.stepStatuses(id, 1), []string{"APPROVED", "WAITING", "WAITING"})) {
		t.Fatalf("approve won but the version is %s with steps %v", status, s.stepStatuses(id, 1))
	}
	if rejected && (status != "DRAFT" || !sameList(s.stepStatuses(id, 1), []string{"REJECTED", "SKIPPED", "SKIPPED"})) {
		t.Fatalf("reject won but the version is %s with steps %v", status, s.stepStatuses(id, 1))
	}
}

// P-AC5, P-AC10: a decision on a version that is not in review answers 409 STEP_NOT_CURRENT, and so does a second
// holder of a step that already closed (it is 409, not 403, because the step it meant is no longer current). A
// decision on an unknown version is 404.
func TestDecisionOnAVersionNotInReviewIsRefused_PAC5(t *testing.T) {
	s := newSubmitEnv(t)
	draft := s.ready("Masih draf")

	_, err := s.approve(sec1, draft.ID)
	wantApp(t, err, 409, "STEP_NOT_CURRENT")
	_, err = s.reject(sec1, draft.ID, "alasan")
	wantApp(t, err, 409, "STEP_NOT_CURRENT")
	_, err = s.approve(sec1, "no-such-version")
	wantApp(t, err, 404, "")

	id := s.inReview("Satu kali")
	s.mustApprove(sec1, id)
	_, err = s.approve(sec2, id) // step 1 is closed; sec2 holds its key, but step 2 is current now
	wantApp(t, err, 409, "STEP_NOT_CURRENT")
	if rows := s.decisions(id); len(rows) != 1 {
		t.Fatalf("decisions = %v, want 1", rows)
	}
}

// P-AC10, P-AC33: the last approval publishes in one transaction. The version is PUBLISHED with the published time;
// the hash is the one of the submit; an edit answers 409; a direct change of the text is refused by the database; the
// decision rows are append-only: an update or a delete is refused. The publication job is inserted with the commit.
func TestLastApprovalPublishesAndFixesTheText_PAC10_PAC33(t *testing.T) {
	s := newSubmitEnv(t)
	id := s.inReview("Terbit")
	hashAtSubmit := queryString(t, s.pool, `SELECT content_hash FROM privacy_notice_versions WHERE id = $1`, id)

	s.mustApprove(sec1, id)
	s.mustApprove(legal1, id)
	if status := queryString(t, s.pool, `SELECT status::text FROM privacy_notice_versions WHERE id = $1`, id); status != "IN_REVIEW" {
		t.Fatalf("status after two approvals = %s, want IN_REVIEW", status)
	}
	got := s.mustApprove(board1, id)

	if got.Status != "PUBLISHED" || got.PublishedAt == nil {
		t.Fatalf("version = %s published_at %v, want PUBLISHED with a time", got.Status, got.PublishedAt)
	}
	if got.ContentHash == nil || *got.ContentHash != hashAtSubmit || *got.ContentHash != hashOf("Terbit", "Isi Terbit") {
		t.Fatalf("hash = %v, want the hash of the submit %s", got.ContentHash, hashAtSubmit)
	}
	if st := s.stepStatuses(id, 1); !sameList(st, []string{"APPROVED", "APPROVED", "APPROVED"}) {
		t.Fatalf("steps = %v, want all APPROVED", st)
	}
	_, err := s.svc.UpdateVersion(s.as(s.hr), id, privacynotice.UpdateVersionInput{Body: ptr("Ubah setelah terbit")})
	wantApp(t, err, 409, "NOT_DRAFT")
	if _, err := s.pool.Exec(context.Background(), `UPDATE privacy_notice_versions SET body = 'x' WHERE id = $1`, id); err == nil {
		t.Fatal("the database accepted a body change on a PUBLISHED version")
	}
	if n := queryInt(t, s.pool, `SELECT count(*)::int FROM river_job WHERE kind = 'privacy_notice_publish_notify' AND args->>'version_id' = $1`, id); n != 1 {
		t.Fatalf("publication jobs = %d, want 1", n)
	}

	want := []string{"1:1:sec1:APPROVED:", "1:2:legal1:APPROVED:", "1:3:board1:APPROVED:"}
	if rows := s.decisions(id); !sameList(rows, want) {
		t.Fatalf("decisions = %v, want %v (P-AC33)", rows, want)
	}
	if _, err := s.pool.Exec(context.Background(), `UPDATE privacy_notice_decisions SET reason = 'ubah' WHERE version_id = $1`, id); err == nil {
		t.Fatal("the database accepted an update of a decision row")
	}
	if _, err := s.pool.Exec(context.Background(), `DELETE FROM privacy_notice_decisions WHERE version_id = $1`, id); err == nil {
		t.Fatal("the database accepted a delete of a decision row")
	}
	_, err = s.approve(board1, id)
	wantApp(t, err, 409, "STEP_NOT_CURRENT")
	if n := queryInt(t, s.pool, `SELECT count(*)::int FROM river_job WHERE kind = 'privacy_notice_publish_notify'`); n != 1 {
		t.Fatalf("publication jobs after a refused second approval = %d, want 1", n)
	}
}

// P-AC28: an approval that is not the last notifies the holders of the next step once each, from the template of the
// step decision, starts the time limit of the next step, and inserts its escalation job. A reject and the publication
// notify the author.
func TestDecisionsNotifyTheNextHoldersAndTheAuthor_PAC28(t *testing.T) {
	s := newSubmitEnv(t)
	id := s.inReview("Pemberitahuan")

	s.mustApprove(sec1, id)

	titles, messages, links := s.noticesOf("legal1")
	if len(titles) != 1 || titles[0] != "Langkah diputuskan: Pemberitahuan" || messages[0] != "sec1@example.test memutuskan langkah 1: disetujui." || links[0] != "/privacy-notice/"+id {
		t.Fatalf("legal1 notices = %q %q %q, want one step-decision notice", titles, messages, links)
	}
	for _, other := range []string{"board1", "hr"} {
		if n, _, _ := s.noticesOf(other); len(n) != 0 {
			t.Fatalf("%s got %d notifications, want none", other, len(n))
		}
	}
	if st := s.steps(id, 1); !st[1].hasDue || st[2].hasDue {
		t.Fatalf("steps = %+v, want a due time on step 2 only now", st)
	}
	var order int
	if err := s.pool.QueryRow(context.Background(), `SELECT (j.args->>'step_order')::int FROM river_job j
		JOIN privacy_notice_steps st ON st.version_id = j.args->>'version_id' AND st.round = (j.args->>'round')::int AND st.step_order = (j.args->>'step_order')::int
		WHERE j.kind = 'privacy_notice_step_escalation' AND j.args->>'step_order' = '2' AND j.scheduled_at = st.due_at`).Scan(&order); err != nil {
		t.Fatalf("escalation job of step 2: %v", err)
	}

	if _, err := s.reject(legal1, id, "Perlu revisi"); err != nil {
		t.Fatal(err)
	}
	titles, messages, _ = s.noticesOf("hr")
	if len(titles) != 1 || titles[0] != "Ditolak: Pemberitahuan" || messages[0] != "legal1@example.test menolak langkah 2: ditolak." {
		t.Fatalf("author notices after the reject = %q %q, want one rejection notice", titles, messages)
	}

	s.mustSubmit(id)
	s.mustApprove(sec1, id)
	s.mustApprove(legal1, id)
	s.mustApprove(board1, id)
	titles, _, _ = s.noticesOf("hr")
	if len(titles) != 2 || titles[1] != "Terbit: Pemberitahuan" {
		t.Fatalf("author notices after the publication = %q, want the rejection and then the publication", titles)
	}
}

// BR18: a version of a company outside the access list answers 404 on a decision.
func TestDecisionOnAVersionOutOfScopeIsNotFound_PAC11(t *testing.T) {
	s := newSubmitEnv(t)
	id := s.inReview("Dalam lingkup A")
	scoped := reviewer("sec1", rbac.PrivacyNoticeReviewSecurity)
	mustExec(t, s.pool, `INSERT INTO privacy_notice_version_companies (version_id, company_id) VALUES ($1, $2)`, id, s.companyB)

	_, err := s.approve(scoped, id)

	wantApp(t, err, 404, "")
	if rows := s.decisions(id); len(rows) != 0 {
		t.Fatalf("decisions = %v, want none", rows)
	}
}

// L381: the decision closes the step with a conditional update. A transaction that holds the step row and closes it
// first wins; the decision that waited for the row then matches no row and answers 409 STEP_NOT_CURRENT, and writes
// no decision row.
func TestDecisionLosesToAWriterThatHoldsTheStepRow_PAC5(t *testing.T) {
	s := newSubmitEnv(t)
	id := s.inReview("Kunci langkah")

	ctx := context.Background()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT 1 FROM privacy_notice_steps WHERE version_id = $1 AND round = 1 AND step_order = 1 FOR UPDATE`, id); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := s.approve(sec1, id)
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("the decision finished (%v) while another writer held the step row", err)
	case <-time.After(300 * time.Millisecond):
	}
	if _, err := tx.Exec(ctx, `UPDATE privacy_notice_steps SET status = 'APPROVED', decided_by = 'sec2', decided_at = now(), updated_at = now()
		WHERE version_id = $1 AND round = 1 AND step_order = 1`, id); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	select {
	case err := <-done:
		wantApp(t, err, 409, "STEP_NOT_CURRENT")
	case <-time.After(10 * time.Second):
		t.Fatal("the decision did not finish after the step row was released")
	}
	if rows := s.decisions(id); len(rows) != 0 {
		t.Fatalf("decisions = %v, want none: the loser wrote a row", rows)
	}
	if n := queryInt(t, s.pool, `SELECT count(*)::int FROM notifications WHERE account_id = 'legal1'`); n != 0 {
		t.Fatalf("legal1 got %d notifications from the losing decision, want 0", n)
	}
}
