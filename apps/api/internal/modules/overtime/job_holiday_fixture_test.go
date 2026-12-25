package overtime

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// Fixture of the holiday work tests (plan T59). It builds on the job fixture: the same people, the real tables, the fake
// attendance reader, and a fake of the roster port. The tests commit real rows, so every row is removed in t.Cleanup (L494).

// holidayDate is a Saturday: the order fixture planner treats it as a weekly rest day.
const holidayDate = "2027-03-13"

// fakeRoster answers the roster work days that a test sets, in one page. A day belongs to the local date (WIB) of the start
// of its first window, as in the real roster; a day with no window belongs to every date. The job reads two dates for each
// run, so a day must not show under the other one.
type fakeRoster struct {
	mu    sync.Mutex
	days  []HolidayWorkDay
	calls int
}

func (r *fakeRoster) daysOf(date time.Time) []HolidayWorkDay {
	var out []HolidayWorkDay
	for _, d := range r.days {
		if len(d.Windows) == 0 || d.Windows[0].Start.In(wib).Format(time.DateOnly) == date.Format(time.DateOnly) {
			out = append(out, d)
		}
	}
	return out
}

func (r *fakeRoster) HolidayWorkDays(_ context.Context, _ plannedwork.DBTX, date time.Time, _ string, _ int) ([]HolidayWorkDay, string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls++
	return r.daysOf(date), "", nil
}

func (r *fakeRoster) HolidayWorkAmong(_ context.Context, _ plannedwork.DBTX, date time.Time, employeeIDs []string) ([]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, d := range r.daysOf(date) {
		if len(d.Windows) > 0 && slices.Contains(employeeIDs, d.EmployeeID) {
			out = append(out, d.EmployeeID)
		}
	}
	return out, nil
}

func (r *fakeRoster) set(days ...HolidayWorkDay) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.days = days
}

type holidayEnv struct {
	*jobEnv
	roster *fakeRoster
}

func newHolidayEnv(t *testing.T) *holidayEnv {
	t.Helper()
	e := &holidayEnv{jobEnv: newJobEnv(t), roster: &fakeRoster{}}
	// Registered after the job cleanup, so it runs first: the order cleanup holds foreign keys from the link rows.
	t.Cleanup(e.cleanupHoliday)
	e.exec(`UPDATE roles SET permissions = permissions || ARRAY['overtime:holiday-work:validate'] WHERE id = $1`, e.prefix+"hrrole")
	e.percents("100", "50")
	return e
}

func (e *holidayEnv) cleanupHoliday() {
	ctx := context.Background()
	statements := []struct {
		sql string
		arg any
	}{
		{`DELETE FROM overtime_holiday_work_orders WHERE employee_id IN (SELECT id FROM employees WHERE company_id = ANY($1))`, []string{e.company, e.company2}},
		{`DELETE FROM overtime_holiday_work WHERE employee_id IN (SELECT id FROM employees WHERE company_id = ANY($1))`, []string{e.company, e.company2}},
		{`DELETE FROM settings_parameter_versions WHERE id LIKE $1`, e.prefix + "hp%"},
	}
	for _, s := range statements {
		if _, err := e.pool.Exec(ctx, s.sql, s.arg); err != nil {
			e.t.Errorf("cleanup: %v\n%s", err, s.sql)
		}
	}
}

