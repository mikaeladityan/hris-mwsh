package importrun

import (
	"testing"
	"time"
)

// The cleanup runs at 03:30 WIB, 30 minutes after the activity log run (plan N4).
func TestDailyAt0330WIB(t *testing.T) {
	jakarta := time.FixedZone("WIB", 7*60*60)
	cases := []struct{ now, want time.Time }{
		{time.Date(2026, 12, 23, 0, 0, 0, 0, jakarta), time.Date(2026, 12, 23, 3, 30, 0, 0, jakarta)},
		{time.Date(2026, 12, 23, 3, 29, 59, 0, jakarta), time.Date(2026, 12, 23, 3, 30, 0, 0, jakarta)},
		{time.Date(2026, 12, 23, 3, 30, 0, 0, jakarta), time.Date(2026, 12, 24, 3, 30, 0, 0, jakarta)},
		{time.Date(2026, 12, 23, 20, 0, 0, 0, time.UTC), time.Date(2026, 12, 24, 3, 30, 0, 0, jakarta)}, // 03:00 WIB next day, still before 03:30
		{time.Date(2026, 12, 31, 23, 0, 0, 0, jakarta), time.Date(2027, 1, 1, 3, 30, 0, 0, jakarta)},
	}
	for _, tc := range cases {
		if got := (dailyAt0330WIB{}).Next(tc.now); !got.Equal(tc.want) {
			t.Errorf("Next(%v) = %v, want %v", tc.now, got, tc.want)
		}
	}
}
