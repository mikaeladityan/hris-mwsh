package accountadmin_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// seedCompanies seeds the accounts of seed plus companies: C-A and C-B active, C-OFF inactive.
// companies is not in ResetAccessData, so the helper empties it first (account_companies goes with accounts).
func seedCompanies(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := seed(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `DELETE FROM companies`); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		id     string
		active bool
	}{{"C-A", true}, {"C-B", true}, {"C-OFF", false}} {
		if _, err := pool.Exec(ctx,
			`INSERT INTO companies (id, code, legal_name, active, updated_at) VALUES ($1::text, $1::text, $1::text, $2, now())`, c.id, c.active); err != nil {
			t.Fatal(err)
		}
	}
	return pool
}

func linkedCompanies(t *testing.T, pool *pgxpool.Pool, accountID string) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT company_id FROM account_companies WHERE account_id = $1 ORDER BY company_id`, accountID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func assertAssignable(t *testing.T, pool *pgxpool.Pool, scope rbac.Scope, ids, current []string) error {
	t.Helper()
	return inTx(t, pool, func(tx pgx.Tx) error {
		return accountadmin.AssertCompaniesAssignable(context.Background(), tx, scope, ids, current)
	})
}

// AC7 (helper part): Given an actor whose list is {C-A}, when it assigns C-B, then the answer is "not found" (404).
func TestAC7_AssertCompaniesAssignableAnswersNotFoundForACompanyOutsideTheActorScope(t *testing.T) {
	pool := seedCompanies(t)

	err := assertAssignable(t, pool, rbac.Scope{IDs: []string{"C-A"}}, []string{"C-B"}, nil)

	wantApp(t, err, 404, "NOT_FOUND")
}

// AC-R1 (helper part): the scope check runs before the 422 check, so an unknown id and an existing id outside the
// scope give the same answer: nothing tells whether a company outside the scope exists.
func TestAC_R1_AnUnknownIdAndAnIdOutsideTheScopeGiveTheSameAnswer(t *testing.T) {
	pool := seedCompanies(t)
	scope := rbac.Scope{IDs: []string{"C-A"}}

	outside := assertAssignable(t, pool, scope, []string{"C-B"}, nil)
	unknown := assertAssignable(t, pool, scope, []string{"C-NOPE"}, nil)

	wantApp(t, outside, 404, "NOT_FOUND")
	wantApp(t, unknown, 404, "NOT_FOUND")
	if outside.Error() != unknown.Error() {
		t.Fatalf("answers differ: %q and %q", outside, unknown)
	}
}

// A list that mixes an id inside and an id outside the scope is refused as a whole.
func TestAssertCompaniesAssignableRefusesAMixedListWithAnIdOutsideTheScope(t *testing.T) {
	pool := seedCompanies(t)

	err := assertAssignable(t, pool, rbac.Scope{IDs: []string{"C-A"}}, []string{"C-A", "C-B"}, nil)

	wantApp(t, err, 404, "NOT_FOUND")
}

// An all-scope actor may assign every active company.
func TestAssertCompaniesAssignableAcceptsActiveCompaniesForTheAllScope(t *testing.T) {
	pool := seedCompanies(t)

	if err := assertAssignable(t, pool, rbac.Scope{All: true}, []string{"C-A", "C-B"}, nil); err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
}

func TestAssertCompaniesAssignableAcceptsAnEmptyList(t *testing.T) {
	pool := seedCompanies(t)

	if err := assertAssignable(t, pool, rbac.Scope{}, nil, nil); err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
}

// An unknown company is refused with 422 for an actor who may see every company.
func TestAssertCompaniesAssignableRefusesAnUnknownCompany(t *testing.T) {
	pool := seedCompanies(t)

	err := assertAssignable(t, pool, rbac.Scope{All: true}, []string{"C-A", "C-NOPE"}, nil)

	wantApp(t, err, 422, "VALIDATION_ERROR")
}

// An inactive company is refused when it is not on the list yet.
func TestAssertCompaniesAssignableRefusesAnInactiveCompanyNotOnTheList(t *testing.T) {
	pool := seedCompanies(t)

	err := assertAssignable(t, pool, rbac.Scope{All: true}, []string{"C-OFF"}, []string{"C-A"})

	wantApp(t, err, 422, "VALIDATION_ERROR")
}

// An inactive company already on the list may stay, so a replace of the whole list never fails on a company
// that was deactivated after the grant.
func TestAssertCompaniesAssignableKeepsAnInactiveCompanyAlreadyOnTheList(t *testing.T) {
	pool := seedCompanies(t)

	if err := assertAssignable(t, pool, rbac.Scope{All: true}, []string{"C-OFF", "C-A"}, []string{"C-OFF"}); err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
}

// A duplicate id in the input inserts once, and the primary key never answers 23505.
func TestInsertCompaniesInsertsADuplicateIdOnce(t *testing.T) {
	pool := seedCompanies(t)

	err := inTx(t, pool, func(tx pgx.Tx) error {
		return accountadmin.InsertCompanies(context.Background(), tx, "target", []string{"C-A", "C-B", "C-A"})
	})
	if err != nil {
		t.Fatal(err)
	}

	if got := linkedCompanies(t, pool, "target"); !slices.Equal(got, []string{"C-A", "C-B"}) {
		t.Fatalf("list = %v, want [C-A C-B]", got)
	}
}

// A company already on the list stays once when it is inserted again.
func TestInsertCompaniesKeepsAnExistingLinkOnce(t *testing.T) {
	pool := seedCompanies(t)
	run := func(ids []string) {
		t.Helper()
		if err := inTx(t, pool, func(tx pgx.Tx) error {
			return accountadmin.InsertCompanies(context.Background(), tx, "target", ids)
		}); err != nil {
			t.Fatal(err)
		}
	}

	run([]string{"C-A"})
	run([]string{"C-A", "C-B"})

	if got := linkedCompanies(t, pool, "target"); !slices.Equal(got, []string{"C-A", "C-B"}) {
		t.Fatalf("list = %v, want [C-A C-B]", got)
	}
}

func TestInsertCompaniesWithAnEmptyListWritesNothing(t *testing.T) {
	pool := seedCompanies(t)

	if err := inTx(t, pool, func(tx pgx.Tx) error {
		return accountadmin.InsertCompanies(context.Background(), tx, "target", nil)
	}); err != nil {
		t.Fatal(err)
	}

	if got := linkedCompanies(t, pool, "target"); len(got) != 0 {
		t.Fatalf("list = %v, want empty", got)
	}
}

// The caller owns the transaction: a rollback removes the links.
func TestInsertCompaniesJoinsTheCallersTransaction(t *testing.T) {
	pool := seedCompanies(t)
	sentinel := context.Canceled

	err := inTx(t, pool, func(tx pgx.Tx) error {
		if err := accountadmin.InsertCompanies(context.Background(), tx, "target", []string{"C-A"}); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("err = %v, want the sentinel", err)
	}

	if got := linkedCompanies(t, pool, "target"); len(got) != 0 {
		t.Fatalf("list = %v after a rollback, want empty", got)
	}
}
