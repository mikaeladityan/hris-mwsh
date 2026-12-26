package permohonan

// The two kinds of queueSource (plan T48): the requests of this module, and an adapter for a source that another
// module registered in platform/approvalinbox.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approvalinbox"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Values of the filter parameter "tie" of the inbox queries.
const (
	tieAll     = "ALL"
	tieNone    = "NONE"
	tieAfterID = "AFTER_ID"
)

// inboxFilter holds the filters of the tab "team". The tab "waiting" has no filter row (ui.md, DS-F02), so it uses none.
type inboxFilter struct {
	Status     store.NullPermohonanStatus
	Kind       store.NullPermohonanKind
	EmployeeID pgtype.Text
	From, To   pgtype.Date
}

// permohonanQueue lists the requests of this module for one caller and one tab. It implements queueSource.
type permohonanQueue struct {
	q      *store.Queries
	tab    string
	scope  rbac.Scope
	filter inboxFilter

	// The tab "waiting".
	accountID, employeeID string
	holdsApprove          bool
	stepKeys              []string
	// The tab "team": the employees of the subordinate tree and their depth (1 is a direct report).
	depth map[string]int
}

func (p *permohonanQueue) Name() string { return sourcePermohonan }
func (p *permohonanQueue) Own() bool    { return true }

func (p *permohonanQueue) List(ctx context.Context, after *approvalinbox.Position, limit int) ([]queueRow, error) {
	at, tie, afterID := p.cursor(after)
	if p.tab == tabTeam {
		rows, err := p.q.ListInboxTeam(ctx, store.ListInboxTeamParams{
			EmployeeIds: p.teamIDs(), AllCompanies: p.scope.All, CompanyIds: nonNil(p.scope.IDs),
			Status: p.filter.Status, Kind: p.filter.Kind, FilterEmployeeID: p.filter.EmployeeID,
			FromDate: p.filter.From, ToDate: p.filter.To,
			AfterTime: at, Tie: tie, AfterID: afterID, RowLimit: int32(limit), //nolint:gosec // limit is at most 1,001
		})
		if err != nil {
			return nil, fmt.Errorf("permohonan: list team inbox: %w", err)
		}
		out := make([]queueRow, len(rows))
		for i, r := range rows {
			level := "INDIRECT"
			if p.depth[r.EmployeeID] == 1 {
				level = "DIRECT"
			}
			out[i] = p.row(r.ID, r.Reference, r.EmployeeID, r.EmployeeName, r.Kind, r.Status, r.SubmittedAt, r.DueAt, r.TypeName, r.StartDate, r.EndDate)
			out[i].Level = &level
		}
		return out, nil
	}
	rows, err := p.q.ListInboxWaiting(ctx, store.ListInboxWaitingParams{
		AllCompanies: p.scope.All, CompanyIds: nonNil(p.scope.IDs), HoldsApprove: p.holdsApprove,
		CallerEmployee: p.employeeID, StepKeys: nonNil(p.stepKeys), CallerAccount: p.accountID,
		AfterTime: at, Tie: tie, AfterID: afterID, RowLimit: int32(limit), //nolint:gosec // limit is at most 1,001
	})
	if err != nil {
		return nil, fmt.Errorf("permohonan: list waiting inbox: %w", err)
	}
	out := make([]queueRow, len(rows))
	for i, r := range rows {
		out[i] = p.row(r.ID, r.Reference, r.EmployeeID, r.EmployeeName, r.Kind, r.Status, r.SubmittedAt, r.DueAt, r.TypeName, r.StartDate, r.EndDate)
	}
	return out, nil
}

func (p *permohonanQueue) Count(ctx context.Context) (int, error) {
	if p.tab == tabTeam {
		n, err := p.q.CountInboxTeam(ctx, store.CountInboxTeamParams{
			EmployeeIds: p.teamIDs(), AllCompanies: p.scope.All, CompanyIds: nonNil(p.scope.IDs),
			Status: p.filter.Status, Kind: p.filter.Kind, FilterEmployeeID: p.filter.EmployeeID,
			FromDate: p.filter.From, ToDate: p.filter.To,
		})
		return int(n), wrapCount(err)
	}
	n, err := p.q.CountInboxWaiting(ctx, store.CountInboxWaitingParams{
		AllCompanies: p.scope.All, CompanyIds: nonNil(p.scope.IDs), HoldsApprove: p.holdsApprove,
		CallerEmployee: p.employeeID, StepKeys: nonNil(p.stepKeys), CallerAccount: p.accountID,
	})
	return int(n), wrapCount(err)
}

