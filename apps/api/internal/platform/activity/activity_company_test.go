package activity_test

import (
	"context"
	"sort"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
)

type taggedEntry struct {
	email, activityName, description string
	company                          *string
}

func taggedEntries(t *testing.T, pool *pgxpool.Pool) []taggedEntry {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		`SELECT email, activity::text, description, company_id FROM logging_activities ORDER BY company_id NULLS FIRST, id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []taggedEntry
	for rows.Next() {
		var e taggedEntry
		if err := rows.Scan(&e.email, &e.activityName, &e.description, &e.company); err != nil {
			t.Fatal(err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func companyOf(e taggedEntry) string {
	if e.company == nil {
		return "<untagged>"
	}
	return *e.company
}

// AC-L1 (writer part): Given an action that touches company A and company B, when the change commits,
// then one row exists per company, with the same text and the same actor.
func TestAC_L1_LogTxCompaniesWritesOneRowPerCompanyWithTheSameTextAndActor(t *testing.T) {
	w, pool := newWriter(t)
	ctx := userCtx(auth.User{ID: "u1", Email: "group@example.test"})

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.LogTxCompanies(ctx, tx, []string{"co-b", "co-a"}, activity.Update, "Changed the company list"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	got := taggedEntries(t, pool)
	if len(got) != 2 {
		t.Fatalf("entries = %+v, want 2 rows", got)
	}
	companies := []string{companyOf(got[0]), companyOf(got[1])}
	sort.Strings(companies)
	if companies[0] != "co-a" || companies[1] != "co-b" {
		t.Fatalf("companies = %v, want [co-a co-b]", companies)
	}
	for _, e := range got {
		if e.email != "group@example.test" || e.activityName != "UPDATE" || e.description != "Changed the company list" {
			t.Fatalf("row = %+v, want the same actor, activity, and text on both rows", e)
		}
	}
}

// AC-L1 (writer part): one company gives one row tagged with it.
func TestAC_L1_LogCompaniesWritesOneRowForOneCompany(t *testing.T) {
	w, pool := newWriter(t)
	ctx := userCtx(auth.User{ID: "u1", Email: "hr-a@example.test"})

	w.LogCompanies(ctx, []string{"co-a"}, activity.Create, "Created an account")

	got := taggedEntries(t, pool)
	if len(got) != 1 || companyOf(got[0]) != "co-a" || got[0].email != "hr-a@example.test" {
		t.Fatalf("entries = %+v, want one row of co-a", got)
	}
}

// N4: a repeated company id writes one row, not two.
func TestLogCompaniesWritesOneRowForARepeatedCompanyId(t *testing.T) {
	w, pool := newWriter(t)
	ctx := userCtx(auth.User{ID: "u1", Email: "hr-a@example.test"})

	w.LogCompanies(ctx, []string{"co-a", "co-a"}, activity.Create, "Created an account")

	if got := taggedEntries(t, pool); len(got) != 1 {
		t.Fatalf("entries = %+v, want 1 row", got)
	}
}

// AC-L8 (writer part): Given `group` acts as `u-a`, when the change commits, then the row names the
// `group` email, starts with `[act-as <u-a email>]`, and carries company A.
func TestAC_L8_LogTxCompaniesInAnActAsSessionKeepsTheRealActorAndThePrefix(t *testing.T) {
	w, pool := newWriter(t)
	ctx := userCtx(auth.User{ID: "u-a", Email: "u-a@example.test", Act: &auth.Actor{ID: "g1", Email: "group@example.test", SID: "sid"}})

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.LogTxCompanies(ctx, tx, []string{"co-a"}, activity.Update, "Changed the profile"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	got := taggedEntries(t, pool)
	if len(got) != 1 {
		t.Fatalf("entries = %+v, want 1 row", got)
	}
	if got[0].email != "group@example.test" ||
		got[0].description != "[act-as u-a@example.test] Changed the profile" ||
		companyOf(got[0]) != "co-a" {
		t.Fatalf("row = %+v, want the real actor, the act-as prefix, and co-a", got[0])
	}
}

// AC-L8 (writer part): the same holds for the writer that takes the actor from its arguments.
func TestAC_L8_LogAsTxCompaniesKeepsTheActorAndThePrefixOnEveryRow(t *testing.T) {
	w, pool := newWriter(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.LogAsTxCompanies(ctx, tx, "group@example.test", "u-a@example.test", []string{"co-a", "co-b"}, activity.Update, "Changed the list"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	got := taggedEntries(t, pool)
	if len(got) != 2 {
		t.Fatalf("entries = %+v, want 2 rows", got)
	}
	for _, e := range got {
		if e.email != "group@example.test" || e.description != "[act-as u-a@example.test] Changed the list" {
			t.Fatalf("row = %+v, want the real actor and the prefix", e)
		}
	}
}

// AC-L11: Given a row written without a company, when it is read, then company_id is NULL (untagged).
// An empty list and a nil list both write one untagged row (N4).
func TestAC_L11_AnEmptyCompanyListWritesOneUntaggedRow(t *testing.T) {
	w, pool := newWriter(t)
	ctx := userCtx(auth.User{ID: "u1", Email: "group@example.test"})

	w.LogCompanies(ctx, nil, activity.Update, "No company")
	w.LogCompanies(ctx, []string{}, activity.Update, "Empty company list")
	w.Log(ctx, activity.Update, "Old method")

	got := taggedEntries(t, pool)
	if len(got) != 3 {
		t.Fatalf("entries = %+v, want 3 rows", got)
	}
	for _, e := range got {
		if e.company != nil {
			t.Fatalf("row = %+v, want an untagged row", e)
		}
	}
}

// BR-L1: a transaction that rolls back leaves no row, for every company of the action.
func TestLogTxCompaniesRollbackLeavesNoRow(t *testing.T) {
	w, pool := newWriter(t)
	ctx := userCtx(auth.User{ID: "u1", Email: "group@example.test"})

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.LogTxCompanies(ctx, tx, []string{"co-a", "co-b"}, activity.Update, "Rolled back"); err != nil {
		t.Fatal(err)
	}
	// A failure after the row insert: the caller returns an error and rolls back.
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}

	if got := taggedEntries(t, pool); len(got) != 0 {
		t.Fatalf("entries = %+v after a rollback, want none", got)
	}
}

// LogTxCompanies returns the error of a request without a user, as LogTx does.
func TestLogTxCompaniesRefusesAContextWithoutARequestUser(t *testing.T) {
	w, pool := newWriter(t)
	tx, err := pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background()) //nolint:errcheck // test cleanup

	if err := w.LogTxCompanies(context.Background(), tx, []string{"co-a"}, activity.Update, "No user"); err == nil {
		t.Fatal("want an error for a context without a request user")
	}
}
