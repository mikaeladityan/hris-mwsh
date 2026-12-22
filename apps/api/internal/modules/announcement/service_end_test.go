package announcement_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement"
)

// publishedRef is a published first version with n recipients.
func (s *sEnv) publishedRef(n int, key string) announcement.DraftRef {
	s.t.Helper()
	ref := s.draftWithRecipients(n)
	if _, err := s.svc.Publish(s.ctx, ref.AnnouncementID, 1, key); err != nil {
		s.t.Fatalf("Publish: %v", err)
	}
	return ref
}

func (s *sEnv) expired(n int) announcement.DraftRef {
	s.t.Helper()
	ref := s.publishedRef(n, "key-pub")
	if _, err := s.svc.Expire(s.ctx, ref.AnnouncementID, 1, "key-exp"); err != nil {
		s.t.Fatalf("Expire: %v", err)
	}
	return ref
}

// AC20, BR12: expire now sets EXPIRED and `ended_at`; one activity line holds the id and the number only.
func TestExpireEndsAPublishedVersionNow(t *testing.T) {
	s := newPEnv(t, nil)
	ref := s.publishedRef(1, "key-pub")
	before := s.activityLines(ref.AnnouncementID)

	got, err := s.svc.Expire(s.ctx, ref.AnnouncementID, 1, "key-exp")
	if err != nil {
		t.Fatalf("Expire: %v", err)
	}
	if got != ref || s.status(ref.VersionID) != "EXPIRED" {
		t.Fatalf("ref = %+v, status = %s", got, s.status(ref.VersionID))
	}
	ended := queryString(t, s.pool, `SELECT to_char(ended_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI') FROM announcement_versions WHERE id = $1`, ref.VersionID)
	if ended != "2026-12-23T10:00" {
		t.Fatalf("ended_at = %s", ended)
	}
	if n := s.activityLines(ref.AnnouncementID); n != before+1 {
		t.Fatalf("activity lines = %d, want %d", n, before+1)
	}
}

// AC4: an EXPIRED version cannot go back to PUBLISHED or SCHEDULED; no row changes.
func TestAnExpiredVersionCannotBePublishedOrScheduledAgain(t *testing.T) {
	s := newPEnv(t, nil)
	ref := s.expired(1)
	requests, jobsBefore := s.requestRows(), s.notifyJobs()
	snapshot := func() string {
		return queryString(t, s.pool, `SELECT status::text || '|' || coalesce(ended_at::text, '') || '|' || coalesce(publish_at::text, '')
			FROM announcement_versions WHERE id = $1`, ref.VersionID)
	}
	want := snapshot()

	_, err := s.svc.Publish(s.ctx, ref.AnnouncementID, 1, "key-again")
	wantApp(t, err, 409, announcement.CodeInvalidTransition)
	_, err = s.svc.Schedule(s.ctx, ref.AnnouncementID, 1, "key-again-2", time.Date(2026, 12, 24, 1, 0, 0, 0, time.UTC))
	wantApp(t, err, 409, announcement.CodeInvalidTransition)
	_, err = s.svc.Expire(s.ctx, ref.AnnouncementID, 1, "key-again-3")
	wantApp(t, err, 409, announcement.CodeInvalidTransition)
	if got := snapshot(); got != want || s.requestRows() != requests || s.notifyJobs() != jobsBefore {
		t.Fatalf("a refused transition changed a row: %q -> %q", want, got)
	}
}

