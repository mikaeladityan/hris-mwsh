package calendar_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar"
	platcal "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/calendar"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// entry is "status|origin|effect|work_from|work_until|name|source_date|source_name|source_day_kind" of one entry,
// with "-" for a null.
func (f *fixture) entry(id string) string {
	f.t.Helper()
	return queryString(f.t, f.pool, `SELECT status::text || '|' || origin::text || '|' || effect::text || '|' || COALESCE(work_from::text, '-') || '|' || COALESCE(work_until::text, '-')
		|| '|' || name || '|' || COALESCE(source_date::text, '-') || '|' || COALESCE(source_name, '-') || '|' || COALESCE(source_day_kind::text, '-')
		FROM calendar_entries WHERE id = $1`, id)
}

// created is the id of the one entry that the request created.
func (f *fixture) created(changeID string) string {
	f.t.Helper()
	return queryString(f.t, f.pool, `SELECT id FROM calendar_entries WHERE created_by_change_id = $1`, changeID)
}

// scopes is "key:live" of every scope row of the entry, ordered by key.
func (f *fixture) scopes(entryID string) string {
	f.t.Helper()
	return queryString(f.t, f.pool, `SELECT COALESCE(string_agg(scope_key || ':' || live::text, ',' ORDER BY scope_key), '') FROM calendar_entry_scopes WHERE entry_id = $1`, entryID)
}

func (f *fixture) liveOn(day string) int {
	f.t.Helper()
	return queryInt(f.t, f.pool, `SELECT count(*)::int FROM calendar_entries WHERE entry_date = $1::date AND status = 'LIVE'`, day)
}

// sourceEntry seeds a live entry of the origin SOURCE with its source name and kind, as an import would write it.
func (f *fixture) sourceEntry(day, name string, scopes ...string) string {
	f.t.Helper()
	id := f.liveEntry(day, "OFF", name, scopes...)
	mustExec(f.t, f.pool, `UPDATE calendar_entries SET source_name = $2, source_day_kind = 'NATIONAL_HOLIDAY' WHERE id = $1`, id, name)
	return id
}

func changeEffect(entryID, effect string, workUntil *string) calendar.ChangeItemInput {
	return calendar.ChangeItemInput{Action: calendar.ActionChange, EntryID: &entryID, Effect: &effect, WorkUntil: workUntil}
}

