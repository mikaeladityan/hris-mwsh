package activitylog

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// maxListWindow is the end row of one list page (ADR 0013).
const maxListWindow = httpx.MaxListWindow

// Port of apps/api/src/test/activity-log/service.test.ts.

func ids(items []logItem) []int32 {
	out := make([]int32, len(items))
	for i, it := range items {
		out[i] = it.ID
	}
	return out
}

func descriptions(items []logItem) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.Description
	}
	return out
}

func TestListFiltersByActivityNewestFirst(t *testing.T) {
	e := newEnv(t)
	now := time.Now()
	seedLog(t, e.pool, "svc@test.local", "LOGIN", "recent login", now.Add(-1*day))
	seedLog(t, e.pool, "svc@test.local", "UPDATE", "mid update", now.Add(-10*day))
	seedLog(t, e.pool, "svc@test.local", "DELETE", "old delete", now.Add(-40*day))
	seedLog(t, e.pool, "svc@test.local", "DELETE", "older delete", now.Add(-41*day))

	res, err := newService(e.pool, time.Now).list(context.Background(), listQuery{Email: "svc@test.local", Activity: "DELETE", Page: 1, Take: 20})
	if err != nil {
		t.Fatal(err)
	}
	if got := descriptions(res.Items); !slices.Equal(got, []string{"old delete", "older delete"}) {
		t.Fatalf("items = %v", got)
	}
}

