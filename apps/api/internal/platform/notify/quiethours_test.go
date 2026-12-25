package notify_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
)

// quietHours parses a value like the Check hook and the worker do. The value is always enabled here.
func quietHours(t *testing.T, start, end, zone string) notify.QuietHours {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"enabled": true, "start": start, "end": end, "time_zone": zone})
	if err != nil {
		t.Fatal(err)
	}
	q, err := notify.ParseQuietHours(raw)
	if err != nil {
		t.Fatalf("ParseQuietHours(%s): %v", raw, err)
	}
	return q
}

func utc(year int, month time.Month, day, hour, minute, second int) time.Time {
	return time.Date(year, month, day, hour, minute, second, 0, time.UTC)
}

// AC80, AC81: the window start is inside and the end is outside, to the second.
func TestInWindowBoundaries(t *testing.T) {
	jakarta, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatal(err)
	}
	at := func(h, m, s int) time.Time { return time.Date(2026, 12, 24, h, m, s, 0, jakarta) }
	same := quietHours(t, "13:00", "15:00", "Asia/Jakarta")
	across := quietHours(t, "22:00", "06:00", "Asia/Jakarta")
	cases := []struct {
		name string
		q    notify.QuietHours
		now  time.Time
		want bool
	}{
		{"same day 12:59", same, at(12, 59, 0), false},
		{"same day 13:00:00", same, at(13, 0, 0), true},
		{"same day 14:00", same, at(14, 0, 0), true},
		{"same day 14:59:59", same, at(14, 59, 59), true},
		{"same day 15:00:00", same, at(15, 0, 0), false},
		{"across 21:59", across, at(21, 59, 0), false},
		{"across 22:00", across, at(22, 0, 0), true},
		{"across 23:59", across, at(23, 59, 0), true},
		{"across 00:00", across, at(0, 0, 0), true},
		{"across 05:59", across, at(5, 59, 0), true},
		{"across 06:00", across, at(6, 0, 0), false},
	}
	for _, c := range cases {
		if got := c.q.InWindow(c.now); got != c.want {
			t.Errorf("%s: InWindow = %v, want %v", c.name, got, c.want)
		}
	}
}

// BR54: a value with enabled false is never inside a window.
func TestADisabledValueIsNeverInsideTheWindow(t *testing.T) {
	q, err := notify.ParseQuietHours(json.RawMessage(`{"enabled":false,"start":"22:00","end":"06:00","time_zone":"Asia/Jakarta"}`))
	if err != nil {
		t.Fatal(err)
	}
	if q.InWindow(utc(2026, 12, 24, 16, 30, 0)) {
		t.Fatal("a disabled value must not be inside the window")
	}
}

