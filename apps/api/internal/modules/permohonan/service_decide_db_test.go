package permohonan

// DB tests of the decision transaction (plan T45, CI probe C5). The tables, the locks, the workflow, the activity log,
// and the notifications are real. The ledger and the applier are fakes that count their calls. The submit comes from
// the real service, so each test starts from a request that Create wrote. Today is Wednesday 2027-01-13.

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// recordApplier counts the calls of the applier and can fail on demand.
type recordApplier struct {
	mu     sync.Mutex
	calls  []store.PermohonanRequest
	actors []string
	err    error
	// entered and release hold a call inside the decision transaction: Apply sends on entered, then waits for release.
	// Both are nil for a test that needs no hold.
	entered chan struct{}
	release chan struct{}
	// enteredPID is the backend PID of the held transaction. Apply sets it before it sends on entered, so a reader that
	// received from entered sees it.
	enteredPID int32
}

func (a *recordApplier) Apply(ctx context.Context, tx dbtx, header store.PermohonanRequest, actorAccountID string) error {
	if a.entered != nil {
		if err := tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&a.enteredPID); err != nil {
			return err
		}
		a.entered <- struct{}{}
		<-a.release
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.calls = append(a.calls, header)
	a.actors = append(a.actors, actorAccountID)
	return a.err
}

func (a *recordApplier) count() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.calls)
}

// releaseLedger records Release on top of the hold ledger of the submit tests.
type releaseLedger struct {
	*holdLedger
	mu       sync.Mutex
	released []string
}

func (l *releaseLedger) Release(_ context.Context, _ timeoffports.DBTX, requestID string) ([]timeoffports.LedgerEntry, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.released = append(l.released, requestID)
	return nil, nil
}

type decideEnv struct {
	*createEnv
	applier *recordApplier
	ledger2 *releaseLedger
	// mgr is the Atasan of emp1 (an Atasan role that holds the queue key only). hr and hr2 hold the HR step key.
	mgr, hr, hr2 auth.User
}

func newDecideEnv(t *testing.T) *decideEnv {
	t.Helper()
	e := &decideEnv{createEnv: newCreateEnv(t), applier: &recordApplier{}}
	e.ledger2 = &releaseLedger{holdLedger: e.ledger}
	e.svc.Ledger = e.ledger2
	e.svc.Applier = e.applier

	// The Atasan holds the queue key only (and the all-companies key, as the token below), so an HR notice never reaches
	// the Atasan (AC2). The notice to a named Atasan needs company access in the database (tobp2-r1-r1-s28-F1).
	dbtest.SeedPosition(t, e.pool, "pos-atasan", nil, false)
	dbtest.SeedRole(t, e.pool, "role-atasan", "div", "pos-atasan", []string{rbac.PermohonanApprove, rbac.CompanyAccessAll})
	execSQL(t, e.pool, `UPDATE accounts SET role_id = 'role-atasan' WHERE id = 'acc-mgr'`)
	dbtest.SeedAccount(t, e.pool, "acc-hr2", "ACTIVE", "role-hr")

	e.mgr = auth.User{ID: "acc-mgr", Email: "acc-mgr@example.test", Perms: []string{rbac.PermohonanApprove, rbac.CompanyAccessAll}}
	e.hr = auth.User{ID: "acc-hr", Email: "acc-hr@example.test", Perms: []string{hrStepKey, rbac.CompanyAccessAll}}
	e.hr2 = auth.User{ID: "acc-hr2", Email: "acc-hr2@example.test", Perms: []string{hrStepKey, rbac.CompanyAccessAll}}
	return e
}

// submit files an annual request of one day for emp1 and returns its header.
func (e *decideEnv) submit(t *testing.T, key string, start time.Time) store.PermohonanRequest {
	t.Helper()
	got, err := e.svc.Create(e.ctx, e.in(key, e.fixedForm(timeOff(typeAnnual, start, time.Time{}, store.PermohonanDayPartFULL))))
	if err != nil {
		t.Fatal(err)
	}
	return got.Request
}

