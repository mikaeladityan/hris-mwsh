package leave

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/leave/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
)

// AdjustRequest is the body of one manual adjustment. Days is the client value in steps of 0.5; the server converts it
// to half-day units. The body has no units, balance, or kind (AB1).
type AdjustRequest struct {
	IdempotencyKey string
	Bucket         string
	Days           float32
	Reason         string
}

// Adjust writes one manual adjustment for an employee inside the company access list (BR15, AC18). It returns the balances
// after the write and the entries of the operation. Replayed is true when the key had a stored result (200, not 201).
// The scope check comes first, so an employee outside the list is 404 before any other answer (S05). The write, the
// activity line, and the alert line commit together (S02).
func (b *Balances) Adjust(ctx context.Context, user auth.User, employeeID string, in AdjustRequest) (contract.ResponseLeaveAdjustment, bool, error) {
	key := strings.ToLower(in.IdempotencyKey)
	var out contract.ResponseLeaveAdjustment
	var replayed bool
	err := db.InTx(ctx, b.pool, func(tx pgx.Tx) error {
		// The scope check, the company for the audit, the write, and the response read share this transaction. The share
		// lock on the employee row keeps the company fixed until commit, so an employee that moves out of the scope of
		// the actor is never adjusted (S05, s24-F2). The employee ledger lock is held until commit, so the balances
		// of the response are the balances right after this adjustment (D03, s24-F3).
		emp, err := b.employeeInScope(ctx, tx, user, employeeID, true)
		if err != nil {
			return err
		}
		units, err := unitsFromDays(strconv.FormatFloat(float64(in.Days), 'f', -1, 32))
		if err != nil {
			return invalidAdjustment("Jumlah hari harus kelipatan 0,5")
		}
		res, err := b.ledger.Adjust(ctx, tx, AdjustInput{
			EmployeeID: employeeID, ActorAccountID: user.ID, Bucket: in.Bucket, Units: units, Reason: in.Reason,
			Key: AdjustKey(user.ID, key),
		})
		if err != nil {
			return err
		}
		replayed = res.Replayed
		if !res.Replayed {
			companies := []string{emp.CompanyID}
			text := fmt.Sprintf("Menyesuaikan saldo cuti %s karyawan %s: %s hari", strings.ToLower(in.Bucket), emp.EmployeeNumber, daysFromUnits(units))
			if err := b.activity.LogTxCompanies(ctx, tx, companies, activity.Update, text); err != nil {
				return err
			}
			if res.AlertRaised {
				if err := b.activity.LogTxCompanies(ctx, tx, companies, activity.Update,
					fmt.Sprintf("Peringatan: lebih dari %d penyesuaian saldo cuti dalam satu hari oleh satu akun", adjustAlertPerActorPerDay)); err != nil {
					return err
				}
			}
		}

		ids := make([]string, len(res.Entries))
		for i, e := range res.Entries {
			ids[i] = e.ID
		}
		rows, err := store.New(tx).ListLedgerEntriesByIDs(ctx, store.ListLedgerEntriesByIDsParams{EmployeeID: employeeID, Ids: ids})
		if err != nil {
			return fmt.Errorf("leave: read the adjustment entries: %w", err)
		}
		balances, err := b.bucketBalances(ctx, tx, employeeID, b.businessDate())
		if err != nil {
			return err
		}
		out = contract.ResponseLeaveAdjustment{EmployeeId: employeeID, Balances: balances, Entries: make([]contract.LeaveLedgerEntryHr, 0, len(rows))}
		for _, r := range rows {
			e := ledgerEntry(r.ID, r.OccurredOn, r.Kind, r.Bucket, r.BalanceUnits, r.HeldUnits, r.ReferenceType, r.ReferenceDate, r.Reason)
			out.Entries = append(out.Entries, ledgerEntryHr(e, actorName(r.ActorEmployeeName, r.ActorEmail)))
		}
		return nil
	})
	if err != nil {
		return contract.ResponseLeaveAdjustment{}, false, err
	}
	return out, replayed, nil
}
