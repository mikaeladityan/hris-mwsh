package permohonan

// Pure tests of the sick chain re-check at approval (plan T86, BR13, AC30). The reads and the work calendar are fakes,
// so no database is needed. The lock, the two arrival orders, and the 422 on a real request are in
// service_chain_db_test.go.

import (
	"context"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

func TestSickChainNeedsFile_AC30(t *testing.T) {
	mon, tue := day(2027, time.January, 18), day(2027, time.January, 19)
	cases := []struct {
		name     string
		snap     typeSnapshot
		approved []time.Time
		dates    []time.Time
		want     bool
	}{
		{"no neighbour and chain 1 stays below the number", typeSnapshot{AttachmentFromDay: 2}, nil, []time.Time{mon}, false},
		{"an approved day after the end makes the chain 2", typeSnapshot{AttachmentFromDay: 2}, []time.Time{tue}, []time.Time{mon}, true},
		{"an approved day before the start makes the chain 2", typeSnapshot{AttachmentFromDay: 2}, []time.Time{mon}, []time.Time{tue}, true},
		{"the weekend does not break the chain", typeSnapshot{AttachmentFromDay: 2}, []time.Time{day(2027, time.January, 15)}, []time.Time{mon}, true},
		{"a gap of one work day breaks the chain", typeSnapshot{AttachmentFromDay: 2}, []time.Time{day(2027, time.January, 20)}, []time.Time{mon}, false},
		{"the requested days alone reach the number", typeSnapshot{AttachmentFromDay: 2}, nil, []time.Time{mon, tue}, true},
		{"a type that always needs a file", typeSnapshot{AttachmentRequired: true}, nil, []time.Time{mon}, true},
		{"a type with no rule never needs a file", typeSnapshot{}, []time.Time{tue}, []time.Time{mon}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.reads.approved = c.approved
			got, err := e.svc.attachmentNeededAtApproval(context.Background(), nil, e.svc.reads(nil), c.snap, "emp", typeSick, c.dates)
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Fatalf("needs a file = %v, want %v", got, c.want)
			}
		})
	}
}

// BR13, AC13 (Q1 of 2026-12-25, tobp2-r1 s47-F2): the number is 3 (at most 2 days without a doctor's note), and a day
// that is not a work day does not break the chain. Friday plus Monday are 2 days; the third consecutive work day needs a file.
func TestSickChainNumber3AcrossTheWeekend_AC13(t *testing.T) {
	fri, mon := day(2027, time.January, 15), day(2027, time.January, 18)
	cases := []struct {
		name     string
		approved []time.Time
		dates    []time.Time
		want     bool
	}{
		{"Friday plus Monday are 2 days", []time.Time{fri}, []time.Time{mon}, false},
		{"Thursday and Friday plus Monday are 3 days", []time.Time{day(2027, time.January, 14), fri}, []time.Time{mon}, true},
		{"Friday plus Monday and Tuesday are 3 days", []time.Time{fri}, []time.Time{mon, day(2027, time.January, 19)}, true},
		{"the third consecutive work day needs a file", []time.Time{mon, day(2027, time.January, 19)}, []time.Time{day(2027, time.January, 20)}, true},
		// Wednesday and Thursday are approved, Friday is a free work day, Monday is requested. The three days reach 3
		// only if the walk skips Friday, so the case fails for an implementation that ignores the gap (tobp2-r2-r2-s8-F1).
		{"a gap of one work day breaks the chain", []time.Time{day(2027, time.January, 13), day(2027, time.January, 14)}, []time.Time{mon}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.reads.approved = c.approved
			got, err := e.svc.attachmentNeededAtApproval(context.Background(), nil, e.svc.reads(nil), typeSnapshot{AttachmentFromDay: 3}, "emp", typeSick, c.dates)
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Fatalf("needs a file = %v, want %v", got, c.want)
			}
		})
	}
}

// mondays are the approved days of an employee who works on Monday only: n Mondays before (or after) the date.
func mondays(from time.Time, step, n int) []time.Time {
	out := make([]time.Time, 0, n)
	for i := 1; i <= n; i++ {
		out = append(out, from.AddDate(0, 0, step*7*i))
	}
	return out
}

