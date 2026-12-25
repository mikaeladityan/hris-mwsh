package attendance

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/attendance/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

func claim(slot timeoffports.Slot, excuses bool) timeoffports.TimeOffClaim {
	return timeoffports.TimeOffClaim{TypeCode: "T", TypeName: "Type", Slot: slot, ExcusesAttendance: excuses}
}

// attendance/delta-time-off.md §3 → Combining claims.
func TestCombineClaims(t *testing.T) {
	cases := []struct {
		name   string
		claims []timeoffports.TimeOffClaim
		want   dayEffect
	}{
		{"no claim", nil, dayEffect{}},
		{"full excusing", []timeoffports.TimeOffClaim{claim(timeoffports.SlotFull, true)}, dayEffect{Excused: true}},
		{"full not excusing cuts nothing", []timeoffports.TimeOffClaim{claim(timeoffports.SlotFull, false)}, dayEffect{}},
		{"two halves both excuse", []timeoffports.TimeOffClaim{claim(timeoffports.SlotMorning, true), claim(timeoffports.SlotAfternoon, true)}, dayEffect{Excused: true}},
		{"two halves, order reversed", []timeoffports.TimeOffClaim{claim(timeoffports.SlotAfternoon, true), claim(timeoffports.SlotMorning, true)}, dayEffect{Excused: true}},
		{"morning excusing only", []timeoffports.TimeOffClaim{claim(timeoffports.SlotMorning, true)}, dayEffect{CutMorning: true}},
		{"afternoon excusing only", []timeoffports.TimeOffClaim{claim(timeoffports.SlotAfternoon, true)}, dayEffect{CutAfternoon: true}},
		{"mixed: excusing morning, non-excusing afternoon", []timeoffports.TimeOffClaim{claim(timeoffports.SlotMorning, true), claim(timeoffports.SlotAfternoon, false)}, dayEffect{CutMorning: true}},
		{"mixed: non-excusing morning, excusing afternoon", []timeoffports.TimeOffClaim{claim(timeoffports.SlotMorning, false), claim(timeoffports.SlotAfternoon, true)}, dayEffect{CutAfternoon: true}},
		{"two halves, none excuse", []timeoffports.TimeOffClaim{claim(timeoffports.SlotMorning, false), claim(timeoffports.SlotAfternoon, false)}, dayEffect{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := combineClaims(c.claims); got != c.want {
				t.Fatalf("combineClaims = %+v, want %+v", got, c.want)
			}
		})
	}
}

func hm(h, m int) time.Time { return time.Date(2027, 1, 5, h, m, 0, 0, time.UTC) }

// The half is by planned duration, not by the clock noon (delta §3 → Effect: half day).
func TestCutWindowHalves(t *testing.T) {
	w := plannedWindow{Start: hm(9, 0), End: hm(17, 30)} // 8.5 hours: half is 4 h 15 min
	morning := w.cut(dayEffect{CutMorning: true})
	if !morning.Start.Equal(hm(13, 15)) || !morning.End.Equal(hm(17, 30)) {
		t.Fatalf("morning cut = %v to %v, want 13:15 to 17:30", morning.Start, morning.End)
	}
	afternoon := w.cut(dayEffect{CutAfternoon: true})
	if !afternoon.Start.Equal(hm(9, 0)) || !afternoon.End.Equal(hm(13, 15)) {
		t.Fatalf("afternoon cut = %v to %v, want 09:00 to 13:15", afternoon.Start, afternoon.End)
	}
	if got := w.cut(dayEffect{}); got != w {
		t.Fatalf("no effect changed the window: %+v", got)
	}
}

func TestCutWindowIgnoresAnEmptyWindow(t *testing.T) {
	w := plannedWindow{Start: hm(9, 0), End: hm(9, 0)}
	if got := w.cut(dayEffect{CutMorning: true}); got != w {
		t.Fatalf("a window with no planned hours changed: %+v", got)
	}
}

