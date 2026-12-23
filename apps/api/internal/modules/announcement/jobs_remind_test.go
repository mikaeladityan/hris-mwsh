package announcement_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement"
)

// wib builds a time of the business zone (Asia/Jakarta, UTC+7).
func wib(year int, month time.Month, day, hour, minute int) time.Time {
	return time.Date(year, month, day, hour, minute, 0, 0, time.FixedZone("WIB", 7*3600))
}

var dueDate = time.Date(2027, 3, 15, 0, 0, 0, 0, time.UTC)

// publishedWithDue is a first version with a due date, published at the test clock, with n recipients.
func (s *sEnv) publishedWithDue(n int) announcement.DraftRef {
	s.t.Helper()
	for i := 0; i < n; i++ {
		s.employeeIn(s.company)
	}
	in := s.input()
	in.DueDate = &dueDate
	ref := s.mustCreate(in)
	if _, err := s.svc.Publish(s.ctx, ref.AnnouncementID, 1, "key-pub"); err != nil {
		s.t.Fatalf("Publish: %v", err)
	}
	return ref
}

func (s *sEnv) remind(at time.Time) announcement.RemindResult {
	s.t.Helper()
	res, err := s.jobsAt(at).RemindDue(context.Background())
	if err != nil {
		s.t.Fatalf("RemindDue: %v", err)
	}
	return res
}

func (s *sEnv) reminderNotes() int {
	s.t.Helper()
	return queryInt(s.t, s.pool, `SELECT count(*)::int FROM notifications WHERE title LIKE 'Pengingat:%'`)
}

func (s *sEnv) reminderRows() int {
	s.t.Helper()
	return queryInt(s.t, s.pool, `SELECT count(*)::int FROM announcement_reminders`)
}

// AC40, BR22: due date 2027-03-15 and offsets 3 and 1: one reminder on 2027-03-12 and one on 2027-03-14 for each pending
// recipient; a rerun on the same day adds none; an acknowledged recipient gets none; the link opens the own page.
func TestRemindSendsOneReminderOnEachOffsetDay(t *testing.T) {
	s := newPEnv(t, map[string]string{"announcement.reminder_offsets": `{"days":[3,1]}`})
	ref := s.publishedWithDue(3)
	acked := queryString(t, s.pool, `SELECT r.id FROM announcement_recipients r WHERE r.announcement_id = $1 ORDER BY r.id LIMIT 1`, ref.AnnouncementID)
	employee := queryString(t, s.pool, `SELECT employee_id FROM announcement_recipients WHERE id = $1`, acked)
	account := queryString(t, s.pool, `SELECT account_id FROM employees WHERE id = $1`, employee)
	if err := s.acknowledge(ref.AnnouncementID, ref.VersionID, acked, employee, account); err != nil {
		t.Fatal(err)
	}

	if got := s.remind(wib(2027, 3, 11, 9, 0)); got.Sent != 0 || s.reminderNotes() != 0 {
		t.Fatalf("on a day that is no offset: %+v, notes %d", got, s.reminderNotes())
	}
	if got := s.remind(wib(2027, 3, 12, 9, 0)); got.Sent != 2 || s.reminderNotes() != 2 {
		t.Fatalf("2027-03-12: %+v, notes %d; want 2", got, s.reminderNotes())
	}
	if got := s.remind(wib(2027, 3, 12, 10, 0)); got.Sent != 0 || s.reminderNotes() != 2 {
		t.Fatalf("rerun on 2027-03-12: %+v, notes %d; want none added", got, s.reminderNotes())
	}
	if got := s.remind(wib(2027, 3, 14, 9, 0)); got.Sent != 2 || s.reminderNotes() != 4 {
		t.Fatalf("2027-03-14: %+v, notes %d; want 4 in total", got, s.reminderNotes())
	}
	if got := queryInt(t, s.pool, `SELECT count(*)::int FROM notifications WHERE account_id = $1`, account); got != 0 {
		t.Fatalf("the acknowledged recipient got %d notifications", got)
	}
	if got := queryInt(t, s.pool, `SELECT count(*)::int FROM notifications WHERE link <> $1`, "/me/announcements/"+ref.AnnouncementID); got != 0 {
		t.Fatalf("%d reminders have another link", got)
	}
	if s.reminderRows() != 4 {
		t.Fatalf("reminder rows = %d, want 4", s.reminderRows())
	}
}

