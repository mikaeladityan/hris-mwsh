package activitylog

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/activitylog/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The merge of the per-company windows (data.md, decision D02-A, AC-L6): one statement per company, one merged
// page in the order created_at DESC, id DESC.

func logAt(id int32, at time.Time) store.ListActivityLogsScopedBranchRow {
	return store.ListActivityLogsScopedBranchRow{ID: id, CreatedAt: pgtype.Timestamp{Time: at, Valid: true}}
}

func idsOf(rows []store.ListActivityLogsScopedBranchRow) []int32 {
	out := []int32{}
	for _, r := range rows {
		out = append(out, r.ID)
	}
	return out
}

// AC-L6: the windows of two companies merge into one newest-first list.
func TestACL6_MergeWindowsOrdersTheRowsOfSeveralCompanies(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	a := []store.ListActivityLogsScopedBranchRow{logAt(9, t0.Add(-1*time.Minute)), logAt(5, t0.Add(-5*time.Minute)), logAt(1, t0.Add(-9*time.Minute))}
	b := []store.ListActivityLogsScopedBranchRow{logAt(8, t0), logAt(6, t0.Add(-4*time.Minute)), logAt(2, t0.Add(-8*time.Minute))}

	got := idsOf(mergeWindows([][]store.ListActivityLogsScopedBranchRow{a, b}, 0, 10))

	if want := []int32{8, 9, 6, 5, 2, 1}; !slices.Equal(got, want) {
		t.Fatalf("merge = %v, want %v", got, want)
	}
}

// AC-L6: rows with an equal created_at in two companies sort by id, the higher id first, so a page boundary is stable.
func TestACL6_MergeWindowsBreaksATieByTheHigherID(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	a := []store.ListActivityLogsScopedBranchRow{logAt(7, at), logAt(3, at)}
	b := []store.ListActivityLogsScopedBranchRow{logAt(5, at), logAt(4, at)}

	got := idsOf(mergeWindows([][]store.ListActivityLogsScopedBranchRow{a, b}, 0, 10))

	if want := []int32{7, 5, 4, 3}; !slices.Equal(got, want) {
		t.Fatalf("merge = %v, want %v", got, want)
	}
}

// AC-L6: skip and take cut the merged list; a skip beyond the rows gives an empty page.
func TestACL6_MergeWindowsCutsSkipAndTake(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	a := []store.ListActivityLogsScopedBranchRow{logAt(4, t0.Add(-1*time.Minute)), logAt(2, t0.Add(-3*time.Minute))}
	b := []store.ListActivityLogsScopedBranchRow{logAt(3, t0.Add(-2*time.Minute)), logAt(1, t0.Add(-4*time.Minute))}
	w := [][]store.ListActivityLogsScopedBranchRow{a, b}

	if got, want := idsOf(mergeWindows(w, 1, 2)), []int32{3, 2}; !slices.Equal(got, want) {
		t.Fatalf("page = %v, want %v", got, want)
	}
	if got, want := idsOf(mergeWindows(w, 3, 5)), []int32{1}; !slices.Equal(got, want) {
		t.Fatalf("last page = %v, want %v", got, want)
	}
	if got := mergeWindows(w, 4, 2); got == nil || len(got) != 0 {
		t.Fatalf("page after the end = %v, want an empty list", got)
	}
}

// AC-L2, AC-L6: no window, or only windows of companies with no row, give an empty page (never nil).
func TestACL6_MergeWindowsOfCompaniesWithNoRowIsEmpty(t *testing.T) {
	for name, w := range map[string][][]store.ListActivityLogsScopedBranchRow{
		"no window":       nil,
		"empty windows":   {{}, {}},
		"one empty group": {{}, {logAt(1, time.Now())}},
	} {
		got := mergeWindows(w, 0, 20)
		if name == "one empty group" {
			if len(got) != 1 {
				t.Fatalf("%s: rows = %v, want 1", name, idsOf(got))
			}
			continue
		}
		if got == nil || len(got) != 0 {
			t.Fatalf("%s: rows = %v, want an empty list", name, got)
		}
	}
}

// AC-L6: pages of a reader with two companies never repeat or skip a row, also when rows of the two companies
// share one created_at. The pages equal the table order created_at DESC, id DESC over the two companies.
func TestACL6_ConsecutivePagesAcrossCompaniesFollowTheKeysetOrder(t *testing.T) {
	e := newScopeEnv(t)
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, scopeHR, scopeCompanyB); err != nil {
		t.Fatal(err)
	}
	base := time.Now().Add(-time.Hour)
	for i := 0; i < 15; i++ {
		company := scopeCompanyA
		if i%2 == 1 {
			company = scopeCompanyB
		}
		// Three rows share each timestamp, so the id decides the order inside a tie.
		seedTagged(t, e.pool, company, "UPDATE", "k"+string(rune('a'+i)), base.Add(-time.Duration(i/3)*time.Minute))
	}
	seedTagged(t, e.pool, "", "UPDATE", "untagged", base.Add(time.Minute))
	rows, err := e.pool.Query(ctx, `SELECT description FROM logging_activities WHERE company_id IN ($1, $2) ORDER BY created_at DESC, id DESC`, scopeCompanyA, scopeCompanyB)
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			t.Fatal(err)
		}
		want = append(want, d)
	}
	rows.Close()

	var got []string
	for page := 1; page <= 4; page++ {
		_, items := e.listItems(t, e.hrToken(t), "?take=4&page="+string(rune('0'+page)))
		got = append(got, items...)
	}

	if !slices.Equal(got, want) || len(want) != 15 {
		t.Fatalf("pages = %v, table order = %v", got, want)
	}
}

// AC-L6, AC-L2: a company with no row adds nothing to the page; the total counts the visible rows only.
func TestACL6_ACompanyWithNoRowAddsNothingToThePage(t *testing.T) {
	e := newScopeEnv(t)
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, scopeHR, scopeCompanyB); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	seedTagged(t, e.pool, scopeCompanyA, "UPDATE", "only-a-1", now.Add(-2*time.Minute))
	seedTagged(t, e.pool, scopeCompanyA, "UPDATE", "only-a-2", now.Add(-1*time.Minute))

	d, got := e.listItems(t, e.hrToken(t), "")

	if !slices.Equal(got, []string{"only-a-2", "only-a-1"}) || d["total"] != float64(2) {
		t.Fatalf("items = %v, total = %v", got, d["total"])
	}
}

// AC-L2: a scope with no company returns an empty page and a zero count at the service level, without an error.
func TestACL2_AnEmptyScopeReturnsAnEmptyPage(t *testing.T) {
	e := newScopeEnv(t)
	seedThreeRows(t, e)
	svc := newService(e.pool, time.Now)

	res, err := svc.listFor(context.Background(), listQuery{Page: 1, Take: 20}, rbac.Scope{})

	if err != nil || res.Items == nil || len(res.Items) != 0 || res.Total != 0 || res.TotalCapped {
		t.Fatalf("result = %+v, err = %v", res, err)
	}
}
