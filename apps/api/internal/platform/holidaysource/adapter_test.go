package holidaysource

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func sample(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/google_id_holidays_sample.ics")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func day(date string, kind DayKind, name string) Day {
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		panic(err)
	}
	return Day{Date: d, Kind: kind, Name: name}
}

// event builds a VEVENT. A property is "NAME;PARAMS:VALUE".
func event(props ...string) string {
	return "BEGIN:VEVENT\n" + strings.Join(props, "\n") + "\nEND:VEVENT\n"
}

func calendarOf(events ...string) []byte {
	return []byte("BEGIN:VCALENDAR\nVERSION:2.0\n" + strings.Join(events, "") + "END:VCALENDAR\n")
}

func dayOff(date, summary string) string {
	return event("DTSTART;VALUE=DATE:"+date, "DESCRIPTION:Hari libur nasional", "SUMMARY:"+summary)
}

// C-AC34, BR23: the trimmed sample of the real file. A national holiday and a cuti bersama keep their kinds, a
// multi-day event gives one day per date (DTEND is exclusive), an observance and a nested alarm are dropped, folded
// lines and escapes are read, and only the requested years stay.
func TestParseReadsTheSampleOfTheRealFile(t *testing.T) {
	days, err := Parse(sample(t), []int{2026, 2027})
	if err != nil {
		t.Fatal(err)
	}

	want := []Day{
		day("2026-01-01", KindNational, "Hari Tahun Baru"),
		day("2026-02-16", KindCollectiveLeave, "Cuti Bersama Tahun Baru Imlek"),
		day("2026-03-20", KindCollectiveLeave, "Cuti Bersama Idul Fitri, dua hari"),
		day("2026-03-21", KindCollectiveLeave, "Cuti Bersama Idul Fitri, dua hari"),
		day("2026-03-21", KindNational, "Hari Raya Idul Fitri 1447 H (folded name)"),
		day("2027-03-11", KindNational, "Hari Raya Nyepi"),
	}
	if !reflect.DeepEqual(days, want) {
		t.Fatalf("days:\n got  %v\n want %v", days, want)
	}
}

// C-AC48: a date outside the requested years is dropped, and no year gives no day.
func TestParseKeepsOnlyTheRequestedYears(t *testing.T) {
	for name, tc := range map[string]struct {
		years []int
		want  []Day
	}{
		"2025 only":   {[]int{2025}, []Day{day("2025-12-25", KindNational, "Hari Raya Natal")}},
		"no year":     {nil, nil},
		"a year none": {[]int{2028}, nil},
	} {
		days, err := Parse(sample(t), tc.years)
		if err != nil || !reflect.DeepEqual(days, tc.want) {
			t.Errorf("%s: days = %v, err = %v, want %v", name, days, err, tc.want)
		}
	}
}

// RFC 5545: CRLF line ends give the same result as LF.
func TestParseReadsCRLFLineEnds(t *testing.T) {
	lf, err := Parse(sample(t), []int{2026, 2027})
	if err != nil {
		t.Fatal(err)
	}
	crlf, err := Parse([]byte(strings.ReplaceAll(string(sample(t)), "\n", "\r\n")), []int{2026, 2027})
	if err != nil || !reflect.DeepEqual(crlf, lf) {
		t.Fatalf("CRLF: days = %v, err = %v, want the LF result", crlf, err)
	}
}

// C-AC34: only the first line of the DESCRIPTION decides. An observance, an unknown first line, an empty
// description, and a cancelled event are not days off.
func TestParseDropsEverythingThatIsNotADayOff(t *testing.T) {
	data := calendarOf(
		dayOff("20260101", "Hari Tahun Baru"), // positive control
		event("DTSTART;VALUE=DATE:20260102", "DESCRIPTION:Perayaan", "SUMMARY:Perayaan"),
		event("DTSTART;VALUE=DATE:20260103", "DESCRIPTION:Hari libur lokal", "SUMMARY:Lokal"),
		event("DTSTART;VALUE=DATE:20260104", "SUMMARY:Tanpa deskripsi"),
		event("DTSTART;VALUE=DATE:20260105", "DESCRIPTION:Catatan\\nHari libur nasional", "SUMMARY:Baris kedua"),
		event("DTSTART;VALUE=DATE:20260106", "DESCRIPTION:Hari libur nasional", "STATUS:CANCELLED", "SUMMARY:Batal"),
	)

	days, err := Parse(data, []int{2026})

	if err != nil || len(days) != 1 || days[0].Name != "Hari Tahun Baru" {
		t.Fatalf("days = %v, err = %v, want only the first event", days, err)
	}
}

