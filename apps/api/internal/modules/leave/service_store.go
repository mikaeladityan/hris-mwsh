package leave

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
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

// errBatchMismatch means that the entries of one batch differ in a column that the batch shares.
var errBatchMismatch = errors.New("leave: the entries of one batch must share the employee, operation, reference, date, actor, and reason")

// headDelta is the summed delta of the entries of one bucket.
type headDelta struct {
	Bucket       string
	BalanceDelta int32
	HeldDelta    int32
}

// sumHeadDeltas sums the entries per bucket, in ascending bucket order. The order is fixed, so two batches never take
// the head row locks in a different order.
func sumHeadDeltas(ins []entryInput) []headDelta {
	sums := map[string]*headDelta{}
	for _, in := range ins {
		d, ok := sums[in.Bucket]
		if !ok {
			d = &headDelta{Bucket: in.Bucket}
			sums[in.Bucket] = d
		}
		d.BalanceDelta += in.BalanceUnits
		d.HeldDelta += in.HeldUnits
	}
	out := make([]headDelta, 0, len(sums))
	for _, d := range sums {
		out = append(out, *d)
	}
	slices.SortFunc(out, func(a, b headDelta) int { return strings.Compare(a.Bucket, b.Bucket) })
	return out
}

// sharesBatchFields reports that an entry has the fields that one batch shares with its first entry. The business date
// is the calendar date of each value, as dateValue stores it, so two instants of one date match and two instants of
// two dates do not (s11-F1).
func sharesBatchFields(first, in entryInput) bool {
	return in.EmployeeID == first.EmployeeID && in.OperationID == first.OperationID && in.ReferenceType == first.ReferenceType &&
		in.ReferenceID == first.ReferenceID && dateValue(in.OccurredOn).Time.Equal(dateValue(first.OccurredOn).Time) &&
		in.ActorAccountID == first.ActorAccountID && in.Reason == first.Reason && in.TransferID == ""
}

// appendEntries inserts the entries of one operation in one statement and applies the summed delta to each balance
// head once (AC26, D09). The query count does not grow with the number of lots or days. The caller holds the employee
// lock. The entries share the employee, operation, reference, date, actor, and reason; the lot, bucket, kind, units,
// and reference date differ. The CHECKs of the head see the end state of the batch, as the sum of the entries.
// A head CHECK violation gives errHeadInvariant. The entries come back in the order of ins.
func appendEntries(ctx context.Context, tx store.DBTX, ins []entryInput) ([]store.LeaveLedgerEntry, error) {
	if len(ins) == 0 {
		return nil, nil
	}
	first := ins[0]
	p := store.InsertEntriesParams{
		EmployeeID: first.EmployeeID, OperationID: first.OperationID, ReferenceType: first.ReferenceType,
		ReferenceID: first.ReferenceID, OccurredOn: dateValue(first.OccurredOn), ActorAccountID: db.TextOrNull(first.ActorAccountID),
		Reason: db.TextOrNull(first.Reason),
	}
	for _, in := range ins {
		if !sharesBatchFields(first, in) {
			return nil, errBatchMismatch
		}
		p.LotIds = append(p.LotIds, in.LotID)
		p.Buckets = append(p.Buckets, in.Bucket)
		p.Kinds = append(p.Kinds, in.Kind)
		p.BalanceUnits = append(p.BalanceUnits, in.BalanceUnits)
		p.HeldUnits = append(p.HeldUnits, in.HeldUnits)
		p.ReferenceDates = append(p.ReferenceDates, optionalDate(in.ReferenceDate))
	}
	q := store.New(tx)
	deltas := sumHeadDeltas(ins)
	for _, d := range deltas {
		if err := q.EnsureHead(ctx, store.EnsureHeadParams{EmployeeID: first.EmployeeID, Bucket: d.Bucket}); err != nil {
			return nil, fmt.Errorf("leave: ensure head: %w", err)
		}
	}
	entries, err := q.InsertEntries(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("leave: insert entries: %w", err)
	}
	for _, d := range deltas {
		if _, err := q.ApplyHead(ctx, store.ApplyHeadParams{
			EmployeeID: first.EmployeeID, Bucket: d.Bucket, BalanceDelta: d.BalanceDelta, HeldDelta: d.HeldDelta,
		}); err != nil {
			if db.ErrorCode(err) == pgCheckViolation {
				return nil, fmt.Errorf("%w: %w", errHeadInvariant, err)
			}
			return nil, fmt.Errorf("leave: apply head: %w", err)
		}
	}
	return entries, nil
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
