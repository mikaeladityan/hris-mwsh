package attendance

import (
	"testing"
	"time"
)

// README → Code invariants: the values of constants.go equal the table. A drift is a change of a business rule and
// needs the review of the README (AC41).
func TestCodeInvariantsEqualTheReadmeTable(t *testing.T) {
	ints := []struct {
		name      string
		got, want int
	}{
		{"occurrences per date (BR4)", maxOccurrencesPerDate, 3},
		{"next work look-ahead days (BR15)", nextWorkLookAheadDays, 14},
		{"max speed km/h (BR32)", maxSpeedKmh, 120},
		{"note min (BR48)", noteMinLength, 10},
		{"note max (BR48)", noteMaxLength, 500},
		{"reason min (BR22)", reasonMinLength, 10},
		{"reason max (BR22)", reasonMaxLength, 1000},
		{"correction alert (BR44)", correctionAlertPerActorPerDay, 20},
		{"photo bytes (BR45)", photoMaxBytes, 2 * 1024 * 1024},
		{"punch rate (BR45)", punchRatePerMinute, 20},
		{"radius min (BR11)", radiusMinMeters, 1},
		{"radius max (BR11)", radiusMaxMeters, 10000},
		{"zones per version (BR11)", maxZonesPerVersion, 100},
		{"history cap (BR28)", historyCapRows, 2000},
		{"export days (BR29)", exportMaxDays, 366},
		{"max page size", maxPageSize, 100},
		{"default page size", defaultPageSize, 25},
		{"lookup take", lookupMaxTake, 50},
	}
	for _, c := range ints {
		if c.got != c.want {
			t.Errorf("%s = %d, want %d", c.name, c.got, c.want)
		}
	}
	durations := []struct {
		name      string
		got, want time.Duration
	}{
		{"challenge life (BR36)", challengeLife, 120 * time.Second},
		{"position skew (BR36)", positionSkew, 60 * time.Second},
		{"attempt retention (BR41)", attemptRetention, 90 * 24 * time.Hour},
		{"evidence URL life (BR47)", evidenceURLLife, 60 * time.Second},
		{"status job interval (BR19)", statusJobEvery, 15 * time.Minute},
	}
	for _, c := range durations {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
	// The punch body holds the photo, so its limit is above the photo limit (BR45, AC58).
	if punchBodyLimit <= photoMaxBytes {
		t.Errorf("punch body limit %d must exceed the photo limit %d", punchBodyLimit, photoMaxBytes)
	}
	if writeBodyLimit <= 0 {
		t.Errorf("write body limit = %d", writeBodyLimit)
	}
}
