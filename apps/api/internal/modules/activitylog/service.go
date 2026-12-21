package activitylog

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/activitylog/store"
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

func text(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

// likeEscaper makes a search text literal inside ILIKE, as Prisma `contains` does.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func contains(s string) pgtype.Text { return text(likeEscaper.Replace(s)) }

// list returns one page, newest first. The order ends with the unique id, so a page boundary never
// repeats or skips a row with an equal created_at (BR7). One extra row in the count tells a capped
// total from an exact one (BR8, BR9). An unfiltered count reads at most 10,001 rows; a `search` or
// `email` filter counts every match, so the trigram index serves it (N5). The list and the count share
// the filters, so a filter applies to both (BR12).
func (s *service) list(ctx context.Context, q listQuery) (listResult, error) {
	queries := store.New(s.pool)
	activity := store.NullLogActivities{LogActivities: store.LogActivities(q.Activity), Valid: q.Activity != ""}
	rows, err := queries.ListActivityLogs(ctx, store.ListActivityLogsParams{
		Activity: activity,
		Email:    contains(q.Email),
		Search:   contains(q.Search),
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
		items[i] = logItem{ID: r.ID, Email: r.Email, Activity: string(r.Activity), Description: r.Description, CreatedAt: r.CreatedAt.Time}
	}

	var counted int64
	if q.Search != "" || q.Email != "" {
		counted, err = queries.CountActivityLogs(ctx, store.CountActivityLogsParams{
			Activity: activity, Email: contains(q.Email), Search: contains(q.Search),
			DateFrom: timestamp(q.DateFrom), DateTo: timestamp(q.DateTo),
		})
	} else {
		counted, err = queries.CountActivityLogsCapped(ctx, store.CountActivityLogsCappedParams{
			Activity: activity, DateFrom: timestamp(q.DateFrom), DateTo: timestamp(q.DateTo), Cap: maxListWindow + 1,
		})
	}
	if err != nil {
		return listResult{}, fmt.Errorf("activitylog: count: %w", err)
	}
	return listResult{
		Items:       items,
		Total:       int(min(counted, maxListWindow)),
		TotalCapped: counted > maxListWindow,
		Page:        q.Page,
		Take:        q.Take,
	}, nil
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

// auditIdentity names who an activity log entry belongs to. In act-as, Email is the real actor and
// ActAsTarget is the account acted as (BR12).
type auditIdentity struct {
	Email       string
	ActAsTarget string
}

const systemEmail = "system@system.local"

// describeFor puts the act-as prefix first, so a long description loses its end, not the prefix (BR12).
// The column holds 255 characters.
func describeFor(id auditIdentity, description string) string {
	full := description
	if id.ActAsTarget != "" {
		full = "[act-as " + id.ActAsTarget + "] " + description
	}
	if r := []rune(full); len(r) > 255 {
		return string(r[:252]) + "..."
	}
	return full
}

// logActivity writes one entry through db, a pool or a transaction.
func logActivity(ctx context.Context, db store.DBTX, id auditIdentity, activity store.LogActivities, description string) error {
	err := store.New(db).InsertActivityLog(ctx, store.InsertActivityLogParams{
		Email: id.Email, Activity: activity, Description: describeFor(id, description),
	})
	if err != nil {
		return fmt.Errorf("activitylog: write log: %w", err)
	}
	return nil
}
