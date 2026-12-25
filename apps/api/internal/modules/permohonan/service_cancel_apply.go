package permohonan

// The effect of an approved CANCELLATION (plan T47; flow.md → Cancellation; BR17, AC28). It runs once, in the
// transaction of the last approval, after the header lock of the cancellation (taken by the decision). Lock order:
// the cancellation header, then the target header (LockApprovedTarget), then the chosen claims ordered by id.
//
// The whole choice must pass: one claim that is released or not after today gives 409 and the transaction rolls back,
// so the balance, the claims, and the step stay as they were. When all pass, the claims are released in one statement.
// Then leave runs Reverse for a type that deducts a balance (the CancellationID is the id of the cancellation request,
// so a second cancellation of the same source is a new operation, S11), or schedule removes the day exception. A type
// that deducts nothing makes no ledger call (AC27).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

func (a kindApplier) applyCancellation(ctx context.Context, tx dbtx, header store.PermohonanRequest, actorAccountID string) error {
	if a.Today == nil || !header.CancelsRequestID.Valid {
		return errors.New("permohonan: no cancellation applier is wired for an approval")
	}
	q := store.New(tx)
	target, err := q.LockApprovedTarget(ctx, header.CancelsRequestID.String)
	if errors.Is(err, pgx.ErrNoRows) {
		return domainError(CodeConflict, "Pengajuan yang dibatalkan sudah tidak berstatus disetujui")
	}
	if err != nil {
		return fmt.Errorf("permohonan: lock target: %w", err)
	}
	claims, err := q.LockCancellationClaims(ctx, header.ID)
	if err != nil {
		return fmt.Errorf("permohonan: lock claims: %w", err)
	}
	named, err := q.ListCancellationDays(ctx, header.ID)
	if err != nil {
		return fmt.Errorf("permohonan: list cancellation days: %w", err)
	}
	if len(claims) != len(named) {
		// The composite FKs keep each named claim in the target. A count that differs is a broken invariant: fail closed.
		return domainError(CodeConflict, "Tanggal pembatalan tidak lengkap")
	}
	today, err := a.Today(ctx, tx, target.EmployeeID)
	if err != nil {
		return err
	}
	if err := ensureClaimsActive(claims, today); err != nil {
		return err
	}

	ids := make([]string, len(claims))
	dates := make([]time.Time, len(claims))
	for i, c := range claims {
		ids[i], dates[i] = c.ID, dateOnly(c.WorkDate.Time)
	}
	released, err := q.ReleaseDayClaimsByID(ctx, ids)
	if err != nil {
		return fmt.Errorf("permohonan: release claims: %w", err)
	}
	if len(released) != len(ids) {
		return domainError(CodeConflict, "Ada tanggal yang sudah dilepas")
	}
	return a.undoEffect(ctx, tx, header, target, dates, actorAccountID)
}

// undoEffect gives the effect of the target back for the released days.
func (a kindApplier) undoEffect(ctx context.Context, tx dbtx, header, target store.PermohonanRequest, dates []time.Time, actorAccountID string) error {
	switch target.Kind {
	case store.PermohonanKindTIMEOFF:
		detail, err := store.New(tx).GetTimeOff(ctx, target.ID)
		if err != nil {
			return fmt.Errorf("permohonan: read time off detail: %w", err)
		}
		var snap typeSnapshot
		if err := json.Unmarshal(detail.TypeSnapshot, &snap); err != nil {
			return fmt.Errorf("permohonan: read type snapshot: %w", err)
		}
		if timeoffports.Deducts(snap.Deducts) != timeoffports.DeductsNone {
			if a.Ledger == nil {
				return errors.New("permohonan: no ledger is wired for a cancellation")
			}
			_, err = a.Ledger.Reverse(ctx, tx, timeoffports.ReverseInput{
				SourceRequestID: target.ID, CancellationID: header.ID, Days: dates, ActorAccountID: actorAccountID,
			})
			if err != nil {
				return wrapPortError("reverse units", err)
			}
		}
		// The released days lose their excuse, so attendance judges them again (attendance delta §3, rule 2).
		return a.rejudgeDays(ctx, tx, target.EmployeeID, dates)
	case store.PermohonanKindDAYCHANGE:
		if a.DayChange == nil {
			return errors.New("permohonan: no day change applier is wired for a cancellation")
		}
		return wrapPortError("remove day change", a.DayChange.Remove(ctx, tx, target.ID, dates, actorAccountID))
	default:
		return fmt.Errorf("permohonan: no cancellation effect for kind %q", target.Kind)
	}
}
