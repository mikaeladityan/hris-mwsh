package announcement_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// newPEnv is an sEnv whose service has the insert-only River client, and whose notify jobs are removed at the end.
func newPEnv(t *testing.T, overrides map[string]string) *sEnv {
	t.Helper()
	s := newSEnv(t, overrides)
	client, err := jobs.NewInsertOnlyClient(s.pool)
	if err != nil {
		t.Fatal(err)
	}
	s.svc.WithJobs(client)
	clean := func() { mustExec(t, s.pool, `DELETE FROM river_job WHERE kind = 'announcement_notify'`) }
	clean()
	t.Cleanup(clean)
	return s
}

func (s *sEnv) notifyJobs() int {
	s.t.Helper()
	return queryInt(s.t, s.pool, `SELECT count(*)::int FROM river_job WHERE kind = 'announcement_notify'`)
}

func (s *sEnv) requestRows() int {
	s.t.Helper()
	return queryInt(s.t, s.pool, `SELECT count(*)::int FROM announcement_requests`)
}

func (s *sEnv) recipientRows(announcementID string) int {
	s.t.Helper()
	return queryInt(s.t, s.pool, `SELECT count(*)::int FROM announcement_recipients WHERE announcement_id = $1`, announcementID)
}

func (s *sEnv) status(versionID string) string {
	s.t.Helper()
	return queryString(s.t, s.pool, `SELECT status::text FROM announcement_versions WHERE id = $1`, versionID)
}

func (s *sEnv) recipientsFixed(announcementID string) bool {
	s.t.Helper()
	return queryInt(s.t, s.pool, `SELECT (recipients_fixed_at IS NOT NULL)::int FROM announcements WHERE id = $1`, announcementID) == 1
}

// draftWithRecipients is a first draft for company A with n active employees in it.
func (s *sEnv) draftWithRecipients(n int) announcement.DraftRef {
	s.t.Helper()
	for i := 0; i < n; i++ {
		s.employeeIn(s.company)
	}
	return s.mustCreate(s.input())
}

// BR8, BR21, BR23, AC44: the first publish fixes the recipients, sets the hash and the display end from the Settings
// default, queues one notify job, and writes one activity line without the text.
func TestPublishFixesTheRecipientsAndQueuesOneNotifyJob(t *testing.T) {
	s := newPEnv(t, nil)
	in := s.input()
	in.Title = "Judul rahasia publish"
	s.employeeIn(s.company)
	s.employeeIn(s.company)
	ref := s.mustCreate(in)
	before := s.activityLines(ref.AnnouncementID)

	got, err := s.svc.Publish(s.ctx, ref.AnnouncementID, 1, "key-publish-1")
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if got != ref {
		t.Fatalf("ref = %+v, want %+v", got, ref)
	}
	if st := s.status(ref.VersionID); st != "PUBLISHED" {
		t.Fatalf("status = %s, want PUBLISHED", st)
	}
	if n := s.recipientRows(ref.AnnouncementID); n != 2 || !s.recipientsFixed(ref.AnnouncementID) {
		t.Fatalf("recipients = %d, fixed = %v; want 2 and fixed", n, s.recipientsFixed(ref.AnnouncementID))
	}
	row := queryString(t, s.pool, `SELECT to_char(published_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI') || '|' ||
		(display_ends_at > published_at)::text || '|' || length(content_hash)::text || '|' ||
		(settings_versions ->> 'announcement.default_display_days' IS NOT NULL)::text
		FROM announcement_versions WHERE id = $1`, ref.VersionID)
	if row != "2026-12-23T10:00|true|64|true" {
		t.Fatalf("version row = %q", row)
	}
	if n := s.notifyJobs(); n != 1 {
		t.Fatalf("notify jobs = %d, want 1", n)
	}
	if n := s.activityLines(ref.AnnouncementID); n != before+1 {
		t.Fatalf("activity lines = %d, want %d", n, before+1)
	}
	if n := queryInt(t, s.pool, `SELECT count(*)::int FROM logging_activities WHERE description LIKE '%rahasia%'`); n != 0 {
		t.Fatalf("an activity line holds the title")
	}
}

// BR23, DD7: a display end set in the draft is kept, and no Settings version is stored.
func TestPublishKeepsADraftDisplayEnd(t *testing.T) {
	s := newPEnv(t, nil)
	s.employeeIn(s.company)
	in := s.input()
	end := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	in.DisplayEndsAt = &end
	ref := s.mustCreate(in)

	if _, err := s.svc.Publish(s.ctx, ref.AnnouncementID, 1, "key-display"); err != nil {
		t.Fatal(err)
	}
	row := queryString(t, s.pool, `SELECT to_char(display_ends_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI') || '|' || settings_versions::text
		FROM announcement_versions WHERE id = $1`, ref.VersionID)
	if row != "2026-12-25T10:00|{}" {
		t.Fatalf("version row = %q", row)
	}
}

