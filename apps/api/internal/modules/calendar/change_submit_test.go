package calendar_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// fixture is a clean env with a default calendar in company A, the approval flow of seedWorkflow (two steps), a day
// type, and two employee types.
type fixture struct {
	*env
	cal       calendar.Calendar
	versionID string
	dayType   string
	typeFT    string // employee type "Tetap"
	typePT    string // employee type "Kontrak"
	seq       int
}

func newFixture(t *testing.T) *fixture {
	return newFixtureAt(t, time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC))
}

func newFixtureAt(t *testing.T, now time.Time) *fixture {
	t.Helper()
	return fixtureOf(t, newEnvAt(t, now))
}

// fixtureOf seeds the workflow, the day type, the employee types, and the default calendar on an env that exists.
func fixtureOf(t *testing.T, e *env) *fixture {
	t.Helper()
	f := &fixture{env: e, versionID: seedWorkflow(t, e)}
	item := func(kind, code, name string) string {
		mustExec(t, e.pool, `INSERT INTO reference_list_kinds (kind) VALUES ($1) ON CONFLICT DO NOTHING`, kind)
		mustExec(t, e.pool, `INSERT INTO reference_list_items (kind, code, name, active, updated_at) VALUES ($1, $2, $3, true, now())
			ON CONFLICT (kind, code) DO UPDATE SET active = true, name = EXCLUDED.name`, kind, code, name)
		return queryString(t, e.pool, `SELECT id FROM reference_list_items WHERE kind = $1 AND code = $2`, kind, code)
	}
	f.dayType = item("day_type", "CAL_TEST_DT", "Libur Uji")
	f.typeFT = item("employee_type", "CAL_TEST_FT", "Tetap")
	f.typePT = item("employee_type", "CAL_TEST_PT", "Kontrak")
	f.cal = e.newCalendar(e.companyA, "Kalender Kantor", true)
	return f
}

// key returns a new idempotency key.
func (f *fixture) key() string {
	f.seq++
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", f.seq)
}

func (f *fixture) add(day string, types ...string) calendar.ChangeItemInput {
	d := date(day)
	return calendar.ChangeItemInput{
		Action: calendar.ActionAdd, EntryDate: &d, Effect: ptr("OFF"), DayTypeID: &f.dayType, Name: ptr("Libur Uji"), EmployeeTypeIDs: types,
	}
}

func remove(entryID string) calendar.ChangeItemInput {
	return calendar.ChangeItemInput{Action: calendar.ActionRemove, EntryID: &entryID}
}

func move(entryID, day string) calendar.ChangeItemInput {
	d := date(day)
	return calendar.ChangeItemInput{Action: calendar.ActionMove, EntryID: &entryID, EntryDate: &d}
}

func changeTypes(entryID string, types ...string) calendar.ChangeItemInput {
	return calendar.ChangeItemInput{Action: calendar.ActionChange, EntryID: &entryID, EmployeeTypeIDs: types}
}

func (f *fixture) submitAs(user context.Context, key string, items ...calendar.ChangeItemInput) (calendar.Change, error) {
	return f.svc.SubmitChange(user, calendar.SubmitChangeInput{CalendarID: f.cal.ID, Reason: "Kebijakan baru", IdempotencyKey: key, Items: items})
}

func (f *fixture) submit(items ...calendar.ChangeItemInput) (calendar.Change, error) {
	return f.submitAs(f.as(f.hr), f.key(), items...)
}

func (f *fixture) mustSubmit(items ...calendar.ChangeItemInput) calendar.Change {
	f.t.Helper()
	change, err := f.submit(items...)
	if err != nil {
		f.t.Fatalf("submit: %v", err)
	}
	return change
}

// liveEntry seeds a live entry with its scopes, as an approved request would have written it.
func (f *fixture) liveEntry(day, effect, name string, scopes ...string) string {
	f.t.Helper()
	changeID := queryString(f.t, f.pool, `INSERT INTO calendar_changes (calendar_id, status, origin, maker_account_id, reason, workflow_version_id, decided_at, updated_at)
		VALUES ($1, 'APPROVED', 'MANUAL', 'hr', 'seed', $2, now(), now()) RETURNING id`, f.cal.ID, f.versionID)
	id := queryString(f.t, f.pool, `INSERT INTO calendar_entries (calendar_id, entry_date, effect, day_type_id, name, status, origin, source_date, created_by_change_id, updated_at)
		VALUES ($1, $2::date, $3::text::calendar_effect, $4, $5, 'LIVE', 'SOURCE', $2::date, $6, now()) RETURNING id`, f.cal.ID, day, effect, f.dayType, name, changeID)
	for _, scope := range scopes {
		mustExec(f.t, f.pool, `INSERT INTO calendar_entry_scopes (entry_id, calendar_id, entry_date, scope_key, live) VALUES ($1, $2, $3::date, $4, true)`, id, f.cal.ID, day, scope)
	}
	return id
}

func (f *fixture) countPending() int {
	return queryInt(f.t, f.pool, `SELECT count(*)::int FROM calendar_changes WHERE status = 'PENDING'`)
}

