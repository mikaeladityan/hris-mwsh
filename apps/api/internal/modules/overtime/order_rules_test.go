package overtime

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

// Pure tests of the order rules (plan T55). They need no database: the service tests (order_service_test.go) prove the
// same rules end to end in CI.

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	return v
}

func jakarta(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("load zone: %v", err)
	}
	return loc
}

func appError(t *testing.T, err error, status int, code string) {
	t.Helper()
	var app *httpx.AppError
	if !errors.As(err, &app) || app.Status != status || (code != "" && app.Code != code) {
		t.Fatalf("error = %v, want %d %s", err, status, code)
	}
}

// BR1, data rule 1a: the work date is the local date of the window start in the zone of the work location.
func TestLocalDateOfWindowStart(t *testing.T) {
	zone := jakarta(t)
	// 2027-03-02 18:30 UTC is 2027-03-03 01:30 in Jakarta (UTC+7).
	got := localDate(mustTime(t, "2027-03-02T18:30:00Z"), zone)
	if got.Format(time.DateOnly) != "2027-03-03" {
		t.Fatalf("local date = %s, want 2027-03-03", got.Format(time.DateOnly))
	}
	if got.Location() != time.UTC || got.Hour() != 0 {
		t.Fatalf("a local date is a date value at 00:00 UTC, got %v", got)
	}
}

// BR1: the schedule check covers every date that the window touches and the day before its start.
func TestTouchedRangeIncludesTheDayBefore(t *testing.T) {
	zone := jakarta(t)
	// Sunday 23:00 to Monday 11:00 Jakarta = Sunday 16:00Z to Monday 04:00Z.
	from, to := touchedRange(mustTime(t, "2027-03-14T16:00:00Z"), mustTime(t, "2027-03-15T04:00:00Z"), zone)
	if from.Format(time.DateOnly) != "2027-03-13" || to.Format(time.DateOnly) != "2027-03-15" {
		t.Fatalf("range = %s..%s, want 2027-03-13..2027-03-15", from.Format(time.DateOnly), to.Format(time.DateOnly))
	}
}

// An end exactly at local midnight does not touch the next date.
func TestTouchedRangeEndAtMidnightStaysOnTheDay(t *testing.T) {
	zone := jakarta(t)
	// 18:00 to 24:00 Jakarta on 2027-03-02.
	from, to := touchedRange(mustTime(t, "2027-03-02T11:00:00Z"), mustTime(t, "2027-03-02T17:00:00Z"), zone)
	if from.Format(time.DateOnly) != "2027-03-01" || to.Format(time.DateOnly) != "2027-03-02" {
		t.Fatalf("range = %s..%s, want 2027-03-01..2027-03-02", from.Format(time.DateOnly), to.Format(time.DateOnly))
	}
}

func window(t *testing.T, start, end string) plannedwork.Window {
	t.Helper()
	return plannedwork.Window{StartsAt: mustTime(t, start), EndsAt: mustTime(t, end)}
}

// AC22: a window inside or partly inside a planned window is refused. 17:00 to 19:00 after a 09:00 to 17:00 shift is not.
func TestOverlapsPlannedWindow_AC22(t *testing.T) {
	days := []plannedwork.Day{{
		Status:  plannedwork.StatusPlanned,
		Windows: []plannedwork.Window{window(t, "2027-03-02T02:00:00Z", "2027-03-02T10:00:00Z")}, // 09:00 to 17:00 Jakarta
	}}
	cases := []struct {
		name       string
		start, end string
		want       bool
	}{
		{"fully inside", "2027-03-02T03:00:00Z", "2027-03-02T05:00:00Z", true},
		{"partly inside", "2027-03-02T09:00:00Z", "2027-03-02T12:00:00Z", true},
		{"after the shift", "2027-03-02T10:00:00Z", "2027-03-02T12:00:00Z", false},
		{"before the shift", "2027-03-02T00:00:00Z", "2027-03-02T02:00:00Z", false},
	}
	for _, c := range cases {
		got := overlapsPlannedWindow(days, mustTime(t, c.start), mustTime(t, c.end))
		if got != c.want {
			t.Errorf("%s: overlap = %v, want %v", c.name, got, c.want)
		}
	}
}

