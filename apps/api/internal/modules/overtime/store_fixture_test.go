package overtime

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// Fixture of the store tests. Every test runs in one transaction on the real migrated tables and rolls it back, so no
// row stays (L021, L494). A statement that must fail runs behind a savepoint (probe), because a refused statement
// aborts the transaction.

var fixtureSeq int

func nextSeq() int {
	fixtureSeq++
	return fixtureSeq
}

// storeEnv holds one transaction and the parents of the overtime tables.
type storeEnv struct {
	t   *testing.T
	ctx context.Context
	tx  pgx.Tx
	q   *store.Queries

	companyA, companyB string
	// boss manages lead, lead manages empA and empB (company A). empC is in company B and reports to boss.
	boss, lead, empA, empB, empC string
	acc1, acc2                   string
	workflowVersion              string
}

func newStoreEnv(t *testing.T) *storeEnv {
	t.Helper()
	ctx := context.Background()
	tx, err := dbtest.Pool(t).Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.WithoutCancel(ctx)) })
	e := &storeEnv{t: t, ctx: ctx, tx: tx, q: store.New(tx)}
	n := nextSeq()

	e.companyA = e.str(`INSERT INTO companies (code, legal_name, updated_at) VALUES ($1::text, $1::text, now()) RETURNING id`, fmt.Sprintf("OSA%d", n))
	e.companyB = e.str(`INSERT INTO companies (code, legal_name, updated_at) VALUES ($1::text, $1::text, now()) RETURNING id`, fmt.Sprintf("OSB%d", n))

	division, position, role := fmt.Sprintf("osdiv%d", n), fmt.Sprintf("ospos%d", n), fmt.Sprintf("osrole%d", n)
	e.exec(`INSERT INTO divisions (id, name, slug, updated_at) VALUES ($1::text, $1::text, $1::text, now())`, division)
	e.exec(`INSERT INTO positions (id, name, slug, updated_at) VALUES ($1::text, $1::text, $1::text, now())`, position)
	e.exec(`INSERT INTO roles (id, slug, division_id, position_id, permissions, updated_at) VALUES ($1::text, $1::text, $2, $3, '{}', now())`, role, division, position)
	e.acc1, e.acc2 = fmt.Sprintf("osacc%da", n), fmt.Sprintf("osacc%db", n)
	for _, id := range []string{e.acc1, e.acc2} {
		e.exec(`INSERT INTO accounts (id, email, password, role_id, status, updated_at) VALUES ($1::text, $1::text || '@example.test', 'x', $2, 'ACTIVE', now())`, id, role)
	}

	process := fmt.Sprintf("overtime.t54_probe_%d", n)
	e.exec(`INSERT INTO workflow_processes (key, name, approver_permissions, updated_at) VALUES ($1, 'T54 probe', '{}', now())`, process)
	e.workflowVersion = e.str(`INSERT INTO workflow_versions (process_key, effective_from, updated_at) VALUES ($1, '2020-01-01', now()) RETURNING id`, process)

	e.exec(`INSERT INTO reference_list_kinds (kind) VALUES ('employee_type'), ('location_type') ON CONFLICT DO NOTHING`)
	locationType := e.item("location_type", fmt.Sprintf("OS_LT%d", n))
	employeeType := e.item("employee_type", fmt.Sprintf("OS_ET%d", n))
	assignmentType := e.str(`SELECT id FROM reference_list_items WHERE kind = 'assignment_type' AND code = 'PRIMARY'`)
	workArrangement := e.str(`SELECT id FROM reference_list_items WHERE kind = 'work_arrangement' AND code = 'FULL_WFO'`)
	locA := e.str(`INSERT INTO locations (company_id, code, name, location_type_id, time_zone, updated_at)
		VALUES ($1, $2, $2, $3, 'Asia/Jakarta', now()) RETURNING id`, e.companyA, fmt.Sprintf("OSLA%d", n), locationType)
	locB := e.str(`INSERT INTO locations (company_id, code, name, location_type_id, time_zone, updated_at)
		VALUES ($1, $2, $2, $3, 'Asia/Jakarta', now()) RETURNING id`, e.companyB, fmt.Sprintf("OSLB%d", n), locationType)

	employee := func(company, name string) string {
		k := nextSeq()
		return e.str(`INSERT INTO employees (employee_number, company_id, status, full_name, join_date, updated_at)
			VALUES ($1, $2, 'CANCELLED', $3, '2020-01-01', now()) RETURNING id`, fmt.Sprintf("OTS20261225%05d", k), company, name)
	}
	e.boss, e.lead = employee(e.companyA, "Boss Atasan"), employee(e.companyA, "Lead Atasan")
	e.empA, e.empB = employee(e.companyA, "Andi Anggota"), employee(e.companyA, "Budi Anggota")
	e.empC = employee(e.companyB, "Citra Cabang")
	place := func(employeeID, managerID, location string) {
		e.exec(`INSERT INTO employee_assignments (employee_id, assignment_type_id, division_id, position_id, location_id,
				employee_type_id, work_arrangement_id, manager_id, priority, period, decided_by_account_id, decided_by_name, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 1, daterange('2020-01-01', NULL), 'acc', 'HR Tester', now())`,
			employeeID, assignmentType, division, position, location, employeeType, workArrangement, nullable(managerID))
	}
	place(e.boss, "", locA)
	place(e.lead, e.boss, locA)
	place(e.empA, e.lead, locA)
	place(e.empB, e.lead, locA)
	place(e.empC, e.boss, locB)
	return e
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (e *storeEnv) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.tx.Exec(e.ctx, sql, args...); err != nil {
		e.t.Fatalf("exec: %v\n%s", err, sql)
	}
}

