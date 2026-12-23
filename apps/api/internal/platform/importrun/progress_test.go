package importrun

import (
	"math"
	"testing"
)

// D12: progressOf must not overflow for any input of the exported AdvanceTx.
func TestProgressOf(t *testing.T) {
	cases := []struct{ done, total, want int }{
		{0, 3, 0},
		{1, 3, 33},
		{2, 3, 67},
		{3, 3, 100},
		{5, 3, 100}, // done past total stays at 100
		{-5, 3, 0},  // a negative done stays at 0
		{1, 0, 0},   // no total
		{1, -2, 0},  // a bad total
		{math.MaxInt, math.MaxInt, 100},
		{math.MaxInt / 2, math.MaxInt, 50},
		{math.MaxInt, 3, 100},
		{1, math.MaxInt, 0},
		{math.MinInt, math.MaxInt, 0},
	}
	for _, tc := range cases {
		if got := progressOf(tc.done, tc.total); got != tc.want {
			t.Errorf("progressOf(%d, %d) = %d, want %d", tc.done, tc.total, got, tc.want)
		}
	}
}
