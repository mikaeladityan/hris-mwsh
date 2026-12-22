package me

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

const (
	pushConfigPath = "/api/app/me/push/config"
	pushSubsPath   = "/api/app/me/push/subscriptions"
)

// pushEnv mounts the me routes again with a changed config and a fresh settings reader. The reader caches
// by settings revision, so each scenario that writes a value needs its own env.
func (e *env) pushEnv(change func(*config.Config)) *env {
	e.t.Helper()
	d := e.d
	if change != nil {
		change(&d.Config)
	}
	d.Pusher = &notify.Pusher{Reader: settings.NewReader()}
	mux := httpx.NewRouter()
	Register(mux, d)
	h := dbtest.ValidateResponses(e.t, httpx.Base(httpx.Chain(mux, middleware.BFFCredential(testSecret), middleware.ClientIP())))
	next := *e
	next.h, next.d = h, d
	return &next
}

func withVAPID(c *config.Config) { c.VAPIDPublicKey = vapidPublic }

// seedPushTypes seeds the types parameter with one global version that started before today.
// An empty value seeds the parameter only: the key has no version then.
func seedPushTypes(t *testing.T, e *env, value string) {
	t.Helper()
	clean := func() {
		for _, stmt := range []string{`DELETE FROM settings_parameter_versions`, `DELETE FROM settings_parameters`} {
			mustExec(t, e.pool, stmt)
		}
	}
	clean()
	t.Cleanup(clean)
	mustExec(t, e.pool,
		`INSERT INTO settings_parameters (key, owner_module, name, value_type, value_schema, sensitive, scope_levels, updated_at)
		 VALUES ($1, 'notification', 'Types that push', 'object', '{"type":"object"}'::jsonb, false, '{global}'::settings_scope_level[], now())`,
		notify.KeyPushTypes.String())
	if value != "" {
		mustExec(t, e.pool,
			`INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
			 VALUES ($1, 'global', $2::jsonb, '2026-01-01', now())`, notify.KeyPushTypes.String(), value)
	}
}

// AC55, T02: each of the four push routes answers 401 without a token.
func TestPushRoutesAnswer401WithoutAToken(t *testing.T) { // AC55
	e := newEnv(t)
	hash := endpointHash(pushEndpoint(1))
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, pushConfigPath, nil},
		{http.MethodPut, pushSubsPath, pushRequest(t, pushEndpoint(1))},
		{http.MethodGet, pushSubsPath + "/" + hash, nil},
		{http.MethodDelete, pushSubsPath + "/" + hash, nil},
	} {
		rec := e.do(c.method, c.path, c.body)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s = %d, want 401: %s", c.method, c.path, rec.Code, rec.Body.String())
		}
	}
}

// AC54, BR8: register and delete refuse an act-as token with 403 ACT_AS_BLOCKED and change no row.
// The two reads stay allowed.
func TestPushRegisterAndDeleteRefuseAnActAsToken(t *testing.T) { // AC54
	e := newEnv(t).pushEnv(withVAPID)
	actAsFixture(e)
	own := pushEndpoint(7)
	req := pushRequest(t, own)
	mustExec(t, e.pool, `INSERT INTO push_subscriptions (account_id, endpoint, endpoint_hash, p256dh, auth, vapid_key_id, updated_at)
		VALUES ($1, $2, $3, $4, $5, 'k', now())`, aid("sari"), own, endpointHash(own), req.Keys.P256dh, req.Keys.Auth)
	token := actAsTokenOf(t, e.startAs("budi", "sari"))

	wantError(t, e.as(token, http.MethodPut, pushSubsPath, pushRequest(t, pushEndpoint(8))), 403, "ForbiddenError", "ACT_AS_BLOCKED")
	wantError(t, e.as(token, http.MethodDelete, pushSubsPath+"/"+endpointHash(own), nil), 403, "ForbiddenError", "ACT_AS_BLOCKED")

	if got := scanOne[int](t, e.pool, `SELECT count(*)::int FROM push_subscriptions`); got != 1 {
		t.Fatalf("push_subscriptions rows = %d, want the 1 seeded row unchanged", got)
	}
	if got := scanOne[int](t, e.pool, `SELECT count(*)::int FROM push_subscriptions WHERE endpoint_hash = $1`, endpointHash(own)); got != 1 {
		t.Fatal("an act-as token deleted the row of the target")
	}
	wantStatus(t, e.as(token, http.MethodGet, pushConfigPath, nil), 200)
	wantStatus(t, e.as(token, http.MethodGet, pushSubsPath+"/"+endpointHash(own), nil), 200)
}

