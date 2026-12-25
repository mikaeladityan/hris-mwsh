package overtime

import (
	"context"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approvalinbox"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Service tests of the order lifecycle (plan T56, probe C6). They run on the real test Postgres (CI only in this sprint).
// The fixture is in service_lifecycle_fixture_test.go. The clock is Monday 2027-03-01. Orders lie in the week of 2027-03-08.

// AC6, BR4: Reffy accepts an APPROVED order: ACTIVE with the time and the account. She declines another: DECLINED with the
// DECLINE command row, which holds the time (data.md → gap note 2).
func TestOrderAcceptDecline_AC6(t *testing.T) {
	e := newLifeEnv(t)

	o := e.approvedOrder(tue, "18:00", "22:00")
	if o.Status != "APPROVED" {
		t.Fatalf("status after approval = %s", o.Status)
	}
	got, err := e.svc.AcceptOrder(e.ctx, e.reffy(), CommandInput{OrderID: o.ID, ExpectedVersion: o.RowVersion, Key: newKey()})
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	if got.Status != "ACTIVE" || !got.AcceptedAt.Valid || got.AcceptedByAccountID.String != e.empAcc || got.RowVersion != o.RowVersion+1 {
		t.Fatalf("accepted order = %+v", got)
	}

	d := e.approvedOrder(wed, "18:00", "22:00")
	declined, err := e.svc.DeclineOrder(e.ctx, e.reffy(), DeclineInput{CommandInput: CommandInput{OrderID: d.ID, ExpectedVersion: d.RowVersion, Key: newKey()}})
	if err != nil || declined.Status != "DECLINED" {
		t.Fatalf("decline = %+v, %v", declined, err)
	}
	if e.commandCount(OperationDecline, d.ID) != 1 || e.commandCount(OperationAccept, o.ID) != 1 {
		t.Fatal("the command rows are missing")
	}
}

// A8: a decline with a note stores the note on the order. A decline without a note stores NULL. The same key with another
// note replays the first result and keeps the first note.
func TestOrderDeclineStoresNote_A8(t *testing.T) {
	e := newLifeEnv(t)

	withNote := e.approvedOrder(tue, "18:00", "22:00")
	in := DeclineInput{CommandInput: CommandInput{OrderID: withNote.ID, ExpectedVersion: withNote.RowVersion, Key: newKey()}, Note: "Ada acara keluarga"}
	declined, err := e.svc.DeclineOrder(e.ctx, e.reffy(), in)
	if err != nil || declined.Status != "DECLINED" {
		t.Fatalf("decline = %+v, %v", declined, err)
	}
	if !declined.DeclineNote.Valid || declined.DeclineNote.String != "Ada acara keluarga" {
		t.Fatalf("decline note = %+v", declined.DeclineNote)
	}

	// tobo-r1-s25-F1: the same key with the same note is a replay. The same key with another note is a changed payload
	// (409 IDEMPOTENCY_CONFLICT, S11). Both keep the first note and the single activity line.
	again, err := e.svc.DeclineOrder(e.ctx, e.reffy(), in)
	if err != nil || again.DeclineNote.String != "Ada acara keluarga" || again.RowVersion != declined.RowVersion {
		t.Fatalf("replay = %+v, %v", again, err)
	}
	in.Note = "Alasan lain"
	_, err = e.svc.DeclineOrder(e.ctx, e.reffy(), in)
	appError(t, err, http.StatusConflict, CodeIdempotencyConflict)
	if got := e.order(withNote.ID); got.DeclineNote.String != "Ada acara keluarga" || got.RowVersion != declined.RowVersion {
		t.Fatalf("stored note after the attempts = %+v, version %d", got.DeclineNote, got.RowVersion)
	}
	if n := e.commandCount(OperationDecline, withNote.ID); n != 1 {
		t.Fatalf("decline commands = %d, want 1", n)
	}
	var lines int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM logging_activities WHERE description LIKE $1`,
		"Menolak%"+withNote.Reference+"%").Scan(&lines); err != nil || lines != 1 {
		t.Fatalf("activity lines = %d, %v; want 1", lines, err)
	}

	noNote := e.approvedOrder(wed, "18:00", "22:00")
	plain, err := e.svc.DeclineOrder(e.ctx, e.reffy(), DeclineInput{CommandInput: CommandInput{OrderID: noNote.ID, ExpectedVersion: noNote.RowVersion, Key: newKey()}})
	if err != nil || plain.Status != "DECLINED" {
		t.Fatalf("decline without note = %+v, %v", plain, err)
	}
	if plain.DeclineNote.Valid {
		t.Fatalf("a decline without a note stored %+v", plain.DeclineNote)
	}
}

// S11: the same accept key replays the first result and writes once. The same key with another version is 409.
func TestOrderAcceptReplay(t *testing.T) {
	e := newLifeEnv(t)
	o := e.approvedOrder(tue, "18:00", "22:00")
	in := CommandInput{OrderID: o.ID, ExpectedVersion: o.RowVersion, Key: newKey()}
	if _, err := e.svc.AcceptOrder(e.ctx, e.reffy(), in); err != nil {
		t.Fatalf("accept: %v", err)
	}
	again, err := e.svc.AcceptOrder(e.ctx, e.reffy(), in)
	if err != nil || again.Status != "ACTIVE" || again.RowVersion != o.RowVersion+1 {
		t.Fatalf("replay = %+v, %v", again, err)
	}
	if e.commandCount(OperationAccept, o.ID) != 1 {
		t.Fatal("a replay wrote a second command")
	}
	in.ExpectedVersion++
	_, err = e.svc.AcceptOrder(e.ctx, e.reffy(), in)
	appError(t, err, http.StatusConflict, CodeIdempotencyConflict)
}

// AC7, AB6: another account gets 404 and the order stays. A PENDING order gives 409 ORDER_NOT_APPROVED to its employee.
func TestOrderAcceptForeign404_AC7(t *testing.T) {
	e := newLifeEnv(t)
	o := e.approvedOrder(tue, "18:00", "22:00")

	for name, actor := range map[string]Actor{"creator": e.ragel(), "boss": e.dimas()} {
		_, err := e.svc.AcceptOrder(e.ctx, actor, CommandInput{OrderID: o.ID, ExpectedVersion: o.RowVersion, Key: newKey()})
		if err == nil {
			t.Fatalf("%s accepted the order of Reffy", name)
		}
		appError(t, err, http.StatusNotFound, "")
		_, err = e.svc.DeclineOrder(e.ctx, actor, DeclineInput{CommandInput: CommandInput{OrderID: o.ID, ExpectedVersion: o.RowVersion, Key: newKey()}})
		appError(t, err, http.StatusNotFound, "")
	}
	if got := e.order(o.ID); got.Status != "APPROVED" || got.RowVersion != o.RowVersion {
		t.Fatalf("order changed: %+v", got)
	}

	pending := e.mustCreate(e.request(wed, "18:00", "22:00", ""))
	_, err := e.svc.AcceptOrder(e.ctx, e.reffy(), CommandInput{OrderID: pending.Order.ID, ExpectedVersion: pending.Order.RowVersion, Key: newKey()})
	appError(t, err, http.StatusConflict, CodeOrderNotApproved)
}

// AC5, BR2, AB2: Dimas decides step 1 through the queue source. Ragel, the creator, gets 403 SELF_DECISION. The same
// command key again answers the first result.
func TestOrderDecisionThroughSource_AC5(t *testing.T) {
	e := newLifeEnv(t)
	created := e.mustCreate(e.request(tue, "18:00", "22:00", ""))
	id := created.Order.ID

	err := e.decideAs(e.src, e.caller(e.leadAcc, e.lead, queueKey), id, true, 1, newKey())
	appError(t, err, http.StatusForbidden, CodeSelfDecision)
	// An Admin who created the order has every key and still gets 403. The account of the creator decides nothing.
	err = e.decideAs(e.src, e.caller(e.leadAcc, "", queueKey, hrStepKey), id, true, 1, newKey())
	appError(t, err, http.StatusForbidden, CodeSelfDecision)

	key := newKey()
	if err := e.decideAs(e.src, e.dimasCaller(), id, true, 1, key); err != nil {
		t.Fatalf("Dimas decides: %v", err)
	}
	if got := e.order(id); got.Status != "APPROVED" || got.CurrentStepOrder.Valid || !got.DecidedAt.Valid {
		t.Fatalf("order = %+v", got)
	}
	steps, err := store.New(e.pool).ListOrderSteps(context.Background(), id)
	if err != nil || steps[0].Status != "APPROVED" || steps[0].DecidedByAccountID.String != e.bossAcc || steps[0].Note.String != "Sesuai kebutuhan" {
		t.Fatalf("steps = %+v, %v", steps, err)
	}
	if err := e.decideAs(e.src, e.dimasCaller(), id, true, 1, key); err != nil {
		t.Fatalf("replay: %v", err)
	}
	if e.commandCount(OperationDecision, id) != 1 {
		t.Fatal("a replay wrote a second command")
	}
	err = e.decideAs(e.src, e.dimasCaller(), id, false, 1, key) // the same key, another body
	appError(t, err, http.StatusConflict, CodeIdempotencyConflict)
}

// AC5, S05: a rest-day order has an HR step after the Atasan. The queue key does not open it. The holder of the step key
// decides it. A caller of another company gets 404. A decision with an old step order gets 409.
func TestOrderHRStepOnlyKey_AC5(t *testing.T) {
	e := newLifeEnv(t)
	created := e.mustCreate(e.request(sat, "10:00", "14:00", "COMP_LEAVE"))
	id := created.Order.ID
	e.approve(e.dimasCaller(), id, 1)

	if got := e.order(id); got.Status != "PENDING" || got.CurrentStepOrder.Int32 != 2 {
		t.Fatalf("order after step 1 = %+v", got)
	}
	steps, _ := store.New(e.pool).ListOrderSteps(context.Background(), id)
	if steps[1].Status != "PENDING" || !steps[1].DueAt.Valid || !steps[1].ActivatedAt.Valid {
		t.Fatalf("step 2 = %+v", steps[1])
	}

	err := e.decideAs(e.src, e.dimasCaller(), id, true, 2, newKey()) // Dimas holds only the queue key
	appError(t, err, http.StatusForbidden, "")
	err = e.decideAs(e.src, e.dimasCaller(), id, true, 1, newKey()) // the step he decided already
	appError(t, err, http.StatusConflict, CodeAlreadyDecided)

	other := e.sintaCaller()
	other.AllCompanies, other.CompanyIDs = false, []string{e.company2}
	err = e.decideAs(e.src, other, id, true, 2, newKey()) // an HR item of company Y
	appError(t, err, http.StatusNotFound, "")

	// tobo-r1-s29-F1: the HR queue lists the order for a caller with access to its company, and hides it when the scope
	// moves to another company.
	if items, err := e.src.ListWaiting(e.ctx, e.pool, e.sintaCaller(), nil, 10); err != nil || !slices.ContainsFunc(items, func(i approvalinbox.Item) bool { return i.ID == id }) {
		t.Fatalf("HR queue = %v, %v; want the order %s", items, err, id)
	}
	if items, err := e.src.ListWaiting(e.ctx, e.pool, other, nil, 10); err != nil || slices.ContainsFunc(items, func(i approvalinbox.Item) bool { return i.ID == id }) {
		t.Fatalf("HR queue of company Y = %v, %v; want no %s", items, err, id)
	}

	if err := e.decideAs(e.src, e.sintaCaller(), id, true, 2, newKey()); err != nil {
		t.Fatalf("Sinta decides: %v", err)
	}
	if got := e.order(id); got.Status != "APPROVED" {
		t.Fatalf("status = %s", got.Status)
	}
}

// AC28, S05: a caller with no step and not the creator gets 404 on the detail and on the decision.
func TestSourceGetAndScope(t *testing.T) {
	e := newLifeEnv(t)
	created := e.mustCreate(e.request(tue, "18:00", "22:00", ""))
	id := created.Order.ID

	detail, err := e.src.Get(e.ctx, e.pool, e.dimasCaller(), id)
	if err != nil || detail.StepOrder != 1 || detail.Reason == "" || detail.Item.Kind != "OVERTIME_ORDER" || detail.Item.DueAt == nil {
		t.Fatalf("detail = %+v, %v", detail, err)
	}
	for name, c := range map[string]approvalinbox.Caller{
		"no step":       e.caller(e.empAcc, e.emp, queueKey),
		"other scope":   {AccountID: e.bossAcc, EmployeeID: e.boss, Permissions: []string{queueKey}, CompanyIDs: []string{e.company2}},
		"empty scope":   {AccountID: e.bossAcc, EmployeeID: e.boss, Permissions: []string{queueKey}},
		"hr key only":   e.sintaCaller(), // the key of step 2 does not make Sinta a party of step 1
		"no key at all": e.caller(e.sintaAcc, ""),
	} {
		if _, err := e.src.Get(e.ctx, e.pool, c, id); err == nil {
			t.Errorf("%s: Get answered", name)
		} else {
			appError(t, err, http.StatusNotFound, "")
		}
		appError(t, e.decideAs(e.src, c, id, true, 1, newKey()), http.StatusNotFound, "")
	}
	appError(t, e.decideAs(e.src, e.dimasCaller(), "missing", true, 1, newKey()), http.StatusNotFound, "")
	if got := e.order(id); got.Status != "PENDING" {
		t.Fatalf("order changed: %s", got.Status)
	}
}

// The waiting list: the queue order, the cursor, no duplicate, no gap, the count, and the cut by the caller.
func TestSourceListWaitingCursor(t *testing.T) {
	e := newLifeEnv(t)
	var ids []string
	for _, day := range []string{mon, tue, wed} {
		ids = append(ids, e.mustCreate(e.request(day, "18:00", "22:00", "")).Order.ID)
	}
	c := e.dimasCaller()

	first, err := e.src.ListWaiting(e.ctx, e.pool, c, nil, 2)
	if err != nil || len(first) != 2 {
		t.Fatalf("first page = %d, %v", len(first), err)
	}
	last := first[1].Position()
	second, err := e.src.ListWaiting(e.ctx, e.pool, c, &last, 2)
	if err != nil || len(second) != 1 {
		t.Fatalf("second page = %d, %v", len(second), err)
	}
	all := append(first, second...)
	seen := map[string]bool{}
	for n, item := range all {
		if seen[item.ID] || item.Kind != "OVERTIME_ORDER" || item.DueAt == nil {
			t.Fatalf("item %d = %+v", n, item)
		}
		seen[item.ID] = true
		if n > 0 && !all[n-1].Position().Precedes(item.Position()) {
			t.Fatalf("items %d and %d are not in the queue order", n-1, n)
		}
	}
	for _, id := range ids {
		if !seen[id] {
			t.Fatalf("order %s is not listed", id)
		}
	}
	if n, err := e.src.CountWaiting(e.ctx, e.pool, c); err != nil || n != 3 {
		t.Fatalf("count = %d, %v", n, err)
	}

	// The creator, an employee with no step, and a caller of another company see none (BR15).
	for name, who := range map[string]approvalinbox.Caller{
		"creator": e.caller(e.leadAcc, e.lead, queueKey),
		"other":   e.caller(e.empAcc, e.emp, queueKey),
		"scope":   {AccountID: e.bossAcc, EmployeeID: e.boss, Permissions: []string{queueKey}, CompanyIDs: []string{e.company2}},
	} {
		items, err := e.src.ListWaiting(e.ctx, e.pool, who, nil, 10)
		n, cerr := e.src.CountWaiting(e.ctx, e.pool, who)
		if err != nil || cerr != nil || len(items) != 0 || n != 0 {
			t.Errorf("%s: %d items, count %d, %v %v", name, len(items), n, err, cerr)
		}
	}

	// A decided order leaves the list.
	e.approve(c, ids[0], 1)
	if n, _ := e.src.CountWaiting(e.ctx, e.pool, c); n != 2 {
		t.Fatalf("count after a decision = %d", n)
	}
}

// AC27: the expiry job closed the order. A decision gives 409 and the order stays EXPIRED. A PENDING order whose window
// has started (the job has not run yet) gives 409 too.
func TestOrderDecisionAfterExpire409_AC27(t *testing.T) {
	e := newLifeEnv(t)
	created := e.mustCreate(e.request(tue, "18:00", "22:00", ""))
	id := created.Order.ID

	_, late := e.afterStart(created.Order)
	appError(t, e.decideAs(late, e.dimasCaller(), id, true, 1, newKey()), http.StatusConflict, CodeOrderStarted)

	q := store.New(e.pool)
	ctx := context.Background()
	at := pgTime(created.Order.WindowStart.Time.Add(time.Hour))
	if rows, err := q.ExpireOrder(ctx, store.ExpireOrderParams{ID: id, Now: at}); err != nil || rows != 1 {
		t.Fatalf("expire = %d, %v", rows, err)
	}
	if _, err := q.SkipOpenSteps(ctx, store.SkipOpenStepsParams{OrderID: id, Now: at}); err != nil {
		t.Fatalf("close steps: %v", err)
	}
	appError(t, e.decideAs(e.src, e.dimasCaller(), id, true, 1, newKey()), http.StatusConflict, CodeAlreadyDecided)
	if got := e.order(id); got.Status != "EXPIRED" {
		t.Fatalf("status = %s", got.Status)
	}
}

// AC20, BR17, top3-s2-F1: after the final approval the creator has one decision notice and the employee has one acceptance
// request. No other account has any. The same command key again leaves both counts at one.
func TestOrderNotifyOnFinalApproval_AC20(t *testing.T) {
	e := newLifeEnv(t)
	created := e.mustCreate(e.request(tue, "18:00", "22:00", ""))
	key := newKey()
	if err := e.decideAs(e.src, e.dimasCaller(), created.Order.ID, true, 1, key); err != nil {
		t.Fatalf("approve: %v", err)
	}
	check := func(when string) {
		t.Helper()
		if n := e.notices(e.leadAcc, titleDecision); n != 1 {
			t.Errorf("%s: creator decision notices = %d", when, n)
		}
		if n := e.notices(e.empAcc, titleAcceptanceRequest); n != 1 {
			t.Errorf("%s: employee acceptance requests = %d", when, n)
		}
		if n := e.allNotices(); n != 2 {
			t.Errorf("%s: notices of all accounts = %d, want 2", when, n)
		}
	}
	check("first call")
	if err := e.decideAs(e.src, e.dimasCaller(), created.Order.ID, true, 1, key); err != nil {
		t.Fatalf("replay: %v", err)
	}
	check("replay")
}

// BR17: after a rejection the creator has one decision notice and the employee none. A replay adds none. The employee is
// never asked to accept a rejected order. Steps that wait close.
func TestOrderNotifyOnRejection_BR17(t *testing.T) {
	e := newLifeEnv(t)
	created := e.mustCreate(e.request(sat, "10:00", "14:00", "COMP_LEAVE")) // two steps
	id := created.Order.ID
	key := newKey()
	// tobo-r1-s29-F2: the notice exists right after the first decision and the replay adds none.
	checkNotices := func(when string) {
		t.Helper()
		if n := e.notices(e.leadAcc, titleDecision); n != 1 {
			t.Errorf("%s: creator decision notices = %d, want 1", when, n)
		}
		if n := e.notices(e.empAcc, titleAcceptanceRequest); n != 0 {
			t.Errorf("%s: employee was asked to accept a rejected order: %d", when, n)
		}
		if n := e.allNotices(); n != 1 {
			t.Errorf("%s: notices of all accounts = %d, want 1", when, n)
		}
	}
	if err := e.decideAs(e.src, e.dimasCaller(), id, false, 1, key); err != nil {
		t.Fatalf("reject: %v", err)
	}
	checkNotices("after the first rejection")
	if err := e.decideAs(e.src, e.dimasCaller(), id, false, 1, key); err != nil {
		t.Fatalf("replay: %v", err)
	}
	checkNotices("after the replay")
	got := e.order(id)
	steps, _ := store.New(e.pool).ListOrderSteps(context.Background(), id)
	if got.Status != "REJECTED" || got.CurrentStepOrder.Valid || steps[0].Status != "REJECTED" || steps[1].Status != "SKIPPED" {
		t.Fatalf("order %s, steps %s and %s", got.Status, steps[0].Status, steps[1].Status)
	}
}

// AC18, BR14: the creator cancels with the version she saw. The status is CANCELLED, the steps close, and the activity
// row exists. This test makes no claim about the punch window: its reader is T60.
func TestOrderCancelCreatorBeforeStart_AC18(t *testing.T) {
	e := newLifeEnv(t)
	o := e.activeOrder(tue, "18:00", "22:00")

	got, err := e.svc.CancelOrder(e.ctx, e.ragel(), e.cancelInput(o))
	if err != nil || got.Status != "CANCELLED" || !got.CancelledAt.Valid || got.RowVersion != o.RowVersion+1 {
		t.Fatalf("cancel = %+v, %v", got, err)
	}
	var rows int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM logging_activities WHERE email = $1 AND description LIKE $2`,
		e.leadEmail, "Membatalkan%"+o.Reference+"%").Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("activity rows = %d, %v", rows, err)
	}

	pending := e.mustCreate(e.request(wed, "18:00", "22:00", "")) // PENDING also cancels, and its step closes
	if _, err := e.svc.CancelOrder(e.ctx, e.ragel(), e.cancelInput(pending.Order)); err != nil {
		t.Fatalf("cancel pending: %v", err)
	}
	steps, _ := store.New(e.pool).ListOrderSteps(context.Background(), pending.Order.ID)
	if steps[0].Status != "SKIPPED" {
		t.Fatalf("step = %s", steps[0].Status)
	}
	// tobo-r1-s30-F3: a failed read must fail the test, not look like an empty queue.
	items, err := e.src.ListWaiting(e.ctx, e.pool, e.dimasCaller(), nil, 10)
	if err != nil {
		t.Fatalf("ListWaiting: %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("a cancelled order is still in the queue: %d", len(items))
	}
}

