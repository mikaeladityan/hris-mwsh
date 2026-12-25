package settings

import (
	"bytes"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"

	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

func timeOffCatalog(t *testing.T) map[string]platformsettings.Parameter {
	t.Helper()
	reg := platformsettings.NewRegistry()
	if err := RegisterCatalog(reg); err != nil {
		t.Fatal(err)
	}
	out := map[string]platformsettings.Parameter{}
	for _, p := range reg.Parameters() {
		out[p.Key.String()] = p
	}
	return out
}

// schemaAccepts reports whether the value passes the value schema of the parameter.
func schemaAccepts(t *testing.T, p platformsettings.Parameter, value string) bool {
	t.Helper()
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(p.ValueSchema))
	if err != nil {
		t.Fatal(err)
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource("urn:test:schema", doc); err != nil {
		t.Fatal(err)
	}
	schema, err := compiler.Compile("urn:test:schema")
	if err != nil {
		t.Fatal(err)
	}
	instance, err := jsonschema.UnmarshalJSON(bytes.NewReader([]byte(value)))
	if err != nil {
		t.Fatal(err)
	}
	return schema.Validate(instance) == nil
}

// settings/delta-time-off.md §4: the 17 keys, their owner (the category), type, unit, bounds, levels, and sensitivity.
func TestCatalogTimeOffKeys(t *testing.T) {
	g := platformsettings.LevelGlobal
	et := platformsettings.LevelEmployeeType
	pos := platformsettings.LevelPosition
	lt := platformsettings.LevelLeaveType
	cases := []struct {
		key, owner, unit, min, max string
		valueType                  platformsettings.ValueType
		levels                     []platformsettings.ScopeLevel
		sensitive                  bool
		first                      string // empty for a sensitive key: the post-sync seed writes its first value
	}{
		{"leave.annual.days", "leave", "days", "0", "60", platformsettings.ValueInteger, []platformsettings.ScopeLevel{g}, true, ""},
		{"leave.annual.eligible", "leave", "", "", "", platformsettings.ValueBoolean, []platformsettings.ScopeLevel{g, et}, true, ""},
		{"leave.annual.period_months", "leave", "months", "1", "12", platformsettings.ValueInteger, []platformsettings.ScopeLevel{g}, true, ""},
		{"leave.annual.expiry_months", "leave", "months", "0", "36", platformsettings.ValueInteger, []platformsettings.ScopeLevel{g}, true, ""},
		{"leave.annual.carry_over_max_days", "leave", "days", "0", "30", platformsettings.ValueInteger, []platformsettings.ScopeLevel{g}, true, ""},
		{"leave.comp.expiry_days", "leave", "days", "1", "365", platformsettings.ValueInteger, []platformsettings.ScopeLevel{g}, true, ""},
		{"leave.adjust_import.max_rows", "leave", "rows", "1", "2000", platformsettings.ValueInteger, []platformsettings.ScopeLevel{g}, false, "2000"},
		{"leave.type.max_days_per_request", "leave", "days", "1", "366", platformsettings.ValueInteger, []platformsettings.ScopeLevel{g, lt}, true, ""},
		{"permohonan.backdate.max_work_days", "permohonan", "work_days", "0", "30", platformsettings.ValueInteger, []platformsettings.ScopeLevel{g, lt}, true, ""},
		{"permohonan.attachment.from_day", "permohonan", "day_number", "1", "30", platformsettings.ValueInteger, []platformsettings.ScopeLevel{g, lt}, true, ""},
		{"permohonan.expire_after_days", "permohonan", "days", "1", "90", platformsettings.ValueInteger, []platformsettings.ScopeLevel{g}, false, "7"},
		{"overtime.eligible", "overtime", "", "", "", platformsettings.ValueBoolean, []platformsettings.ScopeLevel{g, pos, et}, true, ""},
		{"overtime.max_minutes_per_day", "overtime", "minutes", "0", "240", platformsettings.ValueInteger, []platformsettings.ScopeLevel{g}, true, ""},
		{"overtime.max_minutes_per_week", "overtime", "minutes", "0", "1080", platformsettings.ValueInteger, []platformsettings.ScopeLevel{g}, true, ""},
		{"overtime.holiday_work.full_day_min_percent", "overtime", "percent", "1", "100", platformsettings.ValueInteger, []platformsettings.ScopeLevel{g}, true, ""},
		{"overtime.holiday_work.half_day_min_percent", "overtime", "percent", "1", "100", platformsettings.ValueInteger, []platformsettings.ScopeLevel{g}, true, ""},
		{"overtime.realization.delay_minutes", "overtime", "minutes", "0", "1440", platformsettings.ValueInteger, []platformsettings.ScopeLevel{g}, false, "120"},
	}
	got := timeOffCatalog(t)

	for _, c := range cases {
		p, ok := got[c.key]
		if !ok {
			t.Errorf("%s: missing from the catalog", c.key)
			continue
		}
		if p.OwnerModule != c.owner || p.Unit != c.unit || p.ValueType != c.valueType || p.Sensitive != c.sensitive {
			t.Errorf("%s: owner %q unit %q type %q sensitive %v; want %q %q %q %v",
				c.key, p.OwnerModule, p.Unit, p.ValueType, p.Sensitive, c.owner, c.unit, c.valueType, c.sensitive)
		}
		if !slices.Equal(p.ScopeLevels, c.levels) {
			t.Errorf("%s: scope levels %v, want %v", c.key, p.ScopeLevels, c.levels)
		}
		if string(p.FirstValue) != c.first {
			t.Errorf("%s: first value %q, want %q", c.key, p.FirstValue, c.first)
		}
		if c.valueType == platformsettings.ValueInteger {
			if !schemaAccepts(t, p, c.min) || !schemaAccepts(t, p, c.max) {
				t.Errorf("%s: the schema refuses a bound %s or %s", c.key, c.min, c.max)
			}
			lo, err := strconv.Atoi(c.min)
			if err != nil {
				t.Fatalf("%s: bound %q: %v", c.key, c.min, err)
			}
			hi, err := strconv.Atoi(c.max)
			if err != nil {
				t.Fatalf("%s: bound %q: %v", c.key, c.max, err)
			}
			// Just outside each bound: min-1 and max+1 (to-be-deltas-r1-s7-F1).
			if schemaAccepts(t, p, strconv.Itoa(lo-1)) || schemaAccepts(t, p, strconv.Itoa(hi+1)) {
				t.Errorf("%s: the schema accepts %d or %d, outside the bounds %d to %d", c.key, lo-1, hi+1, lo, hi)
			}
			if string(p.Limits) != `{"min":`+c.min+`,"max":`+c.max+`}` {
				t.Errorf("%s: limits %s", c.key, p.Limits)
			}
		}
		if c.valueType == platformsettings.ValueBoolean && (!schemaAccepts(t, p, "true") || schemaAccepts(t, p, "1")) {
			t.Errorf("%s: the schema must accept a boolean only", c.key)
		}
	}
	// The module declares these keys and its own process and templates; it declares no other parameter.
	if len(got) != len(cases) {
		t.Errorf("catalog holds %d parameters, want %d", len(got), len(cases))
	}
}

// BR16 of overtime (open item O3): the legal ceiling of PP 35/2021 Pasal 26 ayat 1.
func TestCatalogMaxima(t *testing.T) {
	got := timeOffCatalog(t)

	day := got["overtime.max_minutes_per_day"]
	week := got["overtime.max_minutes_per_week"]

	if !schemaAccepts(t, day, "240") || schemaAccepts(t, day, "241") {
		t.Error("overtime.max_minutes_per_day must accept 240 and refuse 241")
	}
	if !schemaAccepts(t, week, "1080") || schemaAccepts(t, week, "1081") {
		t.Error("overtime.max_minutes_per_week must accept 1,080 and refuse 1,081")
	}
}

func date(s string) time.Time {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return d
}

func endOn(s string) *time.Time { d := date(s); return &d }

// to-be-deltas-r1-s11-F1: the value after an exclusive end comes from the fallback that the caller gives, not from a constant
// of the check. With a fallback half of 60, an ended half = 20 and a new full = 55 fail on the end date.
func TestThresholdPairUsesTheGivenFallback(t *testing.T) {
	full := []percentVersion{{From: date("2027-02-01"), Value: 55}}
	half := []percentVersion{{From: date("2026-12-01"), To: endOn("2027-03-01"), Value: 20}}

	day, found := firstPairViolation(full, half, date("2027-02-01"), pairFallback{full: 100, half: 60})
	if !found || !day.Equal(date("2027-03-01")) {
		t.Fatalf("fallback half 60: violation %v at %v, want one on 2027-03-01", found, day)
	}
	if _, found := firstPairViolation(full, half, date("2027-02-01"), pairFallback{full: 100, half: 50}); found {
		t.Fatal("fallback half 50: the pair holds (50 against 55), no violation expected")
	}
}

// to-be-deltas-r1-s11-F2: many versions give the same answer as the rule. A long history of alternating versions finds the
// first violation, and the check runs in one pass.
func TestThresholdPairManyVersions(t *testing.T) {
	var full, half []percentVersion
	start := date("2026-01-01")
	for i := range 400 { // 400 monthly-like boundaries, half stays at or below full
		from := start.AddDate(0, 0, i*2)
		to := from.AddDate(0, 0, 2)
		full = append(full, percentVersion{From: from, To: &to, Value: 80})
		half = append(half, percentVersion{From: from, To: &to, Value: 40})
	}
	if _, found := firstPairViolation(full, half, start, pairFallback{full: 100, half: 50}); found {
		t.Fatal("a long valid history reported a violation")
	}
	half[150] = percentVersion{From: half[150].From, To: half[150].To, Value: 90} // above full from day 300
	day, found := firstPairViolation(full, half, start, pairFallback{full: 100, half: 50})
	if !found || !day.Equal(start.AddDate(0, 0, 300)) {
		t.Fatalf("violation %v at %v, want the day %v (the version at index 150)", found, day, start.AddDate(0, 0, 300))
	}
}

// settings/delta-time-off.md §4: the pair half <= full holds at every boundary date, the exclusive end included.
func TestThresholdPairBoundary_AC_settings(t *testing.T) {
	cases := []struct {
		name      string
		full      []percentVersion
		half      []percentVersion
		since     string
		violation string // empty: the pair holds
	}{
		{
			// half = 20 runs until 2027-03-01 (exclusive); then the first value 50 applies again.
			name:      "a new full below the fallback half fails on the exclusive end",
			full:      []percentVersion{{From: date("2027-02-01"), Value: 30}},
			half:      []percentVersion{{From: date("2026-12-01"), To: endOn("2027-03-01"), Value: 20}},
			since:     "2027-02-01",
			violation: "2027-03-01",
		},
		{
			name:  "the same full passes when it is not below the fallback half",
			full:  []percentVersion{{From: date("2027-02-01"), Value: 60}},
			half:  []percentVersion{{From: date("2026-12-01"), To: endOn("2027-03-01"), Value: 20}},
			since: "2027-02-01",
		},
		{
			name:      "a new half above a scheduled lower full fails on the full start",
			full:      []percentVersion{{From: date("2026-12-01"), To: endOn("2027-03-01"), Value: 100}, {From: date("2027-03-01"), Value: 60}},
			half:      []percentVersion{{From: date("2027-02-01"), Value: 70}},
			since:     "2027-02-01",
			violation: "2027-03-01",
		},
		{
			name:      "a violation on the start date itself is found",
			full:      []percentVersion{{From: date("2027-02-01"), Value: 30}},
			half:      []percentVersion{{From: date("2027-02-01"), Value: 40}},
			since:     "2027-02-01",
			violation: "2027-02-01",
		},
		{
			name:  "equal values pass",
			full:  []percentVersion{{From: date("2027-02-01"), Value: 50}},
			half:  []percentVersion{{From: date("2027-02-01"), Value: 50}},
			since: "2027-02-01",
		},
		{
			name:  "no version at all uses the first values 50 and 100",
			since: "2027-02-01",
		},
		{
			name:  "a boundary before the touched range is not checked",
			full:  []percentVersion{{From: date("2026-01-01"), To: endOn("2026-06-01"), Value: 10}},
			half:  []percentVersion{{From: date("2026-01-01"), To: endOn("2026-06-01"), Value: 20}},
			since: "2027-02-01",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			day, found := firstPairViolation(c.full, c.half, date(c.since), pairFallback{full: 100, half: 50})

			if found != (c.violation != "") {
				t.Fatalf("violation found = %v at %v, want %q", found, day, c.violation)
			}
			if found && !day.Equal(date(c.violation)) {
				t.Fatalf("violation on %s, want %s", day.Format("2006-01-02"), c.violation)
			}
		})
	}
}
