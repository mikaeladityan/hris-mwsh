package leave

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/leave/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/employeestatus"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// Operation kinds and reference types of leave_operations (data.md → Enums).
const (
	opHold    = "HOLD"
	opUse     = "USE"
	opRelease = "RELEASE"
	opReverse = "REVERSE"
	opCredit  = "CREDIT"

	refRequest  = "REQUEST"
	refOvertime = "OVERTIME"

	bucketAnnual       = "ANNUAL"
	bucketCompensatory = "COMPENSATORY"

	// maxHoldUnits is the bound of one hold: 366 days of two units (data rule 7).
	maxHoldUnits = 2 * 366
)

// errActorRequired means that a user action came without an actor. The CHECKs of migration 00047 refuse such a row,
// and the service refuses it before any write, so the caller sees the cause.
var errActorRequired = errors.New("leave: a user action needs an actor account")

func unprocessable(code, message string) *httpx.AppError {
	return &httpx.AppError{Status: 422, Class: "ValidationError", Code: code, Message: message}
}

func insufficientBalance() *httpx.AppError {
	return unprocessable("INSUFFICIENT_BALANCE", "Saldo cuti tidak cukup")
}

func ledgerConflict(message string) *httpx.AppError {
	return httpx.Conflict(message, "LEDGER_CONFLICT", nil)
}

