package permohonan

// DB tests of the sick chain re-check at approval (plan T86, CI probe C5, BR13, AC30). The requests, the claims, the
// steps, and the locks are real. The approved days come from the real tables, through a reads wrapper. The sick type
// has the number 3 (newEnv, user decision Q1 of 2026-12-25). Mon 2027-01-18 is day 1, Tue 2027-01-19 is day 2, and
// Wed 2027-01-20 is day 3.

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
)

var jan20 = day(2027, time.January, 20)

// dbApprovedReads answers ApprovedDates from the database. The rest stays the fake of newEnv.
type dbApprovedReads struct {
	fakeReads
	d dbtx
}

func (r dbApprovedReads) ApprovedDates(ctx context.Context, employeeID, typeID string, from, to time.Time) ([]time.Time, error) {
	return newSQLReads(r.d, nil, nil).ApprovedDates(ctx, employeeID, typeID, from, to)
}

func (r dbApprovedReads) ApprovedBounds(ctx context.Context, employeeID, typeID string) (time.Time, time.Time, bool, error) {
	return newSQLReads(r.d, nil, nil).ApprovedBounds(ctx, employeeID, typeID)
}

func newChainEnv(t *testing.T) *decideEnv {
	t.Helper()
	e := newDecideEnv(t)
	fake := fakeReads{
		employee: employeeFacts{ID: e.emp1, CompanyID: e.company, Active: true, Gender: "FEMALE"},
		zone:     time.UTC, deadline: 7, open: map[openKey]bool{},
	}
	e.svc.readsFor = func(d dbtx) validationReads { return dbApprovedReads{fakeReads: fake, d: d} }
	// The HR step is the current step of every request, so one HR decision approves it.
	delete(e.atasan, e.emp1)
	return e
}

// submitSick files a sick request of one day for emp1, with a file when withFile is true.
func (e *decideEnv) submitSick(t *testing.T, key string, date time.Time, withFile bool) store.PermohonanRequest {
	t.Helper()
	form := e.fixedForm(timeOff(typeSick, date, time.Time{}, store.PermohonanDayPartFULL))
	if withFile {
		form.Attachments = []attachmentInput{pdfFile()}
	}
	got, err := e.svc.Create(e.ctx, e.in(key, form))
	if err != nil {
		t.Fatal(err)
	}
	return got.Request
}

