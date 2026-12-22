package calendar_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// snat and scol build the days of a snapshot.
func snat(day, name string) calendar.SourceDay {
	return calendar.SourceDay{Date: date(day), Kind: calendar.SourceKindNational, Name: name}
}

func scol(day, name string) calendar.SourceDay {
	return calendar.SourceDay{Date: date(day), Kind: calendar.SourceKindCollective, Name: name}
}

var year2027 = []int{2027}

// resetSource empties the source tables. The run tables are not cleared by the calendars truncate of newEnvAt, and
// calendar_changes points at them, so the cleanup truncates the changes first.
func resetSource(t testing.TB, pool *pgxpool.Pool) {
	t.Helper()
	clearSource(t, pool)
	t.Cleanup(func() {
		mustExec(t, pool, `TRUNCATE calendars CASCADE`)
		clearSource(t, pool)
	})
}

// clearSource deletes the runs with their days and years (the years and days restrict the run).
func clearSource(t testing.TB, pool *pgxpool.Pool) {
	t.Helper()
	mustExec(t, pool, `DELETE FROM calendar_source_days`)
	mustExec(t, pool, `DELETE FROM calendar_source_run_years`)
	mustExec(t, pool, `DELETE FROM calendar_source_runs`)
}

// syncSetup clears the source tables, makes sure that the two day types of the sync exist and are active, and makes
// the default calendar follow the source (BR32).
func (f *fixture) syncSetup() {
	f.t.Helper()
	resetSource(f.t, f.pool)
	for code, name := range map[string]string{"HOLIDAY_NATIONAL": "Libur Nasional", "COLLECTIVE_LEAVE": "Cuti Bersama"} {
		mustExec(f.t, f.pool, `INSERT INTO reference_list_items (kind, code, name, active, updated_at) VALUES ('day_type', $1, $2, true, now())
			ON CONFLICT (kind, code) DO UPDATE SET active = true`, code, name)
	}
	setSourceDayTypes(f.t, f.pool, `{"NATIONAL_HOLIDAY":"HOLIDAY_NATIONAL","COLLECTIVE_LEAVE":"COLLECTIVE_LEAVE"}`)
	f.follow(f.cal.ID)
}

// setSourceDayTypes writes the global value of calendar.source_day_types (BR23). The catalog sync writes it in a real
// deployment; the test writes the catalog row too, in case the template has none.
func setSourceDayTypes(t testing.TB, pool *pgxpool.Pool, value string) {
	t.Helper()
	const key = "calendar.source_day_types"
	mustExec(t, pool, `INSERT INTO settings_parameters (key, owner_module, name, value_type, value_schema, scope_levels, updated_at)
		VALUES ($1, 'calendar', $1, 'object'::settings_value_type, '{}'::jsonb, '{global}'::settings_scope_level[], now())
		ON CONFLICT (key) DO NOTHING`, key)
	mustExec(t, pool, `DELETE FROM settings_parameter_versions WHERE parameter_key = $1`, key)
	mustExec(t, pool, `INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
		VALUES ($1, 'global', $2::jsonb, '2020-01-01', now())`, key, value)
	t.Cleanup(func() { mustExec(t, pool, `DELETE FROM settings_parameter_versions WHERE parameter_key = $1`, key) })
}

func (f *fixture) follow(calendarID string) {
	f.t.Helper()
	mustExec(f.t, f.pool, `UPDATE calendars SET follows_source = true, updated_at = now() WHERE id = $1`, calendarID)
}

// startRun inserts the RUNNING run that the worker of T20 creates before it calls the service.
func (f *fixture) startRun() string {
	f.t.Helper()
	return queryString(f.t, f.pool, `INSERT INTO calendar_source_runs (trigger, kind, status, started_at, updated_at)
		VALUES ('MANUAL', 'API', 'RUNNING', now(), now()) RETURNING id`)
}

func (f *fixture) promote(runID string, years []int, days ...calendar.SourceDay) (calendar.PromoteResult, error) {
	return f.svc.PromoteSnapshot(context.Background(), calendar.PromoteInput{RunID: runID, Years: years, Days: days})
}

// mustPromote starts a run and promotes the snapshot on it.
func (f *fixture) mustPromote(years []int, days ...calendar.SourceDay) calendar.PromoteResult {
	f.t.Helper()
	res, err := f.promote(f.startRun(), years, days...)
	if err != nil {
		f.t.Fatalf("promote: %v", err)
	}
	return res
}

// pendingSync is the id of the pending SYNC request of the calendar, or "" when it has none.
func (f *fixture) pendingSync(calendarID string) string {
	f.t.Helper()
	var id string
	err := f.pool.QueryRow(context.Background(), `SELECT id FROM calendar_changes WHERE calendar_id = $1 AND origin = 'SYNC' AND status = 'PENDING'`, calendarID).Scan(&id)
	if err != nil {
		return ""
	}
	return id
}

