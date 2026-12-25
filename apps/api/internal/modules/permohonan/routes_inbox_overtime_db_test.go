package permohonan

// The route tests of the two overtime order item routes of the queue (integration task: approvalinbox). They mount the
// real routes with the real Guard, the request validator, and the response validator of the spec. The overtime source is
// a fake: the real source has its tests in the module overtime, and internal/app tests the two together. CI only.

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approvalinbox"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const overtimeItemID = "00000000-0000-4000-8000-0000000000a1"

// detailOvertime is a source of the kind OVERTIME_ORDER. Get returns detail. Decide returns decidedDetail, so a handler that
// answers a decision with the old detail fails the body check. Both record the id that they received and the last caller.
type detailOvertime struct {
	fakeOvertime
	detail        approvalinbox.Detail
	decidedDetail approvalinbox.Detail
	err           error
	caller        approvalinbox.Caller
	decided       *approvalinbox.Decision
	gotID         string
	decidedID     string
}

func (d *detailOvertime) Get(_ context.Context, _ approvalinbox.DBTX, c approvalinbox.Caller, id string) (approvalinbox.Detail, error) {
	d.caller, d.gotID = c, id
	return d.detail, d.err
}

func (d *detailOvertime) Decide(_ context.Context, _ approvalinbox.DBTX, c approvalinbox.Caller, id string, in approvalinbox.Decision) (approvalinbox.Detail, error) {
	d.caller, d.decided, d.decidedID = c, &in, id
	return d.decidedDetail, d.err
}

func overtimeDetail() approvalinbox.Detail {
	start := time.Date(2027, 1, 20, 11, 0, 0, 0, time.UTC)
	name := "Dimas"
	step := 1
	return approvalinbox.Detail{
		Item:   approvalinbox.Item{Kind: kindOvertimeOrder, ID: overtimeItemID, Reference: "OT-0001", EmployeeID: emp1ID, SubmittedAt: start.Add(-48 * time.Hour)},
		Reason: "Tutup buku bulanan", StepOrder: 1,
		Order: &approvalinbox.OrderFields{
			EmployeeName: "Reffy", CreatedByName: "Ragel", Status: "PENDING", DayType: "WORKDAY", Compensation: "PAY",
			TimeZone: "Asia/Jakarta", WindowStart: start, WindowEnd: start.Add(4 * time.Hour), CurrentStepOrder: &step, CanDecide: true,
			Steps: []approvalinbox.OrderStep{{StepOrder: 1, ApproverKind: "ATASAN", ApproverName: &name, Status: "PENDING", DueAt: &start}},
		},
	}
}

