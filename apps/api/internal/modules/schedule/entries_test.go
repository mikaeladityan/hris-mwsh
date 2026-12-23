package schedule_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

// fakeAttendance is the attendance port of AC69: it answers the cells in the set.
type fakeAttendance map[plannedwork.EmployeeDate]bool

func (f fakeAttendance) WithAttendance(_ context.Context, _ plannedwork.DBTX, pairs []plannedwork.EmployeeDate) (map[plannedwork.EmployeeDate]bool, error) {
	out := map[plannedwork.EmployeeDate]bool{}
	for _, p := range pairs {
		if f[p] {
			out[p] = true
		}
	}
	return out, nil
}

func ent(employee, day string, code *string) contract.ScheduleEntryInput {
	return contract.ScheduleEntryInput{EmployeeId: employee, WorkDate: date(day), ShiftCode: code}
}

func (e *env) save(roster string, rowVersion int, entries ...contract.ScheduleEntryInput) (contract.ResponseScheduleEntriesSaved, error) {
	return e.svc.SaveEntries(e.ctx, roster, contract.RequestScheduleEntriesSave{IdempotencyKey: key(), RowVersion: rowVersion, Entries: entries})
}

func (e *env) mustSave(roster string, rowVersion int, entries ...contract.ScheduleEntryInput) contract.ResponseScheduleEntriesSaved {
	e.t.Helper()
	out, err := e.save(roster, rowVersion, entries...)
	if err != nil {
		e.t.Fatalf("save: %v", err)
	}
	return out
}

func rules(f []contract.ScheduleFinding, rule contract.ScheduleRuleCode) []contract.ScheduleFinding {
	var out []contract.ScheduleFinding
	for _, x := range f {
		if x.RuleCode == rule {
			out = append(out, x)
		}
	}
	return out
}

// rosterEnv is a roster of the week of 2027-03-08 with the shifts I 07:00-15:00, III 13:00-22:00, X 10:00-19:00, and
// M 10:00-18:00, and one ACTIVE employee that is placed at the location.
func rosterEnv(t testing.TB) (*env, string, string) {
	e := newEnv(t)
	e.rosterSettings("")
	e.shiftPatternFor(e.location, "Toko", shift("I", "07:00", "15:00"), shift("III", "13:00", "22:00"), shift("X", "10:00", "19:00"), shift("M", "10:00", "18:00"))
	return e, e.mustRoster(e.location, "2027-03-08"), e.employee(e.company, e.location, "ACTIVE")
}

