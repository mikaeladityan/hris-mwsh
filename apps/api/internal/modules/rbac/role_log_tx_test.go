package rbac_test

import (
	"slices"
	"strings"
	"testing"
)

// BR-L8, S02 (security review T20, finding 2): PATCH /rbac/accounts/{id}/role writes its log row in the
// transaction of the Role change, tagged with the companies of the account.

func TestBRL8_TheRoleChangeRowCarriesTheCompaniesOfTheAccount(t *testing.T) {
	w := newScopeWorld(t)
	mustExec(t, w.e.pool, `TRUNCATE logging_activities`)

	wantStatus(t, w.e.do("PATCH", accountBase+"/"+w.uAB+"/role", w.hrToken, map[string]any{"role_id": w.start.RoleID}), 200)

	got := queryString(t, w.e.pool, `SELECT string_agg(COALESCE(company_id, '<none>'), ',' ORDER BY company_id) FROM logging_activities
		WHERE description LIKE 'Akun %ditetapkan ke jabatan%'`)
	// The query orders by company id, and the ids are random: order the expected pair the same way.
	pair := []string{w.x, w.y}
	slices.Sort(pair)
	if want := strings.Join(pair, ","); got != want {
		t.Fatalf("role change rows carry %q, want one row for each company of the account (%q)", got, want)
	}
}

func TestBRL8_ARoleChangeWhoseLogRowFailsRollsBackTheChange(t *testing.T) {
	w := newScopeWorld(t)
	mustExec(t, w.e.pool, `TRUNCATE logging_activities`)
	mustExec(t, w.e.pool, `CREATE OR REPLACE FUNCTION fail_role_log() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'forced failure'; END $$`)
	mustExec(t, w.e.pool, `CREATE TRIGGER fail_role_log BEFORE INSERT ON logging_activities FOR EACH ROW WHEN (NEW.description LIKE 'Akun %ditetapkan ke jabatan%') EXECUTE FUNCTION fail_role_log()`)
	t.Cleanup(func() {
		mustExec(t, w.e.pool, `DROP TRIGGER IF EXISTS fail_role_log ON logging_activities`)
		mustExec(t, w.e.pool, `DROP FUNCTION IF EXISTS fail_role_log()`)
	})

	wantStatus(t, w.e.do("PATCH", accountBase+"/"+w.uA+"/role", w.hrToken, map[string]any{"role_id": w.start.RoleID}), 500)

	if got := w.roleOf(w.uA); got != w.plain.RoleID {
		t.Fatalf("the Role of u-a = %s after a failed log row, want it unchanged", got)
	}
}
