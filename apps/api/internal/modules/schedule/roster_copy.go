package schedule

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// CopyReport lists what a copy of the previous period skipped (AC57). The wire answer of the copy is the roster; the
// report is the extra answer that the web shows after the call.
type CopyReport struct {
	// Copied is the number of entries written.
	Copied int
	// SkippedShiftCodes are the shift codes of the previous period that the new SHIFT version lacks.
	SkippedShiftCodes []string
	// Skipped lists the cells that the wire answer shows, each with its reason.
	Skipped []contract.ScheduleSkippedEntry
	// SkippedInactive is the number of entries of employees whose state is not ACTIVE.
	SkippedInactive int
}

// copyPreviousInto copies the entries of the roster that ends the day before the period start into the roster
// (BR11). An entry moves by the day offset between the two period starts. A shift code that the version lacks and an
// employee that is not ACTIVE are skipped and counted. It needs the company lock and the chain lock.
//
// source is the period start of another week to copy from (BR56); nil means the period before. scope limits the copy to
// those employees (BR60); an empty scope copies every employee.
func copyPreviousInto(ctx context.Context, q *store.Queries, rosterID, locationID string, start, end time.Time, versionID string,
	source *time.Time, scope []string) (CopyReport, error) {
	var report CopyReport
	if scope == nil {
		scope = []string{}
	}
	var prev struct {
		ID          string
		PeriodStart pgtype.Date
	}
	var err error
	if source != nil {
		row, rerr := q.RosterOfPeriod(ctx, store.RosterOfPeriodParams{LocationID: locationID, PeriodStart: pgDate(*source)})
		prev.ID, prev.PeriodStart, err = row.ID, row.PeriodStart, rerr
	} else {
		row, rerr := q.PreviousRoster(ctx, store.PreviousRosterParams{LocationID: locationID, PeriodStart: pgDate(start)})
		prev.ID, prev.PeriodStart, err = row.ID, row.PeriodStart, rerr
	}
	if isNoRows(err) {
		return report, nil
	}
	if err != nil {
		return report, fmt.Errorf("find previous roster: %w", err)
	}
	offset := int32(start.Sub(prev.PeriodStart.Time).Hours() / hoursPerDay)
	skipped, err := q.CountCopySkipped(ctx, store.CountCopySkippedParams{
		PatternVersionID: versionID, PreviousRosterID: prev.ID, DayOffset: offset, PeriodStart: pgDate(start), PeriodEnd: pgDate(end), EmployeeIds: scope,
	})
	if err != nil {
		return report, fmt.Errorf("count skipped entries: %w", err)
	}
	report.SkippedInactive = int(skipped.Inactive)
	if skipped.MissingShift > 0 {
		rows, err := q.ListCopySkippedEntries(ctx, store.ListCopySkippedEntriesParams{
			PatternVersionID: versionID, PreviousRosterID: prev.ID, DayOffset: offset, PeriodStart: pgDate(start), PeriodEnd: pgDate(end), EmployeeIds: scope,
		})
		if err != nil {
			return report, fmt.Errorf("list skipped entries: %w", err)
		}
		seen := map[string]bool{}
		for _, r := range rows {
			report.Skipped = append(report.Skipped, contract.ScheduleSkippedEntry{
				EmployeeId: r.EmployeeID, WorkDate: openapi_types.Date{Time: r.WorkDate.Time}, Reason: contract.ScheduleSkipReasonSHIFTNOTINVERSION,
			})
			if !seen[r.Code] {
				seen[r.Code] = true
				report.SkippedShiftCodes = append(report.SkippedShiftCodes, r.Code)
			}
		}
	}
	n, err := q.CopyEntriesFromPrevious(ctx, store.CopyEntriesFromPreviousParams{
		RosterID: rosterID, PatternVersionID: versionID, PreviousRosterID: prev.ID, DayOffset: offset,
		PeriodStart: pgDate(start), PeriodEnd: pgDate(end), EmployeeIds: scope,
	})
	if err != nil {
		return report, fmt.Errorf("copy entries: %w", err)
	}
	report.Copied = int(n)
	return report, nil
}