func (e *decideEnv) wantPending(t *testing.T, id string) {
	t.Helper()
	row := e.request(t, id)
	if row.Status != store.PermohonanStatusPENDING || !row.CurrentStepOrder.Valid || row.CurrentStepOrder.Int32 != 2 {
		t.Fatalf("request %+v, want PENDING on step 2", row)
	}
	var waiting int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM permohonan_steps WHERE request_id = $1 AND status = 'WAITING'`, id).Scan(&waiting); err != nil || waiting != 1 {
		t.Fatalf("%d waiting steps, %v, want 1", waiting, err)
	}
}

// submitSickDays files the sick requests of days 1 to 3, with no file.
func (e *decideEnv) submitSickDays(t *testing.T) []store.PermohonanRequest {
	t.Helper()
	return []store.PermohonanRequest{e.submitSick(t, "k-d1", jan18, false), e.submitSick(t, "k-d2", jan19, false), e.submitSick(t, "k-d3", jan20, false)}
}

// AC30: days 1 to 3 wait side by side with no file. The first two approvals pass (chain 1 and 2, below the number 3). The
// third one sees the chain of 3 and answers 422 ATTACHMENT_REQUIRED, in both arrival orders.
func TestSickChainApprovalBothOrders_AC30(t *testing.T) {
	for _, tc := range []struct {
		name  string
		order []int // index into the three requests, in the order of approval
	}{{"day 1 first", []int{0, 1, 2}}, {"day 3 first", []int{2, 1, 0}}} {
		t.Run(tc.name, func(t *testing.T) {
			e := newChainEnv(t)
			reqs := e.submitSickDays(t)
			for i, idx := range tc.order[:2] {
				if _, err := e.decideAs(e.hr, reqs[idx].ID, 2, approval.DecisionApprove, "k-first-"+string(rune('a'+i))); err != nil {
					t.Fatalf("approval %d: %v", i+1, err)
				}
			}
			last := reqs[tc.order[2]]
			_, err := e.decideAs(e.hr, last.ID, 2, approval.DecisionApprove, "k-later")
			appError(t, err, 422, CodeAttachmentRequired)
			e.wantPending(t, last.ID)
			if e.applier.count() != 2 {
				t.Fatalf("applier calls %d, want 2: the refused approval applies nothing", e.applier.count())
			}
		})
	}
}

// BR13, AC30: the file check runs at every approval, not only at the last one. With the flow Atasan then HR, the third
// sick day has no file and the chain is 3. The approval of the Atasan answers 422 ATTACHMENT_REQUIRED, step 1 stays
// WAITING, and the HR step has not started (tobp2-r1-r1-s24-F1).
func TestSickChainChecksTheAtasanApproval_BR13(t *testing.T) {
	e := newChainEnv(t)
	e.atasan[e.emp1] = "mgr" // newChainEnv removed the Atasan; this test needs the flow Atasan, then HR
	reqs := e.submitSickDays(t)
	d3 := reqs[2]

	// Days 1 and 2: the chain is 1 and 2 while day 3 waits, so both steps pass.
	for i, d := range reqs[:2] {
		if _, err := e.decideAs(e.mgr, d.ID, 1, approval.DecisionApprove, "k-atasan-"+string(rune('a'+i))); err != nil {
			t.Fatalf("day %d Atasan approval: %v", i+1, err)
		}
		if _, err := e.decideAs(e.hr, d.ID, 2, approval.DecisionApprove, "k-hr-"+string(rune('a'+i))); err != nil {
			t.Fatalf("day %d HR approval: %v", i+1, err)
		}
		if e.request(t, d.ID).Status != store.PermohonanStatusAPPROVED {
			t.Fatalf("day %d must be APPROVED", i+1)
		}
	}

	// Day 3: the Atasan approval is refused. Nothing moves on.
	commands, activities := e.commands(t), e.activities(t)
	_, err := e.decideAs(e.mgr, d3.ID, 1, approval.DecisionApprove, "k-d3-atasan")
	appError(t, err, 422, CodeAttachmentRequired)
	row := e.request(t, d3.ID)
	if row.Status != store.PermohonanStatusPENDING || !row.CurrentStepOrder.Valid || row.CurrentStepOrder.Int32 != 1 {
		t.Fatalf("request %+v, want PENDING on step 1", row)
	}
	steps := e.steps(t, d3.ID)
	if len(steps) != 2 || steps[0].Status != store.PermohonanStepStatusWAITING || steps[1].Status != store.PermohonanStepStatusWAITING || steps[1].ActivatedAt.Valid {
		t.Fatalf("steps %+v, want step 1 WAITING and step 2 not activated", steps)
	}
	if e.commands(t) != commands || e.activities(t) != activities {
		t.Fatal("a refused approval stores no command and no activity line")
	}
}

// AC30: the later request has its file, so the re-check passes after the earlier request is approved.
func TestSickChainLaterHasFilePasses_AC30(t *testing.T) {
	e := newChainEnv(t)
	d1 := e.submitSick(t, "k-d1", jan18, false)
	d2 := e.submitSick(t, "k-d2", jan19, false)
	d3 := e.submitSick(t, "k-d3", jan20, true)
	// Days 1 and 2 have no file: they are approved first, while the chain is 1 and 2.
	for i, d := range []store.PermohonanRequest{d1, d2} {
		if _, err := e.decideAs(e.hr, d.ID, 2, approval.DecisionApprove, "k-"+string(rune('a'+i))); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.decideAs(e.hr, d3.ID, 2, approval.DecisionApprove, "k-3"); err != nil {
		t.Fatalf("day 3 with a file: %v", err)
	}
}

// AC30: three approvals at once. The employee lock puts one after the other, so the last one sees the chain of 3 and
// at most two pass without a file.
func TestSickChainConcurrentApprove_AC30(t *testing.T) {
	e := newChainEnv(t)
	reqs := e.submitSickDays(t)
	errs := make([]error, len(reqs))
	var wg sync.WaitGroup
	for i := range reqs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = e.decideAs(e.hr, reqs[i].ID, 2, approval.DecisionApprove, "k-"+reqs[i].ID)
		}()
	}
	wg.Wait()
	ok := 0
	for i, err := range errs {
		if err == nil {
			ok++
			continue
		}
		appError(t, err, 422, CodeAttachmentRequired)
		e.wantPending(t, reqs[i].ID)
	}
	if ok != 2 {
		t.Fatalf("%d approvals passed (%v), want exactly 2", ok, errs)
	}
	if e.applier.count() != 2 {
		t.Fatalf("applier calls %d, want 2", e.applier.count())
	}
}

// BR13, top1-s1-F8: a missing file is 422 and the request stays PENDING with its step, claims, and no stored command.
func TestSickChainMissingAttachmentIs422Pending(t *testing.T) {
	e := newChainEnv(t)
	reqs := e.submitSickDays(t)
	d3 := reqs[2]
	for i, d := range reqs[:2] {
		if _, err := e.decideAs(e.hr, d.ID, 2, approval.DecisionApprove, "k-"+string(rune('a'+i))); err != nil {
			t.Fatal(err)
		}
	}
	commands, activities := e.commands(t), e.activities(t)

	_, err := e.decideAs(e.hr, d3.ID, 2, approval.DecisionApprove, "k-3")
	appError(t, err, 422, CodeAttachmentRequired)

	e.wantPending(t, d3.ID)
	if e.commands(t) != commands || e.activities(t) != activities {
		t.Fatal("a refused approval stored a command or an activity line")
	}
	if n := e.count(t, `SELECT count(*) FROM permohonan_day_claims WHERE request_id = $1 AND released_at IS NULL`, d3.ID); n != 1 {
		t.Fatalf("%d live claims, want 1: the request keeps its day", n)
	}
}

// A rejection needs no file, whatever the chain is.
func TestSickChainRejectNeedsNoFile(t *testing.T) {
	e := newChainEnv(t)
	reqs := e.submitSickDays(t)
	for i, d := range reqs[:2] {
		if _, err := e.decideAs(e.hr, d.ID, 2, approval.DecisionApprove, "k-"+string(rune('a'+i))); err != nil {
			t.Fatal(err)
		}
	}
	got, err := e.decideAs(e.hr, reqs[2].ID, 2, approval.DecisionReject, "k-3")
	if err != nil {
		t.Fatal(err)
	}
	if got.Request.Status != store.PermohonanStatusREJECTED {
		t.Fatalf("status %s, want REJECTED", got.Request.Status)
	}
}

// A kind other than TIME_OFF and a type with no attachment rule pass with no employee lock and no file.
func TestSickChainAnnualNeedsNoFile(t *testing.T) {
	e := newChainEnv(t)
	req := e.submit(t, "k-create", jan18)
	if _, err := e.decideAs(e.hr, req.ID, 2, approval.DecisionApprove, "k-1"); err != nil {
		t.Fatal(err)
	}
}

// flow.md rule 0a: the approval of a request with an attachment rule waits for the employee lock of permohonan.
func TestSickChainHeldEmployeeLock(t *testing.T) {
	e := newChainEnv(t)
	req := e.submitSick(t, "k-d1", jan18, false)
	waitWhileHeld(t, e,
		func(ctx context.Context, tx pgx.Tx) error {
			return store.New(tx).LockEmployeeRequests(ctx, e.emp1)
		},
		func() error {
			_, err := e.decideAs(e.hr, req.ID, 2, approval.DecisionApprove, "k-1")
			return err
		})
}
