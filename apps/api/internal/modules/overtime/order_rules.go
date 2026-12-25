package overtime

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

// The pure rules of an order (plan T55, docs/modules/overtime/README.md BR1, BR5, BR6). No function here reads the
// database or the clock, so the preview and the create call share one set of rules and each rule has a table test.

// The enums of the order columns. The CHECK lists of 00048_overtime.sql own the values (data.md → Enums).
const (
	DayTypeWorkday       = "WORKDAY"
	DayTypeWeeklyRest    = "WEEKLY_REST"
	DayTypePublicHoliday = "PUBLIC_HOLIDAY"

	CompensationPay       = "PAY"
	CompensationCompLeave = "COMP_LEAVE"
)

// Bounds of the order columns. They mirror CHECK constraints of 00048_overtime.sql and are no business value.
const (
	reasonMinRunes = 10
	reasonMaxRunes = 1000
	maxWindow      = 24 * time.Hour
)

// fieldIssue builds the 422 of one invalid field.
func fieldIssue(field, message string) error {
	return httpx.Validation("Validasi gagal", []httpx.Issue{{Code: "custom", Path: []any{field}, Message: message}})
}

// ruleError is a 422 with one machine code of api.md → Error cases.
func ruleError(code, message string) *httpx.AppError {
	return &httpx.AppError{Status: http.StatusUnprocessableEntity, Class: "ValidationError", Code: code, Message: message}
}

