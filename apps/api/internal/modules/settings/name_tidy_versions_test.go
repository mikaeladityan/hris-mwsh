package settings_test

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// nameTidyKey is the production key. The tests use the catalog entry itself, so the schema under test is the one
// that the endpoint enforces in production (employee BR71, AC176).
const nameTidyKey = "name_tidy.rules"

// nameTidyParameter makes sure that the catalog row of name_tidy.rules exists, written from the registered entry.
// A row that the template database already holds stays; a row that this call wrote goes at the end of the test.
func (e *env) nameTidyParameter() string {
	e.t.Helper()
	reg := settings.NewRegistry()
	if err := hrsettings.RegisterCatalog(reg); err != nil {
		e.t.Fatal(err)
	}
	for _, p := range reg.Parameters() {
		if p.Key.String() != nameTidyKey {
			continue
		}
		levels := make([]string, len(p.ScopeLevels))
		for i, l := range p.ScopeLevels {
			levels[i] = string(l)
		}
		tag, err := e.pool.Exec(context.Background(), `INSERT INTO settings_parameters (key, owner_module, name, description, value_type, unit, value_schema, limits, sensitive, scope_levels, updated_at)
			VALUES ($1::varchar, $2, $3, $4, $5::settings_value_type, NULL, $6::jsonb, '{}'::jsonb, $7, $8::settings_scope_level[], now())
			ON CONFLICT (key) DO NOTHING`,
			nameTidyKey, p.OwnerModule, p.Name, p.Description, string(p.ValueType), string(p.ValueSchema), p.Sensitive, levels)
		if err != nil {
			e.t.Fatal(err)
		}
		if tag.RowsAffected() == 1 {
			e.t.Cleanup(func() {
				mustExec(e.t, e.pool, `DELETE FROM settings_parameter_versions WHERE parameter_key = $1`, nameTidyKey)
				mustExec(e.t, e.pool, `DELETE FROM settings_parameters WHERE key = $1`, nameTidyKey)
			})
		}
		return nameTidyKey
	}
	e.t.Fatalf("the catalog has no %s", nameTidyKey)
	return ""
}

func nameTidyWords(n int) []string {
	list := make([]string, n)
	for i := range list {
		list[i] = "w" + strconv.Itoa(i)
	}
	return list
}

func nameTidyValue(words []string, limit int) map[string]any {
	return map[string]any{"fixed_words": words, "short_capitals_max_letters": limit}
}

// AC176 at the endpoint: a word with a separator, a word of 31 letters, and a list of 201 words each answer 422 and
// write no version. A valid value answers 201 (the positive control).
func TestNameTidyRulesVersionRefusesABadValueWith422(t *testing.T) { // AC176
	e := newEnvAt(t, clockAt(2027, 1, 20, 10, 0))
	key := e.nameTidyParameter()
	maker := e.maker()

	for name, value := range map[string]any{
		"a word with a space":      nameTidyValue([]string{"dua kata"}, 3),
		"a word with U+00A0":       nameTidyValue([]string{"dua\u00a0kata"}, 3),
		"a word with U+2003":       nameTidyValue([]string{"dua\u2003kata"}, 3),
		"a word with U+200B":       nameTidyValue([]string{"dua\u200bkata"}, 3),
		"a word of 31 letters":     nameTidyValue([]string{strings.Repeat("a", 31)}, 3),
		"a list of 201 words":      nameTidyValue(nameTidyWords(201), 3),
		"a limit above 10":         nameTidyValue([]string{"bin"}, 11),
		"a list with a repeat":     nameTidyValue([]string{"bin", "bin"}, 3),
		"a value with a stray key": map[string]any{"fixed_words": []string{}, "short_capitals_max_letters": 3, "x": 1},
	} {
		before := e.versionCount(key)
		rec := e.create(maker, key, e.versionBody("global", nil, value, "2027-02-01", "Aturan perapian nama"))
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: status = %d, want 422; body %s", name, rec.Code, rec.Body.String())
			continue
		}
		wantError(t, rec, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
		if after := e.versionCount(key); after != before {
			t.Errorf("%s: version count %d -> %d, want no change", name, before, after)
		}
	}

	// Positive control: the same maker and body shape with a valid value.
	v := e.created(maker, key, e.versionBody("global", nil, nameTidyValue([]string{"bin", "binti", "von"}, 3), "2027-02-01", "Aturan perapian nama"))
	if v.EffectiveFrom.String() != "2027-02-01" {
		t.Fatalf("version = %+v", v)
	}
	if n := e.versionCount(key); n != 1 {
		t.Fatalf("version count = %d, want 1", n)
	}
}

// AC176: the edge values are valid: 200 words, a word of 30 letters, and the limits 0 and 10.
func TestNameTidyRulesVersionAcceptsTheEdgeValues(t *testing.T) { // AC176
	e := newEnvAt(t, clockAt(2027, 1, 20, 10, 0))
	key := e.nameTidyParameter()
	maker := e.maker()

	e.created(maker, key, e.versionBody("global", nil, nameTidyValue(nameTidyWords(200), 10), "2027-02-01", "Edge 200 words"))
	e.created(maker, key, e.versionBody("global", nil, nameTidyValue([]string{strings.Repeat("a", 30)}, 0), "2027-03-01", "Edge 30 letters"))
}

// T02: the 401 and 403 cases of the route for this key. A reader without settings:manage and a maker without
// company:access:all cannot write the global level.
func TestNameTidyRulesVersionNeedsAnActorWithTheWriteKeys(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 1, 20, 10, 0))
	key := e.nameTidyParameter()
	body := func() map[string]any {
		return e.versionBody("global", nil, nameTidyValue([]string{"bin"}, 3), "2027-02-01", "Aturan perapian nama")
	}

	wantError(t, e.do(http.MethodPost, versionsPath(key), "", body()), http.StatusUnauthorized, "")
	wantError(t, e.create(e.staff(rbac.SettingsRead), key, body()), http.StatusForbidden, "")
	// Each write key alone is not enough: removing either check must fail this test (ntbe-r1-s8-F2).
	wantError(t, e.create(e.staff(rbac.SettingsManage), key, body()), http.StatusForbidden, "")
	wantError(t, e.create(e.staff(rbac.CompanyAccessAll), key, body()), http.StatusForbidden, "")
	if n := e.versionCount(key); n != 0 {
		t.Fatalf("version count = %d, want 0 after the refused requests", n)
	}
}