// C-AC4, C-AC6: an ADD is not visible to the reader before the final approval and is live after it: one MANUAL
// entry with no source value, for every employee type, linked to its request.
func TestTheFinalApprovalOfAnAddMakesTheEntryLiveAndTheReaderReturnsIt(t *testing.T) {
	f := newFixture(t)
	mustExec(t, f.pool, `INSERT INTO calendar_location_assignments (location_id, calendar_id, company_id, period, created_by, updated_at)
		VALUES ($1, $2, $3, '[2026-01-01,)'::daterange, 'hr', now())`, f.locJakarta, f.cal.ID, f.companyA)
	step1, step2 := f.approvers()
	change := f.mustSubmit(f.add("2027-03-11"))
	f.mustApprove(step1, change.ID)
	before, err := platcal.Resolve(context.Background(), f.pool, f.locJakarta, "", date("2027-03-11"))
	if err != nil || before.HasEntry() {
		t.Fatalf("C-AC6: reader before the final approval = %+v, %v, want no entry", before, err)
	}

	got := f.mustApprove(step2, change.ID)

	if got.Status != "APPROVED" || f.steps(change.ID) != "1:APPROVED:appr-1,2:APPROVED:appr-2" {
		t.Fatalf("status = %s, steps = %s", got.Status, f.steps(change.ID))
	}
	id := f.created(change.ID)
	if want := "LIVE|MANUAL|OFF|-|-|Libur Uji|-|-|-"; f.entry(id) != want {
		t.Fatalf("entry = %s, want %s", f.entry(id), want)
	}
	if f.scopes(id) != "*:true" {
		t.Fatalf("scopes = %s, want every type", f.scopes(id))
	}
	after, err := platcal.Resolve(context.Background(), f.pool, f.locJakarta, "", date("2027-03-11"))
	if err != nil || after.EntryID != id || after.Effect != platcal.EffectOff || after.EntryName != "Libur Uji" {
		t.Fatalf("C-AC4: reader after = %+v, %v, want the new entry", after, err)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_changes WHERE id = $1 AND status = 'APPROVED' AND decided_at IS NOT NULL`, change.ID); n != 1 {
		t.Fatal("the request has no decided_at")
	}
}

// BR10: an ADD for one employee type writes one live scope row with that type.
func TestAnAddForOneEmployeeTypeWritesOneScopeRow(t *testing.T) {
	f := newFixture(t)

	change := f.approved(f.add("2027-03-11", f.typeFT))

	if got := f.scopes(f.created(change.ID)); got != f.typeFT+":true" {
		t.Fatalf("scopes = %s, want only the type FT", got)
	}
}

// C-AC16, C-AC63, C-AC58 (apply side), BR35, BR38: an approved MOVE cancels the old entry and creates a new entry on
// the new date with the effect, times, day type, name, employee types, and source values of the old one. The new
// entry links to the old one and has the origin MANUAL; the source date stays the old date, so the next run skips
// both dates.
func TestAnApprovedMoveCancelsTheOldEntryAndKeepsEveryAttributeOnTheNewOne(t *testing.T) {
	f := newFixture(t)
	old := f.sourceEntry("2027-03-11", "Libur Nasional", f.typeFT)
	mustExec(t, f.pool, `UPDATE calendar_entries SET effect = 'HALF', work_until = '12:00' WHERE id = $1`, old)

	change := f.approved(move(old, "2027-03-12"))

	if got := f.entry(old); got != "CANCELLED|SOURCE|HALF|-|12:00:00|Libur Nasional|2027-03-11|Libur Nasional|NATIONAL_HOLIDAY" {
		t.Fatalf("old entry = %s", got)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_entries WHERE id = $1 AND cancelled_by_change_id = $2 AND cancelled_at IS NOT NULL`, old, change.ID); n != 1 {
		t.Fatal("the old entry is not cancelled by the request")
	}
	if f.scopes(old) != f.typeFT+":false" {
		t.Fatalf("old scopes = %s, want the row not live", f.scopes(old))
	}
	id := f.created(change.ID)
	if got := f.entry(id); got != "LIVE|MANUAL|HALF|-|12:00:00|Libur Nasional|2027-03-11|Libur Nasional|NATIONAL_HOLIDAY" {
		t.Fatalf("new entry = %s", got)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_entries e WHERE e.id = $1 AND e.entry_date = '2027-03-12' AND e.moved_from_entry_id = $2 AND e.replaces_entry_id IS NULL
		AND e.day_type_id = (SELECT day_type_id FROM calendar_entries WHERE id = $2)`, id, old); n != 1 {
		t.Fatal("the new entry is not on the new date, linked to the old one, with the day type of the old one")
	}
	if f.scopes(id) != f.typeFT+":true" {
		t.Fatalf("new scopes = %s, want the types of the old entry", f.scopes(id))
	}
	if f.liveOn("2027-03-11") != 0 || f.liveOn("2027-03-12") != 1 {
		t.Fatalf("live entries on the old and the new date = %d and %d, want 0 and 1", f.liveOn("2027-03-11"), f.liveOn("2027-03-12"))
	}
}

// C-AC41, C-AC57, BR26, BR35: an approved MANUAL CHANGE of the effect keeps the source name, date, and kind beside
// the new value. The new entry has the origin MANUAL, links to the old one, and keeps the date and the scopes.
func TestAnApprovedManualChangeKeepsTheSourceValuesAndTheOriginManual(t *testing.T) {
	f := newFixture(t)
	old := f.sourceEntry("2027-03-11", "Libur Nasional", "*")

	change := f.approved(changeEffect(old, "HALF", ptr("12:00")))

	if got := f.entry(old); !strings.HasPrefix(got, "CANCELLED|SOURCE|OFF") {
		t.Fatalf("old entry = %s", got)
	}
	id := f.created(change.ID)
	if got := f.entry(id); got != "LIVE|MANUAL|HALF|-|12:00:00|Libur Nasional|2027-03-11|Libur Nasional|NATIONAL_HOLIDAY" {
		t.Fatalf("C-AC41: new entry = %s", got)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_entries WHERE id = $1 AND entry_date = '2027-03-11' AND replaces_entry_id = $2 AND moved_from_entry_id IS NULL`, id, old); n != 1 {
		t.Fatal("the new entry does not replace the old one on the same date")
	}
	if f.scopes(id) != "*:true" || f.scopes(old) != "*:false" {
		t.Fatalf("scopes = %s and %s", f.scopes(id), f.scopes(old))
	}
}

// BR35, BR38: a CHANGE that names employee types replaces the scopes. The other attributes stay.
func TestAnApprovedChangeOfTheEmployeeTypesReplacesTheScopesAndKeepsTheOtherAttributes(t *testing.T) {
	f := newFixture(t)
	old := f.sourceEntry("2027-03-11", "Libur Nasional", "*")

	change := f.approved(changeTypes(old, f.typePT))

	id := f.created(change.ID)
	if got := f.entry(id); got != "LIVE|MANUAL|OFF|-|-|Libur Nasional|2027-03-11|Libur Nasional|NATIONAL_HOLIDAY" {
		t.Fatalf("new entry = %s", got)
	}
	if f.scopes(id) != f.typePT+":true" || f.scopes(old) != "*:false" {
		t.Fatalf("scopes = %s and %s", f.scopes(id), f.scopes(old))
	}
}