// syncItems is "action|date|effect|day type code|name" of every item, in seq order. A null is "-".
func (f *fixture) syncItems(changeID string) string {
	f.t.Helper()
	return queryString(f.t, f.pool, `SELECT COALESCE(string_agg(i.action::text || '|' || COALESCE(i.entry_date::text, '-') || '|' || COALESCE(i.effect::text, '-')
		|| '|' || COALESCE(dt.code, '-') || '|' || COALESCE(i.name, '-'), ',' ORDER BY i.seq), '')
		FROM calendar_change_items i LEFT JOIN reference_list_items dt ON dt.kind = i.day_type_kind AND dt.id = i.day_type_id
		WHERE i.change_id = $1`, changeID)
}

func (f *fixture) snapshotRows(runID string) int {
	f.t.Helper()
	return queryInt(f.t, f.pool, `SELECT count(*)::int FROM calendar_source_days WHERE run_id = $1`, runID)
}

func (f *fixture) runRow(runID string) string {
	f.t.Helper()
	return queryString(f.t, f.pool, `SELECT status::text || '|' || rows_fetched || '|' || requests_created || '|' || skipped_overrides || '|' || skipped_past
		FROM calendar_source_runs WHERE id = $1`, runID)
}

// C-AC34, C-AC37, C-AC60, BR25, BR36, BR37: a run stores its days and years, sets SUCCEEDED with its counts, and
// creates one SYNC request for the calendar that follows the source and none for the calendar that does not. The
// request has no maker, names the run, and holds an ADD per day with the effect OFF and the day type of its kind.
// Nothing applies.
func TestARunCreatesOneSyncRequestForACalendarThatFollowsTheSource(t *testing.T) {
	f := newFixture(t)
	f.syncSetup()
	other := f.newCalendar(f.companyA, "Kalender Lain", false)
	systemBefore := queryInt(t, f.pool, `SELECT count(*)::int FROM logging_activities WHERE email = 'system'`)
	runID := f.startRun()

	res, err := f.promote(runID, year2027, snat("2027-03-11", "Libur Nasional"), scol("2027-03-12", "Cuti Bersama"))

	if err != nil {
		t.Fatal(err)
	}
	if res.RunID != runID || res.DaysRead != 2 || res.RequestsCreated != 1 || res.SkippedOverrides != 0 || res.SkippedPast != 0 {
		t.Fatalf("result = %+v", res)
	}
	if got := f.runRow(runID); got != "SUCCEEDED|2|1|0|0" {
		t.Fatalf("run row = %s", got)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_source_days WHERE run_id = $1 AND
		((source_date = '2027-03-11' AND day_kind = 'NATIONAL_HOLIDAY') OR (source_date = '2027-03-12' AND day_kind = 'COLLECTIVE_LEAVE'))`, runID); n != 2 {
		t.Fatalf("snapshot rows with the right kind = %d, want 2", n)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_source_run_years WHERE run_id = $1 AND year = 2027`, runID); n != 1 {
		t.Fatalf("covered years = %d rows, want 2027", n)
	}

	id := f.pendingSync(f.cal.ID)
	if id == "" || f.pendingSync(other.ID) != "" {
		t.Fatalf("pending SYNC request of the following calendar = %q, of the other = %q, want one and none", id, f.pendingSync(other.ID))
	}
	if got := queryString(t, f.pool, `SELECT origin::text || '|' || COALESCE(maker_account_id, '-') || '|' || source_run_id FROM calendar_changes WHERE id = $1`, id); got != "SYNC|-|"+runID {
		t.Fatalf("request = %s, want SYNC, no maker, the run id", got)
	}
	if got := f.syncItems(id); got != "ADD|2027-03-11|OFF|HOLIDAY_NATIONAL|Libur Nasional,ADD|2027-03-12|OFF|COLLECTIVE_LEAVE|Cuti Bersama" {
		t.Fatalf("items = %s", got)
	}
	if f.steps(id) != "1:WAITING:-,2:WAITING:-" {
		t.Fatalf("steps = %s", f.steps(id))
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_change_steps WHERE change_id = $1 AND maker_account_id IS NULL`, id); n != 2 {
		t.Fatalf("steps with no maker = %d, want 2", n)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_change_steps WHERE change_id = $1 AND step_order = 1 AND due_at = $2`, id, time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)); n != 1 {
		t.Fatal("step 1 has no due time of 72 hours")
	}
	if f.entryCount() != 0 {
		t.Fatalf("entries = %d, want 0: the sync applies nothing", f.entryCount())
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM logging_activities WHERE email = 'system'`) - systemBefore; n != 2 {
		t.Fatalf("activity lines of the system = %d, want 2 (the request and the run)", n)
	}
}

// C-AC38, C-AC59, C-AC60, BR35, BR36: any holder of a step key decides a SYNC request. The approved ADD writes an entry
// of the origin SOURCE with the source date, name, and kind, so the next run finds no difference.
func TestAnApprovedSyncAddWritesASourceEntryAndTheNextRunFindsNoDifference(t *testing.T) {
	f := newFixture(t)
	f.syncSetup()
	f.mustPromote(year2027, snat("2027-03-11", "Libur Nasional"), scol("2027-03-12", "Cuti Bersama"))
	step1, step2 := f.approvers()
	id := f.pendingSync(f.cal.ID)

	f.mustApprove(step1, id)
	f.mustApprove(step2, id)

	national := queryString(t, f.pool, `SELECT id FROM calendar_entries WHERE entry_date = '2027-03-11'`)
	collective := queryString(t, f.pool, `SELECT id FROM calendar_entries WHERE entry_date = '2027-03-12'`)
	if got := f.entry(national); got != "LIVE|SOURCE|OFF|-|-|Libur Nasional|2027-03-11|Libur Nasional|NATIONAL_HOLIDAY" {
		t.Fatalf("national entry = %s", got)
	}
	if got := f.entry(collective); got != "LIVE|SOURCE|OFF|-|-|Cuti Bersama|2027-03-12|Cuti Bersama|COLLECTIVE_LEAVE" {
		t.Fatalf("collective entry = %s", got)
	}

	res := f.mustPromote(year2027, snat("2027-03-11", "Libur Nasional"), scol("2027-03-12", "Cuti Bersama"))

	if res.RequestsCreated != 0 || f.pendingSync(f.cal.ID) != "" {
		t.Fatalf("second run: %+v, pending = %q, want no request", res, f.pendingSync(f.cal.ID))
	}
}

// C-AC39, C-AC54: the diff reads the live entries. An entry that left the source is a REMOVE, a changed name is a
// CHANGE, and a snapshot equal to the calendar makes no request.
func TestTheDiffReadsTheLiveSourceEntries(t *testing.T) {
	f := newFixture(t)
	f.syncSetup()
	f.sourceEntry("2027-03-11", "Libur Nasional", "*")
	gone := f.sourceEntry("2027-03-12", "Libur Lama", "*")

	if res := f.mustPromote(year2027, snat("2027-03-11", "Libur Nasional"), snat("2027-03-12", "Libur Lama")); res.RequestsCreated != 0 {
		t.Fatalf("an equal snapshot made %d requests", res.RequestsCreated)
	}
	f.pendingSyncEnd()

	res := f.mustPromote(year2027, snat("2027-03-11", "Libur Nasional"))
	removeID := f.pendingSync(f.cal.ID)
	if res.RequestsCreated != 1 || f.syncItems(removeID) != "REMOVE|-|-|-|-" {
		t.Fatalf("REMOVE: %+v, items = %s", res, f.syncItems(removeID))
	}
	if got := queryString(t, f.pool, `SELECT entry_id FROM calendar_change_items WHERE change_id = $1`, removeID); got != gone {
		t.Fatalf("the REMOVE names entry %s, want %s", got, gone)
	}

	f.mustPromote(year2027, snat("2027-03-11", "Libur Nasional"), snat("2027-03-12", "Libur Baru"))
	changeID := f.pendingSync(f.cal.ID)
	if f.syncItems(changeID) != "CHANGE|-|-|-|Libur Baru" {
		t.Fatalf("CHANGE: items = %s", f.syncItems(changeID))
	}
	if f.status(removeID) != "SUPERSEDED" {
		t.Fatalf("the REMOVE request is %s, want SUPERSEDED", f.status(removeID))
	}
}

// pendingSyncEnd ends the pending SYNC request of the default calendar, so a test can read the next result alone.
func (f *fixture) pendingSyncEnd() {
	f.t.Helper()
	if id := f.pendingSync(f.cal.ID); id != "" {
		mustExec(f.t, f.pool, `UPDATE calendar_changes SET status = 'REJECTED', decided_at = now(), updated_at = now() WHERE id = $1`, id)
	}
}

// C-AC40, BR27, BR35: HR cancelled the imported holiday by an approved REMOVE. The next run lists it again: no item,
// the entry stays cancelled, and the run counts one override.
func TestAnApprovedManualRemoveProtectsTheDateFromTheNextRun(t *testing.T) {
	f := newFixture(t)
	f.syncSetup()
	old := f.sourceEntry("2027-03-11", "Libur Nasional", "*")
	f.approved(remove(old))

	res := f.mustPromote(year2027, snat("2027-03-11", "Libur Nasional"))

	if res.RequestsCreated != 0 || res.SkippedOverrides != 1 || f.pendingSync(f.cal.ID) != "" {
		t.Fatalf("result = %+v", res)
	}
	if got := f.entry(old); !strings.HasPrefix(got, "CANCELLED|SOURCE") {
		t.Fatalf("entry = %s, want it to stay cancelled", got)
	}
}

// C-AC57, BR35: an approved MANUAL CHANGE leaves a replacement entry of the origin MANUAL. A later source name
// creates no item and counts one override.
func TestAnApprovedManualChangeProtectsTheDateFromTheNextRun(t *testing.T) {
	f := newFixture(t)
	f.syncSetup()
	old := f.sourceEntry("2027-03-11", "Libur Nasional", "*")
	f.approved(changeTypes(old, f.typeFT))

	res := f.mustPromote(year2027, snat("2027-03-11", "Nama Baru"))

	if res.RequestsCreated != 0 || res.SkippedOverrides != 1 {
		t.Fatalf("result = %+v, want no request and 1 override", res)
	}
}

// C-AC58, BR35: an approved MANUAL MOVE protects the old source date (the new entry keeps it as its source date) and
// the new date (a live MANUAL entry). No item touches either date.
func TestAnApprovedManualMoveProtectsBothDates(t *testing.T) {
	f := newFixture(t)
	f.syncSetup()
	old := f.sourceEntry("2027-03-11", "Libur Nasional", "*")
	f.approved(move(old, "2027-03-12"))

	res := f.mustPromote(year2027, snat("2027-03-11", "Libur Nasional"))

	if res.RequestsCreated != 0 || res.SkippedOverrides != 1 {
		t.Fatalf("result = %+v, want no request and 1 override", res)
	}
	res = f.mustPromote(year2027, snat("2027-03-11", "Libur Nasional"), snat("2027-03-12", "Libur Pindahan"))
	if res.RequestsCreated != 0 || res.SkippedOverrides != 2 {
		t.Fatalf("with the new date listed: %+v, want no request and 2 overrides", res)
	}
}

// C-AC42: a holiday that HR added by an approved ADD (origin MANUAL) stays out of every item.
func TestAManualAddIsNotTouchedByTheNextRun(t *testing.T) {
	f := newFixture(t)
	f.syncSetup()
	f.approved(f.add("2027-05-14"))

	res := f.mustPromote(year2027, snat("2027-03-11", "Libur Nasional"))

	id := f.pendingSync(f.cal.ID)
	if res.RequestsCreated != 1 || f.syncItems(id) != "ADD|2027-03-11|OFF|HOLIDAY_NATIONAL|Libur Nasional" {
		t.Fatalf("result = %+v, items = %s", res, f.syncItems(id))
	}
}

// C-AC53, BR8: a source day that has begun at a location of the company gets no item and counts in skipped_past.
// The clock is 2026-12-23 10:00 UTC, 19:00 in Jayapura, so the 23rd has begun and the 24th has not.
func TestADateThatHasBegunCreatesNoItemAndCountsAsPast(t *testing.T) {
	f := newFixture(t)
	f.syncSetup()

	res := f.mustPromote([]int{2026, 2027}, snat("2026-12-23", "Hari Ini"), snat("2026-12-24", "Besok"), snat("2027-03-11", "Libur Nasional"))

	id := f.pendingSync(f.cal.ID)
	if res.SkippedPast != 1 || res.RequestsCreated != 1 {
		t.Fatalf("result = %+v", res)
	}
	if got := f.syncItems(id); got != "ADD|2026-12-24|OFF|HOLIDAY_NATIONAL|Besok,ADD|2027-03-11|OFF|HOLIDAY_NATIONAL|Libur Nasional" {
		t.Fatalf("items = %s", got)
	}
}

// C-AC54: a newer run supersedes the pending SYNC request. Its open steps are SKIPPED, the new request names the
// new snapshot (the diff reads live entries, not the old request), and an approval of the old request answers 409
// CHANGE_SUPERSEDED.
func TestANewerRunSupersedesThePendingSyncRequest(t *testing.T) {
	f := newFixture(t)
	f.syncSetup()
	f.mustPromote(year2027, snat("2027-03-11", "Libur A"))
	first := f.pendingSync(f.cal.ID)

	f.mustPromote(year2027, snat("2027-03-11", "Libur B"))

	second := f.pendingSync(f.cal.ID)
	if f.status(first) != "SUPERSEDED" || f.steps(first) != "1:SKIPPED:-,2:SKIPPED:-" {
		t.Fatalf("first: status = %s, steps = %s", f.status(first), f.steps(first))
	}
	if second == "" || second == first || f.syncItems(second) != "ADD|2027-03-11|OFF|HOLIDAY_NATIONAL|Libur B" {
		t.Fatalf("second = %q, items = %s", second, f.syncItems(second))
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_changes WHERE calendar_id = $1 AND origin = 'SYNC' AND status = 'PENDING'`, f.cal.ID); n != 1 {
		t.Fatalf("pending SYNC requests = %d, want 1", n)
	}
	step1, _ := f.approvers()
	_, err := f.approve(step1, first)
	wantApp(t, err, 409, "CHANGE_SUPERSEDED")
}

