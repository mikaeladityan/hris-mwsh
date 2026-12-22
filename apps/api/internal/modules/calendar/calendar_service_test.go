package calendar_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

func calendarActive(t *testing.T, e *env, id string) bool {
	t.Helper()
	return queryInt(t, e.pool, `SELECT CASE WHEN active THEN 1 ELSE 0 END FROM calendars WHERE id = $1`, id) == 1
}

// C-AC1: a company with no default calendar saves "Kalender Kantor" as default; a second default answers 409.
func TestC_AC1_CreateASecondDefaultCalendarOfOneCompanyAnswers409(t *testing.T) {
	e := newEnv(t)

	first, err := e.svc.CreateCalendar(e.as(e.hr), calendar.CreateCalendarInput{CompanyID: e.companyA, Name: "Kalender Kantor", IsDefault: true, FollowsSource: true})
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == "" || first.CompanyID != e.companyA || first.Name != "Kalender Kantor" || !first.IsDefault || !first.FollowsSource || !first.Active || first.LocationCount != 0 {
		t.Fatalf("saved calendar = %+v", first)
	}

	_, err = e.svc.CreateCalendar(e.as(e.hr), calendar.CreateCalendarInput{CompanyID: e.companyA, Name: "Kalender Kedua", IsDefault: true})
	wantApp(t, err, 409, "DEFAULT_EXISTS")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM calendars WHERE company_id = $1`, e.companyA); n != 1 {
		t.Fatalf("calendars of company A = %d, want 1: the refused create stored nothing", n)
	}

	// Controls: a non-default calendar of the same company, and a default of another company, are accepted.
	if _, err := e.svc.CreateCalendar(e.as(e.hr), calendar.CreateCalendarInput{CompanyID: e.companyA, Name: "Kalender Toko"}); err != nil {
		t.Fatalf("non-default calendar: %v", err)
	}
	if _, err := e.svc.CreateCalendar(e.as(e.hr), calendar.CreateCalendarInput{CompanyID: e.companyB, Name: "Kalender Kantor", IsDefault: true}); err != nil {
		t.Fatalf("default of another company: %v", err)
	}
}

// BR1: the name is unique in one company, whatever the case or the surrounding spaces.
func TestCreateCalendarWithATakenNameAnswersNameTaken(t *testing.T) {
	e := newEnv(t)
	e.newCalendar(e.companyA, "Kalender Kantor", false)

	for _, name := range []string{"Kalender Kantor", "kalender kantor", "  KALENDER KANTOR  "} {
		_, err := e.svc.CreateCalendar(e.as(e.hr), calendar.CreateCalendarInput{CompanyID: e.companyA, Name: name})
		wantApp(t, err, 409, "NAME_TAKEN")
	}
	// The same name in another company is allowed.
	if _, err := e.svc.CreateCalendar(e.as(e.hr), calendar.CreateCalendarInput{CompanyID: e.companyB, Name: "Kalender Kantor"}); err != nil {
		t.Fatalf("same name in company B: %v", err)
	}
}

func TestCreateCalendarRefusesABlankOrTooLongName(t *testing.T) {
	e := newEnv(t)
	for _, name := range []string{"", "   ", strings.Repeat("x", 101)} {
		_, err := e.svc.CreateCalendar(e.as(e.hr), calendar.CreateCalendarInput{CompanyID: e.companyA, Name: name})
		wantApp(t, err, 422, "VALIDATION_ERROR")
	}
	if _, err := e.svc.CreateCalendar(e.as(e.hr), calendar.CreateCalendarInput{CompanyID: e.companyA, Name: strings.Repeat("x", 100)}); err != nil {
		t.Fatalf("a name of 100 characters: %v", err)
	}
}

// S02 (C-AC31 service part): a create and an update each write one activity line in their transaction.
func TestCreateAndUpdateCalendarWriteOneActivityLineEach(t *testing.T) {
	e := newEnv(t)
	before := queryInt(t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE email = $1`, e.hr.Email)
	namedBefore := queryInt(t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE email = $1 AND description LIKE '%Kalender Kantor%'`, e.hr.Email)
	cal := e.newCalendar(e.companyA, "Kalender Kantor", false)
	if _, err := e.svc.UpdateCalendar(e.as(e.hr), cal.ID, calendar.UpdateCalendarInput{FollowsSource: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	after := queryInt(t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE email = $1`, e.hr.Email)
	if after-before != 2 {
		t.Fatalf("activity lines = %d, want 2", after-before)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE email = $1 AND description LIKE '%Kalender Kantor%'`, e.hr.Email); n-namedBefore != 2 {
		t.Fatalf("lines that name the calendar = %d, want 2", n-namedBefore)
	}

	// A refused write leaves no line (the entry is in the transaction of the write).
	_, err := e.svc.CreateCalendar(e.as(e.hr), calendar.CreateCalendarInput{CompanyID: e.companyA, Name: "Kalender Kantor"})
	wantApp(t, err, 409, "NAME_TAKEN")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE email = $1`, e.hr.Email); n != after {
		t.Fatalf("activity lines after a refused create = %d, want %d", n, after)
	}
}

