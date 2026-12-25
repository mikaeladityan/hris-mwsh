package leave

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/leave/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
)

// Postgres SQLSTATE codes that the store layer maps (E03).
const (
	pgCheckViolation  = "23514"
	pgUniqueViolation = "23505"
)

// errHeadInvariant means that an entry would break a CHECK of the balance head: a negative balance, a negative held
// count, or more held units than balance (BR7). The caller turns it into 422 INSUFFICIENT_BALANCE or 409
// LEDGER_CONFLICT, because it knows which operation ran. The transaction must roll back.
var errHeadInvariant = errors.New("leave: the entry would break the balance head")

// isUniqueViolation reports whether err is a unique violation. The unique key of leave_operations is the second guard
// against a lost employee lock (D03).
func isUniqueViolation(err error) bool { return db.ErrorCode(err) == pgUniqueViolation }

// lockEmployeeLedger takes the transaction lock "leave employee ledger" of one employee (D12). Every function that
// writes entries of one employee calls it first, in the transaction of the write. It comes after the idempotency
// row of permohonan and before any plannedwork lock.
func lockEmployeeLedger(ctx context.Context, tx store.DBTX, employeeID string) error {
	if err := store.New(tx).LockEmployeeLedger(ctx, employeeID); err != nil {
		return fmt.Errorf("leave: lock employee ledger: %w", err)
	}
	return nil
}

// lockEmployeesLedger takes the lock of every employee of ids in one statement, in ascending id order, so two
// writers that lock the same employees in any order never deadlock (D14). An empty list takes no lock.
func lockEmployeesLedger(ctx context.Context, tx store.DBTX, ids []string) error {
	ordered := orderedEmployeeIDs(ids)
	if len(ordered) == 0 {
		return nil
	}
	if err := store.New(tx).LockEmployeesLedger(ctx, ordered); err != nil {
		return fmt.Errorf("leave: lock employees ledger: %w", err)
	}
	return nil
}

// orderedEmployeeIDs returns a sorted copy of ids without duplicates. The input stays unchanged.
func orderedEmployeeIDs(ids []string) []string {
	out := slices.Clone(ids)
	slices.Sort(out)
	return slices.Compact(out)
}

// entryInput is one ledger entry. The units are half days with the signs of data rule 1: the database CHECKs refuse
// a wrong sign.
type entryInput struct {
	EmployeeID    string
	LotID         string
	OperationID   string
	Bucket        string
	Kind          string
	BalanceUnits  int32
	HeldUnits     int32
	ReferenceType string
	ReferenceID   string
	ReferenceDate *time.Time
	OccurredOn    time.Time
	// ActorAccountID is empty for a system kind.
	ActorAccountID string
	Reason         string
	// TransferID is set for CARRY only.
	TransferID string
}

// appendEntry inserts one entry and applies its delta to the balance head in the same transaction (AC26). The caller
// holds the employee lock and passes its transaction. It creates a missing head first. A head CHECK violation gives
// errHeadInvariant, and the entry is not stored once the caller rolls back.
func appendEntry(ctx context.Context, tx store.DBTX, in entryInput) (store.LeaveLedgerEntry, error) {
	q := store.New(tx)
	if err := q.EnsureHead(ctx, store.EnsureHeadParams{EmployeeID: in.EmployeeID, Bucket: in.Bucket}); err != nil {
		return store.LeaveLedgerEntry{}, fmt.Errorf("leave: ensure head: %w", err)
	}
	entry, err := q.InsertEntry(ctx, store.InsertEntryParams{
		EmployeeID: in.EmployeeID, LotID: in.LotID, OperationID: in.OperationID, Bucket: in.Bucket, Kind: in.Kind,
		BalanceUnits: in.BalanceUnits, HeldUnits: in.HeldUnits,
		ReferenceType: in.ReferenceType, ReferenceID: in.ReferenceID, ReferenceDate: optionalDate(in.ReferenceDate),
		OccurredOn: dateValue(in.OccurredOn), ActorAccountID: db.TextOrNull(in.ActorAccountID),
		Reason: db.TextOrNull(in.Reason), TransferID: db.TextOrNull(in.TransferID),
	})
	if err != nil {
		return store.LeaveLedgerEntry{}, fmt.Errorf("leave: insert entry: %w", err)
	}
	if _, err := q.ApplyHead(ctx, store.ApplyHeadParams{
		EmployeeID: in.EmployeeID, Bucket: in.Bucket, BalanceDelta: in.BalanceUnits, HeldDelta: in.HeldUnits,
	}); err != nil {
		if db.ErrorCode(err) == pgCheckViolation {
			return store.LeaveLedgerEntry{}, fmt.Errorf("%w: %w", errHeadInvariant, err)
		}
		return store.LeaveLedgerEntry{}, fmt.Errorf("leave: apply head: %w", err)
	}
	return entry, nil
}

// dateValue converts a business date to a DATE value. Only the year, month, and day count.
func dateValue(d time.Time) pgtype.Date {
	return pgtype.Date{Time: time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC), Valid: true}
}

func optionalDate(d *time.Time) pgtype.Date {
	if d == nil {
		return pgtype.Date{}
	}
	return dateValue(*d)
}