func (f *fixture) activityLines() int {
	return queryInt(f.t, f.pool, `SELECT count(*)::int FROM logging_activities WHERE email = $1`, f.hr.Email)
}

// wantIssue fails unless err is a 422 whose first issue points at the item index and field. An index below zero
// means a field of the body.
func wantIssue(t *testing.T, err error, index int, field string) {
	t.Helper()
	var app *httpx.AppError
	if !errors.As(err, &app) || app.Status != 422 || app.Code != "VALIDATION_ERROR" {
		t.Fatalf("error = %v, want a 422 VALIDATION_ERROR", err)
	}
	issues, ok := app.Details.([]httpx.Issue)
	if !ok || len(issues) == 0 {
		t.Fatalf("details = %#v, want an issue list", app.Details)
	}
	want := []any{field}
	if index >= 0 {
		want = []any{"items", index, field}
	}
	if fmt.Sprint(issues[0].Path) != fmt.Sprint(want) {
		t.Fatalf("issue path = %v, want %v (%s)", issues[0].Path, want, issues[0].Message)
	}
}

// C-AC6, rules 3 and 4 of api.md endpoint 9, C-AC31: a submit stores the request as PENDING with its items and the
// copied steps of the effective flow. The first step has the due time. Nothing applies: the entries table is
// unchanged. One activity line names the calendar and the counts.
func TestSubmitChangeStoresTheRequestItemsAndStepsAndAppliesNothing(t *testing.T) {
	f := newFixture(t)
	entryID := f.liveEntry("2027-05-01", "OFF", "Hari Buruh", "*")
	entriesBefore := queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_entries`)
	linesBefore := f.activityLines()

	change := f.mustSubmit(f.add("2027-03-11"), move(entryID, "2027-05-02"), f.add("2027-03-12", f.typeFT))

	if change.Status != "PENDING" || change.Origin != "MANUAL" || change.CalendarID != f.cal.ID || change.ItemCount != 3 || change.Reason != "Kebijakan baru" ||
		change.WorkflowVersionID != f.versionID || !change.SubmittedAt.Equal(time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("change = %+v", change)
	}
	if len(change.Steps) != 2 || change.Steps[0].Order != 1 || change.Steps[0].ApproverPermission != "calendar:approve" || change.Steps[0].Status != "WAITING" ||
		change.Steps[1].Order != 2 || change.Steps[1].Status != "WAITING" {
		t.Fatalf("steps = %+v", change.Steps)
	}
	if due := change.Steps[0].DueAt; due == nil || !due.Equal(time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("step 1 due = %v, want 72 hours after the submit", due)
	}
	if change.Steps[1].DueAt != nil {
		t.Fatalf("step 2 due = %v, want none until it becomes current", change.Steps[1].DueAt)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_change_steps WHERE change_id = $1 AND maker_account_id = $2`, change.ID, f.hr.ID); n != 2 {
		t.Fatalf("steps with the maker copy = %d, want 2", n)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_change_items WHERE change_id = $1`, change.ID); n != 3 {
		t.Fatalf("stored items = %d, want 3", n)
	}
	if got := queryString(t, f.pool, `SELECT string_agg(action::text || ':' || COALESCE(employee_type_ids::text, ''), ',' ORDER BY seq) FROM calendar_change_items WHERE change_id = $1`, change.ID); got != "ADD:{},MOVE:{},ADD:{"+f.typeFT+"}" {
		t.Fatalf("stored actions and types = %s", got)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_entries`); n != entriesBefore {
		t.Fatalf("C-AC6: entries = %d, want %d (nothing applies before the approval)", n, entriesBefore)
	}
	if got := f.activityLines() - linesBefore; got != 1 {
		t.Fatalf("C-AC31: activity lines = %d, want 1", got)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM logging_activities WHERE email = 'hr@example.test' AND description LIKE '%Kalender Kantor%ADD 2, MOVE 1, REMOVE 0, CHANGE 0%'`); n != 1 {
		t.Fatalf("the activity line does not name the calendar and the counts")
	}
}

// C-AC8: the all-companies version has 2 steps and company A has its own version with 1 step. Company A gets 1
// step and company B gets 2.
func TestC_AC8_TheCompanyVersionWinsOverTheAllCompaniesVersion(t *testing.T) {
	f := newFixture(t)
	versionA := queryString(t, f.pool, `INSERT INTO workflow_versions (process_key, company_id, effective_from, updated_at)
		VALUES ('calendar.change_approval', $1, '2026-01-01', now()) RETURNING id`, f.companyA)
	mustExec(t, f.pool, `INSERT INTO workflow_steps (version_id, step_order, approver_permission, escalation_permission, time_limit_hours)
		VALUES ($1, 1, 'calendar:approve', 'company:access:all', 24)`, versionA)

	changeA := f.mustSubmit(f.add("2027-03-11"))
	if changeA.WorkflowVersionID != versionA || len(changeA.Steps) != 1 {
		t.Fatalf("company A change = %+v, want its own version with 1 step", changeA)
	}

	calB := f.newCalendar(f.companyB, "Kalender B", true)
	d := date("2027-03-11")
	changeB, err := f.svc.SubmitChange(f.as(f.hr), calendar.SubmitChangeInput{CalendarID: calB.ID, Reason: "B", IdempotencyKey: f.key(), Items: []calendar.ChangeItemInput{{
		Action: calendar.ActionAdd, EntryDate: &d, Effect: ptr("OFF"), DayTypeID: &f.dayType, Name: ptr("Libur B"),
	}}})
	if err != nil {
		t.Fatal(err)
	}
	if changeB.WorkflowVersionID != f.versionID || len(changeB.Steps) != 2 {
		t.Fatalf("company B change = %+v, want the all-companies version with 2 steps", changeB)
	}
}

// C-AC9: the steps are frozen at submit. A later version changes neither the version id nor the steps.
func TestC_AC9_ALaterWorkflowVersionDoesNotChangeAPendingRequest(t *testing.T) {
	f := newFixture(t)
	change := f.mustSubmit(f.add("2027-03-11"))

	mustExec(t, f.pool, `UPDATE workflow_versions SET effective_to = '2026-12-24' WHERE id = $1`, f.versionID)
	v2 := queryString(t, f.pool, `INSERT INTO workflow_versions (process_key, effective_from, updated_at) VALUES ('calendar.change_approval', '2026-12-24', now()) RETURNING id`)
	mustExec(t, f.pool, `INSERT INTO workflow_steps (version_id, step_order, approver_permission, escalation_permission, time_limit_hours) VALUES ($1, 1, 'calendar:approve', 'company:access:all', 12)`, v2)

	if got := queryString(t, f.pool, `SELECT workflow_version_id FROM calendar_changes WHERE id = $1`, change.ID); got != f.versionID {
		t.Fatalf("workflow version = %s, want the version of the submit %s", got, f.versionID)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_change_steps WHERE change_id = $1`, change.ID); n != 2 {
		t.Fatalf("steps = %d, want the 2 steps of V1", n)
	}
}

