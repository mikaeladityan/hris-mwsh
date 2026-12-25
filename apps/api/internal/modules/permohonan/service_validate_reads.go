package permohonan

// The SQL and Settings reads of the validation. They write nothing. SQL lives in queries.sql only (A05).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// sqlReads is the validationReads of production.
type sqlReads struct {
	d         dbtx
	q         *store.Queries
	placement settings.PlacementSource
	settings  *settings.Reader
}

func newSQLReads(d dbtx, placement settings.PlacementSource, reader *settings.Reader) *sqlReads {
	return &sqlReads{d: d, q: store.New(d), placement: placement, settings: reader}
}

func pgDate(t time.Time) pgtype.Date { return pgtype.Date{Time: dateOnly(t), Valid: true} }

func (r *sqlReads) Employee(ctx context.Context, employeeID string) (employeeFacts, error) {
	row, err := r.q.ReadEmployeeFacts(ctx, employeeID)
	if err != nil {
		return employeeFacts{}, err
	}
	facts := employeeFacts{ID: row.ID, CompanyID: row.CompanyID, Active: row.Status == store.EmployeeStatusACTIVE}
	if row.Gender.Valid {
		facts.Gender = string(row.Gender.Gender)
	}
	return facts, nil
}

// WorkZone reads the zone of the work location of the effective placement. With no placement or no location the zone
// is UTC, as in plannedwork.
func (r *sqlReads) WorkZone(ctx context.Context, employeeID string, on time.Time) (*time.Location, error) {
	where, found, err := r.placement.EffectivePlacement(ctx, r.d, employeeID, on)
	if err != nil {
		return nil, err
	}
	if !found || where.LocationID == "" {
		return time.UTC, nil
	}
	name, err := r.q.GetLocationTimeZone(ctx, where.LocationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.UTC, nil
	}
	if err != nil {
		return nil, err
	}
	zone, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("location zone %q: %w", name, err)
	}
	return zone, nil
}

// DeadlineDays reads attendance.request.deadline_days through the Settings reader for the employee on the date. A
// missing value is an error: no first value lives in code (BR23).
func (r *sqlReads) DeadlineDays(ctx context.Context, employeeID string, on time.Time) (int, error) {
	subject, err := settings.SubjectOf(ctx, r.d, r.placement, employeeID, on)
	if err != nil {
		return 0, err
	}
	res, err := r.settings.Resolve(ctx, r.d, hrsettings.KeyAttendanceRequestDeadlineDays, subject, on)
	if err != nil {
		return 0, fmt.Errorf("read %s: %w", hrsettings.KeyAttendanceRequestDeadlineDays, err)
	}
	var days int
	if err := json.Unmarshal(res.Value, &days); err != nil {
		return 0, fmt.Errorf("value of %s: %w", hrsettings.KeyAttendanceRequestDeadlineDays, err)
	}
	return days, nil
}

// errExpireWindowNotWired means that no Settings key backs the review window yet. The catalog entry of
// permohonan.expire_after_days belongs to the be-deltas track (plan T23), and the archtest settings-key-declared refuses a
// settings.NewKey literal that no catalog declares. Plan task T66 declares the key here and reads it like DeadlineDays.
// Until then a back-dated request fails the expire job closed: it stays PENDING, the run fails, and River retries (BR23).
var errExpireWindowNotWired = errors.New("permohonan.expire_after_days is not wired to the Settings catalog yet")

func (r *sqlReads) ExpireAfterDays(context.Context, string, time.Time) (int, error) {
	return 0, errExpireWindowNotWired
}

func (r *sqlReads) LiveClaims(ctx context.Context, employeeID string, from, to time.Time) ([]liveClaim, error) {
	rows, err := r.q.ListLiveClaimSlots(ctx, store.ListLiveClaimSlotsParams{EmployeeID: employeeID, FromDate: pgDate(from), ToDate: pgDate(to)})
	if err != nil {
		return nil, err
	}
	out := make([]liveClaim, 0, len(rows))
	for _, row := range rows {
		out = append(out, liveClaim{Date: dateOnly(row.WorkDate.Time), From: row.SlotFrom, To: row.SlotTo})
	}
	return out, nil
}

func (r *sqlReads) OpenAttendance(ctx context.Context, employeeID string, workDate time.Time, kind attendanceports.RequestKind) (bool, error) {
	return r.q.HasOpenAttendanceRequest(ctx, store.HasOpenAttendanceRequestParams{
		EmployeeID: employeeID, WorkDate: pgDate(workDate), AttendanceKind: store.AttendanceRequestKind(kind),
	})
}

func (r *sqlReads) ApprovedDates(ctx context.Context, employeeID, leaveTypeID string, from, to time.Time) ([]time.Time, error) {
	rows, err := r.q.ListApprovedClaimDatesOfType(ctx, store.ListApprovedClaimDatesOfTypeParams{
		EmployeeID: employeeID, LeaveTypeID: leaveTypeID, FromDate: pgDate(from), ToDate: pgDate(to),
	})
	if err != nil {
		return nil, err
	}
	out := make([]time.Time, 0, len(rows))
	for _, row := range rows {
		out = append(out, dateOnly(row.Time))
	}
	return out, nil
}

var _ validationReads = (*sqlReads)(nil)
