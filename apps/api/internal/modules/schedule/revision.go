package schedule

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const (
	codeRevisionOpen = "REVISION_OPEN"

	resultTypeRevision   = "revision"
	resultTypeCorrection = "correction"

	revisionKindNormal     = "NORMAL"
	revisionKindCorrection = "CORRECTION"
)

// requireRosterLock answers 403 unless the actor holds schedule:roster:lock (BR18, BR25, AC38). The route chain checks
// the same key; the service keeps the rule so that no caller bypasses it.
func requireRosterLock(user auth.User) error {
	if !rbac.HasPerm(user, rbac.ScheduleRosterLock) {
		return httpx.Forbidden("Anda tidak berhak mengubah jadwal yang sudah terkunci", "")
	}
	return nil
}

// revisionActor checks the actor of a revision or a correction and loads the head of the chain. The roster id may name
// any revision of the chain.
func (s *Service) revisionActor(ctx context.Context, rosterID string) (auth.User, store.GetRosterRow, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return user, store.GetRosterRow{}, err
	}
	if err := requireRosterLock(user); err != nil {
		return user, store.GetRosterRow{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return user, store.GetRosterRow{}, err
	}
	head, err := store.New(s.pool).GetRoster(ctx, rosterID)
	if isNoRows(err) {
		return user, head, notFoundRoster()
	}
	if err != nil {
		return user, head, fmt.Errorf("read roster: %w", err)
	}
	if !scope.Allows(head.CompanyID) {
		return user, head, notFoundRoster()
	}
	return user, head, nil
}

// lockChain takes the company lock and the chain lock (lock steps 2 and 3), finds the current LOCKED revision, and
// refuses a chain that has an open revision (BR33). It answers the id of the current revision.
func lockChain(ctx context.Context, q *store.Queries, head store.GetRosterRow, checkOpen bool) (string, error) {
	if err := q.TakeCompanyEntriesLock(ctx, head.CompanyID); err != nil {
		return "", fmt.Errorf("take company lock: %w", err)
	}
	if err := q.TakeChainLock(ctx, store.TakeChainLockParams{LocationID: head.LocationID, PeriodStart: head.PeriodStart}); err != nil {
		return "", fmt.Errorf("take chain lock: %w", err)
	}
	current, err := q.CurrentRevisionOfChain(ctx, store.CurrentRevisionOfChainParams{LocationID: head.LocationID, PeriodStart: head.PeriodStart})
	if isNoRows(err) {
		return "", httpx.Conflict("Roster ini belum punya revisi terkunci yang berlaku", codeInvalidState, nil)
	}
	if err != nil {
		return "", fmt.Errorf("read current revision: %w", err)
	}
	if !checkOpen {
		return current, nil
	}
	if _, err := q.OpenRevisionOfChain(ctx, store.OpenRevisionOfChainParams{LocationID: head.LocationID, PeriodStart: head.PeriodStart}); err == nil {
		return "", httpx.Conflict("Roster ini masih punya revisi yang terbuka", codeRevisionOpen, nil)
	} else if !isNoRows(err) {
		return "", fmt.Errorf("read open revision: %w", err)
	}
	return current, nil
}

func revisionState(r store.InsertRevisionRow) contract.ResponseScheduleRosterState {
	return contract.ResponseScheduleRosterState{
		Id: r.ID, IsCurrent: r.IsCurrent, RevisionNo: int(r.RevisionNo), RowVersion: int(r.RowVersion), Status: contract.ScheduleRosterStatus(r.Status),
	}
}

// stateOf reads the state of a revision for a replay.
func (s *Service) stateOf(ctx context.Context, id string) (contract.ResponseScheduleRosterState, error) {
	row, err := store.New(s.pool).GetRoster(ctx, id)
	if err != nil {
		return contract.ResponseScheduleRosterState{}, fmt.Errorf("read revision: %w", err)
	}
	return contract.ResponseScheduleRosterState{
		Id: row.ID, IsCurrent: row.IsCurrent, RevisionNo: int(row.RevisionNo), RowVersion: int(row.RowVersion), Status: contract.ScheduleRosterStatus(row.Status),
	}, nil
}

// StartRevision copies the current LOCKED revision of the chain into a DRAFT with the next revision number (BR16). The
// current revision stays current until the new one is LOCKED. A chain with no current LOCKED revision answers 409
// INVALID_STATE; a chain with an open revision answers 409 REVISION_OPEN (AC68). A retry with the same key and body
// answers the same revision.
func (s *Service) StartRevision(ctx context.Context, rosterID string, in contract.RequestScheduleRosterRevision) (contract.ResponseScheduleRosterState, error) {
	user, head, err := s.revisionActor(ctx, rosterID)
	if err != nil {
		return contract.ResponseScheduleRosterState{}, err
	}
	req, err := newRequest(user.ID, in.IdempotencyKey, "revision.start:"+rosterID, struct{}{})
	if err != nil {
		return contract.ResponseScheduleRosterState{}, err
	}
	var out contract.ResponseScheduleRosterState
	var replay string
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if replay, err = req.begin(ctx, q, resultTypeRevision); err != nil || replay != "" {
			return err
		}
		current, err := lockChain(ctx, q, head, true)
		if err != nil {
			return err
		}
		row, err := q.InsertRevision(ctx, store.InsertRevisionParams{Kind: revisionKindNormal, AccountID: user.ID, SourceID: current})
		if db.ErrorCode(err) == pgUniqueViolation {
			return httpx.Conflict("Roster ini masih punya revisi yang terbuka", codeRevisionOpen, nil)
		}
		if err != nil {
			return fmt.Errorf("insert revision: %w", err)
		}
		if err := q.CopyRosterEntries(ctx, store.CopyRosterEntriesParams{RosterID: row.ID, SourceID: current}); err != nil {
			return fmt.Errorf("copy entries: %w", err)
		}
		if err := req.finish(ctx, q, resultTypeRevision, row.ID); err != nil {
			return fmt.Errorf("store request: %w", err)
		}
		out = revisionState(row)
		return s.activity.LogTx(ctx, tx, activity.Create, fmt.Sprintf("Roster %s periode %s: revisi %d dimulai",
			head.LocationCode, head.PeriodStart.Time.Format(time.DateOnly), row.RevisionNo))
	})
	if err != nil {
		return contract.ResponseScheduleRosterState{}, err
	}
	if replay != "" {
		return s.stateOf(ctx, replay)
	}
	return out, nil
}