// AC78, AC80, AC81, AC82, AC95, AC97: the wake time of a run inside the window.
func TestWindowEnd(t *testing.T) {
	cases := []struct {
		name  string
		q     notify.QuietHours
		now   time.Time
		want  time.Time
		clock string // the local clock at the wake time, "" when the case is the skipped end
		zone  string
	}{
		// AC78: 23:30 WIB is 16:30 UTC; the end is 06:00 WIB of the next day, 23:00 UTC.
		{"AC78 after 23:30", quietHours(t, "22:00", "06:00", "Asia/Jakarta"), utc(2026, 12, 24, 16, 30, 0), utc(2026, 12, 24, 23, 0, 0), "06:00", "Asia/Jakarta"},
		// AC80: same-day window.
		{"AC80 at start", quietHours(t, "13:00", "15:00", "Asia/Jakarta"), utc(2026, 12, 24, 6, 0, 0), utc(2026, 12, 24, 8, 0, 0), "15:00", "Asia/Jakarta"},
		{"AC80 mid window", quietHours(t, "13:00", "15:00", "Asia/Jakarta"), utc(2026, 12, 24, 7, 0, 0), utc(2026, 12, 24, 8, 0, 0), "15:00", "Asia/Jakarta"},
		// AC81: 05:59 WIB is 22:59 UTC the day before; the end is 06:00 WIB, 23:00 UTC the same day.
		{"AC81 05:59", quietHours(t, "22:00", "06:00", "Asia/Jakarta"), utc(2026, 12, 24, 22, 59, 0), utc(2026, 12, 24, 23, 0, 0), "06:00", "Asia/Jakarta"},
		// AC82: 23:00 WIT is 14:00 UTC; the end is 06:00 WIT of 12-25, 21:00 UTC.
		{"AC82 Jayapura", quietHours(t, "22:00", "06:00", "Asia/Jayapura"), utc(2026, 12, 24, 14, 0, 0), utc(2026, 12, 24, 21, 0, 0), "06:00", "Asia/Jayapura"},
		// AC95: UTC, EST5EDT and GMT have no area.
		{"AC95 UTC", quietHours(t, "22:00", "06:00", "UTC"), utc(2026, 12, 24, 23, 0, 0), utc(2026, 12, 25, 6, 0, 0), "06:00", "UTC"},
		{"AC95 GMT", quietHours(t, "22:00", "06:00", "GMT"), utc(2026, 12, 24, 23, 0, 0), utc(2026, 12, 25, 6, 0, 0), "06:00", "GMT"},
		{"AC95 EST5EDT", quietHours(t, "22:00", "06:00", "EST5EDT"), utc(2026, 12, 25, 4, 0, 0), utc(2026, 12, 25, 11, 0, 0), "06:00", "EST5EDT"},
		// AC97 (BR59): skipped end. 06:30 UTC is 01:30 EST; 02:30 does not exist on 2026-03-08.
		{"AC97 skipped end", quietHours(t, "22:00", "02:30", "America/New_York"), utc(2026, 3, 8, 6, 30, 0), utc(2026, 3, 8, 7, 0, 0), "", "America/New_York"},
		// AC97 repeated end, first occurrence: 04:30 UTC is 00:30 EDT; 01:30 EDT is 05:30 UTC.
		{"AC97 repeated first", quietHours(t, "22:00", "01:30", "America/New_York"), utc(2026, 11, 1, 4, 30, 0), utc(2026, 11, 1, 5, 30, 0), "01:30", "America/New_York"},
		// AC97 repeated end, between the occurrences: 06:10 UTC is 01:10 EST; 01:30 EST is 06:30 UTC.
		{"AC97 repeated second", quietHours(t, "22:00", "01:30", "America/New_York"), utc(2026, 11, 1, 6, 10, 0), utc(2026, 11, 1, 6, 30, 0), "01:30", "America/New_York"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if !c.q.InWindow(c.now) {
				t.Fatalf("the run %s must be inside the window", c.now)
			}
			got, ok := c.q.WindowEnd(c.now)
			if !ok {
				t.Fatal("WindowEnd found no end")
			}
			if !got.Equal(c.want) {
				t.Fatalf("WindowEnd = %s, want %s", got.UTC(), c.want)
			}
			if !got.After(c.now) {
				t.Fatalf("the wake time %s is not after the run %s", got, c.now)
			}
			if got.Sub(c.now) <= 0 {
				t.Fatal("the snooze must be positive")
			}
			if c.clock != "" {
				zone, err := time.LoadLocation(c.zone)
				if err != nil {
					t.Fatal(err)
				}
				if read := got.In(zone).Format("15:04"); read != c.clock {
					t.Fatalf("the local clock at the wake time reads %s, want %s", read, c.clock)
				}
			}
		})
	}
}

// AC97: the snooze lengths that the plan states.
func TestWindowEndSnoozeLengths(t *testing.T) {
	cases := []struct {
		name string
		q    notify.QuietHours
		now  time.Time
		want time.Duration
	}{
		{"skipped end", quietHours(t, "22:00", "02:30", "America/New_York"), utc(2026, 3, 8, 6, 30, 0), 30 * time.Minute},
		{"repeated first", quietHours(t, "22:00", "01:30", "America/New_York"), utc(2026, 11, 1, 4, 30, 0), time.Hour},
		{"repeated second", quietHours(t, "22:00", "01:30", "America/New_York"), utc(2026, 11, 1, 6, 10, 0), 20 * time.Minute},
	}
	for _, c := range cases {
		got, ok := c.q.WindowEnd(c.now)
		if !ok || got.Sub(c.now) != c.want {
			t.Errorf("%s: snooze = %v (ok %v), want %v", c.name, got.Sub(c.now), ok, c.want)
		}
	}
}