func (e *storeEnv) str(sql string, args ...any) string {
	e.t.Helper()
	var out string
	if err := e.tx.QueryRow(e.ctx, sql, args...).Scan(&out); err != nil {
		e.t.Fatalf("query: %v\n%s", err, sql)
	}
	return out
}

func (e *storeEnv) item(kind, code string) string {
	e.t.Helper()
	return e.str(`INSERT INTO reference_list_items (kind, code, name, active, updated_at) VALUES ($1, $2, $2, true, now())
		ON CONFLICT (kind, code) DO UPDATE SET active = true RETURNING id`, kind, code)
}

// probe runs fn behind a savepoint and returns its error. A refused statement rolls back to the savepoint only.
func (e *storeEnv) probe(fn func(q *store.Queries) error) error {
	e.t.Helper()
	sp, err := e.tx.Begin(e.ctx)
	if err != nil {
		e.t.Fatalf("savepoint: %v", err)
	}
	if err := fn(store.New(sp)); err != nil {
		_ = sp.Rollback(e.ctx)
		return err
	}
	if err := sp.Commit(e.ctx); err != nil {
		e.t.Fatalf("release savepoint: %v", err)
	}
	return nil
}

// ---- value helpers ----

func day(s string) pgtype.Date {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return pgtype.Date{Time: d, Valid: true}
}

func ts(s string) pgtype.Timestamptz {
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return pgtype.Timestamptz{Time: v, Valid: true}
}

func txt(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

// ---- row builders ----

// orderIn describes one order. Zero fields take the default of a PENDING workday order of empA on 2027-03-02 (Tuesday), 18:00 to 20:00 in Jakarta (11:00 to 13:00 UTC). A window is written in UTC, and its local date in the zone
// of the work location is the work date, as the service derives it (BR1, tobo-r1-s37-F2).
type orderIn struct {
	employee, date, start, end, dayType, compensation, key string
	creatorAccount                                         string
}

func (e *storeEnv) insertOrder(in orderIn) (store.OvertimeOrder, error) {
	e.t.Helper()
	if in.employee == "" {
		in.employee = e.empA
	}
	if in.date == "" {
		in.date = "2027-03-02"
	}
	if in.start == "" {
		in.start, in.end = in.date+"T11:00:00Z", in.date+"T13:00:00Z"
	}
	if in.dayType == "" {
		in.dayType = "WORKDAY"
	}
	if in.compensation == "" {
		in.compensation = "PAY"
	}
	if in.creatorAccount == "" {
		in.creatorAccount = e.acc1
	}
	k := nextSeq()
	if in.key == "" {
		in.key = fmt.Sprintf("key-%d", k)
	}
	company := e.companyA
	if in.employee == e.empC {
		company = e.companyB
	}
	var order store.OvertimeOrder
	err := e.probe(func(q *store.Queries) error {
		var err error
		order, err = q.InsertOrder(e.ctx, store.InsertOrderParams{
			Reference: fmt.Sprintf("LMB-%08X", k), EmployeeID: in.employee, CompanyID: company,
			CreatedByEmployeeID: e.lead, CreatedByAccountID: in.creatorAccount, WorkDate: day(in.date),
			WindowStart: ts(in.start), WindowEnd: ts(in.end), DayType: in.dayType, Compensation: in.compensation,
			Reason: "Pekerjaan mendesak akhir bulan", CurrentStepOrder: 1, WorkflowVersionID: e.workflowVersion,
			IdempotencyKey: in.key, RequestHash: "hash", Now: ts("2027-01-01T00:00:00Z"),
		})
		return err
	})
	return order, err
}

func (e *storeEnv) mustOrder(in orderIn) store.OvertimeOrder {
	e.t.Helper()
	order, err := e.insertOrder(in)
	if err != nil {
		e.t.Fatalf("insert order %+v: %v", in, err)
	}
	return order
}

// setStatus moves an order to a status that its CHECKs accept, with the timestamps of that status (fixture only).
func (e *storeEnv) setStatus(orderID, status string) {
	e.t.Helper()
	switch status {
	case "APPROVED":
		e.exec(`UPDATE overtime_orders SET status = 'APPROVED', current_step_order = NULL, decided_at = '2027-01-02T00:00:00Z' WHERE id = $1`, orderID)
	case "ACTIVE":
		e.exec(`UPDATE overtime_orders SET status = 'ACTIVE', current_step_order = NULL, decided_at = '2027-01-02T00:00:00Z',
			accepted_at = '2027-01-03T00:00:00Z', accepted_by_account_id = $2 WHERE id = $1`, orderID, e.acc2)
	default:
		e.t.Fatalf("setStatus: unsupported status %s", status)
	}
}

func (e *storeEnv) step(orderID string, order int32, kind string, approverEmployee, permission string, status string) store.OvertimeOrderStep {
	e.t.Helper()
	in := store.InsertOrderStepParams{
		OrderID: orderID, StepOrder: order, ApproverKind: kind, ApproverEmployeeID: txt(approverEmployee),
		PermissionKey: txt(permission), Status: status, Now: ts("2027-01-01T00:00:00Z"),
	}
	if status == "PENDING" {
		in.ActivatedAt, in.DueAt = ts("2027-01-01T00:00:00Z"), ts("2027-01-02T00:00:00Z")
	}
	row, err := e.q.InsertOrderStep(e.ctx, in)
	if err != nil {
		e.t.Fatalf("insert step: %v", err)
	}
	return row
}

func ids(rows []store.ListOrdersRow) []string {
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.ID)
	}
	return out
}
