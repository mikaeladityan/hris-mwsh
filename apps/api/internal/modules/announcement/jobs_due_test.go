package announcement_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// testNow is the clock of newSEnv.
var testNow = time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)

var (
	scheduledFor = time.Date(2026, 12, 25, 2, 0, 0, 0, time.UTC) // 2026-12-25 09:00 Asia/Jakarta
	afterDue     = scheduledFor.Add(5 * time.Minute)
)

// jobsAt is the service that a worker runs: the same pool and Settings, a clock at `at`, and the River client of the
// publish (the insert-only client stands in for the client that cmd/worker puts in the job context).
func (s *sEnv) jobsAt(at time.Time) *announcement.Service {
	s.t.Helper()
	client, err := jobs.NewInsertOnlyClient(s.pool)
	if err != nil {
		s.t.Fatal(err)
	}
	return announcement.NewService(s.pool, nil, func() time.Time { return at }, "Asia/Jakarta", settings.NewReader()).WithJobs(client)
}

// scheduled is a first draft with n recipients-to-be, scheduled for `scheduledFor`.
func (s *sEnv) scheduled(n int, key string) announcement.DraftRef {
	s.t.Helper()
	ref := s.draftWithRecipients(n)
	if _, err := s.svc.Schedule(s.ctx, ref.AnnouncementID, 1, key, scheduledFor); err != nil {
		s.t.Fatalf("Schedule: %v", err)
	}
	return ref
}

func wantResult(t *testing.T, got announcement.DueResult, want announcement.DueResult) {
	t.Helper()
	if got != want {
		t.Fatalf("result = %+v, want %+v", got, want)
	}
}