// AC29: a Monday shift from 09:00 stops an order that starts on Sunday and ends at 11:00 on Monday.
func TestOverlapsPlannedWindowSundayMonday_AC29(t *testing.T) {
	days := []plannedwork.Day{
		{Status: plannedwork.StatusDayOff},
		{Status: plannedwork.StatusPlanned, Windows: []plannedwork.Window{window(t, "2027-03-15T02:00:00Z", "2027-03-15T10:00:00Z")}},
	}
	if !overlapsPlannedWindow(days, mustTime(t, "2027-03-14T16:00:00Z"), mustTime(t, "2027-03-15T04:00:00Z")) {
		t.Fatal("Sunday 23:00 to Monday 11:00 must overlap Monday 09:00 to 11:00")
	}
	if overlapsPlannedWindow(days, mustTime(t, "2027-03-14T16:00:00Z"), mustTime(t, "2027-03-15T01:00:00Z")) {
		t.Fatal("Sunday 23:00 to Monday 08:00 must not overlap")
	}
}

// BR1: a shift of the day before can run past midnight into the window.
func TestOverlapsPlannedWindowDayBeforeShift(t *testing.T) {
	days := []plannedwork.Day{{
		Status:  plannedwork.StatusPlanned,
		Windows: []plannedwork.Window{window(t, "2027-03-01T15:00:00Z", "2027-03-01T23:00:00Z")}, // 22:00 to 06:00 Jakarta
	}}
	if !overlapsPlannedWindow(days, mustTime(t, "2027-03-01T22:00:00Z"), mustTime(t, "2027-03-02T01:00:00Z")) {
		t.Fatal("a window inside the night shift of the day before must overlap")
	}
}

// A window with no instants (no zone) cannot be compared and adds no overlap.
func TestOverlapsPlannedWindowIgnoresAWindowWithoutInstants(t *testing.T) {
	days := []plannedwork.Day{{Status: plannedwork.StatusPlanned, Windows: []plannedwork.Window{{LocalStart: "09:00", LocalEnd: "17:00"}}}}
	if overlapsPlannedWindow(days, mustTime(t, "2027-03-02T03:00:00Z"), mustTime(t, "2027-03-02T05:00:00Z")) {
		t.Fatal("a window without instants must not overlap")
	}
}

func TestDayTypeOf(t *testing.T) {
	cases := []struct {
		name string
		day  plannedwork.Day
		want string
	}{
		{"planned work", plannedwork.Day{Status: plannedwork.StatusPlanned}, DayTypeWorkday},
		{"weekly rest", plannedwork.Day{Status: plannedwork.StatusDayOff}, DayTypeWeeklyRest},
		{"calendar off", plannedwork.Day{Status: plannedwork.StatusDayOff, CalendarEntryIDs: []string{"c1"}}, DayTypePublicHoliday},
		{"half day with no overlap stays a rest day", plannedwork.Day{
			Status: plannedwork.StatusDayOff, Reason: plannedwork.ReasonHalfDayNoOverlap, CalendarEntryIDs: []string{"c1"}}, DayTypeWeeklyRest},
		{"holiday work on a calendar off day is planned work", plannedwork.Day{
			Status: plannedwork.StatusPlanned, HolidayWork: true, CalendarEntryIDs: []string{"c1"}}, DayTypeWorkday},
		{"no schedule keeps the caps", plannedwork.Day{Status: plannedwork.StatusNoScheduleMatch}, DayTypeWorkday},
	}
	for _, c := range cases {
		if got := dayTypeOf(c.day); got != c.want {
			t.Errorf("%s: day type = %s, want %s", c.name, got, c.want)
		}
	}
}

