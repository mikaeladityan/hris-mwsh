package placement_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
)

// Jabatan fixtures. The employee accounts start on role "role", the pair (div, pos), with no key.
//
//	role2 = (div2, pos)    keys employee:read                 the HR actor may assign it
//	role3 = (div2, pos2)   keys employee:read, user:read      the HR actor lacks user:read
//	role4 = (div2, possys) a system position                  nobody may assign it here
//	hrrole = (div, pos2)   keys employee:read, employee:manage the actor "hr"
//	pair (div3, pos) has no Jabatan
func (e *env) seedJabatan() {
	e.t.Helper()
	rank := 5
	dbtest.SeedDivision(e.t, e.pool, "div3", "")
	dbtest.SeedPosition(e.t, e.pool, "pos2", &rank, false)
	dbtest.SeedPosition(e.t, e.pool, "possys", nil, true)
	dbtest.SeedRole(e.t, e.pool, "role2", "div2", "pos", []string{"employee:read"})
	dbtest.SeedRole(e.t, e.pool, "role3", "div2", "pos2", []string{"employee:read", "user:read"})
	dbtest.SeedRole(e.t, e.pool, "role4", "div2", "possys", nil)
	dbtest.SeedRole(e.t, e.pool, "hrrole", "div", "pos2", []string{"employee:read", "employee:manage"})
	dbtest.SeedAccount(e.t, e.pool, "hr", "ACTIVE", "hrrole")
}

func (e *env) accountOf(employeeID string) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `SELECT account_id FROM employees WHERE id = $1`, employeeID)
}

func (e *env) roleOf(accountID string) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `SELECT role_id FROM accounts WHERE id = $1`, accountID)
}

func (e *env) revokedTokens(accountID string) int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM refresh_tokens WHERE account_id = $1 AND revoked_at IS NOT NULL`, accountID)
}

// addApply runs Add and ApplyJabatan in one transaction, as the organization service does.
func (e *env) addApply(actor string, in placement.AddInput) (changed bool, err error) {
	e.t.Helper()
	in.DecidedByAccountID = actor
	err = db.InTx(context.Background(), e.pool, func(tx pgx.Tx) error {
		added, err := e.w.Add(context.Background(), tx, in)
		if err != nil {
			return err
		}
		changed, err = placement.ApplyJabatan(context.Background(), tx, actor, in, added)
		return err
	})
	return changed, err
}

func (e *env) primaryTo(employeeID, division, position, start string) placement.AddInput {
	in := e.input(employeeID, start)
	in.DivisionID, in.PositionID = division, position
	return in
}

// O-AC16 (BR12): an effective primary change to the pair of Jabatan J2 gives the account J2 in the same request. The sessions
// stay (SP-BR12): the stamp ends the access tokens only, so the next request refreshes and carries J2.
func TestO_AC16_AnEffectivePrimaryChangeSetsTheJabatanAndKeepsSessions(t *testing.T) {
	e := newEnv(t)
	e.seedJabatan()
	emp := e.employee(e.companyA)
	account := e.accountOf(emp)
	dbtest.SeedRefreshToken(t, e.pool, "rt-1", account, "fam-1", time.Hour, false)

	changed, err := e.addApply("hr", e.primaryTo(emp, "div2", "pos", "2026-12-22"))

	if err != nil || !changed {
		t.Fatalf("changed = %v, err = %v; want true, nil", changed, err)
	}
	if got := e.roleOf(account); got != "role2" {
		t.Fatalf("role = %s, want role2", got)
	}
	if n := e.revokedTokens(account); n != 0 {
		t.Fatalf("revoked tokens = %d, want 0 (a Role change keeps the session)", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM accounts WHERE id = $1 AND sessions_revoked_at IS NOT NULL`, account); n != 1 {
		t.Fatal("the revocation time is not stamped")
	}
}

// BR12: a primary row that gives the account the Jabatan that it holds already changes nothing and revokes nothing.
func TestApplyJabatanKeepsTheSessionsWhenTheJabatanIsTheSame(t *testing.T) {
	e := newEnv(t)
	e.seedJabatan()
	emp := e.employee(e.companyA)
	account := e.accountOf(emp)
	dbtest.SeedRefreshToken(t, e.pool, "rt-1", account, "fam-1", time.Hour, false)

	changed, err := e.addApply("hr", e.primaryTo(emp, "div", "pos", "2026-12-22"))

	if err != nil || changed {
		t.Fatalf("changed = %v, err = %v; want false, nil", changed, err)
	}
	if n := e.revokedTokens(account); n != 0 {
		t.Fatalf("revoked tokens = %d, want 0", n)
	}
}

// O-AC18 (BR12): a pair with no Jabatan answers 422 and the transaction leaves no row.
func TestO_AC18_APairWithoutJabatanAnswers422(t *testing.T) {
	e := newEnv(t)
	e.seedJabatan()
	emp := e.employee(e.companyA)
	account := e.accountOf(emp)

	_, err := e.addApply("hr", e.primaryTo(emp, "div3", "pos", "2026-12-22"))

	wantApp(t, err, http.StatusUnprocessableEntity, placement.CodeNoJabatanForPair)
	if n := e.rowCount(emp); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}
	if got := e.roleOf(account); got != "role" {
		t.Fatalf("role = %s, want role", got)
	}
}