// C-AC2: the default calendar cannot be deactivated: 409, and it stays active.
func TestC_AC2_DeactivatingTheDefaultCalendarAnswers409AndItStaysActive(t *testing.T) {
	e := newEnv(t)
	def := e.newCalendar(e.companyA, "Kalender Kantor", true)

	_, err := e.svc.UpdateCalendar(e.as(e.hr), def.ID, calendar.UpdateCalendarInput{Active: ptr(false)})
	wantApp(t, err, 409, "CALENDAR_IN_USE")
	if !calendarActive(t, e, def.ID) {
		t.Fatal("the default calendar is inactive after a refused deactivation")
	}

	// Control: a calendar that is neither default nor linked is deactivated.
	other := e.newCalendar(e.companyA, "Kalender Toko", false)
	got, err := e.svc.UpdateCalendar(e.as(e.hr), other.ID, calendar.UpdateCalendarInput{Active: ptr(false)})
	if err != nil {
		t.Fatal(err)
	}
	if got.Active || calendarActive(t, e, other.ID) {
		t.Fatalf("calendar is still active after deactivation: %+v", got)
	}
}

// BR19: a calendar that a live or future assignment uses cannot be deactivated; an assignment that ended can.
func TestDeactivatingACalendarWithALiveOrFutureAssignmentAnswers409(t *testing.T) {
	e := newEnv(t) // today is 2026-12-23
	insert := func(calendarID, location, period string) {
		mustExec(t, e.pool, `INSERT INTO calendar_location_assignments (location_id, calendar_id, company_id, period, created_by, updated_at)
			VALUES ($1, $2, $3, $4::daterange, 'seed', now())`, location, calendarID, e.companyA, period)
	}
	open := e.newCalendar(e.companyA, "Terbuka", false)
	insert(open.ID, e.locJakarta, "[2026-01-01,2026-12-30)") // live today, ends later
	future := e.newCalendar(e.companyA, "Mendatang", false)
	insert(future.ID, e.locJayapura, "[2027-03-01,)")
	endsLater := e.newCalendar(e.companyA, "Berakhir Nanti", false)
	insert(endsLater.ID, e.locJakarta, "[2027-01-01,2027-02-01)")
	ended := e.newCalendar(e.companyA, "Sudah Berakhir", false)
	insert(ended.ID, e.locJakarta, "[2025-01-01,2026-01-01)") // one location holds one calendar at a time: no overlap

	for _, c := range []calendar.Calendar{open, future, endsLater} {
		_, err := e.svc.UpdateCalendar(e.as(e.hr), c.ID, calendar.UpdateCalendarInput{Active: ptr(false)})
		wantApp(t, err, 409, "CALENDAR_IN_USE")
		if !calendarActive(t, e, c.ID) {
			t.Fatalf("calendar %q is inactive after a refused deactivation", c.Name)
		}
	}
	if _, err := e.svc.UpdateCalendar(e.as(e.hr), ended.ID, calendar.UpdateCalendarInput{Active: ptr(false)}); err != nil {
		t.Fatalf("a calendar whose only assignment ended: %v", err)
	}
}

