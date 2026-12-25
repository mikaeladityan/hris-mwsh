package approval_test

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "approval"))
}

const processKey = "test.approval"

func exec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("fixture: %v\n%s", err, sql)
	}
}

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func ptr(s string) *string { return &s }

// reset clears the rows of the fixtures before and after the test. The test process key is not a catalog key.
func reset(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.Pool(t)
	clean := func() {
		exec(t, pool, `DELETE FROM workflow_versions WHERE process_key = $1`, processKey)
		exec(t, pool, `DELETE FROM workflow_processes WHERE key = $1`, processKey)
		dbtest.ResetAccessData(t, pool)
		exec(t, pool, `DELETE FROM companies`)
	}
	clean()
	t.Cleanup(clean)
	exec(t, pool, `INSERT INTO workflow_processes (key, name, approver_permissions, updated_at) VALUES ($1, 'Test', '{a:b}', now())`, processKey)
	return pool
}

func seedCompany(t *testing.T, pool *pgxpool.Pool, id string) {
	t.Helper()
	exec(t, pool, `INSERT INTO companies (id, code, legal_name, updated_at) VALUES ($1::text, upper($1::text), $1::text, now())`, id)
}

type wfStep struct {
	approver   string
	escalation string
	hours      int
}

func seedVersion(t *testing.T, pool *pgxpool.Pool, id string, company *string, from time.Time, to *time.Time, cancelled bool, steps ...wfStep) {
	t.Helper()
	exec(t, pool, `INSERT INTO workflow_versions (id, process_key, company_id, effective_from, effective_to, cancelled_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, CASE WHEN $6::boolean THEN now() END, now())`, id, processKey, company, from, to, cancelled)
	for i, s := range steps {
		exec(t, pool, `INSERT INTO workflow_steps (version_id, step_order, approver_permission, escalation_permission, time_limit_hours)
			VALUES ($1, $2, $3, $4, $5)`, id, i+1, s.approver, s.escalation, s.hours)
	}
}

var twoSteps = []wfStep{
	{approver: "calendar:approve", escalation: "company:access:all", hours: 72},
	{approver: "calendar:manage", escalation: "company:access:all", hours: 48},
}

// C-AC8: the company version wins; another company gets the all-companies version.
func TestEffectiveWorkflowPrefersTheCompanyVersionAndFallsBackToTheAllCompaniesVersion(t *testing.T) {
	pool := reset(t)
	seedCompany(t, pool, "comp-a")
	seedCompany(t, pool, "comp-b")
	seedVersion(t, pool, "wf-all", nil, day(2026, 1, 1), nil, false, twoSteps...)
	seedVersion(t, pool, "wf-a", ptr("comp-a"), day(2026, 1, 1), nil, false, wfStep{approver: "calendar:approve", escalation: "company:access:all", hours: 24})

	a, err := approval.EffectiveWorkflow(context.Background(), pool, processKey, ptr("comp-a"), day(2026, 12, 23))
	if err != nil {
		t.Fatal(err)
	}
	if a.VersionID != "wf-a" || len(a.Steps) != 1 || a.Steps[0].TimeLimitHours != 24 {
		t.Fatalf("company A: version %q steps %+v, want wf-a with 1 step of 24 hours", a.VersionID, a.Steps)
	}

	b, err := approval.EffectiveWorkflow(context.Background(), pool, processKey, ptr("comp-b"), day(2026, 12, 23))
	if err != nil {
		t.Fatal(err)
	}
	if b.VersionID != "wf-all" || len(b.Steps) != 2 {
		t.Fatalf("company B: version %q with %d steps, want wf-all with 2", b.VersionID, len(b.Steps))
	}
	if b.Steps[0].Order != 1 || b.Steps[0].ApproverPermission != "calendar:approve" ||
		b.Steps[1].Order != 2 || b.Steps[1].EscalationPermission != "company:access:all" || b.Steps[1].TimeLimitHours != 48 {
		t.Fatalf("company B steps in the wrong order or shape: %+v", b.Steps)
	}
}

func TestEffectiveWorkflowUsesTheVersionThatIsEffectiveOnTheDate(t *testing.T) {
	pool := reset(t)
	seedCompany(t, pool, "comp-a")
	seedVersion(t, pool, "wf-old", nil, day(2026, 1, 1), ptr2(day(2026, 7, 1)), false, twoSteps...)
	seedVersion(t, pool, "wf-new", nil, day(2026, 7, 1), nil, false, twoSteps[0])

	// effective_to is exclusive: on 2026-07-01 the new version applies, on 2026-06-30 the old one.
	for date, want := range map[time.Time]string{day(2026, 6, 30): "wf-old", day(2026, 7, 1): "wf-new"} {
		got, err := approval.EffectiveWorkflow(context.Background(), pool, processKey, ptr("comp-a"), date)
		if err != nil {
			t.Fatal(err)
		}
		if got.VersionID != want {
			t.Fatalf("on %s: version %q, want %q", date.Format("2006-01-02"), got.VersionID, want)
		}
	}
}

