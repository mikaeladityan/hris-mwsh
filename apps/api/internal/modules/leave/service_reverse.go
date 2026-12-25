package leave

import (
	"context"
	"errors"
	"fmt"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/leave/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// usedRows reads the USE or REVERSAL entries that name a source request as units per lot and day. The bucket of each
// lot comes back in a map, because an entry of a lot always has the bucket of the lot.
func usedRows(ctx context.Context, tx store.DBTX, employeeID, sourceRequestID, kind string) ([]useRow, map[string]string, error) {
	rows, err := store.New(tx).ListEntriesByReference(ctx, store.ListEntriesByReferenceParams{
		EmployeeID: employeeID, ReferenceType: refRequest, ReferenceID: sourceRequestID, Kind: kind,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("leave: list %s entries: %w", kind, err)
	}
	out := make([]useRow, 0, len(rows))
	buckets := map[string]string{}
	for _, r := range rows {
		units := r.BalanceUnits
		if units < 0 {
			units = -units
		}
		out = append(out, useRow{LotID: r.LotID, Day: r.ReferenceDate.Time, Units: units})
		buckets[r.LotID] = r.Bucket
	}
	return out, buckets, nil
}

// Reverse gives units back for days of an approved request that is cancelled (BR8). The idempotency key is the
// CancellationID, not the source request: a second cancellation of the same request on other days is a new operation,
// and a replay of the first one returns its stored entries (S11, tobp-r2-s2-F1). The units return to the lot of the
// original USE with its expires_on unchanged. A lapsed lot keeps them as balance that is not usable (AC28).
func (l *Ledger) Reverse(ctx context.Context, tx timeoffports.DBTX, in timeoffports.ReverseInput) ([]timeoffports.LedgerEntry, error) {
	if in.ActorAccountID == "" {
		return nil, errActorRequired
	}
	if in.SourceRequestID == "" || in.CancellationID == "" || len(in.Days) == 0 {
		return nil, unprocessable("INVALID_REVERSE", "Permintaan pembatalan saldo tidak valid")
	}
	useOp, found, err := storedOperation(ctx, tx, refRequest, in.SourceRequestID, opUse)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, httpx.NotFound("Pemakaian saldo cuti tidak ditemukan", "USE_NOT_FOUND")
	}
	if err := lockEmployeeLedger(ctx, tx, useOp.EmployeeID); err != nil {
		return nil, err
	}
	if op, replayed, err := storedOperation(ctx, tx, refRequest, in.CancellationID, opReverse); err != nil {
		return nil, err
	} else if replayed {
		return replayOf(ctx, tx, op)
	}

	used, buckets, err := usedRows(ctx, tx, useOp.EmployeeID, in.SourceRequestID, kindUse)
	if err != nil {
		return nil, err
	}
	reversed, _, err := usedRows(ctx, tx, useOp.EmployeeID, in.SourceRequestID, kindReversal)
	if err != nil {
		return nil, err
	}
	plan, err := planReverse(used, reversed, in.Days)
	if errors.Is(err, errNothingToReverse) {
		return nil, ledgerConflict("Hari yang dibatalkan belum terpakai atau sudah dikembalikan")
	}
	if err != nil {
		return nil, err
	}

	occurred := l.businessDate()
	op, err := newOperation(ctx, tx, store.InsertOperationParams{
		OperationKind: opReverse, EmployeeID: useOp.EmployeeID, ReferenceType: refRequest, ReferenceID: in.CancellationID,
		ActorAccountID: db.TextOrNull(in.ActorAccountID), AsOf: dateValue(occurred),
	})
	if err != nil {
		return nil, err
	}
	out := make([]timeoffports.LedgerEntry, 0, len(plan))
	for _, p := range plan {
		date := p.Day
		entry, err := appendOrConflict(ctx, tx, entryInput{
			EmployeeID: useOp.EmployeeID, LotID: p.LotID, OperationID: op.ID, Bucket: buckets[p.LotID], Kind: kindReversal,
			BalanceUnits: p.Units, ReferenceType: refRequest, ReferenceID: in.SourceRequestID, ReferenceDate: &date,
			OccurredOn: occurred, ActorAccountID: in.ActorAccountID,
		})
		if err != nil {
			return nil, err
		}
		out = append(out, toPortEntry(entry))
	}
	return out, nil
}