// C-AC59, BR35: an approved SYNC CHANGE writes an entry with the origin SOURCE and the new source name, so the
// next run sees the entry as the source one. Any holder of a step key decides it.
func TestAnApprovedSyncChangeWritesAnEntryOfTheOriginSourceWithTheNewSourceName(t *testing.T) {
	f := newFixture(t)
	step1, step2 := f.approvers()
	old := f.sourceEntry("2027-03-11", "Libur Lama", "*")
	id := f.seedSync(syncItem{action: "CHANGE", entryID: old, name: "Libur Baru"})
	f.mustApprove(step1, id)

	f.mustApprove(step2, id)

	if got := f.entry(old); !strings.HasPrefix(got, "CANCELLED|SOURCE") {
		t.Fatalf("old entry = %s", got)
	}
	newID := f.created(id)
	if got := f.entry(newID); got != "LIVE|SOURCE|OFF|-|-|Libur Baru|2027-03-11|Libur Baru|NATIONAL_HOLIDAY" {
		t.Fatalf("new entry = %s", got)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_entries WHERE id = $1 AND replaces_entry_id = $2`, newID, old); n != 1 {
		t.Fatal("the new entry does not replace the old one")
	}
}

// BR35: an approved REMOVE cancels the entry with the request id and the time, keeps its source values, switches its
// scope rows off, and creates no entry.
func TestAnApprovedRemoveCancelsTheEntryAndKeepsItsSourceValues(t *testing.T) {
	f := newFixture(t)
	old := f.sourceEntry("2027-03-11", "Libur Nasional", f.typeFT, f.typePT)
	entries := f.entryCount()

	change := f.approved(remove(old))

	if got := f.entry(old); got != "CANCELLED|SOURCE|OFF|-|-|Libur Nasional|2027-03-11|Libur Nasional|NATIONAL_HOLIDAY" {
		t.Fatalf("entry = %s", got)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_entries WHERE id = $1 AND cancelled_by_change_id = $2 AND cancelled_at IS NOT NULL`, old, change.ID); n != 1 {
		t.Fatal("the entry is not cancelled by the request")
	}
	want := f.typeFT + ":false," + f.typePT + ":false"
	if f.typePT < f.typeFT {
		want = f.typePT + ":false," + f.typeFT + ":false"
	}
	if f.scopes(old) != want {
		t.Fatalf("scopes = %s, want %s", f.scopes(old), want)
	}
	if f.entryCount() != entries {
		t.Fatalf("entries = %d, want %d: a REMOVE creates no entry", f.entryCount(), entries)
	}
}

// BR10, BR38: one request may free a date and take it again. The REMOVE of B and the MOVE of A onto the date of B
// apply together, because every old entry is cancelled before a new one is written.
func TestARequestMayMoveAnEntryOntoADateThatAnotherItemFrees(t *testing.T) {
	f := newFixture(t)
	a := f.liveEntry("2027-03-11", "OFF", "Libur A", "*")
	b := f.liveEntry("2027-03-12", "OFF", "Libur B", "*")

	change := f.approved(remove(b), move(a, "2027-03-12"))

	if f.entry(b)[:9] != "CANCELLED" || f.entry(a)[:9] != "CANCELLED" {
		t.Fatalf("old entries = %s and %s, want both cancelled", f.entry(a), f.entry(b))
	}
	if f.liveOn("2027-03-11") != 0 || f.liveOn("2027-03-12") != 1 {
		t.Fatalf("live entries = %d and %d, want 0 and 1", f.liveOn("2027-03-11"), f.liveOn("2027-03-12"))
	}
	if f.entry(f.created(change.ID))[:4] != "LIVE" {
		t.Fatal("the moved entry is not live")
	}
}

// C-AC15, BR9, BR10: the third of three ADD items meets a live entry that another request put there after the
// submit. The final approval answers 409 CONFLICT with the item number, and none of the 3 items applies. The
// request stays PENDING with step 1 approved and step 2 still waiting.
func TestTheFinalApprovalAppliesNothingWhenOneItemConflicts(t *testing.T) {
	f := newFixture(t)
	step1, step2 := f.approvers()
	change := f.mustSubmit(f.add("2027-03-11"), f.add("2027-03-12"), f.add("2027-03-13"))
	f.mustApprove(step1, change.ID)
	f.liveEntry("2027-03-13", "OFF", "Libur Lain", "*")
	entries := f.entryCount()

	_, err := f.approve(step2, change.ID)

	wantApp(t, err, 409, "CONFLICT")
	var app *httpx.AppError
	if !errors.As(err, &app) || !strings.Contains(app.Message, "Item 3") {
		t.Fatalf("message = %v, want it to name item 3", err)
	}
	if f.entryCount() != entries || f.liveOn("2027-03-11") != 0 || f.liveOn("2027-03-12") != 0 {
		t.Fatalf("C-AC15: entries = %d (was %d), live on the first dates = %d and %d, want nothing applied", f.entryCount(), entries, f.liveOn("2027-03-11"), f.liveOn("2027-03-12"))
	}
	if f.status(change.ID) != "PENDING" || f.steps(change.ID) != "1:APPROVED:appr-1,2:WAITING:-" {
		t.Fatalf("status = %s, steps = %s, want the decision rolled back", f.status(change.ID), f.steps(change.ID))
	}
}