func wrapCount(err error) error {
	if err != nil {
		return fmt.Errorf("permohonan: count inbox: %w", err)
	}
	return nil
}

// cursor turns a position of the total order into the three parameters of the SQL. Rows of the same instant compare by
// source name first: this source sorts before, after, or equal to the source of the position.
func (p *permohonanQueue) cursor(after *approvalinbox.Position) (pgtype.Timestamptz, string, string) {
	if after == nil {
		return pgtype.Timestamptz{}, tieNone, ""
	}
	at := pgtype.Timestamptz{Time: after.SubmittedAt, Valid: true}
	switch {
	case sourcePermohonan > after.Source:
		return at, tieAll, ""
	case sourcePermohonan == after.Source:
		return at, tieAfterID, after.ID
	default:
		return at, tieNone, ""
	}
}

func (p *permohonanQueue) teamIDs() []string {
	ids := make([]string, 0, len(p.depth))
	for id := range p.depth {
		ids = append(ids, id)
	}
	return ids
}

func (p *permohonanQueue) row(id, reference, employeeID, employeeName string, kind store.PermohonanKind, status store.PermohonanStatus,
	submitted, due pgtype.Timestamptz, typeName string, start, end pgtype.Date) queueRow {
	st := string(status)
	r := queueRow{
		Source: sourcePermohonan,
		Item: approvalinbox.Item{
			Kind: string(kind), ID: id, Reference: reference, EmployeeID: employeeID,
			Title: typeName, SubmittedAt: submitted.Time,
		},
		EmployeeName: employeeName, Status: &st,
	}
	if typeName != "" {
		r.TypeName = &typeName
	}
	if due.Valid {
		t := due.Time
		r.Item.DueAt = &t
	}
	r.StartDate, r.EndDate = dateOrNil(start), dateOrNil(end)
	return r
}

func dateOrNil(d pgtype.Date) *time.Time {
	if !d.Valid {
		return nil
	}
	t := d.Time
	return &t
}

// nonNil gives sqlc an empty array, never NULL, for ANY (...).
func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// registrySource adapts a source of platform/approvalinbox. A failure of it makes the page partial.
type registrySource struct {
	src    approvalinbox.Source
	d      dbtx
	caller approvalinbox.Caller
}

func (r registrySource) Name() string { return r.src.Kind() }
func (r registrySource) Own() bool    { return false }

func (r registrySource) List(ctx context.Context, after *approvalinbox.Position, limit int) ([]queueRow, error) {
	items, err := r.src.ListWaiting(ctx, r.d, r.caller, after, limit)
	if err != nil {
		return nil, err
	}
	out := make([]queueRow, len(items))
	for i, it := range items {
		// EmployeeName stays empty here: ListInbox fills it for the whole page with one read (fillNames).
		out[i] = queueRow{Source: r.src.Kind(), Item: it}
		if it.Title != "" {
			title := it.Title
			out[i].TypeName = &title
		}
	}
	return out, nil
}

func (r registrySource) Count(ctx context.Context) (int, error) {
	return r.src.CountWaiting(ctx, r.d, r.caller)
}

// sourceKeys names the keys that open a registered source. A caller without one of them is not asked, so a failure
// of that source never makes the page of this caller partial. A kind that is not here is asked for every caller.
var sourceKeys = map[string][]string{
	kindOvertimeOrder: {rbac.OvertimeOrderApprove, rbac.OvertimeHrStepApprove},
}

// sourceLabels are the source names of the response (the second key of the total order has its own form).
var sourceLabels = map[string]string{
	sourcePermohonan:  "permohonan",
	kindOvertimeOrder: "overtime",
}

const kindOvertimeOrder = "OVERTIME_ORDER"