// A FLEXIBLE day: the latest start moves with the cut start, and the required minutes halve.
func TestCutWindowFlexible(t *testing.T) {
	latest := hm(10, 0)
	req := 480
	w := plannedWindow{Start: hm(8, 0), End: hm(17, 0), LatestStart: &latest, RequiredMinutes: &req}
	got := w.cut(dayEffect{CutMorning: true})
	if got.LatestStart == nil || !got.LatestStart.Equal(hm(14, 30)) {
		t.Fatalf("latest start = %v, want 14:30", got.LatestStart)
	}
	if got.RequiredMinutes == nil || *got.RequiredMinutes != 240 {
		t.Fatalf("required minutes = %v, want 240", got.RequiredMinutes)
	}
	if !latest.Equal(hm(10, 0)) || req != 480 {
		t.Fatal("the cut changed the input window")
	}
}

// to-be-deltas-r1-s0-F2: the half is by the total planned duration of the date, so a split shift 08:00 to 12:00 and 13:00 to
// 17:00 gives the whole first period to a morning leave, and the second period stays whole.
func TestCutShareSplitShift(t *testing.T) {
	first := plannedWindow{Start: hm(8, 0), End: hm(12, 0)}
	second := plannedWindow{Start: hm(13, 0), End: hm(17, 0)}
	total := 8 * time.Hour

	m1 := first.cutShare(dayEffect{CutMorning: true}, 0, total)
	if !m1.Start.Equal(hm(12, 0)) || !m1.End.Equal(hm(12, 0)) {
		t.Fatalf("morning leave, first period = %v to %v, want an empty window at 12:00", m1.Start, m1.End)
	}
	if m2 := second.cutShare(dayEffect{CutMorning: true}, 4*time.Hour, total); m2 != second {
		t.Fatalf("morning leave, second period = %+v, want it whole", m2)
	}
	if a1 := first.cutShare(dayEffect{CutAfternoon: true}, 0, total); a1 != first {
		t.Fatalf("afternoon leave, first period = %+v, want it whole", a1)
	}
	a2 := second.cutShare(dayEffect{CutAfternoon: true}, 4*time.Hour, total)
	if !a2.Start.Equal(hm(13, 0)) || !a2.End.Equal(hm(13, 0)) {
		t.Fatalf("afternoon leave, second period = %v to %v, want an empty window at 13:00", a2.Start, a2.End)
	}
}

// An uneven split: 09:00 to 12:00 (3 h) and 13:00 to 18:00 (5 h). The half of 8 h is 4 h: the first period and one hour of the
// second period belong to the morning.
func TestCutShareUnevenPeriods(t *testing.T) {
	second := plannedWindow{Start: hm(13, 0), End: hm(18, 0)}
	got := second.cutShare(dayEffect{CutMorning: true}, 3*time.Hour, 8*time.Hour)
	if !got.Start.Equal(hm(14, 0)) || !got.End.Equal(hm(18, 0)) {
		t.Fatalf("second period = %v to %v, want 14:00 to 18:00", got.Start, got.End)
	}
}

func orderTarget(day time.Time, startH, endH int) target {
	return target{workDate: day, fromOrder: true, window: plannedWindow{Start: hm(startH, 0), End: hm(endH, 0)}}
}

func recordOfOrder(day time.Time, no int32, startH, endH int) store.ListRecordsOfDatesRow {
	return store.ListRecordsOfDatesRow{
		WorkDate: pgtype.Date{Time: day, Valid: true}, OccurrenceNo: no,
		PlannedStartAt: pgtype.Timestamptz{Time: hm(startH, 0), Valid: true}, PlannedEndAt: pgtype.Timestamptz{Time: hm(endH, 0), Valid: true},
	}
}