// CopyPrevious replaces all entries of a DRAFT roster with those of the previous period (BR11, AC57). A stale
// row_version answers 409 STALE_VERSION, a roster that is not a DRAFT answers 409 INVALID_STATE. It answers the
// roster after the copy and the report of the skipped entries.
func (s *Service) CopyPrevious(ctx context.Context, id string, in contract.RequestScheduleRosterCopyPrevious) (contract.ResponseScheduleRoster, CopyReport, error) {
	var report CopyReport
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseScheduleRoster{}, report, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseScheduleRoster{}, report, err
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		head, err := q.GetRoster(ctx, id)
		if isNoRows(err) {
			return notFoundRoster()
		}
		if err != nil {
			return fmt.Errorf("read roster: %w", err)
		}
		if err := s.authorizeLocation(ctx, q, user, scope, head.CompanyID, head.LocationID); err != nil {
			return err
		}
		// Lock step 2 (company), then step 3 (chain), then the row.
		if err := q.TakeCompanyEntriesLock(ctx, head.CompanyID); err != nil {
			return fmt.Errorf("take company lock: %w", err)
		}
		if err := q.TakeChainLock(ctx, store.TakeChainLockParams{LocationID: head.LocationID, PeriodStart: head.PeriodStart}); err != nil {
			return fmt.Errorf("take chain lock: %w", err)
		}
		row, err := q.LockRoster(ctx, id)
		if err != nil {
			return fmt.Errorf("lock roster: %w", err)
		}
		if row.Status != statusDraft {
			return httpx.Conflict("Hanya roster berstatus DRAFT yang dapat disalin", codeInvalidState, nil)
		}
		scoped, err := s.checkScope(ctx, q, head, contract.RequestScheduleEntriesSave{ScopeEmployeeIds: in.ScopeEmployeeIds, ScopeVersions: in.ScopeVersions})
		if err != nil {
			return err
		}
		if scoped.on {
			// BR60: the version of each scoped employee guards the copy, not the roster row version.
			if err := scoped.verify(ctx, q, id); err != nil {
				return err
			}
		} else if int(row.RowVersion) != in.RowVersion {
			return httpx.Conflict("Roster telah berubah; muat ulang halaman", codeStaleVersion, nil)
		}
		before, err := q.ListRosterEntries(ctx, id)
		if err != nil {
			return fmt.Errorf("list saved entries: %w", err)
		}
		if scoped.on {
			before = slices.DeleteFunc(before, func(e store.ListRosterEntriesRow) bool { return !slices.Contains(scoped.ids, e.EmployeeID) })
			err = q.DeleteRosterEntriesOf(ctx, store.DeleteRosterEntriesOfParams{RosterID: id, EmployeeIds: scoped.ids})
		} else {
			err = q.DeleteRosterEntries(ctx, id)
		}
		if err != nil {
			return fmt.Errorf("clear entries: %w", err)
		}
		var source *time.Time
		if in.SourcePeriodStart != nil {
			day := dayOf(in.SourcePeriodStart.Time)
			source = &day
		}
		if report, err = copyPreviousInto(ctx, q, id, row.LocationID, row.PeriodStart.Time, row.PeriodEnd.Time, row.PatternVersionID.String, source, scoped.ids); err != nil {
			return err
		}
		// T80: the employee locks and the attendance port, for the cells that the copy changes.
		after, err := q.ListRosterEntries(ctx, id)
		if err != nil {
			return fmt.Errorf("list copied entries: %w", err)
		}
		if scoped.on {
			after = slices.DeleteFunc(after, func(e store.ListRosterEntriesRow) bool { return !slices.Contains(scoped.ids, e.EmployeeID) })
		}
		if err := s.checkRowsChange(ctx, tx, before, after); err != nil {
			return err
		}
		if _, err := q.TouchRoster(ctx, store.TouchRosterParams{ID: id, AccountID: user.ID}); err != nil {
			return fmt.Errorf("touch roster: %w", err)
		}
		return s.activity.LogTx(ctx, tx, activity.Update,
			fmt.Sprintf("Roster %s periode %s: entri disalin dari periode sebelumnya", head.LocationCode, row.PeriodStart.Time.Format(time.DateOnly)))
	})
	if err != nil {
		return contract.ResponseScheduleRoster{}, report, err
	}
	out, err := s.GetRoster(ctx, id)
	if err == nil {
		skipped := report.Skipped
		if skipped == nil {
			skipped = []contract.ScheduleSkippedEntry{}
		}
		out.Skipped = &skipped
	}
	return out, report, err
}
