package attendanceports_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
)

var day = time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)

// Flow.md → Cross-module calls: the overtime port fails closed. With no overtime module, a day off stays closed
// (BR18), so a punch on a day off is never let through by a default.
func TestDefaultOvertimeOrderReaderFailsClosed(t *testing.T) {
	var r attendanceports.OvertimeOrderReader = attendanceports.NoOvertimeOrders{}
	order, ok, err := r.ApprovedOrder(context.Background(), nil, "emp-1", day)
	if err != nil {
		t.Fatal(err)
	}
	if ok || !order.StartsAt.IsZero() || !order.EndsAt.IsZero() {
		t.Fatalf("the default must answer that no approved order exists, got %+v", order)
	}
}

// Delta §2: with no effective punch, the map is empty and non-nil, so the realization job proposes 0 minutes
// (no punch, no overtime).
func TestEffectivePunchReaderDefault(t *testing.T) {
	var r attendanceports.EffectivePunchReader = attendanceports.NoEffectivePunches{}
	got, err := r.EffectivePunches(context.Background(), nil, []attendanceports.EmployeeDate{attendanceports.NewEmployeeDate("emp-1", day)})
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || len(got) != 0 {
		t.Fatalf("got = %v, want an empty non-nil map", got)
	}
}

// Delta §3 rule 2: the default scheduler fails closed. An approval without a real scheduler rolls back.
func TestRejudgeSchedulerDefaultFailsClosed(t *testing.T) {
	var s attendanceports.RejudgeScheduler = attendanceports.UnwiredRejudgeScheduler{}
	err := s.Schedule(context.Background(), nil, []attendanceports.EmployeeDate{attendanceports.NewEmployeeDate("emp-1", day)})
	if !errors.Is(err, attendanceports.ErrNotWired) {
		t.Fatalf("err = %v, want ErrNotWired", err)
	}
}

// s2-F1: the key is the calendar date. The same local day as a UTC and a WIB instant is one key, so a reader that
// stores the interval under one form is found through the other.
func TestEmployeeDateKeyIsTheCalendarDate(t *testing.T) {
	wib := time.FixedZone("WIB", 7*3600)
	utc := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	local := time.Date(2026, 12, 25, 0, 0, 0, 0, wib)

	stored := map[attendanceports.EmployeeDate][]attendanceports.WorkedInterval{
		attendanceports.NewEmployeeDate("emp-1", utc): {{Open: true}},
	}

	got := stored[attendanceports.NewEmployeeDate("emp-1", local)]
	if len(got) != 1 {
		t.Fatalf("lookup through the WIB form found %d intervals, want 1", len(got))
	}
	if other := stored[attendanceports.NewEmployeeDate("emp-1", utc.AddDate(0, 0, 1))]; len(other) != 0 {
		t.Fatalf("the next day must not match, got %v", other)
	}
}

// Delta §1 (BR18, AC24): with no overtime module, no window exists, so a day off stays closed.
func TestOvertimeWindowReaderDefaultFailsClosed(t *testing.T) {
	var r attendanceports.OvertimeWindowReader = attendanceports.NoOvertimeWindows{}
	windows, err := r.ActiveOrderWindows(context.Background(), nil, "emp-1", day)
	if err != nil {
		t.Fatal(err)
	}
	if len(windows) != 0 {
		t.Fatalf("windows = %+v, want none", windows)
	}
}

// BR25: with no Permohonan, no request is open, so the retention job may delete the evidence.
func TestDefaultOpenRequestReaderAnswersNone(t *testing.T) {
	var r attendanceports.OpenRequestReader = attendanceports.NoOpenRequests{}
	open, err := r.OpenRequestPunchIDs(context.Background(), nil, []string{"p1", "p2"})
	if err != nil {
		t.Fatal(err)
	}
	if open == nil || len(open) != 0 {
		t.Fatalf("open = %v, want an empty non-nil map", open)
	}
}

// BR10: the opener of an OUT_OF_ZONE_REVIEW is a no-op until Permohonan ships. It returns no request id and no error,
// so a punch is not refused for a missing request module.
func TestDefaultRequestOpenerIsANoOp(t *testing.T) {
	var o attendanceports.RequestOpener = attendanceports.NoRequestOpener{}
	id, err := o.OpenRequest(context.Background(), nil, attendanceports.OpenRequestInput{
		EmployeeID: "emp-1", PunchID: "p1", Kind: attendanceports.RequestOutOfZoneReview,
	})
	if err != nil {
		t.Fatal(err)
	}
	if id != "" {
		t.Fatalf("id = %q, want empty", id)
	}
}

// BR23: the applier has no default that applies anything. Until attendance wires its own applier, a call fails and
// names ErrNotWired, so an approval can never report a correction that does not exist (AC30).
func TestDefaultApplierRefusesToApply(t *testing.T) {
	var a attendanceports.AttendanceRequestApplier = attendanceports.UnwiredApplier{}
	id, err := a.ApplyRequest(context.Background(), nil, attendanceports.ApplyInput{
		EmployeeID: "emp-1", WorkDate: day, OccurrenceNo: 1, Kind: attendanceports.RequestForgotClockIn, RequestID: "req-1",
	})
	if !errors.Is(err, attendanceports.ErrNotWired) {
		t.Fatalf("err = %v, want ErrNotWired", err)
	}
	if id != "" {
		t.Fatalf("id = %q, want empty", id)
	}
}

// The request kinds equal the enum attendance_request_kind of data.md.
func TestRequestKindsEqualTheDatabaseEnum(t *testing.T) {
	want := []attendanceports.RequestKind{
		"FORGOT_CLOCK_IN", "FORGOT_CLOCK_OUT", "DEVICE_OR_NETWORK_FAILURE", "LATE_REASON", "EARLY_LEAVE_REASON", "OUT_OF_ZONE_REVIEW",
	}
	got := attendanceports.RequestKinds()
	if len(got) != len(want) {
		t.Fatalf("kinds = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("kinds = %v, want %v", got, want)
		}
	}
}