// C-AC55: a run with no difference still supersedes the pending SYNC request and creates none.
func TestARunWithNoDifferenceSupersedesThePendingRequestAndCreatesNone(t *testing.T) {
	f := newFixture(t)
	f.syncSetup()
	f.sourceEntry("2027-03-11", "Libur Nasional", "*")
	gone := f.sourceEntry("2027-03-12", "Libur Nasional", "*")
	pending := f.seedSync(syncItem{action: "REMOVE", entryID: gone})

	res := f.mustPromote(year2027, snat("2027-03-11", "Libur Nasional"), snat("2027-03-12", "Libur Nasional"))

	if res.RequestsCreated != 0 || f.status(pending) != "SUPERSEDED" || f.pendingSync(f.cal.ID) != "" {
		t.Fatalf("result = %+v, old status = %s, pending = %q", res, f.status(pending), f.pendingSync(f.cal.ID))
	}
}

// C-AC56, BR34: a pending MANUAL request is not touched. When the SYNC request for the same date is approved first,
// the approval of the MANUAL request answers 409 CONFLICT.
func TestAPendingManualRequestStaysAndTheLaterApprovalConflicts(t *testing.T) {
	f := newFixture(t)
	f.syncSetup()
	step1, step2 := f.approvers()
	manual := f.mustSubmit(f.add("2027-04-01"))
	f.mustApprove(step1, manual.ID)

	f.mustPromote(year2027, snat("2027-04-01", "Libur Sumber"))
	syncID := f.pendingSync(f.cal.ID)
	if f.status(manual.ID) != "PENDING" {
		t.Fatalf("manual request = %s, want PENDING", f.status(manual.ID))
	}
	f.mustApprove(step1, syncID)
	f.mustApprove(step2, syncID)

	_, err := f.approve(step2, manual.ID)

	wantApp(t, err, 409, "CONFLICT")
	if f.status(manual.ID) != "PENDING" {
		t.Fatalf("manual request = %s, want PENDING after the refused approval", f.status(manual.ID))
	}
}

