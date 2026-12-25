package overtime

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// Fixture of the order service tests (plan T55). The service opens its own transaction, so these tests commit real rows on
// the clone database of the package and remove them in t.Cleanup (L494). Every id carries a per-test prefix.
//
// The people follow the acceptance fixture of the README: Dimas (boss) manages Ragel (lead), and Ragel manages Reffy
// (emp). Ragel creates the orders. The planner is a fake of the Planner port: a FIXED Monday to Friday schedule of
// 09:00 to 17:00 in Asia/Jakarta, with a weekend off. Everything else (placement, settings, workflow, locks, constraints)
// is real.

// orderNow is the clock of the tests: Monday 2027-03-01, before the week of the acceptance fixture (Monday 2027-03-08).
var orderNow = time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)

// fakePlanner answers a FIXED Monday to Friday shift of 09:00 to 17:00 Jakarta time. Dates in calendarOff are public
// holidays. Dates in noShift have no planned work and no calendar entry (a weekly rest day beyond the weekend).
type fakePlanner struct {
	mu          sync.Mutex
	calendarOff map[string]bool
	calls       [][2]time.Time
}

func (p *fakePlanner) PlannedWindows(_ context.Context, _ plannedwork.DBTX, _ string, from, to time.Time) ([]plannedwork.Day, error) {
	p.mu.Lock()
	p.calls = append(p.calls, [2]time.Time{from, to})
	p.mu.Unlock()
	var out []plannedwork.Day
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		day := plannedwork.Day{Date: d}
		switch {
		case p.calendarOff[d.Format(time.DateOnly)]:
			day.Status, day.CalendarEntryIDs = plannedwork.StatusDayOff, []string{"cal"}
		case d.Weekday() == time.Saturday || d.Weekday() == time.Sunday:
			day.Status = plannedwork.StatusDayOff
		default:
			day.Status = plannedwork.StatusPlanned
			day.Windows = []plannedwork.Window{{
				StartsAt: d.Add(2 * time.Hour), EndsAt: d.Add(10 * time.Hour), // 09:00 to 17:00 in UTC+7
			}}
		}
		out = append(out, day)
	}
	return out, nil
}

func (p *fakePlanner) lastCall() [2]time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls[len(p.calls)-1]
}

// fakeNotifier counts the notices of the create.
type fakeNotifier struct {
	mu     sync.Mutex
	events []OrderSubmittedEvent
}

func (n *fakeNotifier) OrderSubmitted(_ context.Context, _ pgx.Tx, e OrderSubmittedEvent) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.events = append(n.events, e)
	return nil
}

type orderEnv struct {
	t    *testing.T
	pool *pgxpool.Pool
	svc  *Service
	plan *fakePlanner
	note *fakeNotifier

	prefix            string
	company, company2 string
	boss, lead, emp   string // employees
	bossAcc, leadAcc  string // accounts
	leadEmail         string
	position          string // position of emp (target of the eligibility version)
	ctx               context.Context
}

