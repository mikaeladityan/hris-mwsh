package permohonan

// DB tests of the permohonan store (plan T43, CI probe C5). They run on the real test database clone (dbtest).
// The fixtures use the kinds DAY_CHANGE, ATTENDANCE, and CANCELLATION, because a TIME_OFF detail needs a leave
// type of the leave module. The claims and the steps do not depend on a detail row.

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// testProcess must match workflow_processes_key_format_check: lower case words joined by at least one dot.
const testProcess = "permohonan.store_test"

// fixtureLeaveTypes are the leave type ids that the DB tests file requests for.
var fixtureLeaveTypes = []string{typeAnnual, typeSick, typeHaid, typeLong}

type fixture struct {
	pool     *pgxpool.Pool
	q        *store.Queries
	company  string
	version  string
	account  string
	emp1     string
	emp2     string
	sequence int
}

func execSQL(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("fixture: %v", err)
	}
}

// newFixture empties the tables that it fills and seeds one company, one workflow version, one account, and two
// employees. TRUNCATE goes through dbtest.TruncateCascade: it reaches employees and accounts (the leave ledger).
func newFixture(t *testing.T) *fixture {
	t.Helper()
	pool := dbtest.Pool(t)
	clean := func() {
		dbtest.ResetAccessData(t, pool)
		dbtest.TruncateCascade(t, pool, `TRUNCATE employees, companies CASCADE`)
		// The activity lines of an earlier test must not count in the next one (BR22 counts the lines of a read). Only the
		// lines of the accounts of this fixture go: their emails are acc-<name>@example.test (tobp2-r2-r2-s13-F2).
		execSQL(t, pool, `DELETE FROM logging_activities WHERE email LIKE 'acc-%@example.test'`)
		execSQL(t, pool, `DELETE FROM workflow_versions WHERE process_key = $1`, testProcess)
		execSQL(t, pool, `DELETE FROM workflow_processes WHERE key = $1`, testProcess)
		execSQL(t, pool, `DELETE FROM reference_list_items WHERE kind = 'leave_type' AND id = ANY($1)`, fixtureLeaveTypes)
	}
	clean()
	t.Cleanup(clean)

	// permohonan_time_off.leave_type_id is a foreign key to the reference list: the types of the tests must exist.
	execSQL(t, pool, `INSERT INTO reference_list_kinds (kind) VALUES ('leave_type') ON CONFLICT DO NOTHING`)
	for i, id := range fixtureLeaveTypes {
		execSQL(t, pool, `INSERT INTO reference_list_items (id, kind, code, name, updated_at) VALUES ($1, 'leave_type', $2, $1::text, now())`, id, "FXT"+strconv.Itoa(i))
		execSQL(t, pool, `INSERT INTO leave_types (item_id, deducts, paid, document_rule, count_basis, allows_half_day, excuses_attendance, updated_at)
			VALUES ($1, 'NONE', true, 'NEVER', 'WORK_DAYS', true, false, now())`, id)
	}

	execSQL(t, pool, `INSERT INTO companies (id, code, legal_name, updated_at) VALUES ('co1', 'CO1', 'Company One', now())`)
	execSQL(t, pool, `INSERT INTO workflow_processes (key, name, approver_permissions, updated_at) VALUES ($1, 'Test', '{a:b}', now())`, testProcess)
	execSQL(t, pool, `INSERT INTO workflow_versions (id, process_key, company_id, effective_from, updated_at) VALUES ('wf1', $1, 'co1', '2026-01-01', now())`, testProcess)
	dbtest.SeedBase(t, pool, nil)
	for i, id := range []string{"emp1", "emp2"} {
		// An ACTIVE employee needs an account (employees_account_required_check of 00006).
		dbtest.SeedAccount(t, pool, "acc-"+id, "ACTIVE", "role")
		execSQL(t, pool, `INSERT INTO employees (id, employee_number, company_id, account_id, status, full_name, join_date, updated_at)
			VALUES ($1, $2, 'co1', $3, 'ACTIVE', 'Employee', '2026-01-01', now())`, id, "PMH20260101"+strconv.Itoa(1000+i), "acc-"+id)
	}
	return &fixture{pool: pool, q: store.New(pool), company: "co1", version: "wf1", account: "acc", emp1: "emp1", emp2: "emp2"}
}

