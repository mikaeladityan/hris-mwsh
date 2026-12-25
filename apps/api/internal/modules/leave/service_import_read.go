package leave

import (
	"context"
	"errors"
	"fmt"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/leave/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
)

// The two reads of the adjustment upload: the status of one run and the history of the caller (BR18).

// Status reads the platform status of a run of the caller. A run of another account, an unknown id, a run that is still
// `previewed`, and a run whose record the cleanup removed all answer 404 (BR18, AC23). The counters of an unfinished
// run are not a result.
func (a *AdjustImporter) Status(ctx context.Context, importID string) (contract.ImportRunStatus, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return contract.ImportRunStatus{}, errors.New("leave: no request user in the context of an adjustment status")
	}
	run, err := importrun.NewStore(a.pool).WithClock(a.now).GetStatus(ctx, a.pool, adjustRunScope(user.ID), importID)
	if err != nil {
		if errors.Is(err, importrun.ErrNotFound) {
			return contract.ImportRunStatus{}, importrun.EnqueueError(err)
		}
		return contract.ImportRunStatus{}, fmt.Errorf("leave: read the adjustment import status: %w", err)
	}
	status, err := importrun.ToStatus(run)
	if errors.Is(err, importrun.ErrNotFound) {
		return contract.ImportRunStatus{}, importrun.EnqueueError(err)
	}
	if err != nil {
		return contract.ImportRunStatus{}, fmt.Errorf("leave: map the adjustment import status: %w", err)
	}
	return status, nil
}

// History returns one page of the upload history of the caller, newest first. It reads the summary rows, which outlive
// the run record, so the final state stays after the cleanup job (BR18). Every role sees only its own rows.
func (a *AdjustImporter) History(ctx context.Context, page, take int) (contract.ResponseLeaveAdjustmentRunList, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return contract.ResponseLeaveAdjustmentRunList{}, errors.New("leave: no request user in the context of an adjustment history")
	}
	page, take = pageDefaults(page, take)
	if err := httpx.CheckListWindow(page, take); err != nil {
		return contract.ResponseLeaveAdjustmentRunList{}, err
	}
	offset, size := pageOffset(page, take)
	rows, err := store.New(a.pool).ListAdjustmentRuns(ctx, store.ListAdjustmentRunsParams{
		ActorAccountID: user.ID, PageOffset: offset, PageSize: size,
	})
	if err != nil {
		return contract.ResponseLeaveAdjustmentRunList{}, fmt.Errorf("leave: list the adjustment runs: %w", err)
	}
	out := contract.ResponseLeaveAdjustmentRunList{
		Items: make([]contract.LeaveAdjustmentRunRow, 0, len(rows)), Page: page, Take: take, Query: contract.QueryEcho{"page": page, "take": take},
	}
	if len(rows) == 0 {
		// A page after the last one has no row to carry the total (s29-F1).
		total, err := store.New(a.pool).CountAdjustmentRuns(ctx, user.ID)
		if err != nil {
			return contract.ResponseLeaveAdjustmentRunList{}, fmt.Errorf("leave: count the adjustment runs: %w", err)
		}
		out.Total = int(total)
	}
	for _, r := range rows {
		out.Total = int(r.Total)
		row := contract.LeaveAdjustmentRunRow{
			ActorName: runActorName(r), AppliedRows: int(r.AppliedRows), CreatedAt: jsontime.Time(r.CreatedAt.Time),
			ImportId: r.ImportID, Reason: r.Reason, SkippedRows: int(r.SkippedRows), State: contract.LeaveAdjustmentRunState(r.State),
		}
		if r.ErrorCode.Valid {
			code := r.ErrorCode.String
			row.ErrorCode = &code
		}
		out.Items = append(out.Items, row)
	}
	return out, nil
}

// runActorName is the employee name of the uploader, then the email of the account.
func runActorName(r store.ListAdjustmentRunsRow) string {
	if r.ActorEmployeeName.Valid && r.ActorEmployeeName.String != "" {
		return r.ActorEmployeeName.String
	}
	return r.ActorEmail
}
