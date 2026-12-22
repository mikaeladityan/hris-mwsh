package calendar

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

// The diff has no I/O, so the rules of BR25, BR27, BR35, and BR8 are plain tests. The database tests of
// sync_service_test.go cover the same rules through PromoteSnapshot.

func d(s string) time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return t
}

func input(days []SourceDay, live []liveSource, protected ...string) diffInput {
	p := map[string]bool{}
	for _, s := range protected {
		p[s] = true
	}
	return diffInput{
		days: days, years: []int32{2027}, dayTypes: map[string]string{SourceKindNational: "dt-nat", SourceKindCollective: "dt-col"},
		live: live, protected: p, begun: d("2026-12-23"),
	}
}

func nat(date, name string) SourceDay {
	return SourceDay{Date: d(date), Kind: SourceKindNational, Name: name}
}

func col(date, name string) SourceDay {
	return SourceDay{Date: d(date), Kind: SourceKindCollective, Name: name}
}

func entry(id, date, name, kind string) liveSource {
	return liveSource{ID: id, Date: d(date), Name: name, Kind: kind}
}

// C-AC34, C-AC37: a source day with no live entry is an ADD with the effect OFF and the day type of its kind.
func TestDiffAddsASourceDayThatHasNoLiveEntry(t *testing.T) {
	got := diffCalendar(input([]SourceDay{nat("2027-03-11", "Libur Nasional"), col("2027-03-12", "Cuti Bersama")}, nil))

	want := []changeItem{
		{Action: ActionAdd, EntryDate: "2027-03-11", Effect: "OFF", DayTypeID: "dt-nat", Name: "Libur Nasional"},
		{Action: ActionAdd, EntryDate: "2027-03-12", Effect: "OFF", DayTypeID: "dt-col", Name: "Cuti Bersama"},
	}
	if !reflect.DeepEqual(got.items, want) || got.skippedOverrides != 0 || got.skippedPast != 0 {
		t.Fatalf("result = %+v, want items %+v", got, want)
	}
}

// C-AC39: a calendar that equals the snapshot has no item and no count.
func TestDiffCreatesNothingWhenTheCalendarEqualsTheSnapshot(t *testing.T) {
	got := diffCalendar(input(
		[]SourceDay{nat("2027-03-11", "Libur Nasional")},
		[]liveSource{entry("e1", "2027-03-11", "Libur Nasional", SourceKindNational)},
	))

	if len(got.items) != 0 || got.skippedOverrides != 0 || got.skippedPast != 0 {
		t.Fatalf("result = %+v, want nothing", got)
	}
}

// C-AC54, BR25: a changed name or kind is a CHANGE that carries only the field that changed.
func TestDiffChangesOnlyTheFieldThatChanged(t *testing.T) {
	live := []liveSource{
		entry("e-name", "2027-03-11", "Libur A", SourceKindNational),
		entry("e-kind", "2027-03-12", "Libur B", SourceKindNational),
		entry("e-both", "2027-03-13", "Libur C", SourceKindNational),
	}
	days := []SourceDay{nat("2027-03-11", "Libur A2"), col("2027-03-12", "Libur B"), col("2027-03-13", "Libur C2")}

	got := diffCalendar(input(days, live))

	want := []changeItem{
		{Action: ActionChange, EntryID: "e-name", Name: "Libur A2"},
		{Action: ActionChange, EntryID: "e-kind", DayTypeID: "dt-col"},
		{Action: ActionChange, EntryID: "e-both", Name: "Libur C2", DayTypeID: "dt-col"},
	}
	if !reflect.DeepEqual(got.items, want) {
		t.Fatalf("items = %+v, want %+v", got.items, want)
	}
}

// C-AC39: a live SOURCE entry that the source no longer lists is a REMOVE, only in a year that the run covers.
func TestDiffRemovesALiveSourceEntryThatLeftTheSourceInACoveredYear(t *testing.T) {
	live := []liveSource{
		entry("e-gone", "2027-03-12", "Libur Lama", SourceKindNational),
		entry("e-other-year", "2028-03-12", "Libur 2028", SourceKindNational),
	}

	got := diffCalendar(input([]SourceDay{nat("2027-03-11", "Libur Nasional")}, live))

	want := []changeItem{
		{Action: ActionAdd, EntryDate: "2027-03-11", Effect: "OFF", DayTypeID: "dt-nat", Name: "Libur Nasional"},
		{Action: ActionRemove, EntryID: "e-gone"},
	}
	if !reflect.DeepEqual(got.items, want) {
		t.Fatalf("items = %+v, want %+v (the 2028 entry stays: 2028 is not covered)", got.items, want)
	}
}

