package overtime

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
)

// Pure tests of the realization minute math (plan T57, BR8, AC10). They need no database.

// clock is a UTC instant on the week of the acceptance fixture: day 8 is Monday 2027-03-08.
func clock(day, hour, minute int) time.Time {
	return time.Date(2027, 3, day, hour, minute, 0, 0, time.UTC)
}

func complete(in, out time.Time) attendanceports.WorkedInterval {
	return attendanceports.WorkedInterval{In: &in, Out: &out}
}

func openPair(in time.Time) attendanceports.WorkedInterval {
	return attendanceports.WorkedInterval{In: &in, Open: true}
}

func TestRealizationClip_AC10(t *testing.T) {
	tests := []struct {
		name       string
		start, end time.Time
		pairs      []attendanceports.WorkedInterval
		want       int
	}{
		{"late clock out inside the window gives 90", clock(8, 18, 0), clock(8, 20, 0), []attendanceports.WorkedInterval{complete(clock(8, 8, 30), clock(8, 19, 30))}, 90},
		{"clock out after the window gives 120", clock(8, 18, 0), clock(8, 20, 0), []attendanceports.WorkedInterval{complete(clock(8, 8, 30), clock(8, 20, 45))}, 120},
		{"no punch gives 0", clock(8, 18, 0), clock(8, 20, 0), nil, 0},
		{"two pairs outside the window give 0", clock(8, 11, 0), clock(8, 13, 0),
			[]attendanceports.WorkedInterval{complete(clock(8, 8, 0), clock(8, 10, 0)), complete(clock(8, 14, 0), clock(8, 16, 0))}, 0},
		{"two pairs with a break give 60 + 90", clock(8, 18, 0), clock(8, 21, 0),
			[]attendanceports.WorkedInterval{complete(clock(8, 17, 0), clock(8, 19, 0)), complete(clock(8, 19, 30), clock(8, 21, 0))}, 150},
		{"a pair that crosses midnight inside an overnight window gives 240", clock(8, 22, 0), clock(9, 2, 0),
			[]attendanceports.WorkedInterval{complete(clock(8, 22, 0), clock(9, 2, 0))}, 240},
		{"a pair that ends before the window end gives 180", clock(8, 22, 0), clock(9, 2, 0),
			[]attendanceports.WorkedInterval{complete(clock(8, 22, 0), clock(9, 1, 0))}, 180},
		{"an open pair adds nothing", clock(8, 22, 0), clock(9, 2, 0), []attendanceports.WorkedInterval{openPair(clock(8, 22, 0))}, 0},
		{"a pair of the day before gives 120 for a window that starts at midnight", clock(9, 0, 0), clock(9, 2, 0),
			[]attendanceports.WorkedInterval{complete(clock(8, 22, 0), clock(9, 2, 0))}, 120},
		{"a pair of the day before gives 90 for a window that starts at 00:30", clock(9, 0, 30), clock(9, 2, 0),
			[]attendanceports.WorkedInterval{complete(clock(8, 22, 0), clock(9, 2, 0))}, 90},
		{"two overlapping pairs count a minute once", clock(8, 18, 0), clock(8, 20, 0),
			[]attendanceports.WorkedInterval{complete(clock(8, 18, 0), clock(8, 19, 0)), complete(clock(8, 18, 30), clock(8, 19, 30))}, 90},
		{"a pair that ends at the window start adds nothing", clock(8, 18, 0), clock(8, 20, 0), []attendanceports.WorkedInterval{complete(clock(8, 16, 0), clock(8, 18, 0))}, 0},
		{"a pair with a clock out before the clock in adds nothing", clock(8, 18, 0), clock(8, 20, 0), []attendanceports.WorkedInterval{complete(clock(8, 19, 0), clock(8, 18, 30))}, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := clipMinutes(tc.start, tc.end, tc.pairs)
			if got != tc.want {
				t.Fatalf("clipMinutes = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestRealizationClipDropsPartialMinutes(t *testing.T) {
	out := clock(8, 19, 0).Add(59 * time.Second)
	got, _ := clipMinutes(clock(8, 18, 0), clock(8, 20, 0), []attendanceports.WorkedInterval{complete(clock(8, 18, 0), out)})
	if got != 60 {
		t.Fatalf("clipMinutes = %d, want 60 (59 seconds do not make a minute)", got)
	}
}

// The snapshot keeps the complete pairs that touch the window, in time order, and nothing else.
func TestRealizationSnapshotIntervals(t *testing.T) {
	pairs := []attendanceports.WorkedInterval{
		complete(clock(8, 19, 30), clock(8, 21, 0)),
		complete(clock(8, 8, 0), clock(8, 10, 0)), // outside the window
		openPair(clock(8, 21, 30)),                // open
		complete(clock(8, 17, 0), clock(8, 19, 0)),
	}
	minutes, used := clipMinutes(clock(8, 18, 0), clock(8, 21, 0), pairs)
	if minutes != 150 || len(used) != 2 {
		t.Fatalf("minutes = %d, used = %d, want 150 and 2", minutes, len(used))
	}
	raw, err := encodeIntervals(used)
	if err != nil {
		t.Fatal(err)
	}
	var got []map[string]string
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	want := []map[string]string{
		{"in": "2027-03-08T17:00:00Z", "out": "2027-03-08T19:00:00Z"},
		{"in": "2027-03-08T19:30:00Z", "out": "2027-03-08T21:00:00Z"},
	}
	if len(got) != 2 || got[0]["in"] != want[0]["in"] || got[0]["out"] != want[0]["out"] || got[1]["in"] != want[1]["in"] || got[1]["out"] != want[1]["out"] {
		t.Fatalf("snapshot = %s", raw)
	}
}

// A proposal with no pair stores [], never null: the CHECK of the table accepts the empty list only.
func TestRealizationSnapshotEmptyIsAList(t *testing.T) {
	raw, err := encodeIntervals(nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "[]" {
		t.Fatalf("snapshot = %s, want []", raw)
	}
}

// The job asks for the day before the window start and for every local date the window touches (flow.md section 5, rule 1).
func TestRealizationDatesCoverTheDayBefore(t *testing.T) {
	zone := time.FixedZone("WIB", 7*3600)
	// Tuesday 2027-03-09 00:30 to 02:00 Jakarta time.
	start := time.Date(2027, 3, 9, 0, 30, 0, 0, zone)
	end := time.Date(2027, 3, 9, 2, 0, 0, 0, zone)
	got := realizationDates(start.UTC(), end.UTC(), zone)
	want := []time.Time{time.Date(2027, 3, 8, 0, 0, 0, 0, time.UTC), time.Date(2027, 3, 9, 0, 0, 0, 0, time.UTC)}
	if len(got) != len(want) || !got[0].Equal(want[0]) || !got[1].Equal(want[1]) {
		t.Fatalf("dates = %v, want %v", got, want)
	}
	// An overnight window adds the second date.
	overnight := realizationDates(time.Date(2027, 3, 8, 22, 0, 0, 0, zone).UTC(), time.Date(2027, 3, 9, 2, 0, 0, 0, zone).UTC(), zone)
	if len(overnight) != 3 {
		t.Fatalf("overnight dates = %v, want 3 (Sunday, Monday, Tuesday)", overnight)
	}
}