func TestListPaginatesAndReportsTotal(t *testing.T) {
	e := newEnv(t)
	seedSeries(t, e.pool, "svc@test.local", "LOGIN", "row", 3, time.Now(), time.Minute)

	res, err := newService(e.pool, time.Now).list(context.Background(), listQuery{Email: "svc@test.local", Page: 1, Take: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 2 || res.Total != 3 || res.Page != 1 || res.Take != 2 {
		t.Fatalf("got %d items, total %d, page %d, take %d", len(res.Items), res.Total, res.Page, res.Take)
	}
}

func TestListDateToIsAnExclusiveBoundary(t *testing.T) {
	e := newEnv(t)
	seedLog(t, e.pool, "b@test.local", "LOGIN", "selected day", time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
	seedLog(t, e.pool, "b@test.local", "LOGIN", "next day boundary", time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC))
	to := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)

	res, err := newService(e.pool, time.Now).list(context.Background(), listQuery{Email: "b@test.local", DateTo: &to, Page: 1, Take: 20})
	if err != nil {
		t.Fatal(err)
	}
	if got := descriptions(res.Items); !slices.Equal(got, []string{"selected day"}) {
		t.Fatalf("items = %v", got)
	}
}

// AC12: equal created_at orders by id descending across page 1 and page 2.
func TestListEqualCreatedAtOrdersByIDDescending(t *testing.T) {
	e := newEnv(t)
	moment := time.Date(2026, 2, 1, 8, 0, 0, 0, time.UTC)
	for i := 0; i < 3; i++ {
		seedLog(t, e.pool, "tie@test.local", "LOGIN", fmt.Sprintf("tie %d", i), moment)
	}
	svc := newService(e.pool, time.Now)
	all, err := svc.list(context.Background(), listQuery{Email: "tie@test.local", Page: 1, Take: 3})
	if err != nil {
		t.Fatal(err)
	}
	asc := ids(all.Items)
	slices.Reverse(asc) // the list is newest first, so reverse gives ascending ids

	p1, _ := svc.list(context.Background(), listQuery{Email: "tie@test.local", Page: 1, Take: 2})
	p2, _ := svc.list(context.Background(), listQuery{Email: "tie@test.local", Page: 2, Take: 2})
	want1 := []int32{asc[2], asc[1]}
	if !slices.Equal(ids(p1.Items), want1) || !slices.Equal(ids(p2.Items), []int32{asc[0]}) {
		t.Fatalf("page1 %v page2 %v, ascending ids %v", ids(p1.Items), ids(p2.Items), asc)
	}
}

// AC13: the last page holds the remaining row; the next page is empty with the exact total.
func TestListLastPageAndEmptyNextPage(t *testing.T) {
	e := newEnv(t)
	seedSeries(t, e.pool, "p@test.local", "LOGIN", "row", 5, time.Now(), time.Minute)
	svc := newService(e.pool, time.Now)

	p3, _ := svc.list(context.Background(), listQuery{Email: "p@test.local", Page: 3, Take: 2})
	p4, err := svc.list(context.Background(), listQuery{Email: "p@test.local", Page: 4, Take: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(p3.Items) != 1 || len(p4.Items) != 0 || p4.Total != 5 || p4.TotalCapped {
		t.Fatalf("p3 %d items; p4 %d items, total %d, capped %v", len(p3.Items), len(p4.Items), p4.Total, p4.TotalCapped)
	}
}

// AC14: a row written between pages repeats the page-edge row and skips none.
func TestListRowWrittenBetweenPagesRepeatsTheEdgeRow(t *testing.T) {
	e := newEnv(t)
	seedSeries(t, e.pool, "w@test.local", "LOGIN", "row", 3, time.Now().Add(-time.Hour), time.Minute)
	svc := newService(e.pool, time.Now)
	p1, _ := svc.list(context.Background(), listQuery{Email: "w@test.local", Page: 1, Take: 2})

	seedLog(t, e.pool, "w@test.local", "LOGIN", "row 13", time.Now())
	p2, err := svc.list(context.Background(), listQuery{Email: "w@test.local", Page: 2, Take: 2})
	if err != nil {
		t.Fatal(err)
	}
	// page 1 was rows 0,1; the new newest row shifts page 2 to rows 1,2: row 1 repeats, none is skipped.
	if p1.Items[1].ID != p2.Items[0].ID || len(p2.Items) != 2 {
		t.Fatalf("page1 %v page2 %v", ids(p1.Items), ids(p2.Items))
	}
}

// AC15: a retention delete between pages shifts the next page without a gap.
func TestListRetentionDeleteBetweenPagesLeavesNoGap(t *testing.T) {
	e := newEnv(t)
	now := time.Now()
	seedLog(t, e.pool, "r@test.local", "LOGIN", "row 12", now.Add(-1*time.Hour))
	seedLog(t, e.pool, "r@test.local", "LOGIN", "row 11", now.Add(-2*time.Hour))
	seedLog(t, e.pool, "r@test.local", "LOGIN", "row 10", now.Add(-3*time.Hour))
	seedLog(t, e.pool, "r@test.local", "LOGIN", "row 9", now.Add(-366*day))
	svc := newService(e.pool, time.Now)

	p1, _ := svc.list(context.Background(), listQuery{Email: "r@test.local", Page: 1, Take: 2})
	if got := descriptions(p1.Items); !slices.Equal(got, []string{"row 12", "row 11"}) {
		t.Fatalf("page 1 = %v", got)
	}
	pruned, err := svc.prune(context.Background(), 365, nil)
	if err != nil || pruned.Deleted != 1 {
		t.Fatalf("prune = %+v, %v", pruned, err)
	}
	p2, _ := svc.list(context.Background(), listQuery{Email: "r@test.local", Page: 2, Take: 2})
	if got := descriptions(p2.Items); !slices.Equal(got, []string{"row 10"}) {
		t.Fatalf("page 2 = %v", got)
	}
}

// AC16 and AC17: 10,001 matching rows report total 10,000 and capped; exactly 10,000 report exact.
func TestListCapsTheTotalAtTheListWindow(t *testing.T) {
	cases := []struct {
		name       string
		rows       int
		wantCapped bool
	}{{"10001 rows", maxListWindow + 1, true}, {"10000 rows", maxListWindow, false}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			seedSeries(t, e.pool, "cap@test.local", "LOGIN", "bulk", tc.rows, time.Now(), time.Second)

			res, err := newService(e.pool, time.Now).list(context.Background(), listQuery{Email: "cap@test.local", Page: 1, Take: 20})
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Items) != 20 || res.Total != maxListWindow || res.TotalCapped != tc.wantCapped {
				t.Fatalf("items %d, total %d, capped %v", len(res.Items), res.Total, res.TotalCapped)
			}
		})
	}
}

