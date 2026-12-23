package schedule_test

import (
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
)

const keyDefaultBreak = "schedule.pattern.default_break"

// seedDefaultBreak writes the Settings key with one global version.
func (e *env) seedDefaultBreak(value string) {
	e.t.Helper()
	e.exec(`DELETE FROM settings_parameter_versions WHERE parameter_key = $1`, keyDefaultBreak)
	e.exec(`DELETE FROM settings_parameters WHERE key = $1`, keyDefaultBreak)
	e.exec(`INSERT INTO settings_parameters (key, owner_module, name, value_type, value_schema, scope_levels, updated_at)
		VALUES ($1, 'schedule', $1, 'object', '{}', ARRAY['global','company']::settings_scope_level[], now())`, keyDefaultBreak)
	e.exec(`INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, effective_to, updated_at)
		VALUES ($1, 'global', $2::jsonb, '2020-01-01'::date, NULL, now())`, keyDefaultBreak, value)
}

// AC125, BR59: the lookup answers the Settings value (60 minutes unpaid) and follows a changed value. The
// route has the same 401 and 403 checks as every route (TestRoutesRequireAuthentication, TestRoutesRequirePermission).
func TestLookupPatternDefaultsFollowsSettings(t *testing.T) {
	e := newHTTPEnv(t)
	tok := e.token("schedule:manage")
	e.seedDefaultBreak(`{"minutes":60,"paid":false}`)
	got := decode[contract.ResponseSchedulePatternDefaults](t, e.do("GET", apiDefaults, tok, nil), 200)
	if got.DefaultBreakMinutes != 60 || got.DefaultBreakPaid {
		t.Fatalf("defaults = %+v, want 60 minutes unpaid", got)
	}
	e.seedDefaultBreak(`{"minutes":45,"paid":true}`)
	got = decode[contract.ResponseSchedulePatternDefaults](t, e.do("GET", apiDefaults, tok, nil), 200)
	if got.DefaultBreakMinutes != 45 || !got.DefaultBreakPaid {
		t.Fatalf("defaults after a change = %+v, want 45 minutes paid", got)
	}
}
