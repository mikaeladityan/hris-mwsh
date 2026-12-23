package plannedwork_test

import (
	"context"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/app"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// fakeCalendar is the calendar port of a test: the entries of a date, the same for every company and location.
// It stands in for the calendar reader of another branch (plan N6), a dependency of the unit under test.
type fakeCalendar map[string][]plannedwork.CalendarDay

func (c fakeCalendar) DayEntries(_ context.Context, _ plannedwork.DBTX, _, _ string, day time.Time) ([]plannedwork.CalendarDay, error) {
	return c[day.Format(time.DateOnly)], nil
}

// seedSettings writes the production catalog and its first values, as cmd/migrate does. The first values take
// effect from 2026-01-01, before every date of the tests.
func seedSettings(t *testing.T, f *fixture) {
	t.Helper()
	reg, err := app.NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.SyncCatalog(context.Background(), f.pool, reg, date("2026-01-01")); err != nil {
		t.Fatal(err)
	}
}

// halfDayReader is a reader with the Settings reader and a calendar.
func halfDayReader(cal fakeCalendar) *plannedwork.Reader {
	return plannedwork.NewReader(plannedwork.WithSettings(settings.NewReader()), plannedwork.WithCalendar(cal))
}

func resolveWith(t *testing.T, r *plannedwork.Reader, f *fixture, employee, day string) plannedwork.Answer {
	t.Helper()
	got, err := r.ResolveWork(context.Background(), f.db, employee, date(day))
	if err != nil {
		t.Fatalf("ResolveWork(%s): %v", day, err)
	}
	return got
}

// storeShiftPattern makes a SHIFT pattern of company A assigned to location A, with one open version.
func storeShiftPattern(f *fixture) (pattern, version string) {
	pattern = f.pattern(f.companyA, "STORE", "SHIFT")
	version = f.version(pattern, "SHIFT", 1, "2027-01-01", "")
	f.assign(f.companyA, pattern, "LOCATION", f.locA, "2027-01-01", "")
	return pattern, version
}
