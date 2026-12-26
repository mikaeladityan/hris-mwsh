package devicesession_test

import (
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/devicesession"
)

// SR-BR2 (CODE r1 E): the decision time rounds the Postgres clock to the nearest millisecond. The input is the raw
// epoch value with a fraction, so a truncation instead of a rounding fails here.
func TestTimeFromEpochMSRoundsToTheNearestMillisecond(t *testing.T) {
	const base = 1_767_225_600_000 // an epoch millisecond in 2026
	cases := []struct {
		name string
		raw  float64
		want int64
	}{
		{"a fraction of .0 stays", base + 0.0, base},
		{"a fraction of .4 rounds down", base + 0.4, base},
		{"a fraction of .6 rounds up", base + 0.6, base + 1},
		{"a fraction of .999 rounds up", base + 0.999, base + 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := devicesession.TimeFromEpochMS(c.raw)

			if got.UnixMilli() != c.want {
				t.Fatalf("TimeFromEpochMS(%v) = %d ms, want %d ms", c.raw, got.UnixMilli(), c.want)
			}
			if got.Nanosecond()%1_000_000 != 0 {
				t.Fatalf("result %s is not whole milliseconds", got.Format("2006-01-02T15:04:05.999999999Z07:00"))
			}
		})
	}
}