// BR23: a name that starts with "Cuti Bersama" is a collective leave; "cuti bersama" in the middle is not.
func TestParseMapsTheKindFromTheSummaryPrefix(t *testing.T) {
	days, err := Parse(calendarOf(
		dayOff("20260101", "Cuti Bersama Natal"),
		dayOff("20260102", "Libur setelah Cuti Bersama"),
	), []int{2026})
	if err != nil || len(days) != 2 {
		t.Fatalf("days = %v, err = %v", days, err)
	}
	if days[0].Kind != KindCollectiveLeave || days[1].Kind != KindNational {
		t.Fatalf("kinds = %s, %s, want COLLECTIVE_LEAVE then NATIONAL_HOLIDAY", days[0].Kind, days[1].Kind)
	}
}

// A year boundary: an event that crosses the new year gives each date to its own year.
func TestParseSplitsAnEventAcrossTheYearBoundary(t *testing.T) {
	data := calendarOf(event("DTSTART;VALUE=DATE:20261231", "DTEND;VALUE=DATE:20270102", "DESCRIPTION:Hari libur nasional", "SUMMARY:Tahun Baru"))

	days, err := Parse(data, []int{2027})

	if err != nil || len(days) != 1 || days[0].Date.Format(time.DateOnly) != "2027-01-01" {
		t.Fatalf("days = %v, err = %v, want only 2027-01-01", days, err)
	}
}

// One day and one kind appear once, even when the file repeats the event.
func TestParseDoesNotRepeatADay(t *testing.T) {
	data := calendarOf(dayOff("20260101", "Hari Tahun Baru"), dayOff("20260101", "Hari Tahun Baru"))

	days, err := Parse(data, []int{2026})

	if err != nil || len(days) != 1 {
		t.Fatalf("days = %v, err = %v, want 1", days, err)
	}
}

// DB: the name column holds 200 characters.
func TestParseCutsALongNameAtTheColumnLimit(t *testing.T) {
	days, err := Parse(calendarOf(dayOff("20260101", strings.Repeat("é", 300))), []int{2026})
	if err != nil || len(days) != 1 || len([]rune(days[0].Name)) != 200 {
		t.Fatalf("days = %v, err = %v, want a name of 200 characters", days, err)
	}
}

// C-AC48, BR30: a file with a wrong shape fails the whole parse. The first case is the positive control.
func TestParseRefusesAFileWithAWrongShape(t *testing.T) {
	for name, tc := range map[string]struct {
		data    []byte
		wantErr bool
	}{
		"a good file":             {calendarOf(dayOff("20260101", "Hari Tahun Baru")), false},
		"not a calendar":          {[]byte("<html>403 Forbidden</html>"), true},
		"empty body":              {nil, true},
		"an event not closed":     {[]byte("BEGIN:VCALENDAR\nBEGIN:VEVENT\nDTSTART;VALUE=DATE:20260101\n"), true},
		"a day off with no name":  {calendarOf(event("DTSTART;VALUE=DATE:20260101", "DESCRIPTION:Hari libur nasional")), true},
		"a date-time start":       {calendarOf(event("DTSTART:20260101T000000Z", "DESCRIPTION:Hari libur nasional", "SUMMARY:X")), true},
		"no start":                {calendarOf(event("DESCRIPTION:Hari libur nasional", "SUMMARY:X")), true},
		"a date that is not one":  {calendarOf(dayOff("20261340", "X")), true},
		"an end before the start": {calendarOf(event("DTSTART;VALUE=DATE:20260105", "DTEND;VALUE=DATE:20260105", "DESCRIPTION:Hari libur nasional", "SUMMARY:X")), true},
		"a span over 31 days":     {calendarOf(event("DTSTART;VALUE=DATE:20260101", "DTEND;VALUE=DATE:20260301", "DESCRIPTION:Hari libur nasional", "SUMMARY:X")), true},
		"a span of 31 days":       {calendarOf(event("DTSTART;VALUE=DATE:20260101", "DTEND;VALUE=DATE:20260201", "DESCRIPTION:Hari libur nasional", "SUMMARY:X")), false},
	} {
		_, err := Parse(tc.data, []int{2026})
		if tc.wantErr != (err != nil) || (tc.wantErr && !errors.Is(err, ErrShape)) {
			t.Errorf("%s: err = %v, wantErr %v", name, err, tc.wantErr)
		}
	}
}