// A wake a few milliseconds early inside the window still gives a positive snooze.
func TestWindowEndAfterASubSecondRun(t *testing.T) {
	q := quietHours(t, "22:00", "06:00", "UTC")
	now := time.Date(2026, 12, 25, 5, 59, 59, 900_000_000, time.UTC)
	got, ok := q.WindowEnd(now)
	if !ok || !got.Equal(utc(2026, 12, 25, 6, 0, 0)) {
		t.Fatalf("WindowEnd = %s (ok %v), want 06:00:00 UTC", got, ok)
	}
}

// AC88, AC95, BR50, BR54: the parser is the Check hook and the worker reader.
func TestParseQuietHours(t *testing.T) {
	ok := []string{
		`{"enabled":true,"start":"22:00","end":"06:00","time_zone":"Asia/Jakarta"}`,
		`{"enabled":false,"start":"22:00","end":"06:00","time_zone":"Asia/Jakarta"}`,
		`{"enabled":true,"start":"00:00","end":"23:59","time_zone":"UTC"}`,
		`{"enabled":true,"start":"22:00","end":"06:00","time_zone":"EST5EDT"}`,
		`{"enabled":true,"start":"22:00","end":"06:00","time_zone":"GMT"}`,
	}
	for _, raw := range ok {
		if err := notify.CheckQuietHours(json.RawMessage(raw)); err != nil {
			t.Errorf("CheckQuietHours(%s) = %v, want nil", raw, err)
		}
	}
	bad := map[string]string{
		"equal times":        `{"enabled":true,"start":"22:00","end":"22:00","time_zone":"Asia/Jakarta"}`,
		"unknown zone":       `{"enabled":true,"start":"22:00","end":"06:00","time_zone":"Mars/Base"}`,
		"Local":              `{"enabled":true,"start":"22:00","end":"06:00","time_zone":"Local"}`,
		"local lower case":   `{"enabled":true,"start":"22:00","end":"06:00","time_zone":"local"}`,
		"empty zone":         `{"enabled":true,"start":"22:00","end":"06:00","time_zone":""}`,
		"path in zone":       `{"enabled":true,"start":"22:00","end":"06:00","time_zone":"../etc/passwd"}`,
		"start 24:00":        `{"enabled":true,"start":"24:00","end":"06:00","time_zone":"Asia/Jakarta"}`,
		"end 6:5":            `{"enabled":true,"start":"22:00","end":"6:5","time_zone":"Asia/Jakarta"}`,
		"missing enabled":    `{"start":"22:00","end":"06:00","time_zone":"Asia/Jakarta"}`,
		"extra property":     `{"enabled":true,"start":"22:00","end":"06:00","time_zone":"Asia/Jakarta","extra":1}`,
		"enabled not bool":   `{"enabled":"yes","start":"22:00","end":"06:00","time_zone":"Asia/Jakarta"}`,
		"not an object":      `[]`,
		"not JSON":           `{broken`,
		"zone over 64 chars": `{"enabled":true,"start":"22:00","end":"06:00","time_zone":"Aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`,
		// encoding/json matches property names without case. The schema does not (BR54, AC84).
		"property name in another case": `{"ENABLED":true,"start":"22:00","end":"06:00","time_zone":"Asia/Jakarta"}`,
		"time zone name in snake case":  `{"enabled":true,"start":"22:00","end":"06:00","timeZone":"Asia/Jakarta"}`,
	}
	for name, raw := range bad {
		if err := notify.CheckQuietHours(json.RawMessage(raw)); err == nil {
			t.Errorf("%s: CheckQuietHours(%s) = nil, want an error", name, raw)
		}
	}
	// The length limit is its own cause: a name over 64 characters fails on the pattern text, while an
	// unknown but well-formed name fails later, on the host load.
	if err := notify.CheckQuietHours(json.RawMessage(bad["zone over 64 chars"])); err == nil || !strings.Contains(err.Error(), "breaks the pattern") {
		t.Errorf("zone over 64 chars: error = %v, want the pattern error", err)
	}
	if err := notify.CheckQuietHours(json.RawMessage(bad["unknown zone"])); err == nil || !strings.Contains(err.Error(), "cannot load") {
		t.Errorf("unknown zone: error = %v, want the load error", err)
	}
}