// AC62: two entries of one employee and date answer 422 DUPLICATE_ENTRY and save nothing.
func TestSaveEntriesDuplicate(t *testing.T) {
	e, roster, emp := rosterEnv(t)
	_, err := e.save(roster, 1, ent(emp, "2027-03-09", ptr("I")), ent(emp, "2027-03-09", ptr("X")))
	wantErr(t, err, 422, "DUPLICATE_ENTRY")
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries`); n != 0 {
		t.Fatalf("entries = %d, want 0", n)
	}
}

// AC63: the unique key refuses a second row of one roster, employee, and date.
func TestEntriesUniqueKey(t *testing.T) {
	e, roster, emp := rosterEnv(t)
	e.mustSave(roster, 1, ent(emp, "2027-03-09", ptr("I")))
	version := e.str(`SELECT pattern_version_id FROM schedule_rosters WHERE id = $1`, roster)
	_, err := e.pool.Exec(context.Background(), `INSERT INTO schedule_roster_entries (roster_id, employee_id, work_date, shift_id, pattern_version_id, is_day_off, updated_at)
		VALUES ($1, $2, '2027-03-09', NULL, $3, true, now())`, roster, emp, version)
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != "23505" {
		t.Fatalf("err = %v, want 23505", err)
	}
}

// AC64: the same key and body replay with no write; another body with the key answers 409.
func TestSaveEntriesIdempotent(t *testing.T) {
	e, roster, emp := rosterEnv(t)
	in := contract.RequestScheduleEntriesSave{IdempotencyKey: key(), RowVersion: 1, Entries: []contract.ScheduleEntryInput{ent(emp, "2027-03-09", ptr("I"))}}
	first, err := e.svc.SaveEntries(e.ctx, roster, in)
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	second, err := e.svc.SaveEntries(e.ctx, roster, in)
	if err != nil || second.RowVersion != first.RowVersion {
		t.Fatalf("replay = %+v, %v; want row_version %d", second, err, first.RowVersion)
	}
	in.Entries = []contract.ScheduleEntryInput{ent(emp, "2027-03-09", ptr("X"))}
	_, err = e.svc.SaveEntries(e.ctx, roster, in)
	wantErr(t, err, 409, "IDEMPOTENCY_KEY_REUSED")
	_, err = e.save(roster, 1, ent(emp, "2027-03-09", ptr("I")))
	wantErr(t, err, 409, "STALE_VERSION")
}

// AC17: an employee with a live entry in another location is refused with 409 DOUBLE_ASSIGNMENT.
func TestSaveEntriesDoubleAssignment(t *testing.T) {
	e, roster, emp := rosterEnv(t)
	other := e.secondLocation()
	e.shiftPatternFor(other, "Toko B", shift("I", "07:00", "15:00"))
	otherRoster := e.mustRoster(other, "2027-03-08")
	e.mustSave(otherRoster, 1, ent(emp, "2027-03-09", ptr("I")))
	_, err := e.save(roster, 1, ent(emp, "2027-03-09", ptr("I")))
	wantErr(t, err, 409, "DOUBLE_ASSIGNMENT")
}

// BR12: an employee of another company answers 422 EMPLOYEE_COMPANY.
func TestSaveEntriesEmployeeCompany(t *testing.T) {
	e, roster, _ := rosterEnv(t)
	foreign := e.employee(e.other, "", "ACTIVE")
	_, err := e.save(roster, 1, ent(foreign, "2027-03-09", ptr("I")))
	wantErr(t, err, 422, "EMPLOYEE_COMPANY")
}

// AC18, AC73: one cell holds one shift, so an overlap comes from adjacent windows: a night shift that ends after the
// next shift starts. The save passes and the answer holds OVERLAP (BLOCK).
func TestFindingOverlapBlock(t *testing.T) {
	e, roster, emp := rosterEnv(t)
	e.exec(`INSERT INTO schedule_shifts (version_id, code, name, start_time, end_time, ends_next_day, updated_at)
		SELECT pattern_version_id, 'N', 'Night', '22:00', '09:00', true, now() FROM schedule_rosters WHERE id = $1`, roster)
	out := e.mustSave(roster, 1, ent(emp, "2027-03-08", ptr("N")), ent(emp, "2027-03-09", ptr("I")))
	got := rules(out.Findings, contract.OVERLAP)
	if len(got) != 1 || got[0].Severity != contract.BLOCK {
		t.Fatalf("overlap findings = %+v, want one BLOCK", got)
	}
}

// AC19: seven working days with no day off give one WEEKLY_OFF_COUNT warning, and the save passes.
func TestFindingWeeklyOffCount(t *testing.T) {
	e, roster, emp := rosterEnv(t)
	var entries []contract.ScheduleEntryInput
	for _, d := range []string{"08", "09", "10", "11", "12", "13", "14"} {
		entries = append(entries, ent(emp, "2027-03-"+d, ptr("I")))
	}
	out := e.mustSave(roster, 1, entries...)
	got := rules(out.Findings, contract.WEEKLYOFFCOUNT)
	if len(got) != 1 || got[0].Severity != contract.WARN || got[0].EmployeeId != emp || got[0].WeekStart == nil {
		t.Fatalf("weekly findings = %+v, want one WARN for the week", got)
	}
}

// BR14 (ARC decision, q14): WEEKLY_OFF_COUNT checks only the full weeks inside the period. A 10-day period has one full
// week; the 3 days after it are not checked, even with no day off.
func TestFindingWeeklyOffCountSkipsPartialWeek(t *testing.T) {
	e, roster, emp := rosterEnv(t)
	e.exec(`UPDATE schedule_rosters SET period_end = '2027-03-17' WHERE id = $1`, roster)
	var entries []contract.ScheduleEntryInput
	for _, d := range []string{"08", "09", "10", "11", "12", "13", "14", "15", "16", "17"} {
		entries = append(entries, ent(emp, "2027-03-"+d, ptr("I")))
	}
	out := e.mustSave(roster, 1, entries...)
	got := rules(out.Findings, contract.WEEKLYOFFCOUNT)
	if len(got) != 1 || got[0].WeekStart == nil || got[0].WeekStart.Format("2006-01-02") != "2027-03-08" {
		t.Fatalf("weekly findings = %+v, want one for the full week of 2027-03-08 only", got)
	}
}

// AC20, AC22: a 9-hour rest gives MIN_REST; 12 hours gives none; with the switch off no finding.
func TestFindingMinRest(t *testing.T) {
	e, roster, emp := rosterEnv(t)
	out := e.mustSave(roster, 1, ent(emp, "2027-03-08", ptr("III")), ent(emp, "2027-03-09", ptr("I")))
	if got := rules(out.Findings, contract.MINREST); len(got) != 1 || got[0].Severity != contract.WARN {
		t.Fatalf("min rest = %+v, want one WARN", got)
	}
	out = e.mustSave(roster, out.RowVersion, ent(emp, "2027-03-08", ptr("III")), ent(emp, "2027-03-09", ptr("M")))
	if got := rules(out.Findings, contract.MINREST); len(got) != 0 {
		t.Fatalf("12 hours of rest gave %+v", got)
	}
}

func TestFindingMinRestSwitchOff(t *testing.T) {
	e, roster, emp := rosterEnv(t)
	e.exec(`UPDATE settings_parameter_versions SET value = jsonb_set(value, '{MIN_REST,enabled}', 'false') WHERE parameter_key = $1`, keyConflictRules)
	out := e.mustSave(roster, 1, ent(emp, "2027-03-08", ptr("III")), ent(emp, "2027-03-09", ptr("I")))
	if got := rules(out.Findings, contract.MINREST); len(got) != 0 {
		t.Fatalf("switch off still gave %+v", got)
	}
}

// AC21: an employee that is not ACTIVE gives INACTIVE_EMPLOYEE (BLOCK); the save passes.
func TestFindingInactiveEmployee(t *testing.T) {
	e, roster, emp := rosterEnv(t)
	e.exec(`UPDATE employees SET status = 'SUSPENDED' WHERE id = $1`, emp)
	out := e.mustSave(roster, 1, ent(emp, "2027-03-10", ptr("I")))
	if got := rules(out.Findings, contract.INACTIVEEMPLOYEE); len(got) != 1 || got[0].Severity != contract.BLOCK {
		t.Fatalf("inactive = %+v, want one BLOCK", got)
	}
}

// AC85: MIN_REST, TIME_ZONE, PLACEMENT_MISMATCH, and EMPTY_SHIFT each fire as one WARN and the save passes.
func TestFindingWarnRules(t *testing.T) {
	e, roster, _ := rosterEnv(t)
	other := e.secondLocation()
	e.exec(`UPDATE locations SET time_zone = 'Asia/Makassar' WHERE id = $1`, other)
	borrowed := e.employee(e.company, other, "ACTIVE")
	out := e.mustSave(roster, 1, ent(borrowed, "2027-03-08", ptr("III")), ent(borrowed, "2027-03-09", ptr("I")))
	for _, rule := range []contract.ScheduleRuleCode{contract.MINREST, contract.TIMEZONE, contract.PLACEMENTMISMATCH} {
		got := rules(out.Findings, rule)
		if len(got) == 0 || got[0].Severity != contract.WARN {
			t.Errorf("%s = %+v, want a WARN", rule, got)
		}
	}
	e.employee(e.company, e.location, "ACTIVE")
	roster2, err := e.svc.GetRoster(e.ctx, roster)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got := rules(roster2.Findings, contract.EMPTYSHIFT); len(got) == 0 || got[0].Severity != contract.WARN {
		t.Errorf("EMPTY_SHIFT = %+v, want a WARN for the board employee with no entry", got)
	}
}

// AC69: a changed cell with attendance answers 422 ATTENDANCE_EXISTS and saves nothing; an unchanged cell passes.
func TestSaveEntriesAttendance(t *testing.T) {
	e, roster, emp := rosterEnv(t)
	first := e.mustSave(roster, 1, ent(emp, "2027-03-09", ptr("I")))
	e.svc.WithAttendance(fakeAttendance{{EmployeeID: emp, Date: date("2027-03-09").Time}: true})
	_, err := e.save(roster, first.RowVersion, ent(emp, "2027-03-09", ptr("X")))
	wantErr(t, err, 422, "ATTENDANCE_EXISTS")
	if got := e.str(`SELECT s.code FROM schedule_roster_entries x JOIN schedule_shifts s ON s.id = x.shift_id WHERE x.roster_id = $1`, roster); got != "I" {
		t.Fatalf("entry changed to %s", got)
	}
	if _, err := e.save(roster, first.RowVersion, ent(emp, "2027-03-09", ptr("I")), ent(emp, "2027-03-10", ptr("I"))); err != nil {
		t.Fatalf("unchanged cell: %v", err)
	}
}

// L381: a save waits for the company lock (namespace 7_309_002) and for the idempotency key lock (7_309_001).
func TestSaveEntriesWaitsForLocks(t *testing.T) {
	cases := map[string]func(e *env, k string) (string, []any){
		"company": func(e *env, _ string) (string, []any) {
			return `SELECT pg_advisory_xact_lock(7309002::int, hashtext($1::text))`, []any{e.company}
		},
		"idempotency": func(e *env, k string) (string, []any) {
			return `SELECT pg_advisory_xact_lock(7309001::int, hashtext($1::text))`, []any{"acc:" + k}
		},
	}
	for name, lock := range cases {
		t.Run(name, func(t *testing.T) {
			e, roster, emp := rosterEnv(t)
			k := key()
			tx, err := e.pool.Begin(context.Background())
			if err != nil {
				t.Fatalf("begin: %v", err)
			}
			defer func() { _ = tx.Rollback(context.Background()) }()
			sql, args := lock(e, k)
			if _, err := tx.Exec(context.Background(), sql, args...); err != nil {
				t.Fatalf("hold lock: %v", err)
			}
			done := make(chan error, 1)
			go func() {
				_, err := e.svc.SaveEntries(e.ctx, roster, contract.RequestScheduleEntriesSave{
					IdempotencyKey: k, RowVersion: 1, Entries: []contract.ScheduleEntryInput{ent(emp, "2027-03-09", ptr("I"))},
				})
				done <- err
			}()
			select {
			case err := <-done:
				t.Fatalf("save finished while the lock was held: %v", err)
			case <-time.After(300 * time.Millisecond):
			}
			if err := tx.Rollback(context.Background()); err != nil {
				t.Fatalf("release: %v", err)
			}
			select {
			case err := <-done:
				if err != nil {
					t.Fatalf("save after release: %v", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("save did not finish after the lock was released")
			}
		})
	}
}

// AC82: a version edit of an unused shift and an entry save that uses the shift run one after the other with no
// deadlock. Either the edit wins and the save sees the new hours, or the save wins and the edit answers SHIFT_IN_USE.
func TestVersionEditAndEntrySaveDoNotDeadlock(t *testing.T) {
	e := newEnv(t)
	e.rosterSettings("")
	pattern := e.createShiftPattern("Toko", "2027-04-01", shift("I", "07:00", "15:00"), shift("S", "15:00", "23:00"))
	target := e.location
	if _, err := e.assign(pattern, "LOCATION", &target, "2027-04-01", nil); err != nil {
		t.Fatalf("assign: %v", err)
	}
	roster := e.mustRoster(e.location, "2027-04-05")
	emp := e.employee(e.company, e.location, "ACTIVE")
	versionID, rv := e.versionAt(pattern, "2027-04-01")

	editErr, saveErr := make(chan error, 1), make(chan error, 1)
	go func() {
		editErr <- e.svc.UpdateVersion(e.ctx, pattern, versionID, e.updateInput(rv, "2027-04-01", shift("I", "07:00", "15:00"), shift("S", "15:00", "22:00")))
	}()
	go func() {
		_, err := e.save(roster, 1, ent(emp, "2027-04-06", ptr("S")))
		saveErr <- err
	}()
	var edit, save error
	for i := 0; i < 2; i++ {
		select {
		case edit = <-editErr:
		case save = <-saveErr:
		case <-time.After(10 * time.Second):
			t.Fatal("deadlock: the edit and the save did not finish")
		}
	}
	if save != nil {
		t.Fatalf("save: %v", save)
	}
	if edit != nil {
		wantErr(t, edit, 422, "SHIFT_IN_USE")
	}
}