// A display end that is not after the publish time answers 422 on the field; nothing is set.
func TestPublishRefusesADisplayEndInThePast(t *testing.T) {
	s := newPEnv(t, nil)
	s.employeeIn(s.company)
	in := s.input()
	end := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC) // the clock of the service: not after it
	in.DisplayEndsAt = &end
	ref := s.mustCreate(in)

	_, err := s.svc.Publish(s.ctx, ref.AnnouncementID, 1, "key-past")
	wantFieldIssue(t, err, "display_ends_at")
	if s.status(ref.VersionID) != "DRAFT" || s.recipientsFixed(ref.AnnouncementID) || s.notifyJobs() != 0 {
		t.Fatal("a refused publish left a trace")
	}
}

// A display end that is really in the past (before the clock of the service) is refused the same way (qt10-F1).
func TestPublishRefusesADisplayEndBeforeTheClock(t *testing.T) {
	s := newPEnv(t, nil)
	s.employeeIn(s.company)
	in := s.input()
	end := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC) // one hour before the clock of the service
	in.DisplayEndsAt = &end
	ref := s.mustCreate(in)

	_, err := s.svc.Publish(s.ctx, ref.AnnouncementID, 1, "key-before")
	wantFieldIssue(t, err, "display_ends_at")
	if s.status(ref.VersionID) != "DRAFT" || s.recipientsFixed(ref.AnnouncementID) || s.notifyJobs() != 0 {
		t.Fatal("a refused publish left a trace")
	}
}

// BR14, S11: the same key and payload replay the stored result with no second effect; another payload answers 409;
// the key is case-insensitive.
func TestPublishReplaysTheSameKeyAndRefusesAnotherPayload(t *testing.T) {
	s := newPEnv(t, nil)
	ref := s.draftWithRecipients(2)

	first, err := s.svc.Publish(s.ctx, ref.AnnouncementID, 1, "Key-Replay")
	if err != nil {
		t.Fatal(err)
	}
	other := s.draftWithRecipients(1) // made after the snapshot, so it does not change the recipients of ref
	again, err := s.svc.Publish(s.ctx, ref.AnnouncementID, 1, "key-replay")
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	if again != first {
		t.Fatalf("replay = %+v, want %+v", again, first)
	}
	if s.requestRows() != 1 || s.notifyJobs() != 1 || s.recipientRows(ref.AnnouncementID) != 2 {
		t.Fatalf("requests = %d, jobs = %d, recipients = %d; want 1, 1, 2",
			s.requestRows(), s.notifyJobs(), s.recipientRows(ref.AnnouncementID))
	}

	_, err = s.svc.Publish(s.ctx, other.AnnouncementID, 1, "key-replay")
	wantApp(t, err, 409, announcement.CodeIdempotencyConflict)
	if s.status(other.VersionID) != "DRAFT" {
		t.Fatal("a conflicting request changed the other announcement")
	}

	// The same key for another action is a conflict as well.
	_, err = s.svc.Schedule(s.ctx, ref.AnnouncementID, 1, "key-replay", time.Date(2026, 12, 24, 1, 0, 0, 0, time.UTC))
	wantApp(t, err, 409, announcement.CodeIdempotencyConflict)
}

// A key belongs to the actor: another actor may use the same key text.
func TestPublishKeyIsPerActor(t *testing.T) {
	s := newPEnv(t, nil)
	a := s.draftWithRecipients(1)
	b := s.draftWithRecipients(1)
	if _, err := s.svc.Publish(s.ctx, a.AnnouncementID, 1, "shared-key"); err != nil {
		t.Fatal(err)
	}
	dbtest.SeedAccount(t, s.pool, "acc2", "ACTIVE", "role")
	other := auth.WithUser(context.Background(), auth.User{ID: "acc2", Email: "acc2@example.test", Perms: []string{rbac.CompanyAccessAll}})
	if _, err := s.svc.Publish(other, b.AnnouncementID, 1, "shared-key"); err != nil {
		t.Fatalf("second actor, same key: %v", err)
	}
	if s.requestRows() != 2 {
		t.Fatalf("requests = %d, want 2", s.requestRows())
	}
}

