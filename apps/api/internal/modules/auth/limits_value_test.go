package auth_test

import (
	"net/http"
	"testing"
)

// seedBrokenLimit stores a version of a session limit key whose value is no integer. The value schema forbids this
// shape, so only a manual write or a bug can make it (SP-BR3).
func seedBrokenLimit(t *testing.T, e *env, key, value string) {
	t.Helper()
	clean := func() {
		mustExec(t, e.pool, `DELETE FROM settings_parameter_versions WHERE parameter_key = $1`, key)
	}
	clean()
	t.Cleanup(clean)
	mustExec(t, e.pool,
		`INSERT INTO settings_parameters (key, owner_module, name, value_type, value_schema, sensitive, scope_levels, updated_at)
		 VALUES ($1, 'auth', 'Session limit', 'integer', '{"type":"integer"}'::jsonb, true, '{global}'::settings_scope_level[], now())
		 ON CONFLICT (key) DO NOTHING`, key)
	mustExec(t, e.pool,
		`INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
		 VALUES ($1, 'global', $2::jsonb, '2000-01-01', now())`, key, value)
}

// R1 s12-F1, SP-BR3: a stored value that is no integer must not fall back to the longer default. The login fails
// closed: no session row and no refresh row exist, and the answer is a server error, not a session.
func TestS12_ABrokenAbsoluteLimitFailsTheLoginClosed(t *testing.T) {
	e := newEnv(t)
	seedBrokenLimit(t, e, "auth.session_absolute_days", `"seven"`)
	email := e.account("acc-broken")

	rec := e.post("/api/auth/login", map[string]string{"email": email, "password": password})

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("login with a broken limit = %d %s, want 500", rec.Code, rec.Body.String())
	}
	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM auth_sessions`); n != 0 {
		t.Fatalf("auth_sessions has %d rows, want 0", n)
	}
	if n := countTokens(t, e.pool, `true`); n != 0 {
		t.Fatalf("refresh_tokens has %d rows, want 0", n)
	}
}