// C-AC61, C-AC67, BR37: a failure inside the transaction stores no day, no year, and no new request. The old pending
// SYNC request stays PENDING with its steps unchanged, and the run stays RUNNING for the worker to fail.
func TestAFailureInsideThePromotionRollsEverythingBack(t *testing.T) {
	f := newFixture(t)
	f.syncSetup()
	f.mustPromote(year2027, snat("2027-03-11", "Libur A"))
	old := f.pendingSync(f.cal.ID)
	f.svc.WithNotifier(&recordingNotifier{err: errors.New("the queue is down")})
	run := f.startRun()

	_, err := f.promote(run, year2027, snat("2027-03-11", "Libur B"))

	if err == nil {
		t.Fatal("the promotion succeeded although the notification failed")
	}
	if f.pendingSync(f.cal.ID) != old || f.steps(old) != "1:WAITING:-,2:WAITING:-" || f.syncItems(old) != "ADD|2027-03-11|OFF|HOLIDAY_NATIONAL|Libur A" {
		t.Fatalf("old request: pending = %q, steps = %s, items = %s", f.pendingSync(f.cal.ID), f.steps(old), f.syncItems(old))
	}
	if f.snapshotRows(run) != 0 || queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_source_run_years WHERE run_id = $1`, run) != 0 {
		t.Fatal("the snapshot of the failed run is stored")
	}
	if got := f.runRow(run); got != "RUNNING|0|0|0|0" {
		t.Fatalf("run row = %s, want RUNNING", got)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_changes WHERE origin = 'SYNC'`); n != 1 {
		t.Fatalf("SYNC requests = %d, want 1", n)
	}

	// The upload path: the run row is created inside the transaction, so a failure leaves none.
	mustExec(t, f.pool, `UPDATE calendar_source_runs SET status = 'FAILED', finished_at = now(), error_code = 'INTERNAL', updated_at = now() WHERE id = $1`, run)
	runs := queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_source_runs`)
	_, err = f.svc.PromoteSnapshot(f.as(f.hr), calendar.PromoteInput{Years: year2027, Days: []calendar.SourceDay{snat("2027-03-11", "Libur C")}})
	if err == nil {
		t.Fatal("the upload succeeded although the notification failed")
	}
	if got := queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_source_runs`); got != runs {
		t.Fatalf("runs = %d, want %d: the failed upload left a run row", got, runs)
	}
	if f.pendingSync(f.cal.ID) != old {
		t.Fatal("the old pending request changed")
	}
}