func TestUpdateCalendarMapsTheNameAndDefaultRules(t *testing.T) {
	e := newEnv(t)
	def := e.newCalendar(e.companyA, "Kalender Kantor", true)
	other := e.newCalendar(e.companyA, "Kalender Toko", false)

	_, err := e.svc.UpdateCalendar(e.as(e.hr), other.ID, calendar.UpdateCalendarInput{Name: ptr("kalender kantor")})
	wantApp(t, err, 409, "NAME_TAKEN")
	_, err = e.svc.UpdateCalendar(e.as(e.hr), other.ID, calendar.UpdateCalendarInput{IsDefault: ptr(true)})
	wantApp(t, err, 409, "DEFAULT_EXISTS")
	_, err = e.svc.UpdateCalendar(e.as(e.hr), other.ID, calendar.UpdateCalendarInput{Name: ptr("   ")})
	wantApp(t, err, 422, "VALIDATION_ERROR")

	// Moving the default: unset the old default first, then set the new one.
	if _, err := e.svc.UpdateCalendar(e.as(e.hr), def.ID, calendar.UpdateCalendarInput{IsDefault: ptr(false)}); err != nil {
		t.Fatal(err)
	}
	got, err := e.svc.UpdateCalendar(e.as(e.hr), other.ID, calendar.UpdateCalendarInput{IsDefault: ptr(true), Name: ptr("Kalender Utama")})
	if err != nil {
		t.Fatal(err)
	}
	if !got.IsDefault || got.Name != "Kalender Utama" || got.CompanyID != e.companyA {
		t.Fatalf("updated calendar = %+v", got)
	}
	// An empty patch changes nothing and is accepted.
	if same, err := e.svc.UpdateCalendar(e.as(e.hr), other.ID, calendar.UpdateCalendarInput{}); err != nil || same.Name != "Kalender Utama" {
		t.Fatalf("empty patch: %+v, %v", same, err)
	}
	// An inactive calendar cannot be the default.
	third := e.newCalendar(e.companyB, "Kalender B", false)
	if _, err := e.svc.UpdateCalendar(e.as(e.hr), third.ID, calendar.UpdateCalendarInput{Active: ptr(false)}); err != nil {
		t.Fatal(err)
	}
	_, err = e.svc.UpdateCalendar(e.as(e.hr), third.ID, calendar.UpdateCalendarInput{IsDefault: ptr(true)})
	wantApp(t, err, 409, "CALENDAR_IN_USE")
}

// C-AC50 (service part): the flag "follows the source" is stored and read back.
func TestC_AC50_TheFollowsSourceFlagIsStored(t *testing.T) {
	e := newEnv(t)
	cal := e.newCalendar(e.companyA, "Kalender Toko", false)
	if cal.FollowsSource {
		t.Fatal("a new calendar follows the source by default")
	}
	got, err := e.svc.UpdateCalendar(e.as(e.hr), cal.ID, calendar.UpdateCalendarInput{FollowsSource: ptr(true)})
	if err != nil || !got.FollowsSource {
		t.Fatalf("update: %+v, %v", got, err)
	}
	detail, err := e.svc.GetCalendar(e.as(e.hr), cal.ID)
	if err != nil || !detail.FollowsSource {
		t.Fatalf("detail: %+v, %v", detail, err)
	}
}

// C-BR19, held lock: an assignment insert holds the calendar row `FOR SHARE`. A deactivation waits for it, then sees
// the committed assignment and refuses. Without the lock the deactivation would pass and strand the assignment.
func TestDeactivationWaitsForAnAssignmentInsertThatHoldsTheCalendarRow(t *testing.T) {
	e := newEnv(t)
	cal := e.newCalendar(e.companyA, "Kalender Toko", false)

	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT id FROM calendars WHERE id = $1 FOR SHARE`, cal.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO calendar_location_assignments (location_id, calendar_id, company_id, period, created_by, updated_at)
		VALUES ($1, $2, $3, '[2027-01-01,)', 'seed', now())`, e.locJakarta, cal.ID, e.companyA); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := e.svc.UpdateCalendar(e.as(e.hr), cal.ID, calendar.UpdateCalendarInput{Active: ptr(false)})
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("the deactivation finished (%v) while the assignment insert held the calendar row", err)
	case <-time.After(400 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		wantApp(t, err, 409, "CALENDAR_IN_USE")
	case <-time.After(5 * time.Second):
		t.Fatal("the deactivation did not finish after the assignment insert committed")
	}
	if !calendarActive(t, e, cal.ID) {
		t.Fatal("the calendar is inactive although an assignment uses it")
	}
}

