package attendance_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/attendance"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

var _ plannedwork.AttendancePort = attendance.NewPort()

// countingDB counts the statements that reach the database, so a test proves "one query per batch".
type countingDB struct {
	inner plannedwork.DBTX
	n     atomic.Int32
}

func (c *countingDB) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	c.n.Add(1)
	return c.inner.Exec(ctx, sql, args...)
}

func (c *countingDB) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	c.n.Add(1)
	return c.inner.Query(ctx, sql, args...)
}

func (c *countingDB) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	c.n.Add(1)
	return c.inner.QueryRow(ctx, sql, args...)
}

func civilDay(t testing.TB, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.DateOnly, s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// insertRecord adds a record with no punch and no correction.
func (e *env) insertRecord(employeeID, workDate string) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `INSERT INTO attendance_records
		(employee_id, work_date, occurrence_no, location_id, work_mode, time_zone, planned_start_at, planned_end_at, updated_at)
		VALUES ($1, $2::date, 1, $3, 'WFO', 'Asia/Jakarta', ($2::date)::timestamptz, ($2::date)::timestamptz + interval '8 hours', now()) RETURNING id`,
		employeeID, workDate, e.location)
}

// insertCorrection adds an HR correction to the record.
func (e *env) insertCorrection(recordID string) {
	e.t.Helper()
	e.seq++
	mustExec(e.t, e.pool, `INSERT INTO attendance_corrections
		(record_id, target, value_after, reason, actor_account_id, source, idempotency_key, request_hash, row_version_before)
		VALUES ($1, 'IN', now(), 'Lupa absen masuk', 'acc', 'HR', $2::uuid, decode(repeat('cd', 32), 'hex'), 1)`,
		recordID, newKey(e.seq))
}

// AC32: the port lists only the pairs that have a punch or a correction, with one query for the whole batch.
func TestThePortAnswersWithOneQueryForTheBatch(t *testing.T) {
	e := newEnv(t)
	reffy, _ := e.employee(e.company)
	ragel, _ := e.employee(e.company)
	nina, _ := e.employee(e.company)
	idle, _ := e.employee(e.company)
	e.punchWithVersion(reffy, e.location, e.geofence(insideLat, insideLng, 100)) // work date 2026-12-23
	e.insertCorrection(e.insertRecord(nina, "2026-12-23"))
	e.insertRecord(idle, "2026-12-23")  // a record with no punch and no correction
	e.insertRecord(ragel, "2026-12-24") // attendance on another date only
	pairs := []plannedwork.EmployeeDate{
		{EmployeeID: reffy, Date: civilDay(t, "2026-12-23")}, {EmployeeID: ragel, Date: civilDay(t, "2026-12-23")},
		{EmployeeID: nina, Date: civilDay(t, "2026-12-23")}, {EmployeeID: idle, Date: civilDay(t, "2026-12-23")},
		{EmployeeID: reffy, Date: civilDay(t, "2026-12-24")},
	}
	db := &countingDB{inner: e.pool}
	got, err := attendance.NewPort().WithAttendance(context.Background(), db, pairs)
	if err != nil {
		t.Fatal(err)
	}
	if n := db.n.Load(); n != 1 {
		t.Fatalf("statements = %d, want 1 for the batch", n)
	}
	want := map[plannedwork.EmployeeDate]bool{pairs[0]: true, pairs[2]: true}
	if len(got) != len(want) {
		t.Fatalf("answer = %v, want %v", got, want)
	}
	for k := range want {
		if !got[k] {
			t.Fatalf("pair %v missing from %v", k, got)
		}
	}
}

func TestThePortAnswersNoneForAnEmptyBatch(t *testing.T) {
	e := newEnv(t)
	db := &countingDB{inner: e.pool}
	got, err := attendance.NewPort().WithAttendance(context.Background(), db, nil)
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
	if db.n.Load() != 0 {
		t.Fatalf("an empty batch must run no query")
	}
}

// advisoryState counts the advisory locks of the employee namespace on the employee, by mode and grant.
func advisoryState(t testing.TB, e *env, employeeID, mode string, granted bool) int {
	t.Helper()
	return queryInt(t, e.pool, `SELECT count(*)::int FROM pg_locks
		WHERE locktype = 'advisory' AND classid = 7311001::oid AND objid = hashtext($1)::oid
		AND database = (SELECT oid FROM pg_database WHERE datname = current_database()) AND mode = $2 AND granted = $3`,
		employeeID, mode, granted)
}

