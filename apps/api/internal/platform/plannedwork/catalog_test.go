package plannedwork_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/archtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

type wantParameter struct {
	key       settings.Key
	valueType settings.ValueType
	unit      string
	scopes    []settings.ScopeLevel
	first     string
}

var (
	narrow = []settings.ScopeLevel{settings.LevelGlobal, settings.LevelCompany, settings.LevelLocation}
	wide   = []settings.ScopeLevel{settings.LevelGlobal, settings.LevelCompany}
	all    = []settings.ScopeLevel{
		settings.LevelGlobal, settings.LevelCompany, settings.LevelLocation, settings.LevelDivision,
		settings.LevelPosition, settings.LevelEmployeeType, settings.LevelEmployee,
	}
)

// N5 and the Settings delta of docs/modules/settings/README.md: the eleven keys, their types, units,
// scope levels, and first values. The test lists each variable, so a renamed variable fails to compile.
func wantParameters() []wantParameter {
	return []wantParameter{
		{plannedwork.KeyRosterPeriodDays, settings.ValueInteger, "days", narrow, `7`},
		{plannedwork.KeyRosterStartWeekday, settings.ValueInteger, "", narrow, `1`},
		{plannedwork.KeyAttendanceWindow, settings.ValueObject, "", all, `{"before_minutes":60,"after_minutes":60}`},
		{plannedwork.KeyFlexibleLimits, settings.ValueObject, "", narrow,
			`{"enabled":false,"max_start_shift_minutes":0,"max_end_shift_minutes":0}`},
		{plannedwork.KeyBreakMinContinuousMinutes, settings.ValueInteger, "minutes", wide, `240`},
		{plannedwork.KeyRosterCorrectionMaxDays, settings.ValueInteger, "days", wide, `7`},
		{plannedwork.KeyConflictRules, settings.ValueObject, "", wide,
			`{"EMPTY_SHIFT":{"enabled":true},"WEEKLY_OFF_COUNT":{"enabled":true},"MIN_REST":{"enabled":true},` +
				`"TIME_ZONE":{"enabled":true},"PLACEMENT_MISMATCH":{"enabled":true},"MODE_ON_DAY_OFF":{"enabled":true},` +
				`"MODE_ARRANGEMENT_MISMATCH":{"enabled":true},"EMPTY_WORK_MODE":{"enabled":true}}`},
		{plannedwork.KeyRestMinHoursBetweenShifts, settings.ValueInteger, "hours", wide, `11`},
		{plannedwork.KeyRestWeeklyWindowDays, settings.ValueInteger, "days", wide, `7`},
		{plannedwork.KeyRestWeeklyDaysOff, settings.ValueInteger, "days", wide, `1`},
		{plannedwork.KeyRosterBulkMaxPeriods, settings.ValueInteger, "periods", wide, `13`},
		{plannedwork.KeyPatternDefaultBreak, settings.ValueObject, "", wide, `{"minutes":60,"paid":false}`},
		{plannedwork.KeyWorkModeByArrangement, settings.ValueObject, "", wide, `{}`},
		{plannedwork.KeyCycleMaxWeeks, settings.ValueInteger, "weeks", wide, `8`},
	}
}

func registry(t *testing.T) *settings.Registry {
	t.Helper()
	reg := settings.NewRegistry()
	if err := plannedwork.RegisterCatalog(reg); err != nil {
		t.Fatal(err)
	}
	return reg
}

func compact(s string) string { return strings.NewReplacer(" ", "", "\n", "", "\t", "").Replace(s) }