// C-AC40, C-AC57, C-AC58, BR35: a protected date gets no item for ADD, CHANGE, or REMOVE, and counts once.
func TestDiffSkipsAProtectedDateForEveryAction(t *testing.T) {
	live := []liveSource{
		entry("e-change", "2027-03-12", "Libur Lama", SourceKindNational),
		entry("e-remove", "2027-03-13", "Libur Hilang", SourceKindNational),
	}
	days := []SourceDay{nat("2027-03-11", "Baru"), nat("2027-03-12", "Libur Baru")}

	got := diffCalendar(input(days, live, "2027-03-11", "2027-03-12", "2027-03-13"))

	if len(got.items) != 0 || got.skippedOverrides != 3 || got.skippedPast != 0 {
		t.Fatalf("result = %+v, want no item and 3 overrides", got)
	}
}

// C-AC53, BR8: a date that has begun gets no item and counts in skippedPast. The date of the most advanced location
// is past; the next date is not.
func TestDiffSkipsADateThatHasBegun(t *testing.T) {
	in := input([]SourceDay{nat("2027-03-11", "Libur")}, []liveSource{entry("e-old", "2027-04-01", "Lama", SourceKindNational)})
	in.begun = d("2027-03-11")

	got := diffCalendar(in)
	if len(got.items) != 1 || got.items[0].Action != ActionRemove || got.skippedPast != 1 {
		t.Fatalf("begun on the day: result = %+v, want only the REMOVE of 2027-04-01 and 1 past", got)
	}

	in.begun = d("2027-03-10")
	got = diffCalendar(in)
	if len(got.items) != 2 || got.skippedPast != 0 {
		t.Fatalf("begun the day before: result = %+v, want 2 items", got)
	}
}

// BR35: a protected date that has also begun counts as an override, not as past.
func TestDiffCountsAProtectedPastDateAsAnOverride(t *testing.T) {
	in := input([]SourceDay{nat("2027-03-11", "Libur")}, nil, "2027-03-11")
	in.begun = d("2027-04-01")

	got := diffCalendar(in)

	if got.skippedOverrides != 1 || got.skippedPast != 0 {
		t.Fatalf("result = %+v, want 1 override and 0 past", got)
	}
}

// The entry name holds 100 characters. The diff cuts the source name before it compares, so a long source name does
// not produce a CHANGE on every run.
func TestDiffComparesTheCutNameOfALongSourceName(t *testing.T) {
	long := strings.Repeat("é", 150)
	cut := strings.Repeat("é", 100)

	same := diffCalendar(input([]SourceDay{nat("2027-03-11", long)}, []liveSource{entry("e1", "2027-03-11", cut, SourceKindNational)}))
	add := diffCalendar(input([]SourceDay{nat("2027-03-11", long)}, nil))

	if len(same.items) != 0 {
		t.Fatalf("an entry with the cut name changed: %+v", same.items)
	}
	if len(add.items) != 1 || add.items[0].Name != cut {
		t.Fatalf("ADD name has %d characters, want the cut name of 100", len([]rune(add.items[0].Name)))
	}
}

// The items follow the date order, whatever their action.
func TestDiffOrdersTheItemsByDate(t *testing.T) {
	live := []liveSource{entry("e-gone", "2027-03-05", "Hilang", SourceKindNational)}

	got := diffCalendar(input([]SourceDay{nat("2027-03-20", "Dua"), nat("2027-03-10", "Satu")}, live))

	var dates []string
	for _, it := range got.items {
		dates = append(dates, it.Action+":"+it.EntryDate+it.EntryID)
	}
	want := []string{"REMOVE:e-gone", "ADD:2027-03-10", "ADD:2027-03-20"}
	if !reflect.DeepEqual(dates, want) {
		t.Fatalf("order = %v, want %v", dates, want)
	}
}
