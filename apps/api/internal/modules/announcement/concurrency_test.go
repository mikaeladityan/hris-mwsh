package announcement_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement"
)

// settle is how long a test waits before it concludes that a call is blocked on a lock.
const settle = 400 * time.Millisecond

// holdTx opens a transaction, runs the lock statement, and returns the release function (a rollback). The test calls
// release once; the cleanup is a second, harmless call.
func holdTx(t *testing.T, s *sEnv, lockSQL string, args ...any) (release func()) {
	t.Helper()
	tx, err := s.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	release = func() { once.Do(func() { _ = tx.Rollback(context.Background()) }) }
	t.Cleanup(release)
	if _, err := tx.Exec(context.Background(), lockSQL, args...); err != nil {
		t.Fatalf("hold lock: %v", err)
	}
	return release
}

// publishAsync starts a Publish and returns its result channel.
func publishAsync(s *sEnv, announcementID string, number int, key string) <-chan publishResult {
	out := make(chan publishResult, 1)
	go func() {
		ref, err := s.svc.Publish(s.ctx, announcementID, number, key)
		out <- publishResult{ref, err}
	}()
	return out
}

type publishResult struct {
	ref announcement.DraftRef
	err error
}

// wantBlocked fails when the call returns while the lock is still held.
func wantBlocked(t *testing.T, out <-chan publishResult, what string) {
	t.Helper()
	select {
	case r := <-out:
		t.Fatalf("%s: the call returned while the lock was held (err = %v)", what, r.err)
	case <-time.After(settle):
	}
}

// wantDone returns the result of a call that the release must free.
func wantDone(t *testing.T, out <-chan publishResult, what string) publishResult {
	t.Helper()
	select {
	case r := <-out:
		return r
	case <-time.After(10 * time.Second):
		t.Fatalf("%s: the call did not finish after the release", what)
		return publishResult{}
	}
}

// T07, BR8, AC49: two publishes of one draft with two keys give one winner; the other answers 409 INVALID_TRANSITION.
// The recipients are fixed once and one notify job exists.
func TestParallelPublishesWithTwoKeysHaveOneWinner(t *testing.T) {
	s := newPEnv(t, nil)
	ref := s.draftWithRecipients(3)

	const n = 6
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = s.svc.Publish(s.ctx, ref.AnnouncementID, 1, "key-"+string(rune('a'+i)))
		}()
	}
	wg.Wait()

	won := 0
	for _, err := range errs {
		if err == nil {
			won++
			continue
		}
		wantApp(t, err, 409, announcement.CodeInvalidTransition)
	}
	if won != 1 {
		t.Fatalf("winners = %d, want 1", won)
	}
	if s.recipientRows(ref.AnnouncementID) != 3 || s.notifyJobs() != 1 || s.requestRows() != 1 {
		t.Fatalf("recipients = %d, jobs = %d, requests = %d; want 3, 1, 1",
			s.recipientRows(ref.AnnouncementID), s.notifyJobs(), s.requestRows())
	}
}

// T08, BR14: parallel publishes with one key and one payload have one effect; every call returns the same result.
func TestParallelPublishesWithOneKeyHaveOneEffect(t *testing.T) {
	s := newPEnv(t, nil)
	ref := s.draftWithRecipients(3)

	const n = 6
	var wg sync.WaitGroup
	results := make([]publishResult, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i].ref, results[i].err = s.svc.Publish(s.ctx, ref.AnnouncementID, 1, "same-key")
		}()
	}
	wg.Wait()

	for i, r := range results {
		if r.err != nil {
			t.Fatalf("call %d: %v", i, r.err)
		}
		if r.ref != ref {
			t.Fatalf("call %d: ref = %+v, want %+v", i, r.ref, ref)
		}
	}
	if s.recipientRows(ref.AnnouncementID) != 3 || s.notifyJobs() != 1 || s.requestRows() != 1 {
		t.Fatalf("recipients = %d, jobs = %d, requests = %d; want 3, 1, 1",
			s.recipientRows(ref.AnnouncementID), s.notifyJobs(), s.requestRows())
	}
}

// T09, D14 step 1: a held advisory lock on the request key makes a second request with that key wait. After the
// release it finds the committed request of the first and replays it.
func TestAHeldRequestLockMakesTheSameKeyWait(t *testing.T) {
	s := newPEnv(t, nil)
	ref := s.draftWithRecipients(1)

	release := holdTx(t, s, `SELECT pg_advisory_xact_lock($1::int, hashtext($2::text))`,
		int32(announcement.LockNamespaceRequest), "acc:held-key")
	out := publishAsync(s, ref.AnnouncementID, 1, "Held-Key")
	wantBlocked(t, out, "request lock")
	if s.status(ref.VersionID) != "DRAFT" {
		t.Fatal("the publish ran while the request lock was held")
	}

	release()
	r := wantDone(t, out, "request lock")
	if r.err != nil || r.ref != ref {
		t.Fatalf("result = %+v, %v", r.ref, r.err)
	}
	if s.status(ref.VersionID) != "PUBLISHED" || s.notifyJobs() != 1 {
		t.Fatal("the publish after the release has no effect")
	}
}

// T09, D14 step 2: a held announcement row lock makes the transition wait; the transition runs after the release.
func TestAHeldAnnouncementRowLockMakesThePublishWait(t *testing.T) {
	s := newPEnv(t, nil)
	ref := s.draftWithRecipients(1)

	release := holdTx(t, s, `SELECT id FROM announcements WHERE id = $1 FOR UPDATE`, ref.AnnouncementID)
	out := publishAsync(s, ref.AnnouncementID, 1, "key-row")
	wantBlocked(t, out, "announcement row lock")
	if s.status(ref.VersionID) != "DRAFT" {
		t.Fatal("the publish ran while the row lock was held")
	}

	release()
	if r := wantDone(t, out, "announcement row lock"); r.err != nil {
		t.Fatalf("publish after the release: %v", r.err)
	}
	if s.status(ref.VersionID) != "PUBLISHED" {
		t.Fatal("the version is not PUBLISHED after the release")
	}
}

// T09, D14 step 3: a `FOR SHARE` lock on the current version (the acknowledge route takes it) delays the supersede of
// a correction publish; the publish finishes after the release.
func TestAHeldShareLockOnTheVersionDelaysTheSupersede(t *testing.T) {
	s := newPEnv(t, nil)
	ref := s.draftWithRecipients(1)
	if _, err := s.svc.Publish(s.ctx, ref.AnnouncementID, 1, "key-v1"); err != nil {
		t.Fatal(err)
	}
	correction, err := s.svc.CreateCorrection(s.ctx, ref.AnnouncementID)
	if err != nil {
		t.Fatal(err)
	}

	release := holdTx(t, s, `SELECT id FROM announcement_versions WHERE id = $1 FOR SHARE`, ref.VersionID)
	out := publishAsync(s, ref.AnnouncementID, correction.Number, "key-v2")
	wantBlocked(t, out, "version share lock")
	if s.status(ref.VersionID) != "PUBLISHED" {
		t.Fatal("the current version was superseded while a reader held it")
	}

	release()
	if r := wantDone(t, out, "version share lock"); r.err != nil {
		t.Fatalf("publish after the release: %v", r.err)
	}
	if s.status(ref.VersionID) != "SUPERSEDED" || s.status(correction.VersionID) != "PUBLISHED" {
		t.Fatalf("statuses = %s, %s", s.status(ref.VersionID), s.status(correction.VersionID))
	}
}
