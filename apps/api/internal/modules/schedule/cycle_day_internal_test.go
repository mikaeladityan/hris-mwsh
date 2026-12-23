package schedule

import (
	"testing"
	"time"
)

// AC114 (BR53): the day number of a date in a Siklus of 4 weeks with the anchor 2026-12-21. A date before the anchor uses
// the same formula with a floor modulo.
func TestAC114_TheDayNumberOfADate(t *testing.T) {
	anchor := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		day  string
		want int
	}{
		{"2026-12-21", 1},
		{"2027-01-05", 16},
		{"2027-01-18", 1},
		{"2026-12-14", 22},
		{"2027-01-04", 15},
		{"2027-01-17", 28},
		{"2026-12-20", 28},
	}
	for _, c := range cases {
		day, err := time.Parse(time.DateOnly, c.day)
		if err != nil {
			t.Fatal(err)
		}
		if got := cycleDayNo(anchor, day, 4); got != c.want {
			t.Errorf("cycleDayNo(%s) = %d, want %d", c.day, got, c.want)
		}
	}
}