// BR4: a version that is not a DRAFT answers 409 INVALID_TRANSITION before any side effect.
func TestPublishRefusesAVersionThatIsNotADraft(t *testing.T) {
	s := newPEnv(t, nil)
	ref := s.draftWithRecipients(1)
	if _, err := s.svc.Publish(s.ctx, ref.AnnouncementID, 1, "key-a"); err != nil {
		t.Fatal(err)
	}
	jobsBefore := s.notifyJobs()

	_, err := s.svc.Publish(s.ctx, ref.AnnouncementID, 1, "key-b")
	wantApp(t, err, 409, announcement.CodeInvalidTransition)
	if s.notifyJobs() != jobsBefore || s.requestRows() != 1 {
		t.Fatal("a refused publish left a trace")
	}
	_, err = s.svc.Publish(s.ctx, ref.AnnouncementID, 9, "key-c")
	wantApp(t, err, 404, "")
}

// BR8: an audience with no active employee answers 422 NO_RECIPIENTS; the claim is rolled back and the key stays free.
func TestPublishWithNoRecipientAnswers422AndKeepsTheKeyFree(t *testing.T) {
	s := newPEnv(t, nil)
	ref := s.mustCreate(s.input())

	_, err := s.svc.Publish(s.ctx, ref.AnnouncementID, 1, "key-none")
	wantApp(t, err, 422, announcement.CodeNoRecipients)
	if s.status(ref.VersionID) != "DRAFT" || s.recipientsFixed(ref.AnnouncementID) || s.requestRows() != 0 || s.notifyJobs() != 0 {
		t.Fatal("a refused publish left a trace")
	}

	s.employeeIn(s.company)
	if _, err := s.svc.Publish(s.ctx, ref.AnnouncementID, 1, "key-none"); err != nil {
		t.Fatalf("same key after the audience got an employee: %v", err)
	}
}

// BR8, AC55: 340 matches with `max_recipients` 300 answer 422 AUDIENCE_TOO_LARGE; nothing is set.
func TestPublishOverTheRecipientCapAnswers422(t *testing.T) {
	s := newPEnv(t, map[string]string{"announcement.max_recipients": "300"})
	ref := s.draftWithRecipients(340)

	_, err := s.svc.Publish(s.ctx, ref.AnnouncementID, 1, "key-big")
	wantApp(t, err, 422, announcement.CodeAudienceTooLarge)
	if s.status(ref.VersionID) != "DRAFT" || s.recipientsFixed(ref.AnnouncementID) ||
		s.recipientRows(ref.AnnouncementID) != 0 || s.notifyJobs() != 0 {
		t.Fatal("a refused publish left a trace")
	}
}

// AC55: a Settings key with no version answers 422 that names the key; nothing is set.
func TestPublishWithAMissingSettingNamesTheKey(t *testing.T) {
	for _, key := range []string{"announcement.max_recipients", "announcement.default_display_days"} {
		t.Run(key, func(t *testing.T) {
			s := newPEnv(t, map[string]string{key: ""})
			ref := s.draftWithRecipients(1)

			_, err := s.svc.Publish(s.ctx, ref.AnnouncementID, 1, "key-missing")
			app := wantApp(t, err, 422, "SETTING_NOT_SET")
			if !strings.Contains(app.Message, key) {
				t.Fatalf("message = %q, want the key %s", app.Message, key)
			}
			if s.status(ref.VersionID) != "DRAFT" || s.recipientsFixed(ref.AnnouncementID) || s.notifyJobs() != 0 {
				t.Fatal("a refused publish left a trace")
			}
		})
	}
}

// BR7, S05: an announcement outside the company scope answers the same 404 as an unknown one; nothing changes.
func TestPublishOutsideTheScopeAnswers404(t *testing.T) {
	s := newPEnv(t, nil)
	ref := s.draftWithRecipients(1)
	scoped := s.scopedCtx(s.companyB)

	_, err := s.svc.Publish(scoped, ref.AnnouncementID, 1, "key-scope")
	a := wantApp(t, err, 404, "")
	_, err = s.svc.Publish(scoped, "unknown-id", 1, "key-scope-2")
	b := wantApp(t, err, 404, "")
	if a.Code != b.Code || a.Message != b.Message {
		t.Fatalf("out-of-scope = %q, unknown = %q; want the same body", a.Message, b.Message)
	}
	if s.status(ref.VersionID) != "DRAFT" || s.requestRows() != 0 {
		t.Fatal("a refused publish left a trace")
	}
}