// api.md endpoint 9 rule 3: no workflow version, or a version with no step, answers 422 NO_APPROVAL_FLOW and
// writes nothing.
func TestSubmitWithoutAnApprovalFlowAnswersNoApprovalFlow(t *testing.T) {
	f := newFixture(t)
	linesBefore := f.activityLines()
	mustExec(t, f.pool, `DELETE FROM workflow_steps WHERE version_id = $1`, f.versionID)

	_, err := f.submit(f.add("2027-03-11"))
	wantApp(t, err, 422, "NO_APPROVAL_FLOW")
	mustExec(t, f.pool, `DELETE FROM workflow_versions WHERE id = $1`, f.versionID)
	_, err = f.submit(f.add("2027-03-11"))
	wantApp(t, err, 422, "NO_APPROVAL_FLOW")

	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_changes`); n != 0 {
		t.Fatalf("changes = %d, want 0", n)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_requests`); n != 0 {
		t.Fatalf("idempotency rows = %d, want 0 (a refused submit leaves the key free)", n)
	}
	if got := f.activityLines(); got != linesBefore {
		t.Fatalf("activity lines = %d, want %d", got, linesBefore)
	}
}

// C-AC13: at 23:30 in Jakarta (UTC+7) it is already 01:30 of the next day in Jayapura (UTC+9). An ADD for that next
// day answers 422 because the day has begun at Jayapura. A deactivated location does not count.
func TestC_AC13_ADateThatHasBegunAtAnyActiveLocationAnswers422(t *testing.T) {
	f := newFixtureAt(t, time.Date(2026, 12, 24, 16, 30, 0, 0, time.UTC))

	_, err := f.submit(f.add("2026-12-25"))
	wantIssue(t, err, 0, "entry_date")
	_, err = f.submit(f.add("2026-12-24"))
	wantIssue(t, err, 0, "entry_date")
	if f.countPending() != 0 {
		t.Fatal("a refused submit stored a request")
	}

	f.mustSubmit(f.add("2026-12-26"))
	mustExec(t, f.pool, `UPDATE locations SET active = false WHERE id = $1`, f.locJayapura)
	f.mustSubmit(f.add("2026-12-25"))
}

// C-AC25 and BR8: every date that an item touches must be in the future: the date of an ADD, both dates of a MOVE,
// and the date of the entry that a CHANGE or a REMOVE names.
func TestC_AC25_EveryDateAnItemTouchesMustNotHaveBegun(t *testing.T) {
	f := newFixture(t) // today is 2026-12-23 at both locations
	begun := f.liveEntry("2026-12-23", "OFF", "Hari ini", "*")
	future := f.liveEntry("2027-03-11", "OFF", "Nanti", "*")

	_, err := f.submit(remove(begun))
	wantIssue(t, err, 0, "entry_id")
	_, err = f.submit(changeTypes(begun, f.typeFT))
	wantIssue(t, err, 0, "entry_id")
	_, err = f.submit(move(begun, "2027-03-12"))
	wantIssue(t, err, 0, "entry_id")
	_, err = f.submit(move(future, "2026-12-23"))
	wantIssue(t, err, 0, "entry_date")
	_, err = f.submit(f.add("2027-03-12"), f.add("2026-12-22"))
	wantIssue(t, err, 1, "entry_date")

	f.mustSubmit(remove(future))
	f.mustSubmit(f.add("2026-12-24")) // tomorrow is allowed
}

