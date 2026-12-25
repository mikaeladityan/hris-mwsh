package permohonan

// Pure tests of the resubmit rules (plan T46; BR9, AC8, AB10, AB16). The transaction tests are in
// service_resubmit_db_test.go.

import (
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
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

// BR9: the hash covers the parent, so the same key with another parent is a key reuse.
func TestRequestHashCoversParent(t *testing.T) {
	a, b := resubmitForm(), resubmitForm()
	b.PreviousRequestID = "r9"
	if requestHash(a) == requestHash(b) {
		t.Fatal("the hash must change with the parent")
	}
}