// BR23: a missing or inactive day type fails the run with a short code and stores nothing.
func TestAMissingDayTypeFailsTheRunWithACode(t *testing.T) {
	f := newFixture(t)
	f.syncSetup()
	mustExec(t, f.pool, `UPDATE reference_list_items SET active = false WHERE kind = 'day_type' AND code = 'COLLECTIVE_LEAVE'`)
	t.Cleanup(func() {
		mustExec(t, f.pool, `UPDATE reference_list_items SET active = true WHERE kind = 'day_type' AND code = 'COLLECTIVE_LEAVE'`)
	})
	run := f.startRun()

	_, err := f.promote(run, year2027, snat("2027-03-11", "Libur"))

	if got := calendar.SyncErrorCode(err); got != calendar.SyncCodeDayTypeMissing {
		t.Fatalf("code = %s (%v), want %s", got, err, calendar.SyncCodeDayTypeMissing)
	}
	if f.snapshotRows(run) != 0 {
		t.Fatal("a snapshot row is stored")
	}
}

// BR23, BR21: the day type of a source kind comes from the Settings parameter, not from the code.
func TestTheSourceKindsMapToTheDayTypesOfTheSettingsParameter(t *testing.T) {
	f := newFixture(t)
	f.syncSetup()
	for code, name := range map[string]string{"LIBUR_X": "Libur X", "CUTI_X": "Cuti X"} {
		mustExec(t, f.pool, `INSERT INTO reference_list_items (kind, code, name, active, updated_at) VALUES ('day_type', $1, $2, true, now())
			ON CONFLICT (kind, code) DO UPDATE SET active = true`, code, name)
	}
	// A request item references the items, so the cleanup deactivates them (the request rows go with the calendars).
	t.Cleanup(func() {
		mustExec(t, f.pool, `UPDATE reference_list_items SET active = false WHERE kind = 'day_type' AND code IN ('LIBUR_X', 'CUTI_X')`)
	})
	setSourceDayTypes(t, f.pool, `{"NATIONAL_HOLIDAY":"LIBUR_X","COLLECTIVE_LEAVE":"CUTI_X"}`)
	run := f.startRun()

	if _, err := f.promote(run, year2027, snat("2027-03-11", "Libur"), scol("2027-03-12", "Cuti")); err != nil {
		t.Fatal(err)
	}

	if got := f.syncItems(f.pendingSync(f.cal.ID)); got != "ADD|2027-03-11|OFF|LIBUR_X|Libur,ADD|2027-03-12|OFF|CUTI_X|Cuti" {
		t.Fatalf("items = %s", got)
	}
}

