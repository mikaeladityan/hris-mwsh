package schedule

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
)

const (
	codeBlockFindings     = "BLOCK_FINDINGS"
	codeWarnReasonNeeded  = "WARN_REASON_REQUIRED"
	maxReasonLength       = 500
	noticeTitle           = "Jadwal kerja dikunci"
	noticeLink            = "/me/schedule"
	statusApproved        = "APPROVED"
	invalidStateMsg       = "Status roster tidak sesuai untuk langkah ini"
	rosterActionSubmitted = "diajukan"
)

// transition is the shared frame of one state change: it checks the access, opens a transaction, takes the roster
// locks when the change reads entries, and calls step with the locked row. The step runs one atomic UPDATE that
// checks the old state (BR13), so a second concurrent call matches no row and answers 409 INVALID_STATE.
type transition struct {
	id          string
	lockEntries bool
	// anyLocation skips the own-location rule: the approver and the locker work for every location of the access list.
	anyLocation bool
	action      string
	step        func(ctx context.Context, tx pgx.Tx, q *store.Queries, user auth.User, row store.LockRosterRow, head store.GetRosterRow) error
}

func (s *Service) run(ctx context.Context, t transition) (contract.ResponseScheduleRoster, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseScheduleRoster{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseScheduleRoster{}, err
	}
	head, err := store.New(s.pool).GetRoster(ctx, t.id)
	if isNoRows(err) {
		return contract.ResponseScheduleRoster{}, notFoundRoster()
	}
	if err != nil {
		return contract.ResponseScheduleRoster{}, fmt.Errorf("read roster: %w", err)
	}
	if t.anyLocation {
		if !scope.Allows(head.CompanyID) {
			return contract.ResponseScheduleRoster{}, notFoundRoster()
		}
	} else if err := s.authorizeLocation(ctx, store.New(s.pool), user, scope, head.CompanyID, head.LocationID); err != nil {
		return contract.ResponseScheduleRoster{}, err
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if t.lockEntries {
			// Lock step 2 (company), then step 3 (chain).
			if err := q.TakeCompanyEntriesLock(ctx, head.CompanyID); err != nil {
				return fmt.Errorf("take company lock: %w", err)
			}
			if err := q.TakeChainLock(ctx, store.TakeChainLockParams{LocationID: head.LocationID, PeriodStart: head.PeriodStart}); err != nil {
				return fmt.Errorf("take chain lock: %w", err)
			}
		}
		row, err := q.LockRoster(ctx, t.id)
		if err != nil {
			return fmt.Errorf("lock roster: %w", err)
		}
		if err := t.step(ctx, tx, q, user, row, head); err != nil {
			return err
		}
		return s.activity.LogTx(ctx, tx, activity.Update, fmt.Sprintf("Roster %s periode %s %s",
			head.LocationCode, head.PeriodStart.Time.Format(time.DateOnly), t.action))
	})
	if err != nil {
		return contract.ResponseScheduleRoster{}, err
	}
	return s.GetRoster(ctx, t.id)
}

func invalidState() *httpx.AppError {
	return httpx.Conflict(invalidStateMsg, codeInvalidState, nil)
}

// expectOne maps "no row matched" to 409 INVALID_STATE.
func expectOne(n int64, err error, what string) error {
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	if n != 1 {
		return invalidState()
	}
	return nil
}

// SubmitRoster moves a DRAFT to SUBMITTED (BR13, BR15). A BLOCK finding answers 422 BLOCK_FINDINGS with the list.
// Each WARN rule that fired needs a non-blank reason, else 422 WARN_REASON_REQUIRED. The reasons are stored with the
// rule code. The findings are computed here from the stored entries; the client sends none (AB1).
func (s *Service) SubmitRoster(ctx context.Context, id string, in contract.RequestScheduleRosterSubmit) (contract.ResponseScheduleRoster, error) {
	return s.run(ctx, transition{id: id, lockEntries: true, action: rosterActionSubmitted,
		step: func(ctx context.Context, tx pgx.Tx, q *store.Queries, user auth.User, row store.LockRosterRow, head store.GetRosterRow) error {
			if row.Status != statusDraft {
				return invalidState()
			}
			if int(row.RowVersion) != in.RowVersion {
				return httpx.Conflict("Roster telah berubah; muat ulang halaman", codeStaleVersion, nil)
			}
			findings, err := s.findingsOf(ctx, tx, head)
			if err != nil {
				return err
			}
			var blocks []contract.ScheduleFinding
			fired := map[contract.ScheduleRuleCode]bool{}
			for _, f := range findings {
				if f.Severity == contract.BLOCK {
					blocks = append(blocks, f)
				} else {
					fired[f.RuleCode] = true
				}
			}
			if len(blocks) > 0 {
				return unprocessable("Roster memuat temuan yang menolak pengajuan", codeBlockFindings, blocks)
			}
			reasons := map[contract.ScheduleRuleCode]string{}
			for _, r := range in.WarnReasons {
				reasons[r.RuleCode] = strings.TrimSpace(r.Reason)
			}
			var missing []issue
			for rule := range fired {
				if reason := reasons[rule]; reason == "" || len(reason) > maxReasonLength {
					missing = append(missing, issue{Field: string(rule), Message: "Alasan untuk peringatan ini wajib diisi (1 sampai 500 karakter)"})
				}
			}
			if len(missing) > 0 {
				return unprocessable("Setiap peringatan yang muncul perlu alasan", codeWarnReasonNeeded, missing)
			}
			if err := q.DeleteWarnReasons(ctx, id); err != nil {
				return fmt.Errorf("clear warn reasons: %w", err)
			}
			for rule := range fired {
				if err := q.InsertWarnReason(ctx, store.InsertWarnReasonParams{
					RosterID: id, RuleCode: store.ScheduleRuleCode(rule), Reason: reasons[rule], AccountID: user.ID,
				}); err != nil {
					return fmt.Errorf("insert warn reason: %w", err)
				}
			}
			n, err := q.SubmitRoster(ctx, store.SubmitRosterParams{ID: id, AccountID: user.ID, RowVersion: int32(in.RowVersion)}) //nolint:gosec // the spec bounds the row version
			return expectOne(n, err, "submit roster")
		}})
}