// AC29, AC127, BR20, BR59, N5: the catalog holds the eleven keys of T8 and the three keys of T57 (fourteen).
// The two import keys of T44 bring the total to the sixteen of AC127. Each key has its type, unit, scope
// levels, and first value, is not sensitive, and belongs to the owner module "schedule".
func TestRegisterCatalogHoldsTheFourteenScheduleKeysWithTheirDefaults(t *testing.T) {
	got := map[string]settings.Parameter{}
	for _, p := range registry(t).Parameters() {
		got[p.Key.String()] = p
	}
	want := wantParameters()
	if len(got) != len(want) || len(want) != 14 {
		t.Fatalf("parameters = %d, want %d (fourteen keys)", len(got), len(want))
	}
	for _, w := range want {
		name := w.key.String()
		p, ok := got[name]
		if !ok {
			t.Fatalf("key %s is missing", name)
		}
		if !strings.HasPrefix(name, "schedule.") || p.OwnerModule != "schedule" {
			t.Errorf("%s: owner module = %q, want schedule", name, p.OwnerModule)
		}
		if p.ValueType != w.valueType || p.Unit != w.unit {
			t.Errorf("%s: type = %s, unit = %q; want %s, %q", name, p.ValueType, p.Unit, w.valueType, w.unit)
		}
		if p.Sensitive {
			t.Errorf("%s: sensitive; the schedule keys have no approval flow", name)
		}
		if !slices.Equal(p.ScopeLevels, w.scopes) {
			t.Errorf("%s: scope levels = %v, want %v", name, p.ScopeLevels, w.scopes)
		}
		if compact(string(p.FirstValue)) != w.first {
			t.Errorf("%s: first value = %s, want %s", name, p.FirstValue, w.first)
		}
		if p.Name == "" || p.Description == "" {
			t.Errorf("%s: name and description must be set", name)
		}
	}
}

// BR14, BR20: the conflict rules object holds a switch for five WARN rules and no severity. The three
// BLOCK rules have no entry (fixed, always on), so a body that names one is refused by the value schema.
func TestConflictRulesSchemaHasNoSeverityAndNoBlockRule(t *testing.T) {
	base := parameterOf(t, plannedwork.KeyConflictRules)
	good := `{"EMPTY_SHIFT":{"enabled":true},"WEEKLY_OFF_COUNT":{"enabled":false},"MIN_REST":{"enabled":true},` +
		`"TIME_ZONE":{"enabled":true},"PLACEMENT_MISMATCH":{"enabled":true},"MODE_ON_DAY_OFF":{"enabled":true},` +
		`"MODE_ARRANGEMENT_MISMATCH":{"enabled":false},"EMPTY_WORK_MODE":{"enabled":true}}`
	for name, tc := range map[string]struct {
		value  string
		accept bool
	}{
		"a switch turned off": {good, true},
		// A version stored before the UX delta holds the first five entries only (BR3 sync).
		"the five older rules": {`{"EMPTY_SHIFT":{"enabled":true},"WEEKLY_OFF_COUNT":{"enabled":true},"MIN_REST":{"enabled":true},` +
			`"TIME_ZONE":{"enabled":true},"PLACEMENT_MISMATCH":{"enabled":true}}`, true},
		"a work-mode severity":     {strings.Replace(good, `"EMPTY_WORK_MODE":{"enabled":true}`, `"EMPTY_WORK_MODE":{"enabled":true,"severity":"BLOCK"}`, 1), false},
		"MODE_WITHOUT_HOURS entry": {strings.TrimSuffix(good, "}") + `,"MODE_WITHOUT_HOURS":{"enabled":false}}`, false},
		"a severity field":         {strings.Replace(good, `"EMPTY_SHIFT":{"enabled":true}`, `"EMPTY_SHIFT":{"enabled":true,"severity":"BLOCK"}`, 1), false},
		"a BLOCK rule entry":       {strings.TrimSuffix(good, "}") + `,"OVERLAP":{"enabled":false}}`, false},
		"a missing rule":           {`{"EMPTY_SHIFT":{"enabled":true}}`, false},
		"a non-boolean switch":     {strings.Replace(good, `"MIN_REST":{"enabled":true}`, `"MIN_REST":{"enabled":"yes"}`, 1), false},
		"a rule without switch":    {strings.Replace(good, `"TIME_ZONE":{"enabled":true}`, `"TIME_ZONE":{}`, 1), false},
	} {
		t.Run(name, func(t *testing.T) { expectSchema(t, base, tc.value, tc.accept) })
	}
}

