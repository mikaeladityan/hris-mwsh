package overtime

import (
	"context"
	"testing"
	"time"
)

// The holiday work job proposes the units from the stored data, not only from the unit rule (QA toqa-r1-s0-F3, BB86, BB97).
// DB tests: they commit real rows and remove them in t.Cleanup.

// AC25, BR11, BR12: the realization of a Monday order is created on Tuesday after the daily run. The run of Tuesday 03:00 finds
// nothing. The next run (Wednesday 03:00) still proposes the Monday record, and the units follow the worked minutes: 480 of
// 480 gives 2, 479 gives 1, 239 gives 0.
func TestHolidayNextRunProposesMondayRealization_AC25(t *testing.T) {
	const monday = "2027-03-15"
	cases := []struct {
		name   string
		worked int32
		units  int
	}{
		{"480 of 480", 480, 2},
		{"479 of 480", 479, 1},
		{"239 of 480", 239, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newHolidayEnv(t)
			e.plan.calendarOff[monday] = true // a public holiday on a Monday: the order is holiday work
			order := e.restOrder(monday, "09:00", "17:00")

			// Tuesday 03:00: the daily run of the Monday roster day. The order has no realization yet.
			if _, err := e.holidayJobsAt(jakartaTime("2027-03-16", "03:00")).proposeHoliday(context.Background(), time.Time{}); err != nil {
				t.Fatalf("Tuesday run: %v", err)
			}
			if _, ok := e.record(monday); ok {
				t.Fatal("a record exists before the realization")
			}

			// Tuesday 04:00: the realization arrives after the run. Wednesday 03:00 is the next run.
			e.realize(order, c.worked)
			if _, err := e.holidayJobsAt(jakartaTime("2027-03-17", "03:00")).proposeHoliday(context.Background(), time.Time{}); err != nil {
				t.Fatalf("Wednesday run: %v", err)
			}

			row, ok := e.record(monday)
			if !ok {
				t.Fatal("the next run did not propose the Monday record")
			}
			want := holidayRow{Source: "ORDER", Reference: 480, Worked: int(c.worked), Units: c.units, Revision: 1, Status: "PROPOSED", Links: 1}
			row.ID = ""
			if row != want {
				t.Fatalf("record = %+v, want %+v", row, want)
			}
		})
	}
}

// AC14, BR11, BR12: a roster day on a calendar OFF date, planned 09:00 to 17:00 (480 minutes). The job reads the punches and
// proposes 2 units for 480 worked minutes, 1 unit for 300 (62.5%), and 0 units for 200 (41.7%).
func TestHolidayRosterJobUnitsPerWorkedMinutes_AC14(t *testing.T) {
	cases := []struct {
		name   string
		out    string
		worked int
		units  int
	}{
		{"480 of 480", "17:00", 480, 2},
		{"300 of 480", "14:00", 300, 1},
		{"200 of 480", "12:20", 200, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newHolidayEnv(t)
			e.roster.set(e.rosterDay())
			e.punches.put(e.emp, wib, pairJakarta(holidayDate, "09:00", c.out))

			e.run()

			row, ok := e.record(holidayDate)
			if !ok {
				t.Fatal("no holiday work record")
			}
			want := holidayRow{Source: "ROSTER", Reference: 480, Worked: c.worked, Units: c.units, Revision: 1, Status: "PROPOSED", Links: 0}
			row.ID = ""
			if row != want {
				t.Fatalf("record = %+v, want %+v", row, want)
			}
		})
	}
}