// localDate returns the local date of the instant in the zone, as a date value at 00:00 UTC.
func localDate(t time.Time, zone *time.Location) time.Time {
	y, m, d := t.In(zone).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// touchedRange returns the dates that the schedule check reads: the day before the local date of the start (a shift can
// run past midnight into the window) through the local date of the last minute of the window (BR1, AC29).
func touchedRange(start, end time.Time, zone *time.Location) (from, to time.Time) {
	from = localDate(start, zone).AddDate(0, 0, -1)
	to = localDate(end.Add(-time.Minute), zone)
	return from, to
}

// overlapsPlannedWindow is true when the window [start, end) overlaps any planned work window of the days. A window with
// no instants (the employee has no zone on that date) cannot be compared and adds no overlap.
func overlapsPlannedWindow(days []plannedwork.Day, start, end time.Time) bool {
	for _, day := range days {
		for _, w := range day.Windows {
			if w.StartsAt.IsZero() || w.EndsAt.IsZero() {
				continue
			}
			if w.StartsAt.Before(end) && w.EndsAt.After(start) {
				return true
			}
		}
	}
	return false
}

// dayTypeOf derives the day type of the work date from the planned work of that date (BR1). A date with planned work is a
// WORKDAY, also a calendar OFF date that a roster entry works. A day off with a calendar entry is a PUBLIC_HOLIDAY, except
// a half day with no overlap, which stays a weekly rest day. Any other status (no schedule) answers WORKDAY, so the caps
// of BR5 apply: the safe reading when the rest-day rule cannot be proved.
func dayTypeOf(day plannedwork.Day) string {
	if day.Status != plannedwork.StatusDayOff {
		return DayTypeWorkday
	}
	if len(day.CalendarEntryIDs) > 0 && day.Reason != plannedwork.ReasonHalfDayNoOverlap {
		return DayTypePublicHoliday
	}
	return DayTypeWeeklyRest
}

// weekRange returns the Monday and the Sunday of the week of the date (ASSUMPTION A8).
func weekRange(date time.Time) (from, to time.Time) {
	offset := (int(date.Weekday()) + 6) % 7 // Monday is 0
	from = time.Date(date.Year(), date.Month(), date.Day()-offset, 0, 0, 0, 0, time.UTC)
	return from, from.AddDate(0, 0, 6)
}

// checkCaps applies BR5 and BR6. dayUsed and weekUsed are the minutes of the other live WORKDAY orders of the date and of
// the week. A rest-day or holiday order has no cap. The day cap is tested before the week cap.
func checkCaps(dayType string, minutes, dayUsed, weekUsed, maxDay, maxWeek int) error {
	if dayType != DayTypeWorkday {
		return nil
	}
	if dayUsed+minutes > maxDay {
		return ruleError(CodeDailyLimit, fmt.Sprintf("Lembur hari kerja melebihi batas %d menit per hari", maxDay))
	}
	if weekUsed+minutes > maxWeek {
		return ruleError(CodeWeeklyLimit, fmt.Sprintf("Lembur hari kerja melebihi batas %d menit per minggu", maxWeek))
	}
	return nil
}

// validateWindow checks the window against the CHECKs of the table: whole minutes, end after start, at most 24 hours (BR1, BR6).
func validateWindow(start, end time.Time) error {
	if !start.Truncate(time.Minute).Equal(start) {
		return fieldIssue("window_start", "Waktu mulai harus dalam menit penuh")
	}
	if !end.Truncate(time.Minute).Equal(end) {
		return fieldIssue("window_end", "Waktu selesai harus dalam menit penuh")
	}
	if !end.After(start) {
		return fieldIssue("window_end", "Waktu selesai harus setelah waktu mulai")
	}
	if end.Sub(start) > maxWindow {
		return fieldIssue("window_end", "Jendela lembur paling lama 24 jam")
	}
	return nil
}

func validateReason(reason string) error {
	if n := utf8.RuneCountInString(reason); n < reasonMinRunes || n > reasonMaxRunes {
		return fieldIssue("reason", fmt.Sprintf("Alasan harus %d sampai %d karakter", reasonMinRunes, reasonMaxRunes))
	}
	return nil
}

// validateCompensation applies BR1: a workday order is paid, a rest-day or holiday order may take compensatory leave.
func validateCompensation(dayType, compensation string) error {
	switch compensation {
	case CompensationPay:
		return nil
	case CompensationCompLeave:
		if dayType == DayTypeWorkday {
			return fieldIssue("compensation", "Lembur hari kerja hanya dapat dibayar")
		}
		return nil
	}
	return fieldIssue("compensation", "Jenis kompensasi tidak dikenal")
}

// orderRequest is the body that the preview and the create call share, after the server read it. The work date, the day
// type, and the creator are not in it: the server derives them (AB8).
type orderRequest struct {
	EmployeeID   string
	WindowStart  time.Time
	WindowEnd    time.Time
	Compensation string
	Reason       string
	// ClientWorkDate is the optional work_date of the body. It must equal the derived date (WORK_DATE_MISMATCH).
	ClientWorkDate *time.Time
}

// hash is the request hash of the idempotency check (S11). It holds what the client chooses, not what the server derives.
// The optional client work date is part of it: the check runs before the date check, so a changed date under the same key
// must give 409, not the first result. A date that the client did not send is the marker "-".
func (r orderRequest) hash() string {
	clientDate := "-"
	if r.ClientWorkDate != nil {
		clientDate = r.ClientWorkDate.Format(time.DateOnly)
	}
	sum := sha256.Sum256([]byte(strings.Join([]string{
		r.EmployeeID, r.WindowStart.UTC().Format(time.RFC3339), r.WindowEnd.UTC().Format(time.RFC3339),
		r.Compensation, strings.TrimSpace(r.Reason), clientDate,
	}, "\x1f")))
	return hex.EncodeToString(sum[:])
}

// trimReason removes the space around the reason, so the length rule and the hash see the same text.
func trimReason(reason string) string { return strings.TrimSpace(reason) }

// newOrderReference returns "LMB-" and eight hex digits. The unique key of the column decides a clash (ErrReferenceTaken).
func newOrderReference() (string, error) {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("overtime: order reference: %w", err)
	}
	return "LMB-" + strings.ToUpper(hex.EncodeToString(b[:])), nil
}

// dueAt is the due time of a step that becomes current: the time limit of the step counts from the moment it opens.
func dueAt(now time.Time, limitHours int) time.Time {
	return now.Add(time.Duration(limitHours) * time.Hour)
}