// AC41: an EXPIRED version and a SUSPENDED employee get no reminder.
func TestRemindSkipsAnExpiredVersionAndASuspendedEmployee(t *testing.T) {
	s := newPEnv(t, nil)
	ref := s.publishedWithDue(2)
	mustExec(t, s.pool, `UPDATE employees SET status = 'SUSPENDED' WHERE id = (SELECT employee_id FROM announcement_recipients WHERE announcement_id = $1 ORDER BY id LIMIT 1)`, ref.AnnouncementID)

	if got := s.remind(wib(2027, 3, 14, 9, 0)); got.Sent != 1 {
		t.Fatalf("with one suspended employee: %+v, want 1 sent", got)
	}

	other := newPEnv(t, nil)
	expired := other.publishedWithDue(2)
	if _, err := other.svc.Expire(other.ctx, expired.AnnouncementID, 1, "key-exp"); err != nil {
		t.Fatal(err)
	}
	if got := other.remind(wib(2027, 3, 14, 9, 0)); got.Sent != 0 || other.reminderNotes() != 0 {
		t.Fatalf("expired version: %+v, notes %d; want none", got, other.reminderNotes())
	}
}

// AC56, DD7: hour 8, due date 2027-03-15, offset 1: no reminder on 2027-03-14 at 07:30 Asia/Jakarta; one per pending
// recipient at 08:10; a rerun sends none.
func TestRemindWaitsForTheReminderHour(t *testing.T) {
	s := newPEnv(t, nil)
	s.publishedWithDue(2)

	early := s.remind(wib(2027, 3, 14, 7, 30))
	if !early.Early || early.Sent != 0 || s.reminderNotes() != 0 || s.reminderRows() != 0 {
		t.Fatalf("07:30: %+v, notes %d, rows %d", early, s.reminderNotes(), s.reminderRows())
	}
	if got := s.remind(wib(2027, 3, 14, 8, 10)); got.Sent != 2 || s.reminderNotes() != 2 {
		t.Fatalf("08:10: %+v, notes %d; want 2", got, s.reminderNotes())
	}
	if got := s.remind(wib(2027, 3, 14, 9, 10)); got.Sent != 0 || s.reminderNotes() != 2 {
		t.Fatalf("rerun: %+v, notes %d; want none added", got, s.reminderNotes())
	}
}

// AC56: a run at 14:00 after a missed 08:00 run sends once, and a rerun sends none.
func TestRemindAfterAMissedHourSendsLaterTheSameDayOnce(t *testing.T) {
	s := newPEnv(t, nil)
	s.publishedWithDue(2)

	if got := s.remind(wib(2027, 3, 14, 14, 0)); got.Sent != 2 || s.reminderNotes() != 2 {
		t.Fatalf("14:00: %+v, notes %d; want 2", got, s.reminderNotes())
	}
	if got := s.remind(wib(2027, 3, 14, 15, 0)); got.Sent != 0 || s.reminderNotes() != 2 {
		t.Fatalf("rerun: %+v, notes %d; want none added", got, s.reminderNotes())
	}
}

// AC56, T07: two runs at the same time send one reminder for each pending recipient.
func TestParallelRemindRunsSendEachReminderOnce(t *testing.T) {
	for round := 0; round < 5; round++ {
		s := newPEnv(t, nil)
		s.publishedWithDue(4)

		var wg sync.WaitGroup
		results := make([]announcement.RemindResult, 2)
		errs := make([]error, 2)
		for i := range results {
			wg.Add(1)
			go func() {
				defer wg.Done()
				results[i], errs[i] = s.jobsAt(wib(2027, 3, 14, 9, 0)).RemindDue(context.Background())
			}()
		}
		wg.Wait()
		for _, err := range errs {
			if err != nil {
				t.Fatal(err)
			}
		}
		if results[0].Sent+results[1].Sent != 4 || s.reminderNotes() != 4 || s.reminderRows() != 4 {
			t.Fatalf("round %d: sent %d + %d, notes %d, rows %d; want 4 in total", round, results[0].Sent, results[1].Sent, s.reminderNotes(), s.reminderRows())
		}
	}
}

// BR25: a Settings value that has no version fails the run closed; nothing is sent.
func TestRemindFailsClosedWithoutTheSettingsValue(t *testing.T) {
	s := newPEnv(t, map[string]string{"announcement.reminder_hour": ""})
	s.publishedWithDue(1)
	if _, err := s.jobsAt(wib(2027, 3, 14, 9, 0)).RemindDue(context.Background()); err == nil {
		t.Fatal("RemindDue with no reminder_hour succeeded")
	}
	if s.reminderRows() != 0 {
		t.Fatal("a failed run wrote a reminder")
	}
}
