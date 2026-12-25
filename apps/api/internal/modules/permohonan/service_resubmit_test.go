package permohonan

// Pure tests of the resubmit rules (plan T46; BR9, AC8, AB10, AB16). The transaction tests are in
// service_resubmit_db_test.go.

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
)

func parentRow(mut func(*store.PermohonanRequest)) store.PermohonanRequest {
	p := store.PermohonanRequest{
		ID: "r1", EmployeeID: "emp", Kind: store.PermohonanKindTIMEOFF, Status: store.PermohonanStatusREJECTED,
	}
	if mut != nil {
		mut(&p)
	}
	return p
}

func resubmitForm() formInput {
	return formInput{EmployeeID: "emp", Kind: store.PermohonanKindTIMEOFF, LeaveTypeID: "type-annual", PreviousRequestID: "r1"}
}

// AC8, AB16: only an own REJECTED parent of the same kind and sub-kind passes. A foreign parent, even one that is a
// resubmit itself, gives RESUBMIT_INVALID and never RESUBMIT_LIMIT.
func TestResubmitRuleTable_AC8(t *testing.T) {
	hasParent := func(p *store.PermohonanRequest) { p.PreviousRequestID = pgtype.Text{String: "r0", Valid: true} }
	cases := []struct {
		name   string
		parent store.PermohonanRequest
		sub    string
		form   func(*formInput)
		code   string
	}{
		{"own rejected parent", parentRow(nil), "type-annual", nil, ""},
		{"foreign parent", parentRow(func(p *store.PermohonanRequest) { p.EmployeeID = "other" }), "type-annual", nil, CodeResubmitInvalid},
		{"foreign parent that is a resubmit", parentRow(func(p *store.PermohonanRequest) { p.EmployeeID = "other"; hasParent(p) }), "type-annual", nil, CodeResubmitInvalid},
		{"parent not rejected", parentRow(func(p *store.PermohonanRequest) { p.Status = store.PermohonanStatusPENDING }), "type-annual", nil, CodeResubmitInvalid},
		{"parent approved", parentRow(func(p *store.PermohonanRequest) { p.Status = store.PermohonanStatusAPPROVED }), "type-annual", nil, CodeResubmitInvalid},
		{"parent of another kind", parentRow(func(p *store.PermohonanRequest) { p.Kind = store.PermohonanKindDAYCHANGE }), "", nil, CodeResubmitInvalid},
		{"parent of another type", parentRow(nil), "type-sick", nil, CodeResubmitInvalid},
		{"parent that has a parent", parentRow(hasParent), "type-annual", nil, CodeResubmitLimit},
		{"parent with a parent and another type", parentRow(hasParent), "type-sick", nil, CodeResubmitLimit},
		{"attendance sub-kind differs", parentRow(func(p *store.PermohonanRequest) { p.Kind = store.PermohonanKindATTENDANCE }), string(attendanceports.RequestLateReason),
			func(f *formInput) {
				f.Kind, f.LeaveTypeID, f.AttendanceKind = store.PermohonanKindATTENDANCE, "", attendanceports.RequestForgotClockIn
			}, CodeResubmitInvalid},
		{"attendance sub-kind equal", parentRow(func(p *store.PermohonanRequest) { p.Kind = store.PermohonanKindATTENDANCE }), string(attendanceports.RequestForgotClockIn),
			func(f *formInput) {
				f.Kind, f.LeaveTypeID, f.AttendanceKind = store.PermohonanKindATTENDANCE, "", attendanceports.RequestForgotClockIn
			}, ""},
		{"day change has no sub-kind", parentRow(func(p *store.PermohonanRequest) { p.Kind = store.PermohonanKindDAYCHANGE }), "",
			func(f *formInput) { f.Kind, f.LeaveTypeID = store.PermohonanKindDAYCHANGE, "" }, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := resubmitForm()
			if c.form != nil {
				c.form(&f)
			}
			err := checkResubmit(c.parent, c.sub, f)
			if c.code == "" {
				if err != nil {
					t.Fatalf("error %v, want none", err)
				}
				return
			}
			appError(t, err, 422, c.code)
		})
	}
}