// C-AC43 and BR28: HALF needs a time, OFF and WORK have none, and from is before until.
func TestC_AC43_TheEffectAndItsTimesFollowBR28(t *testing.T) {
	f := newFixture(t)
	item := func(effect string, from, until *string) calendar.ChangeItemInput {
		in := f.add("2027-03-11")
		in.Effect, in.WorkFrom, in.WorkUntil = &effect, from, until
		return in
	}
	for name, in := range map[string]calendar.ChangeItemInput{
		"HALF with no time":         item("HALF", nil, nil),
		"OFF with a time":           item("OFF", ptr("08:00"), nil),
		"WORK with a time":          item("WORK", nil, ptr("12:00")),
		"from after until":          item("HALF", ptr("13:00"), ptr("12:00")),
		"from equal to until":       item("HALF", ptr("12:00"), ptr("12:00")),
		"a time that is not a time": item("HALF", ptr("25:00"), nil),
		"an unknown effect":         item("SHIFT", nil, nil),
	} {
		if _, err := f.submit(in); err == nil {
			t.Fatalf("%s: the submit passed, want 422", name)
		} else {
			wantApp(t, err, 422, "VALIDATION_ERROR")
		}
	}
	if f.countPending() != 0 {
		t.Fatal("a refused submit stored a request")
	}

	f.mustSubmit(item("HALF", nil, ptr("12:00")))
	f.mustSubmit(item("HALF", ptr("13:00"), nil))
	change := f.mustSubmit(item("HALF", ptr("08:00"), ptr("12:00")))
	if got := queryString(t, f.pool, `SELECT effect::text || ' ' || work_from::text || ' ' || work_until::text FROM calendar_change_items WHERE change_id = $1`, change.ID); got != "HALF 08:00:00 12:00:00" {
		t.Fatalf("stored effect and times = %q", got)
	}
}

// C-AC62 and BR38: a field that the action forbids, a missing required field, and a CHANGE with nothing to change
// answer 422 at the field of the item.
func TestC_AC62_TheFieldsOfEachActionFollowBR38(t *testing.T) {
	f := newFixture(t)
	entry := f.liveEntry("2027-03-11", "OFF", "Nanti", "*")
	d := date("2027-03-20")
	cases := []struct {
		name  string
		item  calendar.ChangeItemInput
		field string
	}{
		{"MOVE with an effect", calendar.ChangeItemInput{Action: "MOVE", EntryID: &entry, EntryDate: &d, Effect: ptr("OFF")}, "effect"},
		{"MOVE with a name", calendar.ChangeItemInput{Action: "MOVE", EntryID: &entry, EntryDate: &d, Name: ptr("X")}, "name"},
		{"MOVE with employee types", calendar.ChangeItemInput{Action: "MOVE", EntryID: &entry, EntryDate: &d, EmployeeTypeIDs: []string{f.typeFT}}, "employee_type_ids"},
		{"MOVE without a date", calendar.ChangeItemInput{Action: "MOVE", EntryID: &entry}, "entry_date"},
		{"REMOVE with a date", calendar.ChangeItemInput{Action: "REMOVE", EntryID: &entry, EntryDate: &d}, "entry_date"},
		{"REMOVE with a day type", calendar.ChangeItemInput{Action: "REMOVE", EntryID: &entry, DayTypeID: &f.dayType}, "day_type_id"},
		{"REMOVE without an entry", calendar.ChangeItemInput{Action: "REMOVE"}, "entry_id"},
		{"CHANGE with a date", calendar.ChangeItemInput{Action: "CHANGE", EntryID: &entry, EntryDate: &d, Name: ptr("X")}, "entry_date"},
		{"CHANGE with no field", calendar.ChangeItemInput{Action: "CHANGE", EntryID: &entry}, "effect"},
		{"CHANGE without an entry", calendar.ChangeItemInput{Action: "CHANGE", Name: ptr("X")}, "entry_id"},
		{"CHANGE with a time and no effect", calendar.ChangeItemInput{Action: "CHANGE", EntryID: &entry, Name: ptr("X"), WorkUntil: ptr("12:00")}, "work_from"},
		{"ADD with an entry", calendar.ChangeItemInput{Action: "ADD", EntryID: &entry, EntryDate: &d, Effect: ptr("OFF"), DayTypeID: &f.dayType, Name: ptr("X")}, "entry_id"},
		{"ADD without a name", calendar.ChangeItemInput{Action: "ADD", EntryDate: &d, Effect: ptr("OFF"), DayTypeID: &f.dayType}, "name"},
		{"ADD without a day type", calendar.ChangeItemInput{Action: "ADD", EntryDate: &d, Effect: ptr("OFF"), Name: ptr("X")}, "day_type_id"},
		{"ADD with a blank name", calendar.ChangeItemInput{Action: "ADD", EntryDate: &d, Effect: ptr("OFF"), DayTypeID: &f.dayType, Name: ptr("   ")}, "name"},
		{"an unknown action", calendar.ChangeItemInput{Action: "COPY", EntryID: &entry}, "action"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := f.submit(f.add("2027-04-01"), tc.item)
			wantIssue(t, err, 1, tc.field)
		})
	}
	if f.countPending() != 0 {
		t.Fatal("a refused submit stored a request")
	}

	// The valid shape of each action passes.
	f.mustSubmit(move(entry, "2027-03-20"))
	f.mustSubmit(remove(entry))
	f.mustSubmit(calendar.ChangeItemInput{Action: "CHANGE", EntryID: &entry, Effect: ptr("HALF"), WorkUntil: ptr("12:00")})
}