// BR14, AB9: Admin, who is not the creator, gets 403. The creator who lost the key or acts as another account gets 403.
func TestOrderCancelNonCreatorAdmin403(t *testing.T) {
	e := newLifeEnv(t)
	o := e.mustCreate(e.request(tue, "18:00", "22:00", "")).Order

	admin := Actor{AccountID: e.sintaAcc, Scope: rbac.Scope{All: true}}
	in := CancelInput{CommandInput: CommandInput{OrderID: o.ID, ExpectedVersion: o.RowVersion, Key: newKey()}, HoldsCreateKey: true}
	_, err := e.svc.CancelOrder(e.ctx, admin, in)
	appError(t, err, http.StatusForbidden, "")

	noKey := e.cancelInput(o)
	noKey.HoldsCreateKey = false
	_, err = e.svc.CancelOrder(e.ctx, e.ragel(), noKey)
	appError(t, err, http.StatusForbidden, "")
	actAs := e.cancelInput(o)
	actAs.ActAs = true
	_, err = e.svc.CancelOrder(e.ctx, e.ragel(), actAs)
	appError(t, err, http.StatusForbidden, "")

	outside := Actor{AccountID: e.leadAcc, EmployeeID: e.lead, Scope: rbac.Scope{IDs: []string{e.company2}}}
	_, err = e.svc.CancelOrder(e.ctx, outside, e.cancelInput(o))
	appError(t, err, http.StatusNotFound, "")
	if got := e.order(o.ID); got.Status != "PENDING" {
		t.Fatalf("status = %s", got.Status)
	}
}