// BR23: an empty map, a map without one kind, or a code that is no active day type fails the run with DAY_TYPE_MISSING.
func TestAnIncompleteSourceDayTypeMapFailsTheRunWithACode(t *testing.T) {
	for name, value := range map[string]string{
		"empty":       `{}`,
		"shared code": `{"NATIONAL_HOLIDAY":"HOLIDAY_NATIONAL","COLLECTIVE_LEAVE":"HOLIDAY_NATIONAL"}`,
		"one kind":    `{"NATIONAL_HOLIDAY":"HOLIDAY_NATIONAL"}`,
		"unknown day": `{"NATIONAL_HOLIDAY":"HOLIDAY_NATIONAL","COLLECTIVE_LEAVE":"NO_SUCH_TYPE"}`,
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.syncSetup()
			setSourceDayTypes(t, f.pool, value)
			run := f.startRun()

			_, err := f.promote(run, year2027, snat("2027-03-11", "Libur"))

			if got := calendar.SyncErrorCode(err); got != calendar.SyncCodeDayTypeMissing {
				t.Fatalf("code = %s (%v), want %s", got, err, calendar.SyncCodeDayTypeMissing)
			}
			if f.snapshotRows(run) != 0 {
				t.Fatal("a snapshot row is stored")
			}
		})
	}
}

// BR6: a company with no approval flow cannot get a request. The run fails with a code and stores nothing.
func TestACompanyWithNoApprovalFlowFailsTheRunWithACode(t *testing.T) {
	f := newFixture(t)
	f.syncSetup()
	mustExec(t, f.pool, `DELETE FROM workflow_versions WHERE process_key = 'calendar.change_approval'`)
	run := f.startRun()

	_, err := f.promote(run, year2027, snat("2027-03-11", "Libur"))

	if got := calendar.SyncErrorCode(err); got != calendar.SyncCodeNoApprovalFlow {
		t.Fatalf("code = %s (%v), want %s", got, err, calendar.SyncCodeNoApprovalFlow)
	}
	if f.snapshotRows(run) != 0 || f.runRow(run) != "RUNNING|0|0|0|0" {
		t.Fatalf("snapshot rows = %d, run = %s, want nothing stored", f.snapshotRows(run), f.runRow(run))
	}
}

