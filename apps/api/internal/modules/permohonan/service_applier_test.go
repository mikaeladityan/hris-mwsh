package permohonan

// Pure tests of the applier mapping (plan T46). The transaction tests are in service_applier_db_test.go.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

func pgDay(y int, m time.Month, d int) pgtype.Date {
	return pgtype.Date{Time: time.Date(y, m, d, 0, 0, 0, 0, time.UTC), Valid: true}
}

// The days of a Use call are the live claims only. A released claim never counts (AC27).
func TestUseDaysLiveClaimsOnly(t *testing.T) {
	released := pgtype.Timestamptz{Time: time.Now(), Valid: true}
	claims := []store.PermohonanDayClaim{
		{WorkDate: pgDay(2027, 3, 10)},
		{WorkDate: pgDay(2027, 3, 11), ReleasedAt: released},
		{WorkDate: pgDay(2027, 3, 12)},
	}
	got := useDays(claims)
	want := []time.Time{time.Date(2027, 3, 10, 0, 0, 0, 0, time.UTC), time.Date(2027, 3, 12, 0, 0, 0, 0, time.UTC)}
	if len(got) != len(want) || !got[0].Equal(want[0]) || !got[1].Equal(want[1]) {
		t.Fatalf("days %v, want %v", got, want)
	}
}

// AC19: a custom day change hands the clock times of the work date to schedule. A day off hands none.
func TestDayChangeInputMapping_AC19(t *testing.T) {
	header := store.PermohonanRequest{ID: "req", EmployeeID: "emp", Reason: pgtype.Text{String: "Antar anak", Valid: true}}
	custom := store.PermohonanDayChange{
		RequestID: "req", WorkDate: pgDay(2027, 3, 10), ChangeKind: dayChangeCustom,
		CustomStart: clockValue(9*60 + 30), CustomEnd: clockValue(17 * 60),
	}
	in := dayChangeInput(header, custom, "acc-approver")
	if in.EmployeeID != "emp" || in.RequestID != "req" || in.ActorAccountID != "acc-approver" || in.Kind != dayChangeCustom || in.Reason != "Antar anak" {
		t.Fatalf("input %+v", in)
	}
	if in.CustomStart == nil || in.CustomEnd == nil {
		t.Fatal("a custom change needs both times")
	}
	if want := time.Date(2027, 3, 10, 9, 30, 0, 0, time.UTC); !in.CustomStart.Equal(want) {
		t.Fatalf("start %v, want %v", in.CustomStart, want)
	}
	if want := time.Date(2027, 3, 10, 17, 0, 0, 0, time.UTC); !in.CustomEnd.Equal(want) {
		t.Fatalf("end %v, want %v", in.CustomEnd, want)
	}

	off := dayChangeInput(header, store.PermohonanDayChange{RequestID: "req", WorkDate: pgDay(2027, 3, 10), ChangeKind: dayChangeOff}, "acc")
	if off.CustomStart != nil || off.CustomEnd != nil || off.Kind != dayChangeOff {
		t.Fatalf("a day off has no times: %+v", off)
	}
}

// BR23: the attendance applier gets the effective times and the approver account.
func TestAttendanceInputMapping(t *testing.T) {
	in := time.Date(2027, 3, 10, 1, 0, 0, 0, time.UTC)
	header := store.PermohonanRequest{ID: "req", EmployeeID: "emp", Reason: pgtype.Text{String: "Lupa", Valid: true}}
	detail := store.PermohonanAttendance{
		RequestID: "req", WorkDate: pgDay(2027, 3, 10), OccurrenceNo: 1,
		AttendanceKind: store.AttendanceRequestKindFORGOTCLOCKIN, ProposedIn: pgtype.Timestamptz{Time: in, Valid: true},
	}
	got := attendanceInput(header, detail, "acc-approver")
	if got.Kind != attendanceports.RequestForgotClockIn || got.NewIn == nil || !got.NewIn.Equal(in) || got.NewOut != nil {
		t.Fatalf("input %+v", got)
	}
	if got.EmployeeID != "emp" || got.RequestID != "req" || got.ActorAccountID != "acc-approver" || got.OccurrenceNo != 1 || got.Reason != "Lupa" {
		t.Fatalf("input %+v", got)
	}
}

type ledgerCalls struct {
	timeoffports.UnwiredLedger
	uses []timeoffports.UseInput
	err  error
}

func (l *ledgerCalls) Use(_ context.Context, _ timeoffports.DBTX, in timeoffports.UseInput) ([]timeoffports.LedgerEntry, error) {
	l.uses = append(l.uses, in)
	return nil, l.err
}

// AB12: an unknown kind, and a CANCELLATION whose applier is not wired, fail closed, so no approval skips its effect.
func TestApplierPerKind(t *testing.T) {
	a := kindApplier{Ledger: &ledgerCalls{}}
	err := a.Apply(context.Background(), nil, store.PermohonanRequest{Kind: store.PermohonanKind("OTHER")}, "acc")
	if err == nil {
		t.Fatal("a kind with no applier must fail")
	}
	err = a.Apply(context.Background(), nil, store.PermohonanRequest{Kind: store.PermohonanKindCANCELLATION}, "acc")
	if err == nil {
		t.Fatal("a CANCELLATION with no date reader must fail closed")
	}
}

// An AppError of the ledger (for example 422 INSUFFICIENT_BALANCE) goes to the client unchanged.
func TestApplyLedgerAppErrorPassesThrough(t *testing.T) {
	want := domainError(CodeInsufficientBalance, "Saldo tidak cukup")
	ledger := &ledgerCalls{err: want}
	err := useLedger(context.Background(), nil, ledger, "req", []time.Time{time.Date(2027, 3, 10, 0, 0, 0, 0, time.UTC)}, "acc-approver")
	var app *httpx.AppError
	if !errors.As(err, &app) || app.Code != CodeInsufficientBalance {
		t.Fatalf("error %v, want INSUFFICIENT_BALANCE", err)
	}
	if len(ledger.uses) != 1 || ledger.uses[0].RequestID != "req" || ledger.uses[0].ActorAccountID != "acc-approver" {
		t.Fatalf("calls %+v", ledger.uses)
	}
}