// C-AC33 and BR22: 101 items answer 422, no item answers 422, and 100 items pass.
func TestC_AC33_ARequestHasOneToOneHundredItems(t *testing.T) {
	f := newFixture(t)
	var items []calendar.ChangeItemInput
	start := date("2027-04-01")
	for i := 0; i < 101; i++ {
		d := start.AddDate(0, 0, i)
		in := f.add("2027-04-01")
		in.EntryDate = &d
		items = append(items, in)
	}
	_, err := f.submit(items...)
	wantIssue(t, err, -1, "items")
	_, err = f.submit()
	wantIssue(t, err, -1, "items")
	if f.countPending() != 0 {
		t.Fatal("a refused submit stored a request")
	}

	change := f.mustSubmit(items[:100]...)
	if change.ItemCount != 100 {
		t.Fatalf("item count = %d, want 100", change.ItemCount)
	}
}

// BR3 and the entry checks: an unknown or inactive day type, an unknown or inactive employee type, an entry that
// does not exist, is cancelled, or belongs to another calendar, and a second item on one entry answer 422.
func TestSubmitRefusesAnUnknownReferenceAndAnEntryThatIsNotLive(t *testing.T) {
	f := newFixture(t)
	live := f.liveEntry("2027-03-11", "OFF", "Nanti", "*")
	cancelled := f.liveEntry("2027-03-12", "OFF", "Batal", "*")
	mustExec(t, f.pool, `UPDATE calendar_entry_scopes SET live = false WHERE entry_id = $1`, cancelled)
	mustExec(t, f.pool, `UPDATE calendar_entries SET status = 'CANCELLED', cancelled_at = now(), cancelled_by_change_id = created_by_change_id WHERE id = $1`, cancelled)
	other := f.newCalendar(f.companyB, "Kalender B", true)
	otherEntry := queryString(t, f.pool, `INSERT INTO calendar_changes (calendar_id, status, origin, maker_account_id, reason, workflow_version_id, decided_at, updated_at)
		VALUES ($1, 'APPROVED', 'MANUAL', 'hr', 'seed', $2, now(), now()) RETURNING id`, other.ID, f.versionID)
	otherID := queryString(t, f.pool, `INSERT INTO calendar_entries (calendar_id, entry_date, effect, day_type_id, name, status, origin, source_date, created_by_change_id, updated_at)
		VALUES ($1, '2027-03-11', 'OFF', $2, 'B', 'LIVE', 'SOURCE', '2027-03-11', $3, now()) RETURNING id`, other.ID, f.dayType, otherEntry)
	unknown := "00000000-0000-4000-8000-00000000dead"

	badDayType := f.add("2027-04-01")
	badDayType.DayTypeID = &unknown
	_, err := f.submit(badDayType)
	wantIssue(t, err, 0, "day_type_id")
	mustExec(t, f.pool, `UPDATE reference_list_items SET active = false WHERE id = $1`, f.typePT)
	_, err = f.submit(f.add("2027-04-01", f.typePT))
	wantIssue(t, err, 0, "employee_type_ids")
	_, err = f.submit(f.add("2027-04-01", unknown))
	wantIssue(t, err, 0, "employee_type_ids")
	_, err = f.submit(remove(unknown))
	wantIssue(t, err, 0, "entry_id")
	_, err = f.submit(remove(cancelled))
	wantIssue(t, err, 0, "entry_id")
	_, err = f.submit(remove(otherID))
	wantIssue(t, err, 0, "entry_id")
	_, err = f.submit(remove(live), move(live, "2027-03-20"))
	wantIssue(t, err, 1, "entry_id")
	if f.countPending() != 0 {
		t.Fatal("a refused submit stored a request")
	}
}

// The body of a submit: a blank or too long reason, a blank key, and a day with no item answer 422 at the field.
func TestSubmitRefusesABadReasonAndAKey(t *testing.T) {
	f := newFixture(t)
	submit := func(reason, key string) error {
		_, err := f.svc.SubmitChange(f.as(f.hr), calendar.SubmitChangeInput{CalendarID: f.cal.ID, Reason: reason, IdempotencyKey: key, Items: []calendar.ChangeItemInput{f.add("2027-03-11")}})
		return err
	}
	wantIssue(t, submit("   ", f.key()), -1, "reason")
	wantIssue(t, submit(string(make([]rune, 501)), f.key()), -1, "reason")
	wantIssue(t, submit("ok", ""), -1, "idempotency_key")
	if f.countPending() != 0 {
		t.Fatal("a refused submit stored a request")
	}
}