func ptr2(t time.Time) *time.Time { return &t }

func TestEffectiveWorkflowReturnsErrNoWorkflowWhenNoVersionApplies(t *testing.T) {
	pool := reset(t)
	seedCompany(t, pool, "comp-a")
	seedVersion(t, pool, "wf-cancelled", nil, day(2026, 1, 1), nil, true, twoSteps...)
	seedVersion(t, pool, "wf-future", nil, day(2027, 1, 1), nil, false, twoSteps...)
	seedVersion(t, pool, "wf-other-company", ptr("comp-a"), day(2026, 1, 1), nil, false, twoSteps...)
	seedCompany(t, pool, "comp-b")

	for name, company := range map[string]*string{"company with a cancelled and a future all-companies version only": ptr("comp-b")} {
		_, err := approval.EffectiveWorkflow(context.Background(), pool, processKey, company, day(2026, 12, 23))
		if !errors.Is(err, approval.ErrNoWorkflow) {
			t.Fatalf("%s: err = %v, want ErrNoWorkflow", name, err)
		}
	}
	// Positive control: company A has its own live version on the same date.
	if got, err := approval.EffectiveWorkflow(context.Background(), pool, processKey, ptr("comp-a"), day(2026, 12, 23)); err != nil || got.VersionID != "wf-other-company" {
		t.Fatalf("control: version %q err %v, want wf-other-company", got.VersionID, err)
	}
}

type holder struct {
	id        string
	status    string
	system    bool
	perms     []string
	companies []string
}

// seedHolders inserts one role and one account per holder, with its own position so is_system differs per holder.
func seedHolders(t *testing.T, pool *pgxpool.Pool, holders ...holder) {
	t.Helper()
	dbtest.SeedDivision(t, pool, "div", "")
	for _, h := range holders {
		dbtest.SeedPosition(t, pool, "pos-"+h.id, nil, h.system)
		dbtest.SeedRole(t, pool, "role-"+h.id, "div", "pos-"+h.id, h.perms)
		dbtest.SeedAccount(t, pool, h.id, h.status, "role-"+h.id)
		for _, c := range h.companies {
			exec(t, pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, h.id, c)
		}
	}
}