// percents writes the company versions of the two holiday work percents for both fixture companies. A company version
// beats the global one (BR5), so the global versions of the post-sync seed (T68) and of the other tests stay as they are
// (towire-r1-s9-F1, T06). The cleanup removes the rows by their id prefix.
func (e *holidayEnv) percents(full, half string) {
	e.t.Helper()
	for i, kv := range []struct {
		key   settings.Key
		value string
	}{{KeyHolidayFullDayMinPercent, full}, {KeyHolidayHalfDayMinPercent, half}} {
		e.exec(`INSERT INTO settings_parameters (key, owner_module, name, value_type, value_schema, scope_levels, updated_at)
			VALUES ($1, 'overtime', $1, 'text', '{}'::jsonb, ARRAY['global','company','position']::settings_scope_level[], now())
			ON CONFLICT (key) DO NOTHING`, kv.key.String())
		for j, company := range []string{e.company, e.company2} {
			e.exec(`INSERT INTO settings_parameter_versions (id, parameter_key, scope_level, company_id, value, effective_from, updated_at)
				VALUES ($1, $2, 'company', $3, $4::jsonb, '2020-01-01', now())`,
				e.prefix+"hp"+string(rune('a'+i))+string(rune('0'+j)), kv.key.String(), company, kv.value)
		}
		// A database without the post-sync seed has no global version, and the roster path reads the global scope: give it
		// one that the cleanup removes. Where the seed exists, the seed row stays untouched.
		e.exec(`INSERT INTO settings_parameter_versions (id, parameter_key, scope_level, value, effective_from, updated_at)
			SELECT $1::text, $2::text, 'global', $3::jsonb, '2020-01-01', now()
			WHERE NOT EXISTS (SELECT 1 FROM settings_parameter_versions WHERE parameter_key = $2::text AND scope_level = 'global' AND cancelled_at IS NULL)`,
			e.prefix+"hp"+string(rune('a'+i))+"g", kv.key.String(), kv.value)
	}
}