// AC27: with search, 10,001 matching descriptions report total 10,000 and capped.
func TestListCapsTheTotalWithSearch(t *testing.T) {
	e := newEnv(t)
	seedSeries(t, e.pool, "s@test.local", "UPDATE", "qzneedle27 note", maxListWindow+1, time.Now(), time.Second)

	res, err := newService(e.pool, time.Now).list(context.Background(), listQuery{Search: "qzneedle27", Page: 1, Take: 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 20 || res.Total != maxListWindow || !res.TotalCapped {
		t.Fatalf("items %d, total %d, capped %v", len(res.Items), res.Total, res.TotalCapped)
	}
}

// AC18: no matching row gives empty items, total 0, and capped false. The items are an empty list, not null.
func TestListEmptyResult(t *testing.T) {
	e := newEnv(t)
	res, err := newService(e.pool, time.Now).list(context.Background(), listQuery{Email: "nobody@test.local", Page: 1, Take: 20})
	if err != nil {
		t.Fatal(err)
	}
	if res.Items == nil || len(res.Items) != 0 || res.Total != 0 || res.TotalCapped {
		t.Fatalf("res = %+v", res)
	}
}

// AC19 and AC26: each filter applies to the rows and to the count (20,000 rows, 30 match).
func TestListFilterAppliesToRowsAndCount(t *testing.T) {
	cases := []struct {
		name  string
		seed  func(t *testing.T, e *env)
		query listQuery
		check func(it logItem) bool
	}{
		{
			name: "activity",
			seed: func(t *testing.T, e *env) {
				seedSeries(t, e.pool, "f@test.local", "LOGIN", "row", 30, time.Now(), time.Second)
				seedSeries(t, e.pool, "f@test.local", "UPDATE", "row", 19970, time.Now().Add(-time.Hour), time.Second)
			},
			query: listQuery{Email: "f@test.local", Activity: "LOGIN"},
			check: func(it logItem) bool { return it.Activity == "LOGIN" },
		},
		{
			name: "search",
			seed: func(t *testing.T, e *env) {
				seedSeries(t, e.pool, "f@test.local", "UPDATE", "qzneedle26 note", 30, time.Now(), time.Second)
				seedSeries(t, e.pool, "f@test.local", "UPDATE", "note", 19970, time.Now().Add(-time.Hour), time.Second)
			},
			query: listQuery{Email: "f@test.local", Search: "QZNEEDLE26"},
			check: func(it logItem) bool { return len(it.Description) > 0 && it.Description[:10] == "qzneedle26" },
		},
		{
			name: "email",
			seed: func(t *testing.T, e *env) {
				seedSeries(t, e.pool, "needle-mail@test.local", "UPDATE", "row", 30, time.Now(), time.Second)
				seedSeries(t, e.pool, "other-mail@test.local", "UPDATE", "row", 19970, time.Now().Add(-time.Hour), time.Second)
			},
			query: listQuery{Email: "NEEDLE-MAIL"},
			check: func(it logItem) bool { return it.Email == "needle-mail@test.local" },
		},
		{
			name: "date range",
			seed: func(t *testing.T, e *env) {
				seedSeries(t, e.pool, "f@test.local", "UPDATE", "row", 30, time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC), time.Minute)
				seedSeries(t, e.pool, "f@test.local", "UPDATE", "row", 19970, time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC), time.Second)
			},
			query: func() listQuery {
				from, to := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
				return listQuery{Email: "f@test.local", DateFrom: &from, DateTo: &to}
			}(),
			check: func(it logItem) bool { return it.CreatedAt.Year() == 2026 },
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			tc.seed(t, e)
			q := tc.query
			q.Page, q.Take = 1, 20

			res, err := newService(e.pool, time.Now).list(context.Background(), q)
			if err != nil {
				t.Fatal(err)
			}
			if res.Total != 30 || res.TotalCapped || len(res.Items) != 20 {
				t.Fatalf("total %d, capped %v, items %d", res.Total, res.TotalCapped, len(res.Items))
			}
			for _, it := range res.Items {
				if !tc.check(it) {
					t.Fatalf("item %+v does not match the filter", it)
				}
			}
		})
	}
}

