package auth_test

import "testing"

// AC-L4 (BR-L2): a login row stays untagged, also for an account that holds a company, so only the all-companies
// reader sees it. The approved BR and AC rows win over the T19 plan row that listed the login as tagged.
func TestACL4_ALoginRowOfAnAccountWithACompanyIsUntagged(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	mustExec(t, e.pool, `INSERT INTO companies (id, code, legal_name, updated_at) VALUES ('TAGA', 'TAGA', 'TAGA', now())`)
	mustExec(t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ('acc', 'TAGA')`)

	e.login(email)

	tagged := scanOne[int](t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE email = $1 AND activity = 'LOGIN' AND company_id IS NOT NULL`, email)
	untagged := scanOne[int](t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE email = $1 AND activity = 'LOGIN' AND company_id IS NULL`, email)
	if tagged != 0 || untagged != 1 {
		t.Fatalf("LOGIN rows: %d tagged, %d untagged; want 0 and 1", tagged, untagged)
	}
}
