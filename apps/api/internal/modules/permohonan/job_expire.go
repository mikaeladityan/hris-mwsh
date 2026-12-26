package permohonan

// The expiry of a PENDING request (plan T49; README BR18, BR24, AC18; flow.md → Jobs).
//
// The job lists the candidates without a lock. Each candidate then runs in its own db.InTx, in this order:
//
//  1. the header lock of a PENDING request, skipping a header that is locked (BR24). No row means that the request
//     ended meanwhile, and the item ends here;
//  2. the exact test of BR18 with the local date of the work location of the employee;
//  3. the same effects as a cancel: the WAITING steps close as EXPIRED, the claims and the hold are released, and the
//     header becomes EXPIRED;
//  4. the notice to the requester and the activity line, in the same transaction.
//
// An expired request is no longer PENDING, so a second run and a retry change nothing and send no second notice (J03).

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
)

// jobBatchSize is the page of the candidate lists. A run reads every page, one after the other.
const jobBatchSize = 100

// maxZoneOffset is the largest UTC offset of a work location. The candidate list uses it so no zone is missed.
const maxZoneOffset = 14 * time.Hour

// runResult counts what one run of a job did.
type runResult struct {
	Done    int // expired or escalated
	Skipped int // no longer due, or ended, or locked by another transaction: the next run reads it again
	Failed  int // an error that rolled back one item; the run returns it, so River retries
}

// backDated reports that a request was submitted after its first date (BR18).
func backDated(first, submit time.Time) bool { return dateOnly(submit).After(dateOnly(first)) }

// expireDue reports the expire moment of BR18 for a local date. A request that was submitted on or before its first
// date expires on the day after that date. A back-dated request expires on the day after its submit date plus the
// review window of Settings, whoever created it.
func expireDue(today, first, submit time.Time, window int) bool {
	last := dateOnly(first)
	if backDated(first, submit) {
		last = dateOnly(submit).AddDate(0, 0, window)
	}
	return dateOnly(today).After(last)
}

// latestLocalDate is the date that it is now at UTC+14, the latest local date on Earth.
func latestLocalDate(now time.Time) time.Time { return dateOnly(now.UTC().Add(maxZoneOffset)) }

// expireRun expires every request whose expire moment came. One failed request does not stop the others. The run
// returns the joined errors, so River retries them.
func (s *service) expireRun(ctx context.Context) (runResult, error) {
	var (
		res  runResult
		errs []error
	)
	before := pgtype.Date{Time: latestLocalDate(s.Now()), Valid: true}
	after := ""
	for {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		rows, err := store.New(s.Pool).ListExpirable(ctx, store.ListExpirableParams{BeforeDate: before, AfterID: after, RowLimit: jobBatchSize})
		if err != nil {
			return res, fmt.Errorf("permohonan: list expirable requests: %w", err)
		}
		for _, row := range rows {
			done, err := s.expireOne(ctx, row)
			switch {
			case err != nil:
				res.Failed++
				errs = append(errs, fmt.Errorf("request %s: %w", row.ID, err))
			case done:
				res.Done++
			default:
				res.Skipped++
			}
		}
		if len(rows) < jobBatchSize {
			break
		}
		after = rows[len(rows)-1].ID
	}
	return res, errors.Join(errs...)
}

// expireOne expires one candidate in its own transaction. done is false when the request is skipped.
func (s *service) expireOne(ctx context.Context, row store.ListExpirableRow) (bool, error) {
	done := false
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		done = false
		q := store.New(tx)
		header, err := q.LockPendingRequestSkipLocked(ctx, row.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("permohonan: lock request: %w", err)
		}
		due, err := s.expireIsDue(ctx, tx, header, row.FirstDate.Time)
		if err != nil || !due {
			return err
		}
		requester, err := q.GetEmployeeAccount(ctx, header.EmployeeID)
		if err != nil {
			return fmt.Errorf("permohonan: read requester account: %w", err)
		}
		if err := s.expireEffects(ctx, tx, header); err != nil {
			return err
		}
		if err := s.notifyRequester(ctx, tx, header, requester, "kedaluwarsa"); err != nil {
			return err
		}
		line := fmt.Sprintf("Pengajuan %s %s untuk %s kedaluwarsa", kindLabel(header.Kind), header.Reference, requester.FullName)
		if err := s.Activity.LogAsTx(ctx, tx, systemActorEmail, "", activity.Update, line); err != nil {
			return err
		}
		done = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return done, nil
}

// expireIsDue is the exact test of BR18. The local date comes from the work location of the employee. The review
// window is read only for a back-dated request.
func (s *service) expireIsDue(ctx context.Context, tx dbtx, header store.PermohonanRequest, first time.Time) (bool, error) {
	today, err := s.localToday(ctx, tx, header.EmployeeID)
	if err != nil {
		return false, err
	}
	submit := header.SubmitDate.Time
	window := 0
	if backDated(first, submit) {
		if window, err = s.reads(tx).ExpireAfterDays(ctx, header.EmployeeID, today); err != nil {
			return false, fmt.Errorf("permohonan: read the review window: %w", err)
		}
	}
	return expireDue(today, first, submit, window), nil
}

// expireEffects closes the steps, releases the claims and the hold (BR24), and ends the request as EXPIRED. The hold
// release is the same call as a cancel makes, and a type that deducts nothing makes no ledger call.
func (s *service) expireEffects(ctx context.Context, tx dbtx, header store.PermohonanRequest) error {
	q := store.New(tx)
	if _, err := q.CloseWaitingSteps(ctx, store.CloseWaitingStepsParams{RequestID: header.ID, Status: store.PermohonanStepStatusEXPIRED}); err != nil {
		return fmt.Errorf("permohonan: close waiting steps: %w", err)
	}
	if _, err := q.ReleaseDayClaims(ctx, header.ID); err != nil {
		return fmt.Errorf("permohonan: release claims: %w", err)
	}
	if err := s.releaseHold(ctx, tx, header); err != nil {
		return err
	}
	if _, err := q.FinishRequest(ctx, store.FinishRequestParams{ID: header.ID, Status: store.PermohonanStatusEXPIRED}); err != nil {
		return wrapFinish(err)
	}
	return nil
}
