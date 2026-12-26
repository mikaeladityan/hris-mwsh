package attendance

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/attendance/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
)

// EffectivePunchReader is the attendance implementation of attendanceports.EffectivePunchReader (delta-time-off.md §2). It
// returns the worked intervals only. The caller owns the minute math. internal/app binds it for overtime (plan T67).
type EffectivePunchReader struct{}

// NewEffectivePunchReader returns the reader. It holds no state and takes no lock.
func NewEffectivePunchReader() *EffectivePunchReader { return &EffectivePunchReader{} }

var _ attendanceports.EffectivePunchReader = (*EffectivePunchReader)(nil)

// EffectivePunches answers one interval for each record whose effective Clock In falls on the pair date, in time order.
// "Effective" is the value of the daily judgment: the record holds the original time or the corrected time. A record is one
// Clock In and Clock Out pair, so a pair that crosses midnight is one interval under the date of its Clock In and never
// appears under the next date. A Clock In with no Clock Out is open. A pair with no interval is absent from the map. The
// whole batch is one statement.
func (*EffectivePunchReader) EffectivePunches(ctx context.Context, d attendanceports.DBTX, pairs []attendanceports.EmployeeDate) (map[attendanceports.EmployeeDate][]attendanceports.WorkedInterval, error) {
	out := make(map[attendanceports.EmployeeDate][]attendanceports.WorkedInterval)
	if len(pairs) == 0 {
		return out, nil
	}
	wanted := make(map[attendanceports.EmployeeDate]bool, len(pairs))
	ids := make([]string, len(pairs))
	dates := make([]pgtype.Date, len(pairs))
	for i, p := range pairs {
		wanted[p] = true
		ids[i] = p.EmployeeID
		dates[i] = pgtype.Date{Time: p.Date.Time(), Valid: true}
	}
	rows, err := store.New(d).ListEffectiveIntervals(ctx, store.ListEffectiveIntervalsParams{EmployeeIds: ids, WorkDates: dates})
	if err != nil {
		return nil, fmt.Errorf("attendance: list the effective intervals: %w", err)
	}
	zones := map[string]*time.Location{}
	for _, r := range rows {
		zone, ok := zones[r.TimeZone]
		if !ok {
			if zone, err = time.LoadLocation(r.TimeZone); err != nil {
				return nil, fmt.Errorf("attendance: time zone %q of record %s: %w", r.TimeZone, r.ID, err)
			}
			zones[r.TimeZone] = zone
		}
		in := r.EffectiveInAt.Time.UTC()
		key := attendanceports.EmployeeDate{EmployeeID: r.EmployeeID, Date: attendanceports.DateOf(in.In(zone))}
		if !wanted[key] {
			continue // the record is next to a requested date, but its Clock In is on another local date
		}
		interval := attendanceports.WorkedInterval{In: &in, Open: !r.EffectiveOutAt.Valid}
		if r.EffectiveOutAt.Valid {
			end := r.EffectiveOutAt.Time.UTC()
			interval.Out = &end
		}
		out[key] = append(out[key], interval)
	}
	return out, nil
}
