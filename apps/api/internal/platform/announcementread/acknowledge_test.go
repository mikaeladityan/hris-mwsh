package announcementread_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/announcementread"
)

func wantNotCurrent(t *testing.T, err error, current string, number int) {
	t.Helper()
	app := wantApp(t, err, 409, announcementread.CodeVersionNotCurrent)
	got, ok := app.Details.(announcementread.CurrentVersion)
	if !ok || got.VersionID != current || got.VersionNumber != number {
		t.Fatalf("details = %#v, want version %d (%s)", app.Details, number, current)
	}
}

// AC24, BR15, BR16, BR25, AC44: the first acknowledgement stores one row with the hash, the account, and the server
// time, and writes one activity line with the employee number and the version number only.
func TestAcknowledgeStoresOneRowAndOneActivityLine(t *testing.T) {
	e := newEnv(t)
	p := e.employee()
	id, version := e.published(base.Add(-time.Hour), true, nil, p)

	got, err := e.ack(p, id, version)
	if err != nil {
		t.Fatalf("Acknowledge: %v", err)
	}
	if !got.Created || got.AnnouncementID != id || got.VersionID != version || got.ContentHash != e.versionHash(version) || got.ID == "" {
		t.Fatalf("result = %+v", got)
	}
	accountID := queryString(t, e.pool, `SELECT account_id FROM announcement_acknowledgements WHERE id = $1`, got.ID)
	if accountID != p.accountID {
		t.Fatalf("stored account = %s, want %s", accountID, p.accountID)
	}
	if age := time.Since(got.AcknowledgedAt); age < 0 || age > time.Minute {
		t.Fatalf("acknowledged_at = %v, want the server time", got.AcknowledgedAt)
	}

	number := queryString(t, e.pool, `SELECT employee_number FROM employees WHERE id = $1`, p.employeeID)
	line := queryString(t, e.pool, `SELECT description FROM logging_activities WHERE description LIKE 'Karyawan % mengakui pengumuman versi %'`)
	if line != "Karyawan "+number+" mengakui pengumuman versi 1" {
		t.Fatalf("activity line = %q", line)
	}
	for _, secret := range []string{id, version, "Judul", "Isi pengumuman"} {
		if strings.Contains(line, secret) {
			t.Fatalf("the activity line holds %q", secret)
		}
	}

	// The list shows the row as acknowledged.
	if item := e.list(p.accountID, announcementread.ListInput{}).Items[0]; item.Pending || item.AcknowledgedAt == nil {
		t.Fatalf("item = %+v, want not pending", item)
	}
}

// AC28, BR16: a repeat returns the same row and the count stays 1; it writes no second activity line.
func TestAcknowledgeRepeatReturnsTheSameRow(t *testing.T) {
	e := newEnv(t)
	p := e.employee()
	id, version := e.published(base, true, nil, p)
	first, err := e.ack(p, id, version)
	if err != nil {
		t.Fatal(err)
	}
	again, err := e.ack(p, id, version)
	if err != nil {
		t.Fatal(err)
	}
	if again.Created || again.ID != first.ID || !again.AcknowledgedAt.Equal(first.AcknowledgedAt) {
		t.Fatalf("repeat = %+v, first = %+v", again, first)
	}
	if e.ackRows(id) != 1 || e.ackLines() != 1 {
		t.Fatalf("rows = %d, lines = %d; want 1 and 1", e.ackRows(id), e.ackLines())
	}
}

// AC25, BR15: version 2 is current; a recipient with no row for version 1 sends version 1 and gets 409 that names
// version 2; no row and no activity line.
func TestAcknowledgeOfAnOldVersionAnswers409NamingTheCurrentOne(t *testing.T) {
	e := newEnv(t)
	p := e.employee()
	id, v1 := e.published(base.Add(-2*time.Hour), true, nil, p)
	v2 := e.draft(id, 2, true, nil)
	e.setStatus(v1, "SUPERSEDED")
	e.publishAt(v2, base.Add(-time.Hour))

	_, err := e.ack(p, id, v1)
	wantNotCurrent(t, err, v2, 2)
	if e.ackRows(id) != 0 || e.ackLines() != 0 {
		t.Fatalf("a refused request left %d rows and %d lines", e.ackRows(id), e.ackLines())
	}
	if _, err := e.ack(p, id, v2); err != nil {
		t.Fatalf("version 2: %v", err)
	}
}

