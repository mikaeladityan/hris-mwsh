package overtime

import (
	"context"
	"fmt"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

// The roster source of holiday work (plan T59, flow.md section 6 rule 1): an employee who works a roster day whose
// calendar effect is OFF.

// HolidayWorkDay is a roster work day that falls on a calendar OFF date: the employee and the planned windows.
type HolidayWorkDay struct {
	EmployeeID string
	Windows    []HolidayWindow
}

// HolidayRoster lists the roster work days on calendar OFF dates. After is a cursor (an employee id, "" to start). A call
// returns the days of one page and the cursor of the next page. An empty next cursor means the last page.
type HolidayRoster interface {
	HolidayWorkDays(ctx context.Context, d plannedwork.DBTX, date time.Time, after string, limit int) (days []HolidayWorkDay, next string, err error)
}

// HolidayPlanner is the planned-work answer of one employee and date. *plannedwork.Reader implements it.
type HolidayPlanner interface {
	ResolveWork(ctx context.Context, d plannedwork.DBTX, employeeID string, workDate time.Time) (plannedwork.Answer, error)
}

// plannedHolidayRoster is the production HolidayRoster. A query lists the employees with a roster work entry on the date
// and no record yet. The planned-work reader says which of them work a calendar OFF date (Answer.HolidayWork).
type plannedHolidayRoster struct {
	planner HolidayPlanner
}

// NewHolidayRoster returns the HolidayRoster that reads the roster tables and the planned-work reader.
func NewHolidayRoster(planner HolidayPlanner) HolidayRoster {
	return plannedHolidayRoster{planner: planner}
}

func (r plannedHolidayRoster) HolidayWorkDays(ctx context.Context, d plannedwork.DBTX, date time.Time, after string, limit int) ([]HolidayWorkDay, string, error) {
	ids, err := store.New(d).RosterWorkEmployees(ctx, store.RosterWorkEmployeesParams{WorkDate: pgDate(date), AfterID: after, BatchSize: int32(limit)}) //nolint:gosec // jobBatchSize
	if err != nil {
		return nil, "", fmt.Errorf("overtime: list roster work employees: %w", err)
	}
	var days []HolidayWorkDay
	for _, id := range ids {
		answer, err := r.planner.ResolveWork(ctx, d, id, date)
		if err != nil {
			return nil, "", fmt.Errorf("overtime: resolve work of %s: %w", id, err)
		}
		if answer.Status != plannedwork.StatusPlanned || !answer.HolidayWork {
			continue
		}
		days = append(days, HolidayWorkDay{EmployeeID: id, Windows: answerWindows(answer)})
	}
	next := ""
	if len(ids) == limit {
		next = ids[len(ids)-1]
	}
	return days, next, nil
}

// answerWindows lists the planned windows of an answer in UTC. A period with no instants (no placement on the date) has no
// window: it gives no reference, so the day is not proposed.
func answerWindows(a plannedwork.Answer) []HolidayWindow {
	periods := a.Occurrences
	if len(periods) == 0 {
		periods = []plannedwork.Answer{a}
	}
	var out []HolidayWindow
	for _, p := range periods {
		if p.StartsAt.IsZero() || !p.EndsAt.After(p.StartsAt) {
			continue
		}
		out = append(out, HolidayWindow{Start: p.StartsAt, End: p.EndsAt})
	}
	return out
}