// newOrderEnv seeds the people, the Settings values, and the two workflows of the company, and registers the cleanup.
func newOrderEnv(t *testing.T) *orderEnv {
	t.Helper()
	pool := dbtest.Pool(t)
	n := nextSeq()
	e := &orderEnv{t: t, pool: pool, plan: &fakePlanner{calendarOff: map[string]bool{}}, note: &fakeNotifier{}, prefix: fmt.Sprintf("ot55x%d-", n)}
	t.Cleanup(e.cleanup)

	e.company = e.str(`INSERT INTO companies (code, legal_name, updated_at) VALUES ($1::text, $1::text, now()) RETURNING id`, fmt.Sprintf("OT5A%d", n))
	e.company2 = e.str(`INSERT INTO companies (code, legal_name, updated_at) VALUES ($1::text, $1::text, now()) RETURNING id`, fmt.Sprintf("OT5B%d", n))
	division, role := e.prefix+"div", e.prefix+"role"
	e.position = e.prefix + "pos"
	e.exec(`INSERT INTO divisions (id, name, slug, updated_at) VALUES ($1::text, $1::text, $1::text, now())`, division)
	e.exec(`INSERT INTO positions (id, name, slug, updated_at) VALUES ($1::text, $1::text, $1::text, now())`, e.position)
	e.exec(`INSERT INTO roles (id, slug, division_id, position_id, permissions, updated_at) VALUES ($1::text, $1::text, $2, $3, '{}', now())`, role, division, e.position)
	e.bossAcc, e.leadAcc = e.prefix+"accb", e.prefix+"accl"
	e.leadEmail = e.leadAcc + "@example.test"
	for _, id := range []string{e.bossAcc, e.leadAcc} {
		e.exec(`INSERT INTO accounts (id, email, password, role_id, status, updated_at) VALUES ($1::text, $1::text || '@example.test', 'x', $2, 'ACTIVE', now())`, id, role)
	}

	e.exec(`INSERT INTO reference_list_kinds (kind) VALUES ('employee_type'), ('location_type') ON CONFLICT DO NOTHING`)
	locationType := e.str(`INSERT INTO reference_list_items (kind, code, name, active, updated_at) VALUES ('location_type', upper($1::text), $1::text, true, now()) RETURNING id`, e.prefix+"lt") // the code is upper case (code_format_check)
	employeeType := e.str(`INSERT INTO reference_list_items (kind, code, name, active, updated_at) VALUES ('employee_type', upper($1::text), $1::text, true, now()) RETURNING id`, e.prefix+"et")
	assignmentType := e.str(`SELECT id FROM reference_list_items WHERE kind = 'assignment_type' AND code = 'PRIMARY'`)
	workArrangement := e.str(`SELECT id FROM reference_list_items WHERE kind = 'work_arrangement' AND code = 'FULL_WFO'`)
	location := func(company, code string) string {
		return e.str(`INSERT INTO locations (company_id, code, name, location_type_id, time_zone, updated_at)
			VALUES ($1, upper($2::text), $2::text, $3, 'Asia/Jakarta', now()) RETURNING id`, company, code, locationType)
	}
	locA := location(e.company, e.prefix+"la")

	employee := func(label, account string) string {
		return e.str(`INSERT INTO employees (employee_number, company_id, account_id, status, full_name, join_date, updated_at)
			VALUES ($1, $2, $3, 'CANCELLED', $4, '2020-01-01', now()) RETURNING id`,
			fmt.Sprintf("OT5%s%d2026122500", label, n), e.company, nullable(account), "Karyawan "+label)
	}
	e.boss, e.lead, e.emp = employee("B", e.bossAcc), employee("L", e.leadAcc), employee("E", "")
	place := func(employeeID, managerID string) {
		e.exec(`INSERT INTO employee_assignments (employee_id, assignment_type_id, division_id, position_id, location_id,
				employee_type_id, work_arrangement_id, manager_id, priority, period, decided_by_account_id, decided_by_name, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 1, daterange('2020-01-01', NULL), 'acc', 'HR Tester', now())`,
			employeeID, assignmentType, division, e.position, locA, employeeType, workArrangement, nullable(managerID))
	}
	place(e.boss, "")
	place(e.lead, e.boss)
	place(e.emp, e.lead)

	e.setting(KeyEligible, "true")
	e.setting(KeyMaxMinutesPerDay, "240")
	e.setting(KeyMaxMinutesPerWeek, "1080")
	e.workflow(ProcessOrder, []wfStep{{1, "ATASAN", ""}})
	e.workflow(ProcessOrderRestDay, []wfStep{{1, "ATASAN", ""}, {2, "PERMISSION", "overtime:hr-step:approve"}})

	e.svc = NewService(ServiceConfig{
		Pool: pool, Now: func() time.Time { return orderNow }, Settings: settings.NewReader(), Planner: e.plan,
		Activity: activity.New(pool, nil), Notifier: e.note,
	})
	e.ctx = auth.WithUser(context.Background(), auth.User{ID: e.leadAcc, Email: e.leadEmail})
	return e
}