// Expire accepts only a PUBLISHED version: a DRAFT, a SCHEDULED, and a SUPERSEDED version answer 409.
func TestExpireRefusesAVersionThatIsNotPublished(t *testing.T) {
	s := newPEnv(t, nil)
	draft := s.draftWithRecipients(1)
	_, err := s.svc.Expire(s.ctx, draft.AnnouncementID, 1, "key-draft")
	wantApp(t, err, 409, announcement.CodeInvalidTransition)

	scheduled := s.draftWithRecipients(1)
	if _, err := s.svc.Schedule(s.ctx, scheduled.AnnouncementID, 1, "key-sch", time.Date(2026, 12, 24, 1, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	_, err = s.svc.Expire(s.ctx, scheduled.AnnouncementID, 1, "key-sch-exp")
	wantApp(t, err, 409, announcement.CodeInvalidTransition)

	ref := s.publishedRef(1, "key-p1")
	correction, err := s.svc.CreateCorrection(s.ctx, ref.AnnouncementID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.svc.Publish(s.ctx, ref.AnnouncementID, correction.Number, "key-p2"); err != nil {
		t.Fatal(err)
	}
	_, err = s.svc.Expire(s.ctx, ref.AnnouncementID, 1, "key-sup")
	wantApp(t, err, 409, announcement.CodeInvalidTransition)
	if s.status(ref.VersionID) != "SUPERSEDED" {
		t.Fatal("a refused expire changed the superseded version")
	}
	_, err = s.svc.Expire(s.ctx, ref.AnnouncementID, 9, "key-none")
	wantApp(t, err, 404, "")
}

// AC22: an EXPIRED version archives; a PUBLISHED version answers 409. The recipients and the acknowledgements stay.
func TestArchiveTakesAnExpiredVersionAndKeepsTheHistory(t *testing.T) {
	s := newPEnv(t, nil)
	pub := s.publishedRef(1, "key-pub-a")
	_, err := s.svc.Archive(s.ctx, pub.AnnouncementID, 1, "key-arch-early")
	wantApp(t, err, 409, announcement.CodeInvalidTransition)
	if s.status(pub.VersionID) != "PUBLISHED" {
		t.Fatal("a refused archive changed the version")
	}

	recipient := queryString(t, s.pool, `SELECT r.id || '|' || e.id || '|' || e.account_id FROM announcement_recipients r
		JOIN employees e ON e.id = r.employee_id WHERE r.announcement_id = $1`, pub.AnnouncementID)
	var rid, eid, aid string
	parts := splitBar(recipient)
	rid, eid, aid = parts[0], parts[1], parts[2]
	if err := s.acknowledge(pub.AnnouncementID, pub.VersionID, rid, eid, aid); err != nil {
		t.Fatalf("acknowledge fixture: %v", err)
	}
	if _, err := s.svc.Expire(s.ctx, pub.AnnouncementID, 1, "key-exp-a"); err != nil {
		t.Fatal(err)
	}

	before := s.activityLines(pub.AnnouncementID)
	got, err := s.svc.Archive(s.ctx, pub.AnnouncementID, 1, "key-arch")
	if err != nil {
		t.Fatalf("Archive: %v", err)
	}
	if got != pub || s.status(pub.VersionID) != "ARCHIVED" {
		t.Fatalf("ref = %+v, status = %s", got, s.status(pub.VersionID))
	}
	if n := s.activityLines(pub.AnnouncementID); n != before+1 {
		t.Fatalf("activity lines = %d, want %d", n, before+1)
	}
	if s.recipientRows(pub.AnnouncementID) != 1 ||
		queryInt(t, s.pool, `SELECT count(*)::int FROM announcement_acknowledgements WHERE announcement_id = $1`, pub.AnnouncementID) != 1 {
		t.Fatal("archive removed the recipients or the acknowledgements")
	}
	if queryInt(t, s.pool, `SELECT (ended_at IS NOT NULL)::int FROM announcement_versions WHERE id = $1`, pub.VersionID) != 1 {
		t.Fatal("archive cleared ended_at")
	}
	_, err = s.svc.Archive(s.ctx, pub.AnnouncementID, 1, "key-arch-2")
	wantApp(t, err, 409, announcement.CodeInvalidTransition)
}

func splitBar(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '|' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

// AC23, BR14: expire and archive replay the same key, refuse another request with it, and keep the key per action.
func TestExpireAndArchiveAreIdempotent(t *testing.T) {
	s := newPEnv(t, nil)
	ref := s.publishedRef(1, "key-pub")
	other := s.publishedRef(1, "key-pub-2")

	first, err := s.svc.Expire(s.ctx, ref.AnnouncementID, 1, "Key-Exp")
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.svc.Expire(s.ctx, ref.AnnouncementID, 1, "key-exp")
	if err != nil || again != first {
		t.Fatalf("replay = %+v, %v; want %+v", again, err, first)
	}
	_, err = s.svc.Expire(s.ctx, other.AnnouncementID, 1, "key-exp")
	wantApp(t, err, 409, announcement.CodeIdempotencyConflict)
	if s.status(other.VersionID) != "PUBLISHED" {
		t.Fatal("a conflicting request changed the other version")
	}
	_, err = s.svc.Archive(s.ctx, ref.AnnouncementID, 1, "key-exp")
	wantApp(t, err, 409, announcement.CodeIdempotencyConflict)

	a1, err := s.svc.Archive(s.ctx, ref.AnnouncementID, 1, "key-arch")
	if err != nil {
		t.Fatal(err)
	}
	a2, err := s.svc.Archive(s.ctx, ref.AnnouncementID, 1, "key-arch")
	if err != nil || a2 != a1 {
		t.Fatalf("archive replay = %+v, %v; want %+v", a2, err, a1)
	}
	if queryInt(t, s.pool, `SELECT count(*)::int FROM announcement_requests WHERE action IN ('expire', 'archive')`) != 2 {
		t.Fatal("a replay wrote a second request row")
	}
}

// BR7, S05: out of the company scope answers the same 404 as an unknown id; nothing changes.
func TestExpireAndArchiveOutsideTheScopeAnswer404(t *testing.T) {
	s := newPEnv(t, nil)
	ref := s.publishedRef(1, "key-pub")
	scoped := s.scopedCtx(s.companyB)

	_, err := s.svc.Expire(scoped, ref.AnnouncementID, 1, "key-x")
	wantApp(t, err, 404, "")
	_, err = s.svc.Archive(scoped, ref.AnnouncementID, 1, "key-y")
	wantApp(t, err, 404, "")
	if s.status(ref.VersionID) != "PUBLISHED" {
		t.Fatal("a refused request changed the version")
	}
}

// T08: parallel expires with one key have one effect; every call returns the same result.
func TestParallelExpiresWithOneKeyHaveOneEffect(t *testing.T) {
	s := newPEnv(t, nil)
	ref := s.publishedRef(1, "key-pub")

	const n = 6
	var wg sync.WaitGroup
	results := make([]publishResult, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i].ref, results[i].err = s.svc.Expire(s.ctx, ref.AnnouncementID, 1, "same-key")
		}()
	}
	wg.Wait()
	for i, r := range results {
		if r.err != nil || r.ref != ref {
			t.Fatalf("call %d = %+v, %v", i, r.ref, r.err)
		}
	}
	if queryInt(t, s.pool, `SELECT count(*)::int FROM announcement_requests WHERE action = 'expire'`) != 1 {
		t.Fatal("more than one expire request row")
	}
}

// T07, AC20: the expire action and the expiry job (ExpireDue, T22) run together: one effect.
func TestParallelExpireAndTheJobTransitionHaveOneEffect(t *testing.T) {
	for round := 0; round < 5; round++ {
		s := newPEnv(t, nil)
		ref := s.publishedRef(1, "key-pub")
		// The default display days are 14, so a clock 15 days later makes the version due for the job.
		job := s.jobsAt(testNow.Add(15 * 24 * time.Hour))

		var wg sync.WaitGroup
		var expireErr error
		var jobRes announcement.DueResult
		var jobErr error
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, expireErr = s.svc.Expire(s.ctx, ref.AnnouncementID, 1, "key-exp")
		}()
		go func() {
			defer wg.Done()
			jobRes, jobErr = job.ExpireDue(context.Background())
		}()
		wg.Wait()

		if jobErr != nil {
			t.Fatal(jobErr)
		}
		if jobRes.Failed != 0 {
			t.Fatalf("round %d: the job failed a version: %+v", round, jobRes)
		}
		effects := jobRes.Done
		if expireErr == nil {
			effects++
		} else {
			wantApp(t, expireErr, 409, announcement.CodeInvalidTransition)
		}
		if effects != 1 || s.status(ref.VersionID) != "EXPIRED" {
			t.Fatalf("round %d: effects = %d, status = %s; want 1 and EXPIRED", round, effects, s.status(ref.VersionID))
		}
	}
}

// T09, D14 step 1: a held advisory lock on the expire request key makes a second request with that key wait; after the
// release it replays the committed request.
func TestAHeldRequestLockMakesTheSameExpireKeyWait(t *testing.T) {
	s := newPEnv(t, nil)
	ref := s.publishedRef(1, "key-pub")

	release := holdTx(t, s, `SELECT pg_advisory_xact_lock($1::int, hashtext($2::text))`,
		int32(announcement.LockNamespaceRequest), "acc:held-exp")
	out := make(chan publishResult, 1)
	go func() {
		r, err := s.svc.Expire(s.ctx, ref.AnnouncementID, 1, "Held-Exp")
		out <- publishResult{r, err}
	}()
	wantBlocked(t, out, "expire request lock")
	if s.status(ref.VersionID) != "PUBLISHED" {
		t.Fatal("the expire ran while the request lock was held")
	}

	release()
	r := wantDone(t, out, "expire request lock")
	if r.err != nil || r.ref != ref || s.status(ref.VersionID) != "EXPIRED" {
		t.Fatalf("result = %+v, %v, status = %s", r.ref, r.err, s.status(ref.VersionID))
	}
}
