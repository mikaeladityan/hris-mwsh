package permohonan

// The applier of an approved request (plan T46; flow.md → Applier per kind, BR8). It runs once, in the transaction of the
// last approval, and chooses the effect by kind:
//   - CANCELLATION: release of the named claims and Ledger.Reverse or DayChange.Remove (plan T47, service_cancel_apply.go).
//
//   - TIME_OFF: Ledger.Use, only for a type that deducts a balance. A type that deducts nothing makes no ledger call.
//   - DAY_CHANGE: timeoffports.DayChangeApplier.Apply (schedule writes the day exception).
//   - ATTENDANCE: attendanceports.AttendanceRequestApplier.ApplyRequest, then the correction id goes on the detail row.
//
// A failure of any effect returns an error, so the decision rolls back as a whole.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// kindApplier is the requestApplier that binds to service.Applier. A nil port fails closed at the first call.
type kindApplier struct {
	Ledger     timeoffports.Ledger
	DayChange  timeoffports.DayChangeApplier
	Attendance attendanceports.AttendanceRequestApplier
	// Today is the business date of the work location of an employee. The approval of a CANCELLATION needs it to check
	// that each named day is still in the future (plan T47). nil fails closed.
	Today func(ctx context.Context, d dbtx, employeeID string) (time.Time, error)
}

var _ requestApplier = kindApplier{}

// withKindApplier binds the applier of every kind to the service. internal/app and the module constructor call it once.
// A port that is not set keeps its fail-closed default.
func (s *service) withKindApplier(dayChange timeoffports.DayChangeApplier, attendance attendanceports.AttendanceRequestApplier) {
	if dayChange == nil {
		dayChange = timeoffports.UnwiredDayChangeApplier{}
	}
	if attendance == nil {
		attendance = attendanceports.UnwiredApplier{}
	}
	s.Applier = kindApplier{Ledger: s.Ledger, DayChange: dayChange, Attendance: attendance, Today: s.localToday}
}

// Apply runs the effect of the kind. It returns an *httpx.AppError of a port unchanged.
func (a kindApplier) Apply(ctx context.Context, tx dbtx, header store.PermohonanRequest, actorAccountID string) error {
	switch header.Kind {
	case store.PermohonanKindTIMEOFF:
		return a.applyTimeOff(ctx, tx, header, actorAccountID)
	case store.PermohonanKindDAYCHANGE:
		return a.applyDayChange(ctx, tx, header, actorAccountID)
	case store.PermohonanKindATTENDANCE:
		return a.applyAttendance(ctx, tx, header, actorAccountID)
	case store.PermohonanKindCANCELLATION:
		return a.applyCancellation(ctx, tx, header, actorAccountID)
	default:
		return fmt.Errorf("permohonan: no applier for kind %q", header.Kind)
	}
}

func (a kindApplier) applyTimeOff(ctx context.Context, tx dbtx, header store.PermohonanRequest, actorAccountID string) error {
	q := store.New(tx)
	detail, err := q.GetTimeOff(ctx, header.ID)
	if err != nil {
		return fmt.Errorf("permohonan: read time off detail: %w", err)
	}
	var snap typeSnapshot
	if err := json.Unmarshal(detail.TypeSnapshot, &snap); err != nil {
		return fmt.Errorf("permohonan: read type snapshot: %w", err)
	}
	if timeoffports.Deducts(snap.Deducts) == timeoffports.DeductsNone {
		return nil
	}
	claims, err := q.ListDayClaims(ctx, header.ID)
	if err != nil {
		return fmt.Errorf("permohonan: list day claims: %w", err)
	}
	return useLedger(ctx, tx, a.Ledger, header.ID, useDays(claims), actorAccountID)
}

// useLedger converts the hold of the request into usage. The call site of the port amendment (ActorAccountID on
// UseInput) is here.
func useLedger(ctx context.Context, tx dbtx, ledger timeoffports.Ledger, requestID string, days []time.Time, actorAccountID string) error {
	if ledger == nil {
		return errors.New("permohonan: no ledger is wired for an approval")
	}
	_, err := ledger.Use(ctx, tx, timeoffports.UseInput{RequestID: requestID, Days: days, ActorAccountID: actorAccountID})
	return wrapPortError("use units", err)
}