// businessDate is the business date of the clock in the business time zone.
func (l *Ledger) businessDate() time.Time {
	y, m, d := l.now().In(l.loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// toPortEntry converts a stored entry into the row of the port. Units is the signed balance units of the entry, or the
// signed held units when the entry moves no balance (HOLD and RELEASE).
func toPortEntry(e store.LeaveLedgerEntry) timeoffports.LedgerEntry {
	units := int(e.BalanceUnits)
	if units == 0 {
		units = int(e.HeldUnits)
	}
	return timeoffports.LedgerEntry{ID: e.ID, Kind: e.Kind, Bucket: e.Bucket, Units: units}
}

func toPortEntries(rows []store.LeaveLedgerEntry) []timeoffports.LedgerEntry {
	out := make([]timeoffports.LedgerEntry, 0, len(rows))
	for _, r := range rows {
		out = append(out, toPortEntry(r))
	}
	return out
}

// storedOperation reads an operation by its unique key. found is false when no operation exists.
func storedOperation(ctx context.Context, tx store.DBTX, refType, refID, kind string) (op store.LeaveOperation, found bool, err error) {
	op, err = store.New(tx).GetOperation(ctx, store.GetOperationParams{ReferenceType: refType, ReferenceID: refID, OperationKind: kind})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.LeaveOperation{}, false, nil
	}
	if err != nil {
		return store.LeaveOperation{}, false, fmt.Errorf("leave: get operation: %w", err)
	}
	return op, true, nil
}

// replayOf returns the stored entries of an operation (BR7, rule 5 of data.md). It selects no lot.
func replayOf(ctx context.Context, tx store.DBTX, op store.LeaveOperation) ([]timeoffports.LedgerEntry, error) {
	rows, err := store.New(tx).ListOperationEntries(ctx, store.ListOperationEntriesParams{OperationID: op.ID, EmployeeID: op.EmployeeID})
	if err != nil {
		return nil, fmt.Errorf("leave: list operation entries: %w", err)
	}
	return toPortEntries(rows), nil
}

// newOperation inserts the operation row. A unique violation means that a writer passed the employee lock (D03): the
// transaction must roll back, and the caller gets 409 LEDGER_CONFLICT.
func newOperation(ctx context.Context, tx store.DBTX, p store.InsertOperationParams) (store.LeaveOperation, error) {
	op, err := store.New(tx).InsertOperation(ctx, p)
	if err != nil {
		if isUniqueViolation(err) {
			return store.LeaveOperation{}, ledgerConflict("Operasi saldo cuti yang sama sedang berjalan")
		}
		return store.LeaveOperation{}, fmt.Errorf("leave: insert operation: %w", err)
	}
	return op, nil
}

// appendOrConflict appends an entry and maps a broken head CHECK to 422 INSUFFICIENT_BALANCE (BR7, D03).
func appendOrConflict(ctx context.Context, tx store.DBTX, in entryInput) (store.LeaveLedgerEntry, error) {
	entry, err := appendEntry(ctx, tx, in)
	if errors.Is(err, errHeadInvariant) {
		return store.LeaveLedgerEntry{}, insufficientBalance()
	}
	return entry, err
}

// Hold protects units of an employee for a request (BR7, BR8). It runs in the transaction of the caller and is
// idempotent by (REQUEST, request id, HOLD): a replay returns the stored entries and selects no lot.
func (l *Ledger) Hold(ctx context.Context, tx timeoffports.DBTX, in timeoffports.HoldInput) ([]timeoffports.LedgerEntry, error) {
	if in.ActorAccountID == "" {
		return nil, errActorRequired
	}
	if in.RequestID == "" || in.EmployeeID == "" || (in.Bucket != bucketAnnual && in.Bucket != bucketCompensatory) {
		return nil, unprocessable("INVALID_HOLD", "Permintaan penahanan saldo tidak valid")
	}
	if in.Units <= 0 || in.Units > maxHoldUnits {
		return nil, unprocessable("INVALID_HOLD", "Jumlah saldo yang ditahan tidak valid")
	}
	if err := lockEmployeeLedger(ctx, tx, in.EmployeeID); err != nil {
		return nil, err
	}
	if op, found, err := storedOperation(ctx, tx, refRequest, in.RequestID, opHold); err != nil {
		return nil, err
	} else if found {
		return replayOf(ctx, tx, op)
	}

	active, err := employeestatus.IsActiveOn(ctx, tx, in.EmployeeID, []time.Time{in.AsOf}, l.loc)
	if err != nil {
		return nil, err
	}
	if !active[0] {
		return nil, unprocessable("EMPLOYEE_INACTIVE", "Karyawan tidak aktif, saldo cuti tidak bisa ditahan")
	}

	shares, err := planHold(ctx, tx, in.EmployeeID, in.Bucket, int32(in.Units), in.AsOf)
	if errors.Is(err, errInsufficientBalance) {
		return nil, insufficientBalance()
	}
	if err != nil {
		return nil, err
	}
	op, err := newOperation(ctx, tx, store.InsertOperationParams{
		OperationKind: opHold, EmployeeID: in.EmployeeID, ReferenceType: refRequest, ReferenceID: in.RequestID,
		ActorAccountID: db.TextOrNull(in.ActorAccountID), AsOf: dateValue(in.AsOf),
	})
	if err != nil {
		return nil, err
	}
	occurred := l.businessDate()
	out := make([]timeoffports.LedgerEntry, 0, len(shares))
	for _, s := range shares {
		entry, err := appendOrConflict(ctx, tx, entryInput{
			EmployeeID: in.EmployeeID, LotID: s.LotID, OperationID: op.ID, Bucket: in.Bucket, Kind: kindHold, HeldUnits: s.Units,
			ReferenceType: refRequest, ReferenceID: in.RequestID, OccurredOn: occurred, ActorAccountID: in.ActorAccountID,
		})
		if err != nil {
			return nil, err
		}
		out = append(out, toPortEntry(entry))
	}
	return out, nil
}

// heldLots reads the HOLD entries of a request and sums them per lot, first-expiring-first. It reads the lots of the
// hold, so a Use or a Release never moves a hold to another lot (data rule 3).
func heldLots(ctx context.Context, tx store.DBTX, employeeID, requestID string) ([]lotShare, string, error) {
	q := store.New(tx)
	rows, err := q.ListEntriesByReference(ctx, store.ListEntriesByReferenceParams{
		EmployeeID: employeeID, ReferenceType: refRequest, ReferenceID: requestID, Kind: kindHold,
	})
	if err != nil {
		return nil, "", fmt.Errorf("leave: list hold entries: %w", err)
	}
	bucket := ""
	perLot := map[string]int32{}
	var order []string
	for _, r := range rows {
		bucket = r.Bucket
		if _, seen := perLot[r.LotID]; !seen {
			order = append(order, r.LotID)
		}
		perLot[r.LotID] += r.HeldUnits
	}
	type lotOrder struct {
		id      string
		expires time.Time
	}
	ordered := make([]lotOrder, 0, len(order))
	for _, id := range order {
		lot, err := q.GetLot(ctx, id)
		if err != nil {
			return nil, "", fmt.Errorf("leave: get lot: %w", err)
		}
		ordered = append(ordered, lotOrder{id: id, expires: lot.ExpiresOn.Time})
	}
	slices.SortFunc(ordered, func(a, b lotOrder) int {
		return cmp.Or(a.expires.Compare(b.expires), cmp.Compare(a.id, b.id))
	})
	shares := make([]lotShare, 0, len(ordered))
	for _, o := range ordered {
		shares = append(shares, lotShare{LotID: o.id, Units: perLot[o.id]})
	}
	return shares, bucket, nil
}

// holdOperation finds the hold of a request. The operation is never updated, so the read needs no lock.
func holdOperation(ctx context.Context, tx store.DBTX, requestID string) (store.LeaveOperation, error) {
	op, found, err := storedOperation(ctx, tx, refRequest, requestID, opHold)
	if err != nil {
		return store.LeaveOperation{}, err
	}
	if !found {
		return store.LeaveOperation{}, httpx.NotFound("Penahanan saldo cuti tidak ditemukan", "HOLD_NOT_FOUND")
	}
	return op, nil
}

// Use converts the hold of a request into usage on the given days (BR8). It writes one USE per lot and per day, in the
// lots of the hold. It is idempotent by (REQUEST, request id, USE).
func (l *Ledger) Use(ctx context.Context, tx timeoffports.DBTX, in timeoffports.UseInput) ([]timeoffports.LedgerEntry, error) {
	if in.ActorAccountID == "" {
		return nil, errActorRequired
	}
	hold, err := holdOperation(ctx, tx, in.RequestID)
	if err != nil {
		return nil, err
	}
	if err := lockEmployeeLedger(ctx, tx, hold.EmployeeID); err != nil {
		return nil, err
	}
	if op, found, err := storedOperation(ctx, tx, refRequest, in.RequestID, opUse); err != nil {
		return nil, err
	} else if found {
		return replayOf(ctx, tx, op)
	}
	if _, released, err := storedOperation(ctx, tx, refRequest, in.RequestID, opRelease); err != nil {
		return nil, err
	} else if released {
		return nil, ledgerConflict("Penahanan saldo cuti sudah dilepas")
	}

	held, bucket, err := heldLots(ctx, tx, hold.EmployeeID, in.RequestID)
	if err != nil {
		return nil, err
	}
	var total int32
	for _, h := range held {
		total += h.Units
	}
	dayUnits, err := splitDayUnits(total, len(in.Days))
	if err != nil {
		return nil, unprocessable("INVALID_USE_DAYS", "Jumlah hari tidak sesuai dengan saldo yang ditahan")
	}
	rows, err := allocateUse(held, dayUnits)
	if err != nil {
		return nil, unprocessable("INVALID_USE_DAYS", "Jumlah hari tidak sesuai dengan saldo yang ditahan")
	}

	op, err := newOperation(ctx, tx, store.InsertOperationParams{
		OperationKind: opUse, EmployeeID: hold.EmployeeID, ReferenceType: refRequest, ReferenceID: in.RequestID,
		ActorAccountID: db.TextOrNull(in.ActorAccountID), AsOf: hold.AsOf,
	})
	if err != nil {
		return nil, err
	}
	occurred := l.businessDate()
	out := make([]timeoffports.LedgerEntry, 0, len(rows))
	for _, r := range rows {
		date := in.Days[r.Day]
		entry, err := appendOrConflict(ctx, tx, entryInput{
			EmployeeID: hold.EmployeeID, LotID: r.LotID, OperationID: op.ID, Bucket: bucket, Kind: kindUse,
			BalanceUnits: -r.Units, HeldUnits: -r.Units, ReferenceType: refRequest, ReferenceID: in.RequestID,
			ReferenceDate: &date, OccurredOn: occurred, ActorAccountID: in.ActorAccountID,
		})
		if err != nil {
			return nil, err
		}
		out = append(out, toPortEntry(entry))
	}
	return out, nil
}

// Release frees the hold of a request that is rejected, cancelled, or expired (BR8). The actor is empty, because the
// request expiry job writes a RELEASE too. A request that was used gives 409 LEDGER_CONFLICT (AC10).
func (l *Ledger) Release(ctx context.Context, tx timeoffports.DBTX, requestID string) ([]timeoffports.LedgerEntry, error) {
	hold, err := holdOperation(ctx, tx, requestID)
	if err != nil {
		return nil, err
	}
	if err := lockEmployeeLedger(ctx, tx, hold.EmployeeID); err != nil {
		return nil, err
	}
	if op, found, err := storedOperation(ctx, tx, refRequest, requestID, opRelease); err != nil {
		return nil, err
	} else if found {
		return replayOf(ctx, tx, op)
	}
	if _, used, err := storedOperation(ctx, tx, refRequest, requestID, opUse); err != nil {
		return nil, err
	} else if used {
		return nil, ledgerConflict("Saldo cuti sudah terpakai, gunakan pembatalan")
	}

	held, bucket, err := heldLots(ctx, tx, hold.EmployeeID, requestID)
	if err != nil {
		return nil, err
	}
	op, err := newOperation(ctx, tx, store.InsertOperationParams{
		OperationKind: opRelease, EmployeeID: hold.EmployeeID, ReferenceType: refRequest, ReferenceID: requestID, AsOf: hold.AsOf,
	})
	if err != nil {
		return nil, err
	}
	occurred := l.businessDate()
	out := make([]timeoffports.LedgerEntry, 0, len(held))
	for _, h := range held {
		entry, err := appendOrConflict(ctx, tx, entryInput{
			EmployeeID: hold.EmployeeID, LotID: h.LotID, OperationID: op.ID, Bucket: bucket, Kind: kindRelease, HeldUnits: -h.Units,
			ReferenceType: refRequest, ReferenceID: requestID, OccurredOn: occurred,
		})
		if err != nil {
			return nil, err
		}
		out = append(out, toPortEntry(entry))
	}
	return out, nil
}