// ReturnRoster moves a SUBMITTED roster back to DRAFT with a reason (BR13).
func (s *Service) ReturnRoster(ctx context.Context, id string, in contract.RequestScheduleRosterReturn) (contract.ResponseScheduleRoster, error) {
	reason := strings.TrimSpace(in.Reason)
	if reason == "" || len(reason) > maxReasonLength {
		return contract.ResponseScheduleRoster{}, invalid("reason", "Alasan harus 1 sampai 500 karakter")
	}
	return s.run(ctx, transition{id: id, anyLocation: true, action: "dikembalikan ke draft",
		step: func(ctx context.Context, _ pgx.Tx, q *store.Queries, user auth.User, _ store.LockRosterRow, _ store.GetRosterRow) error {
			n, err := q.ReturnRoster(ctx, store.ReturnRosterParams{ID: id, AccountID: user.ID, Reason: reason})
			return expectOne(n, err, "return roster")
		}})
}

// ApproveRoster moves a SUBMITTED roster to APPROVED (BR13, BR17). The submitter may approve. Two approvers in
// parallel: one UPDATE matches, the other gets 409.
func (s *Service) ApproveRoster(ctx context.Context, id string) (contract.ResponseScheduleRoster, error) {
	return s.run(ctx, transition{id: id, anyLocation: true, action: "disetujui",
		step: func(ctx context.Context, _ pgx.Tx, q *store.Queries, user auth.User, _ store.LockRosterRow, _ store.GetRosterRow) error {
			n, err := q.ApproveRoster(ctx, store.ApproveRosterParams{ID: id, AccountID: user.ID})
			return expectOne(n, err, "approve roster")
		}})
}

// LockRoster moves an APPROVED roster to LOCKED and current (BR13, BR33). It flips the old current revision of the
// chain in the same transaction, then writes one notice per affected employee (BR23). A second call gets 409 and
// sends nothing.
func (s *Service) LockRoster(ctx context.Context, id string) (contract.ResponseScheduleRoster, error) {
	return s.run(ctx, transition{id: id, lockEntries: true, anyLocation: true, action: "dikunci",
		step: func(ctx context.Context, tx pgx.Tx, q *store.Queries, user auth.User, row store.LockRosterRow, head store.GetRosterRow) error {
			if row.Status != statusApproved {
				return invalidState()
			}
			previous, err := q.CurrentRevisionOfChain(ctx, store.CurrentRevisionOfChainParams{LocationID: head.LocationID, PeriodStart: head.PeriodStart})
			if err != nil && !isNoRows(err) {
				return fmt.Errorf("read current revision: %w", err)
			}
			if err := q.ClearCurrentOfChain(ctx, store.ClearCurrentOfChainParams{LocationID: head.LocationID, PeriodStart: head.PeriodStart}); err != nil {
				return fmt.Errorf("clear current revision: %w", err)
			}
			n, err := q.LockRosterRevision(ctx, store.LockRosterRevisionParams{ID: id, AccountID: user.ID})
			if err := expectOne(n, err, "lock roster"); err != nil {
				return err
			}
			if previous != "" {
				// T80, BR34: a revision changes the planned work of its cells. Lock the employees of the changed
				// cells and ask the attendance port once; a refusal rolls the whole lock back.
				if err := s.checkRevisionChange(ctx, tx, q, previous, id); err != nil {
					return err
				}
			}
			return s.notifyLocked(ctx, tx, q, id, previous, "")
		}})
}

// checkRevisionChange compares the entries of the previous current revision with the entries of the revision that locks
// and runs the employee locks and the attendance port for the changed cells (AC70, T80).
func (s *Service) checkRevisionChange(ctx context.Context, tx pgx.Tx, q *store.Queries, previousID, rosterID string) error {
	before, err := q.ListRosterEntries(ctx, previousID)
	if err != nil {
		return fmt.Errorf("list previous entries: %w", err)
	}
	after, err := q.ListRosterEntries(ctx, rosterID)
	if err != nil {
		return fmt.Errorf("list revision entries: %w", err)
	}
	return s.checkRowsChange(ctx, tx, before, after)
}

// notifyLocked writes one notification for each employee whose planned work changed with this lock (BR23). The notice
// table makes a re-run send none. A body overrides the default text (the correction names its date).
func (s *Service) notifyLocked(ctx context.Context, tx pgx.Tx, q *store.Queries, rosterID, previousID, body string) error {
	if body == "" {
		body = "Jadwal kerja Anda pada roster yang baru dikunci berubah atau baru ditetapkan. Buka jadwal untuk melihat."
	}
	employees, err := q.InsertRosterNotices(ctx, store.InsertRosterNoticesParams{RosterID: rosterID, PreviousID: previousID})
	if err != nil {
		return fmt.Errorf("insert notices: %w", err)
	}
	if len(employees) == 0 {
		return nil
	}
	rows, err := q.ListEmployeeAccounts(ctx, employees)
	if err != nil {
		return fmt.Errorf("list employee accounts: %w", err)
	}
	accounts := make([]string, 0, len(rows))
	for _, r := range rows {
		accounts = append(accounts, r.String)
	}
	return notify.Insert(ctx, tx, accounts, noticeTitle, body, noticeLink)
}