// AB9: an expected_version that is not the current one gives 409 STALE_VERSION, and the creator sees ACTIVE first.
func TestOrderCancelStaleVersion409(t *testing.T) {
	e := newLifeEnv(t)
	approved := e.approvedOrder(tue, "18:00", "22:00")
	if _, err := e.svc.AcceptOrder(e.ctx, e.reffy(), CommandInput{OrderID: approved.ID, ExpectedVersion: approved.RowVersion, Key: newKey()}); err != nil {
		t.Fatalf("accept: %v", err)
	}
	stale := e.cancelInput(approved) // carries the version before the accept
	_, err := e.svc.CancelOrder(e.ctx, e.ragel(), stale)
	appError(t, err, http.StatusConflict, CodeStaleVersion)
	if got := e.order(approved.ID); got.Status != "ACTIVE" {
		t.Fatalf("status = %s", got.Status)
	}
	// The accept followed by a cancel with the new version is valid.
	if _, err := e.svc.CancelOrder(e.ctx, e.ragel(), e.cancelInput(e.order(approved.ID))); err != nil {
		t.Fatalf("cancel after accept: %v", err)
	}
}

// BR14, flow §3 rule 3: after the window start a cancel gives 409.
func TestOrderCancelAfterStart409(t *testing.T) {
	e := newLifeEnv(t)
	o := e.activeOrder(tue, "18:00", "22:00")
	late, _ := e.afterStart(o)
	_, err := late.CancelOrder(e.ctx, e.ragel(), e.cancelInput(o))
	appError(t, err, http.StatusConflict, CodeOrderStarted)
	if got := e.order(o.ID); got.Status != "ACTIVE" {
		t.Fatalf("status = %s", got.Status)
	}
}