// ragel is the actor of the acceptance fixture: the creator, the Atasan of Reffy.
func (e *orderEnv) ragel() Actor {
	return Actor{AccountID: e.leadAcc, EmployeeID: e.lead, Scope: rbac.Scope{All: true}}
}

// dimas is the Atasan of Ragel: he has no Atasan himself.
func (e *orderEnv) dimas() Actor {
	return Actor{AccountID: e.bossAcc, EmployeeID: e.boss, Scope: rbac.Scope{All: true}}
}

// request builds a body for Reffy from local Jakarta clock times on a date: "2027-03-09", "18:00", "22:00". An end time
// that is not after the start belongs to the next date.
func (e *orderEnv) request(date, from, to, compensation string) orderRequest {
	start := jakartaTime(date, from)
	end := jakartaTime(date, to)
	if !end.After(start) {
		end = end.AddDate(0, 0, 1)
	}
	if compensation == "" {
		compensation = CompensationPay
	}
	return orderRequest{EmployeeID: e.emp, WindowStart: start, WindowEnd: end, Compensation: compensation, Reason: "Pekerjaan mendesak akhir bulan"}
}

func jakartaTime(date, clock string) time.Time {
	v, err := time.Parse("2006-01-02 15:04", date+" "+clock)
	if err != nil {
		panic(err)
	}
	return v.Add(-7 * time.Hour) // the zone of the fixture is UTC+7
}

var keySeq atomic.Uint64

// newKey returns a new idempotency key. The counter is atomic, so parallel goroutines never get the same key.
func newKey() string {
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", keySeq.Add(1))
}

// create runs CreateOrder as Ragel with a new key.
func (e *orderEnv) create(req orderRequest) (CreatedOrder, error) {
	e.t.Helper()
	return e.svc.CreateOrder(e.ctx, e.ragel(), newKey(), req)
}

func (e *orderEnv) mustCreate(req orderRequest) CreatedOrder {
	e.t.Helper()
	out, err := e.create(req)
	if err != nil {
		e.t.Fatalf("create %v..%v: %v", req.WindowStart, req.WindowEnd, err)
	}
	return out
}

// waitForLockWaiters waits until n sessions wait for the employee lock of Reffy (pg_locks, advisory lock, not granted). It
// fails the test when they do not show within the limit. A create that never takes the lock never shows as a waiter.
func (e *orderEnv) waitForLockWaiters(n int) {
	e.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		var waiting int
		if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM pg_locks
			WHERE locktype = 'advisory' AND NOT granted AND objsubid = 2
			AND classid::bigint = $1 AND objid::bigint = (hashtext($2::text)::bigint & 4294967295)`,
			int64(LockNamespaceEmployeeOrders), e.emp).Scan(&waiting); err != nil {
			e.t.Fatalf("read pg_locks: %v", err)
		}
		if waiting >= n {
			return
		}
		if time.Now().After(deadline) {
			e.t.Fatalf("%d session(s) wait for the employee lock, want %d: the create does not take the lock", waiting, n)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// orderCount counts the order rows of Reffy.
func (e *orderEnv) orderCount() int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM overtime_orders WHERE employee_id = $1`, e.emp).Scan(&n); err != nil {
		e.t.Fatalf("count orders: %v", err)
	}
	return n
}

// setting writes a company level version of a Settings key for the whole test (cleaned with the company). The parameter
// row is a fixture of this package: the Settings catalog of the real process declares it (plan T23).
func (e *orderEnv) setting(key settings.Key, value string) {
	e.t.Helper()
	e.exec(`INSERT INTO settings_parameters (key, owner_module, name, value_type, value_schema, scope_levels, updated_at)
		VALUES ($1, 'overtime', $1, 'text', '{}'::jsonb, ARRAY['global','company','position']::settings_scope_level[], now())
		ON CONFLICT (key) DO NOTHING`, key.String())
	e.exec(`INSERT INTO settings_parameter_versions (id, parameter_key, scope_level, company_id, value, effective_from, updated_at)
		VALUES ($1, $2, 'company', $3, $4::jsonb, '2020-01-01', now())`, e.prefix+"sv"+key.String(), key.String(), e.company, value)
}