// BR9: the sub-key of the form is the type of a time off and the kind of an attendance request.
func TestResubmitSubKey(t *testing.T) {
	if got := formSubKey(formInput{Kind: store.PermohonanKindTIMEOFF, LeaveTypeID: "t"}); got != "t" {
		t.Fatalf("time off sub-key %q", got)
	}
	if got := formSubKey(formInput{Kind: store.PermohonanKindATTENDANCE, AttendanceKind: attendanceports.RequestLateReason}); got != "LATE_REASON" {
		t.Fatalf("attendance sub-key %q", got)
	}
	if got := formSubKey(formInput{Kind: store.PermohonanKindDAYCHANGE}); got != "" {
		t.Fatalf("day change sub-key %q", got)
	}
}

// BR9, AC8, flow.md rule 4: a resubmit stores no ATASAN step, not even a SKIPPED one. A flow with a key step keeps it. A
// flow with only an ATASAN step gets the HR step. A plain submit of the same flow keeps the ATASAN step
// (tobp2-r1-r1-s25-F2).
func TestPlanStepsOfAResubmitDropsTheAtasanStep_AC8(t *testing.T) {
	atasan := approval.Step{Order: 1, ApproverKind: approval.KindAtasan, TimeLimitHours: 72}
	key := approval.Step{Order: 2, ApproverKind: approval.KindPermission, ApproverPermission: "permohonan:hr-step:approve", TimeLimitHours: 72}
	s := &service{Managers: func(dbtx) approval.ManagerFunc {
		return func(context.Context, string, time.Time) (string, bool, error) { return "mgr", true, nil }
	}}
	checked := func(previous string) checkedRequest {
		return checkedRequest{
			Form:     formInput{Kind: store.PermohonanKindTIMEOFF, PreviousRequestID: previous},
			Employee: employeeFacts{ID: "emp"}, Today: cancelToday,
		}
	}
	cases := []struct {
		name      string
		steps     []approval.Step
		previous  string
		wantKinds []approval.ApproverKind
		wantOrder []int
	}{
		{"resubmit, atasan and key", []approval.Step{atasan, key}, "r1", []approval.ApproverKind{approval.KindPermission}, []int{2}},
		{"resubmit, atasan only", []approval.Step{atasan}, "r1", []approval.ApproverKind{approval.KindPermission}, []int{2}},
		{"first submit, atasan and key", []approval.Step{atasan, key}, "", []approval.ApproverKind{approval.KindAtasan, approval.KindPermission}, []int{1, 2}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			plan, err := s.planSteps(context.Background(), nil, approval.Workflow{Steps: c.steps}, checked(c.previous), "")
			if err != nil {
				t.Fatal(err)
			}
			var kinds []approval.ApproverKind
			var orders []int
			for _, p := range plan {
				kinds, orders = append(kinds, p.ApproverKind), append(orders, p.Order)
			}
			if !slices.Equal(kinds, c.wantKinds) || !slices.Equal(orders, c.wantOrder) {
				t.Fatalf("plan kinds %v orders %v, want %v and %v", kinds, orders, c.wantKinds, c.wantOrder)
			}
			if plan[len(plan)-1].Status != approval.StepWaiting {
				t.Fatalf("plan %+v, want a waiting step at the end", plan)
			}
		})
	}
}

// BR9: the hash covers the parent, so the same key with another parent is a key reuse.
func TestRequestHashCoversParent(t *testing.T) {
	a, b := resubmitForm(), resubmitForm()
	b.PreviousRequestID = "r9"
	if requestHash(a) == requestHash(b) {
		t.Fatal("the hash must change with the parent")
	}
}
