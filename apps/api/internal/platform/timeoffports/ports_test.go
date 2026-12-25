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
