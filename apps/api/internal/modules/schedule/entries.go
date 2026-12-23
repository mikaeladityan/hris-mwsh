package schedule

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

const (
	codeDuplicateEntry   = "DUPLICATE_ENTRY"
	codeDoubleAssignment = "DOUBLE_ASSIGNMENT"
	codeAttendanceExists = "ATTENDANCE_EXISTS"
	codeEmployeeCompany  = "EMPLOYEE_COMPANY"
	resultTypeEntries    = "entries"
)

// WithAttendance replaces the default attendance port, which answers "none" (BR34, plan N6). internal/app wires the
// real port when the attendance module exists.
func (s *Service) WithAttendance(p plannedwork.AttendancePort) *Service {
	s.attendance = p
	return s
}

// cell is one employee on one date.
type cell struct {
	employee string
	day      time.Time
}

// SaveEntries replaces all entries of a DRAFT roster (BR12, BR32, BR34). It takes the idempotency lock, the company
// lock, and the chain lock in that order, checks the body, calls the attendance port once for the changed cells, and
// writes the whole body in one batch. A WARN or BLOCK finding never refuses the save (BR15, AC73); the answer carries
// them. A retry with the same key and body answers the current row version with no write (AC64).
func (s *Service) SaveEntries(ctx context.Context, rosterID string, in contract.RequestScheduleEntriesSave) (contract.ResponseScheduleEntriesSaved, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseScheduleEntriesSaved{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseScheduleEntriesSaved{}, err
	}
	head, err := store.New(s.pool).GetRoster(ctx, rosterID)
	if isNoRows(err) {
		return contract.ResponseScheduleEntriesSaved{}, notFoundRoster()
	}
	if err != nil {
		return contract.ResponseScheduleEntriesSaved{}, fmt.Errorf("read roster: %w", err)
	}
	if err := s.authorizeLocation(ctx, store.New(s.pool), user, scope, head.CompanyID, head.LocationID); err != nil {
		return contract.ResponseScheduleEntriesSaved{}, err
	}
	scoped, err := s.checkScope(ctx, store.New(s.pool), head, in)
	if err != nil {
		return contract.ResponseScheduleEntriesSaved{}, err
	}
	req, err := newRequest(user.ID, in.IdempotencyKey, "entries.save:"+rosterID, struct {
		RowVersion int
		Entries    []contract.ScheduleEntryInput
		Scope      []string
		Versions   map[string]string
	}{in.RowVersion, in.Entries, scoped.ids, scoped.sent})
	if err != nil {
		return contract.ResponseScheduleEntriesSaved{}, err
	}

	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		replay, err := req.begin(ctx, q, resultTypeEntries)
		if err != nil || replay != "" {
			return err
		}
		// Lock step 2: the company lock; step 3: the chain lock; then the row.
		if err := q.TakeCompanyEntriesLock(ctx, head.CompanyID); err != nil {
			return fmt.Errorf("take company lock: %w", err)
		}
		if err := q.TakeChainLock(ctx, store.TakeChainLockParams{LocationID: head.LocationID, PeriodStart: head.PeriodStart}); err != nil {
			return fmt.Errorf("take chain lock: %w", err)
		}
		row, err := q.LockRoster(ctx, rosterID)
		if err != nil {
			return fmt.Errorf("lock roster: %w", err)
		}
		if row.Status != statusDraft {
			return httpx.Conflict("Hanya roster berstatus DRAFT yang dapat diisi", codeInvalidState, nil)
		}
		if scoped.on {
			// BR60: the version of each scoped employee guards the save, not the roster row version.
			if err := scoped.verify(ctx, q, rosterID); err != nil {
				return err
			}
		} else if int(row.RowVersion) != in.RowVersion {
			return httpx.Conflict("Roster telah berubah; muat ulang halaman", codeStaleVersion, nil)
		}
		args, err := s.checkEntries(ctx, q, tx, row, head.CompanyID, in.Entries, scoped.ids)
		if err != nil {
			return err
		}
		if scoped.on {
			err = q.DeleteRosterEntriesOf(ctx, store.DeleteRosterEntriesOfParams{RosterID: rosterID, EmployeeIds: scoped.ids})
		} else {
			err = q.DeleteRosterEntries(ctx, rosterID)
		}
		if err != nil {
			return fmt.Errorf("clear entries: %w", err)
		}
		args.RosterID, args.PatternVersionID = rosterID, row.PatternVersionID.String
		if len(args.EmployeeIds) > 0 {
			if err := q.InsertRosterEntries(ctx, args); err != nil {
				return fmt.Errorf("insert entries: %w", err)
			}
		}
		if _, err := q.TouchRoster(ctx, store.TouchRosterParams{ID: rosterID, AccountID: user.ID}); err != nil {
			return fmt.Errorf("touch roster: %w", err)
		}
		if err := req.finish(ctx, q, resultTypeEntries, rosterID); err != nil {
			return fmt.Errorf("store request: %w", err)
		}
		return s.activity.LogTx(ctx, tx, activity.Update,
			fmt.Sprintf("Roster %s periode %s: %d entri disimpan", head.LocationCode, row.PeriodStart.Time.Format(time.DateOnly), len(in.Entries)))
	})
	if err != nil {
		return contract.ResponseScheduleEntriesSaved{}, err
	}
	current, err := store.New(s.pool).GetRoster(ctx, rosterID)
	if err != nil {
		return contract.ResponseScheduleEntriesSaved{}, fmt.Errorf("read roster: %w", err)
	}
	findings, err := s.findingsOf(ctx, s.pool, current)
	if err != nil {
		return contract.ResponseScheduleEntriesSaved{}, err
	}
	return contract.ResponseScheduleEntriesSaved{RowVersion: int(current.RowVersion), Findings: findings}, nil
}
