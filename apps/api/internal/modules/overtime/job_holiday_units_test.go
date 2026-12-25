package overtime

import (
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
)

// The units and the worked minutes of holiday work (plan T59, BR11, BR12). Pure tests: no database.

// AC14, AC25, BR12: the test is integer math. 100 x worked >= reference x full percent gives 2 units, then the half
// percent gives 1, else 0. The boundary values are exact: there is no division and no rounding.
func TestHolidayUnits_AC14_AC25(t *testing.T) {
	cases := []struct {
		name              string
		worked, reference int
		full, half        int
		want              int32
	}{
		{"full day exactly", 480, 480, 100, 50, 2},
		{"above the reference", 500, 480, 100, 50, 2},
		{"one minute short of full", 479, 480, 100, 50, 1},
		{"half day exactly", 240, 480, 100, 50, 1},
		{"one minute short of half", 239, 480, 100, 50, 0},
		{"nothing worked", 0, 480, 100, 50, 0},
		// 451 x 50% is 225.5: 225 minutes is below the share and 226 reaches it. An implementation that rounds the threshold
		// down to 225 gives 1 unit for 225 and fails here (tobo-r1-s9-F3).
		{"odd reference, one below the fractional half", 225, 451, 100, 50, 0},
		{"odd reference, first minute above the fractional half", 226, 451, 100, 50, 1},
		{"a lower full percent", 432, 480, 90, 50, 2},
		{"a lower full percent, one short", 431, 480, 90, 50, 1},
		{"AC30 order one, 240 of 240", 240, 240, 100, 50, 2},
		{"AC30 both arrived, 340 of 480", 340, 480, 100, 50, 1},
		{"AC30 order two first, 100 of 240", 100, 240, 100, 50, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := holidayUnits(c.worked, c.reference, c.full, c.half); got != c.want {
				t.Fatalf("holidayUnits(%d, %d, %d, %d) = %d, want %d", c.worked, c.reference, c.full, c.half, got, c.want)
			}
		})
	}
}

// AC14: two complete pairs with a break between them add the pair minutes and no break. An open pair adds nothing.
func TestHolidayRosterWorkedMinutes_AC14(t *testing.T) {
	day := func(clock string) *time.Time {
		v := jakartaTime("2027-03-13", clock)
		return &v
	}
	window := HolidayWindow{Start: jakartaTime("2027-03-13", "09:00"), End: jakartaTime("2027-03-13", "17:00")}
	pairs := []attendanceports.WorkedInterval{
		{In: day("09:00"), Out: day("12:00")},
		{In: day("13:00"), Out: day("17:00")},
		{In: day("17:30"), Open: true},
	}
	if got := workedInWindows([]HolidayWindow{window}, pairs); got != 420 {
		t.Fatalf("worked minutes = %d, want 420 (180 + 240, the break and the open pair add 0)", got)
	}
}

// A pair outside the planned window adds nothing, and a pair that crosses the window edge counts only inside it.
func TestHolidayRosterWorkedMinutesClipsToTheWindow(t *testing.T) {
	day := func(clock string) *time.Time {
		v := jakartaTime("2027-03-13", clock)
		return &v
	}
	window := HolidayWindow{Start: jakartaTime("2027-03-13", "09:00"), End: jakartaTime("2027-03-13", "17:00")}
	pairs := []attendanceports.WorkedInterval{
		{In: day("07:00"), Out: day("10:00")}, // 60 inside
		{In: day("18:00"), Out: day("20:00")}, // outside
	}
	if got := workedInWindows([]HolidayWindow{window}, pairs); got != 60 {
		t.Fatalf("worked minutes = %d, want 60", got)
	}
}

func TestHolidayWindowsMinutes(t *testing.T) {
	windows := []HolidayWindow{
		{Start: jakartaTime("2027-03-13", "09:00"), End: jakartaTime("2027-03-13", "12:00")},
		{Start: jakartaTime("2027-03-13", "13:00"), End: jakartaTime("2027-03-13", "17:00")},
	}
	if got := windowsMinutes(windows); got != 420 {
		t.Fatalf("reference minutes = %d, want 420", got)
	}
	if got := windowsMinutes(nil); got != 0 {
		t.Fatalf("reference minutes of no window = %d, want 0", got)
	}
}

// BR12, tobo-r1-s24-F2: a shift 22:00 to 02:00 has pairs under the roster day and under the day after it, and the job asks
// attendance for both.
func TestHolidayRosterPairDates(t *testing.T) {
	date, _ := time.Parse(time.DateOnly, "2027-03-13")
	day := func(offset int) time.Time { return date.AddDate(0, 0, offset) }
	cases := []struct {
		name    string
		windows []HolidayWindow
		want    []time.Time
	}{
		{"day shift", []HolidayWindow{{Start: jakartaTime("2027-03-13", "09:00"), End: jakartaTime("2027-03-13", "17:00")}}, []time.Time{day(-1), day(0)}},
		{"night shift past midnight", []HolidayWindow{{Start: jakartaTime("2027-03-13", "22:00"), End: jakartaTime("2027-03-14", "02:00")}}, []time.Time{day(-1), day(0), day(1)}},
		{"shift that ends at midnight", []HolidayWindow{{Start: jakartaTime("2027-03-13", "16:00"), End: jakartaTime("2027-03-14", "00:00")}}, []time.Time{day(-1), day(0)}},
		{"two windows, the second past midnight", []HolidayWindow{
			{Start: jakartaTime("2027-03-13", "09:00"), End: jakartaTime("2027-03-13", "12:00")},
			{Start: jakartaTime("2027-03-13", "22:00"), End: jakartaTime("2027-03-14", "02:00")},
		}, []time.Time{day(-1), day(0), day(1)}},
		{"no window", nil, []time.Time{day(-1), day(0)}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := rosterPairDates(c.windows, date, wib)
			if len(got) != len(c.want) {
				t.Fatalf("dates = %v, want %v", got, c.want)
			}
			for i := range got {
				if !got[i].Equal(c.want[i]) {
					t.Fatalf("dates = %v, want %v", got, c.want)
				}
			}
		})
	}
}

// tobo-r1-s24-F3: the job leaves a day whose last window has not ended, so windowsEnd is the latest end.
func TestHolidayWindowsEnd(t *testing.T) {
	windows := []HolidayWindow{
		{Start: jakartaTime("2027-03-13", "22:00"), End: jakartaTime("2027-03-14", "06:00")},
		{Start: jakartaTime("2027-03-13", "09:00"), End: jakartaTime("2027-03-13", "12:00")},
		// No length, and later than the last valid end: a windowsEnd that drops the End.After(Start) check returns 07:00
		// (tobo-r2-r2-s4-F1).
		{Start: jakartaTime("2027-03-14", "07:00"), End: jakartaTime("2027-03-14", "07:00")},
	}
	if got, want := windowsEnd(windows), jakartaTime("2027-03-14", "06:00"); !got.Equal(want) {
		t.Fatalf("windowsEnd = %v, want %v", got, want)
	}
	if got := windowsEnd(nil); !got.IsZero() {
		t.Fatalf("windowsEnd of no window = %v, want zero", got)
	}
}
