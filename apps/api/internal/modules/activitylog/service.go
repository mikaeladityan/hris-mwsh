package activitylog

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/activitylog/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// pruneBatch is the number of rows per delete batch (D11), the size the neighbor cleanup jobs use.
const pruneBatch = 1_000

type service struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

func newService(pool *pgxpool.Pool, now func() time.Time) *service {
	return &service{pool: pool, now: now}
}

func timestamp(t *time.Time) pgtype.Timestamp {
	if t == nil {
		return pgtype.Timestamp{}
	}
	return pgtype.Timestamp{Time: t.UTC(), Valid: true}
}

// listFor returns the page that a reader may see. scope is the company scope of the reader (BR-L2, BR-L3). The all
// scope keeps the query of before; any other scope reads the scoped queries, so an untagged row and a row of
// another company never show, and no count reads one (BR-L4). A scope with no company returns an empty page
// without a query.
func (s *service) listFor(ctx context.Context, q listQuery, scope rbac.Scope) (listResult, error) {
	if scope.All {
		return s.list(ctx, q)
	}
	return s.listScoped(ctx, q, scope.IDs)
}

// list returns one page for the all-companies reader, newest first. The order ends with the unique id, so a page
// boundary never repeats or skips a row with an equal created_at (BR7). One extra row in the count tells a capped
// total from an exact one (BR8, BR9). An unfiltered count reads at most 10,001 rows; a `search` or
// `email` filter counts every match, so the trigram index serves it (N5). The list and the count share
// the filters, so a filter applies to both (BR12).
func (s *service) list(ctx context.Context, q listQuery) (listResult, error) {
	queries := store.New(s.pool)
	activity := store.NullLogActivities{LogActivities: store.LogActivities(q.Activity), Valid: q.Activity != ""}
	rows, err := queries.ListActivityLogs(ctx, store.ListActivityLogsParams{
		Activity: activity,
		Email:    db.SubstringSearchText(q.Email),
		Search:   db.SubstringSearchText(q.Search),
		DateFrom: timestamp(q.DateFrom),
		DateTo:   timestamp(q.DateTo),
		Skip:     int32((q.Page - 1) * q.Take), //nolint:gosec // page × take is at most 10,000 (list window)
		Take:     int32(q.Take),                //nolint:gosec // take is at most 500
	})
	if err != nil {
		return listResult{}, fmt.Errorf("activitylog: list: %w", err)
	}
	items := make([]logItem, len(rows))
	for i, r := range rows {
		items[i] = logItem{
			ID: r.ID, Email: r.Email, Activity: string(r.Activity), Description: r.Description,
			CreatedAt: r.CreatedAt.Time, CompanyCode: companyCode(r.CompanyCode),
		}
	}

	var counted int64
	if q.Search != "" || q.Email != "" {
		counted, err = queries.CountActivityLogs(ctx, store.CountActivityLogsParams{
			Activity: activity, Email: db.SubstringSearchText(q.Email), Search: db.SubstringSearchText(q.Search),
			DateFrom: timestamp(q.DateFrom), DateTo: timestamp(q.DateTo),
		})
	} else {
		counted, err = queries.CountActivityLogsCapped(ctx, store.CountActivityLogsCappedParams{
			Activity: activity, DateFrom: timestamp(q.DateFrom), DateTo: timestamp(q.DateTo), Cap: httpx.MaxListWindow + 1,
		})
	}
	if err != nil {
		return listResult{}, fmt.Errorf("activitylog: count: %w", err)
	}
	return pageOf(q, items, counted), nil
}