// The value schemas hold the limits of the Settings delta. Each case is one edge value: the registry
// checks a first value against the schema of its parameter, so a refused value shows in AddParameter.
func TestValueSchemasHoldTheLimitsOfTheSettingsDelta(t *testing.T) {
	type edge struct {
		key  settings.Key
		ok   []string
		fail []string
	}
	for _, e := range []edge{
		{plannedwork.KeyRosterPeriodDays, []string{`1`, `31`}, []string{`0`, `32`, `7.5`, `"7"`}},
		{plannedwork.KeyRosterStartWeekday, []string{`1`, `7`}, []string{`0`, `8`}},
		{plannedwork.KeyAttendanceWindow,
			[]string{`{"before_minutes":0,"after_minutes":720}`},
			[]string{`{"before_minutes":-1,"after_minutes":0}`, `{"before_minutes":0,"after_minutes":721}`, `{"before_minutes":0}`,
				`{"before_minutes":0,"after_minutes":0,"extra":1}`}},
		{plannedwork.KeyFlexibleLimits,
			[]string{`{"enabled":true,"max_start_shift_minutes":720,"max_end_shift_minutes":0}`},
			[]string{`{"enabled":"true","max_start_shift_minutes":0,"max_end_shift_minutes":0}`,
				`{"enabled":true,"max_start_shift_minutes":721,"max_end_shift_minutes":0}`,
				`{"enabled":true,"max_start_shift_minutes":0}`}},
		{plannedwork.KeyBreakMinContinuousMinutes, []string{`0`, `1440`}, []string{`-1`, `1441`}},
		{plannedwork.KeyRosterCorrectionMaxDays, []string{`0`, `90`}, []string{`-1`, `91`}},
		{plannedwork.KeyRestMinHoursBetweenShifts, []string{`0`, `48`}, []string{`-1`, `49`}},
		{plannedwork.KeyRestWeeklyWindowDays, []string{`1`, `31`}, []string{`0`, `32`}},
		{plannedwork.KeyRestWeeklyDaysOff, []string{`0`, `7`}, []string{`-1`, `8`}},
		{plannedwork.KeyRosterBulkMaxPeriods, []string{`1`, `52`}, []string{`0`, `53`}},
		{plannedwork.KeyCycleMaxWeeks, []string{`1`, `52`}, []string{`0`, `53`}},
		{plannedwork.KeyPatternDefaultBreak,
			[]string{`{"minutes":0,"paid":true}`, `{"minutes":480,"paid":false}`},
			[]string{`{"minutes":-1,"paid":true}`, `{"minutes":481,"paid":true}`, `{"minutes":60}`, `{"minutes":60,"paid":"no"}`}},
		// BR48: a code that no item has is valid here; the reader ignores it. An unknown word is refused.
		{plannedwork.KeyWorkModeByArrangement,
			[]string{`{}`, `{"FULL_WFO":"ALWAYS_WFO","NO_SUCH_ITEM":"SCHEDULED","FULL_WFA":"ALWAYS_WFA"}`},
			[]string{`{"FULL_WFO":"ALWAYS_HOME"}`, `{"FULL_WFO":1}`, `[]`}},
	} {
		base := parameterOf(t, e.key)
		for _, v := range e.ok {
			t.Run(e.key.String()+" accepts "+v, func(t *testing.T) { expectSchema(t, base, v, true) })
		}
		for _, v := range e.fail {
			t.Run(e.key.String()+" refuses "+v, func(t *testing.T) { expectSchema(t, base, v, false) })
		}
	}
}

// BR35: every key literal of this package is declared in the catalog (the archtest of ADR 0036 §3).
func TestEveryKeyOfThePackageIsDeclaredInTheCatalog(t *testing.T) {
	vs, err := archtest.CheckSettingsKeys(".")
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 0 {
		t.Fatalf("violations = %v, want none", vs)
	}
}

func parameterOf(t *testing.T, key settings.Key) settings.Parameter {
	t.Helper()
	for _, p := range registry(t).Parameters() {
		if p.Key == key {
			return p
		}
	}
	t.Fatalf("key %s is not registered", key)
	return settings.Parameter{}
}

// expectSchema adds a copy of the parameter with the given first value to a fresh registry. The registry
// refuses a first value that breaks the value schema.
func expectSchema(t *testing.T, base settings.Parameter, value string, accept bool) {
	t.Helper()
	if !json.Valid([]byte(value)) {
		t.Fatalf("test value %q is not JSON", value)
	}
	p := base
	p.FirstValue = json.RawMessage(value)
	err := settings.NewRegistry().AddParameter(p)
	switch {
	case accept && err != nil:
		t.Fatalf("value %s refused: %v", value, err)
	case !accept && err == nil:
		t.Fatalf("value %s accepted, want refused", value)
	}
}
