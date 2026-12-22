package holidaysource

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// DayKind is the kind of a source day. The values equal the enum calendar_day_kind of the database.
type DayKind string

const (
	// KindNational is a national holiday. The calendar day type is HOLIDAY_NATIONAL (BR23).
	KindNational DayKind = "NATIONAL_HOLIDAY"
	// KindCollectiveLeave is a cuti bersama. The calendar day type is COLLECTIVE_LEAVE (BR23).
	KindCollectiveLeave DayKind = "COLLECTIVE_LEAVE"
)

// Day is one day that the source lists as a day off.
type Day struct {
	Date time.Time // the date at 00:00 UTC
	Kind DayKind
	Name string
}

// ErrShape means the file is not what the adapter expects. The whole run fails and the old snapshot stays (BR30).
var ErrShape = errors.New("holidaysource: the file does not have the expected shape")

const (
	// maxDaysPerYear is the most days that one year may hold. More is a sign of a wrong file.
	maxDaysPerYear = 100
	// maxSpanDays is the longest span of one event.
	maxSpanDays  = 31
	maxNameRunes = 200
	// nationalMarker is the first line of the DESCRIPTION of a day off. An observance has "Perayaan" and is not a day off.
	nationalMarker = "Hari libur nasional"
	// collectivePrefix starts the SUMMARY of a cuti bersama.
	collectivePrefix = "Cuti Bersama"
)

// Parse reads an ICS calendar and returns the days off of the requested years, sorted by date, kind, and name. It
// keeps an event only when the first line of its DESCRIPTION is "Hari libur nasional". A SUMMARY that starts with
// "Cuti Bersama" is a collective leave; any other is a national holiday. An event of several days gives one day
// for each date (DTEND is exclusive). Other events and dates outside the years are dropped.
func Parse(data []byte, years []int) ([]Day, error) {
	wanted := make(map[int]bool, len(years))
	for _, y := range years {
		wanted[y] = true
	}
	lines := unfold(string(data))
	if len(lines) == 0 || !strings.EqualFold(strings.TrimSpace(lines[0]), "BEGIN:VCALENDAR") {
		return nil, fmt.Errorf("%w: no VCALENDAR", ErrShape)
	}

	var (
		days    []Day
		seen    = map[string]bool{}
		perYear = map[int]int{}
		event   map[string]property
		nested  int
		closed  bool
	)
	for _, line := range lines[1:] {
		if line == "" {
			continue
		}
		p := splitProperty(line)
		switch {
		case event == nil:
			if p.name == "BEGIN" && strings.EqualFold(p.value, "VEVENT") {
				event, nested = map[string]property{}, 0
			}
			if p.name == "END" && strings.EqualFold(p.value, "VCALENDAR") {
				closed = true
			}
		case p.name == "BEGIN":
			nested++
		case p.name == "END" && nested > 0:
			nested--
		case p.name == "END" && strings.EqualFold(p.value, "VEVENT"):
			expanded, err := readEvent(event, wanted)
			event = nil
			if err != nil {
				return nil, err
			}
			for _, d := range expanded {
				key := d.Date.Format(time.DateOnly) + "|" + string(d.Kind)
				if seen[key] {
					continue
				}
				seen[key] = true
				if perYear[d.Date.Year()]++; perYear[d.Date.Year()] > maxDaysPerYear {
					return nil, fmt.Errorf("%w: more than %d days in %d", ErrShape, maxDaysPerYear, d.Date.Year())
				}
				days = append(days, d)
			}
		case nested == 0:
			event[p.name] = p
		}
	}
	if event != nil {
		return nil, fmt.Errorf("%w: an event is not closed", ErrShape)
	}
	if !closed {
		return nil, fmt.Errorf("%w: no END:VCALENDAR, the file may be cut", ErrShape)
	}
	sort.Slice(days, func(i, j int) bool {
		if !days[i].Date.Equal(days[j].Date) {
			return days[i].Date.Before(days[j].Date)
		}
		if days[i].Kind != days[j].Kind {
			return days[i].Kind < days[j].Kind
		}
		return days[i].Name < days[j].Name
	})
	return days, nil
}