// listScoped is the read of a reader without the all-companies scope. The row window of each company branch is
// skip + take, which the list window keeps at 10,000 or less.
func (s *service) listScoped(ctx context.Context, q listQuery, companyIDs []string) (listResult, error) {
	if len(companyIDs) == 0 {
		return pageOf(q, []logItem{}, 0), nil
	}
	activity := store.NullLogActivities{LogActivities: store.LogActivities(q.Activity), Valid: q.Activity != ""}
	skip := int32((q.Page - 1) * q.Take) //nolint:gosec // page × take is at most 10,000 (list window)
	take := int32(q.Take)                //nolint:gosec // take is at most 500

	// One statement per company in one batch, in one read transaction with a custom plan (data.md, decision
	// D02-A). The number of statements is the size of the scope, never the number of rows (D03).
	params := make([]store.ListActivityLogsScopedBranchParams, len(companyIDs))
	for i, id := range companyIDs {
		params[i] = store.ListActivityLogsScopedBranchParams{
			CompanyID: id,
			Activity:  activity,
			Email:     db.SubstringSearchText(q.Email),
			Search:    db.SubstringSearchText(q.Search),
			DateFrom:  timestamp(q.DateFrom),
			DateTo:    timestamp(q.DateTo),
			RowWindow: skip + take,
		}
	}
	var (
		pageRows []store.ListActivityLogsByIDsRow
		counted  int64
	)
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL plan_cache_mode = force_custom_plan"); err != nil {
			return fmt.Errorf("plan cache mode: %w", err)
		}
		queries := store.New(tx)
		windows := make([][]store.ListActivityLogsScopedBranchRow, len(params))
		var batchErr error
		queries.ListActivityLogsScopedBranch(ctx, params).Query(func(i int, rows []store.ListActivityLogsScopedBranchRow, err error) {
			if err != nil && batchErr == nil {
				batchErr = err
			}
			windows[i] = rows
		})
		if batchErr != nil {
			return fmt.Errorf("list scoped: %w", batchErr)
		}
		// The branches hold keys only. The page rows come in one more read, by the ids of the merged page.
		merged := mergeWindows(windows, int(skip), int(take))
		ids := make([]int32, len(merged))
		for i, m := range merged {
			ids[i] = m.ID
		}
		var err error
		if len(ids) > 0 {
			if pageRows, err = queries.ListActivityLogsByIDs(ctx, ids); err != nil {
				return fmt.Errorf("page rows: %w", err)
			}
		}
		order := make(map[int32]int, len(ids))
		for i, id := range ids {
			order[id] = i
		}
		slices.SortFunc(pageRows, func(a, b store.ListActivityLogsByIDsRow) int { return cmp.Compare(order[a.ID], order[b.ID]) })
		if q.Search != "" || q.Email != "" {
			counted, err = queries.CountActivityLogsScoped(ctx, store.CountActivityLogsScopedParams{
				CompanyIds: companyIDs, Activity: activity,
				Email: db.SubstringSearchText(q.Email), Search: db.SubstringSearchText(q.Search),
				DateFrom: timestamp(q.DateFrom), DateTo: timestamp(q.DateTo),
			})
		} else {
			counted, err = queries.CountActivityLogsCappedScoped(ctx, store.CountActivityLogsCappedScopedParams{
				CompanyIds: companyIDs, Activity: activity,
				DateFrom: timestamp(q.DateFrom), DateTo: timestamp(q.DateTo), Cap: httpx.MaxListWindow + 1,
			})
		}
		if err != nil {
			return fmt.Errorf("count scoped: %w", err)
		}
		return nil
	})
	if err != nil {
		return listResult{}, fmt.Errorf("activitylog: %w", err)
	}

	items := make([]logItem, len(pageRows))
	for i, r := range pageRows {
		items[i] = logItem{
			ID: r.ID, Email: r.Email, Activity: string(r.Activity), Description: r.Description,
			CreatedAt: r.CreatedAt.Time, CompanyCode: companyCode(r.CompanyCode),
		}
	}
	return pageOf(q, items, counted), nil
}

// mergeWindows merges the newest-first windows of the company statements into one list in the total order
// (created_at DESC, id DESC), then cuts `skip` rows and keeps `take`. Each window holds at most skip + take rows, so
// the first skip + take rows of the merge are the first rows of the union (a row beyond the window of its company
// has at least skip + take newer rows in that company). The unique id ends the order, so a page boundary never
// repeats or skips a row with an equal created_at.
func mergeWindows(windows [][]store.ListActivityLogsScopedBranchRow, skip, take int) []store.ListActivityLogsScopedBranchRow {
	var all []store.ListActivityLogsScopedBranchRow
	for _, w := range windows {
		all = append(all, w...)
	}
	slices.SortFunc(all, func(a, b store.ListActivityLogsScopedBranchRow) int {
		if c := b.CreatedAt.Time.Compare(a.CreatedAt.Time); c != 0 {
			return c
		}
		return cmp.Compare(b.ID, a.ID)
	})
	if skip >= len(all) {
		return []store.ListActivityLogsScopedBranchRow{}
	}
	return all[skip:min(skip+take, len(all))]
}

// pageOf builds the page: `total` is the count, capped at the list window; `total_capped` says that it was cut.
func pageOf(q listQuery, items []logItem, counted int64) listResult {
	return listResult{
		Items:       items,
		Total:       int(min(counted, httpx.MaxListWindow)),
		TotalCapped: counted > httpx.MaxListWindow,
		Page:        q.Page,
		Take:        q.Take,
	}
}

// companyCode is the code of the company of a row, or nil for an untagged row or a company that no longer exists.
func companyCode(code pgtype.Text) *string {
	if !code.Valid {
		return nil
	}
	return &code.String
}

// lockGate is the ownership gate of a run, asked before every batch. A false answer or an error
// stops the run (N1): a failed check no longer proves that the run may delete.
type lockGate func(ctx context.Context) (bool, error)

type pruneResult struct {
	Deleted int
	Batches int
	// Interrupted is true when the gate refused before a batch, so older rows remain.
	Interrupted bool
}

// prune deletes the rows older than `days` in batches of pruneBatch (D11). The cutoff is computed once
// per run, so a row written during the run stays. Each delete repeats the cutoff guard, so a stale
// run can never delete a row inside the window.
func (s *service) prune(ctx context.Context, days int, keep lockGate) (pruneResult, error) {
	queries := store.New(s.pool)
	cutoff := s.now().Add(-time.Duration(days) * 24 * time.Hour)
	var res pruneResult
	for {
		if keep != nil {
			if ok, err := keep(ctx); err != nil || !ok {
				res.Interrupted = true
				return res, nil
			}
		}
		n, err := queries.DeleteOldActivityLogBatch(ctx, store.DeleteOldActivityLogBatchParams{
			Cutoff: timestamp(&cutoff), Batch: pruneBatch,
		})
		if err != nil {
			return res, fmt.Errorf("activitylog: prune batch: %w", err)
		}
		if n == 0 {
			return res, nil
		}
		res.Deleted += int(n)
		res.Batches++
		if n < pruneBatch {
			return res, nil
		}
	}
}