// AC26: the right version id with a wrong hash answers 409; nothing is stored.
func TestAcknowledgeWithAWrongHashAnswers409(t *testing.T) {
	e := newEnv(t)
	p := e.employee()
	id, version := e.published(base, true, nil, p)
	// The stored hash is lower-case hex (check content_hash_format_check). The upper-case form must differ from it, or the
	// case would test nothing (qt13-F1).
	stored := e.versionHash(version)
	upper := strings.ToUpper(stored)
	if upper == stored {
		t.Fatalf("the hash %s has no letter; the upper-case case needs one", stored)
	}
	for _, hash := range []string{strings.Repeat("a", 64), "", upper} {
		_, err := e.svc.Acknowledge(ctxOf(p), p.accountID, id, announcementread.AckInput{VersionID: version, ContentHash: hash})
		wantNotCurrent(t, err, version, 1)
	}
	if e.ackRows(id) != 0 {
		t.Fatal("a refused request stored a row")
	}

	// A wrong hash with an existing row is not a repeat: it answers 409 and leaves the row.
	if _, err := e.ack(p, id, version); err != nil {
		t.Fatal(err)
	}
	_, err := e.svc.Acknowledge(ctxOf(p), p.accountID, id, announcementread.AckInput{VersionID: version, ContentHash: strings.Repeat("b", 64)})
	wantNotCurrent(t, err, version, 1)
	if e.ackRows(id) != 1 {
		t.Fatalf("rows = %d, want 1", e.ackRows(id))
	}
}

// AC27: an EXPIRED version answers 409; a version that does not require acknowledgement answers 409 and stores no row.
func TestAcknowledgeOfAnExpiredOrNotRequiredVersionAnswers409(t *testing.T) {
	e := newEnv(t)
	p := e.employee()
	expired, expiredVersion := e.published(base.Add(-time.Hour), true, nil, p)
	e.setStatus(expiredVersion, "EXPIRED")
	notRequired, notRequiredVersion := e.published(base, false, nil, p)

	_, err := e.ack(p, expired, expiredVersion)
	wantNotCurrent(t, err, expiredVersion, 1)
	_, err = e.ack(p, notRequired, notRequiredVersion)
	wantNotCurrent(t, err, notRequiredVersion, 1)
	if e.ackRows(expired)+e.ackRows(notRequired) != 0 {
		t.Fatal("a refused request stored a row")
	}
}

// AC27, BR16: a recipient that acknowledged before the version expired gets 200 and the existing row afterwards.
func TestAcknowledgeRepeatAfterTheVersionExpiredReturnsTheRow(t *testing.T) {
	e := newEnv(t)
	p := e.employee()
	id, version := e.published(base.Add(-time.Hour), true, nil, p)
	first, err := e.ack(p, id, version)
	if err != nil {
		t.Fatal(err)
	}
	e.setStatus(version, "EXPIRED")
	again, err := e.ack(p, id, version)
	if err != nil || again.Created || again.ID != first.ID {
		t.Fatalf("repeat after expiry = %+v, %v; want the first row", again, err)
	}
}

