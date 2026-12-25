package schedule

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// The day change applier (docs/modules/schedule/delta-time-off.md §1, §2). permohonan calls it inside the approval
// transaction through timeoffports.DayChangeApplier. The caller owns the transaction, so a failure here rolls back
// the approval.

const (
	codeDayPassed          = "DAY_PASSED"
	codeRosterEntryExists  = "ROSTER_ENTRY_EXISTS"
	codeDayExceptionExists = "DAY_EXCEPTION_EXISTS"
	codePatternNotAllowed  = "PATTERN_NOT_ALLOWED"

	dayExceptionDayOff      = "DAY_OFF"
	dayExceptionCustomHours = "CUSTOM_HOURS"
	maxExceptionReason      = 500

	dayChangeNoticeTitle = "Jadwal berubah"
	dayChangeNoticeLink  = "/me/schedule"
)

// DayChangeApplier returns the implementation of timeoffports.DayChangeApplier on this service. internal/app binds it
// in place of timeoffports.UnwiredDayChangeApplier.
func (s *Service) DayChangeApplier() timeoffports.DayChangeApplier { return dayChangeApplier{s} }

type dayChangeApplier struct{ s *Service }

var _ timeoffports.DayChangeApplier = dayChangeApplier{}

// Apply writes the exception of one day. It takes the exclusive employee lock first, so a clock-in of the employee
// waits (BR34). The same (RequestID, WorkDate) returns the first exception id, also when that row is cancelled, and
// writes nothing more. A new exception passes four checks: the date has not passed, no roster entry covers the date,
// no live exception covers it, and no attendance exists. It then writes the row, one notice, and one activity line.
func (a dayChangeApplier) Apply(ctx context.Context, tx timeoffports.DBTX, in timeoffports.DayChangeInput) (string, error) {
	s := a.s
	custom, err := dayChangeHours(in)
	if err != nil {
		return "", err
	}
	day := dayOf(in.WorkDate)
	if err := plannedwork.LockEmployeeExclusive(ctx, tx, in.EmployeeID); err != nil {
		return "", err
	}
	q := store.New(tx)
	first, err := q.GetDayExceptionByRequest(ctx, store.GetDayExceptionByRequestParams{RequestID: in.RequestID, WorkDate: pgDate(day)})
	if err == nil {
		return first, nil
	}
	if !isNoRows(err) {
		return "", fmt.Errorf("read day exception of request: %w", err)
	}

	planned, err := s.planned.ResolveWork(ctx, tx, in.EmployeeID, day)
	if errors.Is(err, plannedwork.ErrEmployeeNotFound) {
		return "", httpx.NotFound("Karyawan tidak ditemukan", "")
	}
	if err != nil {
		return "", fmt.Errorf("resolve planned work: %w", err)
	}
	zone := s.zone
	if planned.TimeZone != "" {
		if loc, err := time.LoadLocation(planned.TimeZone); err == nil {
			zone = loc
		}
	}
	if day.Before(dayOf(s.now().In(zone))) {
		return "", unprocessable("Tanggal sudah lewat", codeDayPassed, nil)
	}
	if planned.RosterEntryID != "" {
		return "", unprocessable("Karyawan punya entri roster pada tanggal ini", codeRosterEntryExists, nil)
	}
	// A SHIFT pattern with no approved roster entry is NO_SCHEDULE_MATCH (AC47). The employee changed to SHIFT after the
	// request was made, and a day change is only for FIXED and FLEXIBLE patterns (BR19).
	if planned.Kind == plannedwork.KindShift {
		return "", unprocessable("Pola jadwal karyawan tidak mengizinkan perubahan hari kerja", codePatternNotAllowed, nil)
	}
	if planned.ExceptionID != "" {
		return "", dayExceptionExists()
	}
	have, err := s.attendance.WithAttendance(ctx, tx, []plannedwork.EmployeeDate{{EmployeeID: in.EmployeeID, Date: day}})
	if err != nil {
		return "", fmt.Errorf("check attendance: %w", err)
	}
	if have[plannedwork.EmployeeDate{EmployeeID: in.EmployeeID, Date: day}] {
		return "", unprocessable("Karyawan sudah punya absensi pada tanggal ini", codeAttendanceExists, nil)
	}

	id, err := q.InsertDayException(ctx, store.InsertDayExceptionParams{
		EmployeeID: in.EmployeeID, WorkDate: pgDate(day), Kind: in.Kind,
		CustomStart: custom.start, CustomEnd: custom.end,
		Reason: in.Reason, RequestID: in.RequestID, CreatedByAccountID: in.ActorAccountID,
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation {
		return "", dayExceptionExists()
	}
	if err != nil {
		return "", fmt.Errorf("insert day exception: %w", err)
	}
	if err := s.notifyDayChange(ctx, tx, q, in.EmployeeID); err != nil {
		return "", err
	}
	line := fmt.Sprintf("Perubahan hari kerja karyawan %s tanggal %s: %s (permohonan %s)", in.EmployeeID, day.Format(time.DateOnly), in.Kind, in.RequestID)
	if err := s.activity.LogTx(ctx, tx, activity.Create, line); err != nil {
		return "", err
	}
	return id, nil
}

// Remove cancels the live exceptions of a request on the given dates. A date with no live row is skipped, so a
// second call, or a call after a cancellation, changes nothing and writes no activity line.
func (a dayChangeApplier) Remove(ctx context.Context, tx timeoffports.DBTX, requestID string, dates []time.Time, actorAccountID string) error {
	s := a.s
	if len(dates) == 0 {
		return nil
	}
	days := make([]pgtype.Date, 0, len(dates))
	for _, d := range dates {
		days = append(days, pgDate(dayOf(d)))
	}
	q := store.New(tx)
	live, err := q.ListLiveDayExceptionsOfRequest(ctx, store.ListLiveDayExceptionsOfRequestParams{RequestID: requestID, WorkDates: days})
	if err != nil {
		return fmt.Errorf("list day exceptions of request: %w", err)
	}
	if len(live) == 0 {
		return nil
	}
	employees := make([]string, 0, len(live))
	for _, r := range live {
		employees = append(employees, r.EmployeeID)
	}
	if err := plannedwork.LockEmployeesExclusive(ctx, tx, employees); err != nil {
		return err
	}
	ids := make([]string, 0, len(live))
	for _, r := range live {
		ids = append(ids, r.ID)
	}
	// The rows are read again by the UPDATE condition, so a row that another writer cancelled meanwhile is skipped.
	cancelled, err := q.CancelDayExceptions(ctx, store.CancelDayExceptionsParams{ActorAccountID: actorAccountID, Ids: ids})
	if err != nil {
		return fmt.Errorf("cancel day exceptions: %w", err)
	}
	if len(cancelled) == 0 {
		return nil
	}
	line := fmt.Sprintf("Perubahan hari kerja dibatalkan untuk %d tanggal (permohonan %s)", len(cancelled), requestID)
	return s.activity.LogTx(ctx, tx, activity.Update, line)
}

// notifyDayChange writes the notice "Jadwal berubah" for the employee. An employee with no account gets none.
func (s *Service) notifyDayChange(ctx context.Context, tx timeoffports.DBTX, q *store.Queries, employeeID string) error {
	rows, err := q.ListEmployeeAccounts(ctx, []string{employeeID})
	if err != nil {
		return fmt.Errorf("list employee accounts: %w", err)
	}
	accounts := make([]string, 0, len(rows))
	for _, r := range rows {
		accounts = append(accounts, r.String)
	}
	body := "Hari kerja Anda berubah karena permohonan yang disetujui. Buka jadwal untuk melihat."
	return notify.Insert(ctx, tx, accounts, dayChangeNoticeTitle, body, dayChangeNoticeLink)
}

func dayExceptionExists() *httpx.AppError {
	return httpx.Conflict("Tanggal ini sudah punya perubahan hari kerja", codeDayExceptionExists, nil)
}

type dayChangeTimes struct{ start, end pgtype.Time }

// dayChangeHours checks the input against the CHECK of the table and returns the two local times. A day off has no
// hours. Custom hours have both, and the two differ (an overnight span is allowed).
func dayChangeHours(in timeoffports.DayChangeInput) (dayChangeTimes, error) {
	if in.EmployeeID == "" || in.RequestID == "" || in.ActorAccountID == "" {
		return dayChangeTimes{}, invalid("request_id", "Karyawan, permohonan, dan pelaku wajib diisi")
	}
	if n := len([]rune(in.Reason)); n < 1 || n > maxExceptionReason {
		return dayChangeTimes{}, invalid("reason", "Alasan wajib diisi, paling banyak 500 karakter")
	}
	switch in.Kind {
	case dayExceptionDayOff:
		if in.CustomStart != nil || in.CustomEnd != nil {
			return dayChangeTimes{}, invalid("custom_start", "Hari libur tidak punya jam kerja")
		}
		return dayChangeTimes{}, nil
	case dayExceptionCustomHours:
		if in.CustomStart == nil || in.CustomEnd == nil {
			return dayChangeTimes{}, invalid("custom_start", "Jam mulai dan jam selesai wajib diisi")
		}
		start, end := clockOf(*in.CustomStart), clockOf(*in.CustomEnd)
		if start == end {
			return dayChangeTimes{}, invalid("custom_end", "Jam selesai harus berbeda dari jam mulai")
		}
		return dayChangeTimes{start: pgClock(start), end: pgClock(end)}, nil
	}
	return dayChangeTimes{}, invalid("kind", "Jenis perubahan tidak dikenal")
}

// clockOf is the local time of day of t in minutes after midnight. The date and the zone of t do not count.
func clockOf(t time.Time) int { return t.Hour()*minutesPerHour + t.Minute() }

func pgClock(minutes int) pgtype.Time {
	return pgtype.Time{Microseconds: int64(minutes) * microsecondsPerMinute, Valid: true}
}

const minutesPerHour = 60