// C-AC64, C-AC67, BR31, BR33: an upload creates its own run (kind CSV, trigger UPLOAD, started by the user), and each
// calendar that follows the source gets one request. A running run makes it answer 409 SYNC_RUNNING and stores nothing.
func TestAnUploadCreatesItsOwnRunAndARunningRunMakesItAnswer409(t *testing.T) {
	f := newFixture(t)
	f.syncSetup()
	second := f.newCalendar(f.companyA, "Kalender Dua", false)
	f.follow(second.ID)

	res, err := f.svc.PromoteSnapshot(f.as(f.hr), calendar.PromoteInput{Years: year2027, Days: []calendar.SourceDay{snat("2027-03-11", "Libur Nasional")}})

	if err != nil {
		t.Fatal(err)
	}
	if res.RequestsCreated != 2 || res.RunID == "" || f.entryCount() != 0 {
		t.Fatalf("result = %+v, entries = %d", res, f.entryCount())
	}
	if got := queryString(t, f.pool, `SELECT trigger::text || '|' || kind::text || '|' || status::text || '|' || COALESCE(started_by, '-') FROM calendar_source_runs WHERE id = $1`, res.RunID); got != "UPLOAD|CSV|SUCCEEDED|"+f.hr.ID {
		t.Fatalf("run = %s", got)
	}

	f.startRun() // a worker run is RUNNING now
	runs := queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_source_runs`)
	days := queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_source_days`)

	_, err = f.svc.PromoteSnapshot(f.as(f.hr), calendar.PromoteInput{Years: year2027, Days: []calendar.SourceDay{snat("2027-03-12", "Libur Lain")}})

	wantApp(t, err, 409, "SYNC_RUNNING")
	if queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_source_runs`) != runs || queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_source_days`) != days {
		t.Fatal("the refused upload stored a row")
	}
}

// BR30: the service checks the snapshot again. The first case is the positive control.
func TestTheServiceRefusesASnapshotWithAWrongShape(t *testing.T) {
	f := newFixture(t)
	f.syncSetup()
	var many []calendar.SourceDay
	for i := 0; i < 101; i++ {
		many = append(many, calendar.SourceDay{Date: date("2027-01-01").AddDate(0, 0, i), Kind: calendar.SourceKindNational, Name: fmt.Sprintf("Hari %d", i)})
	}
	for name, tc := range map[string]struct {
		years   []int
		days    []calendar.SourceDay
		wantErr bool
	}{
		"a good snapshot":     {year2027, []calendar.SourceDay{snat("2027-03-11", "Libur")}, false},
		"no year":             {nil, []calendar.SourceDay{snat("2027-03-11", "Libur")}, true},
		"a year out of range": {[]int{1999}, nil, true},
		"a date outside":      {year2027, []calendar.SourceDay{snat("2031-03-11", "Libur")}, true},
		"an unknown kind":     {year2027, []calendar.SourceDay{{Date: date("2027-03-11"), Kind: "OTHER", Name: "Libur"}}, true},
		"an empty name":       {year2027, []calendar.SourceDay{snat("2027-03-11", "  ")}, true},
		"a name over 200":     {year2027, []calendar.SourceDay{snat("2027-03-11", strings.Repeat("a", 201))}, true},
		"101 days a year":     {year2027, many, true},
		"100 days a year":     {year2027, many[:100], false},
	} {
		_, err := f.promote(f.startRun(), tc.years, tc.days...)
		if (err != nil) != tc.wantErr || (tc.wantErr && calendar.SyncErrorCode(err) != calendar.SyncCodeInvalidSnapshot) {
			t.Errorf("%s: err = %v, wantErr %v", name, err, tc.wantErr)
		}
		mustExec(t, f.pool, `UPDATE calendar_source_runs SET status = 'FAILED', finished_at = now(), error_code = 'X', updated_at = now() WHERE status = 'RUNNING'`)
	}
}