// BR13 (tobp2-r1 s47-F2): an employee who works on Monday only has 10 Mondays in a row at 63 days apart. The read window
// grows by ranges until the chain reaches the number or a work day breaks it.
func TestSickChainReadsMoreRangesUntilTheNumber_BR13(t *testing.T) {
	requested := day(2027, time.March, 22) // a Monday
	mondayOnly := map[time.Weekday]bool{time.Monday: true}
	skip := func(days []time.Time, i int) []time.Time { // drops the i-th element (1-based)
		return append(append([]time.Time(nil), days[:i-1]...), days[i:]...)
	}
	cases := []struct {
		name     string
		approved []time.Time
		need     int
		want     bool
	}{
		{"10 Mondays: 9 approved before reach 10 (the 9th is 63 days back)", mondays(requested, -1, 9), 10, true},
		{"8 approved Mondays reach only 9", mondays(requested, -1, 8), 10, false},
		{"9 approved Mondays after the request reach 10", mondays(requested, 1, 9), 10, true},
		// 10 earlier Mondays minus the 5th leave 9 approved days: with the requested Monday they make 10 if the gap is
		// ignored. The gap breaks the chain at 5 (tobp2-r2-r2-s8-F1).
		{"a missing Monday breaks the chain before the number", skip(mondays(requested, -1, 10), 5), 10, false},
		{"5 Mondays before and 4 after make 10", append(mondays(requested, -1, 5), mondays(requested, 1, 4)...), 10, true},
		{"one more is needed", mondays(requested, -1, 9), 11, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.svc.Work = fakeWork{kind: plannedwork.KindFixed, weekdays: mondayOnly}
			e.reads.approved = c.approved
			got, err := e.svc.attachmentNeededAtApproval(context.Background(), nil, e.svc.reads(nil), typeSnapshot{AttachmentFromDay: c.need}, "emp", typeSick, []time.Time{requested})
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Fatalf("needs a file = %v, want %v", got, c.want)
			}
		})
	}
}

// BR13 (tobp2-r2-r2-s14-F1): a request of 2 work days, and an approved day 749 calendar days before the first one. Every
// day in between is not a work day, so the chain is 3. A read that stops after a fixed span of days (744) would miss it.
func TestSickChainReachesTheOutermostApprovedDay_BR13(t *testing.T) {
	requested := []time.Time{day(2027, time.March, 22), day(2027, time.March, 29)} // two Mondays
	approvedDay := requested[0].AddDate(0, 0, -749)                                 // a Monday, 107 weeks earlier
	off := map[time.Time]bool{}
	for d := approvedDay.AddDate(0, 0, 7); d.Before(requested[0]); d = d.AddDate(0, 0, 7) {
		off[d] = true // a Monday that is a day off, so the schedule has no work day between the two
	}
	e := newEnv(t)
	e.svc.Work = fakeWork{kind: plannedwork.KindFixed, weekdays: map[time.Weekday]bool{time.Monday: true}, off: off}
	e.reads.approved = []time.Time{approvedDay}
	got, err := e.svc.attachmentNeededAtApproval(context.Background(), nil, e.svc.reads(nil), typeSnapshot{AttachmentFromDay: 3}, "emp", typeSick, requested)
	if err != nil {
		t.Fatal(err)
	}
	if !got {
		t.Fatal("the chain of 3 over a long run of days off needs a file, got none")
	}
}

// With no work day at all the walk has no break. It must stop at the bound of the read and answer no.
func TestSickChainEndsWithNoWorkDay_BR13(t *testing.T) {
	e := newEnv(t)
	e.svc.Work = fakeWork{kind: plannedwork.KindFixed, weekdays: map[time.Weekday]bool{}}
	got, err := e.svc.attachmentNeededAtApproval(context.Background(), nil, e.svc.reads(nil), typeSnapshot{AttachmentFromDay: 3}, "emp", typeSick, []time.Time{day(2027, time.January, 18)})
	if err != nil || got {
		t.Fatalf("needs a file = %v, %v, want false and no error", got, err)
	}
}

func TestSickChainRuleKeepsLaterOrder(t *testing.T) {
	// BR13 reads the number from the snapshot of the request (BR12), never from the type in force now.
	e := newEnv(t)
	e.reads.approved = []time.Time{day(2027, time.January, 19)}
	snap := typeSnapshot{AttachmentFromDay: 3}
	got, err := e.svc.attachmentNeededAtApproval(context.Background(), nil, e.svc.reads(nil), snap, "emp", typeSick, []time.Time{day(2027, time.January, 18)})
	if err != nil {
		t.Fatal(err)
	}
	if got {
		t.Fatal("a chain of 2 needs a file with the snapshot number 3")
	}
}