// useDays lists the dates of the live claims. A date with two half-day claims is listed twice.
func useDays(claims []store.PermohonanDayClaim) []time.Time {
	days := make([]time.Time, 0, len(claims))
	for _, c := range claims {
		if c.ReleasedAt.Valid {
			continue
		}
		days = append(days, dateOnly(c.WorkDate.Time))
	}
	return days
}

func (a kindApplier) applyDayChange(ctx context.Context, tx dbtx, header store.PermohonanRequest, actorAccountID string) error {
	detail, err := store.New(tx).GetDayChange(ctx, header.ID)
	if err != nil {
		return fmt.Errorf("permohonan: read day change detail: %w", err)
	}
	if a.DayChange == nil {
		return errors.New("permohonan: no day change applier is wired for an approval")
	}
	_, err = a.DayChange.Apply(ctx, tx, dayChangeInput(header, detail, actorAccountID))
	return wrapPortError("apply day change", err)
}

// dayChangeInput maps the detail row. The custom times are the clock times of the work date, as UTC values of the local
// wall clock: schedule stores times of day, not instants.
func dayChangeInput(header store.PermohonanRequest, detail store.PermohonanDayChange, actorAccountID string) timeoffports.DayChangeInput {
	date := dateOnly(detail.WorkDate.Time)
	in := timeoffports.DayChangeInput{
		EmployeeID: header.EmployeeID, WorkDate: date, Kind: detail.ChangeKind,
		Reason: header.Reason.String, RequestID: header.ID, ActorAccountID: actorAccountID,
	}
	if detail.ChangeKind == dayChangeCustom {
		in.CustomStart = clockOn(date, detail.CustomStart)
		in.CustomEnd = clockOn(date, detail.CustomEnd)
	}
	return in
}

func clockOn(date time.Time, clock pgtype.Time) *time.Time {
	if !clock.Valid {
		return nil
	}
	t := date.Add(time.Duration(clock.Microseconds) * time.Microsecond)
	return &t
}

func (a kindApplier) applyAttendance(ctx context.Context, tx dbtx, header store.PermohonanRequest, actorAccountID string) error {
	q := store.New(tx)
	detail, err := q.GetAttendance(ctx, header.ID)
	if err != nil {
		return fmt.Errorf("permohonan: read attendance detail: %w", err)
	}
	if a.Attendance == nil {
		return errors.New("permohonan: no attendance applier is wired for an approval")
	}
	correctionID, err := a.Attendance.ApplyRequest(ctx, tx, attendanceInput(header, detail, actorAccountID))
	if err != nil {
		return wrapPortError("apply attendance request", err)
	}
	if _, err := q.SetAttendanceCorrection(ctx, store.SetAttendanceCorrectionParams{RequestID: header.ID, CorrectionID: pgtype.Text{String: correctionID, Valid: true}}); err != nil {
		return fmt.Errorf("permohonan: store correction id: %w", err)
	}
	return nil
}

func attendanceInput(header store.PermohonanRequest, detail store.PermohonanAttendance, actorAccountID string) attendanceports.ApplyInput {
	in := attendanceports.ApplyInput{
		EmployeeID: header.EmployeeID, WorkDate: dateOnly(detail.WorkDate.Time), OccurrenceNo: int(detail.OccurrenceNo),
		Kind: attendanceports.RequestKind(detail.AttendanceKind), Reason: header.Reason.String,
		RequestID: header.ID, ActorAccountID: actorAccountID,
	}
	if detail.ProposedIn.Valid {
		t := detail.ProposedIn.Time.UTC()
		in.NewIn = &t
	}
	if detail.ProposedOut.Valid {
		t := detail.ProposedOut.Time.UTC()
		in.NewOut = &t
	}
	return in
}

// wrapPortError keeps an *httpx.AppError of a port as it is and wraps any other error.
func wrapPortError(what string, err error) error {
	if err == nil {
		return nil
	}
	var app *httpx.AppError
	if errors.As(err, &app) {
		return app
	}
	return fmt.Errorf("permohonan: %s: %w", what, err)
}
