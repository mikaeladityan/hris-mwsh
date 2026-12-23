package schedule_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// A period start before the effective date of the roster Settings has no value (Settings BR7). It answers 422 on
// the field period_start, never 500.
func TestCreateRosterBeforeSettingsEffectiveDate(t *testing.T) {
	e := newEnv(t)
	e.rosterSettings("")
	e.exec(`UPDATE settings_parameter_versions SET effective_from = '2027-03-01'::date WHERE parameter_key = ANY($1::text[])`,
		[]string{keyPeriodDays, keyStartWeekday})
	e.shiftPatternFor(e.location, "Toko", shift("I", "07:00", "15:00"))

	_, err := e.createRoster(e.ctx, e.location, "2027-02-22", false)
	wantErr(t, err, 422, "VALIDATION_ERROR")
	var appErr *httpx.AppError
	if !errors.As(err, &appErr) || !strings.Contains(fmt.Sprintf("%+v", appErr.Details), "period_start") {
		t.Fatalf("want a field error on period_start, got %#v", err)
	}
	if n := e.count(`SELECT count(*) FROM schedule_rosters`); n != 0 {
		t.Fatalf("rosters = %d, want 0", n)
	}
}

// A bulk fill that starts before the effective date of the roster Settings answers 422 on period_start and writes
// nothing, for the dry run and for the real request.
func TestBulkFillBeforeSettingsEffectiveDate(t *testing.T) {
	e, team := bulkEnv(t)
	e.exec(`UPDATE settings_parameter_versions SET effective_from = '2027-03-01'::date WHERE parameter_key = ANY($1::text[])`,
		[]string{keyPeriodDays, keyStartWeekday})
	before := e.written()
	in := valueFill(e.fillBase("2027-02-22", "2027-03-15"), team, weekdays(1, 2, 3), shiftValue("I"))

	_, err := e.dry(in)
	wantErr(t, err, 422, "VALIDATION_ERROR")
	_, err = e.svc.BulkFill(e.ctx, in)
	wantErr(t, err, 422, "VALIDATION_ERROR")
	var appErr *httpx.AppError
	if !errors.As(err, &appErr) || !strings.Contains(fmt.Sprintf("%+v", appErr.Details), "period_start") {
		t.Fatalf("want a field error on period_start, got %#v", err)
	}
	e.assertSame("bulk fill before the Settings effective date", before)
}