// BR9: two pending requests name the same entry. The first one applies; the second one finds the entry cancelled at
// its final approval and answers 409 CONFLICT with its item number. It stays PENDING.
func TestAnEntryCancelledByAnotherRequestMakesTheFinalApprovalConflict(t *testing.T) {
	f := newFixture(t)
	step1, step2 := f.approvers()
	entryID := f.liveEntry("2027-03-11", "OFF", "Libur Nasional", "*")
	first := f.mustSubmit(remove(entryID))
	second := f.mustSubmit(move(entryID, "2027-03-20"))
	f.mustApprove(step1, first.ID)
	f.mustApprove(step2, first.ID)
	f.mustApprove(step1, second.ID)

	_, err := f.approve(step2, second.ID)

	wantApp(t, err, 409, "CONFLICT")
	var app *httpx.AppError
	if !errors.As(err, &app) || !strings.Contains(app.Message, "Item 1") {
		t.Fatalf("message = %v, want it to name item 1", err)
	}
	if f.status(second.ID) != "PENDING" || f.liveOn("2027-03-20") != 0 {
		t.Fatalf("status = %s, live on the new date = %d", f.status(second.ID), f.liveOn("2027-03-20"))
	}
}

// BR10, L381: the apply reads the state after it holds the calendar lock. Another transaction puts a live entry on
// the date while the approval waits for the lock; the approval then finds it and answers 409 CONFLICT.
func TestTheApplyChecksTheStateThatItReadsAfterTheCalendarLock(t *testing.T) {
	f := newFixture(t)
	step1, step2 := f.approvers()
	change := f.mustSubmit(f.add("2027-03-11"))
	f.mustApprove(step1, change.ID)

	other := f.holdTx()
	ctx := context.Background()
	if _, err := other.Exec(ctx, `SELECT pg_advisory_xact_lock($1::int, hashtext($2))`, calendarLock, f.cal.ID); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := f.approve(step2, change.ID)
		done <- err
	}()
	assertBlocks(t, done, "the final approval")

	var entryID string
	if err := other.QueryRow(ctx, `INSERT INTO calendar_entries (calendar_id, entry_date, effect, day_type_id, name, status, origin, source_date, created_by_change_id, updated_at)
		VALUES ($1, '2027-03-11', 'OFF', $2, 'Libur Lain', 'LIVE', 'SOURCE', '2027-03-11', $3, now()) RETURNING id`, f.cal.ID, f.dayType, change.ID).Scan(&entryID); err != nil {
		t.Fatal(err)
	}
	if _, err := other.Exec(ctx, `INSERT INTO calendar_entry_scopes (entry_id, calendar_id, entry_date, scope_key, live) VALUES ($1, $2, '2027-03-11', '*', true)`, entryID, f.cal.ID); err != nil {
		t.Fatal(err)
	}
	if err := other.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	wantApp(t, <-done, 409, "CONFLICT")
	if f.status(change.ID) != "PENDING" || f.liveOn("2027-03-11") != 1 {
		t.Fatalf("status = %s, live on the date = %d, want PENDING and only the other entry", f.status(change.ID), f.liveOn("2027-03-11"))
	}
}

// C-AC6: a request that is still PENDING never changes an entry, at any step, and a rejected request neither.
func TestNothingAppliesWithoutTheFinalApproval(t *testing.T) {
	f := newFixture(t)
	step1, _ := f.approvers()
	entryID := f.liveEntry("2027-05-01", "OFF", "Hari Buruh", "*")
	change := f.mustSubmit(move(entryID, "2027-05-02"), f.add("2027-05-03"))
	entries := f.entryCount()

	f.mustApprove(step1, change.ID)

	if f.entryCount() != entries || f.entry(entryID)[:4] != "LIVE" || f.liveOn("2027-05-02") != 0 || f.liveOn("2027-05-03") != 0 {
		t.Fatal("C-AC6: an entry changed before the final approval")
	}
	if _, err := f.svc.CancelChange(f.as(f.hr), change.ID); err != nil {
		t.Fatal(err)
	}
	if f.entryCount() != entries || f.entry(entryID)[:4] != "LIVE" {
		t.Fatal("C-AC6: an entry changed after the cancel")
	}
}
