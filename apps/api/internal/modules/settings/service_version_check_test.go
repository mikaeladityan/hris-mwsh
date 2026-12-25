package settings_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// checkedKey is a fixture key whose Check hook refuses an odd integer. The schema alone accepts it.
const checkedKey = "test.checked"

// checkCatalog is the registry that the test env hands to the module. It holds the hook of checkedKey
// only, so a test can show that a key without a hook (test.max_items) is unchanged.
func checkCatalog() *platformsettings.Registry {
	reg := platformsettings.NewRegistry()
	err := reg.AddParameter(platformsettings.Parameter{
		Key: platformsettings.NewKey("test.checked"), OwnerModule: "test", Name: "Fixture", ValueType: platformsettings.ValueInteger,
		ValueSchema: json.RawMessage(`{"type":"integer"}`),
		ScopeLevels: []platformsettings.ScopeLevel{platformsettings.LevelGlobal},
		Check: func(value json.RawMessage) error {
			var n int
			if err := json.Unmarshal(value, &n); err != nil {
				return err
			}
			if n%2 != 0 {
				return errors.New("odd")
			}
			return nil
		},
	})
	if err != nil {
		panic(err)
	}
	return reg
}

func (e *env) checked() string {
	e.t.Helper()
	return e.parameter(checkedKey, "integer", `{"type":"integer"}`, `{}`, false, "global")
}

// AC88: a value that passes the schema and fails the Check hook answers 422 on `value`.
func TestANewVersionThatFailsTheCheckAnswers422(t *testing.T) {
	e := newEnv(t)
	key := e.checked()
	maker := e.maker()
	body := wantError(t, e.create(maker, key, e.versionBody("global", nil, 3, "2027-04-01", "Odd value")), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	if got := body["message"]; got == nil {
		t.Fatalf("body has no message: %v", body)
	}
	wantPairIssue(t, body, "invalid_value") // the form marks the field `value`, not another one
	if n := e.versionCount(key); n != 0 {
		t.Fatalf("versionCount = %d, want 0: a refused value writes nothing", n)
	}
	e.created(maker, key, e.versionBody("global", nil, 4, "2027-04-01", "Even value"))
}

// AC88: a correction runs the same Check.
func TestACorrectionThatFailsTheCheckAnswers422(t *testing.T) {
	e := newEnv(t)
	key := e.checked()
	maker := e.maker()
	v := e.created(maker, key, e.versionBody("global", nil, 4, "2027-04-01", "Even value"))
	path := versionsPath(key) + "/" + v.Id
	body := wantError(t, e.do(http.MethodPut, path, maker.Token, e.versionBody("global", nil, 5, "2027-04-01", "Odd value")), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	wantPairIssue(t, body, "invalid_value")
	if got := e.versionRowByID(v.Id).Value; got != "4" {
		t.Fatalf("stored value = %s, want 4: a refused correction changes nothing", got)
	}
	wantStatus(t, e.do(http.MethodPut, path, maker.Token, e.versionBody("global", nil, 6, "2027-04-01", "Even again")), http.StatusOK)
}

// A key without a hook behaves as before.
func TestAKeyWithoutAHookIsUnchanged(t *testing.T) {
	e := newEnv(t)
	key := e.maxItems()
	e.created(e.maker(), key, e.versionBody("global", nil, 5, "2027-04-01", "Odd value is fine here"))
}
