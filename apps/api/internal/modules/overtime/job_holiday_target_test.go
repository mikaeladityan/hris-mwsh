package overtime

import (
	"testing"
	"time"
)

// J03, tobo-r1-s6-F1: the schedule writes the roster date into the job args, so a retry after midnight proposes the same
// day as the first attempt.
func TestHolidayScheduledArgsCarryTheRosterDate(t *testing.T) {
	// 03:00 Jakarta on Sunday 2027-03-14 is Saturday 20:00 UTC. The roster day is Saturday 2027-03-13.
	now := time.Date(2027, 3, 13, 20, 0, 0, 0, time.UTC)
	got := holidayScheduledArgs(now, wib)
	if got.TargetDate != "2027-03-13" {
		t.Fatalf("target date = %q, want 2027-03-13", got.TargetDate)
	}
	// Two runs on two days are two different args, so the unique key keeps one run for each roster day.
	next := holidayScheduledArgs(now.AddDate(0, 0, 1), wib)
	if next.TargetDate == got.TargetDate {
		t.Fatalf("two days gave the same target date %q", next.TargetDate)
	}
}

// A job that was inserted with empty args takes the day before its creation date, not the day before its run: a retry on
// Wednesday of a job that Tuesday created still proposes Monday.
func TestHolidayTargetDateOfAnEmptyArgUsesTheCreationDate(t *testing.T) {
	createdTuesday := time.Date(2027, 3, 8, 20, 0, 0, 0, time.UTC) // Tuesday 2027-03-09 03:00 in Jakarta
	got, err := holidayTargetDate("", createdTuesday, wib)
	if err != nil {
		t.Fatal(err)
	}
	if got.Format(time.DateOnly) != "2027-03-08" {
		t.Fatalf("target = %s, want 2027-03-08 (Monday)", got.Format(time.DateOnly))
	}

	got, err = holidayTargetDate("2027-03-13", createdTuesday, wib)
	if err != nil || got.Format(time.DateOnly) != "2027-03-13" {
		t.Fatalf("an explicit date = %v, %v; want 2027-03-13", got, err)
	}
	if _, err := holidayTargetDate("13-03-2027", createdTuesday, wib); err == nil {
		t.Fatal("a bad date must fail")
	}
}
