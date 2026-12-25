package timeoffports_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

var ctx = context.Background()
var day = time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)

// N2: every default fails closed. A caller that has no real implementation gets ErrNotWired, never a fake success.
func TestTimeOffPortsDefaultsFailClosed(t *testing.T) {
	var (
		ledger  timeoffports.Ledger           = timeoffports.UnwiredLedger{}
		credit  timeoffports.CompCreditor     = timeoffports.UnwiredCompCreditor{}
		reader  timeoffports.TimeOffReader    = timeoffports.UnwiredTimeOffReader{}
		applier timeoffports.DayChangeApplier = timeoffports.UnwiredDayChangeApplier{}
	)
	pairs := []timeoffports.EmployeeDate{{EmployeeID: "e1", Date: day}}

	checks := map[string]error{}
	_, err := ledger.Hold(ctx, nil, timeoffports.HoldInput{})
	checks["Hold"] = err
	_, err = ledger.Use(ctx, nil, timeoffports.UseInput{})
	checks["Use"] = err
	_, err = ledger.Release(ctx, nil, "r1")
	checks["Release"] = err
	_, err = ledger.Reverse(ctx, nil, timeoffports.ReverseInput{})
	checks["Reverse"] = err
	_, err = ledger.Balances(ctx, nil, "e1", day)
	checks["Balances"] = err
	_, err = credit.Credit(ctx, nil, timeoffports.CreditInput{})
	checks["Credit"] = err
	claims, err := reader.TimeOffForDates(ctx, nil, pairs)
	checks["TimeOffForDates"] = err
	if claims != nil {
		t.Errorf("TimeOffForDates must return no claims, got %v", claims)
	}
	_, err = applier.Apply(ctx, nil, timeoffports.DayChangeInput{})
	checks["Apply"] = err
	checks["Remove"] = applier.Remove(ctx, nil, "r1", []time.Time{day}, "a1")

	for name, err := range checks {
		if !errors.Is(err, timeoffports.ErrNotWired) {
			t.Errorf("%s: err = %v, want ErrNotWired", name, err)
		}
	}
}

// The form-options read of leave types (leave/api.md, permohonan/flow.md).
func TestTypeReaderDefaultFailsClosed(t *testing.T) {
	var r timeoffports.TypeReader = timeoffports.UnwiredTypeReader{}

	if _, err := r.Get(ctx, nil, "t1", day); !errors.Is(err, timeoffports.ErrNotWired) {
		t.Errorf("Get: err = %v, want ErrNotWired", err)
	}
	opts, err := r.FormOptions(ctx, nil, timeoffports.FormOptionsInput{EmployeeID: "e1", AsOf: day})
	if !errors.Is(err, timeoffports.ErrNotWired) {
		t.Errorf("FormOptions: err = %v, want ErrNotWired", err)
	}
	if len(opts) != 0 {
		t.Errorf("FormOptions must return no option, got %v", opts)
	}
}

// s12-F1: a reader must be able to return the policy and the three numbers in force (leave flow.md, BR12). Two
// types with another deducts, count basis, and limits stay distinct through Get and FormOptions.
type fakeTypeReader struct {
	types map[string]timeoffports.LeaveType
}

func (f fakeTypeReader) Get(_ context.Context, _ timeoffports.DBTX, id string, _ time.Time) (timeoffports.LeaveType, error) {
	return f.types[id], nil
}

func (f fakeTypeReader) FormOptions(context.Context, timeoffports.DBTX, timeoffports.FormOptionsInput) ([]timeoffports.LeaveType, error) {
	return []timeoffports.LeaveType{f.types["annual"], f.types["sick"]}, nil
}

func TestLeaveTypeCarriesPolicyAndLimits(t *testing.T) {
	var r timeoffports.TypeReader = fakeTypeReader{types: map[string]timeoffports.LeaveType{
		"annual": {
			ID: "annual", Deducts: timeoffports.DeductsAnnual, CountBasis: timeoffports.CountWorkDays,
			MaxDaysPerRequest: 12, BackdateMaxWorkDays: 0, AttachmentFromDay: 2,
		},
		"sick": {
			ID: "sick", Deducts: timeoffports.DeductsNone, CountBasis: timeoffports.CountCalendarDays,
			MaxDaysPerRequest: 30, BackdateMaxWorkDays: 3, AttachmentFromDay: 1,
		},
	}}

	annual, _ := r.Get(ctx, nil, "annual", day)
	sick, _ := r.Get(ctx, nil, "sick", day)
	if annual.Deducts == sick.Deducts || annual.CountBasis == sick.CountBasis {
		t.Fatalf("policy must differ: annual %+v, sick %+v", annual, sick)
	}
	if annual.MaxDaysPerRequest != 12 || sick.BackdateMaxWorkDays != 3 || sick.AttachmentFromDay != 1 {
		t.Errorf("limits lost: annual %+v, sick %+v", annual, sick)
	}
	opts, _ := r.FormOptions(ctx, nil, timeoffports.FormOptionsInput{EmployeeID: "e1", AsOf: day})
	if len(opts) != 2 || opts[1].Deducts != timeoffports.DeductsNone || opts[1].CountBasis != timeoffports.CountCalendarDays {
		t.Errorf("FormOptions lost the policy: %+v", opts)
	}
}

// s12-F2: ReverseInput names the source request (to find the USE entries) and the cancellation (the idempotency
// reference). The fake ledger keys a replay by the cancellation id, as the real one must (permohonan flow.md:39).
type fakeReverseLedger struct {
	timeoffports.UnwiredLedger
	balance int
	done    map[string][]timeoffports.LedgerEntry
}

func (f *fakeReverseLedger) Reverse(_ context.Context, _ timeoffports.DBTX, in timeoffports.ReverseInput) ([]timeoffports.LedgerEntry, error) {
	if e, ok := f.done[in.CancellationID]; ok {
		return e, nil
	}
	f.balance += 2 * len(in.Days)
	e := []timeoffports.LedgerEntry{{ID: in.CancellationID, Kind: "REVERSAL", Units: 2 * len(in.Days)}}
	f.done[in.CancellationID] = e
	return e, nil
}

func TestReverseIdempotencyUsesTheCancellationID(t *testing.T) {
	var ledger timeoffports.Ledger
	f := &fakeReverseLedger{done: map[string][]timeoffports.LedgerEntry{}}
	ledger = f
	monday, tuesday := day, day.AddDate(0, 0, 1)

	first, _ := ledger.Reverse(ctx, nil, timeoffports.ReverseInput{SourceRequestID: "req1", CancellationID: "c1", Days: []time.Time{monday}})
	_, _ = ledger.Reverse(ctx, nil, timeoffports.ReverseInput{SourceRequestID: "req1", CancellationID: "c2", Days: []time.Time{tuesday}})
	replay, _ := ledger.Reverse(ctx, nil, timeoffports.ReverseInput{SourceRequestID: "req1", CancellationID: "c1", Days: []time.Time{monday}})

	if f.balance != 4 {
		t.Errorf("balance = %d, want 4: both days come back once", f.balance)
	}
	if len(replay) != 1 || replay[0].ID != first[0].ID {
		t.Errorf("replay of c1 = %+v, want the stored entries %+v", replay, first)
	}
}
