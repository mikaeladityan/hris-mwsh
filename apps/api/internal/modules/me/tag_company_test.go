package me

import (
	"net/http"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// AC-L8, AC-L12 (BR-L5, BR-L8): an act-as start or end row names the real actor and carries the companies of the
// target. A target with an empty list gives one untagged row.

// giveCompanies puts the companies on the access list of an account.
func giveCompanies(t *testing.T, pool *pgxpool.Pool, accountID string, companyIDs ...string) {
	t.Helper()
	for _, c := range companyIDs {
		mustExec(t, pool, `INSERT INTO companies (id, code, legal_name, updated_at) VALUES ($1::text, $1::text, $1::text, now()) ON CONFLICT (id) DO NOTHING`, c)
		mustExec(t, pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, accountID, c)
	}
}

// companiesOfRows lists the sorted company tags of the log rows of one actor whose description starts with the text
// ("<none>" for an untagged row).
func companiesOfRows(t *testing.T, e *env, actorEmail, prefix string) []string {
	t.Helper()
	rows, err := e.pool.Query(t.Context(), `SELECT COALESCE(company_id, '<none>') FROM logging_activities
		WHERE email = $1 AND description LIKE $2 || '%' ORDER BY company_id`, actorEmail, prefix)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			t.Fatal(err)
		}
		out = append(out, c)
	}
	slices.Sort(out)
	return out
}

func TestACL8_AnActAsStartRowNamesTheActorAndCarriesTheCompaniesOfTheTarget(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)
	giveCompanies(t, e.pool, aid("sari"), "TAGA", "TAGB")
	mustExec(t, e.pool, `TRUNCATE logging_activities`)

	wantStatus(t, e.startAs("budi", "sari"), http.StatusCreated)

	got := companiesOfRows(t, e, aemail("budi"), "Mulai act-as sebagai")
	if !slices.Equal(got, []string{"TAGA", "TAGB"}) {
		t.Fatalf("start rows carry %v, want one row for each company of the target", got)
	}
}

func TestACL12_AnActAsStartForATargetWithoutACompanyWritesOneUntaggedRow(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)
	mustExec(t, e.pool, `TRUNCATE logging_activities`)

	wantStatus(t, e.startAs("budi", "sari"), http.StatusCreated)

	got := companiesOfRows(t, e, aemail("budi"), "Mulai act-as sebagai")
	if !slices.Equal(got, []string{"<none>"}) {
		t.Fatalf("start rows carry %v, want one untagged row", got)
	}
}

func TestACL12_AnActAsEndRowCarriesTheCompaniesOfTheTarget(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)
	giveCompanies(t, e.pool, aid("sari"), "TAGA")
	wantStatus(t, e.startAs("budi", "sari"), http.StatusCreated)
	mustExec(t, e.pool, `TRUNCATE logging_activities`)

	wantStatus(t, e.callAs("budi", http.MethodDelete, "/session", nil), http.StatusOK)

	got := companiesOfRows(t, e, aemail("budi"), "Selesai act-as sebagai")
	if !slices.Equal(got, []string{"TAGA"}) {
		t.Fatalf("end rows carry %v, want the company of the target", got)
	}
}
