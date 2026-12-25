package overtime

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// The holiday work decision (plan T88, docs/modules/overtime/flow.md §6 rule 5). The route and the permission
// overtime:holiday-work:validate belong to a later task. The company access list comes in the Actor (BR15).

// HolidayDecisionInput is the body of the decision and the id of the path. Note is empty when the caller sent none.
type HolidayDecisionInput struct {
	RecordID                 string
	Decision                 string
	Note                     string
	ExpectedProposalRevision int32
	Key                      string
}

// HolidayDecisionResult is the record after the decision. Replay is true when the key had decided before: the handler
// answers 200 and the service wrote nothing (S11).
type HolidayDecisionResult struct {
	Record store.OvertimeHolidayWork
	Replay bool
}

// StaleProposal is the detail of the 409 STALE_PROPOSAL: the proposal that HR must look at again (BR11).
type StaleProposal struct {
	ProposalRevision int32 `json:"proposal_revision"`
	ProposedUnits    int32 `json:"proposed_units"`
}

// DecideHolidayWork approves or refuses one PROPOSED record. The order of the checks is part of the contract (AC30): input,
// the row lock, access (the company is read under the lock), the replay by the key, then for a new command only: self decision, status, ready, revision. APPROVE
// writes the credit through the CompCreditor port in the same transaction, so a port failure rolls the decision back (BR13).
func (s *Service) DecideHolidayWork(ctx context.Context, actor Actor, in HolidayDecisionInput) (HolidayDecisionResult, error) {
	if in.Key == "" {
		return HolidayDecisionResult{}, fieldIssue("idempotency_key", "Kunci permintaan wajib diisi")
	}
	note, err := holidayDecisionNote(in.Decision, in.Note)
	if err != nil {
		return HolidayDecisionResult{}, err
	}
	var out HolidayDecisionResult
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		// The row lock comes first, then the company is read under a share lock on the employee. A move of the employee
		// that finished while this call waited for the lock is seen here (tobo-r1-s21-F1, S05, D03).
		rec, err := q.LockHolidayWorkInScope(ctx, store.LockHolidayWorkInScopeParams{
			ID: in.RecordID, ScopeAll: actor.Scope.All, CompanyIds: companyIDs(actor.Scope),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("Hari libur kerja tidak ditemukan", "")
		}
		if err != nil {
			return fmt.Errorf("overtime: lock holiday work: %w", err)
		}
		company, err := s.holidayCompany(ctx, q, actor, rec.ID)
		if err != nil {
			return err
		}

		hash := holidayDecisionHash(rec.ID, in.Decision, note, in.ExpectedProposalRevision)
		replayed, err := s.replayCommand(ctx, q, actor.AccountID, OperationHolidayWorkDecision, in.Key, hash)
		if err != nil {
			return err
		}
		if replayed {
			out = HolidayDecisionResult{Record: rec, Replay: true}
			return nil
		}

		// Only a new command reaches the rules below (AB2, AB5, AC17, AC30).
		if err := checkHolidaySelfDecision(actor, rec.EmployeeID); err != nil {
			return err
		}
		if rec.Status != holidayProposed {
			return errConflict(CodeAlreadyDecided, "Hari libur kerja ini sudah diputuskan")
		}
		ready, err := q.HolidayWorkReady(ctx, []string{rec.ID})
		if err != nil {
			return fmt.Errorf("overtime: read holiday work ready: %w", err)
		}
		if len(ready) != 1 {
			return fmt.Errorf("overtime: read holiday work ready: %d rows, want 1", len(ready))
		}
		if !ready[0].Ready {
			return errConflict(CodeRealizationPending, "Menunggu realisasi perintah lembur lain")
		}
		if rec.ProposalRevision != in.ExpectedProposalRevision {
			return httpx.Conflict("Usulan sudah berubah. Muat ulang halaman", CodeStaleProposal,
				StaleProposal{ProposalRevision: rec.ProposalRevision, ProposedUnits: rec.ProposedUnits})
		}

		status := holidayRefused
		if in.Decision == HolidayApprove {
			status = holidayApproved
		}
		rows, err := q.DecideHolidayWork(ctx, store.DecideHolidayWorkParams{
			Status: status, AccountID: actor.AccountID, Now: pgTime(s.now()), Note: pgText(note),
			ID: rec.ID, ExpectedProposalRevision: in.ExpectedProposalRevision,
		})
		if err != nil {
			return fmt.Errorf("overtime: decide holiday work: %w", err)
		}
		if rows == 0 {
			// The row lock makes this unreachable. A lost row is a stale view all the same (D12).
			return errConflict(CodeAlreadyDecided, "Hari libur kerja ini sudah diputuskan")
		}
		if status == holidayApproved && rec.ProposedUnits > 0 {
			if err := s.creditHolidayWork(ctx, tx, rec, actor.AccountID); err != nil {
				return err
			}
		}
		if _, err := q.InsertCommand(ctx, store.InsertCommandParams{
			ActorAccountID: actor.AccountID, Operation: OperationHolidayWorkDecision, IdempotencyKey: in.Key,
			RequestHash: hash, TargetID: rec.ID,
		}); err != nil {
			return mapCommandWriteError(err)
		}
		text := "Menyetujui hari libur kerja " + rec.WorkDate.Time.Format("2006-01-02")
		if status == holidayRefused {
			text = "Menolak hari libur kerja " + rec.WorkDate.Time.Format("2006-01-02")
		}
		if err := s.activity.LogTxCompanies(ctx, tx, []string{company}, activity.Update, text); err != nil {
			return err
		}
		if rec, err = q.GetHolidayWork(ctx, rec.ID); err != nil {
			return fmt.Errorf("overtime: read holiday work: %w", err)
		}
		out = HolidayDecisionResult{Record: rec}
		return nil
	})
	return out, err
}

// creditHolidayWork calls the port in the transaction of the decision. Any port error is 409 CREDIT_FAILED: the
// transaction rolls back and the record stays PROPOSED (AC16). The reference is the pair of the source and the record id,
// so leave never makes a second lot for one record (AB5). The credit has a human actor only: the HR verifier who
// approves the record. The holiday job proposes and never credits, so no job path needs an actor.
func (s *Service) creditHolidayWork(ctx context.Context, tx pgx.Tx, rec store.OvertimeHolidayWork, actorAccountID string) error {
	_, err := s.creditor.Credit(ctx, tx, timeoffports.CreditInput{
		EmployeeID: rec.EmployeeID, Units: int(rec.ProposedUnits), Source: creditSource, RecordID: rec.ID,
		ActorAccountID: actorAccountID,
	})
	if err == nil {
		return nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	return errConflict(CodeCreditFailed, "Kredit cuti pengganti gagal. Coba lagi nanti")
}

// holidayCompany returns the company of the employee of the record and applies the company access list. A missing record
// and one outside the scope give the same 404 (S05, BR15).
func (s *Service) holidayCompany(ctx context.Context, q *store.Queries, actor Actor, recordID string) (string, error) {
	notFound := httpx.NotFound("Hari libur kerja tidak ditemukan", "")
	company, err := q.HolidayWorkCompany(ctx, recordID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", notFound
	}
	if err != nil {
		return "", fmt.Errorf("overtime: read holiday work company: %w", err)
	}
	if !actor.Scope.Allows(company) {
		return "", notFound
	}
	return company, nil
}