// AC32: an account with no employee, an employee who is not a recipient, a draft, a scheduled, an archived, and an
// unknown announcement all answer the same 404, and no row exists.
func TestAcknowledgeAnswers404ForARowThatIsNotOwnOrNotVisible(t *testing.T) {
	e := newEnv(t)
	own, other := e.employee(), e.employee()
	ownID, ownVersion := e.published(base, true, nil, own)
	draftOnly := e.announcement()
	draftVersion := e.draft(draftOnly, 1, true, nil)
	e.recipient(draftOnly, other)
	scheduledOnly := e.announcement()
	scheduledVersion := e.draft(scheduledOnly, 1, true, nil)
	e.schedule(scheduledVersion)
	e.recipient(scheduledOnly, other)
	archived, archivedVersion := e.published(base, true, nil, other)
	e.setStatus(archivedVersion, "EXPIRED")
	e.setStatus(archivedVersion, "ARCHIVED")
	noEmployee := person{accountID: e.accountWithoutEmployee()}

	cases := map[string]struct {
		who                     person
		announcement, versionID string
	}{
		"no employee":     {noEmployee, ownID, ownVersion},
		"not a recipient": {other, ownID, ownVersion},
		"draft only":      {other, draftOnly, draftVersion},
		"scheduled only":  {other, scheduledOnly, scheduledVersion},
		"archived":        {other, archived, archivedVersion},
		"unknown":         {own, "00000000-0000-4000-8000-000000000001", ownVersion},
	}
	var message string
	for name, c := range cases {
		_, err := e.svc.Acknowledge(ctxOf(c.who), c.who.accountID, c.announcement,
			announcementread.AckInput{VersionID: c.versionID, ContentHash: strings.Repeat("0", 64)})
		app := wantApp(t, err, 404, "")
		if message == "" {
			message = app.Message
		}
		if app.Message != message {
			t.Fatalf("%s: message %q differs from %q", name, app.Message, message)
		}
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM announcement_acknowledgements`); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}
}

// A version id of another announcement, or an unknown version id, answers 409 and shows no data of that version.
func TestAcknowledgeWithAForeignOrUnknownVersionIDAnswers409(t *testing.T) {
	e := newEnv(t)
	p := e.employee()
	id, version := e.published(base, true, nil, p)
	_, foreignVersion := e.published(base, true, nil, p)

	_, err := e.svc.Acknowledge(ctxOf(p), p.accountID, id, announcementread.AckInput{VersionID: foreignVersion, ContentHash: e.versionHash(foreignVersion)})
	wantNotCurrent(t, err, version, 1)
	_, err = e.svc.Acknowledge(ctxOf(p), p.accountID, id, announcementread.AckInput{VersionID: "00000000-0000-4000-8000-000000000002", ContentHash: strings.Repeat("0", 64)})
	wantNotCurrent(t, err, version, 1)
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM announcement_acknowledgements`); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}
}

// AC47, BR15, BR16: with version 2 SCHEDULED, version 1 is acknowledged once. After version 2 publishes, the
// recipient that acknowledged version 1 sends it again and gets the existing row; a recipient that never acknowledged
// it gets 409 that names version 2.
func TestAcknowledgeWhileVersionTwoIsScheduledAndAfterItPublishes(t *testing.T) {
	e := newEnv(t)
	done, late := e.employee(), e.employee()
	id, v1 := e.published(base.Add(-2*time.Hour), true, nil, done, late)
	v2 := e.draft(id, 2, true, nil)
	e.schedule(v2)

	first, err := e.ack(done, id, v1)
	if err != nil || !first.Created {
		t.Fatalf("version 1 while scheduled: %+v, %v", first, err)
	}
	if e.ackRows(id) != 1 {
		t.Fatalf("rows = %d, want 1", e.ackRows(id))
	}

	e.setStatus(v1, "SUPERSEDED")
	e.publishAt(v2, base.Add(-time.Hour))

	again, err := e.ack(done, id, v1)
	if err != nil || again.Created || again.ID != first.ID {
		t.Fatalf("repeat after version 2: %+v, %v; want the existing row", again, err)
	}
	_, err = e.ack(late, id, v1)
	wantNotCurrent(t, err, v2, 2)

	// AC34: the recipient of version 1 is pending for version 2, and acknowledges it in a new row.
	if item := e.list(done.accountID, announcementread.ListInput{}).Items[0]; !item.Pending || item.VersionNumber != 2 {
		t.Fatalf("item = %+v, want pending version 2", item)
	}
	second, err := e.ack(done, id, v2)
	if err != nil || !second.Created || second.ID == first.ID || e.ackRows(id) != 2 {
		t.Fatalf("version 2: %+v, %v, rows %d", second, err, e.ackRows(id))
	}
}

// S02, BR25: a request context with no user cannot write an acknowledgement, and the transaction rolls back.
func TestAcknowledgeWithNoRequestUserStoresNothing(t *testing.T) {
	e := newEnv(t)
	p := e.employee()
	id, version := e.published(base, true, nil, p)
	_, err := e.svc.Acknowledge(context.Background(), p.accountID, id, announcementread.AckInput{VersionID: version, ContentHash: e.versionHash(version)})
	if err == nil {
		t.Fatal("Acknowledge with no request user succeeded")
	}
	if e.ackRows(id) != 0 {
		t.Fatal("the row stays after the activity line failed")
	}
}