func (e *decideEnv) decideAs(user auth.User, id string, order int, d approval.Decision, key string) (decidedRequest, error) {
	return e.svc.Decide(auth.WithUser(context.Background(), user), decideInput{
		User: user, RequestID: id, StepOrder: order, Decision: d, IdempotencyKey: key,
	})
}

func (e *decideEnv) request(t *testing.T, id string) store.PermohonanRequest {
	t.Helper()
	row, err := e.q.GetRequest(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return row
}

func (e *decideEnv) notices(t *testing.T, account string) int {
	t.Helper()
	return e.count(t, `SELECT count(*) FROM notifications WHERE account_id = $1`, account)
}

func (e *decideEnv) commands(t *testing.T) int {
	t.Helper()
	return e.count(t, `SELECT count(*) FROM permohonan_commands`)
}

func (e *decideEnv) activities(t *testing.T) int {
	t.Helper()
	return e.count(t, `SELECT count(*) FROM logging_activities`)
}

// hrOnly files a request whose Atasan step is SKIPPED, so the HR step 2 is the current step.
func (e *decideEnv) hrOnly(t *testing.T, key string, start time.Time) store.PermohonanRequest {
	t.Helper()
	delete(e.atasan, e.emp1)
	return e.submit(t, key, start)
}

var (
	jan18 = day(2027, time.January, 18)
	jan19 = day(2027, time.January, 19)
)

// AC29: the holder of the HR step only repeats the final approval after the answer was lost, and gets the stored result.
func TestDecideReplayAfterFinal_AC29(t *testing.T) {
	e := newDecideEnv(t)
	req := e.hrOnly(t, "k-create", jan18)
	first, err := e.decideAs(e.hr, req.ID, 2, approval.DecisionApprove, "k-1")
	if err != nil || first.Replayed || first.Request.Status != store.PermohonanStatusAPPROVED {
		t.Fatalf("first %+v, %v, want a new APPROVED result", first.Request.Status, err)
	}
	again, err := e.decideAs(e.hr, req.ID, 2, approval.DecisionApprove, "k-1")
	if err != nil || !again.Replayed || again.Request.Status != store.PermohonanStatusAPPROVED || again.Request.ID != req.ID {
		t.Fatalf("replay %+v, %v, want the stored APPROVED result", again.Request.Status, err)
	}
	if e.applier.count() != 1 || e.commands(t) != 1 {
		t.Fatalf("%d applier calls and %d commands, want 1 and 1", e.applier.count(), e.commands(t))
	}
}

// AC29: two identical first attempts at once. The command-key lock makes the second one find the first result.
func TestDecideConcurrentIdentical_AC29(t *testing.T) {
	e := newDecideEnv(t)
	req := e.submit(t, "k-create", jan18)
	results := make([]decidedRequest, 2)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = e.decideAs(e.mgr, req.ID, 1, approval.DecisionApprove, "k-same")
		}()
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil {
		t.Fatalf("errors %v, %v, want none", errs[0], errs[1])
	}
	if results[0].Replayed == results[1].Replayed {
		t.Fatalf("replayed %v and %v, want exactly one replay", results[0].Replayed, results[1].Replayed)
	}
	if e.commands(t) != 1 || e.notices(t, "acc-hr") != 1 {
		t.Fatalf("%d commands and %d HR notices, want 1 and 1", e.commands(t), e.notices(t, "acc-hr"))
	}
}