// A search with LIKE wildcards matches them literally, as Prisma `contains` does.
func TestListSearchTreatsWildcardsAsText(t *testing.T) {
	e := newEnv(t)
	seedLog(t, e.pool, "w@test.local", "LOGIN", "100% done", time.Now())
	seedLog(t, e.pool, "w@test.local", "LOGIN", "1000 done", time.Now())
	seedLog(t, e.pool, "w@test.local", "LOGIN", "a_b", time.Now())
	seedLog(t, e.pool, "w@test.local", "LOGIN", "axb", time.Now())
	svc := newService(e.pool, time.Now)

	pct, _ := svc.list(context.Background(), listQuery{Search: "100%", Page: 1, Take: 20})
	under, _ := svc.list(context.Background(), listQuery{Search: "a_b", Page: 1, Take: 20})
	if !slices.Equal(descriptions(pct.Items), []string{"100% done"}) || !slices.Equal(descriptions(under.Items), []string{"a_b"}) {
		t.Fatalf("percent %v, underscore %v", descriptions(pct.Items), descriptions(under.Items))
	}
}

// AC1: a row of 364 days stays and a row of 366 days is gone.
func TestPruneKeepsRowsInsideTheWindow(t *testing.T) {
	e := newEnv(t)
	now := time.Now()
	seedLog(t, e.pool, "p@test.local", "LOGIN", "inside the window", now.Add(-364*day))
	seedLog(t, e.pool, "p@test.local", "LOGIN", "outside the window", now.Add(-366*day))

	res, err := newService(e.pool, time.Now).prune(context.Background(), 365, nil)
	if err != nil || res.Deleted != 1 {
		t.Fatalf("prune = %+v, %v", res, err)
	}
	var left string
	if err := e.pool.QueryRow(context.Background(), `SELECT description FROM logging_activities WHERE email = 'p@test.local'`).Scan(&left); err != nil || left != "inside the window" {
		t.Fatalf("left = %q, %v", left, err)
	}
}

// AC2: 2,500 old rows are deleted in three batches of 1000 + 1000 + 500.
func TestPruneDeletesInBatches(t *testing.T) {
	e := newEnv(t)
	seedSeries(t, e.pool, "p@test.local", "LOGIN", "aged", 2500, time.Now().Add(-366*day), time.Second)

	res, err := newService(e.pool, time.Now).prune(context.Background(), 365, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res != (pruneResult{Deleted: 2500, Batches: 3}) {
		t.Fatalf("res = %+v", res)
	}
	if n := countRows(t, e.pool, `true`); n != 0 {
		t.Fatalf("%d rows left", n)
	}
}

// The gate answers false before the second batch: the run stops with the rows deleted so far.
func TestPruneStopsWhenTheGateRefuses(t *testing.T) {
	e := newEnv(t)
	seedSeries(t, e.pool, "g@test.local", "LOGIN", "aged", 1500, time.Now().Add(-366*day), time.Second)
	calls := 0
	gate := func(context.Context) (bool, error) {
		calls++
		return calls <= 1, nil
	}

	res, err := newService(e.pool, time.Now).prune(context.Background(), 365, gate)
	if err != nil {
		t.Fatal(err)
	}
	if res != (pruneResult{Deleted: 1000, Batches: 1, Interrupted: true}) {
		t.Fatalf("res = %+v", res)
	}
	if n := countRows(t, e.pool, `email = 'g@test.local'`); n != 500 {
		t.Fatalf("%d rows left, want 500", n)
	}
}

// A gate that fails stops the run instead of failing it.
func TestPruneStopsWhenTheGateFails(t *testing.T) {
	e := newEnv(t)
	seedSeries(t, e.pool, "g@test.local", "LOGIN", "aged", 10, time.Now().Add(-366*day), time.Second)
	gate := func(context.Context) (bool, error) { return true, errors.New("renewal failed") }

	res, err := newService(e.pool, time.Now).prune(context.Background(), 365, gate)
	if err != nil {
		t.Fatal(err)
	}
	if res != (pruneResult{Interrupted: true}) || countRows(t, e.pool, `true`) != 10 {
		t.Fatalf("res = %+v", res)
	}
}

func TestPruneDeletesNothingWhenNoRowIsOld(t *testing.T) {
	e := newEnv(t)
	seedSeries(t, e.pool, "n@test.local", "LOGIN", "recent", 3, time.Now(), time.Hour)

	res, err := newService(e.pool, time.Now).prune(context.Background(), 365, nil)
	if err != nil || res != (pruneResult{}) || countRows(t, e.pool, `true`) != 3 {
		t.Fatalf("res = %+v, %v", res, err)
	}
}
