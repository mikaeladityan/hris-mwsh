package permohonan

// DB tests of the submit transaction (plan T84, CI probe C5). The tables, the locks, the workflow, the activity log,
// and the notifications are real. The ports (leave, work calendar, leave types), the validation reads, and the Atasan
// reader are fakes, so each test names its own rule. Dates: today is Wednesday 2027-01-13 (service_validate_test.go).

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

const (
	creatorKey  = "key-1"
	hrStepKey   = "permohonan:hr-step:approve"
	stepLimitHr = 72
)

// holdLedger is a ledger whose Hold reads the available units and writes them back. When probe is set, Hold also asks
// pg_locks, on the connection of the submit, whether this backend holds the employee lock of permohonan (7_312_003) and
// counts each time it did. A submit that does not hold the lock around the hold shows up there, with no wait and no
// timing (AC16).
type holdLedger struct {
	timeoffports.UnwiredLedger
	available atomic.Int64
	err       error
	mu        sync.Mutex
	holds     []timeoffports.HoldInput
	releases  []string
	probe     bool
	lockHeld  atomic.Int64 // Hold calls that found the employee lock held by their own transaction
	probed    atomic.Int64 // Hold calls that probed
}

func (l *holdLedger) Hold(ctx context.Context, tx timeoffports.DBTX, in timeoffports.HoldInput) ([]timeoffports.LedgerEntry, error) {
	if l.err != nil {
		return nil, l.err
	}
	if l.probe {
		// The probe runs on the connection of the submit, so it needs no second connection from the pool and cannot
		// wait on the other submit (tobp2-r2-r2-s10-F2). It asks pg_locks for a granted lock of this backend.
		var held bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (
				SELECT 1 FROM pg_locks
				WHERE locktype = 'advisory' AND classid = 7312003::oid AND objid = hashtext($1::text)::oid AND objsubid = 2
				  AND granted AND pid = pg_backend_pid())`, in.EmployeeID).Scan(&held); err != nil {
			return nil, err
		}
		l.probed.Add(1)
		if held {
			l.lockHeld.Add(1)
		}
	}
	have := l.available.Load()
	if int64(in.Units) > have {
		return nil, &httpx.AppError{Status: 422, Class: "ValidationError", Code: "INSUFFICIENT_BALANCE", Message: "Saldo cuti tidak cukup"}
	}
	l.available.Store(have - int64(in.Units))
	l.mu.Lock()
	defer l.mu.Unlock()
	l.holds = append(l.holds, in)
	return []timeoffports.LedgerEntry{{Kind: "HOLD", Bucket: in.Bucket, Units: in.Units}}, nil
}

// Balances answers the ANNUAL bucket with the available units of the ledger: the detail and the preview read it.
// UnwiredLedger would fail the read with ErrNotWired.
func (l *holdLedger) Balances(context.Context, timeoffports.DBTX, string, time.Time) ([]timeoffports.Balance, error) {
	have := int(l.available.Load())
	return []timeoffports.Balance{{Bucket: string(timeoffports.DeductsAnnual), Balance: have, Available: have}}, nil
}

// Release accepts a release: a reject or a cancel through a route test frees a hold. releaseLedger records the calls.
func (l *holdLedger) Release(_ context.Context, _ timeoffports.DBTX, requestID string) ([]timeoffports.LedgerEntry, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.releases = append(l.releases, requestID)
	return nil, nil
}

// releaseCount is the number of Release calls. A refused write must not free a hold.
func (l *holdLedger) releaseCount() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.releases)
}

func (l *holdLedger) holdCount() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.holds)
}

// memStorage is the object storage of a test.
type memStorage struct {
	mu      sync.Mutex
	objects map[string][]byte
	putErr  error
	deleted []string
	// failOnPut makes the put with this 1-based number fail (0: none), so an earlier put stays stored.
	failOnPut int
	puts      int
}

func (s *memStorage) Put(_ context.Context, key string, body []byte, _ string) error {
	if s.putErr != nil {
		return s.putErr
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.puts++
	if s.failOnPut != 0 && s.puts == s.failOnPut {
		return errors.New("s3 down on put " + strconv.Itoa(s.puts))
	}
	if s.objects == nil {
		s.objects = map[string][]byte{}
	}
	s.objects[key] = body
	return nil
}

func (s *memStorage) Delete(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.objects, key)
	s.deleted = append(s.deleted, key)
	return nil
}

func (s *memStorage) PresignGet(context.Context, string, time.Duration) (string, error) {
	return "", nil
}

type createEnv struct {
	*fixture
	svc     *service
	ledger  *holdLedger
	storage *memStorage
	// atasan maps an employee to the Atasan that the reader returns.
	atasan map[string]string
	ctx    context.Context
}

// escalationKey is the escalation key of every test step. Only the HR holders have it. The Atasan holds the all-companies
// key for the company access of its notices, so that key cannot be the escalation key (BR21, AC21).
const escalationKey = hrStepKey

type wfStep struct {
	kind  string
	perm  string
	hours int
}

// workflow inserts a version of a process for company co1 and its steps, and returns the version id.
func (e *createEnv) workflow(t *testing.T, process, from string, to any, steps ...wfStep) string {
	t.Helper()
	execSQL(t, e.pool, `INSERT INTO workflow_processes (key, name, approver_permissions, allows_atasan, updated_at)
		VALUES ($1, $1, '{}', true, now()) ON CONFLICT (key) DO UPDATE SET allows_atasan = true`, process)
	var id string
	if err := e.pool.QueryRow(context.Background(), `INSERT INTO workflow_versions (process_key, company_id, effective_from, effective_to, updated_at)
		VALUES ($1, 'co1', $2, $3, now()) RETURNING id`, process, from, to).Scan(&id); err != nil {
		t.Fatalf("workflow version: %v", err)
	}
	for i, s := range steps {
		var perm any
		if s.kind == "PERMISSION" {
			perm = s.perm
		}
		execSQL(t, e.pool, `INSERT INTO workflow_steps (version_id, step_order, approver_kind, approver_permission, escalation_permission, time_limit_hours)
			VALUES ($1, $2, $3, $4, $5, $6)`, id, i+1, s.kind, perm, escalationKey, s.hours)
	}
	return id
}

func newCreateEnv(t *testing.T) *createEnv {
	t.Helper()
	f := newFixture(t)
	base := newEnv(t)
	base.reads.employee = employeeFacts{ID: f.emp1, CompanyID: f.company, Active: true, Gender: "FEMALE"}

	// The HR holders and the Atasan (an employee with an account).
	// acc-mgr is the Atasan of emp1 and holds the HR key too. The notice to an Atasan needs permohonan:approve (S05).
	seedRoleOf(t, f.pool, "role-hr", []string{hrStepKey, "permohonan:approve", "company:access:all"})
	dbtest.SeedAccount(t, f.pool, "acc-hr", "ACTIVE", "role-hr")
	dbtest.SeedAccount(t, f.pool, "acc-mgr", "ACTIVE", "role-hr")
	execSQL(t, f.pool, `INSERT INTO employees (id, employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ('mgr', 'PMH202601011003', 'co1', 'acc-mgr', 'ACTIVE', 'Manager', '2026-01-01', now())`)

	e := &createEnv{
		fixture: f, svc: base.svc, ledger: &holdLedger{}, storage: &memStorage{},
		atasan: map[string]string{f.emp1: "mgr"},
		ctx:    auth.WithUser(context.Background(), auth.User{ID: "acc-emp1", Email: "acc-emp1@example.test"}),
	}
	e.ledger.available.Store(100)
	e.svc.Pool = f.pool
	e.svc.Ledger = e.ledger
	e.svc.Storage = e.storage
	e.svc.Activity = activity.New(f.pool, nil)
	e.svc.Managers = func(dbtx) approval.ManagerFunc {
		return func(_ context.Context, employeeID string, _ time.Time) (string, bool, error) {
			m, ok := e.atasan[employeeID]
			return m, ok, nil
		}
	}
	e.workflow(t, "permohonan.time_off", "2026-01-01", nil,
		wfStep{"ATASAN", "", stepLimitHr}, wfStep{"PERMISSION", hrStepKey, stepLimitHr})
	e.workflow(t, "permohonan.day_change", "2026-01-01", nil, wfStep{"ATASAN", "", stepLimitHr})
	e.workflow(t, "permohonan.attendance", "2026-01-01", nil, wfStep{"ATASAN", "", stepLimitHr})
	return e
}

func (e *createEnv) in(key string, f formInput) createInput {
	return createInput{Form: f, CreatorAccountID: "acc-emp1", IdempotencyKey: key}
}

func (e *createEnv) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

func (e *createEnv) steps(t *testing.T, id string) []store.PermohonanStep {
	t.Helper()
	rows, err := e.q.ListSteps(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func (e *createEnv) noticeAccounts(t *testing.T) []string {
	t.Helper()
	rows, err := e.pool.Query(context.Background(), `SELECT account_id FROM notifications ORDER BY account_id`)
	if err != nil {
		t.Fatal(err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return ids
}

func annualThreeDays() formInput {
	return timeOff(typeAnnual, day(2027, time.January, 18), day(2027, time.January, 20), store.PermohonanDayPartFULL)
}

func (e *createEnv) fixedForm(f formInput) formInput {
	f.EmployeeID = e.emp1
	return f
}

func appError(t *testing.T, err error, status int, code string) {
	t.Helper()
	var app *httpx.AppError
	if !errors.As(err, &app) || app.Status != status || (code != "" && app.Code != code) {
		t.Fatalf("error %v, want %d %s", err, status, code)
	}
}

// AC1: 3 work days of annual leave give a PENDING request, 6 units held, claims, and the two steps.
func TestCreateTimeOff_AC1(t *testing.T) {
	e := newCreateEnv(t)
	got, err := e.svc.Create(e.ctx, e.in(creatorKey, e.fixedForm(annualThreeDays())))
	if err != nil {
		t.Fatal(err)
	}
	r := got.Request
	if got.Replayed || r.Status != store.PermohonanStatusPENDING || r.Kind != store.PermohonanKindTIMEOFF || !referencePattern.MatchString(r.Reference) {
		t.Fatalf("request %+v, want a new PENDING TIME_OFF with a reference", r)
	}
	if r.CreatedByAccountID != "acc-emp1" || r.CreatedOnBehalfBy.Valid || !r.CurrentStepOrder.Valid || r.CurrentStepOrder.Int32 != 1 {
		t.Fatalf("request %+v, want the creator, no on-behalf, current step 1", r)
	}
	if len(e.ledger.holds) != 1 || e.ledger.holds[0].Units != 6 || e.ledger.holds[0].Bucket != "ANNUAL" || e.ledger.holds[0].RequestID != r.ID || e.ledger.holds[0].EmployeeID != e.emp1 {
		t.Fatalf("holds %+v, want one hold of 6 ANNUAL units for the request", e.ledger.holds)
	}
	if !e.ledger.holds[0].AsOf.Equal(today) {
		t.Fatalf("hold as of %v, want the business date %v", e.ledger.holds[0].AsOf, today)
	}
	if n := e.count(t, `SELECT count(*) FROM permohonan_day_claims WHERE request_id = $1 AND released_at IS NULL`, r.ID); n != 3 {
		t.Fatalf("%d claims, want 3", n)
	}
	detail, err := e.q.GetTimeOff(context.Background(), r.ID)
	if err != nil || detail.Units != 6 || detail.LeaveTypeID != typeAnnual || detail.DayPart != store.PermohonanDayPartFULL {
		t.Fatalf("detail %+v, %v, want 6 units of the annual type", detail, err)
	}
	steps := e.steps(t, r.ID)
	if len(steps) != 2 || steps[0].Status != store.PermohonanStepStatusWAITING || steps[0].ApproverKind != store.PermohonanApproverKindATASAN ||
		steps[0].ResolvedApproverEmployeeID.String != "mgr" || steps[1].ApproverPermission.String != hrStepKey {
		t.Fatalf("steps %+v, want ATASAN (mgr) then the HR key", steps)
	}
	if !steps[0].DueAt.Valid || !steps[0].ActivatedAt.Valid || steps[1].DueAt.Valid {
		t.Fatalf("steps %+v, want only the current step activated with a due time", steps)
	}
}

// AC16: 2 available units, two requests of 1 day for different dates in parallel: one 201, one 422.
func TestCreateOverdrawParallel_AC16(t *testing.T) {
	e := newCreateEnv(t)
	e.ledger.available.Store(2)
	e.ledger.probe = true
	forms := []formInput{
		e.fixedForm(timeOff(typeAnnual, day(2027, time.January, 18), time.Time{}, store.PermohonanDayPartFULL)),
		e.fixedForm(timeOff(typeAnnual, day(2027, time.January, 19), time.Time{}, store.PermohonanDayPartFULL)),
	}
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range forms {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = e.svc.Create(e.ctx, e.in("key-parallel-"+string(rune('a'+i)), forms[i]))
		}()
	}
	wg.Wait()
	ok, refused := 0, 0
	for _, err := range errs {
		if err == nil {
			ok++
			continue
		}
		appError(t, err, 422, "INSUFFICIENT_BALANCE")
		refused++
	}
	if ok != 1 || refused != 1 {
		t.Fatalf("%d created and %d refused, want 1 and 1 (errors %v)", ok, refused, errs)
	}
	if n := e.count(t, `SELECT count(*) FROM permohonan_requests`); n != 1 {
		t.Fatalf("%d requests, want 1: the refused submit leaves no row", n)
	}
	if e.ledger.available.Load() != 0 {
		t.Fatalf("available %d, want 0, never negative", e.ledger.available.Load())
	}
	// The employee lock was held every time a hold ran (tobp2-r1-r1-s27-F3). No pause makes the two calls overlap.
	if e.ledger.probed.Load() != 2 || e.ledger.lockHeld.Load() != 2 {
		t.Fatalf("%d holds probed, %d held the employee lock in their own transaction, want 2 and 2", e.ledger.probed.Load(), e.ledger.lockHeld.Load())
	}
}

// AC4: no Atasan: step 1 is SKIPPED and the HR step decides. A process with only the ATASAN step gets the HR step.
func TestCreateNoAtasanSkips_AC4(t *testing.T) {
	e := newCreateEnv(t)
	delete(e.atasan, e.emp1)
	got, err := e.svc.Create(e.ctx, e.in(creatorKey, e.fixedForm(annualThreeDays())))
	if err != nil {
		t.Fatal(err)
	}
	steps := e.steps(t, got.Request.ID)
	if len(steps) != 2 || steps[0].Status != store.PermohonanStepStatusSKIPPED || steps[1].Status != store.PermohonanStepStatusWAITING ||
		!got.Request.CurrentStepOrder.Valid || got.Request.CurrentStepOrder.Int32 != 2 {
		t.Fatalf("steps %+v current %v, want step 1 SKIPPED and step 2 current", steps, got.Request.CurrentStepOrder)
	}

	// day_change holds only the ATASAN step: the system adds the HR step (BR4). The date lies outside the 18 to 20
	// January of the time off above: BR15 refuses a day that another request holds (tobp2-r1-r1-s27-F1).
	change := formInput{EmployeeID: e.emp1, Kind: store.PermohonanKindDAYCHANGE, WorkDate: day(2027, time.January, 21), ChangeKind: dayChangeOff}
	got, err = e.svc.Create(e.ctx, e.in("key-2", change))
	if err != nil {
		t.Fatal(err)
	}
	steps = e.steps(t, got.Request.ID)
	if len(steps) != 2 || steps[0].Status != store.PermohonanStepStatusSKIPPED || steps[1].ApproverKind != store.PermohonanApproverKindKEY ||
		steps[1].ApproverPermission.String != hrStepKey || steps[1].Status != store.PermohonanStepStatusWAITING {
		t.Fatalf("steps %+v, want the SKIPPED ATASAN step and the added HR step", steps)
	}
	if got.Request.Status != store.PermohonanStatusPENDING {
		t.Fatalf("status %s, want PENDING: the submit never approves by itself", got.Request.Status)
	}
}

func onBehalf(f formInput) formInput {
	f.OnBehalf, f.OnBehalfReason = true, "Karyawan sedang dirawat di rumah sakit"
	return f
}

// AC35: the Atasan of the employee creates on behalf. Step 1 is SKIPPED and keeps that Atasan, the HR step runs, and
// the creator does not get the notice.
func TestCreateOnBehalfAtasanIsHR_AC35(t *testing.T) {
	e := newCreateEnv(t)
	in := createInput{Form: onBehalf(e.fixedForm(annualThreeDays())), CreatorAccountID: "acc-mgr", IdempotencyKey: creatorKey}
	ctx := auth.WithUser(context.Background(), auth.User{ID: "acc-mgr", Email: "acc-mgr@example.test"})
	got, err := e.svc.Create(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Request.CreatedOnBehalfBy.Valid || got.Request.CreatedOnBehalfBy.String != "acc-mgr" || !got.Request.OnBehalfReason.Valid {
		t.Fatalf("request %+v, want the on-behalf account and reason", got.Request)
	}
	steps := e.steps(t, got.Request.ID)
	if steps[0].Status != store.PermohonanStepStatusSKIPPED || steps[0].ResolvedApproverEmployeeID.String != "mgr" ||
		steps[1].Status != store.PermohonanStepStatusWAITING || got.Request.CurrentStepOrder.Int32 != 2 {
		t.Fatalf("steps %+v, want step 1 SKIPPED with mgr kept and the HR step current", steps)
	}
	if ids := e.noticeAccounts(t); len(ids) != 1 || ids[0] != "acc-hr" {
		t.Fatalf("notices to %v, want only acc-hr: the creator and the requester are excluded (BR5)", ids)
	}
}

// S05: HR creates for emp1. The first step belongs to the Atasan of the requester, not of the creator.
func TestCreateOnBehalfSubjectAtasan_S05(t *testing.T) {
	e := newCreateEnv(t)
	e.atasan[e.emp2] = "mgr-of-the-creator"
	in := createInput{Form: onBehalf(e.fixedForm(annualThreeDays())), CreatorAccountID: "acc-" + e.emp2, IdempotencyKey: creatorKey}
	// The context carries the creator account. An Atasan chosen from the authenticated account would be that of emp2
	// (tobp2-r1-r1-s27-F2).
	ctx := auth.WithUser(context.Background(), auth.User{ID: "acc-" + e.emp2, Email: "acc-" + e.emp2 + "@example.test"})
	got, err := e.svc.Create(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	steps := e.steps(t, got.Request.ID)
	if steps[0].Status != store.PermohonanStepStatusWAITING || steps[0].ResolvedApproverEmployeeID.String != "mgr" {
		t.Fatalf("step 1 %+v, want WAITING for mgr, the Atasan of the requester", steps[0])
	}
	if got.Request.EmployeeID != e.emp1 || got.Request.CreatedByAccountID != "acc-"+e.emp2 {
		t.Fatalf("request %+v, want requester emp1 and creator emp2", got.Request)
	}
}

// S05: an own request names the own employee; HR on behalf never files for the own account.
func TestCreateOwnRowScope_S05(t *testing.T) {
	e := newCreateEnv(t)
	other := createInput{Form: e.fixedForm(annualThreeDays()), CreatorAccountID: "acc-" + e.emp2, IdempotencyKey: creatorKey}
	_, err := e.svc.Create(e.ctx, other)
	appError(t, err, 404, "NOT_FOUND")
	own := createInput{Form: onBehalf(e.fixedForm(annualThreeDays())), CreatorAccountID: "acc-emp1", IdempotencyKey: "key-own"}
	_, err = e.svc.Create(e.ctx, own)
	appError(t, err, 403, "FORBIDDEN")
	if n := e.count(t, `SELECT count(*) FROM permohonan_requests`); n != 0 {
		t.Fatalf("%d requests, want none", n)
	}
}

// AC23: the version that is effective on the submit date is pinned. A later version does not change the request.
func TestWorkflowVersionPinnedOnSubmit_AC23(t *testing.T) {
	e := newCreateEnv(t)
	execSQL(t, e.pool, `DELETE FROM workflow_versions WHERE process_key = 'permohonan.time_off'`)
	w1 := e.workflow(t, "permohonan.time_off", "2026-01-01", "2027-02-01",
		wfStep{"ATASAN", "", stepLimitHr}, wfStep{"PERMISSION", hrStepKey, stepLimitHr})
	w2 := e.workflow(t, "permohonan.time_off", "2027-02-01", nil, wfStep{"ATASAN", "", stepLimitHr})
	got, err := e.svc.Create(e.ctx, e.in(creatorKey, e.fixedForm(annualThreeDays())))
	if err != nil {
		t.Fatal(err)
	}
	if got.Request.WorkflowVersionID != w1 || got.Request.WorkflowVersionID == w2 {
		t.Fatalf("version %s, want W1 %s", got.Request.WorkflowVersionID, w1)
	}
	if n := len(e.steps(t, got.Request.ID)); n != 2 {
		t.Fatalf("%d steps, want the 2 of W1", n)
	}
}

func TestCreateNoWorkflowIs422(t *testing.T) {
	e := newCreateEnv(t)
	execSQL(t, e.pool, `DELETE FROM workflow_versions WHERE process_key = 'permohonan.time_off'`)
	_, err := e.svc.Create(e.ctx, e.in(creatorKey, e.fixedForm(annualThreeDays())))
	appError(t, err, 422, "NO_APPROVAL_FLOW")
	if e.ledger.holdCount() != 0 {
		t.Fatal("a hold was made for a request that has no workflow")
	}
}

// A failed hold rolls the whole submit back: no header, claim, step, activity row, notice, or object.
func TestCreateHoldFailure(t *testing.T) {
	e := newCreateEnv(t)
	e.ledger.err = errors.New("leave: database down")
	_, err := e.svc.Create(e.ctx, e.in(creatorKey, e.fixedForm(annualThreeDays())))
	if err == nil {
		t.Fatal("want an error")
	}
	for _, table := range []string{"permohonan_requests", "permohonan_steps", "permohonan_day_claims", "permohonan_time_off", "permohonan_attachments", "notifications"} {
		if n := e.count(t, `SELECT count(*) FROM `+table); n != 0 {
			t.Errorf("%s has %d rows, want 0", table, n)
		}
	}
}

// The same key and the same form return the first request with Replayed. The ledger, the activity log, and the
// notices run once. The same key with another form is 409.
func TestCreateReplay(t *testing.T) {
	e := newCreateEnv(t)
	first, err := e.svc.Create(e.ctx, e.in(creatorKey, e.fixedForm(annualThreeDays())))
	if err != nil {
		t.Fatal(err)
	}
	again, err := e.svc.Create(e.ctx, e.in(creatorKey, e.fixedForm(annualThreeDays())))
	if err != nil {
		t.Fatal(err)
	}
	if !again.Replayed || again.Request.ID != first.Request.ID || len(again.Steps) != 2 {
		t.Fatalf("replay %+v, want the first request with its steps", again)
	}
	if e.ledger.holdCount() != 1 || e.count(t, `SELECT count(*) FROM permohonan_requests`) != 1 {
		t.Fatal("the replay wrote a second request or a second hold")
	}
	other := timeOff(typeAnnual, day(2027, time.January, 25), time.Time{}, store.PermohonanDayPartFULL)
	_, err = e.svc.Create(e.ctx, e.in(creatorKey, e.fixedForm(other)))
	appError(t, err, 409, "IDEMPOTENCY_CONFLICT")
}

func (e *createEnv) createActivities(t *testing.T) int {
	return e.count(t, `SELECT count(*) FROM logging_activities WHERE activity = 'CREATE' AND email = 'acc-emp1@example.test'`)
}

// AC22: one activity row after the commit, none after a rollback.
func TestCreateActivityRow_AC22(t *testing.T) {
	e := newCreateEnv(t)
	before := e.createActivities(t)
	e.ledger.err = errors.New("leave: down")
	if _, err := e.svc.Create(e.ctx, e.in("key-fail", e.fixedForm(annualThreeDays()))); err == nil {
		t.Fatal("want an error")
	}
	if n := e.createActivities(t) - before; n != 0 {
		t.Fatalf("%d activity rows after a rollback, want 0", n)
	}
	e.ledger.err = nil
	if _, err := e.svc.Create(e.ctx, e.in(creatorKey, e.fixedForm(annualThreeDays()))); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Create(e.ctx, e.in(creatorKey, e.fixedForm(annualThreeDays()))); err != nil {
		t.Fatal(err)
	}
	if n := e.createActivities(t) - before; n != 1 {
		t.Fatalf("%d activity rows after a commit and a replay, want 1", n)
	}
}

// AC2: the first approver gets one notice, the second approver none. A retry adds none.
func TestCreateNotifiesFirstApprover_AC2(t *testing.T) {
	e := newCreateEnv(t)
	got, err := e.svc.Create(e.ctx, e.in(creatorKey, e.fixedForm(annualThreeDays())))
	if err != nil {
		t.Fatal(err)
	}
	if ids := e.noticeAccounts(t); len(ids) != 1 || ids[0] != "acc-mgr" {
		t.Fatalf("notices to %v, want only the Atasan acc-mgr", ids)
	}
	var link string
	if err := e.pool.QueryRow(context.Background(), `SELECT link FROM notifications`).Scan(&link); err != nil || link != "/permohonan/persetujuan/"+got.Request.ID {
		t.Fatalf("link %q, %v, want the screen of the request", link, err)
	}
	step := e.steps(t, got.Request.ID)[0]
	wantDue := today.Add(10 * time.Hour).Add(stepLimitHr * time.Hour)
	if !step.DueAt.Valid || !step.DueAt.Time.Equal(wantDue) {
		t.Fatalf("due %v, want the clock plus 72 hours %v", step.DueAt.Time, wantDue)
	}
	// BR21: activated_at and due_at come from one moment, so the gap is the workflow limit.
	if !step.ActivatedAt.Valid || step.DueAt.Time.Sub(step.ActivatedAt.Time) != stepLimitHr*time.Hour {
		t.Fatalf("activated %v, due %v, want a gap of %d hours", step.ActivatedAt.Time, step.DueAt.Time, stepLimitHr)
	}
	if _, err := e.svc.Create(e.ctx, e.in(creatorKey, e.fixedForm(annualThreeDays()))); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM notifications`); n != 1 {
		t.Fatalf("%d notices after a retry, want 1", n)
	}
}

// BR20, S05: a named Atasan gets the notice only with access to the company of the request. The notice carries the name
// of the requester and the reference, which the Atasan could not read otherwise. The step stays WAITING
// (tobp2-r1-r1-s28-F1).
func TestCreateNotifiesAtasanOnlyWithCompanyAccess_BR20(t *testing.T) {
	e := newCreateEnv(t)
	seedRoleOf(t, e.pool, "role-plain", []string{"permohonan:approve"})
	for _, acc := range []string{"acc-out", "acc-listed"} {
		dbtest.SeedAccount(t, e.pool, acc, "ACTIVE", "role-plain")
	}
	execSQL(t, e.pool, `INSERT INTO employees (id, employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ('mgr-out', 'PMH202601011004', 'co1', 'acc-out', 'ACTIVE', 'Atasan Tanpa Akses', '2026-01-01', now()),
		       ('mgr-listed', 'PMH202601011005', 'co1', 'acc-listed', 'ACTIVE', 'Atasan Dengan Akses', '2026-01-01', now())`)
	execSQL(t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ('acc-listed', $1)`, e.company)

	e.atasan[e.emp1] = "mgr-out"
	got, err := e.svc.Create(e.ctx, e.in(creatorKey, e.fixedForm(annualThreeDays())))
	if err != nil {
		t.Fatal(err)
	}
	if ids := e.noticeAccounts(t); len(ids) != 0 {
		t.Fatalf("notices to %v, want none: the Atasan has no access to the company", ids)
	}
	if steps := e.steps(t, got.Request.ID); steps[0].Status != store.PermohonanStepStatusWAITING || steps[0].ResolvedApproverEmployeeID.String != "mgr-out" {
		t.Fatalf("step 1 %+v, want WAITING for mgr-out: the missing notice does not skip the step", steps[0])
	}

	e.atasan[e.emp1] = "mgr-listed"
	if _, err := e.svc.Create(e.ctx, e.in("key-listed", e.fixedForm(timeOff(typeAnnual, day(2027, time.January, 25), time.Time{}, store.PermohonanDayPartFULL)))); err != nil {
		t.Fatal(err)
	}
	if ids := e.noticeAccounts(t); len(ids) != 1 || ids[0] != "acc-listed" {
		t.Fatalf("notices to %v, want only acc-listed, the Atasan with a company row", ids)
	}

	// tobp2-r2-r2-s10-F1: an Atasan with company access and no permohonan:approve cannot read the detail, so the notice
	// stays unsent and the step stays WAITING.
	seedRoleOf(t, e.pool, "role-nokey", []string{"permohonan:read"})
	dbtest.SeedAccount(t, e.pool, "acc-nokey", "ACTIVE", "role-nokey")
	execSQL(t, e.pool, `INSERT INTO employees (id, employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ('mgr-nokey', 'PMH202601011006', 'co1', 'acc-nokey', 'ACTIVE', 'Atasan Tanpa Izin', '2026-01-01', now())`)
	execSQL(t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ('acc-nokey', $1)`, e.company)
	e.atasan[e.emp1] = "mgr-nokey"
	third, err := e.svc.Create(e.ctx, e.in("key-nokey", e.fixedForm(timeOff(typeAnnual, day(2027, time.February, 1), time.Time{}, store.PermohonanDayPartFULL))))
	if err != nil {
		t.Fatal(err)
	}
	if ids := e.noticeAccounts(t); len(ids) != 1 || ids[0] != "acc-listed" {
		t.Fatalf("notices to %v, want no new notice for the Atasan without permohonan:approve", ids)
	}
	if steps := e.steps(t, third.Request.ID); steps[0].Status != store.PermohonanStepStatusWAITING || steps[0].ResolvedApproverEmployeeID.String != "mgr-nokey" {
		t.Fatalf("step 1 %+v, want WAITING for mgr-nokey", steps[0])
	}
}

// An HR step notifies the holders of the key, never the requester.
func TestCreateNotifiesKeyHolders(t *testing.T) {
	e := newCreateEnv(t)
	delete(e.atasan, e.emp1)
	if _, err := e.svc.Create(e.ctx, e.in(creatorKey, e.fixedForm(annualThreeDays()))); err != nil {
		t.Fatal(err)
	}
	ids := e.noticeAccounts(t)
	if len(ids) != 2 || ids[0] != "acc-hr" || ids[1] != "acc-mgr" {
		t.Fatalf("notices to %v, want the two holders of the HR key", ids)
	}
}

// BR15: the exclusion constraint answers when the read of the preview saw nothing (the race window). The hold of the
// failed submit is released by the rollback of the whole transaction.
func TestCreateOverlapIs422(t *testing.T) {
	e := newCreateEnv(t)
	if _, err := e.svc.Create(e.ctx, e.in(creatorKey, e.fixedForm(annualThreeDays()))); err != nil {
		t.Fatal(err)
	}
	_, err := e.svc.Create(e.ctx, e.in("key-2", e.fixedForm(annualThreeDays())))
	appError(t, err, 422, "OVERLAP")
	if n := e.count(t, `SELECT count(*) FROM permohonan_requests`); n != 1 {
		t.Fatalf("%d requests, want 1", n)
	}
}

// BR1, AC13: the preview and the real submit (Create) give the same answer. An expired form is refused by both with the
// same code, and a valid form is previewed with the units that the submit stores (tobp2-r1 s49).
func TestPreviewAndSubmitAgree_AC13(t *testing.T) {
	e := newCreateEnv(t)
	out := time.Date(2027, 1, 12, 10, 0, 0, 0, time.UTC)
	expired := []struct {
		name string
		form formInput
		code string
	}{
		{"annual leave dated yesterday", timeOff(typeAnnual, day(2027, time.January, 12), time.Time{}, store.PermohonanDayPartFULL), CodeBackdateLimit},
		{"attendance past its deadline", formInput{Kind: store.PermohonanKindATTENDANCE, WorkDate: day(2026, time.December, 1),
			AttendanceKind: attendanceports.RequestForgotClockOut, ProposedOut: &out}, CodeDeadlinePassed},
	}
	for i, c := range expired {
		form := e.fixedForm(c.form)
		_, previewErr := e.svc.Preview(e.ctx, e.pool, form)
		wantCode(t, previewErr, c.code)
		_, submitErr := e.svc.Create(e.ctx, e.in("key-expired-"+strconv.Itoa(i), form))
		wantCode(t, submitErr, c.code)
		if previewErr.Error() != submitErr.Error() {
			t.Fatalf("%s: preview %q, submit %q, want one answer", c.name, previewErr, submitErr)
		}
	}
	if n := e.count(t, `SELECT count(*) FROM permohonan_requests`); n != 0 {
		t.Fatalf("%d requests after the refused submits, want 0", n)
	}

	good := e.fixedForm(annualThreeDays())
	preview, err := e.svc.Preview(e.ctx, e.pool, good)
	if err != nil || preview.Units != 6 || !preview.HoldOk {
		t.Fatalf("preview %+v, %v, want 6 units and hold_ok", preview, err)
	}
	created, err := e.svc.Create(e.ctx, e.in("key-good", good))
	if err != nil {
		t.Fatal(err)
	}
	detail, err := e.q.GetTimeOff(context.Background(), created.Request.ID)
	if err != nil || int(detail.Units) != preview.Units {
		t.Fatalf("stored units %d, %v, want the %d units of the preview", detail.Units, err, preview.Units)
	}
}

func pdfFile() attachmentInput {
	return attachmentInput{Name: "surat dokter.pdf", ContentType: "application/pdf", Data: []byte("%PDF-1.4 test")}
}

// BR13: a file is stored under a random key of the request, the row names it, and the name is cleaned.
func TestCreateAttachmentStored(t *testing.T) {
	e := newCreateEnv(t)
	form := e.fixedForm(timeOff(typeSick, day(2027, time.January, 11), day(2027, time.January, 12), store.PermohonanDayPartFULL))
	form.Attachments = []attachmentInput{pdfFile()}
	got, err := e.svc.Create(e.ctx, e.in(creatorKey, form))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := e.q.ListAttachments(context.Background(), got.Request.ID)
	if err != nil || len(rows) != 1 {
		t.Fatalf("attachments %+v, %v, want 1", rows, err)
	}
	row := rows[0]
	if row.Position != 1 || row.Name != "surat dokter.pdf" || row.Mime != "application/pdf" || int(row.SizeBytes) != len(pdfFile().Data) {
		t.Fatalf("attachment %+v, want position 1, the cleaned name, the mime, and the size", row)
	}
	if _, ok := e.storage.objects[row.StorageKey]; !ok {
		t.Fatalf("object %q is not stored", row.StorageKey)
	}
	if want := "permohonan/" + got.Request.ID + "/"; len(row.StorageKey) <= len(want) || row.StorageKey[:len(want)] != want {
		t.Fatalf("key %q, want the prefix %q", row.StorageKey, want)
	}
}

// S19: a failed upload leaves no row. An object that was stored before a later failure is deleted.
func TestCreateAttachmentStorageFailure(t *testing.T) {
	e := newCreateEnv(t)
	e.storage.putErr = errors.New("s3 down")
	form := e.fixedForm(timeOff(typeSick, day(2027, time.January, 11), day(2027, time.January, 12), store.PermohonanDayPartFULL))
	form.Attachments = []attachmentInput{pdfFile()}
	if _, err := e.svc.Create(e.ctx, e.in(creatorKey, form)); err == nil {
		t.Fatal("want an error")
	}
	if n := e.count(t, `SELECT count(*) FROM permohonan_requests`); n != 0 {
		t.Fatalf("%d requests, want 0", n)
	}
}

// S19: the first file is stored, the second put fails. The object of the first file is deleted, and no row stays
// (tobp2-r1-r1-s28-F3).
func TestCreateAttachmentSecondPutFailureCleansTheFirstObject(t *testing.T) {
	e := newCreateEnv(t)
	e.storage.failOnPut = 2
	form := e.fixedForm(timeOff(typeSick, day(2027, time.January, 11), day(2027, time.January, 12), store.PermohonanDayPartFULL))
	form.Attachments = []attachmentInput{pdfFile(), pdfFile()}
	if _, err := e.svc.Create(e.ctx, e.in(creatorKey, form)); err == nil {
		t.Fatal("want an error")
	}
	if e.storage.puts != 2 || len(e.storage.deleted) != 1 || len(e.storage.objects) != 0 {
		t.Fatalf("puts %d, deleted %v, left %d objects, want 2 puts, the first object deleted, none left", e.storage.puts, e.storage.deleted, len(e.storage.objects))
	}
	for _, table := range []string{"permohonan_requests", "permohonan_attachments", "permohonan_day_claims", "permohonan_steps"} {
		if n := e.count(t, `SELECT count(*) FROM `+table); n != 0 {
			t.Errorf("%s has %d rows, want 0", table, n)
		}
	}
}

// D03: after a failed submit whose commit result is unknown, an object that an attachment row points to stays, and an
// object with no row goes (tobp2-r1-r1-s25-F1).
func TestDeleteUnreferencedObjectsKeepsStoredAttachments(t *testing.T) {
	e := newCreateEnv(t)
	form := e.fixedForm(timeOff(typeSick, day(2027, time.January, 11), day(2027, time.January, 12), store.PermohonanDayPartFULL))
	form.Attachments = []attachmentInput{pdfFile()}
	got, err := e.svc.Create(e.ctx, e.in(creatorKey, form))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := e.q.ListAttachments(context.Background(), got.Request.ID)
	if err != nil || len(rows) != 1 {
		t.Fatalf("attachments %+v, %v, want 1", rows, err)
	}
	kept := rows[0].StorageKey
	const orphan = "permohonan/orphan/object.pdf"
	e.storage.objects[orphan] = []byte("x")

	e.svc.deleteUnreferencedObjects(e.ctx, []string{kept, orphan})

	if _, ok := e.storage.objects[kept]; !ok {
		t.Fatal("the object of a stored attachment row was deleted")
	}
	if _, ok := e.storage.objects[orphan]; ok {
		t.Fatal("an object with no row stays")
	}
}

// D03 (tobp2-r3-r3-s1-F1): COMMIT answers with a PostgreSQL error, so the transaction surely aborted. A retry stores
// its own object, so the first object must go. The uncertain case (a lost COMMIT answer) is the pure test
// TestTransactionSurelyRolledBack.
func TestCreateCommitRefusedByPostgresDeletesTheObjects(t *testing.T) {
	e := newCreateEnv(t)
	execSQL(t, e.pool, `CREATE FUNCTION tobp2_fail_at_commit() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'commit refused' USING ERRCODE = 'P0001'; END $$`)
	execSQL(t, e.pool, `CREATE CONSTRAINT TRIGGER tobp2_fail_at_commit AFTER INSERT ON permohonan_attachments
		DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION tobp2_fail_at_commit()`)
	t.Cleanup(func() {
		execSQL(t, e.pool, `DROP TRIGGER tobp2_fail_at_commit ON permohonan_attachments`)
		execSQL(t, e.pool, `DROP FUNCTION tobp2_fail_at_commit()`)
	})

	form := e.fixedForm(timeOff(typeSick, day(2027, time.January, 11), day(2027, time.January, 12), store.PermohonanDayPartFULL))
	form.Attachments = []attachmentInput{pdfFile()}
	if _, err := e.svc.Create(e.ctx, e.in(creatorKey, form)); err == nil {
		t.Fatal("want the commit error")
	}
	if len(e.storage.deleted) != 1 || len(e.storage.objects) != 0 {
		t.Fatalf("deleted %v, kept %d objects, want the object deleted after a commit that PostgreSQL refused", e.storage.deleted, len(e.storage.objects))
	}
	if n := e.count(t, `SELECT count(*) FROM permohonan_attachments`); n != 0 {
		t.Fatalf("%d attachment rows, want 0", n)
	}
}

func TestCreateAttachmentRequiredIsChecked(t *testing.T) {
	e := newCreateEnv(t)
	// Three work days reach the number 3 of the sick type (BR13, Q1).
	form := e.fixedForm(timeOff(typeSick, day(2027, time.January, 11), day(2027, time.January, 13), store.PermohonanDayPartFULL))
	_, err := e.svc.Create(e.ctx, e.in(creatorKey, form))
	appError(t, err, 422, CodeAttachmentRequired)
}

// The submit waits for the employee lock of permohonan (namespace 7_312_003) and goes on when it is free.
func TestCreateEmployeeLockHeld(t *testing.T) {
	e := newCreateEnv(t)
	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7312003::int, hashtext($1::text))`, e.emp1); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := e.svc.Create(e.ctx, e.in(creatorKey, e.fixedForm(annualThreeDays())))
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("the submit ended while the lock was held: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if e.ledger.holdCount() != 0 {
		t.Fatal("the hold ran before the lock was free")
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the submit did not go on after the lock was free")
	}
}

// DAY_CHANGE and ATTENDANCE write their detail and no ledger call (BR16).
func TestCreateOtherKindsMakeNoHold(t *testing.T) {
	e := newCreateEnv(t)
	change := formInput{EmployeeID: e.emp1, Kind: store.PermohonanKindDAYCHANGE, WorkDate: day(2027, time.January, 19), ChangeKind: dayChangeCustom, CustomStart: "10:00", CustomEnd: "18:00"}
	got, err := e.svc.Create(e.ctx, e.in("key-dc", change))
	if err != nil {
		t.Fatal(err)
	}
	detail, err := e.q.GetDayChange(context.Background(), got.Request.ID)
	if err != nil || detail.ChangeKind != dayChangeCustom || !detail.CustomStart.Valid || detail.CustomStart.Microseconds != 10*3600*1_000_000 {
		t.Fatalf("day change %+v, %v, want custom hours from 10:00", detail, err)
	}
	if n := e.count(t, `SELECT count(*) FROM permohonan_day_claims WHERE request_id = $1`, got.Request.ID); n != 1 {
		t.Fatalf("%d claims, want 1 for the day", n)
	}
	proposed := time.Date(2027, 1, 12, 8, 0, 0, 0, time.UTC)
	att := formInput{EmployeeID: e.emp1, Kind: store.PermohonanKindATTENDANCE, WorkDate: day(2027, time.January, 12), AttendanceKind: attendanceports.RequestForgotClockIn, ProposedIn: &proposed}
	got, err = e.svc.Create(e.ctx, e.in("key-att", att))
	if err != nil {
		t.Fatal(err)
	}
	row, err := e.q.GetAttendance(context.Background(), got.Request.ID)
	if err != nil || row.OccurrenceNo != 1 || !row.Open || !row.ProposedIn.Valid {
		t.Fatalf("attendance %+v, %v, want an open row with the proposed time", row, err)
	}
	if e.ledger.holdCount() != 0 {
		t.Fatal("a kind that deducts nothing made a hold")
	}
}

// A type that deducts nothing makes no ledger call.
func TestCreateSickMakesNoHold(t *testing.T) {
	e := newCreateEnv(t)
	form := e.fixedForm(timeOff(typeSick, day(2027, time.January, 13), time.Time{}, store.PermohonanDayPartFULL))
	if _, err := e.svc.Create(e.ctx, e.in(creatorKey, form)); err != nil {
		t.Fatal(err)
	}
	if e.ledger.holdCount() != 0 {
		t.Fatal("a sick request made a hold")
	}
}
