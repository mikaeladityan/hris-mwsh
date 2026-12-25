package overtime

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// The HR verification of a realization (plan T58, docs/modules/overtime/flow.md §5 rule 3). The route and the permission
// overtime:verify belong to T61. The company access list comes in the Actor (BR15).

const (
	constraintVerificationKey = "overtime_verifications_verified_by_idempotency_key_key"
	constraintVerificationRev = "overtime_verifications_realization_id_revision_no_key"
)

// VerifyInput is the body of the verification and the id of the path. Reason is empty when the caller sent none.
type VerifyInput struct {
	RealizationID    string
	VerifiedMinutes  int32
	Reason           string
	ExpectedRevision int32
	Key              string
}

// VerifyResult is the realization after the verification and the row that the key made. Replay is true when the key had
// made the row before: the handler answers 200 and the service wrote nothing (S11).
type VerifyResult struct {
	Realization  store.OvertimeRealization
	Verification store.OvertimeVerification
	Replay       bool
}

// VerifyRealization appends one verification revision. The order of the checks is part of the contract (AC26): access, the
// row lock, the replay by the key, then for a new command only: self decision, revision, the proposal bound, the reason.
func (s *Service) VerifyRealization(ctx context.Context, actor Actor, in VerifyInput) (VerifyResult, error) {
	if in.Key == "" {
		return VerifyResult{}, fieldIssue("idempotency_key", "Kunci permintaan wajib diisi")
	}
	var out VerifyResult
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		order, err := s.verifiableOrder(ctx, q, actor, in.RealizationID)
		if err != nil {
			return err
		}
		realization, err := q.LockRealization(ctx, in.RealizationID)
		if err != nil {
			return fmt.Errorf("overtime: lock realization: %w", err)
		}

		hash := verifyHash(realization.ID, in.VerifiedMinutes, in.Reason, in.ExpectedRevision)
		stored, err := q.GetVerificationByKey(ctx, store.GetVerificationByKeyParams{VerifiedByAccountID: actor.AccountID, IdempotencyKey: in.Key})
		switch {
		case err == nil:
			if stored.RealizationID != realization.ID || stored.RequestHash != hash {
				return errIdempotencyConflict()
			}
			out = VerifyResult{Realization: realization, Verification: stored, Replay: true}
			return nil
		case !errors.Is(err, pgx.ErrNoRows):
			return fmt.Errorf("overtime: read verification key: %w", err)
		}

		// Only a new command reaches the rules below (AB2, S13, AC11, AC26).
		if actor.EmployeeID != "" && order.EmployeeID == actor.EmployeeID {
			return httpx.Forbidden("Anda tidak dapat memverifikasi lembur sendiri", CodeSelfDecision)
		}
		current, err := q.CurrentRevisionNo(ctx, realization.ID)
		if err != nil {
			return fmt.Errorf("overtime: read revision: %w", err)
		}
		if current != in.ExpectedRevision {
			return errConflict(CodeStaleVersion, "Verifikasi sudah berubah. Muat ulang halaman")
		}
		if err := checkVerifiedMinutes(in.VerifiedMinutes, realization.ProposedMinutes); err != nil {
			return err
		}
		reason, err := verifyReason(in.VerifiedMinutes, realization.ProposedMinutes, in.ExpectedRevision, in.Reason)
		if err != nil {
			return err
		}

		row, err := q.InsertVerification(ctx, store.InsertVerificationParams{
			RealizationID: realization.ID, RevisionNo: current + 1, VerifiedMinutes: in.VerifiedMinutes, Reason: reason,
			VerifiedByAccountID: actor.AccountID, IdempotencyKey: in.Key, RequestHash: hash,
		})
		if err != nil {
			return mapVerificationWriteError(err)
		}
		if _, err := q.SetRealizationVerified(ctx, store.SetRealizationVerifiedParams{ID: realization.ID, Now: pgTime(s.now())}); err != nil {
			return fmt.Errorf("overtime: mark verified: %w", err)
		}
		text := fmt.Sprintf("Memverifikasi realisasi lembur revisi %d (%d menit)", row.RevisionNo, row.VerifiedMinutes)
		if err := s.activity.LogTxCompanies(ctx, tx, []string{order.CompanyID}, activity.Update, text); err != nil {
			return err
		}
		if realization, err = q.GetRealization(ctx, realization.ID); err != nil {
			return fmt.Errorf("overtime: read realization: %w", err)
		}
		out = VerifyResult{Realization: realization, Verification: row}
		return nil
	})
	return out, err
}

// verifiableOrder reads the order of a realization and applies the company access list. A missing realization and one
// outside the scope give the same 404 (S05, BR15).
func (s *Service) verifiableOrder(ctx context.Context, q *store.Queries, actor Actor, realizationID string) (store.OvertimeOrder, error) {
	notFound := httpx.NotFound("Realisasi lembur tidak ditemukan", "")
	realization, err := q.GetRealization(ctx, realizationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return store.OvertimeOrder{}, notFound
	}
	if err != nil {
		return store.OvertimeOrder{}, fmt.Errorf("overtime: read realization: %w", err)
	}
	order, err := q.GetOrder(ctx, realization.OrderID)
	if err != nil {
		return store.OvertimeOrder{}, fmt.Errorf("overtime: read order of realization: %w", err)
	}
	if !actor.Scope.Allows(order.CompanyID) {
		return store.OvertimeOrder{}, notFound
	}
	return order, nil
}

// mapVerificationWriteError maps a clash of a unique index by SQLSTATE and constraint name (E03). The row lock makes the
// revision clash unreachable, so it is a stale view as well. A key clash means that the key made a row on another target.
func mapVerificationWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation {
		switch pgErr.ConstraintName {
		case constraintVerificationKey:
			return errIdempotencyConflict()
		case constraintVerificationRev:
			return errConflict(CodeStaleVersion, "Verifikasi sudah berubah. Muat ulang halaman")
		}
	}
	return fmt.Errorf("overtime: insert verification: %w", err)
}