// AC29, BR25: two identical FINAL approvals at once. The request is APPROVED, the applier runs once, and one command
// row exists. One result is the replay of the other (tobp2-r1-r1-s31-F1).
func TestDecideConcurrentIdenticalFinal_AC29(t *testing.T) {
	e := newDecideEnv(t)
	req := e.hrOnly(t, "k-create", jan18)
	// The applier holds the first transaction open. The second decision starts only then, and the test waits until
	// PostgreSQL reports that the second one is blocked by another backend: the two decisions overlap
	// (tobp2-r2-r2-s11-F1).
	e.applier.entered, e.applier.release = make(chan struct{}, 2), make(chan struct{})
	results := make([]decidedRequest, 2)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	// The held applier is released once, on the normal path and on a failing path (tobp2-r3-r3-s2-F2). Without the
	// deferred release, a t.Fatal before the release leaves the first goroutine inside its transaction, and the pool
	// close at the end of the package waits for it.
	releaseApplier := sync.OnceFunc(func() { close(e.applier.release) })
	defer func() {
		releaseApplier()
		wg.Wait()
	}()
	run := func(i int) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = e.decideAs(e.hr, req.ID, 2, approval.DecisionApprove, "k-same-final")
		}()
	}
	run(0)
	select {
	case <-e.applier.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the first decision never reached the applier")
	}
	firstPID := e.applier.enteredPID
	run(1)
	// The second decision waits on the command-key lock (7_312_005) that the first transaction holds. Another session
	// that waits on some lock cannot satisfy this check: it must wait for the first PID, and its statement must be that
	// lock (tobp2-r3-r3-s2-F1).
	blocked := false
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline) && !blocked; time.Sleep(20 * time.Millisecond) {
		blocked = e.count(t, `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND pid <> $1 AND $1 = ANY(pg_blocking_pids(pid))
			AND query LIKE '%pg_advisory_xact_lock(7312005%'`, firstPID) > 0
	}
	releaseApplier()
	wg.Wait()
	if !blocked {
		t.Fatal("the second decision never waited for the first transaction: the two decisions did not overlap")
	}
	if errs[0] != nil || errs[1] != nil {
		t.Fatalf("errors %v, %v, want none", errs[0], errs[1])
	}
	replays := 0
	for _, r := range results {
		if r.Request.Status != store.PermohonanStatusAPPROVED || r.Request.ID != req.ID {
			t.Fatalf("result %s of %s, want APPROVED for the request", r.Request.Status, r.Request.ID)
		}
		if r.Replayed {
			replays++
		}
	}
	if replays != 1 {
		t.Fatalf("%d replays, want exactly 1", replays)
	}
	if e.applier.count() != 1 || e.commands(t) != 1 {
		t.Fatalf("%d applier calls and %d commands, want 1 and 1", e.applier.count(), e.commands(t))
	}
}

// AC6: two HR holders send approve and reject at once with two keys. One wins, the other gets 409, and the stored
// decision keeps the step order.
func TestDecideTwoActorsApproveVsReject_AC6(t *testing.T) {
	e := newDecideEnv(t)
	req := e.hrOnly(t, "k-create", jan18)
	users := []auth.User{e.hr, e.hr2}
	decisions := []approval.Decision{approval.DecisionApprove, approval.DecisionReject}
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range users {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = e.decideAs(users[i], req.ID, 2, decisions[i], "k-"+users[i].ID)
		}()
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
			continue
		}
		appError(t, err, 409, "")
	}
	if ok != 1 {
		t.Fatalf("%d decisions succeeded (%v), want exactly 1", ok, errs)
	}
	var order int
	if err := e.pool.QueryRow(context.Background(), `SELECT decided_step_order FROM permohonan_steps WHERE request_id = $1 AND step_order = 2`, req.ID).Scan(&order); err != nil || order != 2 {
		t.Fatalf("decided step order %d, %v, want 2", order, err)
	}
	if e.commands(t) != 1 {
		t.Fatalf("%d commands, want 1: the loser stores nothing", e.commands(t))
	}
}

// AC29: a decision that names a step other than the current one gets 409 STALE_STEP and changes nothing.
func TestDecideStaleStep_AC29(t *testing.T) {
	e := newDecideEnv(t)
	req := e.submit(t, "k-create", jan18)
	before := e.activities(t)
	_, err := e.decideAs(e.mgr, req.ID, 2, approval.DecisionApprove, "k-1")
	appError(t, err, 409, CodeStaleStep)
	steps := e.steps(t, req.ID)
	if steps[0].Status != store.PermohonanStepStatusWAITING || steps[1].Status != store.PermohonanStepStatusWAITING ||
		e.commands(t) != 0 || e.activities(t) != before || e.applier.count() != 0 {
		t.Fatalf("steps %+v: a stale decision changed something", steps)
	}
}