// A8: the week of a date runs from Monday to Sunday.
func TestWeekRange(t *testing.T) {
	cases := []struct{ date, from, to string }{
		{"2027-03-08", "2027-03-08", "2027-03-14"}, // Monday
		{"2027-03-14", "2027-03-08", "2027-03-14"}, // Sunday
		{"2027-03-10", "2027-03-08", "2027-03-14"},
	}
	for _, c := range cases {
		d, _ := time.Parse(time.DateOnly, c.date)
		from, to := weekRange(d)
		if from.Format(time.DateOnly) != c.from || to.Format(time.DateOnly) != c.to {
			t.Errorf("week of %s = %s..%s, want %s..%s", c.date, from.Format(time.DateOnly), to.Format(time.DateOnly), c.from, c.to)
		}
	}
}

// AC1, AC2, AC4, AC21, AC23, BR5, BR6.
func TestCheckCaps(t *testing.T) {
	const maxDay, maxWeek = 240, 1080
	cases := []struct {
		name                       string
		dayType                    string
		minutes, dayUsed, weekUsed int
		wantCode                   string
	}{
		{"240 minutes pass (AC1)", DayTypeWorkday, 240, 0, 0, ""},
		{"270 minutes break the day cap (AC1)", DayTypeWorkday, 270, 0, 0, CodeDailyLimit},
		{"second order of 180 breaks the day cap (AC21)", DayTypeWorkday, 180, 180, 180, CodeDailyLimit},
		{"1000 plus 80 reaches 1080 (AC2)", DayTypeWorkday, 80, 0, 1000, ""},
		{"1000 plus 90 breaks the week cap (AC2)", DayTypeWorkday, 90, 0, 1000, CodeWeeklyLimit},
		{"the day cap is tested first", DayTypeWorkday, 270, 0, 1000, CodeDailyLimit},
		{"weekly rest has no caps (AC4)", DayTypeWeeklyRest, 540, 9999, 9999, ""},
		{"public holiday has no caps", DayTypePublicHoliday, 1440, 9999, 9999, ""},
	}
	for _, c := range cases {
		err := checkCaps(c.dayType, c.minutes, c.dayUsed, c.weekUsed, maxDay, maxWeek)
		if c.wantCode == "" {
			if err != nil {
				t.Errorf("%s: unexpected error %v", c.name, err)
			}
			continue
		}
		appError(t, err, http.StatusUnprocessableEntity, c.wantCode)
	}
}

// AC3: the cap that the company lowered is the cap of the check.
func TestCheckCapsUsesTheSettingValue_AC3(t *testing.T) {
	if err := checkCaps(DayTypeWorkday, 200, 0, 0, 180, 1080); err == nil {
		t.Fatal("200 minutes over a lowered cap of 180 must be refused")
	}
}

func TestValidateWindow(t *testing.T) {
	start := mustTime(t, "2027-03-02T11:00:00Z")
	cases := []struct {
		name       string
		start, end time.Time
		wantErr    bool
	}{
		{"two hours", start, start.Add(2 * time.Hour), false},
		{"24 hours", start, start.Add(24 * time.Hour), false},
		{"more than 24 hours", start, start.Add(24*time.Hour + time.Minute), true},
		{"end equals start", start, start, true},
		{"end before start", start, start.Add(-time.Hour), true},
		{"seconds in the start", start.Add(30 * time.Second), start.Add(2 * time.Hour), true},
		{"seconds in the end", start, start.Add(2*time.Hour + time.Second), true},
	}
	for _, c := range cases {
		err := validateWindow(c.start, c.end)
		if (err != nil) != c.wantErr {
			t.Errorf("%s: error = %v, want error %v", c.name, err, c.wantErr)
		}
		if err != nil {
			appError(t, err, http.StatusUnprocessableEntity, "")
		}
	}
}