// readEvent returns the days of one VEVENT that fall in the wanted years. It returns none for an event that is not a day off.
func readEvent(event map[string]property, wanted map[int]bool) ([]Day, error) {
	if strings.EqualFold(strings.TrimSpace(event["STATUS"].value), "CANCELLED") {
		return nil, nil
	}
	first, _, _ := strings.Cut(unescapeText(event["DESCRIPTION"].value), "\n")
	if strings.TrimSpace(first) != nationalMarker {
		return nil, nil
	}
	name := strings.TrimSpace(unescapeText(event["SUMMARY"].value))
	if name == "" {
		return nil, fmt.Errorf("%w: a day off has no SUMMARY", ErrShape)
	}
	for _, recurring := range []string{"RRULE", "RDATE", "RECURRENCE-ID"} {
		if _, ok := event[recurring]; ok {
			// The adapter does not expand a recurrence: later occurrences would be lost without a sign (S23).
			return nil, fmt.Errorf("%w: a day off has %s", ErrShape, recurring)
		}
	}
	name = truncateRunes(name, maxNameRunes)
	start, err := readDate(event["DTSTART"])
	if err != nil {
		return nil, err
	}
	end := start.AddDate(0, 0, 1)
	if p, ok := event["DTEND"]; ok {
		if end, err = readDate(p); err != nil {
			return nil, err
		}
	}
	if !end.After(start) || end.Sub(start) > maxSpanDays*24*time.Hour {
		return nil, fmt.Errorf("%w: the span of %q is not valid", ErrShape, name)
	}
	kind := KindNational
	if strings.HasPrefix(name, collectivePrefix) {
		kind = KindCollectiveLeave
	}
	var out []Day
	for d := start; d.Before(end); d = d.AddDate(0, 0, 1) {
		if wanted[d.Year()] {
			out = append(out, Day{Date: d, Kind: kind, Name: name})
		}
	}
	return out, nil
}

// readDate reads a DTSTART or DTEND with VALUE=DATE and a value of the form YYYYMMDD.
func readDate(p property) (time.Time, error) {
	if p.name == "" || !strings.Contains(strings.ToUpper(p.params), "VALUE=DATE") || len(p.value) != 8 {
		return time.Time{}, fmt.Errorf("%w: a date is missing or is not a whole day", ErrShape)
	}
	d, err := time.Parse("20060102", p.value)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: date %q", ErrShape, p.value)
	}
	return d, nil
}

// property is one content line: NAME;PARAMS:VALUE.
type property struct {
	name   string
	params string
	value  string
}

// splitProperty splits a content line. The first colon outside a quoted parameter ends the name and the parameters.
func splitProperty(line string) property {
	inQuote, cut := false, -1
	for i := 0; i < len(line) && cut < 0; i++ {
		switch line[i] {
		case '"':
			inQuote = !inQuote
		case ':':
			if !inQuote {
				cut = i
			}
		}
	}
	if cut < 0 {
		return property{name: strings.ToUpper(strings.TrimSpace(line))}
	}
	head, value := line[:cut], line[cut+1:]
	name, params, _ := strings.Cut(head, ";")
	return property{name: strings.ToUpper(strings.TrimSpace(name)), params: params, value: value}
}

// unfold joins the folded lines (RFC 5545 §3.1): a line that starts with a space or a tab continues the line before.
func unfold(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")) && len(out) > 0 {
			out[len(out)-1] += line[1:]
			continue
		}
		out = append(out, line)
	}
	return out
}

// unescapeText reverses the TEXT escapes: \n, \N, \, \; and \\.
func unescapeText(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 'n', 'N':
			b.WriteByte('\n')
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max])
}
