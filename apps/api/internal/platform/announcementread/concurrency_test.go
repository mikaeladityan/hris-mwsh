package announcementread_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/announcementread"
)

// settle is the time that a call must stay blocked by a held lock before the test treats it as blocked.
const settle = 400 * time.Millisecond

type ackResult struct {
	ack announcementread.Acknowledgement
	err error
}

// ackAsync runs Acknowledge in a goroutine.
func (e *env) ackAsync(p person, announcementID, versionID string) <-chan ackResult {
	out := make(chan ackResult, 1)
	go func() {
		a, err := e.ack(p, announcementID, versionID)
		out <- ackResult{a, err}
	}()
	return out
}

func wantAckBlocked(t *testing.T, out <-chan ackResult, what string) {
	t.Helper()
	select {
	case r := <-out:
		t.Fatalf("%s: the call returned while the lock was held (err = %v)", what, r.err)
	case <-time.After(settle):
	}
}

func wantAckDone(t *testing.T, out <-chan ackResult, what string) ackResult {
	t.Helper()
	select {
	case r := <-out:
		return r
	case <-time.After(10 * time.Second):
		t.Fatalf("%s: the call did not finish after the release", what)
		return ackResult{}
	}
}

// T07, AC28, L393: parallel requests of one recipient for one version give one row and one activity line. Every call
// answers success with the same row; one of them has Created true.
func TestParallelAcknowledgesGiveOneRow(t *testing.T) {
	e := newEnv(t)
	p := e.employee()
	id, version := e.published(base, true, nil, p)
	hash := e.versionHash(version)

	const n = 8
	var wg sync.WaitGroup
	results := make([]ackResult, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			a, err := e.svc.Acknowledge(ctxOf(p), p.accountID, id, announcementread.AckInput{VersionID: version, ContentHash: hash})
			results[i] = ackResult{a, err}
		}()
	}
	wg.Wait()

	created := 0
	for i, r := range results {
		if r.err != nil {
			t.Fatalf("call %d: %v", i, r.err)
		}
		if r.ack.ID != results[0].ack.ID {
			t.Fatalf("call %d returned row %s, call 0 returned %s", i, r.ack.ID, results[0].ack.ID)
		}
		if r.ack.Created {
			created++
		}
	}
	if created != 1 {
		t.Fatalf("created = %d, want 1", created)
	}
	if e.ackRows(id) != 1 || e.ackLines() != 1 {
		t.Fatalf("rows = %d, lines = %d; want 1 and 1", e.ackRows(id), e.ackLines())
	}
}

// L356, BR15: a held FOR SHARE on the version delays a publish that supersedes it. The acknowledge takes this lock, so
// a correction cannot supersede a version between the check and the insert of an acknowledgement.
func TestAHeldShareLockOnTheVersionDelaysTheSupersede(t *testing.T) {
	e := newEnv(t)
	p := e.employee()
	id, v1 := e.published(base.Add(-time.Hour), true, nil, p)
	v2 := e.draft(id, 2, true, nil)

	tx, err := e.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background()) //nolint:errcheck // rolled back after a commit is a no-op
	if _, err := tx.Exec(context.Background(), `SELECT id FROM announcement_versions WHERE id = $1 FOR SHARE`, v1); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := e.pool.Exec(context.Background(), `UPDATE announcement_versions SET status = 'SUPERSEDED', updated_at = now() WHERE id = $1`, v1)
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("the supersede returned while the share lock was held (err = %v)", err)
	case <-time.After(settle):
	}
	if err := tx.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("supersede: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the supersede did not finish after the release")
	}
	e.publishAt(v2, base)
}

// BR15, AC47: a publish that supersedes version 1 holds its row. A recipient that acknowledges version 1 waits for
// the commit and then answers 409 that names version 2; no row is stored.
func TestAcknowledgeWaitsForAPublishThatSupersedesTheVersion(t *testing.T) {
	e := newEnv(t)
	p := e.employee()
	id, v1 := e.published(base.Add(-time.Hour), true, nil, p)
	v2 := e.draft(id, 2, true, nil)

	tx, err := e.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background()) //nolint:errcheck // rolled back after a commit is a no-op
	if _, err := tx.Exec(context.Background(), `UPDATE announcement_versions SET status = 'SUPERSEDED', updated_at = now() WHERE id = $1`, v1); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(context.Background(), `UPDATE announcement_versions SET status = 'PUBLISHED', published_at = $2,
		content_hash = encode(sha256(convert_to(jsonb_build_array(title, body)::text, 'UTF8')), 'hex'),
		display_ends_at = $2::timestamptz + interval '14 days', settings_versions = '{}'::jsonb, updated_at = now()
		WHERE id = $1`, v2, base); err != nil {
		t.Fatal(err)
	}

	out := e.ackAsync(p, id, v1)
	wantAckBlocked(t, out, "acknowledge during the supersede")
	if err := tx.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}
	r := wantAckDone(t, out, "acknowledge after the commit")
	wantNotCurrent(t, r.err, v2, 2)
	if e.ackRows(id) != 0 || e.ackLines() != 0 {
		t.Fatalf("a refused request left %d rows and %d lines", e.ackRows(id), e.ackLines())
	}
}
