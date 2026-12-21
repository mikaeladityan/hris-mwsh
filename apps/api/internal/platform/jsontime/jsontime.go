// Package jsontime is the one JSON time format of the API (plan N6): UTC, exactly three fraction
// digits, and a Z suffix, such as "2026-01-02T03:04:05.000Z". The TypeScript API wrote it with
// Date.toISOString(). Go's time.Time drops trailing zeros in JSON, so a field of that type would
// change the wire format. The oapi-codegen config of internal/contract maps every `date-time`
// field to Time, and a handler that builds a text field calls Format.
package jsontime

import (
	"fmt"
	"time"
)

// Layout is the time form of Date.toISOString(). The Go layout cuts extra digits, as JavaScript does.
const Layout = "2006-01-02T15:04:05.000Z"

// Format writes t in UTC with exactly three fraction digits.
func Format(t time.Time) string { return t.UTC().Format(Layout) }

// Time is a time.Time that marshals with Layout. Convert with jsontime.Time(t) and time.Time(v).
type Time time.Time

// MarshalJSON writes the quoted Layout text.
func (t Time) MarshalJSON() ([]byte, error) {
	return []byte(`"` + Format(time.Time(t)) + `"`), nil
}

// UnmarshalJSON reads an RFC 3339 text, with or without a fraction.
func (t *Time) UnmarshalJSON(raw []byte) error {
	if len(raw) < 2 || raw[0] != '"' || raw[len(raw)-1] != '"' {
		return fmt.Errorf("jsontime: %s is not a quoted time", raw)
	}
	parsed, err := time.Parse(time.RFC3339Nano, string(raw[1:len(raw)-1]))
	if err != nil {
		return fmt.Errorf("jsontime: %w", err)
	}
	*t = Time(parsed.UTC())
	return nil
}