// C-AC17: a live entry for every type on 2027-03-11 and an ADD for "Kontrak" on the same date. The submit answers
// 409 CONFLICT. The same holds for an entry of one type and an ADD for every type, and for two ADD items of one
// request that overlap.
func TestC_AC17_ASecondEntryForTheSameTypeOnADateAnswers409(t *testing.T) {
	f := newFixture(t)
	f.liveEntry("2027-03-11", "OFF", "Semua", "*")
	f.liveEntry("2027-03-12", "OFF", "Tetap saja", f.typeFT)

	_, err := f.submit(f.add("2027-03-11", f.typePT))
	wantApp(t, err, 409, "CONFLICT")
	_, err = f.submit(f.add("2027-03-12"))
	wantApp(t, err, 409, "CONFLICT")
	_, err = f.submit(f.add("2027-03-12", f.typeFT, f.typePT))
	wantApp(t, err, 409, "CONFLICT")
	_, err = f.submit(f.add("2027-03-20", f.typePT), f.add("2027-03-20"))
	wantApp(t, err, 409, "CONFLICT")
	if f.countPending() != 0 {
		t.Fatal("a refused submit stored a request")
	}
}

// C-AC18: an entry for "Tetap" only and an ADD for "Kontrak" only on the same date do not overlap, so the submit
// passes. The effective state after the request counts: a MOVE or a REMOVE frees its old date, and a CHANGE of the
// types can make a conflict.
func TestC_AC18_EntriesOfOtherTypesAndTheStateAfterTheRequestDoNotConflict(t *testing.T) {
	f := newFixture(t)
	ft := f.liveEntry("2027-03-11", "OFF", "Tetap saja", f.typeFT)
	all := f.liveEntry("2027-03-15", "OFF", "Semua", "*")

	f.mustSubmit(f.add("2027-03-11", f.typePT))
	f.mustSubmit(move(all, "2027-03-16"), f.add("2027-03-15")) // the move frees 03-15 for the new entry
	f.mustSubmit(remove(all), f.add("2027-03-15", f.typePT))   // the removal frees it too
	f.mustSubmit(f.add("2027-03-20", f.typeFT), f.add("2027-03-20", f.typePT))
	f.mustSubmit(changeTypes(ft, f.typeFT, f.typePT)) // the entry does not conflict with itself

	// A CHANGE of the entry on 03-15 to "Tetap" conflicts with an ADD for "Tetap" on 03-15 in the same request.
	_, err := f.submit(changeTypes(all, f.typeFT), f.add("2027-03-15", f.typeFT))
	wantApp(t, err, 409, "CONFLICT")
}

// C-AC30: two submits with the same key and body make one request. A replay returns the first request, also when
// the date has begun by then (the replay check runs before the state guards, L232). The same key with another body
// answers 409 IDEMPOTENCY_KEY_REUSED. The key is scoped by account.
func TestC_AC30_TheSameKeyAndBodyMakeOneRequest(t *testing.T) {
	f := newFixture(t)
	key := "0000000a-0000-4000-8000-00000000000b" // has letters, so the upper-case form differs
	first, err := f.submitAs(f.as(f.hr), key, f.add("2027-03-11"))
	if err != nil {
		t.Fatal(err)
	}
	linesAfterFirst := f.activityLines()

	again, err := f.submitAs(f.as(f.hr), key, f.add("2027-03-11"))
	if err != nil || again.ID != first.ID || len(again.Steps) != 2 || again.ItemCount != 1 {
		t.Fatalf("replay = %+v, %v, want the first request %s", again, err, first.ID)
	}
	// The same body with other spaces and the upper-case key is the same body.
	spaced := f.add("2027-03-11")
	spaced.Name = ptr("  Libur Uji ")
	if again, err = f.svc.SubmitChange(f.as(f.hr), calendar.SubmitChangeInput{CalendarID: f.cal.ID, Reason: " Kebijakan baru ", IdempotencyKey: upper(key), Items: []calendar.ChangeItemInput{spaced}}); err != nil || again.ID != first.ID {
		t.Fatalf("replay with spaces and an upper-case key = %+v, %v, want the first request", again, err)
	}
	if got := f.activityLines(); got != linesAfterFirst {
		t.Fatalf("activity lines = %d, want %d (a replay writes none)", got, linesAfterFirst)
	}
	if f.countPending() != 1 {
		t.Fatalf("pending requests = %d, want 1", f.countPending())
	}

	_, err = f.submitAs(f.as(f.hr), key, f.add("2027-03-12"))
	wantApp(t, err, 409, "IDEMPOTENCY_KEY_REUSED")
	_, err = f.svc.SubmitChange(f.as(f.hr), calendar.SubmitChangeInput{CalendarID: f.cal.ID, Reason: "Alasan lain", IdempotencyKey: key, Items: []calendar.ChangeItemInput{f.add("2027-03-11")}})
	wantApp(t, err, 409, "IDEMPOTENCY_KEY_REUSED")

	// A later clock: 2027-03-11 has begun, but the replay still returns the first request.
	later := calendar.NewService(f.pool, slog.New(slog.NewTextHandler(io.Discard, nil)), func() time.Time { return time.Date(2027, 3, 12, 1, 0, 0, 0, time.UTC) }, "Asia/Jakarta")
	if again, err = later.SubmitChange(f.as(f.hr), calendar.SubmitChangeInput{CalendarID: f.cal.ID, Reason: "Kebijakan baru", IdempotencyKey: key, Items: []calendar.ChangeItemInput{f.add("2027-03-11")}}); err != nil || again.ID != first.ID {
		t.Fatalf("replay after the date began = %+v, %v, want the first request", again, err)
	}
	// A new key for the same body is refused by the date rule at that clock.
	_, err = later.SubmitChange(f.as(f.hr), calendar.SubmitChangeInput{CalendarID: f.cal.ID, Reason: "Kebijakan baru", IdempotencyKey: f.key(), Items: []calendar.ChangeItemInput{f.add("2027-03-11")}})
	wantIssue(t, err, 0, "entry_date")

	// Another account may use the same key for its own request.
	other, err := f.submitAs(f.as(f.scopedA), key, f.add("2027-03-13"))
	if err != nil || other.ID == first.ID {
		t.Fatalf("other account with the same key = %+v, %v, want its own request", other, err)
	}
}