// C-AC26 (BR16): a company outside the access list answers 404 on every read and write, and a list leaves it out.
func TestC_AC26_ACompanyOutsideTheAccessListAnswers404(t *testing.T) {
	e := newEnv(t)
	calA := e.newCalendar(e.companyA, "Kalender A", false)
	calB := e.newCalendar(e.companyB, "Kalender B", false)
	ctx := e.as(e.scopedA)

	if _, err := e.svc.CreateCalendar(ctx, calendar.CreateCalendarInput{CompanyID: e.companyB, Name: "Baru"}); err == nil {
		t.Fatal("create in company B: want 404")
	} else {
		wantApp(t, err, 404, "")
	}
	_, err := e.svc.GetCalendar(ctx, calB.ID)
	wantApp(t, err, 404, "")
	_, err = e.svc.UpdateCalendar(ctx, calB.ID, calendar.UpdateCalendarInput{Name: ptr("Ubah")})
	wantApp(t, err, 404, "")
	_, err = e.svc.ListEntries(ctx, calB.ID, date("2027-01-01"), date("2027-01-31"), false)
	wantApp(t, err, 404, "")
	_, err = e.svc.ListAssignments(ctx, calB.ID)
	wantApp(t, err, 404, "")
	if got := queryString(t, e.pool, `SELECT name FROM calendars WHERE id = $1`, calB.ID); got != "Kalender B" {
		t.Fatalf("the refused update changed the calendar to %q", got)
	}

	list, err := e.svc.ListCalendars(ctx, calendar.ListCalendarsInput{})
	if err != nil {
		t.Fatal(err)
	}
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].ID != calA.ID {
		t.Fatalf("scoped list = %+v, want only calendar A", list)
	}
	// An explicit filter on company B gives an empty list, not an error.
	filtered, err := e.svc.ListCalendars(ctx, calendar.ListCalendarsInput{CompanyID: &e.companyB})
	if err != nil || filtered.Total != 0 || len(filtered.Items) != 0 {
		t.Fatalf("filter on company B: %+v, %v", filtered, err)
	}

	// Controls: the actor reads and writes company A, and the all scope reads both.
	if _, err := e.svc.GetCalendar(ctx, calA.ID); err != nil {
		t.Fatalf("read calendar A: %v", err)
	}
	if _, err := e.svc.UpdateCalendar(ctx, calA.ID, calendar.UpdateCalendarInput{Name: ptr("Kalender A2")}); err != nil {
		t.Fatalf("update calendar A: %v", err)
	}
	all, err := e.svc.ListCalendars(e.as(e.hr), calendar.ListCalendarsInput{})
	if err != nil || all.Total != 2 {
		t.Fatalf("all-scope list: %+v, %v", all, err)
	}
	// A company that does not exist is a 404 for the all scope too.
	_, err = e.svc.CreateCalendar(e.as(e.hr), calendar.CreateCalendarInput{CompanyID: "00000000-0000-4000-8000-000000000000", Name: "Hantu"})
	wantApp(t, err, 404, "")
}