// AC47, A11: GET /config answers enabled false and public_key null unless the VAPID key is set and the
// Settings list of types is not empty. Both set: enabled true with the public key.
func TestPushConfigIsEnabledOnlyWithAKeyAndANonEmptyTypeList(t *testing.T) { // AC47, A11
	for _, c := range []struct {
		name   string
		vapid  bool
		seed   bool
		value  string
		enable bool
	}{
		{"no VAPID key", false, true, `{"types":["GENERAL"]}`, false},
		{"parameter has no version", true, true, "", false},
		{"parameter is not in the catalog", true, false, "", false},
		{"empty list of types", true, true, `{"types":[]}`, false},
		{"value of another shape", true, true, `{"types":"GENERAL"}`, false},
		{"key and one type", true, true, `{"types":["GENERAL"]}`, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			base := newEnv(t)
			if c.seed {
				seedPushTypes(t, base, c.value)
			}
			change := func(cfg *config.Config) {}
			if c.vapid {
				change = withVAPID
			}
			e := base.pushEnv(change)
			e.account("pc1")

			rec := e.as(e.token("pc1"), http.MethodGet, pushConfigPath, nil)

			wantStatus(t, rec, 200)
			data := objectOf(t, rec)
			if get[bool](t, data, "enabled") != c.enable {
				t.Fatalf("enabled = %v, want %v (%s)", data["enabled"], c.enable, rec.Body.String())
			}
			if c.enable {
				if data["public_key"] != vapidPublic {
					t.Fatalf("public_key = %v, want the configured key", data["public_key"])
				}
			} else if data["public_key"] != nil {
				t.Fatalf("public_key = %v, want null when disabled", data["public_key"])
			}
		})
	}
}

// AC47: a missing Pusher (no Settings reader wired) fails closed: enabled false.
func TestPushConfigIsDisabledWithoutASettingsReader(t *testing.T) { // AC47
	e := newEnv(t)
	e.d.Config.VAPIDPublicKey = vapidPublic
	mux := httpx.NewRouter()
	Register(mux, e.d) // e.d.Pusher is nil
	e.h = dbtest.ValidateResponses(t, httpx.Base(httpx.Chain(mux, middleware.BFFCredential(testSecret), middleware.ClientIP())))
	e.account("pc2")

	rec := e.as(e.token("pc2"), http.MethodGet, pushConfigPath, nil)

	wantStatus(t, rec, 200)
	if data := objectOf(t, rec); data["enabled"] != false || data["public_key"] != nil {
		t.Fatalf("data = %v, want enabled false and public_key null", data)
	}
}

// AC53, AC68: the register, status, and delete routes work for the token account, and the status is 404 after the delete.
func TestPushRegisterStatusAndDeleteRoundTrip(t *testing.T) { // AC53, AC68
	e := newEnv(t).pushEnv(withVAPID)
	e.account("pr1")
	tok := e.token("pr1")
	endpoint := pushEndpoint(21)
	hash := endpointHash(endpoint)

	reg := e.as(tok, http.MethodPut, pushSubsPath, pushRequest(t, endpoint))
	wantStatus(t, reg, 200)
	if got := get[string](t, objectOf(t, reg), "endpoint_hash"); got != hash {
		t.Fatalf("endpoint_hash = %s, want %s", got, hash)
	}
	if pushRows(t, e, "pr1") != 1 {
		t.Fatal("the register route stored no row for the token account")
	}
	wantStatus(t, e.as(tok, http.MethodGet, pushSubsPath+"/"+hash, nil), 200)

	del := e.as(tok, http.MethodDelete, pushSubsPath+"/"+hash, nil)
	wantStatus(t, del, 200)
	if got := get[string](t, objectOf(t, del), "endpoint_hash"); got != hash {
		t.Fatalf("deleted endpoint_hash = %s, want %s", got, hash)
	}
	if pushRows(t, e, "pr1") != 0 {
		t.Fatal("the delete route left the row")
	}
	wantError(t, e.as(tok, http.MethodGet, pushSubsPath+"/"+hash, nil), 404, "NotFoundError", "NOT_FOUND")
	if got := pushActivities(t, e, "pr1@example.test"); len(got) != 2 {
		t.Fatalf("activity rows = %v, want one for the register and one for the delete (the handler logs none)", got)
	}
}