// O-AC19 (BR12): a temporary row, and a primary row that starts later, leave the Jabatan alone.
func TestO_AC19_TemporaryAndFuturePrimaryRowsLeaveTheJabatanAlone(t *testing.T) {
	e := newEnv(t)
	e.seedJabatan()
	emp := e.employee(e.companyA)
	account := e.accountOf(emp)
	dbtest.SeedRefreshToken(t, e.pool, "rt-1", account, "fam-1", time.Hour, false)

	temp := e.primaryTo(emp, "div2", "pos", "2026-12-22")
	temp.AssignmentTypeID = e.typeTemporary
	changed, err := e.addApply("hr", temp)
	if err != nil || changed {
		t.Fatalf("temporary: changed = %v, err = %v; want false, nil", changed, err)
	}

	future := e.primaryTo(emp, "div2", "pos", "2027-01-01")
	changed, err = e.addApply("hr", future)
	if err != nil || changed {
		t.Fatalf("future primary: changed = %v, err = %v; want false, nil", changed, err)
	}

	if got := e.roleOf(account); got != "role" {
		t.Fatalf("role = %s, want role", got)
	}
	if n := e.revokedTokens(account); n != 0 {
		t.Fatalf("revoked tokens = %d, want 0", n)
	}
	if n := e.rowCount(emp); n != 2 {
		t.Fatalf("rows = %d, want 2", n)
	}
}

// O-AC20 (BR13): the owner of the employee account cannot change its own Jabatan: 403, nothing saved.
func TestO_AC20_TheOwnerOfTheAccountAnswers403(t *testing.T) {
	e := newEnv(t)
	e.seedJabatan()
	emp := e.employee(e.companyA)
	account := e.accountOf(emp)

	_, err := e.addApply(account, e.primaryTo(emp, "div2", "pos", "2026-12-22"))

	wantApp(t, err, http.StatusForbidden, "")
	if n := e.rowCount(emp); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}
	if got := e.roleOf(account); got != "role" {
		t.Fatalf("role = %s, want role", got)
	}
}

// O-AC12 (BR13): a Jabatan with a key that the actor lacks, and a system Jabatan, answer 403 and change nothing.
func TestO_AC12_AJabatanBeyondTheActorAnswers403(t *testing.T) {
	e := newEnv(t)
	e.seedJabatan()
	for name, pair := range map[string][2]string{
		"a key that the actor lacks": {"div2", "pos2"},
		"a system position":          {"div2", "possys"},
	} {
		emp := e.employee(e.companyA)
		account := e.accountOf(emp)

		_, err := e.addApply("hr", e.primaryTo(emp, pair[0], pair[1], "2026-12-22"))

		wantApp(t, err, http.StatusForbidden, "")
		if got := e.roleOf(account); got != "role" {
			t.Fatalf("%s: role = %s, want role", name, got)
		}
		if n := e.rowCount(emp); n != 0 {
			t.Fatalf("%s: rows = %d, want 0", name, n)
		}
	}
}

// ResolveJabatan returns the role of the pair, and 422 NO_JABATAN_FOR_PAIR when none exists.
func TestResolveJabatan(t *testing.T) {
	e := newEnv(t)
	e.seedJabatan()
	ctx := context.Background()

	got, err := placement.ResolveJabatan(ctx, e.pool, "div2", "pos")
	if err != nil || got != "role2" {
		t.Fatalf("role = %q, err = %v; want role2", got, err)
	}
	_, err = placement.ResolveJabatan(ctx, e.pool, "div3", "pos")
	wantApp(t, err, http.StatusUnprocessableEntity, placement.CodeNoJabatanForPair)
}

// L381, D14: ApplyJabatan waits for the account session lock (step 4) and for RBAC_GRANT (step 5).
func TestApplyJabatanWaitsForTheSessionLockAndRbacGrant(t *testing.T) {
	for name, hold := range map[string]func(ctx context.Context, tx pgx.Tx, account string) error{
		"account session lock": func(ctx context.Context, tx pgx.Tx, account string) error {
			return accountadmin.LockSessions(ctx, tx, account)
		},
		"RBAC_GRANT": func(ctx context.Context, tx pgx.Tx, _ string) error {
			return accountadmin.LockRbacGrant(ctx, tx)
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.seedJabatan()
			emp := e.employee(e.companyA)
			account := e.accountOf(emp)
			ctx := context.Background()

			holder, err := e.pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = holder.Rollback(ctx) }()
			if err := hold(ctx, holder, account); err != nil {
				t.Fatal(err)
			}

			done := make(chan error, 1)
			go func() {
				_, err := e.addApply("hr", e.primaryTo(emp, "div2", "pos", "2026-12-22"))
				done <- err
			}()
			select {
			case err := <-done:
				t.Fatalf("ApplyJabatan finished while the lock was held (err = %v)", err)
			case <-time.After(500 * time.Millisecond):
			}
			if err := holder.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-done:
				if err != nil {
					t.Fatalf("after the release: %v", err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("ApplyJabatan did not finish after the release")
			}
			if got := e.roleOf(account); got != "role2" {
				t.Fatalf("role = %s, want role2", got)
			}
		})
	}
}
