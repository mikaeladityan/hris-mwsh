package overtime

import (
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
)

// The minute math of the realization (plan T57, BR8, flow.md section 5 rule 1). attendance returns worked intervals and no
// minutes: overtime owns the overlap, the clip, and the sum.

// clipMinutes returns the proposed minutes of an order window and the pairs that the proposal used.
//
// Only a complete pair counts. An open pair (a Clock In with no Clock Out) and a pair whose Clock Out is not after its
// Clock In add nothing. Each pair is clipped to [start, end). A pair that started before the window (the day before)
// counts from the window start. Overlapping pairs are merged first, so no minute counts twice. A gap between two pairs
// adds nothing. The sum is in whole minutes: a part of a minute is dropped.
//
// used holds the complete pairs that overlap the window, in time order. It is the snapshot of worked_intervals.
func clipMinutes(start, end time.Time, pairs []attendanceports.WorkedInterval) (int, []attendanceports.WorkedInterval) {
	type segment struct{ from, to time.Time }
	var segments []segment
	var used []attendanceports.WorkedInterval
	for _, p := range pairs {
		if p.Open || p.In == nil || p.Out == nil || !p.Out.After(*p.In) {
			continue
		}
		from, to := *p.In, *p.Out
		if from.Before(start) {
			from = start
		}
		if to.After(end) {
			to = end
		}
		if !to.After(from) {
			continue
		}
		segments = append(segments, segment{from, to})
		used = append(used, p)
	}
	sort.Slice(segments, func(i, j int) bool { return segments[i].from.Before(segments[j].from) })
	sort.Slice(used, func(i, j int) bool { return used[i].In.Before(*used[j].In) })

	var total time.Duration
	var current segment
	for n, s := range segments {
		if n == 0 {
			current = s
			continue
		}
		if !s.from.After(current.to) {
			if s.to.After(current.to) {
				current.to = s.to
			}
			continue
		}
		total += current.to.Sub(current.from)
		current = s
	}
	if len(segments) > 0 {
		total += current.to.Sub(current.from)
	}
	return int(total / time.Minute), used
}

// snapshotInterval is the stored form of one pair: RFC 3339 with Z, as the CHECK of overtime_realizations accepts.
type snapshotInterval struct {
	In  string `json:"in"`
	Out string `json:"out"`
}

// encodeIntervals writes worked_intervals. A proposal with no pair is [], never null.
func encodeIntervals(used []attendanceports.WorkedInterval) ([]byte, error) {
	out := make([]snapshotInterval, 0, len(used))
	for _, p := range used {
		out = append(out, snapshotInterval{In: p.In.UTC().Format(time.RFC3339Nano), Out: p.Out.UTC().Format(time.RFC3339Nano)})
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return nil, fmt.Errorf("overtime: encode worked intervals: %w", err)
	}
	return raw, nil
}

// realizationDates lists the local dates that the job asks attendance for: the day before the local date of the window
// start, then every local date up to the one of the last minute of the window. A pair is returned only under the date of
// its Clock In, so a pair that started the day before and ends inside the window is found under the day before (AC10).
func realizationDates(start, end time.Time, zone *time.Location) []time.Time {
	from, to := touchedRange(start, end, zone)
	var dates []time.Time
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		dates = append(dates, d)
	}
	return dates
}