// seedRoleOf inserts a role of its own position in the base division. The table roles holds one role for each
// pair of division and position (roles_division_id_position_id_key), and SeedBase already took ("div", "pos").
func seedRoleOf(t *testing.T, pool *pgxpool.Pool, id string, perms []string) {
	t.Helper()
	rank := 10
	dbtest.SeedPosition(t, pool, "pos-"+id, &rank, false)
	dbtest.SeedRole(t, pool, id, "div", "pos-"+id, perms)
}

func txt(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

func date(y int, m time.Month, d int) pgtype.Date {
	return pgtype.Date{Time: time.Date(y, m, d, 0, 0, 0, 0, time.UTC), Valid: true}
}

// request inserts one PENDING header with a fresh reference and create key.
func (f *fixture) request(t *testing.T, q *store.Queries, employee string, kind store.PermohonanKind, cancels string) store.PermohonanRequest {
	t.Helper()
	f.sequence++
	ref, err := randomReference()
	if err != nil {
		t.Fatal(err)
	}
	row, err := insertRequest(context.Background(), q, store.InsertRequestParams{
		EmployeeID:         employee,
		CompanyID:          f.company,
		Kind:               kind,
		CurrentStepOrder:   pgtype.Int4{Int32: 1, Valid: true},
		WorkflowVersionID:  f.version,
		SubmitDate:         date(2026, 12, 25),
		CancelsRequestID:   txt(cancels),
		CreatedByAccountID: f.account,
		IdempotencyKey:     "key-" + strconv.Itoa(f.sequence),
		RequestHash:        "hash",
	}, func() (string, error) { return ref, nil })
	if err != nil {
		t.Fatalf("insert request: %v", err)
	}
	return row
}

func (f *fixture) claim(t *testing.T, q *store.Queries, req store.PermohonanRequest, day int, part store.PermohonanDayPart) (store.PermohonanDayClaim, error) {
	t.Helper()
	slot, err := daySlot(part)
	if err != nil {
		t.Fatal(err)
	}
	return q.InsertDayClaim(context.Background(), store.InsertDayClaimParams{
		RequestID: req.ID, EmployeeID: req.EmployeeID, WorkDate: date(2026, 12, day), Slot: slot,
	})
}

func TestPermohonanStoreInsertRequestSetsDefaults(t *testing.T) {
	f := newFixture(t)
	row := f.request(t, f.q, f.emp1, store.PermohonanKindDAYCHANGE, "")
	if row.Status != store.PermohonanStatusPENDING || !row.SubmittedAt.Valid || row.ID == "" {
		t.Fatalf("row %+v, want PENDING with an id and a submit time", row)
	}
	got, err := f.q.GetRequestByCreateKey(context.Background(), store.GetRequestByCreateKeyParams{
		CreatedByAccountID: f.account, IdempotencyKey: row.IdempotencyKey,
	})
	if err != nil || got.ID != row.ID {
		t.Fatalf("replay lookup %+v, %v, want the same request", got, err)
	}
}

func TestPermohonanStoreReferenceCollisionRetries(t *testing.T) {
	f := newFixture(t)
	first := f.request(t, f.q, f.emp1, store.PermohonanKindDAYCHANGE, "")
	calls := 0
	gen := func() (string, error) {
		calls++
		if calls == 1 {
			return first.Reference, nil // taken: the insert returns no row and the helper retries
		}
		return randomReference()
	}
	// The submit runs in one transaction. A retry that followed a failed statement would meet SQLSTATE 25P02 (the
	// transaction is aborted), so the collision must not abort it: ON CONFLICT DO NOTHING returns no row (tobp2-r1 s43).
	var second store.PermohonanRequest
	err := db.InTx(context.Background(), f.pool, func(tx pgx.Tx) error {
		var err error
		second, err = insertRequest(context.Background(), store.New(tx), store.InsertRequestParams{
			EmployeeID: f.emp2, CompanyID: f.company, Kind: store.PermohonanKindDAYCHANGE, WorkflowVersionID: f.version,
			SubmitDate: date(2026, 12, 25), CreatedByAccountID: f.account, IdempotencyKey: "other", RequestHash: "hash",
		}, gen)
		return err
	})
	if err != nil || calls != 2 || second.Reference == first.Reference {
		t.Fatalf("calls %d, reference %q, error %v, want one retry, a new reference, and a commit", calls, second.Reference, err)
	}
	got, err := f.q.GetRequest(context.Background(), second.ID)
	if err != nil || got.Reference != second.Reference {
		t.Fatalf("read of the committed request through the pool: %+v, %v", got, err)
	}
}

func TestPermohonanStoreCreateKeyUnique(t *testing.T) {
	f := newFixture(t)
	first := f.request(t, f.q, f.emp1, store.PermohonanKindDAYCHANGE, "")
	ref, _ := randomReference()
	_, err := insertRequest(context.Background(), f.q, store.InsertRequestParams{
		EmployeeID: f.emp1, CompanyID: f.company, Kind: store.PermohonanKindDAYCHANGE, WorkflowVersionID: f.version,
		SubmitDate: date(2026, 12, 25), CreatedByAccountID: f.account, IdempotencyKey: first.IdempotencyKey, RequestHash: "hash",
	}, func() (string, error) { return ref, nil })
	if !isUniqueViolation(err, constraintCreateKey) {
		t.Fatalf("error %v, want a unique violation of the create key", err)
	}
}

// The composite FK of the claims and of the attendance detail: the employee equals the employee of the header (D13).
func TestPermohonanStoreCompositeFKEmployee(t *testing.T) {
	f := newFixture(t)
	req := f.request(t, f.q, f.emp1, store.PermohonanKindDAYCHANGE, "")
	slot, _ := daySlot(store.PermohonanDayPartFULL)
	_, err := f.q.InsertDayClaim(context.Background(), store.InsertDayClaimParams{
		RequestID: req.ID, EmployeeID: f.emp2, WorkDate: date(2026, 12, 28), Slot: slot,
	})
	if code, name, ok := pgConstraint(err); !ok || code != pgForeignKeyViolation || name != "permohonan_day_claims_request_employee_fkey" {
		t.Fatalf("claim of another employee: %v, want the composite FK violation", err)
	}
	_, err = f.q.InsertAttendance(context.Background(), store.InsertAttendanceParams{
		RequestID: req.ID, EmployeeID: f.emp2, WorkDate: date(2026, 12, 28), OccurrenceNo: 1,
		AttendanceKind: store.AttendanceRequestKindFORGOTCLOCKIN,
	})
	if code, name, ok := pgConstraint(err); !ok || code != pgForeignKeyViolation || name != "permohonan_attendance_request_employee_fkey" {
		t.Fatalf("attendance detail of another employee: %v, want the composite FK violation", err)
	}
}

// BR15: two live claims never overlap; a morning and an afternoon half day pass; a released claim frees the slot.
func TestPermohonanStoreClaimsOverlap(t *testing.T) {
	f := newFixture(t)
	a := f.request(t, f.q, f.emp1, store.PermohonanKindDAYCHANGE, "")
	b := f.request(t, f.q, f.emp1, store.PermohonanKindDAYCHANGE, "")
	if _, err := f.claim(t, f.q, a, 28, store.PermohonanDayPartMORNING); err != nil {
		t.Fatal(err)
	}
	if _, err := f.claim(t, f.q, b, 28, store.PermohonanDayPartAFTERNOON); err != nil {
		t.Fatalf("morning plus afternoon must pass: %v", err)
	}
	if _, err := f.claim(t, f.q, b, 28, store.PermohonanDayPartMORNING); !isDayOverlap(err) {
		t.Fatalf("two mornings: %v, want the overlap violation", err)
	}
	released, err := f.q.ReleaseDayClaims(context.Background(), a.ID)
	if err != nil || len(released) != 1 {
		t.Fatalf("release: %v, %d rows", err, len(released))
	}
	again, err := f.q.ReleaseDayClaims(context.Background(), a.ID)
	if err != nil || len(again) != 0 {
		t.Fatalf("second release: %v, %d rows, want 0", err, len(again))
	}
	// The released morning is free again, and the live afternoon of the other request still holds its half day. An
	// overlap constraint that kept the released claim would refuse the morning (tobp2-r1 s43).
	c := f.request(t, f.q, f.emp1, store.PermohonanKindDAYCHANGE, "")
	if _, err := f.claim(t, f.q, c, 28, store.PermohonanDayPartMORNING); err != nil {
		t.Fatalf("the morning after its release: %v", err)
	}
	d := f.request(t, f.q, f.emp1, store.PermohonanKindDAYCHANGE, "")
	if _, err := f.claim(t, f.q, d, 28, store.PermohonanDayPartAFTERNOON); !isDayOverlap(err) {
		t.Fatalf("the afternoon that request b still holds: %v, want the overlap violation", err)
	}
}

// assertRowLocked proves that another session cannot lock the row: FOR UPDATE NOWAIT fails with 55P03 (lock_not_available)
// at once. A query that lost its FOR UPDATE would return the row. The query is fixed text per table (D05).
func assertRowLocked(t *testing.T, pool *pgxpool.Pool, query, id string) {
	t.Helper()
	var got string
	err := pool.QueryRow(context.Background(), query, id).Scan(&got)
	if code, _, ok := pgConstraint(err); !ok || code != "55P03" {
		t.Fatalf("second session on %s: %v, want SQLSTATE 55P03 (the row is locked)", id, err)
	}
}

const (
	lockProbeRequest = `SELECT id FROM permohonan_requests WHERE id = $1 FOR UPDATE NOWAIT`
	lockProbeClaim   = `SELECT id FROM permohonan_day_claims WHERE id = $1 FOR UPDATE NOWAIT`
)

// The claim key (id, request_id) and the cancellation days: a claim of another request, or a target that the
// header does not cancel, is refused by the database.
func TestPermohonanStoreClaimsUniqueIDRequestAndCancellationDays(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	target := f.request(t, f.q, f.emp1, store.PermohonanKindDAYCHANGE, "")
	other := f.request(t, f.q, f.emp1, store.PermohonanKindDAYCHANGE, "")
	claim, err := f.claim(t, f.q, target, 29, store.PermohonanDayPartFULL)
	if err != nil {
		t.Fatal(err)
	}
	otherClaim, err := f.claim(t, f.q, other, 30, store.PermohonanDayPartFULL)
	if err != nil {
		t.Fatal(err)
	}
	cancel := f.request(t, f.q, f.emp1, store.PermohonanKindCANCELLATION, target.ID)

	if _, err := f.q.InsertCancellationDay(ctx, store.InsertCancellationDayParams{RequestID: cancel.ID, ClaimID: claim.ID, TargetRequestID: target.ID}); err != nil {
		t.Fatalf("the claim of the target: %v", err)
	}
	_, err = f.q.InsertCancellationDay(ctx, store.InsertCancellationDayParams{RequestID: cancel.ID, ClaimID: otherClaim.ID, TargetRequestID: target.ID})
	if code, name, ok := pgConstraint(err); !ok || code != pgForeignKeyViolation || name != "permohonan_cancellation_days_claim_fkey" {
		t.Fatalf("a claim of another request: %v, want the claim FK violation", err)
	}
	_, err = f.q.InsertCancellationDay(ctx, store.InsertCancellationDayParams{RequestID: cancel.ID, ClaimID: otherClaim.ID, TargetRequestID: other.ID})
	if code, name, ok := pgConstraint(err); !ok || code != pgForeignKeyViolation || name != "permohonan_cancellation_days_cancels_fkey" {
		t.Fatalf("a target that the header does not cancel: %v, want the cancels FK violation", err)
	}
	days, err := f.q.ListCancellationDays(ctx, cancel.ID)
	if err != nil || len(days) != 1 {
		t.Fatalf("list: %v, %d rows, want 1", err, len(days))
	}
}

// BR24: LockPendingRequest matches only a PENDING header and holds the row lock until the transaction ends.
func TestPermohonanStoreLockPendingRequest(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	req := f.request(t, f.q, f.emp1, store.PermohonanKindDAYCHANGE, "")

	tx, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := store.New(tx).LockPendingRequest(ctx, req.ID); err != nil {
		t.Fatalf("lock of a PENDING request: %v", err)
	}
	// A second session waits for the lock: the call ends by the deadline, not by a missing row. A query with SKIP LOCKED
	// would return pgx.ErrNoRows at once and look like "not pending" (tobp2-r1 s43). The connection comes first, so the
	// deadline covers the wait on the lock only.
	second, err := f.pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	waitCtx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	_, err = store.New(second).LockPendingRequest(waitCtx, req.ID)
	second.Release()
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("the second lock: %v, want context.DeadlineExceeded (a wait on the first lock)", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	// After the commit the same request is locked at once by another session.
	got, err := f.q.LockPendingRequest(ctx, req.ID)
	if err != nil || got.ID != req.ID {
		t.Fatalf("lock after the commit: %v, %+v, want the same request", err, got)
	}

	done, err := f.q.FinishRequest(ctx, store.FinishRequestParams{ID: req.ID, Status: store.PermohonanStatusREJECTED})
	if err != nil || done.Status != store.PermohonanStatusREJECTED || !done.DecidedAt.Valid || done.CurrentStepOrder.Valid {
		t.Fatalf("finish: %v %+v", err, done)
	}
	if _, err := f.q.LockPendingRequest(ctx, req.ID); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("lock of a REJECTED request: %v, want no rows", err)
	}
	if _, err := f.q.FinishRequest(ctx, store.FinishRequestParams{ID: req.ID, Status: store.PermohonanStatusCANCELLED}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("second finish: %v, want no rows (only a PENDING request moves)", err)
	}
}

// Lock order of a cancellation: the cancellation header, the target header (APPROVED only), then the chosen claims by id.
func TestPermohonanStoreLockApprovedTarget(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	target := f.request(t, f.q, f.emp1, store.PermohonanKindDAYCHANGE, "")
	c1, err := f.claim(t, f.q, target, 29, store.PermohonanDayPartFULL)
	if err != nil {
		t.Fatal(err)
	}
	c2, err := f.claim(t, f.q, target, 30, store.PermohonanDayPartFULL)
	if err != nil {
		t.Fatal(err)
	}
	cancel := f.request(t, f.q, f.emp1, store.PermohonanKindCANCELLATION, target.ID)
	for _, c := range []store.PermohonanDayClaim{c1, c2} {
		if _, err := f.q.InsertCancellationDay(ctx, store.InsertCancellationDayParams{RequestID: cancel.ID, ClaimID: c.ID, TargetRequestID: target.ID}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.q.LockApprovedTarget(ctx, target.ID); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("lock of a PENDING target: %v, want no rows (409)", err)
	}
	if _, err := f.q.FinishRequest(ctx, store.FinishRequestParams{ID: target.ID, Status: store.PermohonanStatusAPPROVED}); err != nil {
		t.Fatal(err)
	}

	err = db.InTx(ctx, f.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if _, err := q.LockPendingRequest(ctx, cancel.ID); err != nil {
			return err
		}
		locked, err := q.LockApprovedTarget(ctx, target.ID)
		if err != nil || locked.Status != store.PermohonanStatusAPPROVED {
			return errors.Join(errors.New("target lock"), err)
		}
		claims, err := q.LockCancellationClaims(ctx, cancel.ID)
		if err != nil || len(claims) != 2 || claims[0].ID > claims[1].ID {
			return errors.Join(errors.New("claims are not two rows ordered by id"), err)
		}
		// Each query holds its lock: a second session is refused at once on the cancellation header, the target, and
		// both claims (tobp2-r1 s43).
		assertRowLocked(t, f.pool, lockProbeRequest, cancel.ID)
		assertRowLocked(t, f.pool, lockProbeRequest, target.ID)
		assertRowLocked(t, f.pool, lockProbeClaim, claims[0].ID)
		assertRowLocked(t, f.pool, lockProbeClaim, claims[1].ID)
		released, err := q.ReleaseDayClaimsByID(ctx, []string{claims[0].ID, claims[1].ID})
		if err != nil || len(released) != 2 {
			return errors.Join(errors.New("release by id"), err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// BR6: the decision is one conditional update. A stale step order or a step that is not current matches no row.
func TestPermohonanStoreDecideCurrentStepStale(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	req := f.request(t, f.q, f.emp1, store.PermohonanKindDAYCHANGE, "")
	for order, perm := range map[int32]string{1: "", 2: "permohonan:hr-step:approve"} {
		kind := store.PermohonanApproverKindKEY
		approver := txt(perm)
		resolved := pgtype.Text{}
		if perm == "" {
			kind = store.PermohonanApproverKindATASAN
			resolved = txt(f.emp2)
		}
		if _, err := f.q.InsertStep(ctx, store.InsertStepParams{
			RequestID: req.ID, StepOrder: order, ApproverKind: kind, ApproverPermission: approver,
			ResolvedApproverEmployeeID: resolved, Status: store.PermohonanStepStatusWAITING,
		}); err != nil {
			t.Fatalf("step %d: %v", order, err)
		}
	}
	decide := func(order int32) error {
		_, err := f.q.DecideCurrentStep(ctx, store.DecideCurrentStepParams{
			RequestID: req.ID, StepOrder: pgtype.Int4{Int32: order, Valid: true}, Status: store.PermohonanStepStatusAPPROVED,
			DecidedByAccountID: txt(f.account),
		})
		return err
	}
	if err := decide(2); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("decision on step 2 while step 1 is current: %v, want no rows", err)
	}
	if err := decide(1); err != nil {
		t.Fatalf("decision on the current step: %v", err)
	}
	if err := decide(1); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("second decision on step 1: %v, want no rows", err)
	}
	if _, err := f.q.SetCurrentStepOrder(ctx, store.SetCurrentStepOrderParams{ID: req.ID, CurrentStepOrder: pgtype.Int4{Int32: 2, Valid: true}}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.q.ActivateStep(ctx, store.ActivateStepParams{RequestID: req.ID, StepOrder: 2, Moment: pgtype.Timestamptz{Time: time.Now(), Valid: true}, DueAt: pgtype.Timestamptz{Time: time.Now().Add(time.Hour), Valid: true}}); err != nil {
		t.Fatalf("activate: %v", err)
	}
	if err := decide(2); err != nil {
		t.Fatalf("decision on step 2 after it became current: %v", err)
	}
}

// The attendance detail closes in the same statement as the status, so the one-open index frees the slot (BR10).
func TestPermohonanStoreFinishClosesAttendanceAndCloseWaitingSteps(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	req := f.request(t, f.q, f.emp1, store.PermohonanKindATTENDANCE, "")
	detail := store.InsertAttendanceParams{
		RequestID: req.ID, EmployeeID: f.emp1, WorkDate: date(2026, 12, 24), OccurrenceNo: 1,
		AttendanceKind: store.AttendanceRequestKindFORGOTCLOCKIN,
	}
	if _, err := f.q.InsertAttendance(ctx, detail); err != nil {
		t.Fatal(err)
	}
	if _, err := f.q.InsertStep(ctx, store.InsertStepParams{
		RequestID: req.ID, StepOrder: 1, ApproverKind: store.PermohonanApproverKindKEY,
		ApproverPermission: txt("permohonan:hr-step:approve"), Status: store.PermohonanStepStatusWAITING,
	}); err != nil {
		t.Fatal(err)
	}
	second := f.request(t, f.q, f.emp1, store.PermohonanKindATTENDANCE, "")
	detail.RequestID = second.ID
	if _, err := f.q.InsertAttendance(ctx, detail); !isUniqueViolation(err, "permohonan_attendance_one_open_key") {
		t.Fatalf("a second open request of the same day and kind: %v, want the one-open violation", err)
	}

	steps, err := f.q.CloseWaitingSteps(ctx, store.CloseWaitingStepsParams{RequestID: req.ID, Status: store.PermohonanStepStatusCANCELLED})
	if err != nil || len(steps) != 1 || steps[0].Status != store.PermohonanStepStatusCANCELLED {
		t.Fatalf("close steps: %v %+v", err, steps)
	}
	if _, err := f.q.FinishRequest(ctx, store.FinishRequestParams{ID: req.ID, Status: store.PermohonanStatusCANCELLED}); err != nil {
		t.Fatal(err)
	}
	got, err := f.q.GetAttendance(ctx, req.ID)
	if err != nil || got.Open {
		t.Fatalf("attendance %+v, %v, want open = false", got, err)
	}
	if _, err := f.q.InsertAttendance(ctx, detail); err != nil {
		t.Fatalf("after the first request closed, the second may open: %v", err)
	}
}

func TestPermohonanStoreCommandReplayRecord(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	req := f.request(t, f.q, f.emp1, store.PermohonanKindDAYCHANGE, "")
	params := store.InsertCommandParams{
		AccountID: f.account, Scope: "DECISION", IdempotencyKey: "cmd-1", RequestID: req.ID,
		RequestHash: "h1", ResponseSnapshot: []byte(`{"status":"APPROVED"}`),
	}
	if _, err := f.q.InsertCommand(ctx, params); err != nil {
		t.Fatal(err)
	}
	got, err := f.q.GetCommand(ctx, store.GetCommandParams{AccountID: f.account, Scope: "DECISION", IdempotencyKey: "cmd-1"})
	if err != nil || got.RequestHash != "h1" {
		t.Fatalf("get command: %v %+v", err, got)
	}
	if _, err := f.q.InsertCommand(ctx, params); !isUniqueViolation(err, "permohonan_commands_account_id_scope_idempotency_key_key") {
		t.Fatalf("a second insert of the key: %v, want a unique violation", err)
	}
	if _, err := f.q.GetCommand(ctx, store.GetCommandParams{AccountID: f.account, Scope: "CANCEL", IdempotencyKey: "cmd-1"}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("the same key in another scope: %v, want no rows", err)
	}
}

func TestPermohonanStoreAttachmentPositions(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	req := f.request(t, f.q, f.emp1, store.PermohonanKindDAYCHANGE, "")
	add := func(position int16, key string) error {
		_, err := f.q.InsertAttachment(ctx, store.InsertAttachmentParams{
			RequestID: req.ID, Position: position, StorageKey: key, Name: "letter.pdf", Mime: "application/pdf", SizeBytes: 1000,
		})
		return err
	}
	for i := int16(1); i <= 3; i++ {
		if err := add(i, "k"+strconv.Itoa(int(i))); err != nil {
			t.Fatalf("position %d: %v", i, err)
		}
	}
	if err := add(4, "k4"); err == nil {
		t.Fatal("a fourth file must fail the position CHECK")
	}
	if err := add(1, "k5"); !isUniqueViolation(err, "permohonan_attachments_request_id_position_key") {
		t.Fatalf("a second file at position 1: %v, want a unique violation", err)
	}
	list, err := f.q.ListAttachments(ctx, req.ID)
	if err != nil || len(list) != 3 || list[0].Position != 1 {
		t.Fatalf("list: %v, %d rows", err, len(list))
	}
}
