package announcement_test

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
)

// startWorker runs a real River worker client with the workers of this module over the test database (J01, J07).
// The clock of the worker is testNow. The client stops with the test.
func (s *sEnv) startWorker() {
	s.t.Helper()
	workers := river.NewWorkers()
	_, err := announcement.RegisterJobs(workers, deps.Deps{
		Pool: s.pool, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: func() time.Time { return testNow },
		Config: config.Config{BusinessTimeZone: "Asia/Jakarta"},
	})
	if err != nil {
		s.t.Fatal(err)
	}
	client, err := jobs.NewWorkerClient(s.pool, workers, nil)
	if err != nil {
		s.t.Fatal(err)
	}
	if err := client.Start(context.Background()); err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = client.Stop(ctx)
	})
}

// waitNotifyJobs waits until `want` notify jobs exist and every one is in the state.
func (s *sEnv) waitNotifyJobs(want int, state string) {
	s.t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		total := queryInt(s.t, s.pool, `SELECT count(*)::int FROM river_job WHERE kind = 'announcement_notify'`)
		inState := queryInt(s.t, s.pool, `SELECT count(*)::int FROM river_job WHERE kind = 'announcement_notify' AND state = $1::river_job_state`, state)
		if total == want && inState == want {
			return
		}
		if time.Now().After(deadline) {
			s.t.Fatalf("notify jobs: %d in total, %d in state %s; want %d", total, inState, state, want)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (s *sEnv) notifications() int {
	s.t.Helper()
	return queryInt(s.t, s.pool, `SELECT count(*)::int FROM notifications`)
}

// AC38, BR21, N8: 340 recipients; after the commit and the worker run, each recipient account has one notification with
// the link `/me/announcements/{id}`; the chunks stay under MaxFanoutNotifications; a rerun adds none.
func TestNotifyWritesOneNotificationForEachRecipientInChunks(t *testing.T) {
	s := newPEnv(t, nil)
	s.startWorker()
	ref := s.draftWithRecipients(340)

	if _, err := s.svc.Publish(s.ctx, ref.AnnouncementID, 1, "key-pub"); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	const chunks = 4 // ceil(340 / 100)
	s.waitNotifyJobs(chunks, "completed")

	if announcement.NotifyChunkSize > notify.MaxFanoutNotifications {
		t.Fatalf("chunk size %d is over MaxFanoutNotifications %d", announcement.NotifyChunkSize, notify.MaxFanoutNotifications)
	}
	if got := s.notifications(); got != 340 {
		t.Fatalf("notifications = %d, want 340", got)
	}
	if got := queryInt(t, s.pool, `SELECT count(DISTINCT account_id)::int FROM notifications`); got != 340 {
		t.Fatalf("accounts notified = %d, want 340", got)
	}
	link, title, message := "", "", ""
	if err := s.pool.QueryRow(context.Background(), `SELECT link, title, message FROM notifications LIMIT 1`).Scan(&link, &title, &message); err != nil {
		t.Fatal(err)
	}
	if link != "/me/announcements/"+ref.AnnouncementID || !strings.Contains(title, "Judul") || strings.Contains(title+message, "{") {
		t.Fatalf("notification = %q / %q / %q", link, title, message)
	}
	if got := queryInt(t, s.pool, `SELECT count(*)::int FROM notifications WHERE link <> $1`, "/me/announcements/"+ref.AnnouncementID); got != 0 {
		t.Fatalf("%d notifications have another link", got)
	}

	// A rerun of the first chunk is the same unique job: River skips it, and no notification is added.
	client, err := jobs.NewInsertOnlyClient(s.pool)
	if err != nil {
		t.Fatal(err)
	}
	res, err := client.Insert(context.Background(), announcement.NotifyArgs{AnnouncementID: ref.AnnouncementID, VersionID: ref.VersionID}, nil)
	if err != nil || !res.UniqueSkippedAsDuplicate {
		t.Fatalf("second insert: %+v, %v; want a skipped duplicate", res, err)
	}
	time.Sleep(500 * time.Millisecond)
	if got := s.notifications(); got != 340 {
		t.Fatalf("notifications after the rerun = %d, want 340", got)
	}
}

// AC39, BR21: a chunk that fails (the template has no version) leaves the publish and the recipient rows. River keeps the
// job retryable. After the Settings gap is fixed, the retry writes every notification once.
func TestNotifyFailureKeepsThePublishAndTheRetryCompletes(t *testing.T) {
	s := newPEnv(t, nil)
	saved := struct{ title, body string }{}
	if err := s.pool.QueryRow(context.Background(),
		`SELECT title, body FROM template_versions WHERE template_key = 'announcement.published_notice' AND cancelled_at IS NULL LIMIT 1`).
		Scan(&saved.title, &saved.body); err != nil {
		t.Fatalf("template version: %v", err)
	}
	restore := func() {
		mustExec(t, s.pool, `INSERT INTO template_versions (template_key, title, body, effective_from, updated_at)
			SELECT 'announcement.published_notice', $1, $2, '2026-12-01', now()
			WHERE NOT EXISTS (SELECT 1 FROM template_versions WHERE template_key = 'announcement.published_notice')`, saved.title, saved.body)
	}
	t.Cleanup(restore)
	mustExec(t, s.pool, `DELETE FROM template_versions WHERE template_key = 'announcement.published_notice'`)

	s.startWorker()
	ref := s.draftWithRecipients(3)
	if _, err := s.svc.Publish(s.ctx, ref.AnnouncementID, 1, "key-pub"); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	s.waitNotifyJobs(1, "retryable")
	if s.status(ref.VersionID) != "PUBLISHED" || s.recipientRows(ref.AnnouncementID) != 3 || s.notifications() != 0 {
		t.Fatalf("status = %s, recipients = %d, notifications = %d", s.status(ref.VersionID), s.recipientRows(ref.AnnouncementID), s.notifications())
	}

	restore()
	mustExec(t, s.pool, `UPDATE river_job SET scheduled_at = now() WHERE kind = 'announcement_notify' AND state = 'retryable'`)
	s.waitNotifyJobs(1, "completed")
	if s.notifications() != 3 {
		t.Fatalf("notifications after the retry = %d, want 3", s.notifications())
	}
}

// A version that is no longer PUBLISHED when the chunk runs gets no notice, and the job still completes.
func TestNotifySkipsAVersionThatEndedBeforeTheChunkRan(t *testing.T) {
	s := newPEnv(t, nil)
	ref := s.publishedRef(2, "key-pub")
	if _, err := s.svc.Expire(s.ctx, ref.AnnouncementID, 1, "key-exp"); err != nil {
		t.Fatal(err)
	}
	s.startWorker()
	s.waitNotifyJobs(1, "completed")
	if s.notifications() != 0 {
		t.Fatalf("notifications = %d, want 0", s.notifications())
	}
}