// S23: the adapter does not expand a recurring event. A day off with RRULE, RDATE, or RECURRENCE-ID would lose its
// later occurrences, so the whole file fails and the old snapshot stays. An observance with RRULE is dropped as before.
func TestParseRefusesARecurringDayOff(t *testing.T) {
	for name, tc := range map[string]struct {
		data    []byte
		wantErr bool
	}{
		"RRULE":                 {calendarOf(event("DTSTART;VALUE=DATE:20260101", "RRULE:FREQ=YEARLY", "DESCRIPTION:Hari libur nasional", "SUMMARY:X")), true},
		"RDATE":                 {calendarOf(event("DTSTART;VALUE=DATE:20260101", "RDATE;VALUE=DATE:20270101", "DESCRIPTION:Hari libur nasional", "SUMMARY:X")), true},
		"RECURRENCE-ID":         {calendarOf(event("DTSTART;VALUE=DATE:20260101", "RECURRENCE-ID;VALUE=DATE:20260101", "DESCRIPTION:Hari libur nasional", "SUMMARY:X")), true},
		"an observance":         {calendarOf(event("DTSTART;VALUE=DATE:20260101", "RRULE:FREQ=YEARLY", "DESCRIPTION:Perayaan", "SUMMARY:X")), false},
		"a one-time day off":    {calendarOf(dayOff("20260101", "X")), false},
		"a cancelled recurring": {calendarOf(event("DTSTART;VALUE=DATE:20260101", "RRULE:FREQ=YEARLY", "STATUS:CANCELLED", "DESCRIPTION:Hari libur nasional", "SUMMARY:X")), false},
	} {
		_, err := Parse(tc.data, []int{2026})
		if tc.wantErr != (err != nil) || (tc.wantErr && !errors.Is(err, ErrShape)) {
			t.Errorf("%s: err = %v, wantErr %v", name, err, tc.wantErr)
		}
	}
}

// S23: a file cut after a complete event has no END:VCALENDAR. It fails, so a partial list is never stored.
func TestParseRefusesAFileWithNoCalendarEnd(t *testing.T) {
	cut := []byte("BEGIN:VCALENDAR\nVERSION:2.0\n" + dayOff("20260101", "Hari Tahun Baru"))

	if _, err := Parse(cut, []int{2026}); !errors.Is(err, ErrShape) {
		t.Fatalf("err = %v, want ErrShape", err)
	}
	if _, err := Parse(sample(t), []int{2026}); err != nil {
		t.Fatalf("the sample with its end: err = %v, want a pass", err)
	}
}

// C-AC48: more than 100 days in one year is a wrong file. 100 days pass.
func TestParseRefusesMoreThan100DaysInAYear(t *testing.T) {
	build := func(n int) []byte {
		var events []string
		for i := 0; i < n; i++ {
			d := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i)
			events = append(events, dayOff(d.Format("20060102"), fmt.Sprintf("Hari %d", i)))
		}
		return calendarOf(events...)
	}

	if days, err := Parse(build(100), []int{2026}); err != nil || len(days) != 100 {
		t.Fatalf("100 days: len = %d, err = %v, want a pass", len(days), err)
	}
	if _, err := Parse(build(101), []int{2026}); !errors.Is(err, ErrShape) {
		t.Fatalf("101 days: err = %v, want ErrShape", err)
	}
	if days, err := Parse(build(101), []int{2027}); err != nil || len(days) != 0 {
		t.Fatalf("101 days in a year that nobody asked for: len = %d, err = %v, want a pass", len(days), err)
	}
}

func TestUnescapeText(t *testing.T) {
	for in, want := range map[string]string{
		`a\, b\; c`:   "a, b; c",
		`one\ntwo`:    "one\ntwo",
		`one\Ntwo`:    "one\ntwo",
		`back\\slash`: `back\slash`,
		`plain`:       "plain",
		`end\`:        `end\`,
	} {
		if got := unescapeText(in); got != want {
			t.Errorf("unescapeText(%q) = %q, want %q", in, got, want)
		}
	}
}
