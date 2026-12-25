package notify

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// This file holds the pure rules of quiet hours (BR49 to BR54, BR59). It reads no database and no clock:
// the send worker passes the time of the run. `platform/` imports no module (A08).

// maxZoneNameLength is the longest time zone name that the catalog schema and the form accept.
const maxZoneNameLength = 64

// zoneNamePattern is the pattern of the catalog schema and of the form schema (BR50): an IANA name with
// or without an area, which may hold digits, so `UTC` and `EST5EDT` are valid.
var zoneNamePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_+-]*(/[A-Za-z0-9_+-]+)*$`)

// timeOfDayPattern is the 24-hour `HH:MM` text of `start` and `end` (A21).
var timeOfDayPattern = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

const minutesPerDay = 24 * 60

// QuietHours is the value of the Settings parameter `notification.quiet_hours`. Build it with
// ParseQuietHours: only a parsed value has a loaded zone.
type QuietHours struct {
	Enabled  bool
	Start    string
	End      string
	TimeZone string

	startMinute int
	endMinute   int
	zone        *time.Location
}

type quietHoursJSON struct {
	Enabled  *bool   `json:"enabled"`
	Start    *string `json:"start"`
	End      *string `json:"end"`
	TimeZone *string `json:"time_zone"`
}

// ParseQuietHours reads and checks the value. It refuses an unknown property, a missing property, a time
// that is not `HH:MM`, equal start and end, a zone name that breaks the pattern, `Local`, and a name that
// the host cannot load (`time.LoadLocation`, the same call as BUSINESS_TIME_ZONE). The error text names no
// stored value, so a caller may log it.
func ParseQuietHours(raw json.RawMessage) (QuietHours, error) {
	// encoding/json matches property names without case, so check the exact names first (BR54, AC84).
	var props map[string]json.RawMessage
	if err := json.Unmarshal(raw, &props); err != nil {
		return QuietHours{}, errors.New("quiet hours: the value is not an object with the known properties")
	}
	for _, name := range []string{"enabled", "start", "end", "time_zone"} {
		if _, ok := props[name]; !ok {
			return QuietHours{}, errors.New("quiet hours: a property is missing")
		}
	}
	if len(props) != 4 {
		return QuietHours{}, errors.New("quiet hours: the value is not an object with the known properties")
	}
	var in quietHoursJSON
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return QuietHours{}, errors.New("quiet hours: the value is not an object with the known properties")
	}
	if dec.More() {
		return QuietHours{}, errors.New("quiet hours: the value has trailing data")
	}
	if in.Enabled == nil || in.Start == nil || in.End == nil || in.TimeZone == nil {
		return QuietHours{}, errors.New("quiet hours: a property is missing")
	}
	start, err := parseTimeOfDay(*in.Start)
	if err != nil {
		return QuietHours{}, fmt.Errorf("quiet hours: start: %w", err)
	}
	end, err := parseTimeOfDay(*in.End)
	if err != nil {
		return QuietHours{}, fmt.Errorf("quiet hours: end: %w", err)
	}
	if start == end {
		return QuietHours{}, errors.New("quiet hours: start and end must differ")
	}
	zone, err := loadZone(*in.TimeZone)
	if err != nil {
		return QuietHours{}, err
	}
	return QuietHours{
		Enabled: *in.Enabled, Start: *in.Start, End: *in.End, TimeZone: *in.TimeZone,
		startMinute: start, endMinute: end, zone: zone,
	}, nil
}

// CheckQuietHours is the `Parameter.Check` hook of the catalog entry: it refuses what JSON Schema cannot
// state (equal times, a zone the host cannot load, `Local`).
func CheckQuietHours(raw json.RawMessage) error {
	_, err := ParseQuietHours(raw)
	return err
}

func parseTimeOfDay(s string) (int, error) {
	if !timeOfDayPattern.MatchString(s) {
		return 0, errors.New("the time must be HH:MM, 24 hours")
	}
	var h, m int
	if _, err := fmt.Sscanf(s, "%d:%d", &h, &m); err != nil {
		return 0, errors.New("the time must be HH:MM, 24 hours")
	}
	return h*60 + m, nil
}

func loadZone(name string) (*time.Location, error) {
	if len(name) > maxZoneNameLength || !zoneNamePattern.MatchString(name) {
		return nil, errors.New("quiet hours: the time zone name breaks the pattern")
	}
	if strings.EqualFold(name, "local") {
		return nil, errors.New("quiet hours: the time zone must not be Local")
	}
	zone, err := time.LoadLocation(name)
	if err != nil {
		return nil, errors.New("quiet hours: the host cannot load the time zone")
	}
	return zone, nil
}

// minuteOfDay is the minute of the local day that `t` reads.
func minuteOfDay(t time.Time) int { return t.Hour()*60 + t.Minute() }

// InWindow reports whether `now` is inside the window (BR50): from `start` included to `end` not included,
// on the local clock of the zone, every day. A disabled or unparsed value has no window (BR54).
func (q QuietHours) InWindow(now time.Time) bool {
	if !q.Enabled || q.zone == nil {
		return false
	}
	m := minuteOfDay(now.In(q.zone))
	if q.startMinute < q.endMinute {
		return q.startMinute <= m && m < q.endMinute
	}
	return m >= q.startMinute || m < q.endMinute
}

// maxEndScanMinutes bounds the scan of WindowEnd: the next end is at most 24 hours away, and a zone
// shift adds at most a few hours.
const maxEndScanMinutes = 2 * minutesPerDay

// WindowEnd returns the wake time of a run at `now` (BR59): the earliest instant after `now` at which the
// local clock of the zone reads `end`. When a daylight saving change skips `end`, it is the instant of the
// change. When the clock reads `end` twice, it is the first reading after `now`. The result is always
// after `now`, so the snooze is positive. `ok` is false only for an unparsed value.
//
// It steps by whole minutes from the start of the minute of `now`, and so does not rely on `time.Date`,
// which does not define its result for a skipped or repeated local time.
func (q QuietHours) WindowEnd(now time.Time) (time.Time, bool) {
	if q.zone == nil {
		return time.Time{}, false
	}
	t := now.Truncate(time.Minute)
	prev := minuteOfDay(t.In(q.zone))
	for k := 1; k <= maxEndScanMinutes; k++ {
		t = t.Add(time.Minute)
		cur := minuteOfDay(t.In(q.zone))
		if cur == q.endMinute {
			return t, true
		}
		// A jump forward skips the local minutes prev+1 .. cur-1. When `end` is one of them, this
		// instant is the first valid one after the skip.
		if jump := (cur - prev + minutesPerDay) % minutesPerDay; jump > 1 && jump <= minutesPerDay/2 {
			if skipped := (q.endMinute - prev + minutesPerDay) % minutesPerDay; skipped > 0 && skipped < jump {
				return t, true
			}
		}
		prev = cur
	}
	return time.Time{}, false
}