func waitUntil(t testing.TB, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timeout: %s", what)
}

// AC85, first held-lock test: a transaction holds the exclusive lock of [B, A]; a Clock In of A waits until it commits.
func TestAClockInWaitsForAnExclusiveHolderOfTheEmployee(t *testing.T) {
	e := newEnv(t)
	w := e.office()
	other, _ := e.employee(e.company)
	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := plannedwork.LockEmployeesExclusive(ctx, tx, []string{other, w.emp}); err != nil {
		t.Fatal(err)
	}
	done := make(chan string, 1)
	go func() {
		rec := e.clockIn(withNote(e.newPunch(w)))
		done <- fmt.Sprintf("%d %s", rec.Code, rec.Body.String())
	}()
	waitUntil(t, "the Clock In waits on the shared lock", func() bool { return advisoryState(t, e, w.emp, "ShareLock", false) == 1 })
	select {
	case answer := <-done:
		t.Fatalf("the Clock In finished (%s) while the exclusive lock was held", answer)
	case <-time.After(200 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case answer := <-done:
		if !strings.HasPrefix(answer, "201 ") {
			t.Fatalf("Clock In answer = %s, want 201", answer)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the Clock In did not finish after the commit")
	}
}

// AC85, second held-lock test: a real Clock In holds the shared lock (it waits on an uncommitted record of the same
// key, after step 1); a save of [B, A] waits for it and runs after it.
func TestASaveWaitsForAClockInThatHoldsTheSharedLock(t *testing.T) {
	e := newEnv(t)
	w := e.office()
	other, _ := e.employee(e.company)
	ctx := context.Background()
	blocker, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = blocker.Rollback(ctx) }()
	// An uncommitted record with the key of the Clock In holds its insert after the shared lock was taken.
	if _, err := blocker.Exec(ctx, `INSERT INTO attendance_records
		(employee_id, work_date, occurrence_no, location_id, work_mode, time_zone, planned_start_at, planned_end_at, updated_at)
		VALUES ($1, '2027-01-05', 1, $2, 'WFO', 'Asia/Jakarta', '2027-01-05T02:00:00Z', '2027-01-05T10:30:00Z', now())`, w.emp, e.location); err != nil {
		t.Fatal(err)
	}
	in := make(chan string, 1)
	go func() {
		rec := e.clockIn(withNote(e.newPunch(w)))
		in <- fmt.Sprintf("%d %s", rec.Code, rec.Body.String())
	}()
	waitUntil(t, "the Clock In holds the shared lock", func() bool { return advisoryState(t, e, w.emp, "ShareLock", true) == 1 })

	saved := make(chan error, 1)
	go func() {
		tx, err := e.pool.Begin(ctx)
		if err != nil {
			saved <- err
			return
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if err := plannedwork.LockEmployeesExclusive(ctx, tx, []string{other, w.emp}); err != nil {
			saved <- err
			return
		}
		saved <- tx.Commit(ctx)
	}()
	waitUntil(t, "the save waits on the exclusive lock", func() bool { return advisoryState(t, e, w.emp, "ExclusiveLock", false) == 1 })
	select {
	case err := <-saved:
		t.Fatalf("the save finished (%v) while the Clock In held the shared lock", err)
	case <-time.After(200 * time.Millisecond):
	}
	if err := blocker.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if answer := <-in; !strings.HasPrefix(answer, "201 ") {
		t.Fatalf("Clock In answer = %s, want 201", answer)
	}
	if err := <-saved; err != nil {
		t.Fatalf("save: %v", err)
	}
}

// AC85: two savers that name the same two employees in opposite order both finish.
func TestTwoSavesWithTheIdsInOppositeOrderFinish(t *testing.T) {
	e := newEnv(t)
	a, _ := e.employee(e.company)
	b, _ := e.employee(e.company)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	errs := make(chan error, 40)
	for i := range 20 {
		ids := []string{a, b}
		if i%2 == 1 {
			ids = []string{b, a}
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			tx, err := e.pool.Begin(ctx)
			if err != nil {
				errs <- err
				return
			}
			defer func() { _ = tx.Rollback(ctx) }()
			if err := plannedwork.LockEmployeesExclusive(ctx, tx, ids); err != nil {
				errs <- err
				return
			}
			time.Sleep(5 * time.Millisecond)
			errs <- tx.Commit(ctx)
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("a save failed or deadlocked: %v", err)
		}
	}
}

// AC33 and AC85: 50 runs, two employees. Per run, one save locks [B, A] and calls the port for both, and two Clock In
// writers take the shared lock and add a record. Every run ends (no deadlock), and per employee either the save saw the
// attendance, or it passed and the record came after it.
func TestParallelSaveAndClockInGiveOneWinnerPerPair(t *testing.T) {
	e := newEnv(t)
	a, _ := e.employee(e.company)
	b, _ := e.employee(e.company)
	port := attendance.NewPort()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	base := civilDay(t, "2027-03-01")
	var saveWins, clockInWins int
	for i := range 50 {
		date := base.AddDate(0, 0, i)
		type result struct {
			seen    map[string]bool
			savedAt time.Time
		}
		var res result
		var wg sync.WaitGroup
		errs := make(chan error, 3)
		wg.Add(3)
		go func() {
			defer wg.Done()
			tx, err := e.pool.Begin(ctx)
			if err != nil {
				errs <- err
				return
			}
			defer func() { _ = tx.Rollback(ctx) }()
			if err := plannedwork.LockEmployeesExclusive(ctx, tx, []string{b, a}); err != nil {
				errs <- err
				return
			}
			got, err := port.WithAttendance(ctx, tx, []plannedwork.EmployeeDate{{EmployeeID: a, Date: date}, {EmployeeID: b, Date: date}})
			if err != nil {
				errs <- err
				return
			}
			res.seen = map[string]bool{a: got[plannedwork.EmployeeDate{EmployeeID: a, Date: date}], b: got[plannedwork.EmployeeDate{EmployeeID: b, Date: date}]}
			if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&res.savedAt); err != nil {
				errs <- err
				return
			}
			errs <- tx.Commit(ctx)
		}()
		for _, emp := range []string{a, b} {
			go func() {
				defer wg.Done()
				tx, err := e.pool.Begin(ctx)
				if err != nil {
					errs <- err
					return
				}
				defer func() { _ = tx.Rollback(ctx) }()
				if err := plannedwork.LockEmployeeShared(ctx, tx, emp); err != nil {
					errs <- err
					return
				}
				// The record and its Clock In punch, as one Clock In writes them. created_at is read after the lock.
				_, err = tx.Exec(ctx, `WITH r AS (
						INSERT INTO attendance_records
						(employee_id, work_date, occurrence_no, location_id, work_mode, time_zone, planned_start_at, planned_end_at, created_at, updated_at)
						VALUES ($1, $2::date, 1, $3, 'WFO', 'Asia/Jakarta', ($2::date)::timestamptz, ($2::date)::timestamptz + interval '8 hours', clock_timestamp(), now())
						RETURNING id)
					INSERT INTO attendance_punches (record_id, employee_id, kind, server_at, idempotency_key, request_hash)
					SELECT id, $1, 'CLOCK_IN', now(), gen_random_uuid(), decode(repeat('ab', 32), 'hex') FROM r`,
					emp, date.Format(time.DateOnly), e.location)
				if err != nil {
					errs <- err
					return
				}
				errs <- tx.Commit(ctx)
			}()
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				t.Fatalf("run %d: %v", i, err)
			}
		}
		for _, emp := range []string{a, b} {
			var createdAt time.Time
			if err := e.pool.QueryRow(ctx, `SELECT created_at FROM attendance_records WHERE employee_id = $1 AND work_date = $2::date`, emp, date.Format(time.DateOnly)).Scan(&createdAt); err != nil {
				t.Fatalf("run %d: %v", i, err)
			}
			switch {
			case res.seen[emp]:
				// created_at is rounded to the millisecond, so both comparisons allow that one millisecond.
				if createdAt.After(res.savedAt.Add(time.Millisecond)) {
					t.Fatalf("run %d: the save saw attendance that was created after it", i)
				}
				clockInWins++
			default:
				if createdAt.Before(res.savedAt.Add(-time.Millisecond)) {
					t.Fatalf("run %d: the save passed although the record was created before it (%s < %s)", i, createdAt, res.savedAt)
				}
				saveWins++
			}
		}
	}
	t.Logf("save wins %d, Clock In wins %d", saveWins, clockInWins)
}
