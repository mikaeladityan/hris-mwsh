package attendance

import (
	"context"
	"testing"
	"time"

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

// A nil reader keeps the behavior before time off: no claim for any pair.
func TestNilTimeOffReaderAnswersNoClaims(t *testing.T) {
	s := &service{}
	got, err := s.timeOffFor(context.Background(), nil, []timeoffports.EmployeeDate{{EmployeeID: "e1", Date: hm(0, 0)}})
	if err != nil || len(got) != 0 {
		t.Fatalf("timeOffFor = %v, %v, want an empty map", got, err)
	}
}