// AB9: an accept and a cancel with the same version race. One wins and the other gets 409 STALE_VERSION. The result is
// consistent: ACTIVE or CANCELLED, never both.
func TestOrderRaceAcceptCancel_AB9(t *testing.T) {
	e := newLifeEnv(t)
	o := e.approvedOrder(tue, "18:00", "22:00")

	errs := make([]error, 2)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, errs[0] = e.svc.AcceptOrder(e.ctx, e.reffy(), CommandInput{OrderID: o.ID, ExpectedVersion: o.RowVersion, Key: newKey()})
	}()
	go func() {
		defer wg.Done()
		_, errs[1] = e.svc.CancelOrder(e.ctx, e.ragel(), e.cancelInput(o))
	}()
	wg.Wait()

	wins := 0
	for _, err := range errs {
		if err == nil {
			wins++
			continue
		}
		appError(t, err, http.StatusConflict, CodeStaleVersion)
	}
	if wins != 1 {
		t.Fatalf("wins = %d, errors = %v", wins, errs)
	}
	// tobo-r1-s30-F1: the stored status is the result of the call that won, with one more version.
	want := "CANCELLED"
	if errs[0] == nil {
		want = "ACTIVE"
	}
	got := e.order(o.ID)
	if got.Status != want || got.RowVersion != o.RowVersion+1 {
		t.Fatalf("status %s version %d, want %s version %d (accept error %v, cancel error %v)", got.Status, got.RowVersion, want, o.RowVersion+1, errs[0], errs[1])
	}
}