// Another account's hash answers 404 over HTTP: the route takes the account of the token (S05, S10).
func TestPushStatusAndDeleteRoutesUseTheTokenAccount(t *testing.T) {
	e := newEnv(t).pushEnv(withVAPID)
	e.account("po1")
	e.account("po2")
	endpoint := pushEndpoint(22)
	wantStatus(t, e.as(e.token("po1"), http.MethodPut, pushSubsPath, pushRequest(t, endpoint)), 200)
	hash := endpointHash(endpoint)

	wantError(t, e.as(e.token("po2"), http.MethodGet, pushSubsPath+"/"+hash, nil), 404, "NotFoundError", "NOT_FOUND")
	wantError(t, e.as(e.token("po2"), http.MethodDelete, pushSubsPath+"/"+hash, nil), 404, "NotFoundError", "NOT_FOUND")
	if pushRows(t, e, "po1") != 1 {
		t.Fatal("another account deleted the row")
	}
}

// AC56: the request validator refuses an empty body and a body with an unknown field before the service runs.
func TestPushRegisterRefusesABadBodyWith422(t *testing.T) { // AC56
	e := newEnv(t).pushEnv(withVAPID)
	e.account("pb1")
	tok := e.token("pb1")

	for name, body := range map[string]any{
		"empty object":  map[string]any{},
		"unknown field": map[string]any{"endpoint": pushEndpoint(1), "application_server_key": vapidPublic, "keys": map[string]any{"p256dh": "a", "auth": "b"}, "extra": 1},
	} {
		rec := e.as(tok, http.MethodPut, pushSubsPath, body)
		if rec.Code != http.StatusUnprocessableEntity && rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: status = %d, want 422 or 400: %s", name, rec.Code, rec.Body.String())
		}
	}
	if pushRows(t, e, "pb1") != 0 {
		t.Fatal("a refused request stored a row")
	}
}

// AC71, BR48: no response body carries the endpoint or a key.
func TestPushResponsesCarryNoEndpointAndNoKey(t *testing.T) { // AC71
	e := newEnv(t)
	seedPushTypes(t, e, `{"types":["GENERAL"]}`)
	e = e.pushEnv(withVAPID)
	e.account("pk1")
	tok := e.token("pk1")
	endpoint := pushEndpoint(31)
	req := pushRequest(t, endpoint)
	hash := endpointHash(endpoint)

	bodies := map[string]*httptest.ResponseRecorder{
		"config":   e.as(tok, http.MethodGet, pushConfigPath, nil),
		"register": e.as(tok, http.MethodPut, pushSubsPath, req),
		"status":   e.as(tok, http.MethodGet, pushSubsPath+"/"+hash, nil),
		"delete":   e.as(tok, http.MethodDelete, pushSubsPath+"/"+hash, nil),
	}
	secrets := map[string]string{
		"endpoint": endpoint, "p256dh": req.Keys.P256dh, "auth": req.Keys.Auth,
	}
	for name, rec := range bodies {
		wantStatus(t, rec, 200)
		for what, secret := range secrets {
			if strings.Contains(rec.Body.String(), secret) {
				t.Fatalf("%s response carries the %s: %s", name, what, rec.Body.String())
			}
		}
	}
}

// S15, N5: the register route has the rate limit of its account. The limiter is off under Env test (L190),
// so this test mounts the routes under Env development, where it is on. The 429 black-box case stays a QA step (T28).
func TestPushRegisterRouteHasARateLimitPerAccount(t *testing.T) { // S15
	e := newEnv(t).pushEnv(func(c *config.Config) { withVAPID(c); c.Env = "development" })
	e.account("pl1")
	e.account("pl2")
	req := pushRequest(t, pushEndpoint(41))

	for i := 0; i < pushRegisterRateMax; i++ {
		wantStatus(t, e.as(e.token("pl1"), http.MethodPut, pushSubsPath, req), 200)
	}
	wantError(t, e.as(e.token("pl1"), http.MethodPut, pushSubsPath, req), 429, "AppError", "RATE_LIMIT_EXCEEDED")
	// Another account has its own bucket.
	wantStatus(t, e.as(e.token("pl2"), http.MethodPut, pushSubsPath, pushRequest(t, pushEndpoint(42))), 200)
	// The reads have no push limiter.
	wantStatus(t, e.as(e.token("pl1"), http.MethodGet, pushConfigPath, nil), 200)
}