func upper(s string) string {
	out := []byte(s)
	for i, c := range out {
		if c >= 'a' && c <= 'f' {
			out[i] = c - 'a' + 'A'
		}
	}
	return string(out)
}

// C-AC30, parallel: ten submits with one key and body at once make one request, one activity line, and the same id.
func TestC_AC30_ParallelSubmitsWithOneKeyMakeOneRequest(t *testing.T) {
	f := newFixture(t)
	key := f.key()
	linesBefore := f.activityLines()
	var wg sync.WaitGroup
	ids := make([]string, 10)
	errs := make([]error, 10)
	for i := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			change, err := f.submitAs(f.as(f.hr), key, f.add("2027-03-11"))
			ids[i], errs[i] = change.ID, err
		}()
	}
	wg.Wait()
	for i := range ids {
		if errs[i] != nil || ids[i] != ids[0] || ids[i] == "" {
			t.Fatalf("submit %d = %q, %v, want the id %q", i, ids[i], errs[i], ids[0])
		}
	}
	if f.countPending() != 1 || f.activityLines()-linesBefore != 1 {
		t.Fatalf("requests = %d, activity lines = %d, want 1 and 1", f.countPending(), f.activityLines()-linesBefore)
	}
}

// Held lock, S11 and D13: another transaction holds the idempotency lock of the (account, key) pair. Two submits
// with that key wait for it. After the release, both return one request.
func TestSubmitWaitsForTheIdempotencyLockOfItsKey(t *testing.T) {
	f := newFixture(t)
	key := f.key()
	ctx := context.Background()
	tx, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7308002, hashtext($1))`, f.hr.ID+":"+key); err != nil {
		t.Fatal(err)
	}

	done := make(chan calendar.Change, 2)
	fail := make(chan error, 2)
	for range 2 {
		go func() {
			change, err := f.submitAs(f.as(f.hr), key, f.add("2027-03-11"))
			if err != nil {
				fail <- err
				return
			}
			done <- change
		}()
	}
	select {
	case change := <-done:
		t.Fatalf("a submit finished (%s) while the idempotency lock was held", change.ID)
	case err := <-fail:
		t.Fatalf("a submit failed (%v) while the idempotency lock was held", err)
	case <-time.After(400 * time.Millisecond):
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for range 2 {
		select {
		case change := <-done:
			ids = append(ids, change.ID)
		case err := <-fail:
			t.Fatalf("a submit failed after the release: %v", err)
		case <-time.After(5 * time.Second):
			t.Fatal("a submit did not finish after the release")
		}
	}
	if ids[0] != ids[1] || f.countPending() != 1 {
		t.Fatalf("ids = %v, pending = %d, want one request", ids, f.countPending())
	}
}

// Held lock, BR10 and D12: another transaction holds the calendar lock and writes a live entry for every type on
// 2027-03-11, as an approval does. A submit with an ADD for that date waits for the lock, then reads the committed
// entry and answers 409. Without the lock before the read, the submit would pass on the old state.
func TestSubmitTakesTheCalendarLockBeforeTheOverlapCheck(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	tx, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7308001, hashtext($1))`, f.cal.ID); err != nil {
		t.Fatal(err)
	}
	var changeID, entryID string
	if err := tx.QueryRow(ctx, `INSERT INTO calendar_changes (calendar_id, status, origin, maker_account_id, reason, workflow_version_id, decided_at, updated_at)
		VALUES ($1, 'APPROVED', 'MANUAL', 'hr', 'seed', $2, now(), now()) RETURNING id`, f.cal.ID, f.versionID).Scan(&changeID); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `INSERT INTO calendar_entries (calendar_id, entry_date, effect, day_type_id, name, status, origin, source_date, created_by_change_id, updated_at)
		VALUES ($1, '2027-03-11', 'OFF', $2, 'Baru', 'LIVE', 'SOURCE', '2027-03-11', $3, now()) RETURNING id`, f.cal.ID, f.dayType, changeID).Scan(&entryID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO calendar_entry_scopes (entry_id, calendar_id, entry_date, scope_key, live) VALUES ($1, $2, '2027-03-11', '*', true)`, entryID, f.cal.ID); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := f.submit(f.add("2027-03-11", f.typePT))
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("the submit finished (%v) while the calendar lock was held", err)
	case <-time.After(400 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		wantApp(t, err, 409, "CONFLICT")
	case <-time.After(5 * time.Second):
		t.Fatal("the submit did not finish after the calendar lock was released")
	}
	if f.countPending() != 0 {
		t.Fatal("the refused submit stored a request")
	}
}

// BR16 and C-AC26: a calendar outside the access list of the actor and an unknown calendar answer 404, and nothing
// is stored.
func TestSubmitOnACalendarOutOfScopeAnswers404(t *testing.T) {
	f := newFixture(t)
	calB := f.newCalendar(f.companyB, "Kalender B", true)
	linesBefore := f.activityLines()

	_, err := f.svc.SubmitChange(f.as(f.scopedA), calendar.SubmitChangeInput{CalendarID: calB.ID, Reason: "x", IdempotencyKey: f.key(), Items: []calendar.ChangeItemInput{f.add("2027-03-11")}})
	wantApp(t, err, 404, "")
	_, err = f.svc.SubmitChange(f.as(f.hr), calendar.SubmitChangeInput{CalendarID: "00000000-0000-4000-8000-000000000000", Reason: "x", IdempotencyKey: f.key(), Items: []calendar.ChangeItemInput{f.add("2027-03-11")}})
	wantApp(t, err, 404, "")
	if f.countPending() != 0 || f.activityLines() != linesBefore {
		t.Fatal("a refused submit stored a request or an activity line")
	}
	// An actor in scope submits for company A.
	if _, err := f.submitAs(f.as(f.scopedA), f.key(), f.add("2027-03-11")); err != nil {
		t.Fatal(err)
	}
}

// recordingNotifier records each call and checks that the request is visible in the transaction that it gets.
type recordingNotifier struct {
	calls  atomic.Int32
	events []calendar.ChangeSubmittedEvent
	mu     sync.Mutex
	err    error
	seen   bool
}

func (n *recordingNotifier) ChangeSubmitted(ctx context.Context, tx pgx.Tx, event calendar.ChangeSubmittedEvent) error {
	n.calls.Add(1)
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM calendar_changes WHERE id = $1`, event.ChangeID).Scan(&count); err != nil {
		return err
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.events = append(n.events, event)
	n.seen = count == 1
	return n.err
}