// AB9, top2-s4-F8: two holders of the step key decide the same step at the same time with two command keys. One answers
// 200 and stores one decision. The other answers 409.
func TestOrderTwoApproversRace_AB9(t *testing.T) {
	e := newLifeEnv(t)
	created := e.mustCreate(e.request(sat, "10:00", "14:00", "COMP_LEAVE"))
	id := created.Order.ID
	e.approve(e.dimasCaller(), id, 1)

	callers := []approvalinbox.Caller{e.sintaCaller(), e.caller(e.sinta2, "", hrStepKey)}
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = e.decideAs(e.src, callers[i], id, true, 2, newKey())
		}()
	}
	wg.Wait()

	winner := -1
	for i, err := range errs {
		if err == nil {
			if winner >= 0 {
				t.Fatalf("two wins, errors = %v", errs)
			}
			winner = i
			continue
		}
		appError(t, err, http.StatusConflict, "")
	}
	if winner < 0 {
		t.Fatalf("no win, errors = %v", errs)
	}
	// tobo-r1-s30-F2: the stored decision and command carry the account of the winner, not any of the two.
	winnerAccount := callers[winner].AccountID
	var decided int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM overtime_order_steps WHERE order_id = $1 AND step_order = 2 AND status = 'APPROVED' AND decided_by_account_id = $2`,
		id, winnerAccount).Scan(&decided); err != nil || decided != 1 {
		t.Fatalf("stored decisions of the winner = %d, %v", decided, err)
	}
	var commands int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM overtime_commands WHERE operation = 'DECISION' AND target_id = $1 AND actor_account_id = $2`,
		id, winnerAccount).Scan(&commands); err != nil || commands != 1 {
		t.Fatalf("stored commands of the winner = %d, %v", commands, err)
	}
	var all int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM overtime_commands WHERE operation = 'DECISION' AND target_id = $1 AND actor_account_id = ANY($2)`,
		id, []string{e.sintaAcc, e.sinta2}).Scan(&all); err != nil || all != 1 {
		t.Fatalf("stored commands of both accounts = %d, %v; want 1", all, err)
	}
}