// to-be-deltas-r1-s1-F3 (BR10, BR14): the first order is cancelled after its Clock In. The second order must not take the
// number of the record of the first order. A record that holds the window of an order keeps its number.
func TestNumberOrderTargets(t *testing.T) {
	day := time.Date(2027, 1, 9, 0, 0, 0, 0, time.UTC)
	records := []store.ListRecordsOfDatesRow{recordOfOrder(day, 1, 10, 12)}

	cands := []target{orderTarget(day, 15, 17)} // the order of 10:00 to 12:00 is cancelled
	numberOrderTargets(cands, records)
	if cands[0].occurrenceNo != 2 {
		t.Fatalf("second order number = %d, want 2 (1 belongs to the record of the cancelled order)", cands[0].occurrenceNo)
	}

	both := []target{orderTarget(day, 10, 12), orderTarget(day, 15, 17)}
	numberOrderTargets(both, records)
	if both[0].occurrenceNo != 1 || both[1].occurrenceNo != 2 {
		t.Fatalf("numbers = %d, %d, want 1, 2", both[0].occurrenceNo, both[1].occurrenceNo)
	}

	later := []target{orderTarget(day, 15, 17)}
	numberOrderTargets(later, []store.ListRecordsOfDatesRow{recordOfOrder(day, 2, 15, 17)})
	if later[0].occurrenceNo != 2 {
		t.Fatalf("an order with a record keeps its number: got %d, want 2", later[0].occurrenceNo)
	}

	fresh := []target{orderTarget(day, 10, 12), orderTarget(day, 15, 17)}
	numberOrderTargets(fresh, nil)
	if fresh[0].occurrenceNo != 1 || fresh[1].occurrenceNo != 2 {
		t.Fatalf("with no record, numbers = %d, %d, want 1, 2", fresh[0].occurrenceNo, fresh[1].occurrenceNo)
	}
}

func linkedTarget(day time.Time, startH, endH int, orderID string) target {
	t := orderTarget(day, startH, endH)
	t.orderID = orderID
	return t
}

func linkedRecord(day time.Time, no int32, startH, endH int, orderID string) store.ListRecordsOfDatesRow {
	r := recordOfOrder(day, no, startH, endH)
	r.OvertimeOrderID = pgtype.Text{String: orderID, Valid: orderID != ""}
	return r
}

// Amendment A7 (tobd-r2-s1-F1): order 1 had an early punch and was cancelled. Order 2 has the same window. The record of
// order 1 must not serve order 2: the match is by order id, so order 2 takes a new number.
func TestNumberOrderTargetsMatchesByOrderID_A7(t *testing.T) {
	day := time.Date(2027, 1, 9, 0, 0, 0, 0, time.UTC)
	records := []store.ListRecordsOfDatesRow{linkedRecord(day, 1, 10, 12, "order-1")}

	replacement := []target{linkedTarget(day, 10, 12, "order-2")}
	numberOrderTargets(replacement, records)
	if replacement[0].occurrenceNo != 2 {
		t.Fatalf("replacement number = %d, want 2 (1 belongs to the record of the cancelled order)", replacement[0].occurrenceNo)
	}

	same := []target{linkedTarget(day, 10, 12, "order-1")}
	numberOrderTargets(same, records)
	if same[0].occurrenceNo != 1 {
		t.Fatalf("the order of the record = %d, want its own number 1", same[0].occurrenceNo)
	}

	// A record from before the migration has no link. An order with an id never matches it by window (tobd-r4-r4-s0-F1): the
	// record can belong to a cancelled order, so the identical replacement order takes a new number.
	legacy := []store.ListRecordsOfDatesRow{recordOfOrder(day, 1, 10, 12)}
	replaced := []target{linkedTarget(day, 10, 12, "order-3")}
	numberOrderTargets(replaced, legacy)
	if replaced[0].occurrenceNo != 2 {
		t.Fatalf("an order with an id and a record with no link = %d, want 2", replaced[0].occurrenceNo)
	}

	// An order with no id (the old port) still matches that record by window.
	old := []target{orderTarget(day, 10, 12)}
	numberOrderTargets(old, legacy)
	if old[0].occurrenceNo != 1 {
		t.Fatalf("an order with no id and a record with no link = %d, want 1", old[0].occurrenceNo)
	}
}