func TestListCalendarsFiltersSortsAndPages(t *testing.T) {
	e := newEnv(t)
	e.newCalendar(e.companyA, "Beta", false)
	e.newCalendar(e.companyA, "alpha", false)
	off := e.newCalendar(e.companyA, "Gamma", false)
	e.newCalendar(e.companyB, "Alpha Dua", false)
	if _, err := e.svc.UpdateCalendar(e.as(e.hr), off.ID, calendar.UpdateCalendarInput{Active: ptr(false)}); err != nil {
		t.Fatal(err)
	}
	ctx := e.as(e.hr)

	all, err := e.svc.ListCalendars(ctx, calendar.ListCalendarsInput{})
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(all.Items))
	for i, c := range all.Items {
		names[i] = c.Name
	}
	if all.Total != 4 || strings.Join(names, ",") != "alpha,Alpha Dua,Beta,Gamma" {
		t.Fatalf("total %d names %v, want 4 and alpha, Alpha Dua, Beta, Gamma (by name, case-insensitive)", all.Total, names)
	}
	if all.Items[0].CompanyName != "CALA" {
		t.Fatalf("company name = %q, want CALA", all.Items[0].CompanyName)
	}

	search, err := e.svc.ListCalendars(ctx, calendar.ListCalendarsInput{Search: "ALPHA"})
	if err != nil || search.Total != 2 {
		t.Fatalf("search alpha: %+v, %v", search, err)
	}
	// A search with wildcard characters is a literal string.
	if wild, err := e.svc.ListCalendars(ctx, calendar.ListCalendarsInput{Search: "%"}); err != nil || wild.Total != 0 {
		t.Fatalf("search %%: %+v, %v", wild, err)
	}
	active, err := e.svc.ListCalendars(ctx, calendar.ListCalendarsInput{Active: ptr(true)})
	if err != nil || active.Total != 3 {
		t.Fatalf("active: %+v, %v", active, err)
	}
	inactive, err := e.svc.ListCalendars(ctx, calendar.ListCalendarsInput{Active: ptr(false)})
	if err != nil || inactive.Total != 1 || inactive.Items[0].Name != "Gamma" {
		t.Fatalf("inactive: %+v, %v", inactive, err)
	}
	page2, err := e.svc.ListCalendars(ctx, calendar.ListCalendarsInput{Page: 2, Take: 3})
	if err != nil || page2.Total != 4 || len(page2.Items) != 1 || page2.Items[0].Name != "Gamma" || page2.Page != 2 || page2.Take != 3 {
		t.Fatalf("page 2 of 3: %+v, %v", page2, err)
	}
}

// The reader count of a list row: locations whose assignment covers today (2026-12-23).
func TestListCalendarsCountsTheLocationsLinkedToday(t *testing.T) {
	e := newEnv(t)
	cal := e.newCalendar(e.companyA, "Kalender Toko", false)
	mustExec(t, e.pool, `INSERT INTO calendar_location_assignments (location_id, calendar_id, company_id, period, created_by, updated_at) VALUES
		($1, $3, $4, '[2026-01-01,)', 'seed', now()),
		($2, $3, $4, '[2027-03-01,)', 'seed', now())`, e.locJakarta, e.locJayapura, cal.ID, e.companyA)

	list, err := e.svc.ListCalendars(e.as(e.hr), calendar.ListCalendarsInput{})
	if err != nil || len(list.Items) != 1 {
		t.Fatalf("list: %+v, %v", list, err)
	}
	if list.Items[0].LocationCount != 1 {
		t.Fatalf("location count = %d, want 1 (the second link starts in 2027)", list.Items[0].LocationCount)
	}
}

// seedWorkflow gives the process of the calendar a version for all companies with two steps, and returns its id.
func seedWorkflow(t *testing.T, e *env) string {
	t.Helper()
	mustExec(t, e.pool, `INSERT INTO workflow_processes (key, name, approver_permissions, updated_at)
		VALUES ('calendar.change_approval', 'Persetujuan perubahan kalender', '{calendar:approve}', now()) ON CONFLICT (key) DO NOTHING`)
	mustExec(t, e.pool, `DELETE FROM workflow_versions WHERE process_key = 'calendar.change_approval'`)
	id := queryString(t, e.pool, `INSERT INTO workflow_versions (process_key, effective_from, updated_at)
		VALUES ('calendar.change_approval', '2026-01-01', now()) RETURNING id`)
	mustExec(t, e.pool, `INSERT INTO workflow_steps (version_id, step_order, approver_permission, escalation_permission, time_limit_hours) VALUES
		($1, 1, 'calendar:approve', 'company:access:all', 72), ($1, 2, 'calendar:manage', 'company:access:all', 48)`, id)
	t.Cleanup(func() {
		mustExec(t, e.pool, `TRUNCATE calendars CASCADE`)
		mustExec(t, e.pool, `DELETE FROM workflow_versions WHERE process_key = 'calendar.change_approval'`)
	})
	return id
}

