package attendance

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/attendance/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
)

var monthPattern = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])$`)

func openapiDate(t time.Time) contract.AttendanceDate { return openapi_types.Date{Time: t} }

// history is the own month of days (D2: one month, no paging). It reads only rows of the token employee (BR35, S05).
// One row for each date holds a line for each period. The employee sees two anomalies only: MISSING_CLOCK_OUT and
// BREAK_OVER (ui.md); both are computed from the record, as the status job computes them (BR19).
func (s *service) history(ctx context.Context, user auth.User, month string) (contract.ResponseAttendanceMyHistory, error) {
	emp, err := s.employeeOf(ctx, user)
	if err != nil {
		return contract.ResponseAttendanceMyHistory{}, err
	}
	now := s.now()
	if month == "" {
		month = civil(now, s.zone).Format("2006-01")
	}
	if !monthPattern.MatchString(month) {
		return contract.ResponseAttendanceMyHistory{}, errValidation("month_format", "Bulan harus berformat YYYY-MM", "month")
	}
	from, err := time.Parse("2006-01", month)
	if err != nil {
		return contract.ResponseAttendanceMyHistory{}, errValidation("month_format", "Bulan harus berformat YYYY-MM", "month")
	}
	cfg, err := s.loadSettings(ctx, s.pool, emp.id, civil(now, s.zone))
	if err != nil {
		return contract.ResponseAttendanceMyHistory{}, err
	}
	rows, err := store.New(s.pool).ListMyHistory(ctx, store.ListMyHistoryParams{
		EmployeeID: emp.id, FromDate: dateArg(from), UntilDate: dateArg(from.AddDate(0, 1, 0)),
	})
	if err != nil {
		return contract.ResponseAttendanceMyHistory{}, fmt.Errorf("attendance: read the history: %w", err)
	}
	out := contract.ResponseAttendanceMyHistory{Month: month, Days: []contract.AttendanceMyHistoryDay{}}
	for _, r := range rows {
		anomalies := []contract.AttendanceAnomalyKind{}
		if r.CloseReason.Valid || r.DailyStatus == string(contract.AttendanceDailyStatusMISSINGCLOCKOUT) {
			anomalies = append(anomalies, contract.AttendanceAnomalyKindMISSINGCLOCKOUT)
		}
		if int(r.BreakMinutes) > allowanceOf(r.PlannedBreakMinutes, cfg.BreakFallback) {
			anomalies = append(anomalies, contract.AttendanceAnomalyKindBREAKOVER)
		}
		period := contract.AttendanceMyHistoryPeriod{
			RecordId: r.ID, OccurrenceNo: int(r.OccurrenceNo), PlannedStartAt: contract.AttendanceInstant(r.PlannedStartAt.Time),
			PlannedEndAt: contract.AttendanceInstant(r.PlannedEndAt.Time), DailyStatus: contract.AttendanceDailyStatus(r.DailyStatus),
			OriginalInAt: instantPtrOut(r.OriginalInAt), OriginalOutAt: instantPtrOut(r.OriginalOutAt),
			EffectiveInAt: instantPtrOut(r.EffectiveInAt), EffectiveOutAt: instantPtrOut(r.EffectiveOutAt),
			LateMinutes: int(r.LateMinutes), EarlyLeaveMinutes: int(r.EarlyLeaveMinutes), BreakMinutes: int(r.BreakMinutes),
			Note: textPtrOut(r.Note), ClockInPunchId: textPtrOut(r.ClockInPunchID), ClockOutPunchId: textPtrOut(r.ClockOutPunchID),
			Anomalies: anomalies,
		}
		if n := len(out.Days); n > 0 && out.Days[n-1].WorkDate.Equal(r.WorkDate.Time) {
			out.Days[n-1].Periods = append(out.Days[n-1].Periods, period)
			continue
		}
		// The zone of the work location: the screen shows the times in it, never in the browser zone.
		zone := r.TimeZone
		out.Days = append(out.Days, contract.AttendanceMyHistoryDay{WorkDate: openapiDate(r.WorkDate.Time), TimeZone: &zone, Periods: []contract.AttendanceMyHistoryPeriod{period}})
	}
	return out, nil
}

// ownEvidence gives the owner the selfie URL and the point of one punch. A punch of another employee and a missing id give
// the same 404 (S05). The owner's opening writes no activity line (BR27, AC38). The URL lives 60 seconds (BR47).
func (s *service) ownEvidence(ctx context.Context, user auth.User, punchID string) (contract.ResponseAttendanceEvidence, error) {
	emp, err := s.employeeOf(ctx, user)
	if err != nil {
		return contract.ResponseAttendanceEvidence{}, err
	}
	row, err := store.New(s.pool).GetOwnPunchEvidence(ctx, store.GetOwnPunchEvidenceParams{ID: punchID, EmployeeID: emp.id})
	if errors.Is(err, pgx.ErrNoRows) {
		return contract.ResponseAttendanceEvidence{}, domainError(CodeNotFound, "Bukti absen tidak ditemukan")
	}
	if err != nil {
		return contract.ResponseAttendanceEvidence{}, fmt.Errorf("attendance: read the evidence: %w", err)
	}
	out := contract.ResponseAttendanceEvidence{Items: []contract.AttendanceEvidenceItem{}, Removed: row.EvidenceRemovedAt.Valid}
	if !row.SelfieKey.Valid || out.Removed {
		return out, nil
	}
	url, err := s.storage.PresignGet(ctx, row.SelfieKey.String, evidenceURLLife)
	if err != nil {
		return out, fmt.Errorf("attendance: presign the selfie: %w", err)
	}
	out.Items = append(out.Items, contract.AttendanceEvidenceItem{
		PunchId: row.ID, Kind: contract.AttendancePunchKind(row.Kind), SelfieUrl: url,
		SelfieUrlExpiresAt: contract.AttendanceInstant(s.now().Add(evidenceURLLife)),
		Latitude:           row.Latitude, Longitude: row.Longitude, PositionAt: contract.AttendanceInstant(row.PositionAt.Time),
	})
	return out, nil
}