// S01, T02: both routes answer 401 with no session, 403 without an overtime queue key, and 404 when no overtime source is
// registered. A holder of the key reads the item, and the body carries every field of the contract (the response
// validator of the spec checks the shape).
func TestPermohonanInboxOvertimeRoutes(t *testing.T) {
	e := newHRRouteEnv(t)
	plain := e.holder(t, "plain")
	permohonanOnly := e.holder(t, "permohonanonly", rbac.PermohonanApprove, rbac.PermohonanHrStepApprove)
	approver := e.holder(t, "otapprover", rbac.OvertimeOrderApprove)
	hr := e.holder(t, "othr", rbac.OvertimeHrStepApprove, allCompanies)

	itemPath := basePath + "/inbox/overtime-orders/" + overtimeItemID
	decidePath := itemPath + "/decisions"
	decision := decisionRequest(routeKey1, 1, "APPROVE")

	for _, token := range []string{"", plain, permohonanOnly} {
		want := http.StatusForbidden
		if token == "" {
			want = http.StatusUnauthorized
		}
		wantHTTP(t, e.do("GET", itemPath, token, nil), want, "")
		wantHTTP(t, e.do("POST", decidePath, token, decision), want, "")
	}

	// No source registered: the queue shows no overtime item, so the detail and the decision answer 404.
	e.svc.Inbox = approvalinbox.NewRegistry()
	wantHTTP(t, e.do("GET", itemPath, approver, nil), http.StatusNotFound, CodeNotFound)
	wantHTTP(t, e.do("POST", decidePath, approver, decision), http.StatusNotFound, CodeNotFound)

	rejected := overtimeDetail()
	rejected.Order.Status, rejected.Order.CanDecide, rejected.Order.CurrentStepOrder = "REJECTED", false, nil
	src := &detailOvertime{detail: overtimeDetail(), decidedDetail: rejected}
	if err := e.svc.Inbox.Register(src); err != nil {
		t.Fatal(err)
	}

	rec := e.do("GET", itemPath, approver, nil)
	wantHTTP(t, rec, http.StatusOK, "")
	var got contract.ResponsePermohonanInboxOvertimeOrder
	decodeData(t, rec, &got)
	if got.Id != overtimeItemID || got.Reference != "OT-0001" || got.EmployeeId != emp1ID || got.EmployeeName != "Reffy" || got.CreatedByName != "Ragel" ||
		got.Status != "PENDING" || got.DayType != "WORKDAY" || got.Compensation != "PAY" || got.Reason != "Tutup buku bulanan" || !got.CanDecide {
		t.Fatalf("body = %+v", got)
	}
	if got.TimeZone == nil || *got.TimeZone != "Asia/Jakarta" || got.CurrentStepOrder == nil || *got.CurrentStepOrder != 1 ||
		len(got.Steps) != 1 || got.Steps[0].DueAt == nil || got.Steps[0].ApproverName == nil || *got.Steps[0].ApproverName != "Dimas" {
		t.Fatalf("body = %+v", got)
	}
	if src.gotID != overtimeItemID {
		t.Fatalf("Get received the id %q, want the id of the URL %q", src.gotID, overtimeItemID)
	}
	// The caller comes from the token, never from the request (S10): the key holder is the account of the token.
	if src.caller.AccountID != "acc-otapprover" || src.caller.AllCompanies || !slices.Contains(src.caller.Permissions, rbac.OvertimeOrderApprove) {
		t.Fatalf("caller = %+v", src.caller)
	}

	// The decision carries the body to the source and returns the item after the decision.
	body := decisionRequest("AAAAAAAA-0000-4000-8000-000000000001", 1, "REJECT")
	body["note"] = "Tidak perlu lembur"
	rec = e.do("POST", decidePath, hr, body)
	wantHTTP(t, rec, http.StatusOK, "")
	var after contract.ResponsePermohonanInboxOvertimeOrder
	decodeData(t, rec, &after)
	if after.Status != "REJECTED" || after.CanDecide {
		t.Fatalf("decision response = %s, can_decide %v; want the detail after the decision: REJECTED and false", after.Status, after.CanDecide)
	}
	if src.decidedID != overtimeItemID {
		t.Fatalf("Decide received the id %q, want the id of the URL %q", src.decidedID, overtimeItemID)
	}
	if src.decided == nil || src.decided.Approve || src.decided.StepOrder != 1 || src.decided.Reason != "Tidak perlu lembur" ||
		src.decided.IdempotencyKey != "aaaaaaaa-0000-4000-8000-000000000001" {
		t.Fatalf("decision = %+v", src.decided)
	}
	if src.caller.AccountID != "acc-othr" || !src.caller.AllCompanies {
		t.Fatalf("caller = %+v", src.caller)
	}

	// A step that is not the current one, and any error of the source, reach the client unchanged.
	src.err = domainError(CodeNotFound, "Perintah lembur tidak ditemukan")
	wantHTTP(t, e.do("GET", itemPath, approver, nil), http.StatusNotFound, CodeNotFound)
	wantHTTP(t, e.do("POST", decidePath, approver, decision), http.StatusNotFound, CodeNotFound)

	// The body is checked before the source is called: a bad step order and an empty note give 422 and no decision.
	src.err, src.decided = nil, nil
	wantHTTP(t, e.do("POST", decidePath, approver, decisionRequest(routeKey1, 0, "APPROVE")), http.StatusUnprocessableEntity, "")
	empty := decisionRequest(routeKey1, 1, "APPROVE")
	empty["note"] = "   "
	wantHTTP(t, e.do("POST", decidePath, approver, empty), http.StatusUnprocessableEntity, "")
	if src.decided != nil {
		t.Fatalf("the source decided a refused body: %+v", src.decided)
	}
}

// snapshotOvertime is a source whose Get reads the snapshot id twice through the connection that it receives. The hook
// runs between the two reads.
type snapshotOvertime struct {
	detailOvertime
	hook          func()
	first, second string
}

func (s *snapshotOvertime) Get(ctx context.Context, d approvalinbox.DBTX, _ approvalinbox.Caller, _ string) (approvalinbox.Detail, error) {
	if err := d.QueryRow(ctx, `SELECT pg_current_snapshot()::text`).Scan(&s.first); err != nil {
		return approvalinbox.Detail{}, err
	}
	s.hook()
	if err := d.QueryRow(ctx, `SELECT pg_current_snapshot()::text`).Scan(&s.second); err != nil {
		return approvalinbox.Detail{}, err
	}
	return overtimeDetail(), nil
}

// towire-r2-s2-F1 (D03): InboxOvertimeOrder gives the source one read-only snapshot. Two reads of the source see the same
// snapshot, also when another connection commits between them. The service that passed the pool to the source would give a
// new snapshot to each read, so the status and the step of one answer could come from two states.
func TestInboxOvertimeOrderReadsOneSnapshot(t *testing.T) {
	e := newHRRouteEnv(t)
	src := &snapshotOvertime{hook: func() {
		// A transaction id is assigned on another connection and committed: the next autocommit snapshot differs.
		var xid int64
		if err := e.pool.QueryRow(context.Background(), `SELECT txid_current()`).Scan(&xid); err != nil {
			t.Error(err)
		}
	}}
	e.svc.Inbox = approvalinbox.NewRegistry()
	if err := e.svc.Inbox.Register(src); err != nil {
		t.Fatal(err)
	}

	user := auth.User{ID: "acc-snapshot", Perms: []string{rbac.OvertimeOrderApprove, rbac.CompanyAccessAll}}
	if _, err := e.svc.InboxOvertimeOrder(context.Background(), user, overtimeItemID); err != nil {
		t.Fatal(err)
	}

	if src.first == "" || src.first != src.second {
		t.Fatalf("snapshot of the first read = %q, of the second = %q; want one snapshot for both reads", src.first, src.second)
	}
}