// C-AC8 (read side): the detail shows the effective flow of the company, a warning for a step with no active holder,
// and the time of the last successful sync.
func TestGetCalendarShowsTheApprovalFlowTheWarningsAndTheLastSync(t *testing.T) {
	e := newEnv(t)
	versionID := seedWorkflow(t, e)
	cal := e.newCalendar(e.companyA, "Kalender Kantor", true)
	// Step 1 key: one active holder inside company A. Step 2 key: nobody.
	approver := seedAccount(t, e.pool, "approver", "ACTIVE", seedRoleOf(t, e.pool, "approver", []string{rbac.CalendarApprove}))
	mustExec(t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, approver, e.companyA)

	detail, err := e.svc.GetCalendar(e.as(e.hr), cal.ID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.LastSyncAt != nil {
		t.Fatalf("last sync = %v, want none before a run", detail.LastSyncAt)
	}
	flow := detail.ApprovalFlow
	if flow == nil || flow.WorkflowVersionID != versionID || len(flow.Steps) != 2 {
		t.Fatalf("flow = %+v, want version %s with 2 steps", flow, versionID)
	}
	if flow.Steps[0].ApproverPermission != "calendar:approve" || flow.Steps[0].TimeLimitHours != 72 || flow.Steps[1].ApproverPermission != "calendar:manage" {
		t.Fatalf("steps = %+v", flow.Steps)
	}
	if len(flow.Warnings) != 1 || flow.Warnings[0].Code != "NO_ACTIVE_HOLDER" || flow.Warnings[0].StepOrder != 2 {
		t.Fatalf("warnings = %+v, want one NO_ACTIVE_HOLDER for step 2", flow.Warnings)
	}

	mustExec(t, e.pool, `INSERT INTO calendar_source_runs (trigger, kind, status, started_at, finished_at, updated_at)
		VALUES ('SCHEDULE', 'API', 'SUCCEEDED', '2026-12-21 03:00:00+00', '2026-12-21 03:00:05+00', now())`)
	detail, err = e.svc.GetCalendar(e.as(e.hr), cal.ID)
	if err != nil || detail.LastSyncAt == nil || !detail.LastSyncAt.Equal(time.Date(2026, 12, 21, 3, 0, 5, 0, time.UTC)) {
		t.Fatalf("last sync = %v, err %v", detail.LastSyncAt, err)
	}

	// No effective version for the date: the detail has no flow, and no value comes from code.
	mustExec(t, e.pool, `DELETE FROM workflow_versions WHERE process_key = 'calendar.change_approval'`)
	detail, err = e.svc.GetCalendar(e.as(e.hr), cal.ID)
	if err != nil || detail.ApprovalFlow != nil {
		t.Fatalf("flow without a version = %+v, err %v; want nil", detail.ApprovalFlow, err)
	}
}

func TestGetCalendarOfAnUnknownIdAnswers404(t *testing.T) {
	e := newEnv(t)
	_, err := e.svc.GetCalendar(e.as(e.hr), "00000000-0000-4000-8000-000000000000")
	wantApp(t, err, 404, "")
}

// The entry read of the day table: a range, with or without cancelled rows, and the employee types of each row.
func TestListEntriesReadsARangeWithTheScopeKeysAndHidesCancelledRows(t *testing.T) {
	e := newEnv(t)
	versionID := seedWorkflow(t, e)
	cal := e.newCalendar(e.companyA, "Kalender Kantor", true)
	changeID := queryString(t, e.pool, `INSERT INTO calendar_changes (calendar_id, origin, maker_account_id, reason, workflow_version_id, updated_at)
		VALUES ($1, 'MANUAL', 'hr', 'seed', $2, now()) RETURNING id`, cal.ID, versionID)
	mustExec(t, e.pool, `INSERT INTO reference_list_kinds (kind) VALUES ('day_type') ON CONFLICT DO NOTHING`)
	mustExec(t, e.pool, `INSERT INTO reference_list_items (kind, code, name, active, updated_at)
		VALUES ('day_type', 'CAL_TEST_DT', 'Libur Uji', true, now()) ON CONFLICT (kind, code) DO UPDATE SET active = true`)
	dayType := queryString(t, e.pool, `SELECT id FROM reference_list_items WHERE kind = 'day_type' AND code = 'CAL_TEST_DT'`)

	addEntry := func(day, name, status string, scopes ...string) string {
		id := queryString(t, e.pool, `INSERT INTO calendar_entries (calendar_id, entry_date, effect, day_type_id, name, status, origin, source_date,
				created_by_change_id, cancelled_by_change_id, cancelled_at, updated_at)
			VALUES ($1, $2::date, 'OFF', $3, $4, $5::text::calendar_entry_status, 'SOURCE', $2::date, $6,
				CASE WHEN $5::text = 'CANCELLED' THEN $6::text END, CASE WHEN $5::text = 'CANCELLED' THEN now() END, now()) RETURNING id`,
			cal.ID, day, dayType, name, status, changeID)
		for _, s := range scopes {
			mustExec(t, e.pool, `INSERT INTO calendar_entry_scopes (entry_id, calendar_id, entry_date, scope_key, live) VALUES ($1, $2, $3::date, $4, $5)`,
				id, cal.ID, day, s, status == "LIVE")
		}
		return id
	}
	mustExec(t, e.pool, `INSERT INTO reference_list_kinds (kind) VALUES ('employee_type') ON CONFLICT DO NOTHING`)
	mustExec(t, e.pool, `INSERT INTO reference_list_items (kind, code, name, active, updated_at)
		VALUES ('employee_type', 'CAL_TEST_ET', 'Tetap', true, now()) ON CONFLICT (kind, code) DO UPDATE SET active = true`)
	tetap := queryString(t, e.pool, `SELECT id FROM reference_list_items WHERE kind = 'employee_type' AND code = 'CAL_TEST_ET'`)
	addEntry("2027-01-01", "Tahun Baru", "LIVE", "*")
	// "zzz-unknown" has no list item: its name falls back to the key.
	addEntry("2027-01-15", "Hari Khusus", "LIVE", "zzz-unknown", tetap)
	addEntry("2027-01-20", "Dibatalkan", "CANCELLED", "*")
	addEntry("2027-02-10", "Di luar rentang", "LIVE", "*")

	got, err := e.svc.ListEntries(e.as(e.hr), cal.ID, date("2027-01-01"), date("2027-01-31"), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name != "Tahun Baru" || got[1].Name != "Hari Khusus" {
		t.Fatalf("live entries in January = %+v", got)
	}
	if got[0].DayTypeCode != "CAL_TEST_DT" || got[0].DayTypeName != "Libur Uji" || got[0].Effect != "OFF" || got[0].Origin != "SOURCE" || got[0].Status != "LIVE" {
		t.Fatalf("entry fields = %+v", got[0])
	}
	if len(got[0].EmployeeTypes) != 0 {
		t.Fatalf("an entry for every type has employee types %v, want none (empty means all)", got[0].EmployeeTypes)
	}
	wantTypes := []calendar.TypeRef{{ID: tetap, Name: "Tetap"}, {ID: "zzz-unknown", Name: "zzz-unknown"}}
	if len(got[1].EmployeeTypes) != 2 || got[1].EmployeeTypes[0] != wantTypes[0] || got[1].EmployeeTypes[1] != wantTypes[1] {
		t.Fatalf("employee types = %v, want %v (by name)", got[1].EmployeeTypes, wantTypes)
	}

	withCancelled, err := e.svc.ListEntries(e.as(e.hr), cal.ID, date("2027-01-01"), date("2027-01-31"), true)
	if err != nil || len(withCancelled) != 3 || withCancelled[2].Name != "Dibatalkan" || withCancelled[2].CancelledByChangeID == nil || *withCancelled[2].CancelledByChangeID != changeID {
		t.Fatalf("with cancelled = %+v, err %v", withCancelled, err)
	}
	// The boundary dates are inclusive.
	edge, err := e.svc.ListEntries(e.as(e.hr), cal.ID, date("2027-01-15"), date("2027-01-15"), false)
	if err != nil || len(edge) != 1 || edge[0].Name != "Hari Khusus" {
		t.Fatalf("one-day range = %+v, err %v", edge, err)
	}
}

func TestListEntriesRefusesABadRange(t *testing.T) {
	e := newEnv(t)
	cal := e.newCalendar(e.companyA, "Kalender Kantor", true)

	_, err := e.svc.ListEntries(e.as(e.hr), cal.ID, date("2027-02-01"), date("2027-01-01"), false)
	wantApp(t, err, 422, "VALIDATION_ERROR")
	// 366 days are allowed (a leap year), 367 are not.
	if _, err := e.svc.ListEntries(e.as(e.hr), cal.ID, date("2028-01-01"), date("2028-12-31"), false); err != nil {
		t.Fatalf("366 days: %v", err)
	}
	_, err = e.svc.ListEntries(e.as(e.hr), cal.ID, date("2028-01-01"), date("2029-01-01"), false)
	wantApp(t, err, 422, "VALIDATION_ERROR")
}