// tobd-r3-r3-s0-F2: the first open candidate has number 0 (the cap). A later open candidate that can be used must still be
// found. The 422 of the cap comes only when no candidate is usable.
func TestChooseClockInTargetKeepsSearchingPastTheCap(t *testing.T) {
	day := time.Date(2027, 1, 9, 0, 0, 0, 0, time.UTC)
	capped := orderTarget(day, 10, 12) // occurrenceNo 0: the three numbers are used
	next := target{workDate: day.AddDate(0, 0, 1), occurrenceNo: 1, window: plannedWindow{Start: hm(11, 30), End: hm(18, 0)}}
	now := hm(11, 45)
	before := 30 * time.Minute

	got, err := chooseClockInTarget([]target{capped, next}, nil, now, before)
	if err != nil {
		t.Fatalf("err = %v, want the later usable candidate", err)
	}
	if !got.workDate.Equal(next.workDate) || got.occurrenceNo != 1 {
		t.Fatalf("target = %+v, want the candidate of the next date", got)
	}

	_, err = chooseClockInTarget([]target{capped}, nil, now, before)
	var appErr *httpx.AppError
	if !errors.As(err, &appErr) || appErr.Code != CodeOutsideWindow {
		t.Fatalf("err = %v, want 422 %s when no candidate is usable", err, CodeOutsideWindow)
	}

	taken := map[periodSlot]time.Time{{day.AddDate(0, 0, 1), 1}: hm(11, 31)}
	_, err = chooseClockInTarget([]target{capped, next}, taken, now, before)
	if !errors.As(err, &appErr) || appErr.Code != CodeAlreadyClockedIn {
		t.Fatalf("err = %v, want %s: the later candidate is taken", err, CodeAlreadyClockedIn)
	}
}

// to-be-deltas-r2-s1-F2 (data.md): the number never goes above 3. Three records of cancelled orders leave no free number, so
// the replacement order keeps 0 and a Clock In refuses it.
func TestNumberOrderTargetsStopsAtTheCap(t *testing.T) {
	day := time.Date(2027, 1, 9, 0, 0, 0, 0, time.UTC)
	records := []store.ListRecordsOfDatesRow{recordOfOrder(day, 1, 6, 7), recordOfOrder(day, 2, 8, 9), recordOfOrder(day, 3, 10, 11)}
	cands := []target{orderTarget(day, 15, 17)}
	numberOrderTargets(cands, records)
	if cands[0].occurrenceNo != 0 {
		t.Fatalf("number = %d, want 0 (no free number of 1 to 3)", cands[0].occurrenceNo)
	}
	free := []store.ListRecordsOfDatesRow{recordOfOrder(day, 1, 6, 7), recordOfOrder(day, 3, 10, 11)}
	cands = []target{orderTarget(day, 15, 17)}
	numberOrderTargets(cands, free)
	if cands[0].occurrenceNo != 2 {
		t.Fatalf("number = %d, want the free number 2", cands[0].occurrenceNo)
	}
}

// shares() only: the half is read from the periods that the shape holds. That the stored period wins over the reader is proved
// through dayShapes in TestDayShapesSnapshotAndReader (tobd-r3-r3-s0-F3).
func TestDayShapeShares(t *testing.T) {
	shape := dayShape{1: 4 * time.Hour, 2: 4 * time.Hour}
	before, total := shape.shares(2, time.Hour)
	if before != 4*time.Hour || total != 8*time.Hour {
		t.Fatalf("shares of period 2 = %v, %v, want 4h and 8h", before, total)
	}
	before, total = shape.shares(3, 2*time.Hour)
	if before != 0 || total != 2*time.Hour {
		t.Fatalf("a period that the shape lacks = %v, %v, want 0 and its own length", before, total)
	}
}

// A nil reader keeps the behavior before time off: no claim for any pair.
func TestNilTimeOffReaderAnswersNoClaims(t *testing.T) {
	s := &service{}
	got, err := s.timeOffFor(context.Background(), nil, []timeoffports.EmployeeDate{{EmployeeID: "e1", Date: hm(0, 0)}})
	if err != nil || len(got) != 0 {
		t.Fatalf("timeOffFor = %v, %v, want an empty map", got, err)
	}
}