func TestValidateReasonAndCompensation(t *testing.T) {
	if err := validateReason("pendek"); err == nil {
		t.Error("a reason of 6 characters must be refused")
	}
	if err := validateReason(strings.Repeat("a", 1001)); err == nil {
		t.Error("a reason of 1001 characters must be refused")
	}
	if err := validateReason("Pekerjaan mendesak akhir bulan"); err != nil {
		t.Errorf("a valid reason: %v", err)
	}
	if err := validateCompensation(DayTypeWorkday, CompensationCompLeave); err == nil {
		t.Error("a workday order with COMP_LEAVE must be refused")
	}
	if err := validateCompensation(DayTypeWorkday, CompensationPay); err != nil {
		t.Errorf("a workday order with PAY: %v", err)
	}
	if err := validateCompensation(DayTypeWeeklyRest, CompensationCompLeave); err != nil {
		t.Errorf("a rest day order with COMP_LEAVE: %v", err)
	}
	if err := validateCompensation(DayTypeWeeklyRest, "MONEY"); err == nil {
		t.Error("an unknown compensation must be refused")
	}
}

// S11: the same body gives the same hash. A change of any field the client chooses gives another hash, the optional client
// work date included (tobo-r1-s12-F1). The space around the reason does not count.
func TestOrderRequestHash(t *testing.T) {
	a := orderRequest{EmployeeID: "e1", WindowStart: mustTime(t, "2027-03-02T11:00:00Z"), WindowEnd: mustTime(t, "2027-03-02T13:00:00Z"),
		Compensation: CompensationPay, Reason: "Pekerjaan mendesak akhir bulan"}
	b := a
	if a.hash() != b.hash() {
		t.Fatal("the same request must give the same hash")
	}
	day1, day2 := mustTime(t, "2027-03-02T00:00:00Z"), mustTime(t, "2027-03-03T00:00:00Z")
	withDate := func(d *time.Time) orderRequest { r := a; r.ClientWorkDate = d; return r }
	changes := map[string]orderRequest{
		"employee":     func() orderRequest { r := a; r.EmployeeID = "e2"; return r }(),
		"window start": func() orderRequest { r := a; r.WindowStart = r.WindowStart.Add(time.Minute); return r }(),
		"window end":   func() orderRequest { r := a; r.WindowEnd = r.WindowEnd.Add(time.Minute); return r }(),
		"compensation": func() orderRequest { r := a; r.Compensation = CompensationCompLeave; return r }(),
		"reason":       func() orderRequest { r := a; r.Reason = "Pekerjaan mendesak akhir pekan"; return r }(),
		"client date":  withDate(&day1),
	}
	for name, changed := range changes {
		if a.hash() == changed.hash() {
			t.Errorf("a change of the %s must give another hash", name)
		}
	}
	if withDate(&day1).hash() == withDate(&day2).hash() {
		t.Error("another client work date must give another hash")
	}
	sameDay := day1
	if withDate(&day1).hash() != withDate(&sameDay).hash() {
		t.Error("the same client work date must give the same hash")
	}
	c := a
	c.Reason = "  Pekerjaan mendesak akhir bulan  "
	if a.hash() != c.hash() {
		t.Fatal("the hash must ignore the space around the reason")
	}
}

var referenceShape = regexp.MustCompile(`^LMB-[0-9A-F]{8}$`)

// data.md: the reference is "LMB-" and eight hexadecimal digits. The format test does not compare two random values.
func TestNewOrderReferenceShape(t *testing.T) {
	ref, err := newOrderReference()
	if err != nil {
		t.Fatalf("reference: %v", err)
	}
	if !referenceShape.MatchString(ref) {
		t.Fatalf("reference = %q, want LMB- and 8 hexadecimal digits", ref)
	}
	if referenceShape.MatchString("LMB-zzzzzzzz") {
		t.Fatal("the shape check must refuse non-hexadecimal digits")
	}
}

func TestStepRowsOfAPlan(t *testing.T) {
	// covered in order_service_test.go (TestOrderCreate_AC1); this case fixes the due time rule of the first waiting step.
	now := mustTime(t, "2027-03-01T00:00:00Z")
	due := dueAt(now, 24)
	if !due.Equal(now.Add(24 * time.Hour)) {
		t.Fatalf("due = %v, want now + 24h", due)
	}
}