// withoutGlobalPercents removes the global versions of the two percents for this test only: the rows of the post-sync seed
// (T68) come back exactly when the test ends, with their created_at and updated_at. The global rows that this fixture wrote
// with percents() go too and are not restored, so the test can insert its own global versions for the same keys and dates
// without a range overlap. The test then controls every scope that answers the key (towire-r1-s9-F1, towire-r2-s1-F1, T06).
// It sets no value of its own.
func (e *holidayEnv) withoutGlobalPercents() {
	e.t.Helper()
	keys := []string{KeyHolidayFullDayMinPercent.String(), KeyHolidayHalfDayMinPercent.String()}
	rows, err := e.pool.Query(context.Background(), `SELECT id, parameter_key, value::text, effective_from::text, effective_to::text, cancelled_at, created_at, updated_at
		FROM settings_parameter_versions WHERE parameter_key = ANY($1) AND scope_level = 'global' AND id NOT LIKE $2`, keys, e.prefix+"%")
	if err != nil {
		e.t.Fatal(err)
	}
	type saved struct {
		id, key, value, from string
		to                   *string
		cancelled            *time.Time
		created, updated     time.Time
	}
	var kept []saved
	for rows.Next() {
		var s saved
		if err := rows.Scan(&s.id, &s.key, &s.value, &s.from, &s.to, &s.cancelled, &s.created, &s.updated); err != nil {
			rows.Close()
			e.t.Fatal(err)
		}
		kept = append(kept, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		e.t.Fatalf("read the global percents: %v", err)
	}
	e.exec(`DELETE FROM settings_parameter_versions WHERE parameter_key = ANY($1) AND scope_level = 'global'`, keys)
	e.t.Cleanup(func() {
		// The global versions of the test come out first: a seed row must not overlap them.
		if _, err := e.pool.Exec(context.Background(), `DELETE FROM settings_parameter_versions WHERE parameter_key = ANY($1) AND scope_level = 'global' AND id LIKE $2`,
			keys, e.prefix+"%"); err != nil {
			e.t.Errorf("remove the global percents of the test: %v", err)
		}
		for _, s := range kept {
			_, err := e.pool.Exec(context.Background(), `INSERT INTO settings_parameter_versions (id, parameter_key, scope_level, value, effective_from, effective_to, cancelled_at, created_at, updated_at)
				VALUES ($1, $2, 'global', $3::jsonb, $4::date, $5::date, $6, $7, $8)`, s.id, s.key, s.value, s.from, s.to, s.cancelled, s.created, s.updated)
			if err != nil {
				e.t.Errorf("restore the global percent %s: %v", s.id, err)
			}
		}
	})
}

// holidayJobsAt returns the job service with a clock fixed at now and the business zone WIB. The target date of a run is the
// local date before now.
func (e *holidayEnv) holidayJobsAt(now time.Time) *jobService {
	e.t.Helper()
	return newJobService(JobConfig{
		Pool: e.pool, Now: func() time.Time { return now }, Settings: settings.NewReader(), Punches: e.punches, Roster: e.roster,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Zone: wib,
	})
}

// run is the run of 03:00 Jakarta time on the day after holidayDate. It proposes for holidayDate.
func (e *holidayEnv) run() HolidayResult {
	e.t.Helper()
	got, err := e.holidayJobsAt(jakartaTime("2027-03-14", "03:00")).proposeHoliday(context.Background(), time.Time{})
	if err != nil {
		e.t.Fatalf("propose holiday work: %v", err)
	}
	return got
}

// restOrder commits an ACTIVE rest-day COMP_LEAVE order of Reffy: created by Ragel, both steps approved, accepted by Reffy.
func (e *holidayEnv) restOrder(date, from, to string) store.OvertimeOrder {
	e.t.Helper()
	created := e.mustCreate(e.request(date, from, to, CompensationCompLeave))
	e.approve(e.dimasCaller(), created.Order.ID, 1)
	e.approve(e.sintaCaller(), created.Order.ID, 2)
	o := e.order(created.Order.ID)
	got, err := e.svc.AcceptOrder(e.ctx, e.reffy(), CommandInput{OrderID: o.ID, ExpectedVersion: o.RowVersion, Key: newKey()})
	if err != nil {
		e.t.Fatalf("accept: %v", err)
	}
	return got
}

// realize commits the realization of an order with the given proposed minutes (the job of T57 makes the same row).
func (e *holidayEnv) realize(o store.OvertimeOrder, minutes int32) store.OvertimeRealization {
	e.t.Helper()
	r, err := store.New(e.pool).InsertRealization(context.Background(), store.InsertRealizationParams{
		OrderID: o.ID, ProposedMinutes: minutes, WorkedIntervals: []byte(`[]`), Now: pgTime(orderNow),
	})
	if err != nil {
		e.t.Fatalf("insert realization: %v", err)
	}
	return r
}

// holidayRow is the stored record of Reffy on a date.
type holidayRow struct {
	ID        string
	Source    string
	Reference int
	Worked    int
	Units     int
	Revision  int
	Status    string
	Links     int
}

// record reads the record of Reffy on a date. ok is false when none exists.
func (e *holidayEnv) record(date string) (row holidayRow, ok bool) {
	e.t.Helper()
	err := e.pool.QueryRow(context.Background(),
		`SELECT h.id, h.source, h.reference_minutes, h.worked_minutes, h.proposed_units, h.proposal_revision, h.status,
		        (SELECT count(*) FROM overtime_holiday_work_orders l WHERE l.holiday_work_id = h.id)::int
		 FROM overtime_holiday_work h WHERE h.employee_id = $1 AND h.work_date = $2::date`, e.emp, date).
		Scan(&row.ID, &row.Source, &row.Reference, &row.Worked, &row.Units, &row.Revision, &row.Status, &row.Links)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, false
	}
	if err != nil {
		e.t.Fatalf("read holiday work: %v", err)
	}
	return row, true
}

func (e *holidayEnv) recordCount() int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM overtime_holiday_work WHERE employee_id = $1`, e.emp).Scan(&n); err != nil {
		e.t.Fatalf("count holiday work: %v", err)
	}
	return n
}

// rosterDay is the roster work day of Reffy on holidayDate with the planned window 09:00 to 17:00 Jakarta time.
func (e *holidayEnv) rosterDay() HolidayWorkDay {
	return HolidayWorkDay{EmployeeID: e.emp, Windows: []HolidayWindow{{Start: jakartaTime(holidayDate, "09:00"), End: jakartaTime(holidayDate, "17:00")}}}
}
