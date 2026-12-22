package announcementread_test

import (
	"context"
	"regexp"
	"testing"
	"time"
)

var hexHash = regexp.MustCompile(`^[0-9a-f]{64}$`)

// The detail holds the text and the hash of the visible version, the display end, and the own acknowledgement.
func TestGetReturnsTheTextTheHashAndTheOwnAcknowledgement(t *testing.T) {
	e := newEnv(t)
	p := e.employee()
	id, version := e.published(base.Add(-time.Hour), true, day("2026-12-30"), p)

	got, err := e.svc.Get(context.Background(), p.accountID, id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	wantHash := queryString(t, e.pool, `SELECT content_hash FROM announcement_versions WHERE id = $1`, version)
	if got.VersionID != version || got.VersionNumber != 1 || got.Title != "Judul 1" || got.Body != "Isi pengumuman" ||
		got.ContentHash != wantHash || !hexHash.MatchString(got.ContentHash) || got.Status != "PUBLISHED" ||
		!got.Pending || got.Overdue || got.AcknowledgedAt != nil || got.DueDate == nil ||
		!got.DisplayEndsAt.Equal(base.Add(-time.Hour).Add(14*24*time.Hour)) {
		t.Fatalf("detail = %+v", got)
	}

	e.acknowledge(id, version, p)
	got, err = e.svc.Get(context.Background(), p.accountID, id)
	if err != nil || got.Pending || got.AcknowledgedAt == nil {
		t.Fatalf("after the acknowledgement: %+v, %v; want not pending with a time", got, err)
	}
}

// An EXPIRED version is still readable, and it is not pending.
func TestGetShowsAnExpiredVersion(t *testing.T) {
	e := newEnv(t)
	p := e.employee()
	id, version := e.published(base.Add(-time.Hour), true, nil, p)
	e.setStatus(version, "EXPIRED")
	got, err := e.svc.Get(context.Background(), p.accountID, id)
	if err != nil || got.Status != "EXPIRED" || got.Pending {
		t.Fatalf("detail = %+v, %v; want EXPIRED and not pending", got, err)
	}
}

// AC32: an account with no employee, an announcement that is not own, an announcement with no visible version, an
// archived one, and an unknown id all answer the same 404.
func TestGetAnswersTheSame404ForEveryRowThatIsNotVisible(t *testing.T) {
	e := newEnv(t)
	own, other := e.employee(), e.employee()
	ownID, _ := e.published(base, true, nil, own)
	draftOnly := e.announcement()
	e.draft(draftOnly, 1, true, nil)
	e.recipient(draftOnly, other)
	scheduledOnly := e.announcement()
	e.schedule(e.draft(scheduledOnly, 1, true, nil))
	e.recipient(scheduledOnly, other)
	archived, archivedVersion := e.published(base, true, nil, other)
	e.setStatus(archivedVersion, "EXPIRED")
	e.setStatus(archivedVersion, "ARCHIVED")

	cases := map[string][2]string{
		"no employee":    {e.accountWithoutEmployee(), ownID},
		"not own":        {other.accountID, ownID},
		"draft only":     {other.accountID, draftOnly},
		"scheduled only": {other.accountID, scheduledOnly},
		"archived":       {other.accountID, archived},
		"unknown id":     {own.accountID, "00000000-0000-4000-8000-000000000001"},
	}
	var message string
	for name, c := range cases {
		_, err := e.svc.Get(context.Background(), c[0], c[1])
		app := wantApp(t, err, 404, "")
		if message == "" {
			message = app.Message
		}
		if app.Message != message {
			t.Fatalf("%s: message %q differs from %q", name, app.Message, message)
		}
	}
}