// The snapshot has one row for each date. A date that is both a national holiday and a collective leave keeps the
// national holiday.
func TestADateListedAsBothKindsKeepsTheNationalHoliday(t *testing.T) {
	f := newFixture(t)
	f.syncSetup()
	run := f.startRun()

	if _, err := f.promote(run, year2027, scol("2027-03-11", "Cuti Bersama X"), snat("2027-03-11", "Hari Raya")); err != nil {
		t.Fatal(err)
	}

	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_source_days WHERE run_id = $1 AND source_date = '2027-03-11' AND day_kind = 'NATIONAL_HOLIDAY' AND name = 'Hari Raya'`, run); n != 1 || f.snapshotRows(run) != 1 {
		t.Fatalf("snapshot rows = %d, matching = %d, want 1 national row", f.snapshotRows(run), n)
	}
}

// D12: a run that is not RUNNING cannot be promoted. The call answers with a code and stores nothing.
func TestARunThatIsNotRunningCannotBePromoted(t *testing.T) {
	f := newFixture(t)
	f.syncSetup()
	run := f.startRun()
	if _, err := f.promote(run, year2027, snat("2027-03-11", "Libur")); err != nil {
		t.Fatal(err)
	}
	before := f.snapshotRows(run)

	_, err := f.promote(run, []int{2028}, snat("2028-03-11", "Libur 2028"))

	if got := calendar.SyncErrorCode(err); got != calendar.SyncCodeRunNotActive {
		t.Fatalf("code = %s (%v), want %s", got, err, calendar.SyncCodeRunNotActive)
	}
	if f.snapshotRows(run) != before {
		t.Fatalf("snapshot rows = %d, want %d", f.snapshotRows(run), before)
	}
}

// A live SOURCE entry of a year that the run does not cover is not removed.
func TestAnEntryOfAYearThatTheRunDoesNotCoverIsNotRemoved(t *testing.T) {
	f := newFixture(t)
	f.syncSetup()
	f.sourceEntry("2028-03-11", "Libur 2028", "*")

	f.mustPromote(year2027, snat("2027-03-11", "Libur Nasional"))

	id := f.pendingSync(f.cal.ID)
	if f.syncItems(id) != "ADD|2027-03-11|OFF|HOLIDAY_NATIONAL|Libur Nasional" {
		t.Fatalf("items = %s", f.syncItems(id))
	}
}

// The entry name holds 100 characters. A longer source name is cut once, and the next run finds no difference.
func TestALongSourceNameIsCutAndTheNextRunFindsNoDifference(t *testing.T) {
	f := newFixture(t)
	f.syncSetup()
	step1, step2 := f.approvers()
	long := strings.Repeat("é", 150)
	f.mustPromote(year2027, snat("2027-03-11", long))
	id := f.pendingSync(f.cal.ID)
	f.mustApprove(step1, id)
	f.mustApprove(step2, id)

	entryID := queryString(t, f.pool, `SELECT id FROM calendar_entries WHERE entry_date = '2027-03-11'`)
	if n := queryInt(t, f.pool, `SELECT char_length(name) FROM calendar_entries WHERE id = $1`, entryID); n != 100 {
		t.Fatalf("entry name has %d characters, want 100", n)
	}

	res := f.mustPromote(year2027, snat("2027-03-11", long))

	if res.RequestsCreated != 0 {
		t.Fatalf("the second run made %d requests, want 0", res.RequestsCreated)
	}
}

// BR34, BR36, C-AC60: a new SYNC request tells the holders of its first step key, with the system as the maker. A
// supersede tells the same holders.
func TestASyncRequestAndItsSupersedeNotifyTheHoldersOfTheFirstStep(t *testing.T) {
	e := newNotifyEnv(t, day23, false)
	e.syncSetup()
	h1 := e.holder("h-1", rbac.CalendarApprove)

	e.mustPromote(year2027, snat("2027-03-11", "Libur A"))
	if e.notified(h1.ID, "Sistem (sinkronisasi)") != 1 || e.notified(h1.ID, "Langkah 1") != 1 {
		t.Fatalf("after the first run: holder rows = %d, want 1 with the system as the maker", e.notifiedAll(h1.ID))
	}

	e.mustPromote(year2027, snat("2027-03-11", "Libur B"))

	if e.notified(h1.ID, "digantikan") != 1 || e.notified(h1.ID, "Langkah 1") != 2 || e.notifiedAll(h1.ID) != 3 {
		t.Fatalf("after the second run: holder rows = %d (superseded %d, new request %d), want 3",
			e.notifiedAll(h1.ID), e.notified(h1.ID, "digantikan"), e.notified(h1.ID, "Langkah 1"))
	}
}

// BR39, L381: the reconcile takes the calendar lock first. While another transaction holds it, the promotion waits,
// and it completes when the lock is released.
func TestThePromotionWaitsForTheCalendarLock(t *testing.T) {
	f := newFixture(t)
	f.syncSetup()
	hold := f.holdTx()
	ctx := context.Background()
	if _, err := hold.Exec(ctx, `SELECT pg_advisory_xact_lock($1::int, hashtext($2))`, calendarLock, f.cal.ID); err != nil {
		t.Fatal(err)
	}
	run := f.startRun()
	type outcome struct {
		res calendar.PromoteResult
		err error
	}
	done := make(chan error, 1)
	result := make(chan outcome, 1)
	go func() {
		res, err := f.promote(run, year2027, snat("2027-03-11", "Libur"))
		result <- outcome{res, err}
		done <- err
	}()

	assertBlocks(t, done, "the promotion")
	if err := hold.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	got := <-result
	if got.err != nil || got.res.RequestsCreated != 1 {
		t.Fatalf("result = %+v, err = %v", got.res, got.err)
	}
}