func holderIDs(t *testing.T, pool *pgxpool.Pool, perm string, companies []string, exclude string) []string {
	t.Helper()
	got, err := approval.Holders(context.Background(), pool, perm, companies, exclude)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// C-AC28, P-AC6: the holders of a key inside the company scope.
func TestHoldersRespectTheCompanyScope(t *testing.T) {
	pool := reset(t)
	seedCompany(t, pool, "comp-a")
	seedCompany(t, pool, "comp-b")
	approve := []string{rbac.CalendarApprove}
	seedHolders(t, pool,
		holder{id: "in-a", status: "ACTIVE", perms: approve, companies: []string{"comp-a"}},
		holder{id: "in-b", status: "ACTIVE", perms: approve, companies: []string{"comp-b"}},
		holder{id: "in-ab", status: "ACTIVE", perms: approve, companies: []string{"comp-a", "comp-b"}},
		holder{id: "no-company", status: "ACTIVE", perms: approve},
		holder{id: "wrong-key", status: "ACTIVE", perms: []string{rbac.CalendarRead}, companies: []string{"comp-a"}},
	)

	if got, want := holderIDs(t, pool, rbac.CalendarApprove, []string{"comp-a"}, ""), []string{"in-a", "in-ab"}; !slices.Equal(got, want) {
		t.Fatalf("company A holders = %v, want %v", got, want)
	}
	if got, want := holderIDs(t, pool, rbac.CalendarApprove, []string{"comp-b"}, ""), []string{"in-ab", "in-b"}; !slices.Equal(got, want) {
		t.Fatalf("company B holders = %v, want %v", got, want)
	}
	// A set of companies needs the scope of every company in it.
	if got, want := holderIDs(t, pool, rbac.CalendarApprove, []string{"comp-a", "comp-b"}, ""), []string{"in-ab"}; !slices.Equal(got, want) {
		t.Fatalf("audience A+B holders = %v, want %v", got, want)
	}
}

func TestHoldersIncludeTheAllKeyAndTheSystemPositionForAnyCompanySet(t *testing.T) {
	pool := reset(t)
	seedCompany(t, pool, "comp-a")
	seedHolders(t, pool,
		holder{id: "all-key", status: "ACTIVE", perms: []string{rbac.CalendarApprove, rbac.CompanyAccessAll}},
		holder{id: "system", status: "ACTIVE", system: true},
		holder{id: "key-no-scope", status: "ACTIVE", perms: []string{rbac.CalendarApprove}},
		holder{id: "all-key-no-perm", status: "ACTIVE", perms: []string{rbac.CompanyAccessAll}},
	)

	want := []string{"all-key", "system"}
	if got := holderIDs(t, pool, rbac.CalendarApprove, []string{"comp-a"}, ""); !slices.Equal(got, want) {
		t.Fatalf("company A holders = %v, want %v", got, want)
	}
	// An empty set is a scope not bound to one company: only the all scope qualifies.
	if got := holderIDs(t, pool, rbac.CalendarApprove, nil, ""); !slices.Equal(got, want) {
		t.Fatalf("empty set holders = %v, want %v", got, want)
	}
}

// P-AC6: no active holder gives an empty list, so the caller can refuse the submit.
func TestHoldersAreEmptyWhenNoActiveAccountHoldsTheKey(t *testing.T) {
	pool := reset(t)
	seedCompany(t, pool, "comp-a")
	seedHolders(t, pool,
		holder{id: "suspended", status: "SUSPENDED", perms: []string{rbac.CalendarApprove, rbac.CompanyAccessAll}},
		holder{id: "pending", status: "PENDING", perms: []string{rbac.CalendarApprove}, companies: []string{"comp-a"}},
		holder{id: "other-key", status: "ACTIVE", perms: []string{rbac.CalendarManage}, companies: []string{"comp-a"}},
	)

	got := holderIDs(t, pool, rbac.CalendarApprove, []string{"comp-a"}, "")
	if len(got) != 0 {
		t.Fatalf("holders = %v, want none", got)
	}
	if got == nil {
		t.Fatal("the result must be an empty slice, not nil")
	}
}

// D09: the batch form answers each pair like Holders does for one company (tobo-r2-r2-s1-F1).
func TestHoldersForPairsMatchesHolders(t *testing.T) {
	pool := reset(t)
	seedCompany(t, pool, "comp-a")
	seedCompany(t, pool, "comp-b")
	approve := []string{rbac.CalendarApprove}
	seedHolders(t, pool,
		holder{id: "in-a", status: "ACTIVE", perms: approve, companies: []string{"comp-a"}},
		holder{id: "in-ab", status: "ACTIVE", perms: approve, companies: []string{"comp-a", "comp-b"}},
		holder{id: "all-key", status: "ACTIVE", perms: []string{rbac.CalendarApprove, rbac.CompanyAccessAll}},
		holder{id: "system", status: "ACTIVE", system: true},
		holder{id: "suspended", status: "SUSPENDED", perms: approve, companies: []string{"comp-a"}},
		holder{id: "wrong-key", status: "ACTIVE", perms: []string{rbac.CalendarRead}, companies: []string{"comp-a"}},
	)
	pairs := []approval.KeyCompany{
		{Permission: rbac.CalendarApprove, CompanyID: "comp-a"},
		{Permission: rbac.CalendarApprove, CompanyID: "comp-b"},
		{Permission: rbac.CalendarManage, CompanyID: "comp-a"},
		{Permission: rbac.CalendarApprove, CompanyID: "comp-a"}, // a repeated pair is read once
	}

	got, err := approval.HoldersForPairs(context.Background(), pool, pairs)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("pairs = %d, want 3", len(got))
	}
	for _, p := range pairs {
		want := holderIDs(t, pool, p.Permission, []string{p.CompanyID}, "")
		if !slices.Equal(got[p], want) {
			t.Errorf("holders of %v = %v, want %v", p, got[p], want)
		}
	}
	if got[pairs[2]] == nil {
		t.Error("a pair with no holder must be an empty slice, not nil")
	}
}

func TestHoldersLeaveOutTheExcludedAccount(t *testing.T) {
	pool := reset(t)
	seedCompany(t, pool, "comp-a")
	seedHolders(t, pool,
		holder{id: "maker", status: "ACTIVE", perms: []string{rbac.CalendarApprove}, companies: []string{"comp-a"}},
		holder{id: "other", status: "ACTIVE", perms: []string{rbac.CalendarApprove}, companies: []string{"comp-a"}},
	)

	if got, want := holderIDs(t, pool, rbac.CalendarApprove, []string{"comp-a"}, "maker"), []string{"other"}; !slices.Equal(got, want) {
		t.Fatalf("holders = %v, want %v", got, want)
	}
	if got, want := holderIDs(t, pool, rbac.CalendarApprove, []string{"comp-a"}, ""), []string{"maker", "other"}; !slices.Equal(got, want) {
		t.Fatalf("control without exclusion = %v, want %v", got, want)
	}
}
