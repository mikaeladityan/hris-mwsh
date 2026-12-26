package schedule

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// messageEmployeeOnTimeOff is the text of the WARN finding EMPLOYEE_ON_TIME_OFF (user decision 6).
const messageEmployeeOnTimeOff = "Karyawan cuti pada tanggal ini"

// WithTimeOffReader replaces the default time off port. internal/app binds the reader of permohonan (plan T66).
// The default is timeoffports.UnwiredTimeOffReader. Here an unwired port means "no time off": the board only
// displays time off, and the WARN never blocks a save, so a missing reader hides a hint and decides nothing.
func (s *Service) WithTimeOffReader(r timeoffports.TimeOffReader) *Service {
	s.timeOff = r
	return s
}

// WithTimeOffPort makes Register use the reader of approved time off (delta-time-off §3).
func WithTimeOffPort(r timeoffports.TimeOffReader) Option {
	return func(s *Service) { s.WithTimeOffReader(r) }
}

// timeOffFor reads the approved time off of the pairs in one batch call (D09). It answers an empty map while the
// port is not wired.
func (s *Service) timeOffFor(ctx context.Context, d timeoffports.DBTX, pairs []timeoffports.EmployeeDate) (map[timeoffports.EmployeeDate][]timeoffports.TimeOffClaim, error) {
	if len(pairs) == 0 {
		return nil, nil
	}
	claims, err := s.timeOff.TimeOffForDates(ctx, d, pairs)
	if errors.Is(err, timeoffports.ErrNotWired) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read time off: %w", err)
	}
	return claims, nil
}

// slotOf maps the slot of the port to the slot of the contract: MORNING is FIRST_HALF, AFTERNOON is SECOND_HALF.
func slotOf(s timeoffports.Slot) contract.ScheduleTimeOffSlot {
	switch s {
	case timeoffports.SlotMorning:
		return contract.ScheduleTimeOffSlotFIRSTHALF
	case timeoffports.SlotAfternoon:
		return contract.ScheduleTimeOffSlotSECONDHALF
	default:
		return contract.ScheduleTimeOffSlotFULL
	}
}

// slotRank orders the claims of one date: the first half, then the second half (FULL stands alone).
func slotRank(s contract.ScheduleTimeOffSlot) int {
	if s == contract.ScheduleTimeOffSlotSECONDHALF {
		return 1
	}
	return 0
}

// boardTimeOff lists the approved time off of the board employees over the period for display (delta-time-off §3).
// One cell holds up to two claims, in slot order. A claim is never a roster entry.
func (s *Service) boardTimeOff(ctx context.Context, d timeoffports.DBTX, employees []contract.ScheduleBoardEmployee, start, end time.Time) ([]contract.ScheduleTimeOffClaim, error) {
	out := []contract.ScheduleTimeOffClaim{}
	pairs := make([]timeoffports.EmployeeDate, 0, len(employees)*(int(end.Sub(start).Hours()/hoursPerDay)+1))
	for _, e := range employees {
		for day := start; !day.After(end); day = day.AddDate(0, 0, 1) {
			pairs = append(pairs, timeoffports.EmployeeDate{EmployeeID: e.Id, Date: day})
		}
	}
	claims, err := s.timeOffFor(ctx, d, pairs)
	if err != nil {
		return nil, err
	}
	for _, p := range pairs {
		items := make([]contract.ScheduleTimeOffClaim, 0, len(claims[p]))
		for _, c := range claims[p] {
			items = append(items, contract.ScheduleTimeOffClaim{
				EmployeeId: p.EmployeeID, WorkDate: openapi_types.Date{Time: p.Date}, TypeName: c.TypeName, Slot: slotOf(c.Slot),
			})
		}
		sort.SliceStable(items, func(i, j int) bool { return slotRank(items[i].Slot) < slotRank(items[j].Slot) })
		out = append(out, items...)
	}
	return out, nil
}

// timeOffFindings is EMPLOYEE_ON_TIME_OFF (WARN, user decision 6): a work entry (a shift or a Tempat Kerja) on a date
// with approved time off. A day-off entry gives none. The finding fires once for a date, however many periods it
// holds. The roster entry still wins over the time off, and a save is never refused for this rule.
func (s *Service) timeOffFindings(ctx context.Context, d store.DBTX, order []string, byEmployee map[string][]store.ListFindingRowsRow) ([]contract.ScheduleFinding, error) {
	var pairs []timeoffports.EmployeeDate
	seen := map[timeoffports.EmployeeDate]bool{}
	for _, emp := range order {
		for _, r := range byEmployee[emp] {
			p := timeoffports.EmployeeDate{EmployeeID: emp, Date: dayOf(r.WorkDate.Time)}
			if r.IsDayOff || seen[p] {
				continue
			}
			seen[p] = true
			pairs = append(pairs, p)
		}
	}
	claims, err := s.timeOffFor(ctx, d, pairs)
	if err != nil {
		return nil, err
	}
	var out []contract.ScheduleFinding
	for _, p := range pairs {
		if len(claims[p]) == 0 {
			continue
		}
		day := p.Date
		out = append(out, finding(p.EmployeeID, contract.EMPLOYEEONTIMEOFF, contract.WARN, messageEmployeeOnTimeOff, &day, nil))
	}
	return out, nil
}
