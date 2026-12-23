package plannedwork_test

import (
	"context"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

// fakeAttendance answers that the listed pairs have attendance. It counts its calls: a service calls the port
// once for a batch (BR34).
type fakeAttendance struct {
	has   map[plannedwork.EmployeeDate]bool
	calls int
}

func (a *fakeAttendance) WithAttendance(_ context.Context, _ plannedwork.DBTX, pairs []plannedwork.EmployeeDate) (map[plannedwork.EmployeeDate]bool, error) {
	a.calls++
	out := map[plannedwork.EmployeeDate]bool{}
	for _, p := range pairs {
		if a.has[p] {
			out[p] = true
		}
	}
	return out, nil
}

var _ plannedwork.AttendancePort = (*fakeAttendance)(nil)

// BR34, N6 (AC70 default side): the default attendance port answers "none" for any batch, so nothing is blocked
// until `attendance` registers. A fake port can answer a pair, and one call covers the whole batch.
func TestTheDefaultAttendancePortAnswersNone(t *testing.T) {
	day := time.Date(2027, 3, 9, 0, 0, 0, 0, time.UTC)
	pairs := []plannedwork.EmployeeDate{{EmployeeID: "e1", Date: day}, {EmployeeID: "e2", Date: day}}

	got, err := plannedwork.NoAttendance{}.WithAttendance(context.Background(), nil, pairs)
	if err != nil || len(got) != 0 {
		t.Fatalf("default port: %v, %v; want an empty answer", got, err)
	}

	fake := &fakeAttendance{has: map[plannedwork.EmployeeDate]bool{pairs[1]: true}}
	got, err = fake.WithAttendance(context.Background(), nil, pairs)
	if err != nil || fake.calls != 1 || len(got) != 1 || !got[pairs[1]] {
		t.Fatalf("fake port: %v, %v, calls = %d; want the one pair and one call", got, err, fake.calls)
	}
}

// N6 (AC12 to AC15 base): the default calendar port answers "none" for any date.
func TestTheDefaultCalendarPortAnswersNone(t *testing.T) {
	got, err := plannedwork.NoCalendar{}.DayEntries(context.Background(), nil, "company", "location", time.Date(2027, 3, 11, 0, 0, 0, 0, time.UTC))
	if err != nil || len(got) != 0 {
		t.Fatalf("default calendar: %v, %v; want none", got, err)
	}
}