// BR10, BR4: a correction supersedes the current version and keeps the recipients of the first publish.
func TestPublishOfACorrectionSupersedesAndKeepsTheRecipients(t *testing.T) {
	s := newPEnv(t, nil)
	ref := s.draftWithRecipients(2)
	if _, err := s.svc.Publish(s.ctx, ref.AnnouncementID, 1, "key-v1"); err != nil {
		t.Fatal(err)
	}
	fixedAt := queryString(t, s.pool, `SELECT recipients_fixed_at::text FROM announcements WHERE id = $1`, ref.AnnouncementID)
	s.employeeIn(s.company) // joins after the snapshot: never a recipient

	correction, err := s.svc.CreateCorrection(s.ctx, ref.AnnouncementID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.svc.Publish(s.ctx, ref.AnnouncementID, correction.Number, "key-v2"); err != nil {
		t.Fatalf("publish correction: %v", err)
	}
	if s.status(ref.VersionID) != "SUPERSEDED" || s.status(correction.VersionID) != "PUBLISHED" {
		t.Fatalf("statuses = %s, %s; want SUPERSEDED, PUBLISHED", s.status(ref.VersionID), s.status(correction.VersionID))
	}
	if n := s.recipientRows(ref.AnnouncementID); n != 2 {
		t.Fatalf("recipients = %d, want 2", n)
	}
	if got := queryString(t, s.pool, `SELECT recipients_fixed_at::text FROM announcements WHERE id = $1`, ref.AnnouncementID); got != fixedAt {
		t.Fatalf("recipients_fixed_at changed: %s -> %s", fixedAt, got)
	}
	if n := s.notifyJobs(); n != 2 {
		t.Fatalf("notify jobs = %d, want 2 (one per published version)", n)
	}
}

// Schedule: a future time moves the DRAFT to SCHEDULED, a time that is not in the future answers 422, and a replay
// with the same key returns the stored result.
func TestScheduleAndCancelSchedule(t *testing.T) {
	s := newPEnv(t, nil)
	ref := s.draftWithRecipients(1)
	at := time.Date(2026, 12, 24, 1, 0, 0, 0, time.UTC)

	_, err := s.svc.Schedule(s.ctx, ref.AnnouncementID, 1, "key-sched-past", time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC))
	wantFieldIssue(t, err, "publish_at")
	if s.status(ref.VersionID) != "DRAFT" || s.requestRows() != 0 {
		t.Fatal("a refused schedule left a trace")
	}

	got, err := s.svc.Schedule(s.ctx, ref.AnnouncementID, 1, "key-sched", at)
	if err != nil {
		t.Fatalf("Schedule: %v", err)
	}
	if got != ref || s.status(ref.VersionID) != "SCHEDULED" {
		t.Fatalf("ref = %+v, status = %s", got, s.status(ref.VersionID))
	}
	if s.recipientsFixed(ref.AnnouncementID) || s.notifyJobs() != 0 {
		t.Fatal("a schedule fixed the recipients or queued a job")
	}
	if _, err := s.svc.Schedule(s.ctx, ref.AnnouncementID, 1, "key-sched", at); err != nil {
		t.Fatalf("replay: %v", err)
	}
	if s.requestRows() != 1 {
		t.Fatalf("requests = %d, want 1", s.requestRows())
	}
	_, err = s.svc.Schedule(s.ctx, ref.AnnouncementID, 1, "key-sched", at.Add(time.Hour))
	wantApp(t, err, 409, announcement.CodeIdempotencyConflict)

	if _, err := s.svc.CancelSchedule(s.ctx, ref.AnnouncementID, 1); err != nil {
		t.Fatalf("CancelSchedule: %v", err)
	}
	row := queryString(t, s.pool, `SELECT status::text || '|' || (publish_at IS NULL)::text FROM announcement_versions WHERE id = $1`, ref.VersionID)
	if row != "DRAFT|true" {
		t.Fatalf("version row = %q, want DRAFT with no publish_at", row)
	}
	_, err = s.svc.CancelSchedule(s.ctx, ref.AnnouncementID, 1)
	wantApp(t, err, 409, announcement.CodeInvalidTransition)
}

// A SCHEDULED version is not published by hand: Publish answers 409 INVALID_TRANSITION.
func TestPublishRefusesAScheduledVersion(t *testing.T) {
	s := newPEnv(t, nil)
	ref := s.draftWithRecipients(1)
	if _, err := s.svc.Schedule(s.ctx, ref.AnnouncementID, 1, "key-s1", time.Date(2026, 12, 24, 1, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	_, err := s.svc.Publish(s.ctx, ref.AnnouncementID, 1, "key-s2")
	wantApp(t, err, 409, announcement.CodeInvalidTransition)
}

// AC44: schedule and cancel write one activity line each.
func TestScheduleWritesOneActivityLinePerAction(t *testing.T) {
	s := newPEnv(t, nil)
	ref := s.draftWithRecipients(1)
	n := s.activityLines(ref.AnnouncementID)
	if _, err := s.svc.Schedule(s.ctx, ref.AnnouncementID, 1, "key-act", time.Date(2026, 12, 24, 1, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.svc.CancelSchedule(s.ctx, ref.AnnouncementID, 1); err != nil {
		t.Fatal(err)
	}
	if got := s.activityLines(ref.AnnouncementID); got != n+2 {
		t.Fatalf("activity lines = %d, want %d", got, n+2)
	}
}