// AC29: step 1 is decided and step 2 is active. A new key that names step 1 again is 409 STALE_STEP, whoever sends it.
// A check of "order greater than the current step" would let this pass (tobp2-r1-r1-s31-F2).
func TestDecideEarlierStepIsStale_AC29(t *testing.T) {
	e := newDecideEnv(t)
	req := e.submit(t, "k-create", jan18)
	if _, err := e.decideAs(e.mgr, req.ID, 1, approval.DecisionApprove, "k-step-1"); err != nil {
		t.Fatal(err)
	}
	commands, activities := e.commands(t), e.activities(t)

	_, err := e.decideAs(e.mgr, req.ID, 1, approval.DecisionApprove, "k-step-1-again")
	appError(t, err, 409, CodeStaleStep)
	steps := e.steps(t, req.ID)
	if steps[0].Status != store.PermohonanStepStatusAPPROVED || steps[1].Status != store.PermohonanStepStatusWAITING ||
		e.request(t, req.ID).Status != store.PermohonanStatusPENDING {
		t.Fatalf("steps %+v: the stale decision changed something", steps)
	}
	if e.commands(t) != commands || e.activities(t) != activities || e.applier.count() != 0 {
		t.Fatal("a stale decision stores no command and no activity line, and applies nothing")
	}
}

// AC5, BR5: the requester never decides the own request, also when the requester holds the HR step key.
func TestDecideSelf_AC5(t *testing.T) {
	e := newDecideEnv(t)
	req := e.hrOnly(t, "k-create", jan18)
	self := auth.User{ID: "acc-emp1", Email: "acc-emp1@example.test", Perms: []string{hrStepKey, rbac.CompanyAccessAll}}
	_, err := e.decideAs(self, req.ID, 2, approval.DecisionApprove, "k-1")
	appError(t, err, 403, "")
	if e.steps(t, req.ID)[1].Status != store.PermohonanStepStatusWAITING || e.request(t, req.ID).Status != store.PermohonanStatusPENDING {
		t.Fatal("a self decision changed the request")
	}
}

// AC3, BR3: a holder of the queue key who is not the Atasan of the step gets 403.
func TestDecideWrongAtasan403_AC3(t *testing.T) {
	e := newDecideEnv(t)
	req := e.submit(t, "k-create", jan18)
	other := auth.User{ID: "acc-hr", Email: "acc-hr@example.test", Perms: []string{rbac.PermohonanApprove, rbac.CompanyAccessAll}}
	_, err := e.decideAs(other, req.ID, 1, approval.DecisionApprove, "k-1")
	appError(t, err, 403, "")
	// The Atasan without the queue key gets 403 too: the key opens the step, the stored employee decides it.
	noKey := auth.User{ID: "acc-mgr", Email: "acc-mgr@example.test", Perms: []string{rbac.CompanyAccessAll}}
	_, err = e.decideAs(noKey, req.ID, 1, approval.DecisionApprove, "k-2")
	appError(t, err, 403, "")
	if e.steps(t, req.ID)[0].Status != store.PermohonanStepStatusWAITING || e.commands(t) != 0 {
		t.Fatal("a wrong approver changed the request")
	}
}