// AC18, BR11, BR8: a SCHEDULED version publishes when its time passes. The publish time is the scheduled time, its
// business date fixes the recipients, one notify job is queued, one activity line is written, and a rerun changes nothing.
func TestPublishDuePublishesAScheduledVersionWithItsPublishDate(t *testing.T) {
	s := newPEnv(t, nil)
	ref := s.scheduled(3, "key-sch")

	before, err := s.jobsAt(scheduledFor.Add(-time.Minute)).PublishDue(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	wantResult(t, before, announcement.DueResult{})
	if s.status(ref.VersionID) != "SCHEDULED" || s.notifyJobs() != 0 {
		t.Fatal("the job ran before the time")
	}

	lines := s.activityLines(ref.AnnouncementID)
	job := s.jobsAt(afterDue)
	res, err := job.PublishDue(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	wantResult(t, res, announcement.DueResult{Done: 1})
	if s.status(ref.VersionID) != "PUBLISHED" || s.recipientRows(ref.AnnouncementID) != 3 || s.notifyJobs() != 1 {
		t.Fatalf("status = %s, recipients = %d, notify jobs = %d", s.status(ref.VersionID), s.recipientRows(ref.AnnouncementID), s.notifyJobs())
	}
	if got := queryString(t, s.pool, `SELECT recipients_fixed_date::text FROM announcements WHERE id = $1`, ref.AnnouncementID); got != "2026-12-25" {
		t.Fatalf("recipients_fixed_date = %s, want the publish date 2026-12-25", got)
	}
	if got := queryInt(t, s.pool, `SELECT (published_at = $2)::int FROM announcement_versions WHERE id = $1`, ref.VersionID, scheduledFor); got != 1 {
		t.Fatal("published_at is not the scheduled time")
	}
	if n := s.activityLines(ref.AnnouncementID); n != lines+1 {
		t.Fatalf("activity lines = %d, want %d", n, lines+1)
	}

	again, err := job.PublishDue(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	wantResult(t, again, announcement.DueResult{})
	if s.recipientRows(ref.AnnouncementID) != 3 || s.notifyJobs() != 1 {
		t.Fatal("a rerun changed the rows")
	}
}

// AC19, BR11: a version that moved back to DRAFT is not published; the job does nothing. A version scheduled again for a
// later time waits for that time.
func TestPublishDueDoesNothingForAVersionThatLeftTheSchedule(t *testing.T) {
	s := newPEnv(t, nil)
	cancelled := s.scheduled(1, "key-a")
	if _, err := s.svc.CancelSchedule(s.ctx, cancelled.AnnouncementID, 1); err != nil {
		t.Fatal(err)
	}
	later := s.draftWithRecipients(1)
	if _, err := s.svc.Schedule(s.ctx, later.AnnouncementID, 1, "key-b", scheduledFor.Add(48*time.Hour)); err != nil {
		t.Fatal(err)
	}

	res, err := s.jobsAt(afterDue).PublishDue(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	wantResult(t, res, announcement.DueResult{})
	if s.status(cancelled.VersionID) != "DRAFT" || s.status(later.VersionID) != "SCHEDULED" || s.notifyJobs() != 0 {
		t.Fatal("the job changed a version that is not due")
	}
}

// T07, AC19: the cancel and the job run together: one wins, and the version is PUBLISHED or DRAFT, never both and never
// a half state.
func TestParallelCancelScheduleAndThePublishJobHaveOneEffect(t *testing.T) {
	for round := 0; round < 5; round++ {
		s := newPEnv(t, nil)
		ref := s.scheduled(2, "key-sch")
		job := s.jobsAt(afterDue)

		var wg sync.WaitGroup
		var cancelErr, jobErr error
		var res announcement.DueResult
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, cancelErr = s.svc.CancelSchedule(s.ctx, ref.AnnouncementID, 1)
		}()
		go func() {
			defer wg.Done()
			res, jobErr = job.PublishDue(context.Background())
		}()
		wg.Wait()
		if jobErr != nil {
			t.Fatal(jobErr)
		}

		switch s.status(ref.VersionID) {
		case "PUBLISHED":
			wantApp(t, cancelErr, 409, announcement.CodeInvalidTransition)
			if res.Done != 1 || s.notifyJobs() != 1 || s.recipientRows(ref.AnnouncementID) != 2 {
				t.Fatalf("round %d: published with result %+v, notify jobs %d", round, res, s.notifyJobs())
			}
		case "DRAFT":
			if cancelErr != nil || res.Done != 0 || s.notifyJobs() != 0 || s.recipientRows(ref.AnnouncementID) != 0 {
				t.Fatalf("round %d: cancelled with err %v, result %+v, notify jobs %d", round, cancelErr, res, s.notifyJobs())
			}
		default:
			t.Fatalf("round %d: status = %s", round, s.status(ref.VersionID))
		}
	}
}

// DD4: a scheduled publish that finds no recipient moves back to DRAFT, clears `publish_at`, writes the activity line,
// and notifies the account that scheduled it, with the text of the Settings template.
func TestPublishDueWithNoRecipientRevertsToDraftAndNotifiesTheScheduler(t *testing.T) {
	s := newPEnv(t, nil)
	ref := s.scheduled(0, "key-sch")

	res, err := s.jobsAt(afterDue).PublishDue(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	wantResult(t, res, announcement.DueResult{Reverted: 1})
	if s.status(ref.VersionID) != "DRAFT" || s.recipientsFixed(ref.AnnouncementID) || s.notifyJobs() != 0 {
		t.Fatal("the version is not a clean DRAFT")
	}
	if queryInt(t, s.pool, `SELECT (publish_at IS NULL)::int FROM announcement_versions WHERE id = $1`, ref.VersionID) != 1 {
		t.Fatal("publish_at is not cleared")
	}
	line := queryString(t, s.pool, `SELECT description FROM logging_activities WHERE description LIKE 'Penjadwalan dibatalkan: tidak ada penerima%' AND description LIKE '%' || $1 || '%'`, ref.AnnouncementID)
	if !strings.Contains(line, "versi 1") {
		t.Fatalf("activity line = %q", line)
	}
	var title, message, link string
	if err := s.pool.QueryRow(context.Background(),
		`SELECT title, message, link FROM notifications WHERE account_id = 'acc'`).Scan(&title, &message, &link); err != nil {
		t.Fatalf("notification of the scheduler: %v", err)
	}
	if !strings.Contains(title, "Judul") || strings.Contains(title+message, "{") || link != "/announcement/"+ref.AnnouncementID {
		t.Fatalf("notification = %q / %q / %q", title, message, link)
	}

	// The version can be scheduled again after the audience is fixed (it is a normal DRAFT).
	if _, err := s.svc.Schedule(s.ctx, ref.AnnouncementID, 1, "key-again", scheduledFor.Add(time.Hour)); err != nil {
		t.Fatalf("Schedule again: %v", err)
	}
}

// DD4: a scheduled publish over `announcement.max_recipients` goes back to DRAFT the same way; the line names the reason.
func TestPublishDueOverTheRecipientCapRevertsToDraft(t *testing.T) {
	s := newPEnv(t, map[string]string{"announcement.max_recipients": "300"})
	ref := s.scheduled(301, "key-sch")

	res, err := s.jobsAt(afterDue).PublishDue(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	wantResult(t, res, announcement.DueResult{Reverted: 1})
	if s.status(ref.VersionID) != "DRAFT" || s.recipientsFixed(ref.AnnouncementID) || s.recipientRows(ref.AnnouncementID) != 0 {
		t.Fatal("the version is not a clean DRAFT")
	}
	if n := queryInt(t, s.pool, `SELECT count(*)::int FROM logging_activities WHERE description LIKE 'Penjadwalan dibatalkan: penerima terlalu banyak%'`); n != 1 {
		t.Fatalf("activity lines = %d, want 1", n)
	}
}

// J05: one version that fails does not stop the others. The first has a display end that is not after its publish
// time (a 422 that is not a revert case), the second is valid.
func TestPublishDueOneFailureDoesNotStopTheOthers(t *testing.T) {
	s := newPEnv(t, nil)
	bad := s.draftWithRecipients(1)
	end := testNow.Add(14 * time.Hour) // after the clock of the request, before the scheduled time
	if _, err := s.svc.Update(s.ctx, bad.AnnouncementID, 1, announcement.UpdateInput{
		DisplayEndsAt: announcement.NullableTime{Set: true, Value: &end},
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if _, err := s.svc.Schedule(s.ctx, bad.AnnouncementID, 1, "key-bad", scheduledFor.Add(-time.Minute)); err != nil {
		t.Fatalf("Schedule: %v", err)
	}
	good := s.scheduled(2, "key-good")

	res, err := s.jobsAt(afterDue).PublishDue(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	wantResult(t, res, announcement.DueResult{Done: 1, Failed: 1})
	if s.status(bad.VersionID) != "SCHEDULED" || s.status(good.VersionID) != "PUBLISHED" || s.notifyJobs() != 1 {
		t.Fatalf("bad = %s, good = %s, notify jobs = %d", s.status(bad.VersionID), s.status(good.VersionID), s.notifyJobs())
	}
	if s.recipientsFixed(bad.AnnouncementID) || s.recipientRows(bad.AnnouncementID) != 0 {
		t.Fatal("the failed version left recipients behind")
	}
}

// AC20, BR12: the job moves a version whose display end passed to EXPIRED and sets `ended_at`; a version whose end is
// still ahead stays; a rerun is a no-op.
func TestExpireDueMovesOnlyThePastEndsAndRerunsAsANoOp(t *testing.T) {
	s := newPEnv(t, nil)
	old := s.publishedRef(1, "key-old")
	fresh := s.publishedRef(1, "key-fresh")

	// The default display days are 14: a clock 15 days later passes both ends. A clock 13 days later passes neither.
	none, err := s.jobsAt(testNow.Add(13 * 24 * time.Hour)).ExpireDue(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	wantResult(t, none, announcement.DueResult{})

	job := s.jobsAt(testNow.Add(15 * 24 * time.Hour))
	res, err := job.ExpireDue(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	wantResult(t, res, announcement.DueResult{Done: 2})
	for _, ref := range []announcement.DraftRef{old, fresh} {
		if s.status(ref.VersionID) != "EXPIRED" || queryInt(t, s.pool, `SELECT (ended_at IS NOT NULL)::int FROM announcement_versions WHERE id = $1`, ref.VersionID) != 1 {
			t.Fatalf("version %s is not EXPIRED with ended_at", ref.VersionID)
		}
	}
	again, err := job.ExpireDue(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	wantResult(t, again, announcement.DueResult{})
	if n := queryInt(t, s.pool, `SELECT count(*)::int FROM logging_activities WHERE description LIKE '%berakhir otomatis%'`); n < 2 {
		t.Fatalf("activity lines of the job = %d, want at least 2", n)
	}
}

// J09: the module registers four workers and three periodic jobs with fixed ids (publish due, expire due, remind).
func TestRegisterJobsReturnsTheThreePeriodicJobs(t *testing.T) {
	s := newPEnv(t, nil)
	periodic, err := announcement.RegisterJobs(river.NewWorkers(), deps.Deps{Pool: s.pool, Now: time.Now})
	if err != nil || len(periodic) != 3 {
		t.Fatalf("periodic = %d, err = %v; want 3", len(periodic), err)
	}
}