// J02: the notification job is queued in the transaction of the submit. The notifier sees the uncommitted request
// and gets the first step. A replay queues no second job. When the notifier fails, the whole submit rolls back: no
// request, no items, no steps, no key, and no activity line.
func TestTheSubmitNotificationIsQueuedInTheTransactionOfTheSubmit(t *testing.T) {
	f := newFixture(t)
	notifier := &recordingNotifier{}
	f.svc.WithNotifier(notifier)
	key := f.key()

	change, err := f.submitAs(f.as(f.hr), key, f.add("2027-03-11"))
	if err != nil {
		t.Fatal(err)
	}
	if notifier.calls.Load() != 1 || !notifier.seen {
		t.Fatalf("notifier calls = %d, saw the request in its transaction = %v, want 1 and true", notifier.calls.Load(), notifier.seen)
	}
	event := notifier.events[0]
	if event.ChangeID != change.ID || event.CalendarID != f.cal.ID || event.CompanyID != f.companyA || event.MakerID != f.hr.ID ||
		event.FirstStep.Order != 1 || event.FirstStep.ApproverPermission != "calendar:approve" {
		t.Fatalf("event = %+v", event)
	}
	if _, err := f.submitAs(f.as(f.hr), key, f.add("2027-03-11")); err != nil || notifier.calls.Load() != 1 {
		t.Fatalf("replay: err = %v, notifier calls = %d, want no second job", err, notifier.calls.Load())
	}

	notifier.err = errors.New("queue is down")
	linesBefore := f.activityLines()
	failKey := f.key()
	if _, err := f.submitAs(f.as(f.hr), failKey, f.add("2027-03-12")); err == nil {
		t.Fatal("the submit passed although the notification job failed")
	}
	if f.countPending() != 1 || f.activityLines() != linesBefore {
		t.Fatalf("pending = %d, activity lines = %d: the failed submit left rows", f.countPending(), f.activityLines()-linesBefore)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_requests WHERE idempotency_key = $1`, failKey); n != 0 {
		t.Fatalf("idempotency rows = %d, want 0 (the key stays free)", n)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_change_items`); n != 1 {
		t.Fatalf("stored items = %d, want only the item of the first request", n)
	}
	notifier.err = nil
	if _, err := f.submitAs(f.as(f.hr), failKey, f.add("2027-03-12")); err != nil {
		t.Fatalf("retry with the same key after the failure: %v", err)
	}
}
