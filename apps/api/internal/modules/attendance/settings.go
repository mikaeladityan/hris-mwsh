package attendance

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	dbstore "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// Flag actions of BR40.
const (
	actionFlag   = "FLAG"
	actionRefuse = "REFUSE"
)

// attendanceSettings are the nine Settings values of BR30, read through the Settings reader for one employee on one date
// (AC41: no other code reads them, and no first value lives here).
type attendanceSettings struct {
	WindowBefore      time.Duration
	NotClockedInAfter time.Duration
	LateTolerance     int
	EarlyTolerance    int
	BreakFallback     int
	CutoffAfterEnd    time.Duration
	DeadlineDays      int
	RetentionMonths   int
	MaxAccuracy       float64
	FlagAction        map[string]string
}

func (a attendanceSettings) cutoff() cutoffParams {
	return cutoffParams{WindowBefore: a.WindowBefore, AfterEnd: a.CutoffAfterEnd}
}

// loadSettings reads the nine keys. A key with no value is an error: the reader never answers with a value from code.
func (s *service) loadSettings(ctx context.Context, db dbstore.DBTX, employeeID string, date time.Time) (attendanceSettings, error) {
	subject, err := settings.SubjectOf(ctx, db, s.Placement, employeeID, date)
	if err != nil {
		return attendanceSettings{}, err
	}
	integer := func(key settings.Key) (int, error) {
		res, err := s.Settings.Resolve(ctx, db, key, subject, date)
		if err != nil {
			return 0, fmt.Errorf("attendance: read %s: %w", key, err)
		}
		var n int
		if err := json.Unmarshal(res.Value, &n); err != nil {
			return 0, fmt.Errorf("attendance: value of %s: %w", key, err)
		}
		return n, nil
	}
	var out attendanceSettings
	var before, cutoffHours, accuracy, notClockedIn int
	for _, r := range []struct {
		key settings.Key
		dst *int
	}{
		{hrsettings.KeyAttendanceClockInWindowBeforeMinutes, &before},
		{hrsettings.KeyAttendanceNotClockedInAfterMinutes, &notClockedIn},
		{hrsettings.KeyAttendanceLateToleranceMinutes, &out.LateTolerance},
		{hrsettings.KeyAttendanceEarlyLeaveToleranceMinutes, &out.EarlyTolerance},
		{hrsettings.KeyAttendanceBreakFallbackAllowanceMinutes, &out.BreakFallback},
		{hrsettings.KeyAttendanceClockOutCutoffHoursAfterEnd, &cutoffHours},
		{hrsettings.KeyAttendanceRequestDeadlineDays, &out.DeadlineDays},
		{hrsettings.KeyAttendanceEvidenceRetentionMonths, &out.RetentionMonths},
		{hrsettings.KeyAttendanceGPSMaxAccuracyMeters, &accuracy},
	} {
		n, err := integer(r.key)
		if err != nil {
			return attendanceSettings{}, err
		}
		*r.dst = n
	}
	out.WindowBefore = time.Duration(before) * time.Minute
	out.NotClockedInAfter = time.Duration(notClockedIn) * time.Minute
	out.CutoffAfterEnd = time.Duration(cutoffHours) * time.Hour
	out.MaxAccuracy = float64(accuracy)

	res, err := s.Settings.Resolve(ctx, db, hrsettings.KeyAttendanceFlagAction, subject, date)
	if err != nil {
		return attendanceSettings{}, fmt.Errorf("attendance: read %s: %w", hrsettings.KeyAttendanceFlagAction, err)
	}
	if err := json.Unmarshal(res.Value, &out.FlagAction); err != nil {
		return attendanceSettings{}, fmt.Errorf("attendance: value of %s: %w", hrsettings.KeyAttendanceFlagAction, err)
	}
	return out, nil
}
