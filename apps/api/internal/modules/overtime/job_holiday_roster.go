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
	// Zone is the time zone of the work location. Attendance stores a pair under the local date of its Clock In in this
	// zone, so the job reads the pairs of the dates that the windows touch in this zone. Nil takes the business zone.
	Zone *time.Location
}

// HolidayRoster lists the roster work days on calendar OFF dates. After is a cursor (an employee id, "" to start). A call
// returns the days of one page and the cursor of the next page. An empty next cursor means the last page.
type HolidayRoster interface {
	HolidayWorkDays(ctx context.Context, d plannedwork.DBTX, date time.Time, after string, limit int) (days []HolidayWorkDay, next string, err error)
	// HolidayWorkAmong returns the ids among employeeIDs that the roster source owns on the date: a roster work day on a
	// calendar OFF date. The order source leaves these pairs to the roster source (tobo-r1-s24-F5).
	HolidayWorkAmong(ctx context.Context, d plannedwork.DBTX, date time.Time, employeeIDs []string) ([]string, error)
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
		days = append(days, HolidayWorkDay{EmployeeID: id, Windows: answerWindows(answer), Zone: answerZone(answer)})
	}
	next := ""
	if len(ids) == limit {
		next = ids[len(ids)-1]
	}
	return days, next, nil
}

// HolidayWorkAmong keeps the employees of the list that have a roster work entry on the date and whose planned work is
// holiday work.
func (r plannedHolidayRoster) HolidayWorkAmong(ctx context.Context, d plannedwork.DBTX, date time.Time, employeeIDs []string) ([]string, error) {
	ids, err := store.New(d).RosterWorkAmong(ctx, store.RosterWorkAmongParams{WorkDate: pgDate(date), EmployeeIds: employeeIDs})
	if err != nil {
		return nil, fmt.Errorf("overtime: list roster work among employees: %w", err)
	}
	var out []string
	for _, id := range ids {
		answer, err := r.planner.ResolveWork(ctx, d, id, date)
		if err != nil {
			return nil, fmt.Errorf("overtime: resolve work of %s: %w", id, err)
		}
		if answer.Status == plannedwork.StatusPlanned && answer.HolidayWork {
			out = append(out, id)
		}
	}
	return out, nil
}

// answerZone is the zone of the work location of an answer. An empty or unknown name gives nil: the caller takes the
// business zone.
func answerZone(a plannedwork.Answer) *time.Location {
	if a.TimeZone == "" {
		return nil
	}
	zone, err := time.LoadLocation(a.TimeZone)
	if err != nil {
		return nil
	}
	return zone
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