// positionSetting writes a version of a Settings key for one position.
func (e *orderEnv) positionSetting(key settings.Key, value, position string) {
	e.t.Helper()
	e.exec(`INSERT INTO settings_parameter_versions (id, parameter_key, scope_level, position_id, value, effective_from, updated_at)
		VALUES ($1, $2, 'position', $3, $4::jsonb, '2020-01-01', now())`, e.prefix+"pv"+key.String(), key.String(), position, value)
}

type wfStep struct {
	order      int
	kind       string
	permission string
}

// workflow writes a version of a process for the company, effective from 2020.
func (e *orderEnv) workflow(process string, steps []wfStep) {
	e.t.Helper()
	e.exec(`INSERT INTO workflow_processes (key, name, approver_permissions, allows_atasan, updated_at) VALUES ($1::text, $1::text, '{}', true, now())
		ON CONFLICT (key) DO NOTHING`, process)
	version := e.str(`INSERT INTO workflow_versions (process_key, company_id, effective_from, updated_at) VALUES ($1, $2, '2020-01-01', now()) RETURNING id`, process, e.company)
	for _, s := range steps {
		e.exec(`INSERT INTO workflow_steps (version_id, step_order, approver_kind, approver_permission, escalation_permission, time_limit_hours)
			VALUES ($1, $2, $3, $4, 'company:access:all', 24)`, version, s.order, s.kind, nullable(s.permission))
	}
}

func (e *orderEnv) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("exec: %v\n%s", err, sql)
	}
}

func (e *orderEnv) str(sql string, args ...any) string {
	e.t.Helper()
	var out string
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&out); err != nil {
		e.t.Fatalf("query: %v\n%s", err, sql)
	}
	return out
}

// cleanup removes every row of the test, children first. The rows are real, so a failure is reported (L081, L494).
func (e *orderEnv) cleanup() {
	ctx := context.Background()
	companies := []string{e.company, e.company2}
	like := e.prefix + "%"
	statements := []struct {
		sql  string
		args []any
	}{
		{`DELETE FROM overtime_order_steps WHERE order_id IN (SELECT id FROM overtime_orders WHERE company_id = ANY($1))`, []any{companies}},
		{`DELETE FROM overtime_orders WHERE company_id = ANY($1)`, []any{companies}},
		{`DELETE FROM logging_activities WHERE email = $1`, []any{e.leadEmail}},
		{`DELETE FROM workflow_versions WHERE company_id = ANY($1)`, []any{companies}},
		{`DELETE FROM settings_parameter_versions WHERE company_id = ANY($1) OR position_id = $2`, []any{companies, e.position}},
		{`DELETE FROM employee_assignments WHERE employee_id IN (SELECT id FROM employees WHERE company_id = ANY($1))`, []any{companies}},
		{`DELETE FROM employees WHERE company_id = ANY($1)`, []any{companies}},
		{`DELETE FROM locations WHERE company_id = ANY($1)`, []any{companies}},
		{`DELETE FROM accounts WHERE id LIKE $1`, []any{like}},
		{`DELETE FROM roles WHERE id LIKE $1`, []any{like}},
		{`DELETE FROM positions WHERE id LIKE $1`, []any{like}},
		{`DELETE FROM divisions WHERE id LIKE $1`, []any{like}},
		{`DELETE FROM reference_list_items WHERE code LIKE upper($1::text)`, []any{like}},
		{`DELETE FROM companies WHERE id = ANY($1)`, []any{companies}},
	}
	for _, s := range statements {
		if _, err := e.pool.Exec(ctx, s.sql, s.args...); err != nil {
			e.t.Errorf("cleanup: %v\n%s", err, s.sql)
		}
	}
}