// AC31: the step names the Atasan, the access of the Atasan is revoked, and the decision gets 404 with no change.
func TestDecideLostAccess404_AC31(t *testing.T) {
	e := newDecideEnv(t)
	req := e.submit(t, "k-create", jan18)
	lost := auth.User{ID: "acc-mgr", Email: "acc-mgr@example.test", Perms: []string{rbac.PermohonanApprove}}
	before := e.activities(t)
	_, err := e.decideAs(lost, req.ID, 1, approval.DecisionApprove, "k-1")
	appError(t, err, 404, CodeNotFound)
	steps := e.steps(t, req.ID)
	if steps[0].Status != store.PermohonanStepStatusWAITING || e.commands(t) != 0 || e.activities(t) != before || e.notices(t, "acc-hr") != 0 {
		t.Fatalf("steps %+v: a decision without company access changed something", steps)
	}
	// The access list gives the same answer as the all key.
	execSQL(t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ('acc-mgr', 'co1')`)
	if _, err := e.decideAs(lost, req.ID, 1, approval.DecisionApprove, "k-2"); err != nil {
		t.Fatalf("decision with the company on the list: %v", err)
	}
}

// AC29: the key of an approval is reused for a rejection of the same request: 409 and the approval stays.
func TestDecideKeyReuseOtherDecision_AC29(t *testing.T) {
	e := newDecideEnv(t)
	req := e.submit(t, "k-create", jan18)
	if _, err := e.decideAs(e.mgr, req.ID, 1, approval.DecisionApprove, "k-1"); err != nil {
		t.Fatal(err)
	}
	_, err := e.decideAs(e.mgr, req.ID, 1, approval.DecisionReject, "k-1")
	appError(t, err, 409, CodeIdempotencyConflict)
	steps := e.steps(t, req.ID)
	if steps[0].Status != store.PermohonanStepStatusAPPROVED || e.request(t, req.ID).Status != store.PermohonanStatusPENDING || e.commands(t) != 1 {
		t.Fatalf("steps %+v: the reuse changed the stored decision", steps)
	}
}

// AC29: the same key and body for request B: 409, and B stays PENDING with its steps unchanged.
func TestDecideKeyReuseOtherTarget_AC29(t *testing.T) {
	e := newDecideEnv(t)
	a := e.submit(t, "k-create-a", jan18)
	b := e.submit(t, "k-create-b", jan19)
	if _, err := e.decideAs(e.mgr, a.ID, 1, approval.DecisionApprove, "k-1"); err != nil {
		t.Fatal(err)
	}
	_, err := e.decideAs(e.mgr, b.ID, 1, approval.DecisionApprove, "k-1")
	appError(t, err, 409, CodeIdempotencyConflict)
	steps := e.steps(t, b.ID)
	if e.request(t, b.ID).Status != store.PermohonanStatusPENDING || steps[0].Status != store.PermohonanStepStatusWAITING || e.commands(t) != 1 {
		t.Fatalf("steps %+v: the reuse on another target changed request B", steps)
	}
}

// AC2: the notice counts per recipient. The tests fails when HR is told at submit or twice.
func TestDecideAtasanThenHR_AC2(t *testing.T) {
	e := newDecideEnv(t)
	req := e.submit(t, "k-create", jan18)
	if e.notices(t, "acc-mgr") != 1 || e.notices(t, "acc-hr") != 0 {
		t.Fatalf("at submit Atasan %d and HR %d, want 1 and 0", e.notices(t, "acc-mgr"), e.notices(t, "acc-hr"))
	}
	if _, err := e.decideAs(e.mgr, req.ID, 1, approval.DecisionApprove, "k-1"); err != nil {
		t.Fatal(err)
	}
	if e.notices(t, "acc-hr") != 1 || e.notices(t, "acc-mgr") != 1 {
		t.Fatalf("after approval HR %d and Atasan %d, want 1 and 1", e.notices(t, "acc-hr"), e.notices(t, "acc-mgr"))
	}
	if _, err := e.decideAs(e.mgr, req.ID, 1, approval.DecisionApprove, "k-1"); err != nil {
		t.Fatal(err)
	}
	if e.notices(t, "acc-hr") != 1 {
		t.Fatalf("after the replay HR has %d notices, want 1", e.notices(t, "acc-hr"))
	}
	if e.notices(t, "acc-emp1") != 0 {
		t.Fatal("the requester got a notice before the end of the request")
	}
}

// An intermediate approval opens the next step with a due time and never calls the applier.
func TestDecideIntermediateNoApplier(t *testing.T) {
	e := newDecideEnv(t)
	req := e.submit(t, "k-create", jan18)
	got, err := e.decideAs(e.mgr, req.ID, 1, approval.DecisionApprove, "k-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Request.Status != store.PermohonanStatusPENDING || !got.Request.CurrentStepOrder.Valid || got.Request.CurrentStepOrder.Int32 != 2 {
		t.Fatalf("request %+v, want PENDING with current step 2", got.Request)
	}
	steps := got.Steps
	if steps[0].Status != store.PermohonanStepStatusAPPROVED || steps[0].DecidedByAccountID.String != "acc-mgr" || steps[0].DecidedStepOrder.Int32 != 1 ||
		!steps[1].ActivatedAt.Valid || !steps[1].DueAt.Valid {
		t.Fatalf("steps %+v, want step 1 APPROVED by the Atasan and step 2 activated with a due time", steps)
	}
	if want := e.svc.Now().Add(stepLimitHr * time.Hour); !steps[1].DueAt.Time.Equal(want.Truncate(time.Millisecond)) {
		t.Fatalf("due %v, want %v: the limit of the step", steps[1].DueAt.Time, want)
	}
	if e.applier.count() != 0 || len(e.ledger2.released) != 0 {
		t.Fatal("an intermediate approval called the applier or the ledger")
	}
}

// The last approval calls the applier once, with the approved header and the actor, also after a replay.
func TestDecideFinalAppliesOnce(t *testing.T) {
	e := newDecideEnv(t)
	req := e.submit(t, "k-create", jan18)
	if _, err := e.decideAs(e.mgr, req.ID, 1, approval.DecisionApprove, "k-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.decideAs(e.hr, req.ID, 2, approval.DecisionApprove, "k-2"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.decideAs(e.hr, req.ID, 2, approval.DecisionApprove, "k-2"); err != nil {
		t.Fatal(err)
	}
	if e.applier.count() != 1 || e.applier.calls[0].ID != req.ID || e.applier.calls[0].Status != store.PermohonanStatusAPPROVED || e.applier.actors[0] != "acc-hr" {
		t.Fatalf("applier calls %+v actors %v, want one call for the approved request by acc-hr", e.applier.calls, e.applier.actors)
	}
	if e.request(t, req.ID).CurrentStepOrder.Valid {
		t.Fatal("an approved request keeps a current step")
	}
}

// BR8: the applier fails, so the whole decision rolls back: the step, the status, the notices, the activity, and the command.
func TestDecideActivityRow_AC22(t *testing.T) {
	e := newDecideEnv(t)
	req := e.hrOnly(t, "k-create", jan18)
	before := e.activities(t)

	e.applier.err = context.DeadlineExceeded
	if _, err := e.decideAs(e.hr, req.ID, 2, approval.DecisionApprove, "k-1"); err == nil {
		t.Fatal("a failed applier gave no error")
	}
	if e.activities(t) != before || e.commands(t) != 0 || e.notices(t, "acc-emp1") != 0 ||
		e.request(t, req.ID).Status != store.PermohonanStatusPENDING || e.steps(t, req.ID)[1].Status != store.PermohonanStepStatusWAITING {
		t.Fatal("a failed decision left a row behind")
	}

	e.applier.err = nil
	if _, err := e.decideAs(e.hr, req.ID, 2, approval.DecisionApprove, "k-1"); err != nil {
		t.Fatal(err)
	}
	if e.activities(t) != before+1 {
		t.Fatalf("%d activity rows, want %d: one row after the commit", e.activities(t), before+1)
	}
}

// AC22, S02: the activity line is part of the decision transaction. The last write, the command row, fails after the
// applier and the audit succeeded. The request is PENDING again and the audit line is gone. A trigger of this test
// refuses the insert of a command; the cleanup removes it (tobp2-r1-r1-s32-F2).
func TestDecideRollsBackTheAuditWhenTheCommandWriteFails_AC22(t *testing.T) {
	e := newDecideEnv(t)
	req := e.hrOnly(t, "k-create", jan18)
	before := e.activities(t)

	// The trigger refuses the command with the code TD001 only when this transaction already wrote an audit line. An
	// order that writes the command first finds no line and lets the insert pass, so the test fails then
	// (tobp2-r2-r2-s11-F2).
	execSQL(t, e.pool, `CREATE FUNCTION test_refuse_command() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF EXISTS (SELECT 1 FROM logging_activities WHERE xmin::text::bigint = txid_current() % 4294967296) THEN
				RAISE EXCEPTION 'test: the command write is refused' USING ERRCODE = 'TD001';
			END IF;
			RETURN NEW;
		END $$`)
	execSQL(t, e.pool, `CREATE TRIGGER test_refuse_command BEFORE INSERT ON permohonan_commands FOR EACH ROW EXECUTE FUNCTION test_refuse_command()`)
	installed := true
	drop := func() {
		if installed {
			execSQL(t, e.pool, `DROP TRIGGER test_refuse_command ON permohonan_commands`)
			execSQL(t, e.pool, `DROP FUNCTION test_refuse_command()`)
			installed = false
		}
	}
	t.Cleanup(drop)

	_, err := e.decideAs(e.hr, req.ID, 2, approval.DecisionApprove, "k-1")
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "TD001" {
		t.Fatalf("error %v, want the TD001 refusal of the command write after the audit line", err)
	}
	if e.applier.count() != 1 {
		t.Fatalf("%d applier calls, want 1: the failure must come after the applier", e.applier.count())
	}
	if e.activities(t) != before || e.commands(t) != 0 || e.notices(t, "acc-emp1") != 0 ||
		e.request(t, req.ID).Status != store.PermohonanStatusPENDING || e.steps(t, req.ID)[1].Status != store.PermohonanStepStatusWAITING {
		t.Fatal("a failed command write left an audit line, a notice, or a changed request behind")
	}

	drop()
	if _, err := e.decideAs(e.hr, req.ID, 2, approval.DecisionApprove, "k-1"); err != nil {
		t.Fatal(err)
	}
	if e.activities(t) != before+1 {
		t.Fatalf("%d activity rows, want %d: one row after the retry commits", e.activities(t), before+1)
	}
}

// The requester gets one notice at the end of the request, for an approval and for a rejection.
func TestDecideNotifiesRequester(t *testing.T) {
	e := newDecideEnv(t)
	rejected := e.submit(t, "k-create-b", jan19)
	approved := e.hrOnly(t, "k-create-a", jan18)
	if _, err := e.decideAs(e.hr, approved.ID, 2, approval.DecisionApprove, "k-1"); err != nil {
		t.Fatal(err)
	}
	if e.notices(t, "acc-emp1") != 1 {
		t.Fatalf("%d requester notices after an approval, want 1", e.notices(t, "acc-emp1"))
	}
	if _, err := e.decideAs(e.mgr, rejected.ID, 1, approval.DecisionReject, "k-2"); err != nil {
		t.Fatal(err)
	}
	if e.notices(t, "acc-emp1") != 2 {
		t.Fatalf("%d requester notices after a rejection, want 2", e.notices(t, "acc-emp1"))
	}
}

// A rejection ends the request, closes the later steps, releases the claims and the hold, and never calls the applier.
func TestDecideRejectReleasesClaimsAndHold(t *testing.T) {
	e := newDecideEnv(t)
	req := e.submit(t, "k-create", jan18)
	got, err := e.decideAs(e.mgr, req.ID, 1, approval.DecisionReject, "k-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Request.Status != store.PermohonanStatusREJECTED || got.Request.CurrentStepOrder.Valid || !got.Request.DecidedAt.Valid {
		t.Fatalf("request %+v, want REJECTED with no current step and a decided time", got.Request)
	}
	if got.Steps[0].Status != store.PermohonanStepStatusREJECTED || got.Steps[1].Status != store.PermohonanStepStatusCANCELLED {
		t.Fatalf("steps %+v, want REJECTED then CANCELLED", got.Steps)
	}
	if n := e.count(t, `SELECT count(*) FROM permohonan_day_claims WHERE request_id = $1 AND released_at IS NULL`, req.ID); n != 0 {
		t.Fatalf("%d live claims, want 0", n)
	}
	if len(e.ledger2.released) != 1 || e.ledger2.released[0] != req.ID || e.applier.count() != 0 {
		t.Fatalf("released %v and %d applier calls, want one release and no applier call", e.ledger2.released, e.applier.count())
	}
	if e.notices(t, "acc-hr") != 0 {
		t.Fatal("HR got a notice for a rejected request")
	}
}

// A decision on a request that is no longer PENDING with a new key is 409 CONFLICT.
func TestDecideAfterFinalNewKey409(t *testing.T) {
	e := newDecideEnv(t)
	req := e.hrOnly(t, "k-create", jan18)
	if _, err := e.decideAs(e.hr, req.ID, 2, approval.DecisionApprove, "k-1"); err != nil {
		t.Fatal(err)
	}
	_, err := e.decideAs(e.hr2, req.ID, 2, approval.DecisionReject, "k-2")
	appError(t, err, 409, CodeConflict)
	if e.request(t, req.ID).Status != store.PermohonanStatusAPPROVED {
		t.Fatal("a late decision changed an approved request")
	}
}

// waitWhileHeld runs the decision while another transaction holds a lock and checks that the decision waits for it.
func waitWhileHeld(t *testing.T, e *decideEnv, hold func(ctx context.Context, tx pgx.Tx) error, decide func() error) {
	t.Helper()
	waitWhileHeldOn(t, e, "", hold, decide)
}

// waitWhileHeldOn is waitWhileHeld that also names the waiter. When waitingQuery is not empty, the decision must be
// blocked by the holder in a statement whose text holds waitingQuery (for example "name: LockPendingRequest "). A
// decision that skipped that lock and stopped later at another statement fails here (tobp2-r1-r1-s32-F1).
func waitWhileHeldOn(t *testing.T, e *decideEnv, waitingQuery string, hold func(ctx context.Context, tx pgx.Tx) error, decide func() error) {
	t.Helper()
	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := hold(ctx, tx); err != nil {
		t.Fatal(err)
	}
	var holderPID int
	if err := tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&holderPID); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- decide() }()
	if waitingQuery == "" {
		select {
		case err := <-done:
			t.Fatalf("the decision ended (%v) while the lock was held", err)
		case <-time.After(300 * time.Millisecond):
		}
	} else {
		deadline := time.Now().Add(10 * time.Second)
		for {
			select {
			case err := <-done:
				t.Fatalf("the decision ended (%v) while the lock was held", err)
			default:
			}
			rows, err := e.pool.Query(ctx, `SELECT query FROM pg_stat_activity WHERE $1::int = ANY(pg_blocking_pids(pid))`, holderPID)
			if err != nil {
				t.Fatal(err)
			}
			queries, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil {
				t.Fatal(err)
			}
			if len(queries) > 0 {
				for _, q := range queries {
					if !strings.Contains(q, waitingQuery) {
						t.Fatalf("the decision waits in %q, want a statement that holds %q", q, waitingQuery)
					}
				}
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("no statement waited for the holder")
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("the decision after the lock was released: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the decision is still blocked after the lock was released")
	}
}

// BR24, flow.md rule 0: the decision waits for the command-key lock of its own key.
func TestDecideHeldCommandKeyLock(t *testing.T) {
	e := newDecideEnv(t)
	req := e.submit(t, "k-create", jan18)
	waitWhileHeld(t, e,
		func(ctx context.Context, tx pgx.Tx) error {
			return store.New(tx).LockCommandKey(ctx, commandKey("acc-mgr", scopeDecision, "k-1"))
		},
		func() error {
			_, err := e.decideAs(e.mgr, req.ID, 1, approval.DecisionApprove, "k-1")
			return err
		})
}

// BR24: the decision waits for the header lock of its request.
func TestDecideHeldHeaderLock(t *testing.T) {
	e := newDecideEnv(t)
	req := e.submit(t, "k-create", jan18)
	waitWhileHeldOn(t, e, "name: LockPendingRequest :one",
		func(ctx context.Context, tx pgx.Tx) error {
			_, err := store.New(tx).LockPendingRequest(ctx, req.ID)
			return err
		},
		func() error {
			_, err := e.decideAs(e.mgr, req.ID, 1, approval.DecisionApprove, "k-1")
			return err
		})
}
